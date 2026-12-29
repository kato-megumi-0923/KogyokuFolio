// Package store 负责小玉云笈本地数据文件（data.json）的定位、读取、原子写入与备份导出。
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"kogyokufolio/internal/model"
)

const (
	dataFileName = "data.json"
	appDirName   = "KogyokuFolio"
)

// Store 绑定到某个 data.json 路径的持久化读写器，可安全并发调用。
// 所有写操作都遵循“先写同目录 .tmp 文件并落盘，再原子替换目标文件”的流程。
type Store struct {
	mu   sync.Mutex
	path string

	// dailyDay 记录本实例已完成每日自动备份的本地日期（YYYY-MM-DD），受 mu 保护。
	dailyDay string
	// now 为可替换时钟（测试用），nil 时使用 time.Now，受 mu 保护。
	now func() time.Time
}

// New 创建一个指向指定数据文件路径的 Store；文件不存在时在首次 Load 时写入默认数据。
func New(path string) *Store {
	if path != "" {
		path = filepath.Clean(path)
	}
	return &Store{path: path}
}

// Path 返回当前 Store 使用的数据文件路径。
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// AppDataDir 返回 %AppData%\KogyokuFolio 目录（非 Windows 平台为 os.UserConfigDir 下的同名目录）。
func AppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("无法定位用户配置目录: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

// PortablePath 返回可执行文件同目录下的 data.json 路径（便携模式候选位置）。
func PortablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("无法定位可执行文件路径: %w", err)
	}
	return filepath.Join(filepath.Dir(exe), dataFileName), nil
}

// ResolvePath 按“便携优先”规则选择数据文件位置：
// 若 exeDir\data.json 已存在（且不是目录）则使用便携数据文件，否则使用 appDataDir\data.json。
// 该函数只做路径选择，不创建任何目录或文件。
func ResolvePath(exeDir, appDataDir string) string {
	portable := filepath.Join(exeDir, dataFileName)
	if info, err := os.Stat(portable); err == nil && !info.IsDir() {
		return portable
	}
	return filepath.Join(appDataDir, dataFileName)
}

// DefaultPath 返回当前进程默认使用的数据文件路径：
// 优先使用 exe 同目录已存在的便携 data.json，否则使用 %AppData%\KogyokuFolio\data.json。
func DefaultPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("无法定位可执行文件路径: %w", err)
	}
	appData, err := AppDataDir()
	if err != nil {
		return "", err
	}
	return ResolvePath(filepath.Dir(exe), appData), nil
}

// OpenDefault 按 DefaultPath 的规则创建 Store。
func OpenDefault() (*Store, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return New(path), nil
}

// Load 读取并校验数据文件。
//
//   - 文件不存在：视为首次启动，写入默认数据后返回默认数据；
//   - 文件存在但内容损坏、schema 不受支持或校验失败：返回错误，绝不修改或覆盖原文件；
//   - 合法文件缺少 settings / projects 等字段时，缺失部分按默认值补齐（仅在内存中，不主动回写）。
func (s *Store) Load() (*model.Data, error) {
	if s == nil || s.path == "" {
		return nil, errors.New("数据文件路径为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// loadLocked 在已持有 s.mu 的前提下读取数据文件。
func (s *Store) loadLocked() (*model.Data, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			data := model.DefaultData()
			if saveErr := s.saveLocked(data); saveErr != nil {
				return nil, fmt.Errorf("首次启动写入默认数据失败: %w", saveErr)
			}
			return data, nil
		}
		return nil, fmt.Errorf("读取数据文件 %s 失败: %w", s.path, err)
	}
	data, err := decodeData(raw)
	if err != nil {
		return nil, fmt.Errorf("解析数据文件 %s 失败（原文件未被修改）: %w", s.path, err)
	}
	return data, nil
}

// Save 校验数据后原子写入数据文件；校验或写入失败时原数据文件保持不变。
// 传入的 data 不会被修改。
//
// 数据安全约定：
//   - 每个自然日首次覆盖磁盘上的有效数据前，先把原磁盘数据备份到同目录 backups/（保留 14 天）；
//   - 磁盘上现有数据文件损坏或无法读取时拒绝覆盖，原文件保持不变；
//   - 每日备份写入失败时放弃本次保存，避免在没有备份的情况下覆盖原数据。
func (s *Store) Save(data *model.Data) error {
	if s == nil || s.path == "" {
		return errors.New("数据文件路径为空")
	}
	if data == nil {
		return errors.New("待保存的数据为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(data)
}

// saveLocked 在已持有 s.mu 的前提下校验并原子写入数据文件。
func (s *Store) saveLocked(data *model.Data) error {
	if data == nil {
		return errors.New("待保存的数据为空")
	}
	raw, err := marshalData(data)
	if err != nil {
		return fmt.Errorf("数据校验失败，未写入文件: %w", err)
	}
	if err := s.prepareBeforeSaveLocked(); err != nil {
		return err
	}
	if err := WriteFileAtomic(s.path, raw); err != nil {
		return fmt.Errorf("写入数据文件 %s 失败: %w", s.path, err)
	}
	return nil
}

// Backup 将当前数据校验后原子写入备份文件 dst（例如用户在“导出 JSON 备份”中选择的路径），
// 不修改 Store 绑定的数据文件。dst 不能与数据文件相同；写入失败时已有备份文件保持不变。
func (s *Store) Backup(dst string, data *model.Data) error {
	if strings.TrimSpace(dst) == "" {
		return errors.New("备份路径为空")
	}
	if data == nil {
		return errors.New("待备份的数据为空")
	}
	if s != nil && s.path != "" && samePath(dst, s.path) {
		return errors.New("备份路径不能与当前数据文件相同")
	}
	raw, err := marshalData(data)
	if err != nil {
		return fmt.Errorf("数据校验失败，未写入备份: %w", err)
	}
	if err := WriteFileAtomic(dst, raw); err != nil {
		return fmt.Errorf("写入备份文件 %s 失败: %w", dst, err)
	}
	return nil
}

// decodeData 解析并校验 data.json 字节内容。
// 解析前先向默认数据上填充，使合法文件中缺失的 settings 字段回落到默认值；
// 但 schema_version 必须显式存在且受支持，顶层必须是 JSON 对象。
func decodeData(raw []byte) (*model.Data, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("文件内容为空")
	}
	if trimmed[0] != '{' {
		return nil, errors.New("顶层必须是 JSON 对象")
	}

	var head struct {
		SchemaVersion *int `json:"schema_version"`
	}
	if err := json.Unmarshal(trimmed, &head); err != nil {
		return nil, fmt.Errorf("JSON 格式错误: %w", err)
	}
	if head.SchemaVersion == nil {
		return nil, errors.New("缺少 schema_version 字段")
	}
	if *head.SchemaVersion != model.CurrentSchemaVersion {
		return nil, fmt.Errorf("不支持的 schema_version: %d（当前支持 %d）", *head.SchemaVersion, model.CurrentSchemaVersion)
	}

	data := model.DefaultData()
	if err := json.Unmarshal(trimmed, data); err != nil {
		return nil, fmt.Errorf("JSON 结构不匹配: %w", err)
	}
	if err := data.Validate(); err != nil {
		return nil, fmt.Errorf("数据校验失败: %w", err)
	}
	return data, nil
}

// marshalData 克隆并校验数据，输出带两空格缩进与结尾换行的 JSON。
// 任务列表为 nil 时规范化为空数组 []，避免写出 "tasks": null。
func marshalData(data *model.Data) ([]byte, error) {
	if data == nil {
		return nil, errors.New("数据为空")
	}
	cp := data.Clone()
	if cp.Tasks == nil {
		cp.Tasks = []model.Task{}
	}
	if err := cp.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化数据失败: %w", err)
	}
	return append(raw, '\n'), nil
}

// WriteFileAtomic 将 content 原子写入 path：
// 先创建 / 覆盖同目录下的 path+".tmp"，写入并 Sync 后关闭，再用 os.Rename 替换目标文件。
// 任何一步失败都会清理临时文件，已有目标文件保持不变。
func WriteFileAtomic(path string, content []byte) error {
	if path == "" {
		return errors.New("目标路径为空")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", dir, err)
	}

	tmpPath := path + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("创建临时文件 %s 失败: %w", tmpPath, err)
	}
	removeTmp := func() {
		_ = os.Remove(tmpPath)
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		removeTmp()
		return fmt.Errorf("写入临时文件 %s 失败: %w", tmpPath, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		removeTmp()
		return fmt.Errorf("同步临时文件 %s 失败: %w", tmpPath, err)
	}
	if err := f.Close(); err != nil {
		removeTmp()
		return fmt.Errorf("关闭临时文件 %s 失败: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		removeTmp()
		return fmt.Errorf("原子替换目标文件 %s 失败: %w", path, err)
	}
	return nil
}

// samePath 判断两个路径是否指向同一位置（Windows 下忽略大小写）。
func samePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}

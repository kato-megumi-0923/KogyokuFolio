package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"kogyokufolio/internal/model"
)

const (
	// BackupDirName 是数据文件同目录下的自动备份目录名（与 data.json 同级）。
	BackupDirName = "backups"
	// BackupRetentionDays 是自动备份（每日备份与修改前快照）的保留天数，含当天。
	BackupRetentionDays = 14
	// BackupReasonDaily 是每日首次修改前自动备份的展示原因。
	BackupReasonDaily = "每日自动备份"

	backupReasonSnapshot = "修改前快照"
	backupReasonExternal = "外部备份文件"

	// 单个备份文件最大读取大小：防止误选超大文件拖垮界面。
	maxBackupFileSize = 64 << 20
)

// BackupKind 区分备份来源，用于界面标签与配色。
type BackupKind string

const (
	// BackupKindDaily 是每个自然日首次 Save 前自动留存的备份。
	BackupKindDaily BackupKind = "daily"
	// BackupKindSnapshot 是导入、批量删除、恢复等破坏性操作前由 SnapshotBefore 留存的快照。
	BackupKindSnapshot BackupKind = "snapshot"
	// BackupKindExternal 是用户选择的、并非由本 Store 自动生成的备份 JSON。
	BackupKindExternal BackupKind = "external"
)

// managedBackupName 只匹配本 Store 生成的备份文件名，清理过期备份时绝不触碰其它文件。
// 形如 kogyoku-daily-20261229-143005.123.json，同一毫秒重复时追加 -2、-3。
var managedBackupName = regexp.MustCompile(`^kogyoku-(daily|snapshot)-(\d{8})-(\d{6}\.\d{3})(?:-(\d+))?\.json$`)

// backupMeta 是嵌入备份 JSON 顶层的说明信息；data.json 与导出的干净 JSON 不含该字段。
type backupMeta struct {
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
}

// backupDocument 让备份文件同时是合法可读的数据文件：标准字段全部保留，仅多一个 backup_meta。
// decodeData / model.Data 会忽略未知字段，所以备份文件也可直接作为 data.json 或导出文件使用。
type backupDocument struct {
	*model.Data
	Backup *backupMeta `json:"backup_meta"`
}

// BackupInfo 描述一份可恢复备份的预览信息（时间、原因、数量与内容摘要）。
type BackupInfo struct {
	Name      string
	Path      string
	CreatedAt time.Time
	Kind      BackupKind
	Reason    string
	Tasks     int
	Done      int
	Trash     int
	Projects  int
	Releases  int
	Size      int64
	Preview   []string // 前几条任务标题，用于恢复前预览
}

// BackupDir 返回当前 Store 的自动备份目录；路径为空时返回空字符串。
func (s *Store) BackupDir() string {
	if s == nil || s.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.path), BackupDirName)
}

func (s *Store) backupDir() string {
	return filepath.Join(filepath.Dir(s.path), BackupDirName)
}

// currentTime 返回 Store 当前使用的时钟；测试可替换 s.now 以验证每日与保留策略。
func (s *Store) currentTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

// prepareBeforeSaveLocked 在写入新数据前检查磁盘上的现有数据：
//   - 现有文件不存在：首次写入，无需备份；
//   - 现有文件损坏或无法读取：拒绝覆盖，绝不破坏原文件，也不把损坏内容当作备份留存；
//   - 现有文件有效：若今天还没有每日自动备份，先备份它，再允许 Save 覆盖。
//
// 调用方必须已持有 s.mu。
func (s *Store) prepareBeforeSaveLocked() error {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("读取现有数据文件 %s 失败，已拒绝覆盖: %w", s.path, err)
	}
	existing, err := decodeData(raw)
	if err != nil {
		return fmt.Errorf("现有数据文件无效，已拒绝覆盖（原文件保持不变）: %w", err)
	}
	return s.ensureDailyBackupLocked(existing)
}

// ensureDailyBackupLocked 保证每个自然日最多生成一份每日自动备份。
// 进程重启后通过备份目录中当天的文件名判断是否已备份，避免每次 Save 都扫描目录。
func (s *Store) ensureDailyBackupLocked(existing *model.Data) error {
	now := s.currentTime()
	day := now.Format("2006-01-02")
	if s.dailyDay == day {
		return nil
	}
	stamp := now.Format("20060102")
	found, err := s.hasDailyBackupLocked(stamp)
	if err != nil {
		return fmt.Errorf("检查自动备份目录失败，未写入数据: %w", err)
	}
	if !found {
		if _, err := s.writeBackupLocked(BackupKindDaily, BackupReasonDaily, existing, now); err != nil {
			return fmt.Errorf("每日自动备份失败，未写入数据: %w", err)
		}
	}
	s.dailyDay = day
	s.pruneBackupsLocked(now)
	return nil
}

func (s *Store) hasDailyBackupLocked(stamp string) (bool, error) {
	entries, err := os.ReadDir(s.backupDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("读取备份目录 %s 失败: %w", s.backupDir(), err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		kind, at, ok := parseManagedBackupName(entry.Name())
		if ok && kind == BackupKindDaily && at.Format("20060102") == stamp {
			return true, nil
		}
	}
	return false, nil
}

// SnapshotBefore 在导入、批量删除、恢复等破坏性操作前，把当前有效数据显式备份到备份目录。
// 它不修改 data.json；备份写入失败时返回错误，调用方应放弃后续修改。
// reason 会展示在备份列表中；空值回落为「修改前快照」，并兼容 import / delete / restore 等简写。
func (s *Store) SnapshotBefore(reason string, data *model.Data) error {
	if s == nil || s.path == "" {
		return errors.New("数据文件路径为空")
	}
	if data == nil {
		return errors.New("待备份的数据为空")
	}
	reason = normalizeBackupReason(reason)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.currentTime()
	if _, err := s.writeBackupLocked(BackupKindSnapshot, reason, data, now); err != nil {
		return err
	}
	s.pruneBackupsLocked(now)
	return nil
}

// normalizeBackupReason 清理原因文案并把常见简写映射为中文展示名。
func normalizeBackupReason(reason string) string {
	r := strings.TrimSpace(reason)
	switch strings.ToLower(r) {
	case "", "snapshot":
		return backupReasonSnapshot
	case "import":
		return "导入前"
	case "delete", "batch-delete", "batch_delete":
		return "批量删除前"
	case "restore":
		return "恢复前"
	}
	return r
}

// writeBackupLocked 校验数据后把备份原子写入备份目录，返回新备份的完整路径。
// 文件名用 O_EXCL 预留，绝不覆盖已有备份。调用方必须已持有 s.mu。
func (s *Store) writeBackupLocked(kind BackupKind, reason string, data *model.Data, now time.Time) (string, error) {
	raw, err := marshalBackup(kind, reason, data, now)
	if err != nil {
		return "", fmt.Errorf("备份数据校验失败: %w", err)
	}
	dir := s.backupDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建备份目录 %s 失败: %w", dir, err)
	}
	base := "kogyoku-" + string(kind) + "-" + now.Format("20060102-150405.000")
	for seq := 1; seq <= 1000; seq++ {
		name := base + ".json"
		if seq > 1 {
			name = fmt.Sprintf("%s-%d.json", base, seq)
		}
		target := filepath.Join(dir, name)
		reserved, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", fmt.Errorf("创建备份文件 %s 失败: %w", target, err)
		}
		_ = reserved.Close()
		if err := WriteFileAtomic(target, raw); err != nil {
			_ = os.Remove(target)
			return "", fmt.Errorf("写入备份文件 %s 失败: %w", target, err)
		}
		return target, nil
	}
	return "", errors.New("无法生成不重复的备份文件名")
}

// marshalBackup 输出带 backup_meta 的备份 JSON；数据本身的状态与 marshalData 完全一致。
func marshalBackup(kind BackupKind, reason string, data *model.Data, at time.Time) ([]byte, error) {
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
	doc := backupDocument{
		Data: cp,
		Backup: &backupMeta{
			Kind:      string(kind),
			Reason:    strings.TrimSpace(reason),
			CreatedAt: at.Format(time.RFC3339Nano),
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化备份失败: %w", err)
	}
	return append(raw, '\n'), nil
}

// pruneBackupsLocked 清理超过保留期的、由本 Store 命名的普通备份文件。
// 安全约束：只处理完全匹配 kogyoku-<kind>-<时间戳>[-序号].json 的普通文件，
// 不跟随符号链接、不递归目录、不删除用户自己的 JSON 或其它未知文件；删除失败不影响主流程。
func (s *Store) pruneBackupsLocked(now time.Time) {
	dir := s.backupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := today.AddDate(0, 0, -(BackupRetentionDays - 1))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		_, at, ok := parseManagedBackupName(entry.Name())
		if !ok {
			continue
		}
		day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, now.Location())
		if !day.Before(cutoff) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}

// parseManagedBackupName 解析本 Store 生成的备份文件名，返回来源与创建时间。
func parseManagedBackupName(name string) (BackupKind, time.Time, bool) {
	m := managedBackupName.FindStringSubmatch(name)
	if m == nil {
		return "", time.Time{}, false
	}
	kind := BackupKind(m[1])
	if kind != BackupKindDaily && kind != BackupKindSnapshot {
		return "", time.Time{}, false
	}
	at, err := time.ParseInLocation("20060102-150405.000", m[2]+"-"+m[3], time.Local)
	if err != nil {
		return "", time.Time{}, false
	}
	return kind, at, true
}

// ListBackups 列出备份目录中所有有效备份，按时间从新到旧排序。
// 备份目录不存在时返回空列表；损坏、截断或非本 Store 命名的文件会被跳过且不会被删除。
func (s *Store) ListBackups() ([]BackupInfo, error) {
	if s == nil || s.path == "" {
		return nil, errors.New("数据文件路径为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.backupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取备份目录 %s 失败: %w", dir, err)
	}
	out := make([]BackupInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if _, _, ok := parseManagedBackupName(entry.Name()); !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		item, _, err := InspectBackup(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// InspectBackup 读取并校验任意一份备份 JSON（自动备份或用户导出的文件），返回预览信息与数据。
// 只读取指定文件，不修改任何数据；文件不是普通文件、过大或内容无效时返回错误。
func InspectBackup(path string) (BackupInfo, *model.Data, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return BackupInfo{}, nil, errors.New("备份路径为空")
	}
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return BackupInfo{}, nil, fmt.Errorf("读取备份文件 %s 失败: %w", path, err)
	}
	if !st.Mode().IsRegular() {
		return BackupInfo{}, nil, fmt.Errorf("备份路径 %s 不是普通文件", path)
	}
	if st.Size() > maxBackupFileSize {
		return BackupInfo{}, nil, fmt.Errorf("备份文件过大（%d 字节），已拒绝读取", st.Size())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return BackupInfo{}, nil, fmt.Errorf("读取备份文件 %s 失败: %w", path, err)
	}
	data, err := decodeData(raw)
	if err != nil {
		return BackupInfo{}, nil, fmt.Errorf("备份文件 %s 无效: %w", path, err)
	}

	info := BackupInfo{Name: filepath.Base(path), Path: path, Size: st.Size()}
	nameKind, nameAt, managed := parseManagedBackupName(info.Name)
	if managed {
		info.Kind = nameKind
		info.CreatedAt = nameAt
	}
	var head struct {
		Backup *backupMeta `json:"backup_meta"`
	}
	_ = json.Unmarshal(raw, &head)
	if head.Backup != nil {
		if reason := strings.TrimSpace(head.Backup.Reason); reason != "" {
			info.Reason = reason
		}
		switch k := BackupKind(strings.TrimSpace(head.Backup.Kind)); k {
		case BackupKindDaily, BackupKindSnapshot:
			if info.Kind == "" {
				info.Kind = k
			}
		}
		if info.CreatedAt.IsZero() {
			if at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(head.Backup.CreatedAt)); err == nil {
				info.CreatedAt = at
			}
		}
	}
	if info.Kind == "" {
		info.Kind = BackupKindExternal
	}
	if info.CreatedAt.IsZero() {
		info.CreatedAt = st.ModTime()
	}
	if info.Reason == "" {
		switch info.Kind {
		case BackupKindDaily:
			info.Reason = BackupReasonDaily
		case BackupKindSnapshot:
			info.Reason = backupReasonSnapshot
		default:
			info.Reason = backupReasonExternal
		}
	}
	fillBackupStats(&info, data)
	return info, data, nil
}

// ReadBackup 读取并校验指定路径的备份 JSON，返回可直接用于恢复的独立数据副本。
func ReadBackup(path string) (*model.Data, error) {
	_, data, err := InspectBackup(path)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func fillBackupStats(info *BackupInfo, data *model.Data) {
	if info == nil || data == nil {
		return
	}
	info.Tasks = len(data.Tasks)
	info.Done = 0
	info.Preview = nil
	for i := range data.Tasks {
		if data.Tasks[i].IsDone() {
			info.Done++
		}
		if len(info.Preview) < 3 {
			title := strings.Join(strings.Fields(data.Tasks[i].Title), " ")
			if title != "" {
				info.Preview = append(info.Preview, title)
			}
		}
	}
	info.Trash = len(data.Trash)
	info.Projects = len(data.Projects)
	info.Releases = len(data.Releases)
}

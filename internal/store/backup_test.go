package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixedClock 返回可推进的测试时钟，测试结束前只会影响当前测试的 Store。
func fixedClock(at time.Time) (*time.Time, func(time.Time)) {
	now := at
	return &now, func(next time.Time) { now = next }
}

func writeRawFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}

func mustBackups(t *testing.T, s *Store) []BackupInfo {
	t.Helper()
	list, err := s.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups 失败: %v", err)
	}
	return list
}

func TestSaveDailyBackupOncePerDayBeforeModification(t *testing.T) {
	s, path := newTestStore(t)
	now, setNow := fixedClock(time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local))
	s.now = func() time.Time { return *now }

	first := sampleData()
	first.Tasks = first.Tasks[:2]
	// 首次写入文件不存在，没有可备份的原磁盘数据。
	if err := s.Save(first); err != nil {
		t.Fatalf("首次 Save 失败: %v", err)
	}
	if got := mustBackups(t, s); len(got) != 0 {
		t.Fatalf("首次写入不应产生备份，实际 %d 份", len(got))
	}

	second := first.Clone()
	second.Tasks[0].Title = "第二次保存的标题"
	setNow(now.Add(2 * time.Hour))
	if err := s.Save(second); err != nil {
		t.Fatalf("第二次 Save 失败: %v", err)
	}
	list := mustBackups(t, s)
	if len(list) != 1 {
		t.Fatalf("同一天首次覆盖前应只生成 1 份每日备份，实际 %d 份", len(list))
	}
	b := list[0]
	if b.Kind != BackupKindDaily || b.Reason != BackupReasonDaily {
		t.Errorf("备份类型 / 原因不符: %+v", b)
	}
	if b.Tasks != 2 || b.Done != 0 || b.Projects != len(first.Projects) {
		t.Errorf("备份数量预览不符: %+v", b)
	}
	if !b.CreatedAt.Equal(*now) {
		t.Errorf("备份时间 = %v，期望 %v", b.CreatedAt, *now)
	}
	if len(b.Preview) != 2 || b.Preview[0] != first.Tasks[0].Title {
		t.Errorf("预览标题不符: %v", b.Preview)
	}
	// 备份内容必须是修改前的原磁盘数据，而不是新写入的数据。
	backed, err := ReadBackup(b.Path)
	if err != nil {
		t.Fatalf("读取备份失败: %v", err)
	}
	if backed.Tasks[0].Title != first.Tasks[0].Title {
		t.Errorf("每日备份应保存修改前的数据，得到 %q", backed.Tasks[0].Title)
	}
	if raw := mustReadFile(t, path); !strings.Contains(string(raw), "第二次保存的标题") {
		t.Errorf("数据文件未写入新内容")
	}
	if raw := mustReadFile(t, b.Path); !strings.Contains(string(raw), `"backup_meta"`) {
		t.Errorf("备份文件应带说明信息 backup_meta")
	}

	// 同一天继续保存多次，不再新增每日备份，也不改动已有备份。
	backupBefore := mustReadFile(t, b.Path)
	for i := 0; i < 5; i++ {
		next := second.Clone()
		next.Tasks[0].Title = fmt.Sprintf("同日修改 %d", i)
		if err := s.Save(next); err != nil {
			t.Fatalf("同日 Save 失败: %v", err)
		}
	}
	if got := mustBackups(t, s); len(got) != 1 {
		t.Fatalf("同一天多次保存应保持 1 份每日备份，实际 %d 份", len(got))
	}
	if !bytes.Equal(backupBefore, mustReadFile(t, b.Path)) {
		t.Errorf("每日备份生成后不应被后续保存改写")
	}

	// 次日首次修改前，备份的是前一天最后落盘的数据。
	setNow(now.Add(24 * time.Hour))
	third := second.Clone()
	third.Tasks[0].Title = "第三天的标题"
	if err := s.Save(third); err != nil {
		t.Fatalf("次日 Save 失败: %v", err)
	}
	list = mustBackups(t, s)
	if len(list) != 2 {
		t.Fatalf("跨天后应新增 1 份每日备份，实际 %d 份", len(list))
	}
	newest, err := ReadBackup(list[0].Path)
	if err != nil {
		t.Fatalf("读取次日备份失败: %v", err)
	}
	if newest.Tasks[0].Title != "同日修改 4" {
		t.Errorf("次日备份应保存前一天最终数据，得到 %q", newest.Tasks[0].Title)
	}
	if !list[0].CreatedAt.After(list[1].CreatedAt) {
		t.Errorf("列表应按时间从新到旧排序: %v / %v", list[0].CreatedAt, list[1].CreatedAt)
	}

	// 进程重启（新的 Store 实例）后同一天再次保存，不应重复生成当天备份。
	restarted := New(path)
	restarted.now = func() time.Time { return now.Add(time.Hour) }
	fourth := third.Clone()
	fourth.Tasks[0].Title = "重启后的标题"
	if err := restarted.Save(fourth); err != nil {
		t.Fatalf("重启后 Save 失败: %v", err)
	}
	if got := mustBackups(t, restarted); len(got) != 2 {
		t.Fatalf("重启后同一天不应重复生成每日备份，实际 %d 份", len(got))
	}
}

func TestDailyBackupRetentionKeepsFourteenDaysAndNeverDeletesForeignFiles(t *testing.T) {
	s, path := newTestStore(t)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	now, setNow := fixedClock(base)
	s.now = func() time.Time { return *now }

	seed := sampleData()
	seed.Tasks = seed.Tasks[:1]
	if err := s.Save(seed); err != nil {
		t.Fatalf("准备初始数据失败: %v", err)
	}

	dir := s.BackupDir()
	if dir != filepath.Join(filepath.Dir(path), BackupDirName) {
		t.Fatalf("BackupDir = %q", dir)
	}
	// 非本 Store 命名的文件与子目录：保留策略必须原样保留。
	foreign := filepath.Join(dir, "我的手工备份.json")
	writeRawFile(t, foreign, `{"keep":true}`)
	other := filepath.Join(dir, "notes.txt")
	writeRawFile(t, other, "不要删除")
	keepDir := filepath.Join(dir, "子目录")
	if err := os.MkdirAll(keepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRawFile(t, filepath.Join(keepDir, "kogyoku-daily-20200101-000000.000.json"), "子目录中的旧文件不应被递归删除")

	for day := 0; day <= 16; day++ {
		setNow(base.AddDate(0, 0, day))
		next := sampleData()
		next.Tasks[0].Title = fmt.Sprintf("第 %d 天的数据", day)
		if err := s.Save(next); err != nil {
			t.Fatalf("第 %d 天 Save 失败: %v", day, err)
		}
	}

	list := mustBackups(t, s)
	if len(list) != BackupRetentionDays {
		t.Fatalf("保留期应恰好留下 %d 份每日备份，实际 %d 份: %v", BackupRetentionDays, len(list), backupDays(list))
	}
	cutoff := time.Date(2026, 12, 4, 0, 0, 0, 0, time.Local)
	for _, b := range list {
		if b.Kind != BackupKindDaily {
			t.Errorf("保留期内出现非每日备份: %+v", b)
		}
		day := time.Date(b.CreatedAt.Year(), b.CreatedAt.Month(), b.CreatedAt.Day(), 0, 0, 0, 0, time.Local)
		if day.Before(cutoff) {
			t.Errorf("超过 14 天的备份未被清理: %v", b.CreatedAt)
		}
	}
	// 最早保留的应是 16 - 13 = 第 3 天。
	oldest := list[len(list)-1]
	if oldest.CreatedAt.Day() != 4 || oldest.CreatedAt.Month() != 12 {
		t.Errorf("最早保留的备份日期 = %v，期望 12 月 4 日（第 3 天）", oldest.CreatedAt)
	}
	for _, p := range []string{foreign, other, filepath.Join(keepDir, "kogyoku-daily-20200101-000000.000.json")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("保留策略误删了非托管文件 %s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "kogyoku-daily-20201201-100000.000.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("第 0 天的每日备份应已过期清理，err=%v", err)
	}
}

func backupDays(list []BackupInfo) []string {
	out := make([]string, 0, len(list))
	for _, b := range list {
		out = append(out, b.CreatedAt.Format("01-02 15:04:05.000"))
	}
	return out
}

func TestSnapshotBeforeWritesIndependentNamedBackup(t *testing.T) {
	s, path := newTestStore(t)
	now, setNow := fixedClock(time.Date(2027, 1, 5, 14, 30, 0, 0, time.Local))
	s.now = func() time.Time { return *now }

	initial := sampleData()
	if err := s.Save(initial); err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}
	before := mustReadFile(t, path)

	data := sampleData()
	data.Tasks[0].Title = "导入前的任务"
	if err := s.SnapshotBefore("导入前", data); err != nil {
		t.Fatalf("SnapshotBefore 失败: %v", err)
	}
	after := mustReadFile(t, path)
	if !bytes.Equal(before, after) {
		t.Errorf("SnapshotBefore 不应修改 data.json")
	}
	list := mustBackups(t, s)
	if len(list) != 1 {
		t.Fatalf("应生成 1 份快照备份，实际 %d 份", len(list))
	}
	b := list[0]
	if b.Kind != BackupKindSnapshot || b.Reason != "导入前" || b.Tasks != len(data.Tasks) {
		t.Errorf("快照元信息不符: %+v", b)
	}
	backed, err := ReadBackup(b.Path)
	if err != nil {
		t.Fatalf("ReadBackup 失败: %v", err)
	}
	if backed.Tasks[0].Title != "导入前的任务" || !backed.Settings.AutoStart {
		t.Errorf("快照内容与传入数据不一致")
	}

	// 同一毫秒的第二次快照不能覆盖第一份。
	if err := s.SnapshotBefore("批量删除前", data); err != nil {
		t.Fatalf("第二次 SnapshotBefore 失败: %v", err)
	}
	list = mustBackups(t, s)
	if len(list) != 2 || list[0].Path == list[1].Path {
		t.Fatalf("同一时刻的两次快照应各自保留，实际 %v", list)
	}
	reasons := map[string]bool{}
	for _, item := range list {
		reasons[item.Reason] = true
	}
	if !reasons["导入前"] || !reasons["批量删除前"] {
		t.Errorf("两份快照原因应分别为导入前 / 批量删除前: %v", reasons)
	}

	// 常见简写与空原因归一化。
	setNow(now.Add(time.Second))
	for _, tc := range []struct{ in, want string }{
		{"import", "导入前"},
		{"delete", "批量删除前"},
		{"restore", "恢复前"},
		{"", "修改前快照"},
		{"  自定义原因  ", "自定义原因"},
	} {
		if err := s.SnapshotBefore(tc.in, data); err != nil {
			t.Fatalf("SnapshotBefore(%q) 失败: %v", tc.in, err)
		}
		setNow(now.Add(time.Second))
		found := false
		for _, item := range mustBackups(t, s) {
			if item.Reason == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("原因 %q 应归一化为 %q", tc.in, tc.want)
		}
	}

	// 参数与非法数据保护：失败时不得新增备份或改动数据文件。
	countBefore := len(mustBackups(t, s))
	invalid := sampleData()
	invalid.Tasks[0].Status = "bogus"
	if err := s.SnapshotBefore("非法", invalid); err == nil {
		t.Errorf("非法数据 SnapshotBefore 应失败")
	}
	if err := s.SnapshotBefore("空", nil); err == nil {
		t.Errorf("nil 数据 SnapshotBefore 应失败")
	}
	if err := New("").SnapshotBefore("x", data); err == nil {
		t.Errorf("空路径 SnapshotBefore 应失败")
	}
	if got := len(mustBackups(t, s)); got != countBefore {
		t.Errorf("失败的 SnapshotBefore 不应新增备份: %d -> %d", countBefore, got)
	}
	if !bytes.Equal(before, mustReadFile(t, path)) {
		t.Errorf("SnapshotBefore 及其失败路径都不应修改 data.json")
	}
}

func TestSaveRefusesToOverwriteCorruptFile(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"空文件", ""},
		{"非 JSON", "not json at all"},
		{"缺少 schema_version", `{"tasks":[]}`},
		{"不支持的 schema_version", `{"schema_version":99,"projects":[{"id":"p","name":"项目","color":"#bd354b"}],"tasks":[]}`},
		{"任务引用不存在的项目", `{"schema_version":1,"projects":[{"id":"p","name":"项目","color":"#bd354b"}],"tasks":[{"id":"t1","title":"x","project_id":"ghost","type":"feat","status":"todo","created_at":1}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, path := newTestStore(t)
			writeRawFile(t, path, tc.raw)
			before := mustReadFile(t, path)

			if err := s.Save(sampleData()); err == nil {
				t.Fatalf("磁盘数据损坏时 Save 应拒绝覆盖")
			}
			if after := mustReadFile(t, path); !bytes.Equal(before, after) {
				t.Errorf("Save 被拒绝后原损坏文件应保持不变")
			}
			if _, err := os.Stat(s.BackupDir()); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("损坏数据不应被写入每日备份（err=%v）", err)
			}
			assertNoTmp(t, path)
		})
	}
}

func TestInvalidInputDoesNotCreateBackup(t *testing.T) {
	s, path := newTestStore(t)
	now, _ := fixedClock(time.Date(2027, 2, 1, 8, 0, 0, 0, time.Local))
	s.now = func() time.Time { return *now }
	if err := s.Save(sampleData()); err != nil {
		t.Fatal(err)
	}
	before := mustReadFile(t, path)
	bad := sampleData()
	bad.Tasks[0].ProjectID = "ghost"
	if err := s.Save(bad); err == nil {
		t.Fatalf("非法数据 Save 应失败")
	}
	if got := mustBackups(t, s); len(got) != 0 {
		t.Errorf("非法数据保存失败时不应生成每日备份，实际 %d 份", len(got))
	}
	if after := mustReadFile(t, path); !bytes.Equal(before, after) {
		t.Errorf("非法数据保存失败后 data.json 不应变化")
	}
}

func TestSaveAbortsWhenDailyBackupFails(t *testing.T) {
	s, path := newTestStore(t)
	now, _ := fixedClock(time.Date(2027, 2, 2, 8, 0, 0, 0, time.Local))
	s.now = func() time.Time { return *now }
	if err := s.Save(sampleData()); err != nil {
		t.Fatal(err)
	}
	before := mustReadFile(t, path)

	// 用同名普通文件占住 backups 目录，使每日备份无法写入。
	if err := os.WriteFile(s.BackupDir(), []byte("blocked"), 0o644); err != nil {
		t.Fatalf("构造备份目录阻塞失败: %v", err)
	}
	next := sampleData()
	next.Tasks[0].Title = "不应写入"
	if err := s.Save(next); err == nil {
		t.Fatalf("每日备份失败时 Save 应中止")
	}
	if after := mustReadFile(t, path); !bytes.Equal(before, after) {
		t.Errorf("每日备份失败后 data.json 必须保持不变")
	}
	assertNoTmp(t, path)
}

func TestListBackupsSkipsCorruptAndForeignFilesWithoutDeleting(t *testing.T) {
	s, _ := newTestStore(t)
	now, _ := fixedClock(time.Date(2027, 3, 1, 12, 0, 0, 0, time.Local))
	s.now = func() time.Time { return *now }
	if err := s.Save(sampleData()); err != nil {
		t.Fatal(err)
	}
	if err := s.SnapshotBefore("导入前", sampleData()); err != nil {
		t.Fatal(err)
	}
	dir := s.BackupDir()
	corrupt := filepath.Join(dir, "kogyoku-daily-20270301-130000.000.json")
	truncated := filepath.Join(dir, "kogyoku-snapshot-20270301-130001.000.json")
	foreign := filepath.Join(dir, "manual.json")
	writeRawFile(t, corrupt, "broken")
	writeRawFile(t, truncated, `{"schema_version":1,"projects":[]}`)
	writeRawFile(t, foreign, string(mustReadFile(t, mustBackups(t, s)[0].Path)))

	list := mustBackups(t, s)
	if len(list) != 1 {
		t.Fatalf("只应列出 1 份有效托管备份，实际 %d: %v", len(list), list)
	}
	for _, p := range []string{corrupt, truncated, foreign} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("ListBackups 不应删除 %s: %v", p, err)
		}
	}

	// 备份目录不存在时返回空列表而不是错误。
	empty, _ := newTestStore(t)
	if got, err := empty.ListBackups(); err != nil || len(got) != 0 {
		t.Errorf("无备份目录时应返回空列表: %v %v", got, err)
	}
}

func TestInspectBackupAcceptsExportedJSONAndRejectsUnsafePaths(t *testing.T) {
	s, _ := newTestStore(t)
	data := sampleData()
	exported := filepath.Join(t.TempDir(), "小玉云笈-导出.json")
	if err := s.Backup(exported, data); err != nil {
		t.Fatalf("导出备份失败: %v", err)
	}
	info, parsed, err := InspectBackup(exported)
	if err != nil {
		t.Fatalf("InspectBackup 外部导出文件失败: %v", err)
	}
	if info.Kind != BackupKindExternal || info.Reason != "外部备份文件" {
		t.Errorf("外部备份类型 / 原因不符: %+v", info)
	}
	if info.Tasks != len(data.Tasks) || info.Done != 1 || info.Projects != len(data.Projects) || info.Size <= 0 {
		t.Errorf("外部备份数量预览不符: %+v", info)
	}
	if info.CreatedAt.IsZero() {
		t.Errorf("外部备份应回落文件修改时间")
	}
	if parsed.Tasks[0].Title != data.Tasks[0].Title {
		t.Errorf("外部备份数据读取不一致")
	}

	// 未安装 backup_meta 的普通 data.json 也能作为备份读取。
	if err := s.Save(data); err != nil {
		t.Fatalf("准备 data.json 失败: %v", err)
	}
	dataPath := filepath.Join(t.TempDir(), "data.json")
	writeRawFile(t, dataPath, string(mustReadFile(t, s.Path())))
	if info, _, err := InspectBackup(dataPath); err != nil || info.Kind != BackupKindExternal || info.Tasks != len(data.Tasks) {
		t.Errorf("普通 data.json 应可作为外部备份: %+v %v", info, err)
	}

	if _, _, err := InspectBackup(""); err == nil {
		t.Errorf("空路径应失败")
	}
	if _, _, err := InspectBackup(t.TempDir()); err == nil {
		t.Errorf("目录不应被当作备份")
	}
	if _, _, err := InspectBackup(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Errorf("不存在的文件应失败")
	}
	badFile := filepath.Join(t.TempDir(), "bad.json")
	writeRawFile(t, badFile, `{"schema_version":1,"tasks":"oops"}`)
	if _, err := ReadBackup(badFile); err == nil {
		t.Errorf("损坏的备份 JSON 应被拒绝")
	}
	// 读取失败不得修改原文件。
	if raw := string(mustReadFile(t, badFile)); raw != `{"schema_version":1,"tasks":"oops"}` {
		t.Errorf("ReadBackup 不应改动被检查的文件")
	}
}

func TestBackupFilesAreValidDataFiles(t *testing.T) {
	s, _ := newTestStore(t)
	now, _ := fixedClock(time.Date(2027, 4, 1, 9, 0, 0, 0, time.Local))
	s.now = func() time.Time { return *now }
	data := sampleData()
	data.Tasks[0].Note = "含备注与各种字段"
	if err := s.Save(data); err != nil {
		t.Fatal(err)
	}
	if err := s.SnapshotBefore("导入前", data); err != nil {
		t.Fatal(err)
	}
	for _, b := range mustBackups(t, s) {
		raw := mustReadFile(t, b.Path)
		if _, err := decodeData(raw); err != nil {
			t.Errorf("备份 %s 应可被 decodeData 解析: %v", b.Name, err)
		}
		// 直接作为另一个 Store 的 data.json 也必须能 Load，且不含额外的写回。
		copyPath := filepath.Join(t.TempDir(), "data.json")
		writeRawFile(t, copyPath, string(raw))
		loaded, err := New(copyPath).Load()
		if err != nil {
			t.Errorf("备份 %s 作为 data.json Load 失败: %v", b.Name, err)
			continue
		}
		if loaded.Tasks[0].Note != data.Tasks[0].Note {
			t.Errorf("备份 %s 作为数据文件读取后内容不一致", b.Name)
		}
	}
}

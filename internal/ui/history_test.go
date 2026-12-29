package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
)

// historyClick 点击指定文案并等待弹窗 / 列表动效稳定，避免断言撞上过渡帧。
func historyClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q 失败: %v\n当前文本: %v", label, err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
}

// historyOpenDialog 直接打开备份弹窗并等待入场动画结束。
func historyOpenDialog(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	a.openHistory()
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
}

// historyRowLabel 生成备份行的无障碍标签，与 historyBackupRow 保持一致。
func historyRowLabel(info store.BackupInfo, now time.Time) string {
	return "恢复备份：" + formatBackupTime(info.CreatedAt, now) + " · " + info.Reason
}

// historyFind 按原因查找一份备份；找不到时直接失败。
func historyFind(t *testing.T, st *store.Store, reason string) store.BackupInfo {
	t.Helper()
	list, err := st.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups 失败: %v", err)
	}
	for _, info := range list {
		if info.Reason == reason {
			return info
		}
	}
	t.Fatalf("未找到原因为 %q 的备份，现有 %d 份", reason, len(list))
	return store.BackupInfo{}
}

// historyTaskTitles 返回任务标题序列，便于比较恢复前后的内容。
func historyTaskTitles(d *model.Data) []string {
	out := make([]string, 0, len(d.Tasks))
	for _, task := range d.Tasks {
		out = append(out, task.Title)
	}
	return out
}

func historyDataWithTasks(titles ...string) *model.Data {
	d := model.DefaultData()
	base := testBase()
	for i, title := range titles {
		task := model.NewTask("t_history_"+string(rune('a'+i)), title, model.ProjectKogyokuFolio, model.TypeFeat, base.Add(time.Duration(i)*time.Minute))
		if i == len(titles)-1 && len(titles) > 1 {
			task.MarkDone(base.Add(10 * time.Minute))
		}
		d.Tasks = append(d.Tasks, task)
	}
	return d
}

func TestHistoryDialogListsAndRestoresAfterConfirm(t *testing.T) {
	a, st := newTestApp(t)
	// 当前机器（内存与磁盘）自启动关闭；备份里则记录为开启，恢复后必须保留本机当前设置。
	current := historyDataWithTasks("当前任务一", "当前任务二")
	current.Settings.AutoStart = false
	if err := st.Save(current); err != nil {
		t.Fatalf("写入当前数据失败: %v", err)
	}
	a.data = current.Clone()

	oldBackup := historyDataWithTasks("来自备份的任务A", "来自备份的任务B", "来自备份的任务C")
	oldBackup.Settings.AutoStart = true
	oldBackup.Settings.PageSize = 20
	oldBackup.Tasks[0].Note = "备份里的备注"
	if err := st.SnapshotBefore("导入前", oldBackup); err != nil {
		t.Fatalf("准备快照失败: %v", err)
	}
	// 写入数据目录中已经存在默认数据，首次 Save 前会生成一份每日自动备份。
	snapshot := historyFind(t, st, "导入前")
	daily := historyFind(t, st, store.BackupReasonDaily)

	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	historyOpenDialog(t, a, tt)

	if !tt.HasText("备份与恢复") || !tt.HasText("每日首次修改前自动备份") {
		t.Fatalf("备份弹窗标题或说明缺失: %v", tt.Texts())
	}
	if !tt.HasText("每日自动备份") || !tt.HasText("导入前") {
		t.Fatalf("备份列表应同时列出每日备份与导入前快照: %v", tt.Texts())
	}
	if !tt.HasText("任务 3 条（待办 2 · 已完成 1）") {
		t.Fatalf("列表应预览备份数量: %v", tt.Texts())
	}
	if !tt.HasText("来自备份的任务A") {
		t.Fatalf("列表应预览备份内容: %v", tt.Texts())
	}
	if !tt.HasText(formatBackupCounts(daily)) || !tt.HasText(formatBackupTime(daily.CreatedAt, tt.Now())) {
		t.Fatalf("未展示每日备份的时间与数量: %v", tt.Texts())
	}

	// 点击备份行进入二次确认；确认前不得改动任何数据，也不得新增备份。
	historyClick(t, tt, historyRowLabel(snapshot, tt.Now()))
	if !tt.HasText("确认恢复这份备份？") || !tt.HasText("确认恢复") || !tt.HasText("取消") {
		t.Fatalf("未进入恢复二次确认: %v", tt.Texts())
	}
	if !tt.HasText("恢复前") || !tt.HasText("开机自启动保留本机当前设置") {
		t.Fatalf("确认页应说明恢复前备份与自启动保留: %v", tt.Texts())
	}
	if !reflect.DeepEqual(historyTaskTitles(a.data), []string{"当前任务一", "当前任务二"}) {
		t.Fatalf("仅进入确认页就改动了内存数据: %v", historyTaskTitles(a.data))
	}
	if got, _ := st.ListBackups(); len(got) != 2 {
		t.Fatalf("仅进入确认页不应新增备份，实际 %d 份", len(got))
	}

	// 取消：回到列表，数据和备份都不变。
	historyClick(t, tt, "取消")
	if !tt.HasText("导入前") || tt.HasText("确认恢复这份备份？") {
		t.Fatalf("取消后应回到备份列表: %v", tt.Texts())
	}
	if !reflect.DeepEqual(historyTaskTitles(a.data), []string{"当前任务一", "当前任务二"}) {
		t.Fatalf("取消恢复不应改动数据: %v", historyTaskTitles(a.data))
	}
	if got, _ := st.ListBackups(); len(got) != 2 {
		t.Fatalf("取消恢复不应新增备份，实际 %d 份", len(got))
	}

	// 再次进入确认并真正恢复。
	historyClick(t, tt, historyRowLabel(snapshot, tt.Now()))
	historyClick(t, tt, "确认恢复")
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if a.historyOpen.Peek() {
		t.Fatalf("恢复成功后应关闭备份弹窗")
	}
	wantTitles := []string{"来自备份的任务A", "来自备份的任务B", "来自备份的任务C"}
	if !reflect.DeepEqual(historyTaskTitles(a.data), wantTitles) {
		t.Fatalf("恢复后的任务不符: %v", historyTaskTitles(a.data))
	}
	if a.data.Settings.AutoStart {
		t.Fatalf("恢复不应改写本机开机自启动设置")
	}
	if a.data.Settings.PageSize != 20 || a.data.Tasks[0].Note != "备份里的备注" {
		t.Fatalf("备份内容未完整恢复: page_size=%d note=%q", a.data.Settings.PageSize, a.data.Tasks[0].Note)
	}
	disk, err := st.Load()
	if err != nil {
		t.Fatalf("恢复后读取磁盘数据失败: %v", err)
	}
	if !reflect.DeepEqual(historyTaskTitles(disk), wantTitles) || disk.Settings.AutoStart {
		t.Fatalf("恢复结果未正确落盘或自启动被改写: %v auto=%v", historyTaskTitles(disk), disk.Settings.AutoStart)
	}

	// 恢复前必须先自动留存当前数据，且原备份保持不变。
	beforeRestore := historyFind(t, st, "恢复前")
	restoredBefore, err := store.ReadBackup(beforeRestore.Path)
	if err != nil {
		t.Fatalf("读取恢复前备份失败: %v", err)
	}
	if !reflect.DeepEqual(historyTaskTitles(restoredBefore), []string{"当前任务一", "当前任务二"}) || restoredBefore.Settings.AutoStart {
		t.Fatalf("恢复前备份应保存恢复前的数据与本机自启动设置: %v auto=%v", historyTaskTitles(restoredBefore), restoredBefore.Settings.AutoStart)
	}
	if got, _ := st.ListBackups(); len(got) != 3 {
		t.Fatalf("恢复后应有 3 份备份（每日、导入前、恢复前），实际 %d 份", len(got))
	}
	if again, err := store.ReadBackup(snapshot.Path); err != nil || !reflect.DeepEqual(historyTaskTitles(again), wantTitles) {
		t.Fatalf("恢复不应改写被使用的备份文件: %v %v", err, historyTaskTitles(again))
	}
}

func TestHistoryDialogReadOnlyNeverOverwritesCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	const corrupt = `{"schema_version":1,"tasks":[{"id":"broken"`
	if err := os.WriteFile(path, []byte(corrupt), 0o644); err != nil {
		t.Fatal(err)
	}
	st := store.New(path)
	if _, err := st.Load(); err == nil {
		t.Fatalf("损坏数据 Load 应失败")
	}

	// 在只读弹窗可读到的备份目录中放一份有效备份，用来验证「能查看、不能覆盖」。
	seed := store.New(filepath.Join(t.TempDir(), "seed", "data.json"))
	seedData := historyDataWithTasks("只读模式下不应出现的任务")
	if err := seed.Save(seedData); err != nil {
		t.Fatal(err)
	}
	if err := seed.SnapshotBefore("导入前", seedData); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.BackupDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(seed.BackupDir())
	if err != nil || len(entries) != 1 {
		t.Fatalf("准备备份目录失败: %v %v", entries, err)
	}
	raw, err := os.ReadFile(filepath.Join(seed.BackupDir(), entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(st.BackupDir(), entries[0].Name())
	if err := os.WriteFile(copied, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	info := historyFind(t, st, "导入前")

	a := New(st, model.DefaultData(), errors.New("模拟读取失败"))
	if !a.readOnly {
		t.Fatalf("读取失败时应进入只读临时模式")
	}
	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	historyOpenDialog(t, a, tt)

	if !tt.HasText("只读临时模式") || !tt.HasText("不会用备份覆盖") {
		t.Fatalf("只读模式应在弹窗内明确提示不会覆盖原文件: %v", tt.Texts())
	}
	if !tt.HasText("导入前") {
		t.Fatalf("只读模式仍应能查看备份列表: %v", tt.Texts())
	}
	// 选择备份进入确认页，再点确认：必须被拒绝，且不得产生恢复前备份。
	historyClick(t, tt, historyRowLabel(info, tt.Now()))
	if !tt.HasText("确认恢复这份备份？") || !tt.HasText("只读临时模式") {
		t.Fatalf("只读模式确认页应保留警告: %v", tt.Texts())
	}
	historyClick(t, tt, "确认恢复")

	if got := string(mustReadHistoryFile(t, path)); got != corrupt {
		t.Fatalf("只读模式不得改写损坏的原数据文件: %q", got)
	}
	if got, _ := st.ListBackups(); len(got) != 1 {
		t.Fatalf("只读模式不得新增恢复前备份，实际 %d 份", len(got))
	}
	if len(a.data.Tasks) != 0 {
		t.Fatalf("只读模式恢复被拒绝后内存数据不应被替换: %v", historyTaskTitles(a.data))
	}
	if !a.historyOpen.Peek() {
		t.Fatalf("恢复被拒绝后弹窗应保留并展示原因")
	}
	// 从文件恢复入口在只读模式同样不弹出选择器。
	called := false
	origPicker := openBackupFilePicker
	openBackupFilePicker = func(*mygo.Window) (string, error) { called = true; return copied, nil }
	defer func() { openBackupFilePicker = origPicker }()
	historyClick(t, tt, "取消")
	if !tt.HasText("从文件恢复…") {
		t.Fatalf("取消后应回到列表: %v", tt.Texts())
	}
	historyClick(t, tt, "从文件恢复…")
	if called || !a.historyOpen.Peek() {
		t.Fatalf("只读模式不应进入文件恢复流程: called=%v open=%v", called, a.historyOpen.Peek())
	}
	historyClick(t, tt, "关闭")
	if a.historyOpen.Peek() {
		t.Fatalf("点击关闭应退出备份弹窗")
	}
	if got := string(mustReadHistoryFile(t, path)); got != corrupt {
		t.Fatalf("只读模式整个流程都不得改写损坏文件: %q", got)
	}
}

func mustReadHistoryFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return raw
}

func TestHistoryRestoreFromChosenFile(t *testing.T) {
	a, st := newTestApp(t)
	// 当前数据是默认数据（0 条任务，自启动关闭）。
	exported := historyDataWithTasks("外部备份任务一", "外部备份任务二")
	exported.Settings.AutoStart = true
	exportPath := filepath.Join(t.TempDir(), "小玉云笈-手工备份.json")
	if err := st.Backup(exportPath, exported); err != nil {
		t.Fatalf("准备外部备份文件失败: %v", err)
	}
	exportRaw := mustReadHistoryFile(t, exportPath)
	invalidPath := filepath.Join(t.TempDir(), "损坏备份.json")
	if err := os.WriteFile(invalidPath, []byte(`{"schema_version":99}`), 0o644); err != nil {
		t.Fatal(err)
	}

	origPicker := openBackupFilePicker
	defer func() { openBackupFilePicker = origPicker }()
	pickPath := ""
	openBackupFilePicker = func(*mygo.Window) (string, error) { return pickPath, nil }

	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	historyOpenDialog(t, a, tt)
	if !tt.HasText("还没有可恢复的备份") {
		t.Fatalf("尚无备份时应显示空状态: %v", tt.Texts())
	}

	// 损坏的外部文件：留在列表并显示原因，不改数据、不建备份。
	pickPath = invalidPath
	historyClick(t, tt, "从文件恢复…")
	if !tt.HasText("无法使用该文件恢复") || !tt.HasText("还没有可恢复的备份") {
		t.Fatalf("损坏的外部备份应被拒绝并说明原因: %v", tt.Texts())
	}
	if got, _ := st.ListBackups(); len(got) != 0 {
		t.Fatalf("无效的外部文件不应产生备份: %d", len(got))
	}

	// 合法外部文件：先进入确认页，取消后回到列表。
	pickPath = exportPath
	historyClick(t, tt, "从文件恢复…")
	if !tt.HasText("确认恢复这份备份？") || !tt.HasText("外部备份文件") || !tt.HasText("小玉云笈-手工备份.json") {
		t.Fatalf("外部备份确认页信息不完整: %v", tt.Texts())
	}
	if !tt.HasText("外部备份任务一") || !tt.HasText("任务 2 条（待办 1 · 已完成 1）") {
		t.Fatalf("外部备份应预览内容与数量: %v", tt.Texts())
	}
	historyClick(t, tt, "取消")
	if len(a.data.Tasks) != 0 {
		t.Fatalf("取消外部恢复不应改动数据: %v", historyTaskTitles(a.data))
	}
	if got, _ := st.ListBackups(); len(got) != 0 {
		t.Fatalf("取消外部恢复不应新增备份: %d", len(got))
	}

	// 再次选择并确认恢复。
	historyClick(t, tt, "从文件恢复…")
	historyClick(t, tt, "确认恢复")
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if a.historyOpen.Peek() {
		t.Fatalf("外部恢复成功后应关闭弹窗")
	}
	want := []string{"外部备份任务一", "外部备份任务二"}
	if !reflect.DeepEqual(historyTaskTitles(a.data), want) {
		t.Fatalf("外部备份任务未恢复: %v", historyTaskTitles(a.data))
	}
	if a.data.Settings.AutoStart {
		t.Fatalf("外部备份恢复不得打开本机自启动")
	}
	disk, err := st.Load()
	if err != nil || !reflect.DeepEqual(historyTaskTitles(disk), want) || disk.Settings.AutoStart {
		t.Fatalf("外部备份恢复结果未正确落盘: %v %v auto=%v", historyTaskTitles(disk), err, disk.Settings.AutoStart)
	}
	beforeRestore := historyFind(t, st, "恢复前")
	if beforeRestore.Kind != store.BackupKindSnapshot || beforeRestore.Tasks != 0 {
		t.Fatalf("外部恢复前应先备份当前数据: %+v", beforeRestore)
	}
	if got := mustReadHistoryFile(t, exportPath); string(got) != string(exportRaw) {
		t.Fatalf("恢复过程不应改写用户选择的备份文件")
	}
}

func TestApplyHistoryRestoreAbortsWhenPreRestoreBackupFails(t *testing.T) {
	a, st := newTestApp(t)
	current := historyDataWithTasks("恢复失败前的当前任务")
	if err := st.Save(current); err != nil {
		t.Fatal(err)
	}
	a.data = current.Clone()
	targetData := historyDataWithTasks("不应恢复进去的任务")
	if err := st.SnapshotBefore("导入前", targetData); err != nil {
		t.Fatal(err)
	}
	info := historyFind(t, st, "导入前")
	inspected, data, err := store.InspectBackup(info.Path)
	if err != nil {
		t.Fatal(err)
	}
	target := &historyTarget{Info: inspected, Data: data}

	// 把备份目录挪走并用同名普通文件占位，使恢复前快照无法写入。
	backupsDir := st.BackupDir()
	savedDir := backupsDir + "-saved"
	if err := os.Rename(backupsDir, savedDir); err != nil {
		t.Fatalf("移动备份目录失败: %v", err)
	}
	if err := os.WriteFile(backupsDir, []byte("blocked"), 0o644); err != nil {
		t.Fatal(err)
	}

	msg := a.applyHistoryRestore(target)
	if !strings.Contains(msg, "恢复前自动备份失败") {
		t.Fatalf("恢复前备份失败时应中止恢复，得到提示: %q", msg)
	}
	if !reflect.DeepEqual(historyTaskTitles(a.data), []string{"恢复失败前的当前任务"}) {
		t.Fatalf("恢复被中止后内存数据不应变化: %v", historyTaskTitles(a.data))
	}
	disk, err := st.Load()
	if err != nil || !reflect.DeepEqual(historyTaskTitles(disk), []string{"恢复失败前的当前任务"}) {
		t.Fatalf("恢复被中止后磁盘数据不应变化: %v %v", historyTaskTitles(disk), err)
	}
}

func TestHistoryDialogFitsMinimumWindow(t *testing.T) {
	a, st := newTestApp(t)
	seed := historyDataWithTasks("最小窗口预览任务")
	for i := 0; i < 8; i++ {
		if err := st.SnapshotBefore(fmt.Sprintf("批量删除前 %d", i), seed); err != nil {
			t.Fatalf("准备第 %d 份快照失败: %v", i, err)
		}
	}
	// 主窗口最小尺寸 720 × 480：弹窗、列表底部按钮与确认按钮都必须完整落在窗口内。
	tt := ui.NewTesterWith(a.View, 720, 480, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	historyOpenDialog(t, a, tt)

	inside := func(label string) {
		t.Helper()
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("最小窗口下找不到 %q: %v", label, tt.Texts())
		}
		if rect.X < 0 || rect.Y < 0 || rect.X+rect.W > 720.5 || rect.Y+rect.H > 480.5 {
			t.Fatalf("最小窗口下 %q 超出窗口: %+v", label, rect)
		}
	}
	inside("关闭")
	inside("从文件恢复…")

	list, err := st.ListBackups()
	if err != nil || len(list) != 8 {
		t.Fatalf("应有 8 份快照: %d %v", len(list), err)
	}
	historyClick(t, tt, historyRowLabel(list[0], tt.Now()))
	if !tt.HasText("确认恢复这份备份？") {
		t.Fatalf("最小窗口下未能进入确认页: %v", tt.Texts())
	}
	inside("取消")
	inside("确认恢复")
	historyClick(t, tt, "取消")
	historyClick(t, tt, "关闭")
	if a.historyOpen.Peek() {
		t.Fatalf("最小窗口下应能正常关闭弹窗")
	}
}

func TestHistoryFormattingHelpers(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local)
	if got := formatBackupTime(time.Date(2026, 12, 28, 14, 3, 4, 0, time.Local), now); got != "12月28日 14:03:04" {
		t.Errorf("同年备份时间 = %q", got)
	}
	if got := formatBackupTime(time.Date(2025, 1, 2, 3, 4, 5, 0, time.Local), now); got != "2025年1月2日 03:04:05" {
		t.Errorf("跨年备份时间 = %q", got)
	}
	if got := formatBackupTime(time.Time{}, now); got != "时间未知" {
		t.Errorf("零值时间 = %q", got)
	}

	info := store.BackupInfo{Tasks: 5, Done: 2, Trash: 1, Projects: 3, Releases: 2, Preview: []string{"甲", "乙"}}
	if got := formatBackupCounts(info); got != "任务 5 条（待办 3 · 已完成 2） · 回收站 1 · 项目 3 个 · 更新日志 2 条" {
		t.Errorf("数量摘要 = %q", got)
	}
	if got := formatBackupPreview(info); got != "内容预览：甲 / 乙" {
		t.Errorf("预览摘要 = %q", got)
	}
	if got := formatBackupPreview(store.BackupInfo{}); got != "内容预览：没有待办需求" {
		t.Errorf("空预览 = %q", got)
	}
	if got := clipBackupReason("  批量删除前  ", 14); got != "批量删除前" {
		t.Errorf("短原因不应截断: %q", got)
	}
	if got := clipBackupReason("这是一个非常非常非常非常长的自定义原因", 8); got != "这是一个非常非常…" {
		t.Errorf("长原因截断 = %q", got)
	}
}

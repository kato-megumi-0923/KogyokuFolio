package ui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
)

// testBase 是测试器中虚拟时钟的起点，固定在本地时区的上午 9 点，保证结果与运行日期无关。
func testBase() time.Time {
	return time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
}

// newTestApp 在临时目录创建真实 JSON 存储并加载默认数据，返回界面应用与存储句柄。
func newTestApp(t *testing.T) (*App, *store.Store) {
	t.Helper()
	st := store.New(filepath.Join(t.TempDir(), "data.json"))
	data, err := st.Load()
	if err != nil {
		t.Fatalf("初始化临时数据失败: %v", err)
	}
	return New(st, data, nil), st
}

// seedTask 直接向应用内存追加一条任务（测试列表筛选、排序与分页时使用）。
func seedTask(a *App, id, title, projectID string, typ model.TaskType, status model.TaskStatus, createdAt int64, dueAt, completedAt *int64) {
	task := model.Task{
		ID: id, Title: title, ProjectID: projectID, Type: typ, Status: status,
		CreatedAt: createdAt, DueAt: dueAt, CompletedAt: completedAt,
	}
	a.data.Tasks = append(a.data.Tasks, task)
}

func int64p(v int64) *int64 { return &v }

func TestFormatRemaining(t *testing.T) {
	base := testBase()
	cases := []struct {
		name string
		due  time.Time
		want string
	}{
		{"三十秒后", base.Add(25 * time.Second), "25 秒后"},
		{"三十分钟后", base.Add(30 * time.Minute), "30 分钟后"},
		{"一小时半后", base.Add(90 * time.Minute), "1 小时 30 分后"},
		{"整两小时后", base.Add(2 * time.Hour), "2 小时后"},
		{"已到点", base.Add(-20 * time.Second), "已到点"},
		{"逾期五分钟", base.Add(-5 * time.Minute), "已逾期 5 分钟"},
		{"逾期两小时十分", base.Add(-130 * time.Minute), "已逾期 2 小时 10 分"},
		{"明天展示日期", base.Add(25 * time.Hour), "12月28日 10:00"},
		{"后天展示日期", base.Add(47 * time.Hour), "12月29日 08:00"},
	}
	for _, tc := range cases {
		if got := formatRemaining(tc.due, base); got != tc.want {
			t.Errorf("%s: formatRemaining = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFormatClockMinute(t *testing.T) {
	base := testBase()
	if got := formatClockMinute(base.Add(-10*time.Minute).UnixMilli(), base); got != "08:50" {
		t.Errorf("同日完成时间 = %q, want 08:50", got)
	}
	if got := formatClockMinute(base.Add(25*time.Hour).UnixMilli(), base); got != "12月28日 10:00" {
		t.Errorf("跨日完成时间 = %q, want 12月28日 10:00", got)
	}
	nextYear := time.Date(2027, 1, 2, 8, 5, 0, 0, time.Local)
	if got := formatClockMinute(nextYear.UnixMilli(), base); got != "2027年1月2日 08:05" {
		t.Errorf("跨年完成时间 = %q", got)
	}
}

func TestResolveComposerDue(t *testing.T) {
	a := New(nil, model.DefaultData(), nil)
	base := testBase()

	check := func(key string, now time.Time, want *time.Time) {
		t.Helper()
		a.dueKey = key
		got := a.resolveComposerDue(now)
		switch {
		case want == nil && got != nil:
			t.Errorf("%s: 期望不设提醒，实际 %v", key, got)
		case want != nil && (got == nil || !got.Equal(*want)):
			t.Errorf("%s: 期望 %v，实际 %v", key, want, got)
		}
	}

	check("30m", base, func() *time.Time { v := base.Add(30 * time.Minute); return &v }())
	check("2h", base, func() *time.Time { v := base.Add(2 * time.Hour); return &v }())
	check("today20", base, func() *time.Time { v := time.Date(2026, 12, 27, 20, 0, 0, 0, time.Local); return &v }())
	// 已过今天 20:00 时顺延到明天 20:00。
	late := time.Date(2026, 12, 27, 21, 15, 0, 0, time.Local)
	check("today20", late, func() *time.Time { v := time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local); return &v }())
	check("tomorrow10", base, func() *time.Time { v := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local); return &v }())
	check("none", base, nil)

	custom := time.Date(2027, 1, 5, 14, 30, 0, 0, time.Local)
	a.customDue = &custom
	check("custom", base, &custom)
}

func TestPageNumbers(t *testing.T) {
	cases := []struct {
		cur, total int
		want       []int
	}{
		{1, 1, []int{1}},
		{3, 5, []int{1, 2, 3, 4, 5}},
		{1, 12, []int{1, 2, 0, 12}},
		{6, 12, []int{1, 0, 5, 6, 7, 0, 12}},
		{12, 12, []int{1, 0, 11, 12}},
	}
	for _, tc := range cases {
		if got := pageNumbers(tc.cur, tc.total); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("pageNumbers(%d,%d) = %v, want %v", tc.cur, tc.total, got, tc.want)
		}
	}
}

func TestReadOnlyModeNeverWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	st := store.New(path)
	a := New(st, model.DefaultData(), errors.New("模拟读取失败"))
	a.draftSig.Set("只读模式下的一条需求")
	a.submitDraft()
	if len(a.data.Tasks) != 1 {
		t.Fatalf("只读临时模式仍应允许内存中录入，实际任务数 %d", len(a.data.Tasks))
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("只读模式不应写出数据文件，stat err = %v", err)
	}
	a.Flush()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Flush 也不应在只读模式下写出数据文件，stat err = %v", err)
	}
}

// TestMainWindowFlow 用 MyGo 测试器跑通主窗口的核心交互闭环：
// 速录 → 完成 → 已完成筛选与复制更新日志 → 撤回 → 展开备注并自动保存 → 搜索与类型筛选。
func TestMainWindowFlow(t *testing.T) {
	base := testBase()
	a, st := newTestApp(t)
	tt := ui.NewTesterWith(func() { a.View() }, 880, 610, ui.TesterOptions{Now: base})

	// 1. 标题只显示中文「小玉云笈」，初始为空状态。
	if !tt.HasText("小玉云笈") {
		t.Fatalf("未找到标题「小玉云笈」，当前文本: %v", tt.Texts())
	}
	if !tt.HasText("全部待办") || !tt.HasText("云笈里暂时空空如也") {
		t.Fatalf("初始界面缺少全部待办标题或空状态，当前文本: %v", tt.Texts())
	}

	// 2. 速录：聚焦标题输入框、键入并回车，默认 30 分钟后提醒、项目为小玉工具箱、类型为新功能。
	const title = "修复侧栏选中态在深色主题下的对比度"
	if err := tt.Focus("新需求标题"); err != nil {
		t.Fatalf("聚焦速录输入框失败: %v", err)
	}
	tt.Type(title)
	before := a.now()
	if err := tt.Click("录入"); err != nil {
		t.Fatalf("点击录入失败: %v", err)
	}
	if len(a.data.Tasks) != 1 {
		t.Fatalf("速录后应有 1 条任务，实际 %d", len(a.data.Tasks))
	}
	task := a.data.Tasks[0]
	if task.Title != title || task.ProjectID != model.ProjectKogyokuBox || task.Type != model.TypeFeat || task.Status != model.StatusTodo {
		t.Fatalf("速录字段不符合默认值: %+v", task)
	}
	if task.DueAt == nil {
		t.Fatal("默认提醒应为 30 分钟后，但 DueAt 为空")
	}
	if d := time.UnixMilli(*task.DueAt).Sub(before.Add(30 * time.Minute)); d < 0 || d > 2*time.Second {
		t.Errorf("默认提醒时间偏差过大: due=%v before=%v", time.UnixMilli(*task.DueAt), before)
	}
	if a.draftSig.Peek() != "" {
		t.Errorf("录入后输入框应清空，实际 %q", a.draftSig.Peek())
	}
	if !tt.HasText(title) || !tt.HasText("30 分钟后") || !tt.HasText("小玉工具箱") {
		t.Fatalf("录入后列表缺少任务卡片内容: %v", tt.Texts())
	}
	if loaded, err := st.Load(); err != nil || len(loaded.Tasks) != 1 || loaded.Tasks[0].Title != title {
		t.Fatalf("速录未原子落盘: err=%v loaded=%+v", err, loaded)
	}
	if !tt.HasText("共 1 条 · 第 1 / 1 页") {
		t.Errorf("翻页摘要未更新: %v", tt.Texts())
	}

	// 3. 完成立即落盘，红勾绘制、停留后再退场。
	if err := tt.Click("标记完成：" + title); err != nil {
		t.Fatalf("点击完成勾选框失败: %v", err)
	}
	tt.Advance(500 * time.Millisecond)
	if got := a.data.Tasks[0]; !got.IsDone() || got.CompletedAt == nil {
		t.Fatalf("完成动画后任务应为已完成并带完成时间: %+v", got)
	}
	if tt.HasText(title) {
		t.Errorf("完成后任务不应继续出现在全部待办列表中")
	}
	if !tt.HasText("共 0 条 · 第 1 / 1 页") {
		t.Errorf("完成后列表条数应为 0: %v", tt.Texts())
	}
	if loaded, _ := st.Load(); len(loaded.Tasks) != 1 || !loaded.Tasks[0].IsDone() {
		t.Fatalf("完成状态未落盘: %+v", loaded.Tasks)
	}

	// 4. 已完成筛选：切换视图后显示完成时间与复制更新日志按钮。
	if err := tt.Click("已完成（1 项）"); err != nil {
		t.Fatalf("切换到已完成视图失败: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	if !tt.HasText("已完成归档") || !tt.HasText(title) || !tt.HasText("复制为更新日志") {
		t.Fatalf("已完成视图内容不完整: %v", tt.Texts())
	}
	if err := tt.Click("复制为更新日志"); err != nil {
		t.Fatalf("点击复制更新日志失败: %v", err)
	}
	if got := tt.Clipboard(); got != "- [小玉工具箱] "+title {
		t.Errorf("更新日志剪贴板 = %q", got)
	}
	if !tt.HasText("已复制 1 条更新日志到剪贴板") {
		t.Errorf("未出现复制成功轻提示: %v", tt.Texts())
	}
	tt.Advance(2500 * time.Millisecond)

	// 5. 撤回：再次点击勾选框，动画结束后回到待办。
	if err := tt.Click("撤回到待办：" + title); err != nil {
		t.Fatalf("点击撤回到待办失败: %v", err)
	}
	tt.Advance(500 * time.Millisecond)
	if got := a.data.Tasks[0]; got.IsDone() || got.CompletedAt != nil {
		t.Fatalf("撤回后任务应回到待办且清空完成时间: %+v", got)
	}
	if !tt.HasText("还没有已归档的需求") {
		t.Errorf("撤回后已完成视图应为空状态: %v", tt.Texts())
	}

	// 6. 回到全部待办，点击需求标题弹出详情卡片，在卡片内编辑备注并按防抖 / Ctrl+Enter 保存。
	if err := tt.Click("全部待办（1 项）"); err != nil {
		t.Fatalf("切换回全部待办失败: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	if err := tt.Click(title); err != nil {
		t.Fatalf("点击需求标题打开详情卡片失败: %v", err)
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("备注与实现思路") || tt.HasExactText("需求详情") || tt.HasText("备注停顿后自动保存到本地") {
		t.Fatalf("详情卡片未弹出: %v", tt.Texts())
	}
	if _, ok := tt.Find("关闭详情"); !ok {
		t.Fatalf("详情卡片缺少关闭按钮: %v", tt.Texts())
	}
	if err := tt.Focus("备注：" + title); err != nil {
		t.Fatalf("聚焦备注输入框失败: %v", err)
	}
	const note = "internal/ui/list.go 第 120 行，选中白卡描边在深色下偏暗，改为 surface 底。"
	tt.Type(note)
	if !tt.HasExactText("保存中…") {
		t.Fatal("备注尚未落盘时状态错误", tt.Texts())
	}
	if a.data.Tasks[0].Note != note {
		t.Fatalf("备注未即时写入内存: %q", a.data.Tasks[0].Note)
	}
	tt.Advance(700 * time.Millisecond)
	if !tt.HasExactText("已保存") || !tt.Focused("备注："+title) {
		t.Fatal("保存状态或焦点错误", tt.Texts())
	}
	if loaded, _ := st.Load(); loaded.Tasks[0].Note != note {
		t.Fatalf("备注防抖后未落盘: %q", loaded.Tasks[0].Note)
	}

	// Ctrl+Enter 立即保存路径：再追加一段文字后直接提交，不等待防抖。
	tt.Type("（已复核）")
	tt.Key(ui.Ctrl, ui.KeyEnter)
	if loaded, _ := st.Load(); loaded.Tasks[0].Note != note+"（已复核）" {
		t.Fatalf("备注 Ctrl+Enter 未立即保存: %q", loaded.Tasks[0].Note)
	}
	// 关闭详情卡片后恢复主界面交互。
	if err := tt.Click("关闭详情"); err != nil {
		t.Fatalf("关闭详情卡片失败: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.HasText("需求详情") {
		t.Fatalf("关闭后详情卡片仍显示: %v", tt.Texts())
	}

	// 7. 搜索：按标题 / 备注实时过滤，并提供清空按钮。
	if err := tt.Focus("搜索需求"); err != nil {
		t.Fatalf("聚焦搜索框失败: %v", err)
	}
	tt.Type("完全不存在的关键词")
	if !tt.HasText("没有匹配当前筛选条件的需求") {
		t.Fatalf("搜索无结果时应显示空状态: %v", tt.Texts())
	}
	if err := tt.Click("清空搜索"); err != nil {
		t.Fatalf("点击清空搜索失败: %v", err)
	}
	if !tt.HasText(title) {
		t.Fatalf("清空搜索后应恢复列表: %v", tt.Texts())
	}
	// 搜索同时匹配备注内容（清空按钮点击后焦点会离开输入框，需要重新聚焦）。
	if err := tt.Focus("搜索需求"); err != nil {
		t.Fatalf("重新聚焦搜索框失败: %v", err)
	}
	tt.Type("已复核")
	if !tt.HasText(title) {
		t.Errorf("搜索应匹配备注内容，当前文本: %v", tt.Texts())
	}
	if err := tt.Click("清空搜索"); err != nil {
		t.Fatalf("再次清空搜索失败: %v", err)
	}

	// 8. 类型筛选：切到 Bug 时无结果，切回全部恢复。
	if err := tt.Click("Bug类型筛选"); err != nil {
		t.Fatalf("点击 Bug 类型筛选失败: %v", err)
	}
	if !tt.HasText("没有匹配当前筛选条件的需求") {
		t.Errorf("Bug 筛选下应无结果: %v", tt.Texts())
	}
	if err := tt.Click("全部类型筛选"); err != nil {
		t.Fatalf("点击全部类型筛选失败: %v", err)
	}
	if !tt.HasText(title) {
		t.Errorf("恢复全部类型后应显示任务: %v", tt.Texts())
	}

	// 9. 主题切换：顶栏胶囊切到深色并落盘，再切回浅色。
	if err := tt.Click("切换主题"); err != nil {
		t.Fatalf("点击主题切换失败: %v", err)
	}
	if !a.dark || a.data.Settings.Theme != model.ThemeDark {
		t.Fatalf("切换后应为深色主题: dark=%v theme=%q", a.dark, a.data.Settings.Theme)
	}
	if loaded, _ := st.Load(); loaded.Settings.Theme != model.ThemeDark {
		t.Fatalf("主题偏好未落盘: %q", loaded.Settings.Theme)
	}
	if !tt.HasText("浅色") {
		t.Errorf("深色模式下顶栏切换按钮应显示「浅色」: %v", tt.Texts())
	}
	if err := tt.Click("切换主题"); err != nil {
		t.Fatalf("再次点击主题切换失败: %v", err)
	}
	if a.dark || a.data.Settings.Theme != model.ThemeLight {
		t.Fatalf("再次切换后应回到浅色主题: dark=%v theme=%q", a.dark, a.data.Settings.Theme)
	}
}

// TestUrgentViewFiltering 验证「即将到期」筛选：只展示待办中 1 小时内到期或已逾期的条目，并按提醒时间升序。
func TestUrgentViewFiltering(t *testing.T) {
	base := testBase()
	a, _ := newTestApp(t)
	now := base.UnixMilli()
	seedTask(a, "t_1", "已逾期十分钟", model.ProjectKogyokuBox, model.TypeBug, model.StatusTodo, now-5000, int64p(now-10*60*1000), nil)
	seedTask(a, "t_2", "四十分钟后到期", model.ProjectKogyokuFolio, model.TypeFeat, model.StatusTodo, now-4000, int64p(now+40*60*1000), nil)
	seedTask(a, "t_3", "三小时后到期", model.ProjectKogyokuBox, model.TypeOpt, model.StatusTodo, now-3000, int64p(now+3*60*60*1000), nil)
	seedTask(a, "t_4", "没有提醒的需求", model.ProjectMisc, model.TypeFeat, model.StatusTodo, now-2000, nil, nil)
	seedTask(a, "t_5", "已经完成但已逾期", model.ProjectKogyokuBox, model.TypeBug, model.StatusDone, now-1000, int64p(now-60*1000), int64p(now-500))

	tt := ui.NewTesterWith(func() { a.View() }, 880, 610, ui.TesterOptions{Now: base})
	if !tt.HasText("共 4 条 · 第 1 / 1 页") {
		t.Fatalf("全部待办应显示 4 条待办: %v", tt.Texts())
	}
	if err := tt.Click("即将到期（2 项）"); err != nil {
		t.Fatalf("切换到即将到期失败: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	if !tt.HasText("已逾期十分钟") || !tt.HasText("四十分钟后到期") {
		t.Fatalf("即将到期视图缺少临期 / 逾期条目: %v", tt.Texts())
	}
	if tt.HasText("三小时后到期") || tt.HasText("没有提醒的需求") || tt.HasText("已经完成但已逾期") {
		t.Errorf("即将到期视图不应包含非临期条目: %v", tt.Texts())
	}
	if !tt.HasText("已逾期 10 分钟") || !tt.HasText("40 分钟后") {
		t.Errorf("相对时间标签不符合预期: %v", tt.Texts())
	}
	if !tt.HasText("共 2 条 · 第 1 / 1 页") {
		t.Errorf("即将到期摘要应为 2 条: %v", tt.Texts())
	}
}

// TestPaginationAndPageSize 验证每页 10 条的分页、上一页 / 下一页切换与每页条数切换。
func TestPaginationAndPageSize(t *testing.T) {
	base := testBase()
	now := base.UnixMilli()
	a, st := newTestApp(t)
	// 预置 12 条无提醒待办，创建时间递增使最新录入的排在前面。
	for i := 1; i <= 12; i++ {
		title := "分页需求-" + string(rune('A'+i-1))
		seedTask(a, "t_"+string(rune('a'+i-1)), title, model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, now+int64(i)*1000, nil, nil)
	}
	// 顺便验证「切换项目 / 筛选时回到第 1 页」：切到项目卷宗前先停在第 2 页。
	tt := ui.NewTesterWith(func() { a.View() }, 880, 610, ui.TesterOptions{Now: base})
	if !tt.HasText("共 12 条 · 第 1 / 2 页") {
		t.Fatalf("分页摘要不正确: %v", tt.Texts())
	}
	if !tt.HasText("分页需求-L") || tt.HasText("分页需求-A") {
		t.Errorf("第 1 页应只展示最新的 10 条: %v", tt.Texts())
	}
	if err := tt.Click("下一页"); err != nil {
		t.Fatalf("点击下一页失败: %v", err)
	}
	if !tt.HasText("共 12 条 · 第 2 / 2 页") {
		t.Fatalf("翻到第 2 页后摘要不正确: %v", tt.Texts())
	}
	if !tt.HasText("分页需求-A") || tt.HasText("分页需求-L") {
		t.Errorf("第 2 页应展示最早的 2 条: %v", tt.Texts())
	}
	if err := tt.Click("上一页"); err != nil {
		t.Fatalf("点击上一页失败: %v", err)
	}
	if !tt.HasText("共 12 条 · 第 1 / 2 页") {
		t.Fatalf("返回第 1 页失败: %v", tt.Texts())
	}

	// 切换每页条数：点击「10 条 / 页」胶囊，在浮层里选 20 条 / 页，全部条目落到同一页并写入设置。
	if err := tt.Click("10 条 / 页"); err != nil {
		t.Fatalf("打开发条数下拉失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("20 条 / 页"); err != nil {
		t.Fatalf("选择 20 条 / 页失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("共 12 条 · 第 1 / 1 页") {
		t.Fatalf("切换 20 条 / 页后应只有 1 页: %v", tt.Texts())
	}
	if a.data.Settings.PageSize != 20 {
		t.Errorf("每页条数未写入设置: %d", a.data.Settings.PageSize)
	}
	if loaded, _ := st.Load(); loaded.Settings.PageSize != 20 {
		t.Errorf("每页条数设置未落盘: %d", loaded.Settings.PageSize)
	}
	if !tt.HasText("分页需求-A") || !tt.HasText("分页需求-L") {
		t.Errorf("20 条 / 页应同时展示首尾条目: %v", tt.Texts())
	}
}

// TestComposerPopoversAndCustomDue 验证速录面板的项目 / 类型 / 提醒下拉，以及自定义日期时间录入。
func TestComposerPopoversAndCustomDue(t *testing.T) {
	base := testBase()
	a, st := newTestApp(t)
	tt := ui.NewTesterWith(func() { a.View() }, 880, 610, ui.TesterOptions{Now: base})

	// 所属项目：从弹出浮层里选「小玉云笈」。
	if err := tt.Click("项目：小玉工具箱"); err != nil {
		t.Fatalf("打开项目下拉失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("小玉云笈"); err != nil {
		t.Fatalf("选择项目「小玉云笈」失败: %v", err)
	}
	tt.Frame()
	if a.composerProject != model.ProjectKogyokuFolio {
		t.Fatalf("速录项目应切到小玉云笈，实际 %q", a.composerProject)
	}

	// 需求类型：选择「Bug 修复」。
	if err := tt.Click("类型：新功能"); err != nil {
		t.Fatalf("打开类型下拉失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Bug 修复"); err != nil {
		t.Fatalf("选择 Bug 修复失败: %v", err)
	}
	tt.Frame()
	if a.composerType != model.TypeBug {
		t.Fatalf("速录类型应为 Bug，实际 %q", a.composerType)
	}

	// 提醒时间：选择「自定义日期时间…」，填写日期与时间后确认，再录入任务核对 dueAt。
	if err := tt.Click("提醒：30 分钟后"); err != nil {
		t.Fatalf("打开提醒下拉失败: %v", err)
	}
	tt.Frame()
	if err := tt.Click("自定义日期时间…"); err != nil {
		t.Fatalf("选择自定义日期时间失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("自定义提醒") {
		t.Fatalf("自定义日期时间选择面板未展开: %v", tt.Texts())
	}
	// DateTimePicker 首次展开应预填一小时后的时间（虚拟时钟 09:00 → 10:00，精确到分钟）。
	if got, want := a.customDueAt.Peek(), time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local); !got.Equal(want) {
		t.Fatalf("自定义提醒应预填一小时后 %v，实际 %v", want, got)
	}
	// 日期与时间输入由 CrychicUI datetime.DateTimePicker 绑定到 customDueAt 信号，
	// 这里直接写入选定值，验证确认后的状态与录入落盘链路。
	wantDue := time.Date(2027, 1, 2, 10, 30, 0, 0, time.Local)
	a.customDueAt.Set(wantDue)
	tt.Frame()
	if err := tt.Click("确定"); err != nil {
		t.Fatalf("点击确定自定义提醒失败: %v", err)
	}
	tt.Frame()
	if a.dueKey != "custom" || a.customDue == nil || !a.customDue.Equal(wantDue) {
		t.Fatalf("自定义提醒未生效: key=%q due=%v", a.dueKey, a.customDue)
	}
	if !tt.HasText("提醒：2027-01-02 10:30") {
		t.Errorf("提醒胶囊未展示自定义时间: %v", tt.Texts())
	}

	if err := tt.Focus("新需求标题"); err != nil {
		t.Fatalf("聚焦速录输入框失败: %v", err)
	}
	tt.Type("自定义提醒的 Bug 需求")
	if err := tt.Click("录入"); err != nil {
		t.Fatalf("点击录入失败: %v", err)
	}
	if len(a.data.Tasks) != 1 {
		t.Fatalf("应录入 1 条任务，实际 %d", len(a.data.Tasks))
	}
	task := a.data.Tasks[0]
	if task.ProjectID != model.ProjectKogyokuFolio || task.Type != model.TypeBug {
		t.Errorf("录入任务的项目 / 类型不符合所选胶囊: %+v", task)
	}
	if task.DueAt == nil || !time.UnixMilli(*task.DueAt).Equal(wantDue) {
		t.Errorf("录入任务的提醒时间应为 2027-01-02 10:30，实际 %v", task.DueAt)
	}
	if !tt.HasText("2027年1月2日 10:30") {
		// 超过 24 小时后标签展示绝对日期，跨年补全年份。
		t.Errorf("卡片时间标签未展示跨年日期: %v", tt.Texts())
	}
	if loaded, err := st.Load(); err != nil || len(loaded.Tasks) != 1 || loaded.Tasks[0].Note != "" {
		t.Fatalf("录入未落盘: err=%v tasks=%+v", err, loaded.Tasks)
	}
}

// TestProjectAndSettingsViews 验证项目卷宗筛选、设置页主题 / 每页条数与只读提示。
func TestProjectAndSettingsViews(t *testing.T) {
	base := testBase()
	now := base.UnixMilli()
	a, st := newTestApp(t)
	seedTask(a, "t_box", "工具箱的待办", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, now, nil, nil)
	seedTask(a, "t_folio", "云笈的待办", model.ProjectKogyokuFolio, model.TypeFeat, model.StatusTodo, now+1000, nil, nil)
	seedTask(a, "t_misc", "杂项的待办", model.ProjectMisc, model.TypeOpt, model.StatusTodo, now+2000, nil, nil)
	seedTask(a, "t_done", "云笈已完成的条目", model.ProjectKogyokuFolio, model.TypeFeat, model.StatusDone, now+3000, nil, int64p(now+4000))

	tt := ui.NewTesterWith(func() { a.View() }, 880, 610, ui.TesterOptions{Now: base})
	if err := tt.Click("小玉云笈（1 项）"); err != nil {
		t.Fatalf("点击项目卷宗失败: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	if !tt.HasText("当前项目卷宗下的待办需求") || !tt.HasText("云笈的待办") {
		t.Fatalf("项目卷宗视图内容不正确: %v", tt.Texts())
	}
	if tt.HasText("工具箱的待办") || tt.HasText("杂项的待办") || tt.HasText("云笈已完成的条目") {
		t.Errorf("项目卷宗只应展示该项目下的待办: %v", tt.Texts())
	}
	// 进入项目卷宗后，速录项目自动同步为该卷宗。
	if a.composerProject != model.ProjectKogyokuFolio {
		t.Errorf("进入项目卷宗后速录项目应同步为小玉云笈，实际 %q", a.composerProject)
	}

	// 设置页：分组结构 + 每页条数切换。
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击设置入口失败: %v", err)
	}
	tt.Advance(120 * time.Millisecond)
	if !tt.HasText("外观与显示") || !tt.HasText("主界面每页条数") || !tt.HasText("本地数据文件") {
		t.Fatalf("设置页内容不完整: %v", tt.Texts())
	}
	if !tt.HasText(st.Path()) {
		t.Errorf("设置页应展示本地数据文件路径 %q: %v", st.Path(), tt.Texts())
	}
	if err := tt.Click("20 条"); err != nil {
		t.Fatalf("点击 20 条分段失败: %v", err)
	}
	tt.Frame()
	if a.data.Settings.PageSize != 20 || a.pageSize != 20 {
		t.Errorf("设置页切换每页条数未生效: settings=%d app=%d", a.data.Settings.PageSize, a.pageSize)
	}
	// 设置页内切换主题。
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("点击深色分段失败: %v", err)
	}
	tt.Frame()
	if !a.dark || a.data.Settings.Theme != model.ThemeDark {
		t.Fatalf("设置页切换深色未生效: dark=%v theme=%q", a.dark, a.data.Settings.Theme)
	}
	if loaded, _ := st.Load(); loaded.Settings.Theme != model.ThemeDark || loaded.Settings.PageSize != 20 {
		t.Errorf("设置未落盘: %+v", loaded.Settings)
	}

	// 只读临时模式：设置页给出提示，列表页顶部出现只读告警条。
	ro := New(st, model.DefaultData(), errors.New("模拟数据文件损坏"))
	ttRo := ui.NewTesterWith(func() { ro.View() }, 880, 610, ui.TesterOptions{Now: base})
	if !ttRo.HasText("只读临时模式") {
		t.Errorf("只读模式应显示告警条: %v", ttRo.Texts())
	}
	if err := ttRo.Click("设置"); err != nil {
		t.Fatalf("只读模式点击设置失败: %v", err)
	}
	ttRo.Frame()
	if !ttRo.HasText("当前为只读临时模式") {
		t.Errorf("只读模式设置页应提示不会覆盖原文件: %v", ttRo.Texts())
	}
}

func TestAppIconSettings(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTesterWith(a.View, 720, 480, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(400 * time.Millisecond)
	}
	click("设置")
	if !tt.HasExactText("软件图标：小玉（已选）") {
		t.Fatal(tt.Texts())
	}
	click("软件图标：云笈")
	loaded, err := st.Load()
	if err != nil || loaded.Settings.AppIcon != model.IconFluent || !tt.HasExactText("软件图标：云笈（已选）") {
		t.Fatal(err, loaded, tt.Texts())
	}
	click("深色")
	a.readOnly = true
	click("软件图标：小玉")
	if !tt.HasExactText("软件图标：云笈（已选）") || a.data.Settings.AppIcon != model.IconFluent {
		t.Fatal("只读时应保留已保存的图标", tt.Texts())
	}
	a.readOnly = false
	click("软件图标：小玉")
	loaded, err = st.Load()
	if err != nil || loaded.Settings.AppIcon != model.IconMascot || loaded.Settings.Theme != model.ThemeDark {
		t.Fatal(err, loaded, tt.Texts())
	}
}

// TestVerticalLayoutFits 验证主窗口在最小尺寸 720×480 下关键控件仍然可见且不溢出。
func TestVerticalLayoutFits(t *testing.T) {
	base := testBase()
	now := base.UnixMilli()
	a, _ := newTestApp(t)
	seedTask(a, "t_1", "最小窗口下的一条待办", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, now, nil, nil)
	tt := ui.NewTesterWith(func() { a.View() }, 720, 480, ui.TesterOptions{Now: base})
	for _, want := range []string{"小玉云笈", "全部待办", "新需求标题", "搜索需求", "最小窗口下的一条待办", "共 1 条 · 第 1 / 1 页"} {
		if !tt.HasText(want) {
			t.Errorf("720×480 下缺少 %q: %v", want, tt.Texts())
		}
	}
	// 顶栏关闭按钮与侧栏设置入口都应位于窗口范围内。
	for _, label := range []string{"关闭", "最小化", "切换主题", "设置"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("720×480 下找不到控件 %q", label)
			continue
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > 720.5 || r.Y+r.H > 480.5 {
			t.Errorf("控件 %q 超出窗口范围: %+v", label, r)
		}
	}
}

// TestTrimQuery 验证搜索词归一化：去首尾空白并转小写，便于同时匹配标题与备注。
func TestTrimQuery(t *testing.T) {
	if got := trimQuery("  Bug 修复  "); got != "bug 修复" {
		t.Fatalf("trimQuery = %q, want %q", got, "bug 修复")
	}
	if got := trimQuery("   "); got != "" {
		t.Fatalf("全空白搜索词应归一化为空串，实际 %q", got)
	}
	if got := strings.Join([]string{"小玉", "云笈"}, ""); got != "小玉云笈" {
		t.Fatalf("unexpected %q", got)
	}
}

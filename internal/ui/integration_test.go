package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

func TestClockStopsInTrayAndResumesImmediately(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	tt.Advance(2 * time.Second)
	a.stopClock()
	paused := a.clock.Peek()
	tt.Advance(4 * time.Second)
	if a.clock.Peek() != paused {
		t.Fatal("托盘驻留时不应刷新主窗口倒计时")
	}
	a.startClock()
	if a.clock.Peek() != tt.Now().UnixMilli() {
		t.Fatal("恢复窗口时应立即更新倒计时")
	}
	tt.Advance(2 * time.Second)
	if a.clock.Peek() <= paused+4000 {
		t.Fatal("恢复后倒计时没有继续刷新")
	}
}

func TestThemeRepaintsPane(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []model.Theme{model.ThemeLight, model.ThemeDark, model.ThemeLight} {
		a.setTheme(theme)
		tt.Frame()
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		img := tt.Image()
		// 大卡片上边缘内侧与顶栏留白，避开描边、文字及阴影。
		paper, shell := img.RGBAAt(450, 55), img.RGBAAt(450, 10)
		dark := theme == model.ThemeDark
		if (paper.R < 100) != dark || (shell.R < 100) != dark || paper.A != 255 || shell.A != 255 {
			t.Fatalf("%s 主题未同步：大卡片 %v，底层 %v", theme, paper, shell)
		}
	}
}

func TestGroupSelectionBatch(t *testing.T) {
	a, st := newTestApp(t)
	for i, title := range []string{"第三条", "第二条", "第一条"} {
		seedTask(a, title, title, model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, testBase().UnixMilli()+int64(i), nil, nil)
	}
	tt := ui.NewTesterWith(a.View, 880, 690, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	click := func(label string, mods ui.Modifiers) {
		t.Helper()
		tt.HoldModifiers(mods)
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.HoldModifiers(0)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	click("需求池（未设时间）", 0)
	if tt.HasExactText("第一条") {
		t.Fatal("分组未折叠")
	}
	click("需求池（未设时间）", 0)
	click("第一条", ui.Ctrl)
	click("第三条", ui.Shift)
	if len(a.selected) != 3 || !tt.HasText("已选 3 条") {
		t.Fatal(a.selected, tt.Texts())
	}
	click("设提醒", 0)
	click("2 小时后", 0)
	saved, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range saved.Tasks {
		if task.DueAt == nil || *task.DueAt <= testBase().UnixMilli() {
			t.Fatal(task)
		}
	}
	click("第一条", ui.Ctrl)
	click("第三条", ui.Ctrl)
	click("删除", 0)
	if len(a.data.Tasks) != 3 {
		t.Fatal("未经确认删除")
	}
	click("确认删除 2 条", 0)
	saved, err = st.Load()
	if err != nil || len(saved.Tasks) != 1 || saved.Tasks[0].Title != "第二条" {
		t.Fatal(saved, err)
	}
}

func TestTaskPinToTopAcrossGroups(t *testing.T) {
	a, st := newTestApp(t)
	base := testBase()
	now := base.UnixMilli()
	seedTask(a, "t_1", "逾期任务", model.ProjectKogyokuBox, model.TypeBug, model.StatusTodo, now-3000, int64p(now-10*60*1000), nil)
	seedTask(a, "t_2", "需求池任务", model.ProjectKogyokuFolio, model.TypeFeat, model.StatusTodo, now-2000, nil, nil)
	seedTask(a, "t_3", "另一条池", model.ProjectMisc, model.TypeOpt, model.StatusTodo, now-1000, nil, nil)
	tt := ui.NewTesterWith(a.View, 880, 760, ui.TesterOptions{Now: base})
	defer tt.Close()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()

	// 初始：逾期任务在顶部，需求池任务在下方。
	overdue, ok1 := tt.Find("逾期任务")
	pool, ok2 := tt.Find("需求池任务")
	if !ok1 || !ok2 || overdue.Y >= pool.Y {
		t.Fatalf("初始排序异常: 逾期=%+v 需求池=%+v ok=%v/%v", overdue, pool, ok1, ok2)
	}
	// 置顶：立即移到列表最前并单独归入「置顶」分组，同时原子落盘。
	if err := tt.Click("置顶：需求池任务"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	pinned, _ := tt.Find("需求池任务")
	overdue, _ = tt.Find("逾期任务")
	if !a.data.Tasks[1].Pinned || !tt.HasText("置顶  ·  1") || pinned.Y >= overdue.Y {
		t.Fatalf("置顶未生效: pinned=%v y=%v/%v texts=%v", a.data.Tasks[1].Pinned, pinned.Y, overdue.Y, tt.Texts())
	}
	if _, ok := tt.Find("取消置顶：需求池任务"); !ok {
		t.Fatal("置顶后按钮应切换为取消置顶")
	}
	saved, err := st.Load()
	if err != nil || !saved.Tasks[1].Pinned {
		t.Fatalf("置顶状态未落盘: %v %+v", err, saved)
	}

	// 取消置顶：恢复正常时间分组排序。
	if err := tt.Click("取消置顶：需求池任务"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	overdue, _ = tt.Find("逾期任务")
	pool, _ = tt.Find("需求池任务")
	if a.data.Tasks[1].Pinned || tt.HasText("置顶  ·  1") || overdue.Y >= pool.Y {
		t.Fatalf("取消置顶未生效: y=%v/%v texts=%v", overdue.Y, pool.Y, tt.Texts())
	}
	saved, err = st.Load()
	if err != nil || saved.Tasks[1].Pinned {
		t.Fatalf("取消置顶未落盘: %v %+v", err, saved)
	}

	// 完成置顶任务：自动取消置顶，不把置顶状态带进已完成归档。
	if err := tt.Click("置顶：需求池任务"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if err := tt.Click("标记完成：需求池任务"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saved, err = st.Load()
	if err != nil || !saved.Tasks[1].IsDone() || saved.Tasks[1].Pinned {
		t.Fatalf("完成置顶任务后应取消置顶并归档: %v %+v", err, saved.Tasks[1])
	}
}

func TestDetailCardEscFlushesNote(t *testing.T) {
	a, st := newTestApp(t)
	seedTask(a, "t_1", "详情卡片测试任务", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, testBase().UnixMilli(), nil, nil)
	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("详情卡片测试任务"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("关闭详情"); !ok {
		t.Fatalf("详情卡片未弹出: %v", tt.Texts())
	}
	if err := tt.Focus("备注：详情卡片测试任务"); err != nil {
		t.Fatal(err)
	}
	tt.Type("尚未到防抖时间的草稿")
	if a.data.Tasks[0].Note != "尚未到防抖时间的草稿" {
		t.Fatalf("备注未即时写入内存: %q", a.data.Tasks[0].Note)
	}
	// 直接按 Esc 关闭弹窗，应立即落盘尚未触发的防抖保存。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.HasText("需求详情") {
		t.Fatalf("Esc 后详情卡片仍显示: %v", tt.Texts())
	}
	saved, err := st.Load()
	if err != nil || saved.Tasks[0].Note != "尚未到防抖时间的草稿" {
		t.Fatalf("关闭详情卡片时未立即落盘备注: %v %+v", err, saved)
	}
}

// TestDeleteDialogCancelAndConfirm 验证批量删除二次确认弹窗的取消 / 确认两条路径：
// 取消不删除且保留当前多选，确认后弹出退场动画期间数据已原子落盘。
func TestDeleteDialogCancelAndConfirm(t *testing.T) {
	a, st := newTestApp(t)
	now := testBase().UnixMilli()
	seedTask(a, "t_1", "保留任务一", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, now, nil, nil)
	seedTask(a, "t_2", "保留任务二", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, now+1000, nil, nil)
	tt := ui.NewTesterWith(a.View, 880, 690, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	click := func(label string, mods ui.Modifiers) {
		t.Helper()
		tt.HoldModifiers(mods)
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.HoldModifiers(0)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	click("保留任务一", ui.Ctrl)
	click("保留任务二", ui.Ctrl)
	if len(a.selected) != 2 || !tt.HasText("已选 2 条") {
		t.Fatal(a.selected, tt.Texts())
	}
	// 点击删除先弹出确认框，此时不得改动数据。
	click("删除", 0)
	if len(a.data.Tasks) != 2 || !tt.HasText("删除这 2 条需求？") {
		t.Fatalf("删除确认弹窗未出现或过早删除: %v", tt.Texts())
	}
	// 选择「保留」：弹窗回落退场，数据与多选状态保持。
	click("保留", 0)
	if len(a.data.Tasks) != 2 || len(a.selected) != 2 {
		t.Fatalf("取消删除不应改动数据或选择: tasks=%d selected=%d", len(a.data.Tasks), len(a.selected))
	}
	if tt.HasText("删除这 2 条需求？") {
		t.Fatalf("确认弹窗关闭后仍残留: %v", tt.Texts())
	}
	// 再次打开并确认删除：数据立即原子落盘，随后弹窗退场。
	click("删除", 0)
	click("确认删除 2 条", 0)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	saved, err := st.Load()
	if err != nil || len(saved.Tasks) != 0 {
		t.Fatalf("确认删除后应清空任务并落盘: err=%v tasks=%d", err, len(saved.Tasks))
	}
	if tt.HasText("删除这 2 条需求？") {
		t.Fatalf("确认删除后弹窗应已退场: %v", tt.Texts())
	}
}

// TestLaunchOverlayFinishes 验证正式入口开启的开屏动画会按时结束并交还主界面交互。
func TestLaunchOverlayFinishes(t *testing.T) {
	a, _ := newTestApp(t)
	a.EnableLaunchAnimation()
	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	tt.Frame()
	tt.Advance(1300 * time.Millisecond)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if !a.launchDone.Peek() {
		t.Fatalf("开屏动画应在 1.12 秒后结束")
	}
	// 幕布卸载后主界面可正常进入设置页。
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("开屏动画结束后主界面应可交互: %v", err)
	}
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("外观、贴边抽屉、提醒与本地数据") {
		t.Fatalf("开屏结束后未能进入设置页: %v", tt.Texts())
	}
}

func TestDesktopCommit(t *testing.T) {
	a, st := newTestApp(t)
	calls := 0
	a.OnSaved(func() { calls++ })
	seedTask(a, "1", "备忘", model.ProjectMisc, model.TypeFeat, model.StatusTodo, testBase().UnixMilli(), nil, nil)
	a.updateNote("1", "草稿")
	d := a.Snapshot().Clone()
	d.Settings.Theme = model.ThemeDark
	d.Settings.SnoozeMinutes = 15
	d.Tasks[0].MarkDone(testBase())
	if !a.Commit(d) || !a.dark || a.dirty || calls != 1 {
		t.Fatal("跨窗口保存失败")
	}
	d = a.Snapshot().Clone()
	d.Settings.PageSize = -1
	if a.Commit(d) || a.data.Settings.PageSize != 10 || calls != 1 {
		t.Fatal("无效设置被写入")
	}
	saved, err := st.Load()
	if err != nil || !saved.Tasks[0].IsDone() || saved.Tasks[0].Note != "草稿" || saved.Settings.SnoozeMinutes != 15 {
		t.Fatal(saved, err)
	}
}

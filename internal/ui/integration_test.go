package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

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
	click("确认永久删除 2 条", 0)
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

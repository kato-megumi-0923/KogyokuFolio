package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

func TestDrawerQuickOptionsSave(t *testing.T) {
	c := demoController()
	c.visible = true
	h := &quickHost{data: c.host.Snapshot()}
	c.host = h
	base := c.targetHeight()
	tt := ui.NewTester(c.drawerView, drawerWidth, float32(base+dockOptionsHeight))
	defer tt.Close()
	tt.Advance(time.Second)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	const input = "＋ 速记一条需求，回车保存…"
	if tt.HasText("选择项目") || !tt.HasText("展开速记选项") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Focus(input); err != nil {
		t.Fatal(err)
	}
	tt.Type("保留输入")
	before, _ := tt.Find(input)
	click("展开速记选项")
	after, _ := tt.Find(input)
	if after.Y != before.Y || c.targetHeight() != base+dockOptionsHeight || c.depth.Peek() != float32(c.targetHeight()) {
		t.Fatal(before, after, c.targetHeight(), c.depth.Peek())
	}
	click("选择项目")
	click("日常杂项")
	click("选择类型")
	click("优化")
	click("选择提醒")
	click("2 小时后")
	for _, label := range []string{"项目：日常杂项", "类型：优化", "提醒：2 小时后"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > drawerWidth || r.Y+r.H > float32(c.targetHeight()) {
			t.Fatal(label, r, tt.Texts())
		}
	}
	click("收起速记选项")
	if c.targetHeight() != base || !tt.Focused(input) || !c.typing || c.draft.Peek() != "保留输入" || h.commits != 0 {
		t.Fatal(tt.Texts(), c.draft.Peek())
	}
	click("展开速记选项")
	click("选择提醒")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	if c.dockOptions.menuOpen() || h.commits != 0 || !tt.Focused(input) {
		t.Fatal("打开菜单时不应直接提交", tt.Texts())
	}
	h.fail = true
	tt.Key(0, ui.KeyEnter)
	if !c.optionsExpanded || c.draft.Peek() != "保留输入" || c.dockOptions.due.Peek() != "2h" || h.data.Settings.QuickProject != "" {
		t.Fatal("保存失败后应保留草稿、选项及原有数据")
	}
	h.fail = false
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	last := h.data.Tasks[len(h.data.Tasks)-1]
	if h.commits != 1 || last.Title != "保留输入" || last.Type != model.TypeOpt || last.ProjectID != model.ProjectMisc || last.DueAt == nil || *last.DueAt-last.CreatedAt != (2*time.Hour).Milliseconds() {
		t.Fatal(last)
	}
	if c.optionsExpanded || c.draft.Peek() != "" || c.dockOptions.due.Peek() != "none" || c.dockOptions.taskType.Peek() != "feat" || h.data.Settings.QuickProject != model.ProjectMisc {
		t.Fatal("成功后应仅记住项目")
	}
}

func TestDrawerQuickOptionsEmptyAndTabs(t *testing.T) {
	c := demoController()
	c.host.Snapshot().Tasks = nil
	c.host.Snapshot().Settings.Theme = model.ThemeDark
	c.visible = true
	tt := ui.NewTester(c.drawerView, drawerWidth, float32(c.targetHeight()+dockOptionsHeight))
	defer tt.Close()
	tt.Advance(time.Second)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	click("展开速记选项")
	click("选择提醒")
	for _, choice := range quickDueChoices {
		r, ok := tt.Find(choice.Label)
		if !ok || r.Y < 0 || r.Y+r.H > float32(c.targetHeight()-dockOptionsHeight) {
			t.Fatal(choice, r, tt.Texts())
		}
	}
	click("明天 10:00")
	if c.typing || c.dockOptions.due.Peek() != "tomorrow10" {
		t.Fatal("设置提醒不应激活输入框")
	}
	click("已完成 0")
	if c.targetHeight() != drawerHeight(0, true) || tt.HasText("选择提醒") || tt.HasText("收起速记选项") {
		t.Fatal(tt.Texts())
	}
	click("待办 0")
	if !tt.HasText("提醒：明天 10:00") {
		t.Fatal(tt.Texts())
	}
	click("选择类型")
	c.setOpen(false)
	tt.Advance(time.Second)
	if c.dockOptions.menuOpen() || tt.HasText("选择类型") {
		t.Fatal("收起后不应留下浮层")
	}
}

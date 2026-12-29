package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const editTitleLabel = "编辑需求标题"

type failingTitleHost struct{ Host }

func (failingTitleHost) Commit(*model.Data) bool { return false }

func TestDockEditMouseRetry(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	original := c.host
	c.host = failingTitleHost{original}
	openTitleEditor(t, tt, "需求 0")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("修改标题")
	if err := tt.Click("保存标题"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused(editTitleLabel) || !tt.HasExactText("保存失败，请重试") || original.Snapshot().Tasks[0].Title != "需求 0" {
		t.Fatal("写入失败应保留输入框和原数据", tt.Texts())
	}
	c.host = original
	before := original.Snapshot().Tasks[0]
	original.Snapshot().Tasks[0].Note = "另一处更新的备注"
	if err := tt.Click("保存标题"); err != nil {
		t.Fatal(err)
	}
	got := original.Snapshot().Tasks[0]
	if got.Title != "修改标题" || got.Note != "另一处更新的备注" || *got.DueAt != *before.DueAt || c.typing {
		t.Fatal(got, tt.Texts())
	}
}

func TestDockEditBlurResumeAndCancel(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	openTitleEditor(t, tt, "需求 0")
	tt.Type("未保存")
	openTitleEditor(t, tt, "需求 1")
	tt.Type("第二条")
	tt.SetFocused(false)
	tt.Frame()
	if c.typing || c.host.Snapshot().Tasks[0].Title != "需求 0" || c.host.Snapshot().Tasks[1].Title != "需求 1" {
		t.Fatal("失焦不应提交", tt.Texts())
	}
	tt.SetFocused(true)
	openTitleEditor(t, tt, "需求 0")
	if err := tt.Click("取消编辑"); err != nil {
		t.Fatal(err)
	}
	openTitleEditor(t, tt, "需求 0")
	tt.Key(0, ui.KeyEnter)
	openTitleEditor(t, tt, "需求 1")
	tt.Key(0, ui.KeyEnter)
	if c.host.Snapshot().Tasks[0].Title != "需求 0" || c.host.Snapshot().Tasks[1].Title != "需求 1第二条" {
		t.Fatal("取消和恢复草稿时串行", tt.Texts())
	}
}

func TestDockEditTaskLeavesPage(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	openTitleEditor(t, tt, "需求 0")
	tt.Type("暂存")
	// 另一扇提醒窗口完成了这条待办，原行被移除后不能继续锁住抽屉。
	c.act("0", complete)
	c.refreshDrawer()
	tt.Frame()
	if c.typing || c.titleEdit.Peek() != nil || tt.HasExactText("需求 0") {
		t.Fatal("任务已归档，编辑状态未解除", tt.Texts())
	}
	if err := tt.Click("已完成 2"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	openTitleEditor(t, tt, "需求 0")
	tt.Key(0, ui.KeyEnter)
	if got := c.host.Snapshot().Tasks[0]; got.Title != "需求 0暂存" || !got.IsDone() {
		t.Fatal(got)
	}
}

func openTitleEditor(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !tt.Focused(editTitleLabel) {
		t.Fatalf("单击标题 %q 后未聚焦标题输入框: texts=%v", label, tt.Texts())
	}
}

func TestDockEditTitleSavesTrimmed(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	openTitleEditor(t, tt, "需求 0")

	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("  新标题  ")

	// 编辑期间指针移出不应收起，滚轮也不应翻页或打断编辑。
	tt.MoveTo(ui.Point{X: drawerWidth / 2, Y: 180})
	tt.MoveTo(ui.Point{X: -20, Y: -20})
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Wheel(ui.Point{X: drawerWidth / 2, Y: 180}, 0, 40, false, 0)
	if !c.drawerShown.Peek() || c.page != 1 || !tt.Focused(editTitleLabel) {
		t.Fatalf("编辑时移出或滚轮打断了编辑: shown=%v page=%d focused=%v texts=%v",
			c.drawerShown.Peek(), c.page, tt.Focused(editTitleLabel), tt.Texts())
	}

	tt.Key(0, ui.KeyEnter)
	task, ok := c.host.Snapshot().TaskByID("0")
	if !ok || task.Title != "新标题" {
		t.Fatalf("回车保存未修剪写入标题: ok=%v task=%+v texts=%v", ok, task, tt.Texts())
	}
	if tt.Focused(editTitleLabel) || !c.drawerShown.Peek() || c.page != 1 {
		t.Fatalf("保存后应退出编辑且保持抽屉: focused=%v shown=%v page=%d",
			tt.Focused(editTitleLabel), c.drawerShown.Peek(), c.page)
	}
	if !tt.HasExactText("新标题") || tt.HasExactText("需求 0") {
		t.Fatalf("保存后列表未刷新: texts=%v", tt.Texts())
	}
}

func TestDockEditEscapeCancelsWithoutCollapse(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	openTitleEditor(t, tt, "需求 0")

	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("放弃修改")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	tt.Frame()

	task, ok := c.host.Snapshot().TaskByID("0")
	if !ok || task.Title != "需求 0" {
		t.Fatalf("Esc 不应保存标题: ok=%v task=%+v", ok, task)
	}
	if !c.drawerShown.Peek() || !c.travel.Settled() || c.travel.Peek() != 1 {
		t.Fatalf("Esc 取消编辑不应收起抽屉: shown=%v settled=%v travel=%v",
			c.drawerShown.Peek(), c.travel.Settled(), c.travel.Peek())
	}
	if tt.Focused(editTitleLabel) || !tt.HasExactText("需求 0") {
		t.Fatalf("Esc 后应退出编辑并显示原标题: focused=%v texts=%v",
			tt.Focused(editTitleLabel), tt.Texts())
	}
}

func TestDockEditIsolatesDraft(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	const placeholder = "＋ 速记一条需求，回车保存…"
	if err := tt.Focus(placeholder); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("速记草稿")
	if err := tt.Click("需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !tt.Focused(editTitleLabel) || c.draft.Peek() != "速记草稿" {
		t.Fatalf("进入标题编辑不应影响速记草稿: focused=%v draft=%q",
			tt.Focused(editTitleLabel), c.draft.Peek())
	}

	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("隔离标题")
	tt.Key(0, ui.KeyEnter)

	task, ok := c.host.Snapshot().TaskByID("0")
	if !ok || task.Title != "隔离标题" {
		t.Fatalf("标题编辑未保存: ok=%v task=%+v", ok, task)
	}
	if c.draft.Peek() != "速记草稿" || len(c.host.Snapshot().Tasks) != 7 {
		t.Fatalf("标题编辑后速记草稿或任务数异常: draft=%q tasks=%d",
			c.draft.Peek(), len(c.host.Snapshot().Tasks))
	}
}

func TestDockEditDoneTaskKeepsCompletedAt(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()

	before, ok := c.host.Snapshot().TaskByID("6")
	if !ok || !before.IsDone() || before.CompletedAt == nil {
		t.Fatalf("已完成任务初始状态异常: ok=%v task=%+v", ok, before)
	}
	completedAt := *before.CompletedAt

	openTitleEditor(t, tt, "需求 6")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("归档改名")
	tt.Key(0, ui.KeyEnter)

	task, ok := c.host.Snapshot().TaskByID("6")
	if !ok || task.Title != "归档改名" {
		t.Fatalf("已完成视图标题未保存: ok=%v task=%+v", ok, task)
	}
	if !task.IsDone() || task.CompletedAt == nil || *task.CompletedAt != completedAt {
		t.Fatalf("已完成视图改名应保留完成时间: done=%v completedAt=%v want=%d",
			task.IsDone(), task.CompletedAt, completedAt)
	}
	if !c.done || tt.Focused(editTitleLabel) || !tt.HasExactText("归档改名") {
		t.Fatalf("已完成视图保存后状态异常: done=%v focused=%v texts=%v",
			c.done, tt.Focused(editTitleLabel), tt.Texts())
	}
}

func TestDockEditEmptyTitleStaysEditing(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	openTitleEditor(t, tt, "需求 0")

	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("   ")
	tt.Key(0, ui.KeyEnter)

	if !tt.Focused(editTitleLabel) || !c.drawerShown.Peek() {
		t.Fatalf("空标题回车应保持编辑: focused=%v shown=%v texts=%v",
			tt.Focused(editTitleLabel), c.drawerShown.Peek(), tt.Texts())
	}
	task, ok := c.host.Snapshot().TaskByID("0")
	if !ok || task.Title != "需求 0" {
		t.Fatalf("空标题不应覆盖原标题: ok=%v task=%+v", ok, task)
	}

	tt.Key(0, ui.KeyEscape)
	if tt.Focused(editTitleLabel) || !c.drawerShown.Peek() {
		t.Fatalf("取消空标题编辑后状态异常: focused=%v shown=%v",
			tt.Focused(editTitleLabel), c.drawerShown.Peek())
	}
}

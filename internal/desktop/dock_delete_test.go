package desktop

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// deleteTestHost 记录提交的副本，可模拟写入失败与主程序 Commit 成功后
// 同步回调（Changed 中的抽屉同步部分）。
type deleteTestHost struct {
	*testHost
	c         *Controller
	fail      bool
	notify    bool
	commits   int
	attempted *model.Data
}

func (h *deleteTestHost) Commit(d *model.Data) bool {
	h.commits++
	h.attempted = d
	if h.fail {
		return false
	}
	h.testHost.data = d
	if h.notify {
		h.c.refreshDrawer()
	}
	return true
}

func TestDockDeleteLayoutKeepsRowHeightAndPin(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	const right = drawerWidth - 12 - 6 // 抽屉内边距 12 + 行内边距 6
	todoH := c.targetHeight()
	pinBefore, okPin := tt.Find("置顶 需求 0")
	trashBefore, okTrash := tt.Find("删除 需求 0")
	checkBefore, okCheck := tt.Find("完成 需求 0")
	if !okPin || !okTrash || !okCheck {
		t.Fatal(tt.Texts())
	}
	if math.Abs(float64(pinBefore.X+pinBefore.W-right)) > .5 {
		t.Fatalf("图钉应仍在行最右：%+v，右缘应为 %d", pinBefore, right)
	}
	if trashBefore.X+trashBefore.W > pinBefore.X || math.Abs(float64(trashBefore.Y-pinBefore.Y)) > .5 {
		t.Fatalf("删除图标应与图钉并列在其左侧：删除=%+v 图钉=%+v", trashBefore, pinBefore)
	}
	// 悬停行时推迟按钮出现，图钉与常显的删除图标位置都不能被挪动。
	if err := tt.Hover("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	pinHover, _ := tt.Find("置顶 需求 0")
	trashHover, ok := tt.Find("删除 需求 0")
	if !ok || math.Abs(float64(pinHover.X-pinBefore.X)) > .5 || math.Abs(float64(trashHover.X-trashBefore.X)) > .5 {
		t.Fatalf("悬停不应挪动图钉或删除图标：图钉 %+v→%+v 删除 %+v→%+v", pinBefore, pinHover, trashBefore, trashHover)
	}

	if err := tt.Click("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if c.targetHeight() != todoH || c.depth.Target() != float32(todoH) {
		t.Fatalf("确认行不应改变抽屉高度：height=%d depth=%v", c.targetHeight(), c.depth.Target())
	}
	check, okCheck := tt.Find("完成 需求 0")
	confirm, okConfirm := tt.Find("确认删除")
	cancel, okCancel := tt.Find("取消")
	if !okCheck || !okConfirm || !okCancel {
		t.Fatalf("确认行内容不完整：%v", tt.Texts())
	}
	if check != checkBefore {
		t.Fatalf("左侧完成勾选不应变化：%+v→%+v", checkBefore, check)
	}
	if !tt.HasExactText("需求 0") || !tt.HasExactText("删除后 30 天内可恢复") {
		t.Fatalf("确认行应包含任务标题与 30 天内可恢复提示：%v", tt.Texts())
	}
	if tt.HasExactText("删除 需求 0") || tt.HasExactText("置顶 需求 0") || tt.HasExactText("编辑标题 需求 0") {
		t.Fatalf("确认行应替换普通标题与操作按钮：%v", tt.Texts())
	}
	centerY := check.Y + check.H/2
	for _, r := range []ui.Rect{confirm, cancel} {
		if r.Y < centerY-23 || r.Y+r.H > centerY+23 {
			t.Fatalf("确认操作超出原 46px 行高：%+v 行中心 %v", r, centerY)
		}
	}
	if cancel.X < confirm.X+confirm.W {
		t.Fatalf("取消应位于确认删除右侧：确认=%+v 取消=%+v", confirm, cancel)
	}
	if _, ok := c.host.Snapshot().TaskByID("0"); !ok {
		t.Fatal("单击删除图标进入确认时不应删除数据")
	}

	// 已完成视图同样带删除图标，行高与右侧对齐保持一致。
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if c.deleteConfirm.Peek() != nil || !tt.HasExactText("需求 0") || tt.HasExactText("确认删除") {
		t.Fatalf("取消后应恢复普通行：%v", tt.Texts())
	}
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	doneH := c.targetHeight()
	doneTrash, ok := tt.Find("删除 需求 6")
	if !ok || math.Abs(float64(doneTrash.X+doneTrash.W-right)) > .5 {
		t.Fatalf("已完成行删除图标应仍在最右：%+v %v", doneTrash, tt.Texts())
	}
	if _, ok := tt.Find("置顶 需求 6"); ok {
		t.Fatal("已完成行不应出现图钉")
	}
	if err := tt.Click("删除 需求 6"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if c.targetHeight() != doneH || !tt.HasExactText("撤回 需求 6") || !tt.HasExactText("删除后 30 天内可恢复") {
		t.Fatalf("已完成确认行异常：height=%d texts=%v", c.targetHeight(), tt.Texts())
	}
}

func TestDockDeleteDoubleClickHitsCancel(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	trash, ok := tt.Find("删除 需求 0")
	if !ok {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	confirm, okConfirm := tt.Find("确认删除")
	cancel, okCancel := tt.Find("取消")
	if !okConfirm || !okCancel {
		t.Fatal(tt.Texts())
	}
	if cancel.X < confirm.X+confirm.W {
		t.Fatalf("取消应位于确认删除右侧：确认=%+v 取消=%+v", confirm, cancel)
	}
	if !cancel.Contains(trash.Center()) {
		t.Fatalf("取消按钮应覆盖原删除图标位置以防双击误删：删除=%+v 取消=%+v", trash, cancel)
	}
	// 在删除图标原位置再点一次，等同于双击的第二次点击。
	tt.ClickAt(trash.Center())
	tt.Frame()
	if _, ok := c.host.Snapshot().TaskByID("0"); !ok || c.deleteConfirm.Peek() != nil || tt.HasExactText("确认删除") {
		t.Fatalf("第二次点击应落在取消而非确认删除：%v", tt.Texts())
	}
	if !tt.HasExactText("需求 0") || !tt.HasExactText("删除 需求 0") {
		t.Fatalf("取消后未恢复普通行：%v", tt.Texts())
	}
}

func TestDockDeleteCommitsThroughHostAndClampsLastPage(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host
	if err := tt.Click("›"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if c.page != 2 || !tt.HasExactText("需求 5") || !tt.HasExactText("›") {
		t.Fatalf("应位于第 2 页：page=%d texts=%v", c.page, tt.Texts())
	}
	before := len(c.host.Snapshot().Tasks)

	if err := tt.Click("删除 需求 5"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if host.commits != 1 || host.attempted == nil {
		t.Fatalf("删除必须通过 host.Commit 提交：commits=%d", host.commits)
	}
	if _, ok := host.attempted.TaskByID("5"); ok {
		t.Fatal("提交的副本应已移除目标任务")
	}
	data := c.host.Snapshot()
	if len(data.Tasks) != before-1 {
		t.Fatalf("删除后任务数应为 %d，实际 %d", before-1, len(data.Tasks))
	}
	if _, ok := data.TaskByID("5"); ok {
		t.Fatal("目标任务仍在当前数据中")
	}
	if err := data.Validate(); err != nil {
		t.Fatal(err)
	}
	wantH := drawerHeight(5, false)
	if c.page != 1 || c.targetHeight() != wantH || c.depth.Target() != float32(wantH) {
		t.Fatalf("删除末页唯一任务后应回到上一页并收紧高度：page=%d target=%d depth=%v want=%d", c.page, c.targetHeight(), c.depth.Target(), wantH)
	}
	if !tt.HasExactText("需求 0") || tt.HasExactText("需求 5") || tt.HasExactText("›") {
		t.Fatalf("末页翻页条应随任务移除消失：%v", tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(wantH) || c.deleteConfirm.Peek() != nil {
		t.Fatalf("高度未稳定或确认未清理：settled=%v depth=%v confirm=%v", c.depth.Settled(), c.depth.Peek(), c.deleteConfirm.Peek())
	}
	// 删除当前提醒任务后，提醒队列应落到下一条仍存在的到点任务。
	if err := tt.Click("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	data = c.host.Snapshot()
	if _, ok := data.TaskByID("0"); ok || len(data.Tasks) != before-2 {
		t.Fatalf("第二次删除未生效：tasks=%d", len(data.Tasks))
	}
	next := nextReminder(data, c.active, time.Now(), false)
	if next == "" || next == c.active {
		t.Fatalf("删除当前提醒任务后应切到下一条：active=%q next=%q", c.active, next)
	}
	if _, ok := data.TaskByID(next); !ok {
		t.Fatalf("下一条提醒任务应存在：next=%q", next)
	}
}

func TestDockDeleteFailureKeepsDataAndFeedbackThenRetries(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, fail: true, notify: true}
	c.host = host
	if err := tt.Click("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if host.commits != 1 || host.attempted == nil {
		t.Fatalf("应尝试提交一次：%d", host.commits)
	}
	if _, ok := host.attempted.TaskByID("0"); ok {
		t.Fatal("提交副本应只移除目标任务")
	}
	data := c.host.Snapshot()
	if task, ok := data.TaskByID("0"); !ok || task.Title != "需求 0" || len(data.Tasks) != 7 {
		t.Fatalf("写入失败不应改动当前数据：ok=%v task=%+v tasks=%d", ok, task, len(data.Tasks))
	}
	if c.deleteConfirm.Peek() == nil || !tt.HasExactText("确认删除") || !tt.HasExactText("取消") {
		t.Fatalf("写入失败应保留确认行：%v", tt.Texts())
	}
	if !tt.HasExactText("删除失败，请重试") || tt.HasExactText("删除后 30 天内可恢复") {
		t.Fatalf("写入失败应在行内显示可见反馈：%v", tt.Texts())
	}
	if !tt.HasExactText("需求 0") || !tt.HasExactText("需求 1") {
		t.Fatalf("失败后列表与标题应保持：%v", tt.Texts())
	}

	// 恢复写入后直接重试；宿主在 Commit 内重入刷新，验证状态不被旧确认覆盖。
	host.fail = false
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if host.commits != 2 || host.attempted == nil {
		t.Fatalf("重试应再次提交：%d", host.commits)
	}
	data = c.host.Snapshot()
	if _, ok := data.TaskByID("0"); ok || len(data.Tasks) != 6 {
		t.Fatalf("重试成功后应移除任务：tasks=%d", len(data.Tasks))
	}
	if c.deleteConfirm.Peek() != nil || tt.HasExactText("确认删除") || tt.HasExactText("删除失败，请重试") || !tt.HasExactText("需求 1") {
		t.Fatalf("重试成功后应关闭确认并刷新列表：%v", tt.Texts())
	}
	if data.Counts(time.Now()).Todo != 5 || data.Counts(time.Now()).Done != 1 {
		t.Fatalf("计数未随删除更新：%+v", data.Counts(time.Now()))
	}
}

func TestDockDeleteConfirmClearsOnSwitchPageAndCollapse(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	start := func() {
		t.Helper()
		if err := tt.Click("删除 需求 0"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		if c.deleteConfirm.Peek() == nil || !tt.HasExactText("确认删除") {
			t.Fatalf("未进入删除确认：%v", tt.Texts())
		}
	}
	// 切换页签后清除，切回也不残留。
	start()
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if c.deleteConfirm.Peek() != nil || tt.HasExactText("确认删除") || tt.HasExactText("取消") {
		t.Fatalf("切换页签后应清除确认：%v", tt.Texts())
	}
	if err := tt.Click("待办 6"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasExactText("确认删除") || !tt.HasExactText("需求 0") {
		t.Fatalf("切回待办不应恢复确认：%v", tt.Texts())
	}
	// 翻页（按钮与滚轮）同样清除。
	start()
	if err := tt.Click("›"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if c.deleteConfirm.Peek() != nil || c.page != 2 || !tt.HasExactText("需求 5") || tt.HasExactText("确认删除") {
		t.Fatalf("翻页后应清除确认：page=%d %v", c.page, tt.Texts())
	}
	if err := tt.Click("‹"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	start()
	tt.Wheel(ui.Point{X: drawerWidth / 2, Y: 180}, 0, 40, false, 0)
	tt.Frame()
	if c.deleteConfirm.Peek() != nil || c.page != 2 || tt.HasExactText("确认删除") {
		t.Fatalf("滚轮翻页后应清除确认：page=%d %v", c.page, tt.Texts())
	}
	if err := tt.Click("‹"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()

	// Esc 先取消确认，不收起抽屉。
	start()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if c.deleteConfirm.Peek() != nil || !c.drawerShown.Peek() || tt.HasExactText("确认删除") || !tt.HasExactText("需求 0") {
		t.Fatalf("Esc 应只取消确认：shown=%v %v", c.drawerShown.Peek(), tt.Texts())
	}

	// 收起抽屉后清除，重新展开不残留。
	start()
	c.setOpen(false)
	tt.Frame()
	if c.deleteConfirm.Peek() != nil {
		t.Fatal("收起抽屉应清除确认")
	}
	tt.Advance(time.Second)
	tt.Frame()
	c.setOpen(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if c.deleteConfirm.Peek() != nil || tt.HasExactText("确认删除") || !tt.HasExactText("需求 0") {
		t.Fatalf("重新展开不应残留确认：%v", tt.Texts())
	}
	if _, ok := c.host.Snapshot().TaskByID("0"); !ok {
		t.Fatal("取消或收起都不应删除任务")
	}
}

func TestDockDeleteKeepsTitleEditingAndDropsStaleDraft(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	// 给需求 0 留下未保存草稿，再取消需求 1 的编辑。
	openTitleEditor(t, tt, "需求 0")
	tt.Type("暂存")
	openTitleEditor(t, tt, "需求 1")
	if c.titleDrafts["0"] == nil {
		t.Fatal("切换编辑时应保留需求 0 的草稿")
	}
	if err := tt.Click("取消编辑"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("有未保存的修改") {
		t.Fatalf("应提示存在未保存草稿：%v", tt.Texts())
	}
	if err := tt.Click("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if c.titleDrafts["0"] != nil {
		t.Fatal("任务删除后应清理其标题草稿")
	}
	if _, ok := c.host.Snapshot().TaskByID("0"); ok || tt.HasText("有未保存的修改") {
		t.Fatalf("任务与草稿提示应消失：%v", tt.Texts())
	}

	// 编辑需求 1 时删除需求 2：打开确认与确认删除都不应抢走标题编辑焦点。
	openTitleEditor(t, tt, "需求 1")
	tt.Type("未保存")
	if err := tt.Click("删除 需求 2"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !tt.Focused(editTitleLabel) || !c.typing || !tt.HasExactText("确认删除") {
		t.Fatalf("打开删除确认不应打断标题编辑：focused=%v typing=%v %v", tt.Focused(editTitleLabel), c.typing, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !tt.Focused(editTitleLabel) || !c.typing {
		t.Fatalf("确认删除其他行不应抢走标题编辑焦点：focused=%v typing=%v", tt.Focused(editTitleLabel), c.typing)
	}
	if _, ok := c.host.Snapshot().TaskByID("2"); ok {
		t.Fatal("需求 2 应已删除")
	}
	tt.Key(0, ui.KeyEnter)
	got, ok := c.host.Snapshot().TaskByID("1")
	if !ok || got.Title != "需求 1未保存" {
		t.Fatalf("删除其他行后标题编辑应仍可保存：ok=%v task=%+v", ok, got)
	}
	tt.Frame()
	if tt.Focused(editTitleLabel) || !tt.HasExactText("需求 1未保存") {
		t.Fatalf("保存后应退出编辑并刷新标题：%v", tt.Texts())
	}

	// 删除后进入已保存草稿的任务，再取消编辑，不应恢复已删除任务的数据。
	openTitleEditor(t, tt, "需求 3")
	tt.Type("另一处")
	if err := tt.Click("取消编辑"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("删除 需求 3"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if c.titleDrafts["3"] != nil || len(c.host.Snapshot().Tasks) != 4 {
		t.Fatalf("删除带草稿的任务后状态异常：drafts=%d tasks=%d", len(c.titleDrafts), len(c.host.Snapshot().Tasks))
	}
}

func TestDockDeleteIconHoverChangesColor(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	_ = c
	trash, ok := tt.Find("删除 需求 0")
	if !ok {
		t.Fatal(tt.Texts())
	}
	accentPixels := func(r ui.Rect) int {
		img := tt.Image()
		n := 0
		for y := int(r.Y) + 2; y < int(r.Y+r.H)-2; y++ {
			for x := int(r.X) + 2; x < int(r.X+r.W)-2; x++ {
				px := img.RGBAAt(x, y)
				if int(px.R)-int(px.G) > 45 && int(px.R)-int(px.B) > 25 {
					n++
				}
			}
		}
		return n
	}
	if n := accentPixels(trash); n != 0 {
		t.Fatalf("未悬停的删除图标应保持低调灰色，却检测到 %d 个强调色像素", n)
	}
	if err := tt.Hover("删除 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if n := accentPixels(trash); n == 0 {
		t.Fatal("悬停删除图标应变为强调色")
	}
}

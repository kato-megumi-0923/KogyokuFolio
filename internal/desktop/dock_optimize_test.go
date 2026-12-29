package desktop

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

func dockPixel(tt *ui.Tester, x, y int) (r, g, b, a int) {
	px := tt.Image().RGBAAt(x, y)
	return int(px.R), int(px.G), int(px.B), int(px.A)
}

func dockBarTester(t *testing.T, opts ui.TesterOptions) (*Controller, *ui.Tester) {
	t.Helper()
	c := demoController()
	c.visible = true
	c.host = &testHost{model.DefaultData()}
	c.drawerShown = ui.NewSignal(false)
	tt := ui.NewTesterWith(c.drawerView, barWidth, barHeight, opts)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	tt.Frame()
	return c, tt
}

func TestDockShowsStageLabels(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	data := c.host.Snapshot()
	t0, _ := data.TaskByID("0")
	t0.Stage = model.StageDoing
	t1, _ := data.TaskByID("1")
	t1.Stage = model.StageVerify
	c.refreshDrawer()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("进行中") || !tt.HasText("待验证") {
		t.Fatalf("抽屉应展示进行中与待验证：%v", tt.Texts())
	}
	// 已完成后不再展示阶段。
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("进行中") || tt.HasText("待验证") {
		t.Fatalf("已完成视图不应展示待办阶段：%v", tt.Texts())
	}
}

func TestDockAllDoneEmptyState(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	d := c.host.Snapshot()
	keep := []model.Task{d.Tasks[0], d.Tasks[6]}
	d.Tasks = keep
	c.refreshDrawer()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasExactText("辛苦啦") || tt.HasExactText("暂无待办") || tt.HasExactText("需求 0") {
		t.Fatalf("全部完成后应显示辛苦啦空态：%v", tt.Texts())
	}
	r, ok := tt.Find("辛苦啦")
	if !ok {
		t.Fatal(tt.Texts())
	}
	img := tt.Image()
	colored := 0
	for y := int(r.Center().Y) - 16; y <= int(r.Center().Y)+16; y++ {
		for x := int(r.X) - 40; x < int(r.X)-6; x++ {
			if x < 0 || y < 0 || x >= int(drawerWidth) || y >= int(c.targetHeight()) {
				continue
			}
			px := img.RGBAAt(x, y)
			rr, gg, bb := int(px.R), int(px.G), int(px.B)
			if rr < 235 || gg < 235 || bb < 245 {
				colored++
			}
		}
	}
	if colored < 40 {
		t.Fatalf("辛苦啦左侧应显示 05 小玉图标，彩色像素仅 %d", colored)
	}

	// 完全没有任务时仍保持普通空态。
	c2, tt2 := mountDockTester(t, ui.TesterOptions{})
	c2.host.Snapshot().Tasks = nil
	c2.refreshDrawer()
	tt2.Frame()
	if !tt2.HasExactText("暂无待办") || tt2.HasExactText("辛苦啦") {
		t.Fatalf("没有任务时应显示暂无待办：%v", tt2.Texts())
	}
}

func TestDockMoodSyncAndTransitions(t *testing.T) {
	c := demoController()
	now := time.Unix(1800000000, 0)
	data := model.DefaultData()
	c.host = &testHost{data}
	c.syncDockMood(data, now)
	if c.dockMood.Peek() != (dockMood{}) || c.dockFlash.Peek() != 0 {
		t.Fatalf("初始空数据状态异常：%+v flash=%d", c.dockMood.Peek(), c.dockFlash.Peek())
	}

	// 临期 + 进行中：状态同时记录，临期优先呼吸，不显示进行中短段。
	task := model.NewTask("a", "临期", model.ProjectMisc, model.TypeFeat, now)
	task.SetDue(now.Add(30 * time.Minute))
	task.Stage = model.StageDoing
	data.Tasks = append(data.Tasks, task)
	c.syncDockMood(data, now)
	st := c.dockMood.Peek()
	if !st.approaching || st.overdue || !st.doing || st.quiet {
		t.Fatalf("临期/进行中状态异常：%+v", st)
	}
	if !dockBreathing(st, 0) || dockDoingSegment(st, 0) {
		t.Fatalf("临期应呼吸而非进行中短段：%+v", st)
	}
	if got := dockBarTarget(st); got != s.RGBA(242, 123, 142, .88) {
		t.Fatalf("临期底色异常：%+v", got)
	}

	// 逾期：稳定红，不呼吸、不显示进行中短段。
	task.SetDue(now.Add(-time.Minute))
	data.Tasks[0] = task
	c.syncDockMood(data, now)
	st = c.dockMood.Peek()
	if !st.overdue || st.approaching {
		t.Fatalf("逾期状态异常：%+v", st)
	}
	if dockBreathing(st, 0) || dockDoingSegment(st, 0) || dockBarTarget(st) != s.Hex("#bd354b") {
		t.Fatalf("逾期应为稳定红：%+v", st)
	}

	// 刚完成全部待办：递增一次绿色提示；再次同步不重复触发。
	task.MarkDone(now)
	data.Tasks[0] = task
	c.syncDockMood(data, now)
	if c.dockFlash.Peek() != 1 {
		t.Fatalf("完成全部待办应触发一次绿色提示：%d", c.dockFlash.Peek())
	}
	c.syncDockMood(data, now)
	if c.dockFlash.Peek() != 1 {
		t.Fatalf("重复同步不应再次触发绿色提示：%d", c.dockFlash.Peek())
	}
	if got := dockBarColor(c.dockMood.Peek(), 1, false); got != s.Hex("#1d8a56") {
		t.Fatalf("全部完成瞬间细条应为绿色：%+v", got)
	}
	if got := dockBarColor(c.dockMood.Peek(), 0, false); got == s.Hex("#1d8a56") {
		t.Fatalf("绿色提示结束后应回到常态底色：%+v", got)
	}

	// 删除最后一条待办（已完成数量未增加）不触发绿色提示。
	next := model.NewTask("b", "将被删除", model.ProjectMisc, model.TypeFeat, now)
	data.Tasks = append(data.Tasks, next)
	c.syncDockMood(data, now)
	data.Tasks = data.Tasks[:len(data.Tasks)-1]
	c.syncDockMood(data, now)
	if c.dockFlash.Peek() != 1 {
		t.Fatalf("删除待办不应误触发完成提示：%d", c.dockFlash.Peek())
	}

	// 进行中且无临期/逾期：常态底色并显示短段。
	doing := model.NewTask("c", "进行中", model.ProjectMisc, model.TypeFeat, now)
	doing.Stage = model.StageDoing
	data.Tasks = append(data.Tasks, doing)
	c.syncDockMood(data, now)
	st = c.dockMood.Peek()
	if !st.doing || st.approaching || st.overdue || !dockDoingSegment(st, 0) {
		t.Fatalf("进行中状态异常：%+v", st)
	}

	// 勿扰：灰色，不呼吸、不显示进行中短段。
	c.quiet = true
	c.syncDockMood(data, now)
	st = c.dockMood.Peek()
	if !st.quiet || dockBreathing(st, 0) || dockDoingSegment(st, 0) || dockBarTarget(st) != s.Hex("#9a9aa6") {
		t.Fatalf("勿扰灰状态异常：%+v", st)
	}
	if dockBreathing(dockMood{approaching: true, overdue: true}, 0) {
		t.Fatal("同时逾期与临期时应稳定红")
	}
	if dockBreathing(dockMood{approaching: true}, .5) {
		t.Fatal("全部完成绿色提示期间不应叠加呼吸")
	}
}

func TestDockBarCollapsedStates(t *testing.T) {
	now := time.Now()
	add := func(c *Controller, stage model.Stage, due time.Duration, overdue bool) *model.Task {
		t.Helper()
		task := model.NewTask("bar", "细条", model.ProjectMisc, model.TypeFeat, now)
		task.Stage = stage
		if due != 0 || overdue {
			if overdue {
				task.SetDue(now.Add(-time.Minute))
			} else {
				task.SetDue(now.Add(due))
			}
		}
		d := c.host.Snapshot()
		d.Tasks = append(d.Tasks, task)
		c.syncDockMood(d, now)
		return &d.Tasks[len(d.Tasks)-1]
	}
	sample := func(tt *ui.Tester) (r, g, b int) {
		t.Helper()
		tt.Frame()
		r, g, b, _ = dockPixel(tt, barWidth/2, barHeight/2)
		return
	}

	// 临期呼吸：像素随时间变化；减少动态效果时稳定不呼吸。
	c, tt := dockBarTester(t, ui.TesterOptions{})
	add(c, model.StageTodo, 30*time.Minute, false)
	r1, g1, b1 := sample(tt)
	tt.Advance(700 * time.Millisecond)
	r2, g2, b2 := sample(tt)
	if r1 == r2 && g1 == g2 && b1 == b2 {
		t.Fatalf("临期细条应呼吸变化：%d,%d,%d → %d,%d,%d", r1, g1, b1, r2, g2, b2)
	}

	cr, ctt := dockBarTester(t, ui.TesterOptions{ReduceMotion: true})
	add(cr, model.StageTodo, 30*time.Minute, false)
	rr1, gg1, bb1 := sample(ctt)
	ctt.Advance(700 * time.Millisecond)
	rr2, gg2, bb2 := sample(ctt)
	if rr1 != rr2 || gg1 != gg2 || bb1 != bb2 {
		t.Fatalf("减少动态效果时临期不应呼吸：%d,%d,%d → %d,%d,%d", rr1, gg1, bb1, rr2, gg2, bb2)
	}

	// 逾期稳定红，不随时间变化。
	oc, ott := dockBarTester(t, ui.TesterOptions{})
	add(oc, model.StageTodo, 0, true)
	or1, og1, ob1 := sample(ott)
	ott.Advance(700 * time.Millisecond)
	or2, og2, ob2 := sample(ott)
	if or1 != or2 || og1 != og2 || ob1 != ob2 {
		t.Fatalf("逾期细条应稳定：%d,%d,%d → %d,%d,%d", or1, og1, ob1, or2, og2, ob2)
	}
	if or1 <= og1+60 || or1 <= ob1+30 {
		t.Fatalf("逾期细条应为稳定红：%d,%d,%d", or1, og1, ob1)
	}

	// 进行中：细条上出现短段，左侧与右侧底色不同。
	dc, dtt := dockBarTester(t, ui.TesterOptions{})
	add(dc, model.StageDoing, 0, false)
	dtt.Frame()
	rLeft, gLeft, bLeft, _ := dockPixel(dtt, 20, barHeight/2)
	rRight, gRight, bRight, _ := dockPixel(dtt, 90, barHeight/2)
	if rLeft == rRight && gLeft == gRight && bLeft == bRight {
		t.Fatalf("进行中细条应显示短段：左=%d,%d,%d 右=%d,%d,%d", rLeft, gLeft, bLeft, rRight, gRight, bRight)
	}
	if rLeft >= rRight || gLeft >= gRight {
		t.Fatalf("进行中短段应比底色更深：左=%d,%d,%d 右=%d,%d,%d", rLeft, gLeft, bLeft, rRight, gRight, bRight)
	}

	// 勿扰：灰色，通道接近相等。
	qc, qtt := dockBarTester(t, ui.TesterOptions{})
	qc.quiet = true
	add(qc, model.StageTodo, 30*time.Minute, false)
	r, g, b := sample(qtt)
	if absInt(r-g) > 22 || absInt(g-b) > 26 || r > 190 {
		t.Fatalf("勿扰细条应为灰色：%d,%d,%d", r, g, b)
	}

	// 刚全部完成：短暂绿色，随后回到常态粉色。
	fc, ftt := dockBarTester(t, ui.TesterOptions{})
	task := add(fc, model.StageTodo, 0, false)
	// 重新同步一次，让首条待办已被控制器看到。
	fc.syncDockMood(fc.host.Snapshot(), now)
	*task = task.Clone()
	task.MarkDone(now)
	d := fc.host.Snapshot()
	d.Tasks[0] = task.Clone()
	fc.syncDockMood(d, now)
	fr, fg, fb := sample(ftt)
	if fg <= fr {
		t.Fatalf("全部完成瞬间细条应为绿色：%d,%d,%d", fr, fg, fb)
	}
	ftt.Advance(dockDoneFlash + 200*time.Millisecond)
	pr, pg, pb := sample(ftt)
	if !(pr > pg && pr > pb) {
		t.Fatalf("绿色提示结束后细条应回到常态粉色：%d,%d,%d", pr, pg, pb)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestDockReopenExitAnimation(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("需求 6"); !ok {
		t.Fatal(tt.Texts())
	}
	clickedAt := tt.Now()
	if err := tt.Click("撤回 需求 6"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	task, ok := c.host.Snapshot().TaskByID("6")
	if !ok || task.IsDone() || task.CompletedAt != nil {
		t.Fatalf("撤回应立即落盘：ok=%v task=%+v", ok, task)
	}
	check := c.checks["6"]
	if check == nil || !check.reopen {
		t.Fatalf("撤回应启动退场动效：%+v", c.checks)
	}
	if !tt.HasExactText("已完成 0") {
		t.Fatalf("撤回后计数应立即更新：%v", tt.Texts())
	}
	dockCheckAdvance(tt, clickedAt, 60*time.Millisecond)
	if !tt.HasExactText("需求 6") {
		t.Fatalf("动效前半段应保留原位行：%v", tt.Texts())
	}
	dockCheckAdvance(tt, clickedAt, reopenHold+reopenFade/2)
	if _, okMid := tt.Find("需求 6"); !okMid {
		t.Fatalf("淡出途中应仍可见原行：%v", tt.Texts())
	}
	if check.opacity.Peek() >= .8 || check.slide.Peek() <= 2 {
		t.Fatalf("撤回退场行应淡出并向右轻移：opacity=%v slide=%v", check.opacity.Peek(), check.slide.Peek())
	}
	dockCheckAdvance(tt, clickedAt, reopenEnd+60*time.Millisecond)
	if tt.HasExactText("需求 6") || c.checks["6"] != nil || c.checkLoop.Running() {
		t.Fatalf("退场结束后应移除原行并停止动画：%v", tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !c.depth.Settled() || !tt.HasExactText("还没有已完成的需求") {
		t.Fatalf("撤回后空态与高度应收敛：settled=%v %v", c.depth.Settled(), tt.Texts())
	}
}

// undoTestHost 可选实现撤销接口，模拟宿主维护最近一次操作消息与恢复数据。
type undoTestHost struct {
	*deleteTestHost
	msg   string
	saved *model.Data
	undos int
}

func (h *undoTestHost) UndoMessage() string { return h.msg }

func (h *undoTestHost) UndoLast() bool {
	h.undos++
	h.msg = ""
	if h.saved != nil {
		h.testHost.data = h.saved
		h.saved = nil
	}
	return true
}

func TestDockUndoInTodoKeepsInputAndEditingFocus(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &undoTestHost{deleteTestHost: &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}}
	c.host = host
	const placeholder = "＋ 速记一条需求，回车保存…"
	if err := tt.Focus(placeholder); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("草稿")
	height := c.targetHeight()

	// 速记聚焦时出现撤销条：覆盖在原位置，但不卸载输入框、不抢焦点。
	host.msg = "已移至最近删除 · 1 条"
	c.refreshDrawer()
	tt.Frame()
	if !tt.HasExactText("已移至最近删除 · 1 条") || !tt.HasExactText("撤销") {
		t.Fatalf("待办底部应显示撤销条：%v", tt.Texts())
	}
	if c.targetHeight() != height {
		t.Fatalf("待办撤销条应占据原速记高度：got=%d want=%d", c.targetHeight(), height)
	}
	if !tt.Focused(placeholder) || !c.typing {
		t.Fatalf("撤销条出现不应打断速记输入：focused=%v typing=%v", tt.Focused(placeholder), c.typing)
	}
	tt.Type("继续")
	if c.draft.Peek() != "草稿继续" {
		t.Fatalf("速记输入被中断：%q", c.draft.Peek())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if host.undos != 1 || c.undoMessage() != "" {
		t.Fatalf("点击撤销应调用宿主撤销：undos=%d msg=%q", host.undos, c.undoMessage())
	}
	if tt.HasExactText("撤销") || !tt.Focused(placeholder) || !c.typing || c.draft.Peek() != "草稿继续" {
		t.Fatalf("撤销后应恢复速记框并保留焦点与草稿：focused=%v typing=%v draft=%q texts=%v", tt.Focused(placeholder), c.typing, c.draft.Peek(), tt.Texts())
	}

	// 标题编辑中：撤销条出现与点击都不应抢走编辑焦点，编辑内容可继续保存。
	openTitleEditor(t, tt, "需求 1")
	tt.Type("修改中")
	host.msg = "已移至最近删除 · 1 条"
	c.refreshDrawer()
	tt.Frame()
	if !tt.Focused(editTitleLabel) || !c.typing {
		t.Fatalf("撤销条出现不应打断标题编辑：focused=%v typing=%v", tt.Focused(editTitleLabel), c.typing)
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !tt.Focused(editTitleLabel) || !c.typing || host.undos != 2 {
		t.Fatalf("点击撤销不应抢走标题编辑焦点：focused=%v typing=%v undos=%d", tt.Focused(editTitleLabel), c.typing, host.undos)
	}
	tt.Type("完成")
	tt.Key(0, ui.KeyEnter)
	if got := c.host.Snapshot().Tasks[1]; got.Title != "需求 1修改中完成" {
		t.Fatalf("撤销不应影响标题编辑保存：%+v", got)
	}
}

func TestDockUndoInDoneRestoresDeletedTaskAndHeight(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &undoTestHost{deleteTestHost: &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}}
	c.host = host
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	doneH := c.targetHeight()
	before := c.host.Snapshot().Clone()

	if err := tt.Click("删除 需求 6"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if _, ok := c.host.Snapshot().TaskByID("6"); ok {
		t.Fatal("需求 6 应已删除")
	}
	host.saved = before
	host.msg = "已移至最近删除 · 1 条"
	c.refreshDrawer()
	tt.Frame()
	wantH := doneH + 42
	if c.targetHeight() != wantH || c.depth.Target() != float32(wantH) {
		t.Fatalf("已完成视图出现撤销条应增高 42：target=%d depth=%v want=%d", c.targetHeight(), c.depth.Target(), wantH)
	}
	if !tt.HasExactText("已移至最近删除 · 1 条") || !tt.HasExactText("撤销") {
		t.Fatalf("已完成视图底部应显示撤销条：%v", tt.Texts())
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(wantH) {
		t.Fatalf("撤销条高度未稳定：settled=%v depth=%v", c.depth.Settled(), c.depth.Peek())
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if host.undos != 1 || c.undoMessage() != "" {
		t.Fatalf("应调用宿主撤销：undos=%d msg=%q", host.undos, c.undoMessage())
	}
	if task, ok := c.host.Snapshot().TaskByID("6"); !ok || !task.IsDone() {
		t.Fatalf("撤销删除应恢复已完成任务：ok=%v task=%+v", ok, task)
	}
	if !tt.HasExactText("需求 6") || tt.HasExactText("撤销") || c.targetHeight() != doneH {
		t.Fatalf("撤销后应移除撤销条并恢复列表与高度：target=%d want=%d texts=%v", c.targetHeight(), doneH, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(doneH) {
		t.Fatalf("撤销条消失后高度应收敛：settled=%v depth=%v", c.depth.Settled(), c.depth.Peek())
	}
}

func TestDockPinFeedbackAndDragReorder(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host

	// 置顶切换会给图钉一次轻量回弹，并立即写入数据。
	if err := tt.Click("置顶 需求 4"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !c.host.Snapshot().Tasks[4].Pinned || len(c.pinPulse) == 0 {
		t.Fatalf("置顶应写入并记录回弹反馈：pinned=%v pulses=%v", c.host.Snapshot().Tasks[4].Pinned, c.pinPulse)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasExactText("取消置顶 需求 4") {
		t.Fatalf("置顶反馈后按钮应为取消置顶：%v", tt.Texts())
	}
	// 先取消置顶，再以 0、1、2 建立可预期的置顶初始顺序。
	for _, label := range []string{"取消置顶 需求 4", "置顶 需求 0", "置顶 需求 1", "置顶 需求 2"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	}
	pinnedOrder := func() (ids []string, orders []int) {
		for _, t := range c.host.Snapshot().FilterTasks(model.Filter{View: model.ViewTodo}, time.Now()) {
			if t.Pinned {
				ids = append(ids, t.ID)
				orders = append(orders, t.PinOrder)
			}
		}
		return
	}
	ids, _ := pinnedOrder()
	if len(ids) != 3 || ids[0] != "0" || ids[1] != "1" || ids[2] != "2" {
		t.Fatalf("置顶初始顺序异常：%v", ids)
	}

	// 把第一条置顶行往下拖到第三条标题上：应插到第三条之前。
	from, ok1 := tt.Find("需求 0")
	to, ok2 := tt.Find("需求 2")
	if !ok1 || !ok2 || from.Y >= to.Y {
		t.Fatalf("找不到拖拽坐标：from=%v to=%v", from, to)
	}
	commits := host.commits
	tt.Drag(from.Center(), to.Center())
	tt.Frame()
	ids, orders := pinnedOrder()
	if len(ids) != 3 || ids[0] != "1" || ids[1] != "0" || ids[2] != "2" {
		t.Fatalf("向下拖动置顶行未生效：%v %v", ids, orders)
	}
	if orders[0] != 1 || orders[1] != 2 || orders[2] != 3 {
		t.Fatalf("置顶顺序号应连续：%v", orders)
	}
	if host.commits != commits+1 || host.attempted == nil {
		t.Fatalf("拖动应通过宿主提交一次：%d → %d", commits, host.commits)
	}
	if committed, ok := host.attempted.TaskByID("0"); !ok || !committed.Pinned {
		t.Fatal("提交的副本应保留任务与置顶状态")
	}

	// 拖到所有置顶行下方：beforeID 为空，放到置顶末尾。
	tt.Advance(time.Second)
	tt.Frame()
	from, _ = tt.Find("需求 0")
	last, _ := tt.Find("需求 2")
	if from.Y >= last.Y {
		t.Fatalf("拖动前顺序异常：%v %v", from, last)
	}
	tt.Drag(from.Center(), ui.Point{X: from.Center().X, Y: last.Y + 36})
	tt.Frame()
	ids, _ = pinnedOrder()
	if len(ids) != 3 || ids[0] != "1" || ids[1] != "2" || ids[2] != "0" {
		t.Fatalf("拖到末尾应在置顶组内循环：%v", ids)
	}

	// 向上拖到第一条之前。
	tt.Advance(time.Second)
	tt.Frame()
	from, _ = tt.Find("需求 2")
	first, _ := tt.Find("需求 1")
	tt.Drag(from.Center(), first.Center())
	tt.Frame()
	ids, _ = pinnedOrder()
	if len(ids) != 3 || ids[0] != "2" || ids[1] != "1" || ids[2] != "0" {
		t.Fatalf("向上拖动置顶行未生效：%v", ids)
	}

	// 未置顶行不可拖动；拖动不提交也不误触发标题编辑。
	tt.Advance(time.Second)
	tt.Frame()
	unpinned, okU := tt.Find("需求 3")
	pinned, okP := tt.Find("需求 2")
	beforeCommits := host.commits
	if !okU || !okP {
		t.Fatal(tt.Texts())
	}
	tt.Drag(unpinned.Center(), pinned.Center())
	tt.Frame()
	if host.commits != beforeCommits {
		t.Fatalf("未置顶行不应被拖动排序：commits=%d", host.commits)
	}
	if c.titleEdit.Peek() != nil {
		t.Fatal("拖动未置顶行不应误触发标题编辑")
	}

	// 置顶行轻点标题仍能进入标题编辑（拖动阈值不吞点击）。
	tt.Frame()
	if err := tt.Click("需求 2"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !tt.Focused(editTitleLabel) {
		t.Fatalf("置顶行标题点击应进入编辑：%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
}

func TestDockPinDragIndicatorAndCancel(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host
	d := c.host.Snapshot()
	for i, id := range []string{"0", "1", "2"} {
		task, _ := d.TaskByID(id)
		task.Pinned = true
		task.PinOrder = i + 1
	}
	c.refreshDrawer()
	tt.Advance(time.Second)
	tt.Frame()
	from, _ := tt.Find("需求 0")
	to, _ := tt.Find("需求 2")
	tt.PressButton(from.Center(), 0, 1)
	tt.MoveTo(to.Center())
	tt.Frame()
	if c.pinDrag == nil || !c.pinDrag.active.Peek() || c.pinDrag.before.Peek() != "2" || c.pinDrag.tail.Peek() != "2" {
		t.Fatalf("拖动中应显示插入位置：%+v", c.pinDrag)
	}
	commits := host.commits
	// 在原位松手不算移动，且插入指示应清除。
	tt.ReleaseButton(from.Center(), 0)
	tt.Frame()
	if c.pinDrag.active.Peek() || c.pinDrag.before.Peek() != "" || host.commits != commits {
		t.Fatalf("原位松手不应提交或留下指示：active=%v before=%q commits=%d→%d", c.pinDrag.active.Peek(), c.pinDrag.before.Peek(), commits, host.commits)
	}
	if tt.HasExactText("编辑需求标题") {
		t.Fatal("拖动不应误进入标题编辑")
	}
}

func TestDockDropTargetAcrossPages(t *testing.T) {
	now := time.Unix(1800000000, 0)
	data := model.DefaultData()
	for i := range 7 {
		task := model.NewTask(string(rune('a'+i)), "置顶", model.ProjectMisc, model.TypeFeat, now)
		task.Pinned = true
		task.PinOrder = i + 1
		data.Tasks = append(data.Tasks, task)
	}
	page1 := data.FilterTasks(model.Filter{View: model.ViewTodo}, now)[:5]
	if got := nextPinnedAfterPage(data, now, 1, len(page1)); got != "f" {
		t.Fatalf("第一页之后的置顶任务应指向下一页首条：%q", got)
	}
	if got := drawerDropBefore(page1, "a", 1000, "f"); got != "f" {
		t.Fatalf("拖到第一页底部应落在下一页首条置顶任务之前：%q", got)
	}
	if got := nextPinnedAfterPage(data, now, 2, 2); got != "" {
		t.Fatalf("最后一页之后不应再有置顶任务：%q", got)
	}
	// 行中点之上插入该行之前，之下越过该行。
	y1 := float32(drawerListTop + drawerRowStep + drawerRowStep/2)
	if got := drawerDropBefore(page1, "a", y1-1, "f"); got != "b" {
		t.Fatalf("首个置顶行中点之上应插到它之前：%q", got)
	}
	if got := drawerDropBefore(page1, "a", y1+1, "f"); got != "c" {
		t.Fatalf("越过首个置顶行中点应插到下一条之前：%q", got)
	}
}

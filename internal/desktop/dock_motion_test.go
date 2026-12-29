package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func mountDockTester(t *testing.T, opts ui.TesterOptions) (*Controller, *ui.Tester) {
	t.Helper()
	c := demoController()
	c.visible = true
	tt := ui.NewTesterWith(c.drawerView, drawerWidth, 364, opts)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	tt.Frame()
	return c, tt
}

func TestDockMotionOff(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	c.host.Snapshot().Settings.Motion = "off"
	for _, open := range []bool{false, true} {
		c.setOpen(open)
		tt.Frame()
		if !c.travel.Settled() || (c.travel.Peek() == 1) != open {
			t.Fatal(c.travel.Peek(), open)
		}
	}
}

func TestDockReverseMidMotionKeepsPage(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	first, ok := tt.Find("›")
	if !ok {
		t.Fatal("找不到下一页")
	}
	if err := tt.Click("›"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if c.page != 2 || !tt.HasExactText("需求 5") || tt.HasExactText("需求 4") {
		t.Fatalf("page=%d texts=%v", c.page, tt.Texts())
	}
	if last, ok := tt.Find("›"); !ok || last.Y != first.Y {
		t.Fatalf("末页翻页条跳动：%v → %v", first, last)
	}

	// 收起途中反向展开：从当前进度继续，不重置页码。
	c.setOpen(false)
	tt.Frame()
	tt.Advance(64 * time.Millisecond)
	tt.Frame()
	if c.travel.Settled() || c.travel.Peek() <= 0 || c.travel.Peek() >= 1 {
		t.Fatalf("collapse did not start: settled=%v travel=%v", c.travel.Settled(), c.travel.Peek())
	}
	if c.drawerShown.Peek() {
		t.Fatal("collapse should clear drawerShown")
	}
	c.hover(true)
	if !c.drawerShown.Peek() || c.page != 2 {
		t.Fatalf("reverse should reopen on page 2: shown=%v page=%d", c.drawerShown.Peek(), c.page)
	}
	tt.Frame()
	if c.travel.Settled() || c.travel.Peek() <= 0 || c.travel.Peek() >= 1 {
		t.Fatalf("reverse should continue from current progress: settled=%v travel=%v", c.travel.Settled(), c.travel.Peek())
	}

	// 展开途中再次反向收起，再反向展开，仍保留页码。
	c.setOpen(false)
	tt.Frame()
	tt.Advance(32 * time.Millisecond)
	tt.Frame()
	if c.travel.Settled() || c.travel.Peek() <= 0 || c.travel.Peek() >= 1 {
		t.Fatalf("second collapse did not start: settled=%v travel=%v", c.travel.Settled(), c.travel.Peek())
	}
	c.hover(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !c.travel.Settled() || c.travel.Peek() != 1 {
		t.Fatalf("reopen did not settle at 1: settled=%v travel=%v", c.travel.Settled(), c.travel.Peek())
	}
	if c.page != 2 || !tt.HasExactText("需求 5") || tt.HasExactText("需求 4") {
		t.Fatalf("page lost after reversal: page=%d texts=%v", c.page, tt.Texts())
	}

	// 完全收到底后重新展开才回到第一页。
	c.setOpen(false)
	tt.Advance(time.Second)
	tt.Frame()
	if !c.travel.Settled() || c.travel.Peek() != 0 || tt.HasExactText("需求 5") {
		t.Fatalf("full collapse: settled=%v travel=%v texts=%v", c.travel.Settled(), c.travel.Peek(), tt.Texts())
	}
	c.setOpen(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if c.page != 1 || !tt.HasExactText("需求 0") || tt.HasExactText("需求 5") || !c.travel.Settled() || c.travel.Peek() != 1 {
		t.Fatalf("fresh open should start at page 1: page=%d travel=%v settled=%v texts=%v", c.page, c.travel.Peek(), c.travel.Settled(), tt.Texts())
	}
}

func TestDockReduceMotionSkipsMotion(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{ReduceMotion: true})
	if !c.travel.Settled() || c.travel.Peek() != 1 || !tt.HasExactText("需求 4") {
		t.Fatalf("initial open: settled=%v travel=%v texts=%v", c.travel.Settled(), c.travel.Peek(), tt.Texts())
	}

	// 切页高度过渡在减少动画下直接到位。
	todoH, doneH := c.targetHeight(), drawerHeight(c.host.Snapshot().Counts(time.Now()).Done, true)
	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(doneH) || !tt.HasExactText("需求 6") {
		t.Fatalf("done tab should settle immediately: doneH=%d settled=%v depth=%v texts=%v", doneH, c.depth.Settled(), c.depth.Peek(), tt.Texts())
	}
	if err := tt.Click("待办 6"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(todoH) || !tt.HasExactText("需求 0") {
		t.Fatalf("todo tab should settle immediately: todoH=%d settled=%v depth=%v texts=%v", todoH, c.depth.Settled(), c.depth.Peek(), tt.Texts())
	}

	c.setOpen(false)
	tt.Frame()
	if !c.travel.Settled() || c.travel.Peek() != 0 || tt.HasExactText("需求 0") {
		t.Fatalf("collapse should finish at once: settled=%v travel=%v texts=%v", c.travel.Settled(), c.travel.Peek(), tt.Texts())
	}
	c.setOpen(true)
	tt.Frame()
	if !c.travel.Settled() || c.travel.Peek() != 1 || !tt.HasExactText("需求 0") {
		t.Fatalf("open should finish at once: settled=%v travel=%v texts=%v", c.travel.Settled(), c.travel.Peek(), tt.Texts())
	}
}

func TestDockWheelAndTouchpadPaging(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	p := ui.Point{X: drawerWidth / 2, Y: 180}
	check := func(wantPage int, wantText, rejectText string) {
		t.Helper()
		if c.page != wantPage || !tt.HasExactText(wantText) || tt.HasExactText(rejectText) {
			t.Fatalf("want page %d (%s): page=%d texts=%v", wantPage, wantText, c.page, tt.Texts())
		}
	}
	check(1, "需求 4", "需求 5")

	// 鼠标滚轮一格即可翻页，并在页边夹紧。
	tt.Wheel(p, 0, 40, false, 0)
	check(2, "需求 5", "需求 4")
	tt.Wheel(p, 0, 40, false, 0)
	check(2, "需求 5", "需求 4")
	tt.Wheel(p, 0, -40, false, 0)
	check(1, "需求 0", "需求 5")
	tt.Wheel(p, 0, -40, false, 0)
	check(1, "需求 0", "需求 5")

	// 触控板精确滚动按累计距离跨过阈值才翻页。
	tt.SendScroll(p, ui.ScrollEvent{DY: 30, Precise: true, Phase: ui.ScrollBegan})
	tt.SendScroll(p, ui.ScrollEvent{DY: 17, Precise: true, Phase: ui.ScrollMoved})
	check(1, "需求 0", "需求 5")
	tt.SendScroll(p, ui.ScrollEvent{DY: 1, Precise: true, Phase: ui.ScrollMoved})
	check(2, "需求 5", "需求 4")
	if c.wheel != 0 {
		t.Fatalf("accumulator should reset after flip: %v", c.wheel)
	}

	// 惯性滚动不翻页。
	tt.SendScroll(p, ui.ScrollEvent{DY: -200, Precise: true, Momentum: true})
	check(2, "需求 5", "需求 4")

	// 触控板反向滚动重新累计，不会把之前的正向距离带到反向。
	tt.SendScroll(p, ui.ScrollEvent{DY: 30, Precise: true})
	check(2, "需求 5", "需求 4")
	tt.SendScroll(p, ui.ScrollEvent{DY: -70, Precise: true})
	check(1, "需求 0", "需求 5")

	// 超过 200ms 没有滚动，之前的累计作废。
	tt.SendScroll(p, ui.ScrollEvent{DY: 40, Precise: true})
	check(1, "需求 0", "需求 5")
	tt.Advance(250 * time.Millisecond)
	tt.SendScroll(p, ui.ScrollEvent{DY: 20, Precise: true})
	check(1, "需求 0", "需求 5")

	// 新手势开始也会清空之前的累计。
	tt.Advance(250 * time.Millisecond)
	tt.SendScroll(p, ui.ScrollEvent{DY: 40, Precise: true, Phase: ui.ScrollMoved})
	check(1, "需求 0", "需求 5")
	tt.SendScroll(p, ui.ScrollEvent{DY: 20, Precise: true, Phase: ui.ScrollBegan})
	check(1, "需求 0", "需求 5")
}

func TestDockTypingStaysOpenAndEscapeCloses(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	const placeholder = "＋ 速记一条需求，回车保存…"
	if err := tt.Focus(placeholder); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !c.typing || !tt.Focused(placeholder) {
		t.Fatalf("focus should start typing: typing=%v focused=%v", c.typing, tt.Focused(placeholder))
	}

	// 聚焦速记时指针移出面板，等待超过收起延时也不应关闭。
	tt.MoveTo(ui.Point{X: drawerWidth / 2, Y: 180})
	tt.MoveTo(ui.Point{X: -20, Y: -20})
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !c.drawerShown.Peek() || !c.typing || c.travel.Peek() != 1 || !c.travel.Settled() || !tt.HasExactText("需求 0") {
		t.Fatalf("typing should keep drawer open: shown=%v typing=%v travel=%v settled=%v texts=%v", c.drawerShown.Peek(), c.typing, c.travel.Peek(), c.travel.Settled(), tt.Texts())
	}

	// Esc 关闭并退出输入状态。
	tt.Type("保留草稿")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if c.drawerShown.Peek() || c.typing {
		t.Fatalf("Escape should close and clear typing: shown=%v typing=%v", c.drawerShown.Peek(), c.typing)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !c.travel.Settled() || c.travel.Peek() != 0 || tt.HasExactText("需求 0") {
		t.Fatalf("Escape collapse did not finish: settled=%v travel=%v texts=%v", c.travel.Settled(), c.travel.Peek(), tt.Texts())
	}
	c.setOpen(true)
	tt.Advance(time.Second)
	tt.Frame()
	if c.draft.Peek() != "保留草稿" || c.typing {
		t.Fatal("重新展开应保留草稿，且不主动抢焦点")
	}
}

func TestDockCancelHoverAndDragLock(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	c.hover(false)
	tt.Advance(210 * time.Millisecond)
	if !c.drawerShown.Peek() {
		t.Fatal("尚未到离开延迟就收起")
	}
	c.hover(true)
	tt.Advance(300 * time.Millisecond)
	if !c.drawerShown.Peek() {
		t.Fatal("移回后仍收起")
	}
	c.dragging = true
	c.hover(false)
	tt.Advance(time.Second)
	if !c.drawerShown.Peek() || c.cancelHover != nil {
		t.Fatal("拖动中应锁定展开")
	}
	c.dragging = false
	c.hover(false)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if c.drawerShown.Peek() || c.travel.Peek() != 0 {
		t.Fatal("松手后离开应恢复收起")
	}
	c.waitForLeave = true
	c.hover(true)
	if c.cancelHover != nil {
		t.Fatal("细条松手后不应被补发的移入唤起")
	}
	c.hover(false)
	c.hover(true)
	if c.cancelHover == nil {
		t.Fatal("再次移入后应响应悬停")
	}
	c.hover(false)
	if c.cancelHover != nil {
		t.Fatal("快速划过应取消展开")
	}
}

func TestDockTabSwitchAnimatesHeight(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	todoH := c.targetHeight()
	doneH := drawerHeight(c.host.Snapshot().Counts(time.Now()).Done, true)
	if todoH <= doneH {
		t.Fatalf("demo heights should differ: todo=%d done=%d", todoH, doneH)
	}
	if !c.depth.Settled() || c.depth.Peek() != float32(todoH) {
		t.Fatalf("initial depth: settled=%v depth=%v want %d", c.depth.Settled(), c.depth.Peek(), todoH)
	}

	if err := tt.Click("已完成 1"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	mid := c.depth.Peek()
	if c.depth.Settled() || mid <= float32(doneH) || mid >= float32(todoH) || c.depth.Target() != float32(doneH) {
		t.Fatalf("height transition to done: settled=%v depth=%v target=%v done=%d", c.depth.Settled(), mid, c.depth.Target(), doneH)
	}
	if !tt.HasExactText("需求 6") || c.page != 1 {
		t.Fatalf("done content should show during transition: page=%d texts=%v", c.page, tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(doneH) || c.targetHeight() != doneH {
		t.Fatalf("done height did not settle: settled=%v depth=%v target=%d", c.depth.Settled(), c.depth.Peek(), c.targetHeight())
	}
	if r, ok := tt.Find("需求 6"); !ok || r.Y+r.H > float32(doneH) {
		t.Fatalf("done row outside final height: ok=%v rect=%+v height=%d", ok, r, doneH)
	}

	if err := tt.Click("待办 6"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	mid = c.depth.Peek()
	if c.depth.Settled() || mid <= float32(doneH) || mid >= float32(todoH) || c.depth.Target() != float32(todoH) {
		t.Fatalf("height transition to todo: settled=%v depth=%v target=%v todo=%d", c.depth.Settled(), mid, c.depth.Target(), todoH)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !c.depth.Settled() || c.depth.Peek() != float32(todoH) || c.targetHeight() != todoH {
		t.Fatalf("todo height did not settle: settled=%v depth=%v target=%d", c.depth.Settled(), c.depth.Peek(), c.targetHeight())
	}
	if !tt.HasExactText("需求 0") || tt.HasExactText("需求 6") {
		t.Fatalf("todo content after switch back: %v", tt.Texts())
	}
}

func TestDockFrameLeftAndRightEdges(t *testing.T) {
	depths := []float32{float32(drawerHeight(1, true)), float32(drawerHeight(6, false))}
	offsets := []int{0, (drawerWidth - barWidth) / 2, drawerWidth - barWidth}
	for _, depth := range depths {
		d := int(depth)
		for _, offset := range offsets {
			start := dockFrame(0, depth, offset)
			wantStart := mygo.Rectangle{X: offset, Width: barWidth, Height: barHeight}
			if start != wantStart {
				t.Fatalf("p=0 offset=%d depth=%d: got %+v want %+v", offset, d, start, wantStart)
			}
			end := dockFrame(1, depth, offset)
			wantEnd := mygo.Rectangle{X: 0, Width: drawerWidth, Height: d}
			if end != wantEnd {
				t.Fatalf("p=1 offset=%d depth=%d: got %+v want %+v", offset, d, end, wantEnd)
			}
			prev := start
			for i := 1; i <= 1024; i++ {
				p := float32(i) / 1024
				r := dockFrame(p, depth, offset)
				if r.X < 0 || r.X+r.Width > drawerWidth {
					t.Fatalf("p=%v offset=%d: frame %+v exceeds drawer width %d", p, offset, r, drawerWidth)
				}
				if r.X > prev.X || r.Width < prev.Width || r.Height < prev.Height {
					t.Fatalf("p=%v offset=%d: frame %+v regresses from %+v", p, offset, r, prev)
				}
				if offset == 0 && r.X != 0 {
					t.Fatalf("left anchored frame moved its left edge: p=%v %+v", p, r)
				}
				if offset == drawerWidth-barWidth && r.X+r.Width != drawerWidth {
					t.Fatalf("right anchored frame lost its right edge: p=%v %+v", p, r)
				}
				prev = r
			}
		}
	}
}

package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const (
	barHeight    = 6
	drawerRadius = 18
)

func drawerHeight(n int, done bool) int {
	h := 62 + max(1, min(pageSize, n))*46
	if !done {
		h += 42
	}
	if n > pageSize {
		h += 30
	}
	return h
}

func (c *Controller) targetHeight() int {
	counts := c.host.Snapshot().Counts(time.Now())
	if c.done {
		h := drawerHeight(counts.Done+c.reopenChecks(), true)
		if c.undoMessage() != "" {
			h += 42
		}
		return h
	}
	h := drawerHeight(counts.Todo+len(c.checks)-c.reopenChecks(), false)
	if c.showDockOptions() {
		h += dockOptionsHeight
	}
	return h
}

func (c *Controller) reopenChecks() int {
	n := 0
	for _, check := range c.checks {
		if check.reopen {
			n++
		}
	}
	return n
}

func (c *Controller) refreshDisplay() {
	if c.stopped {
		return
	}
	c.display = mygo.Screen.PrimaryDisplay()
	c.dragging = false
	c.waitForLeave = false
	c.cancelDelay()
	c.bump()
	c.place()
	c.tick()
}

func (c *Controller) setDockVisible(visible bool) {
	if c.visible != visible {
		c.visible = visible
		// 提醒面板只在常驻横条可见时提供「查看待办」入口。
		c.reminderRevision.Update(func(n int) int { return n + 1 })
	}
}

func (c *Controller) syncDock(due bool) {
	if !c.visible && c.drawerShown.Peek() {
		c.dragging = false
		c.setOpen(false)
	}
	if c.blocked || (!c.visible && !due && !c.island.showing() && !c.island.saving) {
		c.dockOptions.closePopovers()
		c.clearChecks()
		if c.drawer != nil && c.drawer.IsVisible() {
			c.island.reset()
			c.cancelDelay()
			c.dragging, c.typing = false, false
			c.waitForLeave = false
			c.clearDeleteConfirm()
			if c.dockCtx != nil {
				c.dockCtx.Blur()
			}
			c.drawer.Hide()
			c.drawerShown.Set(false)
			if c.travel != nil {
				c.travel.Jump(0)
			}
			c.setRegion(mygo.Rectangle{})
			c.place()
		}
		return
	}
	if c.drawer == nil {
		c.drawer = c.newDock()
	}
	if !c.drawer.IsVisible() {
		c.place()
		c.drawer.ShowInactive()
	}
	// 窗口变形和换屏时 Windows 不一定会再发一次离开事件。
	if c.drawerShown.Peek() && !c.dragging && !c.typing && c.cancelHover == nil && !c.inside() {
		c.hover(false)
	}
}

// 只有动画期间的透明留白需要穿透。静止时窗口与内容等大，移除区域，
// MyGo 就会停止 Windows 的光标位置检查。
func (c *Controller) setRegion(r mygo.Rectangle) {
	if c.region == r || c.drawer == nil {
		return
	}
	c.region = r
	if r.Width == 0 {
		c.drawer.SetInputRegion(nil)
	} else {
		c.drawer.SetInputRegion([]mygo.Rectangle{r})
	}
}

func (c *Controller) dockRect(w, h int) mygo.Rectangle {
	b := c.display.Bounds
	return mygo.Rectangle{X: b.X + left(c.host.Snapshot().Settings.DockXRatio, b.Width, w), Y: b.Y, Width: w, Height: h}
}

func (c *Controller) place() {
	if c.drawer != nil && !c.dragging {
		r := c.dockRect(barWidth, barHeight)
		if c.drawerShown.Peek() || c.travel != nil && c.travel.Peek() > 0 {
			h := c.targetHeight()
			if c.depth != nil && c.travel.Peek() > 0 {
				h = max(h, int(math.Ceil(float64(c.depth.Peek()))))
			}
			r = c.dockRect(drawerWidth, h)
		}
		if c.island.showing() {
			w, h := c.island.extent()
			r = c.dockRect(max(r.Width, w), max(r.Height, h))
			if c.island.floating {
				r.Y += islandGap
				r.Height -= islandGap
			}
		}
		if c.drawer.Bounds() != r {
			c.drawer.SetBounds(r)
		}
	}
}

func (c *Controller) setOpen(open bool) {
	c.cancelDelay()
	if c.drawerShown.Peek() == open || c.dragging || c.stopped {
		return
	}
	if open && (!c.visible || c.blocked || c.island.showing()) {
		return
	}
	if !open {
		c.dockOptions.closePopovers()
		c.typing = false
		if len(c.checks) > 0 {
			c.clearChecks()
			c.refreshDrawer()
		}
		c.clearDeleteConfirm()
		if c.dockCtx != nil {
			c.dockCtx.Blur()
		}
		c.releaseInput()
	} else if c.travel == nil || c.travel.Peek() == 0 {
		c.done, c.page = false, 1
		c.bump()
		if c.depth != nil {
			c.depth.Jump(float32(c.targetHeight()))
		}
	}
	c.drawerShown.Set(open)
	if !open {
		c.resumeReminder()
	}
	if open {
		c.place()
	}
}

func (c *Controller) cancelDelay() {
	if c.cancelHover != nil {
		c.cancelHover()
		c.cancelHover = nil
	}
}

func (c *Controller) canHoverDock() bool {
	return c.visible && !c.stopped && !c.blocked && c.dockCtx != nil &&
		!c.dragging && !c.typing && !c.dockOptions.menuOpen() &&
		(c.pinDrag == nil || !c.pinDrag.active.Peek())
}

func (c *Controller) hover(in bool) {
	c.cancelDelay()
	if !c.drawerShown.Peek() && c.island.showing() {
		c.islandHover(in)
		return
	}
	if !in {
		c.waitForLeave = false
	}
	if c.waitForLeave {
		return
	}
	if !c.canHoverDock() || in == c.drawerShown.Peek() {
		return
	}
	if in && c.travel != nil && c.travel.Peek() > 0 {
		c.setOpen(true) // 尚未收到底，沿当前曲线反向展开，保留页码。
		return
	}
	delay := 240 * time.Millisecond
	if in {
		delay = time.Duration(c.host.Snapshot().Settings.HoverDelayMs) * time.Millisecond
	}
	c.cancelHover = c.dockCtx.After(delay, func() {
		c.cancelHover = nil
		if c.canHoverDock() && c.inside() == in {
			c.setOpen(in)
		}
	})
}

func (c *Controller) inside() bool {
	if c.drawer == nil || !c.drawer.IsVisible() {
		return false
	}
	r := c.drawer.Bounds()
	if c.region.Width > 0 {
		r.X += c.region.X
		r.Y += c.region.Y
		r.Width = c.region.Width
		r.Height = c.region.Height
	}
	p := mygo.Screen.CursorScreenPoint()
	return p.X >= r.X && p.X < r.X+r.Width && p.Y >= r.Y && p.Y < r.Y+r.Height
}

// OnPointer 由 MyGo 捕获到松手；用屏幕坐标移动原生窗口，不叠加控件位移。
func (c *Controller) drag(ev ui.PointerEvent) {
	if c.drawer == nil || ev.Button != 0 && ev.Kind != ui.PointerCancel {
		return
	}
	r := c.display.Bounds
	switch ev.Kind {
	case ui.PointerPress:
		if !c.visible || c.blocked {
			return
		}
		c.cancelDelay()
		c.waitForLeave = false
		c.dragging, c.moved = true, false
		c.dragStart = mygo.Screen.CursorScreenPoint().X
		c.dragLeft, _ = c.drawer.Position()
	case ui.PointerMove:
		if !c.dragging {
			return
		}
		dx := mygo.Screen.CursorScreenPoint().X - c.dragStart
		if !c.moved && dx > -3 && dx < 3 {
			return
		}
		c.moved = true
		b := c.drawer.Bounds()
		x := max(r.X, min(c.dragLeft+dx, r.X+r.Width-b.Width))
		if x != b.X {
			c.drawer.SetPosition(x, r.Y)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !c.dragging {
			return
		}
		c.dragging = false
		b := c.drawer.Bounds()
		if ev.Kind == ui.PointerRelease && c.moved && b.X != c.dragLeft && r.Width > 0 {
			d := c.host.Snapshot().Clone()
			d.Settings.DockXRatio = model.ClampDockXRatio(float64(b.X-r.X+b.Width/2) / float64(r.Width))
			c.host.Commit(d)
		}
		c.place()
		if c.island.pending && !c.drawerShown.Peek() {
			c.resumeReminder()
			return
		}
		if ev.Kind == ui.PointerRelease && !c.moved && !c.drawerShown.Peek() && c.inside() {
			c.setOpen(true)
			return
		}
		if (c.moved || ev.Kind == ui.PointerCancel) && !c.drawerShown.Peek() {
			// 释放捕获后 Windows 会向移动后的细条补发一次移入。
			c.waitForLeave = c.inside()
			c.cancelDelay()
			return
		}
		c.hover(c.inside())
	}
}

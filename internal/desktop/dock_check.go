package desktop

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const (
	checkStroke = 165 * time.Millisecond
	checkHold   = 135 * time.Millisecond
	checkFade   = 240 * time.Millisecond
	checkEnd    = checkStroke + checkHold + checkFade

	reopenUntick = 140 * time.Millisecond
	reopenHold   = 140 * time.Millisecond
	reopenFade   = 200 * time.Millisecond
	reopenEnd    = reopenHold + reopenFade
)

// 只在抽屉排版时保留完成或撤回前的行（包括原置顶顺序），计数和提醒始终读取已保存的数据。
type drawerCheck struct {
	task    model.Task
	start   time.Time
	opacity *ui.Signal[float32]
	slide   *ui.Signal[float32]
	reopen  bool
}

func (c *Controller) checkTask(t model.Task) {
	d := c.host.Snapshot().Clone()
	if !applyAction(d, t.ID, complete, time.Now()) {
		return
	}
	if d.Settings.Motion == "off" {
		c.host.Commit(d)
		return
	}
	// Commit 成功后会同步触发 Changed，第一次重排前就要为这一行留位。
	check := &drawerCheck{task: t, opacity: ui.NewSignal[float32](1), slide: ui.NewSignal[float32](0)}
	c.checks[t.ID] = check
	rev := c.revision.Peek()
	if !c.host.Commit(d) {
		delete(c.checks, t.ID)
		return
	}
	check.start = c.dockCtx.Now()
	if rev == c.revision.Peek() {
		c.refreshDrawer()
	}
	c.checkLoop.Start()
}

// reopenTask 让已完成行在撤回时先在原位反画勾选、淡出并右移，再让列表补位。
func (c *Controller) reopenTask(t model.Task) {
	d := c.host.Snapshot().Clone()
	if !applyAction(d, t.ID, reopen, time.Now()) {
		return
	}
	if d.Settings.Motion == "off" {
		c.host.Commit(d)
		return
	}
	check := &drawerCheck{task: t, opacity: ui.NewSignal[float32](1), slide: ui.NewSignal[float32](0), reopen: true}
	c.checks[t.ID] = check
	rev := c.revision.Peek()
	if !c.host.Commit(d) {
		delete(c.checks, t.ID)
		return
	}
	if c.dockCtx == nil {
		delete(c.checks, t.ID)
		return
	}
	check.start = c.dockCtx.Now()
	if rev == c.revision.Peek() {
		c.refreshDrawer()
	}
	c.checkLoop.Start()
}

func (c *Controller) advanceChecks(frame ui.Frame) bool {
	changed := false
	for id, check := range c.checks {
		elapsed := frame.Now.Sub(check.start)
		if check.reopen {
			if elapsed >= reopenEnd {
				delete(c.checks, id)
				changed = true
			} else if elapsed > reopenHold {
				t := float32(elapsed-reopenHold) / float32(reopenFade)
				s := t * t * (3 - 2*t)
				check.opacity.Set(1 - s)
				check.slide.Set(8 * s)
			}
			continue
		}
		if elapsed >= checkEnd {
			delete(c.checks, id)
			changed = true
		} else if elapsed > checkStroke+checkHold {
			t := float32(elapsed-checkStroke-checkHold) / float32(checkFade)
			check.opacity.Set(1 - t*t*(3-2*t))
		}
	}
	if changed {
		c.refreshDrawer()
	}
	return len(c.checks) != 0
}

func (c *Controller) clearChecks() {
	if len(c.checks) > 0 {
		clear(c.checks)
		c.checkLoop.Stop()
	}
}

func (check *drawerCheck) circle(p colors) {
	ink, tint := p.accent, p.soft
	if check.reopen {
		ink, tint = p.success, p.paper
	}
	ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9),
		s.Background(tint), s.BorderWidth(1.4), s.BorderColor(ink)).Draw(func(g *ui.Painter, r ui.Rect) {
		progress := float32(1)
		if check.reopen {
			if !g.ReduceMotion() {
				progress = 1 - max(0, min(1, float32(g.Now().Sub(check.start))/float32(reopenUntick)))
				if progress > 0 && progress < 1 {
					g.RepaintNext()
				}
			}
		} else if !g.ReduceMotion() {
			progress = max(0, min(1, float32(g.Now().Sub(check.start))/float32(checkStroke)))
			if progress < 1 {
				g.RepaintNext()
			}
		}
		// 两段按笔画长度分配时间，折角和笔尖都用圆头。
		x, y := r.X+4.3, r.Y+9.1
		first, second := min(1, progress/.33), max(0, (progress-.33)/.67)
		points := [][2]float32{{x, y}, {x + 3.2*first, y + 3.1*first}}
		if second > 0 {
			points = append(points, [2]float32{x + 3.2 + 6.3*second, y + 3.1 - 6.5*second})
		}
		if len(points) > 1 {
			g.StrokePolyline(points, 2, ink)
		}
	})
}

package desktop

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const (
	islandGap    = 8
	pillWidth    = 248
	pillHeight   = 38
	reminderHold = 8 * time.Second
)

type islandPhase uint8

const (
	islandIdle islandPhase = iota
	islandArriving
	islandExpanded
	islandCompact
	islandFeedback
)

type reminderIsland struct {
	phase                     islandPhase
	ids                       []string
	page                      int
	choice, feedback, problem string
	pending, saving, hot      bool
	cancel                    func()
	lift, reveal, height      *ui.Animated
	// 收紧原生窗口后，顶边间距由窗口坐标承担，免去静止时的光标轮询。
	floating bool
}

func reminderIDs(d *model.Data, now time.Time, blocked bool) []string {
	if blocked {
		return nil
	}
	var due []*model.Task
	for i := range d.Tasks {
		if d.Tasks[i].NeedsReminder(now) {
			due = append(due, &d.Tasks[i])
		}
	}
	sort.Slice(due, func(i, j int) bool { return model.TodoLess(*due[i], *due[j]) })
	ids := make([]string, len(due))
	for i, t := range due {
		ids[i] = t.ID
	}
	return ids
}

// 已展示的行保持顺序，后来到期的任务只追加，避免移动指针下的操作目标。
func (a *reminderIsland) merge(ids []string) bool {
	live := make(map[string]bool, len(ids))
	for _, id := range ids {
		live[id] = true
	}
	kept := a.ids[:0]
	for _, id := range a.ids {
		if live[id] {
			kept = append(kept, id)
			delete(live, id)
		}
	}
	for _, id := range ids {
		if live[id] {
			kept = append(kept, id)
		}
	}
	a.ids = kept
	a.page = max(1, min(a.page, a.pages()))
	if !slices.Contains(a.rows(), a.choice) {
		a.choice = ""
	}
	return len(live) > 0
}

func (a *reminderIsland) pages() int { return (len(a.ids) + pageSize - 1) / pageSize }
func (a *reminderIsland) rows() []string {
	start := max(0, a.page-1) * pageSize
	return a.ids[start:min(start+pageSize, len(a.ids))]
}
func (a *reminderIsland) panelHeight() int {
	h := 116
	if len(a.ids) > 1 {
		h = 86 + len(a.rows())*52
	}
	if a.choice != "" {
		h += 36
	}
	return h
}

func (a *reminderIsland) cancelTimer() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
}

func (c *Controller) islandAfter(d time.Duration, fn func()) {
	a := &c.island
	a.cancelTimer()
	a.cancel = c.dockCtx.After(d, func() {
		a.cancel = nil
		if !c.stopped && !c.blocked && !c.quiet {
			fn()
		}
	})
}

func (a *reminderIsland) reset() {
	a.cancelTimer()
	a.phase, a.pending, a.hot = islandIdle, false, false
	a.floating = false
	a.ids, a.page = nil, 1
	a.choice, a.feedback, a.problem = "", "", ""
	if a.lift != nil {
		a.lift.Jump(0)
		a.reveal.Jump(0)
	}
}

func (c *Controller) syncReminders(ids []string) bool {
	a := &c.island
	// Commit 会同步触发 Changed，等保存结果返回再决定反馈与下一行。
	if a.saving || c.stopped {
		return false
	}
	if c.blocked || c.quiet {
		if len(a.ids) == 0 && !a.showing() {
			return false
		}
		a.reset()
		c.refreshIsland()
		if !c.visible && c.drawer != nil {
			c.drawer.Hide()
		}
		return false
	}
	if slices.Equal(a.ids, ids) {
		c.resumeReminder()
		return false
	}
	previous := len(a.ids)
	added := a.merge(ids)
	if !added && previous == len(a.ids) {
		c.resumeReminder()
		return false
	}
	if len(a.ids) == 0 {
		a.pending = false
		if a.phase == islandIdle {
			c.refreshIsland()
		} else {
			c.setIsland(islandIdle)
		}
		return false
	}
	if added {
		a.pending = true
		c.resumeReminder()
	}
	c.refreshIsland()
	return added
}

func (c *Controller) resumeReminder() {
	a := &c.island
	if !a.pending || c.stopped || c.blocked || c.quiet || c.dragging || c.typing || c.quick.open || c.drawerShown.Peek() || c.dockCtx == nil {
		return
	}
	a.pending = false
	switch a.phase {
	case islandIdle, islandFeedback:
		if c.instantIsland() {
			c.setIsland(islandExpanded)
		} else {
			c.setIsland(islandArriving)
		}
	case islandExpanded:
		if !a.hot && a.choice == "" {
			c.holdReminder()
		}
	case islandCompact:
		c.setIsland(islandExpanded)
	}
}

func (c *Controller) instantIsland() bool {
	m := c.host.Snapshot().Settings.Motion
	return m == "off" || m == "reduced" || c.dockCtx.Preferences().ReduceMotion
}

func (c *Controller) refreshIsland() {
	c.reminderRevision.Update(func(n int) int { return n + 1 })
	a := &c.island
	if a.height != nil && a.phase == islandExpanded {
		h := float32(a.panelHeight())
		if c.instantIsland() || a.reveal.Peek() == 0 {
			a.height.Jump(h)
		} else if a.height.Target() != h {
			a.height.Set(h)
		}
	}
	c.place()
}

func (c *Controller) setIsland(phase islandPhase) {
	a := &c.island
	c.cancelDelay()
	a.cancelTimer()
	a.phase = phase
	if phase != islandExpanded {
		a.choice, a.problem = "", ""
	}
	if phase == islandIdle {
		a.hot = false
		a.floating = false
	}
	c.refreshIsland()
	if a.lift == nil {
		return
	}
	lift, reveal := float32(1), float32(0)
	if phase == islandIdle {
		lift = 0
	}
	if phase == islandExpanded {
		reveal = 1
	}
	if c.instantIsland() {
		a.lift.Jump(lift)
		a.reveal.Jump(reveal)
		c.dockCtx.Post(c.finishDockMotion)
	} else {
		a.lift.Set(lift)
		a.reveal.Set(reveal)
	}
	switch phase {
	case islandArriving:
		c.islandAfter(460*time.Millisecond, func() { c.setIsland(islandExpanded) })
	case islandExpanded:
		c.holdReminder()
	case islandFeedback:
		c.islandAfter(1100*time.Millisecond, func() { c.setIsland(islandIdle) })
	}
}

func (c *Controller) holdReminder() {
	c.islandAfter(reminderHold, func() {
		if !c.island.hot && !c.inside() {
			c.setIsland(islandCompact)
		}
	})
}

func (c *Controller) islandHover(in bool) {
	a := &c.island
	a.hot = in
	switch a.phase {
	case islandCompact:
		a.cancelTimer()
		if in {
			c.islandAfter(time.Duration(c.host.Snapshot().Settings.HoverDelayMs)*time.Millisecond, func() { c.setIsland(islandExpanded) })
		}
	case islandExpanded:
		if !in && a.cancel == nil {
			c.islandAfter(600*time.Millisecond, func() {
				if !c.inside() {
					c.setIsland(islandCompact)
				}
			})
		}
	}
}

// 空 id 表示作用于当前提醒队列（含其他页），一次提交；自选时长不改变设置。
func (c *Controller) resolveReminder(id string, act action, minutes int) {
	a := &c.island
	if a.saving || a.phase != islandExpanded || c.blocked || c.quiet {
		return
	}
	d, now := c.host.Snapshot().Clone(), time.Now()
	if minutes == 0 {
		minutes = d.Settings.SnoozeMinutes
	}
	selected := make(map[string]bool)
	for _, key := range a.ids {
		if id == "" || key == id {
			selected[key] = true
		}
	}
	changed := false
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if !selected[t.ID] || !t.NeedsReminder(now) {
			continue
		}
		if applyTaskAction(t, act, now, minutes) {
			changed = true
		}
	}
	if !changed {
		c.syncReminders(reminderIDs(c.host.Snapshot(), now, false))
		return
	}
	a.saving = true
	ok := c.host.Commit(d)
	a.saving = false
	if !ok {
		a.problem = "保存失败，请重试"
		c.refreshIsland()
		return
	}
	a.choice, a.problem = "", ""
	if c.blocked || c.quiet {
		c.syncReminders(nil)
		return
	}
	a.merge(reminderIDs(c.host.Snapshot(), time.Now(), false))
	if len(a.ids) > 0 {
		c.refreshIsland()
		c.holdReminder()
		return
	}
	a.pending = false
	a.feedback = "已知晓"
	if act == complete {
		a.feedback = "已完成"
	} else if act == snooze {
		a.feedback = fmt.Sprintf("%d 分钟后再提醒", minutes)
	}
	c.setIsland(islandFeedback)
}

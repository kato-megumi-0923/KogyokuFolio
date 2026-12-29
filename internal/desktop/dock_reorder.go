package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const (
	pinPulseSpan = 360 * time.Millisecond
	pinDragStart = 6

	drawerListTop = 6 + 42 // 抽屉上内边距 + 顶栏高度
	drawerRowStep = 46
)

// drawerPinDrag 是正在拖动置顶行时用于绘制插入位置的信号。
type drawerPinDrag struct {
	active *ui.Signal[bool]
	before *ui.Signal[string]
	tail   *ui.Signal[string]
}

// drawerPinDragValue 是置顶行拖动的载荷，只携带被拖动任务的 ID。
type drawerPinDragValue struct {
	id string
}

func (c *Controller) ensurePinDrag() {
	if c.pinDrag == nil {
		c.pinDrag = &drawerPinDrag{
			active: ui.NewSignal(false),
			before: ui.NewSignal(""),
			tail:   ui.NewSignal(""),
		}
	}
}

func (c *Controller) pinDragStart() {
	c.ensurePinDrag()
	c.pinDrag.active.Set(true)
}

func (c *Controller) pinDragEnd() {
	if c.pinDrag == nil {
		return
	}
	c.pinDrag.active.Set(false)
	c.pinDrag.before.Set("")
	c.pinDrag.tail.Set("")
}

// drawerDropBefore 按指针的窗口纵坐标计算应插入到哪一条置顶任务之前。
// 指针位于所有可见置顶行中点之下时，落到下一页仍存在的置顶任务之前；没有则放末尾。
func drawerDropBefore(tasks []model.Task, dragID string, y float32, nextPinned string) string {
	for i, t := range tasks {
		if !t.Pinned || t.ID == dragID {
			continue
		}
		if y < float32(drawerListTop+i*drawerRowStep+drawerRowStep/2) {
			return t.ID
		}
	}
	return nextPinned
}

func (c *Controller) pinDragMove(id string, y float32, tasks []model.Task, nextPinned string) {
	c.ensurePinDrag()
	before, tail := drawerDropBefore(tasks, id, y, nextPinned), ""
	for _, t := range tasks {
		if t.Pinned && t.ID != "" {
			tail = t.ID
		}
	}
	c.pinDrag.active.Set(true)
	c.pinDrag.before.Set(before)
	c.pinDrag.tail.Set(tail)
}

func (c *Controller) pinDrop(id string, y float32, tasks []model.Task, nextPinned string) {
	c.ensurePinDrag()
	before := drawerDropBefore(tasks, id, y, nextPinned)
	c.pinDragEnd()
	c.movePinned(id, before)
}

// movePinned 在副本上移动置顶任务并交给宿主提交；与抽屉其它操作一样以宿主保存成功为准。
func (c *Controller) movePinned(id, beforeID string) bool {
	if id == beforeID {
		return false
	}
	d := c.host.Snapshot().Clone()
	if !d.MovePinned(id, beforeID) {
		return false
	}
	rev := c.revision.Peek()
	if !c.host.Commit(d) {
		return false
	}
	if rev == c.revision.Peek() {
		c.refreshDrawer()
	}
	return true
}

// togglePin 切换置顶并在保存成功后记下一次轻量图标回弹的时刻。
func (c *Controller) togglePin(id string) {
	d := c.host.Snapshot().Clone()
	if !applyAction(d, id, pinToggle, time.Now()) {
		return
	}
	rev := c.revision.Peek()
	if !c.host.Commit(d) {
		return
	}
	if c.dockCtx != nil {
		if c.pinPulse == nil {
			c.pinPulse = make(map[string]time.Time)
		}
		c.pinPulse[id] = c.dockCtx.Now()
	}
	if rev == c.revision.Peek() {
		c.refreshDrawer()
	}
}

// pinPop 返回本次绘制置顶图标需要播放的回弹进度；过期的记录顺手清理。
func (c *Controller) pinPop(id string) *ui.Animated {
	at, ok := c.pinPulse[id]
	if !ok || c.dockCtx == nil {
		return nil
	}
	age := c.dockCtx.Now().Sub(at)
	if age < 0 {
		return nil
	}
	if age >= pinPulseSpan {
		delete(c.pinPulse, id)
		return nil
	}
	pop := ui.NewAnimated(0, ui.Animation{Duration: pinPulseSpan, Ease: ui.EaseOut})
	pop.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 90 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
		{At: pinPulseSpan, Value: 0, Ease: ui.EaseInOut},
	})
	return pop
}

// nextPinnedAfterPage 返回当前页之后第一条置顶待办的 ID，没有则为空。
func nextPinnedAfterPage(data *model.Data, now time.Time, page, visible int) string {
	ids := make([]string, 0)
	for _, t := range data.FilterTasks(model.Filter{View: model.ViewTodo}, now) {
		if t.Pinned {
			ids = append(ids, t.ID)
		}
	}
	end := (page-1)*pageSize + visible
	if visible == 0 || end >= len(ids) {
		return ""
	}
	return ids[end]
}

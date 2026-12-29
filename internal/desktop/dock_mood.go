package desktop

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// dockDoneFlash 是「刚全部完成」绿色提示的持续时间。
const dockDoneFlash = 1800 * time.Millisecond

// dockMood 是顶部细条在当前数据下的视觉状态，由 tick 统一计算后写入信号。
type dockMood struct {
	approaching bool // 一小时内到期但尚未逾期
	overdue     bool // 已逾期
	doing       bool // 有待办处于进行中
	quiet       bool // 勿扰模式
}

func (c *Controller) ensureDockMood() {
	if c.dockMood == nil {
		c.dockMood = ui.NewSignal(dockMood{})
	}
	if c.dockFlash == nil {
		c.dockFlash = ui.NewSignal(0)
	}
}

// syncDockMood 从快照计算细条状态，并在待办从有到无且由完成带来时触发短暂绿色。
func (c *Controller) syncDockMood(data *model.Data, now time.Time) {
	c.ensureDockMood()
	st := dockMood{quiet: c.quiet}
	todo, done := 0, 0
	if data != nil {
		for i := range data.Tasks {
			t := &data.Tasks[i]
			if t.IsDone() {
				done++
				continue
			}
			todo++
			if t.IsOverdue(now) {
				st.overdue = true
			} else if t.IsUrgent(now) {
				st.approaching = true
			}
			if t.Stage == model.StageDoing {
				st.doing = true
			}
		}
	}
	if c.dockSeen && c.dockTodoSeen > 0 && todo == 0 && done > c.dockDoneSeen {
		c.dockFlash.Update(func(n int) int { return n + 1 })
	}
	c.dockSeen, c.dockTodoSeen, c.dockDoneSeen = true, todo, done
	c.dockMood.Set(st)
}

func dockBarTarget(st dockMood) s.Color {
	switch {
	case st.quiet:
		return s.Hex("#9a9aa6")
	case st.overdue:
		return s.Hex("#bd354b")
	case st.approaching:
		return s.RGBA(242, 123, 142, .88)
	case st.doing:
		return s.Hex("#f27b8e")
	default:
		return s.RGBA(242, 123, 142, .8)
	}
}

// dockBarColor 返回细条底色：先按状态取色，再让全部完成的绿色提示淡回常态。
func dockBarColor(st dockMood, flash float32, hot bool) s.Color {
	bg := dockBarTarget(st)
	if flash > 0 {
		bg = bg.Mix(s.Hex("#1d8a56"), min(1, flash))
	}
	if hot {
		bg = bg.Mix(s.Hex("#cf4259"), .35)
	}
	return bg
}

func dockBreathing(st dockMood, flash float32) bool {
	return st.approaching && !st.overdue && !st.quiet && flash <= 0
}

func dockDoingSegment(st dockMood, flash float32) bool {
	return st.doing && !st.quiet && !st.overdue && !st.approaching && flash <= 0
}

package desktop

import (
	"kogyokufolio/internal/model"
	"math"
	"time"
)

const (
	barWidth    = 128
	drawerWidth = 368
	pageSize    = 5
)

// 以中心点比例定位；展开时只夹紧显示位置，不改写休眠细条保存的坐标。
func left(ratio float64, screenWidth, width int) int {
	return max(0, min(screenWidth-width, int(math.Round(float64(screenWidth)*model.ClampDockXRatio(ratio)))-width/2))
}

func pageOf(tasks []model.Task, page int) ([]model.Task, int, int) {
	pages := max(1, (len(tasks)+pageSize-1)/pageSize)
	page = max(1, min(pages, page))
	start := (page - 1) * pageSize
	return tasks[start:min(start+pageSize, len(tasks))], page, pages
}

// 下一次只需在任务进入一小时临期范围、到点或系统时间校准时更新。
func reminderSchedule(data *model.Data, now time.Time) (urgent bool, wake time.Duration) {
	wake = time.Minute
	for i := range data.Tasks {
		t := &data.Tasks[i]
		if t.IsDone() || t.DueAt == nil {
			continue
		}
		until := time.UnixMilli(*t.DueAt).Sub(now)
		if t.IsUrgent(now) {
			urgent = true
			if !t.Reminded && until > 0 {
				wake = min(wake, until)
			}
		} else {
			wake = min(wake, until-time.Hour)
		}
	}
	return urgent, wake
}

func nextReminder(data *model.Data, active string, now time.Time, blocked bool) string {
	if blocked {
		return ""
	}
	if t, ok := data.TaskByID(active); ok && t.NeedsReminder(now) {
		return active
	}
	var first *model.Task
	for i := range data.Tasks {
		t := &data.Tasks[i]
		if t.NeedsReminder(now) && (first == nil || model.TodoLess(*t, *first)) {
			first = t
		}
	}
	if first != nil {
		return first.ID
	}
	return ""
}

type action uint8

const (
	complete action = iota
	snooze
	dismiss
	reopen
	pinToggle
)

func applyAction(data *model.Data, id string, act action, now time.Time) bool {
	t, ok := data.TaskByID(id)
	if !ok || t.IsDone() != (act == reopen) {
		return false
	}
	switch act {
	case complete:
		t.MarkDone(now)
	case snooze:
		t.SetDue(now.Add(time.Duration(data.Settings.SnoozeMinutes) * time.Minute))
	case dismiss:
		t.Reminded = true
	case reopen:
		t.Reopen()
	case pinToggle:
		t.Pinned = !t.Pinned
	default:
		return false
	}
	return true
}

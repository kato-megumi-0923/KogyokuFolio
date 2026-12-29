package model

import (
	"slices"
	"strings"
	"time"
)

type DeletedTask struct {
	Task      Task  `json:"task"`
	DeletedAt int64 `json:"deleted_at"`
}

type Release struct {
	ProjectID   string `json:"project_id"`
	Version     string `json:"version"`
	PublishedAt int64  `json:"published_at"`
}

func (t Task) matchesWork(q string) bool {
	if strings.Contains(strings.ToLower(t.Version), q) || strings.Contains(strings.ToLower(t.ReleaseNote), q) || (!t.IsDone() && strings.Contains(t.Stage.Label(), q)) {
		return true
	}
	for _, sub := range t.Subtasks {
		if strings.Contains(strings.ToLower(sub.Title), q) {
			return true
		}
	}
	return false
}

func (t Task) CheckedCount() int {
	n := 0
	for _, sub := range t.Subtasks {
		if sub.Done {
			n++
		}
	}
	return n
}

// MovePinned 只变更置顶任务之间的相对次序，保留原提醒时间。空目标代表移至末尾。
func (d *Data) MovePinned(id, beforeID string) bool {
	if id == beforeID {
		return false
	}
	pinned := make([]*Task, 0)
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if t.Pinned && !t.IsDone() {
			pinned = append(pinned, t)
		}
	}
	slices.SortFunc(pinned, func(a, b *Task) int {
		if TodoLess(*a, *b) {
			return -1
		}
		if TodoLess(*b, *a) {
			return 1
		}
		return 0
	})
	from := slices.IndexFunc(pinned, func(t *Task) bool { return t.ID == id })
	if from < 0 {
		return false
	}
	item := pinned[from]
	pinned = slices.Delete(pinned, from, from+1)
	to := len(pinned)
	if beforeID != "" {
		to = slices.IndexFunc(pinned, func(t *Task) bool { return t.ID == beforeID })
	}
	if to < 0 || from == to {
		return false
	}
	pinned = slices.Insert(pinned, to, item)
	for i, t := range pinned {
		t.PinOrder = i + 1
	}
	return true
}

func (d *Data) PruneTrash(now time.Time) {
	cut := now.AddDate(0, 0, -30).UnixMilli()
	d.Trash = slices.DeleteFunc(d.Trash, func(entry DeletedTask) bool { return entry.DeletedAt <= cut })
}

func (d *Data) RestoreTask(id string, now time.Time) bool {
	d.PruneTrash(now)
	if _, exists := d.TaskByID(id); exists {
		return false
	}
	for i, entry := range d.Trash {
		if entry.Task.ID == id {
			d.Tasks = append(d.Tasks, entry.Task)
			d.Trash = slices.Delete(d.Trash, i, i+1)
			return true
		}
	}
	return false
}

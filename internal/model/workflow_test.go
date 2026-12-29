package model

import (
	"testing"
	"time"
)

func TestWorkflowStagePinAndReminder(t *testing.T) {
	now := time.Now()
	d := DefaultData()
	for i, id := range []string{"A", "B", "C", "D", "E", "F"} {
		v := NewTask(id, id, ProjectMisc, TypeFeat, now.Add(time.Duration(i)*time.Second))
		v.Pinned = i < 3
		d.Tasks = append(d.Tasks, v)
	}
	d.Tasks[3].Stage = StageDoing
	d.Tasks[4].Stage = StageVerify
	d.Tasks[4].SetDue(now.Add(-time.Hour))
	d.Tasks[5].SetDue(now.Add(-2 * time.Hour))
	if !d.MovePinned("A", "C") || !d.MovePinned("C", "") || d.MovePinned("B", "D") || d.MovePinned("F", "A") {
		t.Fatal("置顶排序边界异常")
	}
	assertTaskIDs(t, "手动排序与阶段优先", SortTodos(d.Tasks), "A", "B", "C", "D", "E", "F")
	assertTaskIDs(t, "搜索阶段", FilterTasks(d.Tasks, Filter{Query: "待验证"}, now), "E")
	if d.Counts(now).Todo != 6 || len(d.DueReminders(now)) != 2 || GroupOf(d.Tasks[4], now) != GroupVerify {
		t.Fatal("进行状态不应屏蔽提醒或计数")
	}
	d.Tasks[4].MarkDone(now)
	if d.Tasks[4].Stage != StageTodo || d.Tasks[4].NeedsReminder(now) {
		t.Fatal("完成未清理阶段或提醒")
	}
}

func TestWorkflowTrashIdentityAndRetention(t *testing.T) {
	now := time.Now()
	d := DefaultData()
	v := NewTask(d.NextTaskID(now), "保留备注", ProjectMisc, TypeBug, now)
	v.Subtasks = []Subtask{{Title: "验证"}}
	v.Links = []string{"a.go"}
	v.Version = "v2"
	v.SetDue(now)
	d.Trash = []DeletedTask{{Task: v, DeletedAt: now.UnixMilli()}}
	if d.NextTaskID(now) == v.ID {
		t.Fatal("已删除任务的 ID 被复用")
	}
	next := d.Clone()
	next.Trash[0].Task.Subtasks[0].Done = true
	next.Trash[0].Task.Links[0] = "b.go"
	if d.Trash[0].Task.Subtasks[0].Done || d.Trash[0].Task.Links[0] != "a.go" {
		t.Fatal("快照共享切片")
	}
	if !next.RestoreTask(v.ID, now.AddDate(0, 0, 29)) || next.Tasks[0].Version != "v2" || next.Tasks[0].DueAt == nil || len(next.Trash) != 0 {
		t.Fatal(next)
	}
	if d.RestoreTask(v.ID, now.AddDate(0, 0, 30)) || len(d.Trash) != 0 {
		t.Fatal("30 天后仍能恢复")
	}
}

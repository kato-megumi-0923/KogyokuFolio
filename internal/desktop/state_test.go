package desktop

import (
	"kogyokufolio/internal/model"
	"testing"
	"time"
)

func TestDockBoundsAndPage(t *testing.T) {
	for _, w := range []int{barWidth, drawerWidth} {
		if left(0, 1920, w) != 0 || left(1, 1920, w) != 1920-w || left(.5, 1920, w) != 960-w/2 {
			t.Fatal("横向边界错误")
		}
	}
	for _, n := range []int{0, 1, 5, 6, 10, 11} {
		tasks, p, pages := pageOf(make([]model.Task, n), 99)
		if p != pages || len(tasks) != n-(pages-1)*5 || len(tasks) > 5 {
			t.Fatal(n, p, pages, len(tasks))
		}
	}
}

func TestWakeAndSnooze(t *testing.T) {
	now := time.Now()
	d := model.DefaultData()
	d.Settings.SnoozeMinutes = 15
	for _, id := range []string{"a", "b"} {
		t := model.NewTask(id, id, model.ProjectMisc, model.TypeFeat, now)
		t.SetDue(now.Add(-time.Hour))
		d.Tasks = append(d.Tasks, t)
	}
	if ids := reminderIDs(d, now, false); len(reminderIDs(d, now, true)) != 0 || len(ids) != 2 || ids[0] != "b" {
		t.Fatal("全屏退出后应补提醒")
	}
	applyAction(d, "b", snooze, now)
	if ids := reminderIDs(d, now, false); len(ids) != 1 || ids[0] != "a" {
		t.Fatal("推迟后应顺序提醒")
	}
	applyAction(d, "a", dismiss, now)
	if ids := reminderIDs(d, now.Add(15*time.Minute), false); len(reminderIDs(d, now.Add(14*time.Minute), false)) != 0 || len(ids) != 1 || ids[0] != "b" {
		t.Fatal("推迟时间错误")
	}
	applyAction(d, "b", complete, now)
	if len(reminderIDs(d, now.Add(time.Hour), false)) != 0 || applyAction(d, "b", snooze, now) {
		t.Fatal("不应操作已完成任务")
	}
	if !applyAction(d, "b", reopen, now) || d.Validate() != nil {
		t.Fatal("撤回错误")
	}
	if !applyAction(d, "b", pinToggle, now) || !d.Tasks[1].Pinned {
		t.Fatal("置顶切换错误")
	}
	if !applyAction(d, "b", pinToggle, now) || d.Tasks[1].Pinned {
		t.Fatal("取消置顶错误")
	}
	d.Tasks[1].Pinned = true
	applyAction(d, "b", complete, now)
	if d.Tasks[1].Pinned {
		t.Fatal("完成后应取消置顶")
	}
	if applyAction(d, "b", pinToggle, now) {
		t.Fatal("已完成任务不应再被置顶")
	}
}

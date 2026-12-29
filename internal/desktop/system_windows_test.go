package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"kogyokufolio/internal/model"
)

func TestCoversDock(t *testing.T) {
	d := mygo.Display{Bounds: mygo.Rectangle{Width: 3072, Height: 1728}, ScaleFactor: 1.25}
	full := windows.Rect{Right: 3840, Bottom: 2160}
	for _, tc := range []struct {
		name            string
		frame           windows.Rect
		state           uint32
		maximized, want bool
	}{
		{"无边框", full, 5, false, true},
		{"像素取整", windows.Rect{Left: 1, Right: 3839, Bottom: 2159}, 5, false, true},
		{"普通最大化", full, 5, true, false},
		{"任务栏未覆盖", windows.Rect{Right: 3840, Bottom: 2100}, 5, false, false},
		{"独占全屏", full, 3, true, true},
		{"另一显示器", windows.Rect{Left: 3840, Right: 5760, Bottom: 1080}, 3, false, false},
		{"左侧副屏", windows.Rect{Left: -1920, Right: 0, Bottom: 1080}, 2, false, false},
		{"跨屏覆盖主屏", windows.Rect{Left: -500, Right: 4100, Bottom: 2160}, 5, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := coversDock(d, tc.frame, tc.state, tc.maximized); got != tc.want {
				t.Fatalf("避让=%v，预期 %v", got, tc.want)
			}
		})
	}
}

func TestReminderSchedule(t *testing.T) {
	now := time.Unix(1770000000, 0)
	d := model.DefaultData()
	check := func(at time.Time, wantUrgent bool, wantWake time.Duration) {
		t.Helper()
		if urgent, wake := reminderSchedule(d, at); urgent != wantUrgent || wake != wantWake {
			t.Fatalf("临期=%v，唤醒间隔=%v；预期 %v，%v", urgent, wake, wantUrgent, wantWake)
		}
	}
	check(now, false, time.Minute)
	for i, dt := range []time.Duration{time.Hour + 5*time.Second, 23 * time.Second, 40 * time.Second} {
		task := model.NewTask(string(rune('a'+i)), "测试", model.ProjectMisc, model.TypeFeat, now)
		task.SetDue(now.Add(dt))
		d.Tasks = append(d.Tasks, task)
	}
	check(now, true, 5*time.Second)
	check(now.Add(5*time.Second), true, 18*time.Second)
	check(now.Add(23*time.Second), true, 17*time.Second)
	d.Tasks[2].MarkDone(now)
	check(now.Add(23*time.Second), true, time.Minute)
	d.Tasks = d.Tasks[:1]
	check(now, false, 5*time.Second)
	check(now.Add(time.Hour), true, 5*time.Second)
	check(now.Add(time.Hour+5*time.Second), true, time.Minute)
}

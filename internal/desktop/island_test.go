package desktop

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func islandTester(t *testing.T, n int, motion string) (*Controller, *ui.Tester) {
	t.Helper()
	c := demoController()
	c.drawerShown.Set(false)
	d := c.host.Snapshot()
	d.Settings.Motion = motion
	d.Tasks = d.Tasks[:n]
	for i := range d.Tasks {
		d.Tasks[i].SetDue(time.Now().Add(time.Duration(i-10) * time.Minute))
	}
	tt := ui.NewTester(c.drawerView, drawerWidth, 400)
	t.Cleanup(tt.Close)
	if !c.syncReminders(reminderIDs(d, time.Now(), false)) {
		t.Fatal("首次到期未触发")
	}
	tt.Frame()
	return c, tt
}

func TestIslandLifecycle(t *testing.T) {
	c, tt := islandTester(t, 2, "")
	a := &c.island
	step := func(d time.Duration) { tt.Advance(d); tt.Frame() }
	step(350 * time.Millisecond)
	if a.phase != islandArriving || !tt.HasText("+1") {
		t.Fatal(a.phase, tt.Texts())
	}
	step(200 * time.Millisecond)
	step(time.Second)
	if a.phase != islandExpanded || !tt.HasText("2 条到期") || c.drawerShown.Peek() {
		t.Fatal(a.phase, tt.Texts())
	}
	if c.syncReminders([]string{"0", "1"}) {
		t.Fatal("重复播放同一批提醒")
	}
	step(reminderHold)
	step(time.Second)
	if a.phase != islandCompact || !tt.HasText("+1") || c.host.Snapshot().Tasks[0].Reminded {
		t.Fatal(a.phase, tt.Texts())
	}
	c.hover(true)
	step(90 * time.Millisecond)
	c.hover(false)
	step(200 * time.Millisecond)
	if a.phase != islandCompact {
		t.Fatal("误触展开")
	}
	c.hover(true)
	step(170 * time.Millisecond)
	step(10 * time.Second)
	if a.phase != islandExpanded {
		t.Fatal("悬停未保持")
	}
	c.hover(false)
	step(time.Second)
	step(time.Second)
	if a.phase != islandCompact {
		t.Fatal("离开后未收起")
	}
	c.quiet = true
	c.syncReminders(nil)
	step(time.Second)
	if a.showing() || len(a.ids) != 0 {
		t.Fatal("勿扰仍显示")
	}
	c.quiet = false
	if !c.syncReminders(reminderIDs(c.host.Snapshot(), time.Now(), false)) {
		t.Fatal("未补提醒")
	}
	c.blocked = true
	c.syncReminders(nil)
	step(10 * time.Second)
	if a.showing() || a.cancel != nil {
		t.Fatal("避让期间计时器仍生效")
	}
}

func TestIslandQueueAndCommit(t *testing.T) {
	c, tt := islandTester(t, 6, "off")
	a := &c.island
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	if !a.settled() || a.phase != islandExpanded || tt.HasExactText("需求 5") {
		t.Fatal(a.phase, tt.Texts())
	}
	click("›")
	click("选择推迟时间 需求 5")
	click("15 分钟")
	d := host.data
	if a.page != 1 || len(a.ids) != 5 || d.Settings.SnoozeMinutes != 10 || time.Until(time.UnixMilli(*d.Tasks[5].DueAt)) < 14*time.Minute {
		t.Fatal(a.ids, a.page, tt.Texts())
	}
	click("完成 需求 0")
	click("知道了 需求 1")
	if !host.data.Tasks[0].IsDone() || host.data.Tasks[1].IsDone() || !host.data.Tasks[1].Reminded {
		t.Fatal(host.data.Tasks)
	}
	host.fail = true
	click("全部推迟 10 分钟")
	if !tt.HasText("保存失败") || len(a.ids) != 3 || host.commits != 4 {
		t.Fatal(a.ids, tt.Texts())
	}
	host.fail = false
	click("全部知道了")
	if a.phase != islandFeedback || host.commits != 5 || len(a.ids) != 0 || host.data.Tasks[5].Reminded {
		t.Fatal(a.phase, a.ids, host.commits)
	}
	tt.Advance(1300 * time.Millisecond)
	tt.Frame()
	if a.showing() {
		t.Fatal("反馈未消失")
	}
}

func TestIslandPreservesInputAndSelection(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	c.typing = true
	c.draft.Set("正在速记")
	c.syncReminders([]string{"1"})
	tt.Frame()
	if !c.island.pending || c.island.showing() || c.draft.Peek() != "正在速记" || !c.typing {
		t.Fatal("打断输入")
	}
	c.setOpen(false)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !c.syncReminders([]string{"0", "1"}) || !slices.Equal(c.island.ids, []string{"1", "0"}) || c.draft.Peek() != "正在速记" {
		t.Fatal(c.island.ids)
	}
	if c.syncReminders([]string{"0", "1"}) {
		t.Fatal("排序变化重复提醒")
	}
	c.syncReminders([]string{"0"})
	tt.Frame()
	if len(c.island.ids) != 1 || c.island.ids[0] != "0" {
		t.Fatal(c.island.ids)
	}
	c.syncReminders(nil)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if c.island.showing() {
		t.Fatal("外部删除后未关闭")
	}
}

func TestIslandDockBounds(t *testing.T) {
	c := demoController()
	c.display.Bounds = mygo.Rectangle{X: -1920, Width: 1920, Height: 1080}
	for _, ratio := range []float64{0, .06, .35, .95, 1} {
		c.host.Snapshot().Settings.DockXRatio = ratio
		for i := 0; i <= 100; i++ {
			p := float32(i) / 100
			r := c.islandFrame(mygo.Rectangle{Width: barWidth, Height: barHeight}, drawerWidth, min(1, 2*p), max(0, 2*p-1), 346)
			if r.X < 0 || r.X+r.Width > drawerWidth || r.Y < 0 || r.Y+r.Height > 346+islandGap || r.X+c.dockRect(drawerWidth, 1).X != c.dockRect(r.Width, 1).X {
				t.Fatal(ratio, p, r)
			}
		}
	}
}

func TestIslandDelayedMountAndQuickCapture(t *testing.T) {
	c := demoController()
	c.drawerShown.Set(false)
	c.host.Snapshot().Settings.Motion = "reduced"
	c.quick.open = true
	c.quick.ctrl = c
	c.syncReminders([]string{"0"})
	tt := ui.NewTester(c.drawerView, drawerWidth, 400)
	defer tt.Close()
	tt.Frame()
	if !c.island.pending || c.island.showing() {
		t.Fatal("不应打断速记")
	}
	c.quick.dismiss(false)
	tt.Frame()
	if !c.island.settled() || c.island.phase != islandExpanded {
		t.Fatal("简约模式未立即展开")
	}
	c.syncReminders(nil)
	c.dragging = true
	c.syncReminders([]string{"0"})
	if !c.island.pending || c.island.showing() {
		t.Fatal("拖动期间展开")
	}
	c.dragging = false
	c.resumeReminder()
	if c.island.phase != islandExpanded {
		t.Fatal("拖动结束未恢复")
	}
}

func TestIslandWheelAndBulkSnooze(t *testing.T) {
	c, tt := islandTester(t, 6, "off")
	a := &c.island
	pos := ui.Point{X: 150, Y: 64}
	tt.Wheel(pos, 0, 40, false, 0)
	if a.page != 2 || c.page != 1 || a.panelHeight() != 138 || !tt.HasExactText("需求 5") {
		t.Fatal(a.page, c.page, a.panelHeight(), tt.Texts())
	}
	tt.SendScroll(pos, ui.ScrollEvent{DY: -60, Precise: true, Momentum: true})
	if a.page != 2 {
		t.Fatal("惯性导致翻页")
	}
	if err := tt.Click("全部推迟 10 分钟"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	d := c.host.Snapshot()
	if a.phase != islandFeedback || !tt.HasExactText("10 分钟后再提醒") {
		t.Fatal(a.phase, tt.Texts())
	}
	for _, task := range d.Tasks {
		if task.Reminded || *task.DueAt != *d.Tasks[0].DueAt || time.Until(time.UnixMilli(*task.DueAt)) < 9*time.Minute {
			t.Fatal(task)
		}
	}
}

func TestIslandSwitchToDrawer(t *testing.T) {
	c, tt := islandTester(t, 2, "")
	c.setDockVisible(true)
	step := func() { tt.Advance(time.Second); tt.Frame() }
	step()
	step()
	if err := tt.Click("查看待办"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	step()
	if !c.drawerShown.Peek() || c.island.showing() || !c.island.pending || !tt.HasExactText("待办 2") || c.travel.Peek() != 1 {
		t.Fatal(c.island.phase, tt.Texts())
	}
	c.setOpen(false)
	step()
	step()
	if c.island.phase != islandExpanded || c.island.pending || !tt.HasExactText("2 条到期") {
		t.Fatal(c.island.phase, tt.Texts())
	}
	c.setDockVisible(false)
	tt.Frame()
	if _, ok := tt.Find("查看待办"); ok {
		t.Fatal("横条关闭后仍显示抽屉入口")
	}
}

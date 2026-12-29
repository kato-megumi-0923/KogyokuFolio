package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/importer"
	"kogyokufolio/internal/model"
	"testing"
	"time"
)

type testHost struct{ data *model.Data }

func (h *testHost) Snapshot() *model.Data     { return h.data }
func (h *testHost) Commit(d *model.Data) bool { h.data = d; return true }
func (h *testHost) Report(string)             {}

func demoController() *Controller {
	d := model.DefaultData()
	now := time.Now()
	for i := range 7 {
		id := fmt.Sprint(i)
		task := model.NewTask(id, "需求 "+id, model.ProjectKogyokuFolio, model.TypeFeat, now)
		task.SetDue(now.Add(time.Duration(i-1) * time.Minute))
		if i == 6 {
			task.MarkDone(now)
		}
		d.Tasks = append(d.Tasks, task)
	}
	return &Controller{host: &testHost{d}, revision: ui.NewSignal(0), reminderRevision: ui.NewSignal(0), draft: ui.NewSignal(""), urgent: ui.NewSignal(true), page: 1, drawerShown: ui.NewSignal(true)}
}

func TestImportPreview(t *testing.T) {
	h := &testHost{model.DefaultData()}
	d := NewImportDialog(h)
	d.name = "任务.csv"
	d.project.Set(model.ProjectMisc)
	items, err := importer.Parse(d.name, []byte("标题,项目\n录入,\n录入,\n测试,小玉工具箱\n"), importer.Options{DefaultProjectID: missingProject})
	if err != nil {
		t.Fatal(err)
	}
	d.items = items
	tt := ui.NewTester(d.View, 720, 480)
	defer tt.Close()
	d.open.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if len(h.data.Tasks) != 0 || !tt.HasExactText("导入预览 · 共 3 条") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("小玉云笈"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(h.data.Tasks) != 2 || h.data.Tasks[0].ProjectID != model.ProjectKogyokuFolio || h.data.Tasks[1].ProjectID != model.ProjectKogyokuBox {
		t.Fatal(h.data.Tasks)
	}
}

func TestDrawerPaging(t *testing.T) {
	c := demoController()
	tt := ui.NewTester(c.drawerView, 368, 364)
	defer tt.Close()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasExactText("需求 4") || tt.HasExactText("需求 5") {
		t.Fatal(tt.Texts())
	}
	for _, step := range [][2]string{{"›", "需求 5"}, {"已完成 1", "需求 6"}, {"待办 6", "需求 0"}} {
		if err := tt.Click(step[0]); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasExactText(step[1]) {
			t.Fatal(step, tt.Texts())
		}
	}
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !c.host.Snapshot().Tasks[0].IsDone() {
		t.Fatal("抽屉未归档")
	}
}

// TestDrawerShowHideAnimation 验证顶部抽屉按显隐信号播放入场 / 退场动画：
// 收起时不渲染内容，展开后显示列表，退场动画结束后卸载内容。
func TestDrawerShowHideAnimation(t *testing.T) {
	c := demoController()
	shown := ui.NewSignal(false)
	c.drawerShown = shown
	tt := ui.NewTester(c.drawerView, 368, 364)
	defer tt.Close()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.HasExactText("需求 4") {
		t.Fatal("收起状态不应渲染抽屉列表")
	}
	shown.Set(true)
	tt.Frame()
	tt.Advance(550 * time.Millisecond)
	tt.Frame()
	if !tt.HasExactText("需求 4") {
		t.Fatal("展开动画结束后应显示抽屉列表", tt.Texts())
	}
	shown.Set(false)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.HasExactText("需求 4") {
		t.Fatal("退场动画结束后应卸载抽屉内容", tt.Texts())
	}
}

func TestDrawerPinSortsFirst(t *testing.T) {
	c := demoController()
	tt := ui.NewTester(c.drawerView, 368, 364)
	defer tt.Close()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("置顶 需求 4"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !c.host.Snapshot().Tasks[4].Pinned {
		t.Fatal("抽屉置顶未写入任务")
	}
	c.bump()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	top, ok1 := tt.Find("需求 4")
	first, ok2 := tt.Find("需求 0")
	if !ok1 || !ok2 || top.Y >= first.Y {
		t.Fatalf("置顶任务未排到抽屉最前: 置顶=%+v 首条=%+v texts=%v", top, first, tt.Texts())
	}
	if err := tt.Click("取消置顶 需求 4"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if c.host.Snapshot().Tasks[4].Pinned {
		t.Fatal("抽屉取消置顶未写入任务")
	}
}

func TestReminderActions(t *testing.T) {
	for _, label := range []string{"知道了", "完成 需求 0", "推迟 需求 0"} {
		c := demoController()
		c.drawerShown.Set(false)
		c.host.Snapshot().Tasks = c.host.Snapshot().Tasks[:1]
		tt := ui.NewTester(c.drawerView, drawerWidth, 180)
		c.syncReminders([]string{"0"})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if r, ok := tt.Find(label); !ok || r.X+r.W > drawerWidth || r.Y+r.H > 116+islandGap {
			t.Fatal(label, r, tt.Texts())
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if c.host.Snapshot().Tasks[0].NeedsReminder(time.Now()) {
			t.Fatal(label)
		}
		tt.Close()
	}
}

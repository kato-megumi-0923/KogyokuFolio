package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

func openTestDetail(t *testing.T, a *App, title string) (*ui.Tester, func(string)) {
	t.Helper()
	seedTask(a, "target", title, model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, testBase().UnixMilli(), nil, nil)
	tt := ui.NewTesterWith(a.View, 720, 480, ui.TesterOptions{Now: testBase()})
	t.Cleanup(tt.Close)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Advance(320 * time.Millisecond)
		tt.Frame()
	}
	tt.Advance(time.Second)
	click("查看详情：" + title)
	return tt, click
}

func TestDetailEditAndDelete(t *testing.T) {
	a, st := newTestApp(t)
	tt, click := openTestDetail(t, a, "调整家园建筑布局")
	click("编辑需求标题")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("  新标题  ")
	click("修改项目")
	click("日常杂项")
	click("修改类型")
	click("体验优化")
	click("修改提醒")
	click("明天 10:00")
	click("置顶")
	saved, err := st.Load()
	if err != nil || len(saved.Tasks) != 1 {
		t.Fatal(err, saved)
	}
	v := saved.Tasks[0]
	if v.Title != "新标题" || v.ProjectID != model.ProjectMisc || v.Type != model.TypeOpt || !v.Pinned || v.DueAt == nil || *v.DueAt != testBase().Add(25*time.Hour).UnixMilli() {
		t.Fatal(v, tt.Texts())
	}
	click("标记完成")
	if !a.data.Tasks[0].IsDone() || a.data.Tasks[0].Pinned || !tt.HasText("完成于") {
		t.Fatal(tt.Texts())
	}
	click("撤回到待办")
	click("修改提醒")
	click("不设时间")
	if a.data.Tasks[0].DueAt != nil || a.data.Tasks[0].IsDone() {
		t.Fatal(a.data.Tasks)
	}
	click("删除")
	click("取消")
	if len(a.data.Tasks) != 1 || !a.detailOpen.Peek() {
		t.Fatal("取消误删")
	}
	click("删除")
	click("确认删除")
	saved, err = st.Load()
	if err != nil || len(saved.Tasks) != 0 || a.detailOpen.Peek() {
		t.Fatal(err, saved, tt.Texts())
	}
}

func TestDetailLongTextAndCustomDue(t *testing.T) {
	a, st := newTestApp(t)
	a.data.Settings.Theme = model.ThemeDark
	title := strings.Repeat("长标题与多行展示", 21)
	tt, click := openTestDetail(t, a, title)
	click("备注：" + title)
	note := strings.Repeat("测试备注与换行\n", 40)
	tt.Type(note)
	click("修改提醒")
	click("自定义日期时间…")
	for _, label := range []string{"确定", "关闭详情", "删除", "备注：" + title} {
		r, ok := tt.Find(label)
		if !ok || r.Y < 0 || r.X < 0 || r.Y+r.H > 480 || r.X+r.W > 720 {
			t.Fatal(label, r, tt.Texts())
		}
	}
	click("确定")
	saved, err := st.Load()
	if err != nil || len(saved.Tasks) != 1 || saved.Tasks[0].Note != note || saved.Tasks[0].DueAt == nil || *saved.Tasks[0].DueAt != testBase().Add(time.Hour).UnixMilli() {
		t.Fatal(err, saved, tt.Texts())
	}
	if a.customOpen.Peek() || a.customDue != nil || a.dueKey != "30m" {
		t.Fatal("详情操作影响速录")
	}
}

func TestDetailExternalRenameAndDelete(t *testing.T) {
	a, _ := newTestApp(t)
	tt, click := openTestDetail(t, a, "原标题")
	click("编辑需求标题")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("重命名")
	tt.Key(0, ui.KeyEnter)
	if a.data.Tasks[0].Title != "重命名" {
		t.Fatal(tt.Texts())
	}
	d := a.data.Clone()
	d.Tasks[0].Title = "浮窗改名"
	if !a.Commit(d) {
		t.Fatal("外部改名失败")
	}
	tt.Frame()
	click("编辑需求标题")
	tt.Key(0, ui.KeyEnd)
	tt.Type("后")
	tt.Key(0, ui.KeyEnter)
	if a.data.Tasks[0].Title != "浮窗改名后" {
		t.Fatal(a.data.Tasks)
	}
	d = a.data.Clone()
	if !d.DeleteTask("target") || !a.Commit(d) {
		t.Fatal("外部删除失败")
	}
	tt.Advance(time.Second)
	if a.detailOpen.Peek() || tt.HasText("关闭详情") {
		t.Fatal(tt.Texts())
	}
}

func TestDetailTitleDismissAndBlank(t *testing.T) {
	for _, mode := range []string{"关闭详情", "遮罩", "Esc"} {
		t.Run(mode, func(t *testing.T) {
			a, st := newTestApp(t)
			tt, click := openTestDetail(t, a, "原标题")
			click("编辑需求标题")
			tt.Key(ui.Ctrl, ui.KeyA)
			tt.Type("   ")
			tt.Key(0, ui.KeyEnter)
			if a.data.Tasks[0].Title != "原标题" {
				t.Fatal("空标题不应写入")
			}
			click("编辑需求标题")
			tt.Key(ui.Ctrl, ui.KeyA)
			tt.Type("修改完成")
			switch mode {
			case "Esc":
				tt.Key(0, ui.KeyEscape)
			case "遮罩":
				tt.ClickAt(ui.Point{X: 40, Y: 240})
			default:
				click(mode)
			}
			tt.Advance(time.Second)
			saved, err := st.Load()
			if err != nil || len(saved.Tasks) != 1 || saved.Tasks[0].Title != "修改完成" || a.detailOpen.Peek() {
				t.Fatal(err, saved, tt.Texts())
			}
		})
	}
}

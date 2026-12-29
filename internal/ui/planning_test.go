package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

func TestStagePlanCopyAndFilter(t *testing.T) {
	a, st := newTestApp(t)
	a.data.Projects[0].Path = `D:\Example`
	a.data.Releases = []model.Release{{ProjectID: model.ProjectKogyokuBox, Version: "v1.2"}}
	tt, click := openTestDetail(t, a, "开发流程")
	click("修改阶段")
	click("进行中")
	click("安排版本")
	click("选择版本：v1.2")
	click("保存版本")
	if !a.editDetail("target", func(v *model.Task) {
		v.Note = "内部实现思路"
		v.Links = []string{"demo.go"}
		v.Subtasks = []model.Subtask{{Title: "验收", Done: true}}
		v.ReleaseNote = "公开内容"
	}) {
		t.Fatal("保存失败")
	}
	tt.Advance(350 * time.Millisecond)
	click("复制为开发任务")
	for _, want := range []string{"开发流程", "v1.2", "内部实现思路", "demo.go", "[x] 验收", `D:\Example`, "进行中"} {
		if !strings.Contains(tt.Clipboard(), want) {
			t.Fatal(want, tt.Clipboard())
		}
	}
	click("关闭详情")
	data, err := st.Load()
	if err != nil || data.Tasks[0].Version != "v1.2" || data.Tasks[0].Stage != model.StageDoing {
		t.Fatal(err, data)
	}
	a.showVersion(model.ProjectKogyokuBox, "v1.2", false)
	tt.Advance(320 * time.Millisecond)
	if a.listPage().total != 1 || !tt.HasText("1/1") {
		t.Fatal(tt.Texts())
	}
	a.applyToggle("target")
	tt.Advance(600 * time.Millisecond)
	a.showVersion(model.ProjectKogyokuBox, "v1.2", true)
	tt.Advance(320 * time.Millisecond)
	click("复制为更新日志")
	if tt.Clipboard() != "- [小玉工具箱] 公开内容" {
		t.Fatal(tt.Clipboard())
	}
	click("清除筛选")
	if a.versionProject != "" {
		t.Fatal("未清除版本筛选")
	}
}

func TestUndoIndependentChangesAndTrash(t *testing.T) {
	a, st := newTestApp(t)
	now := testBase()
	v := model.NewTask("a", "检查动画", model.ProjectMisc, model.TypeBug, now)
	v.Stage = model.StageVerify
	v.Pinned = true
	v.Note = "备注"
	v.SetDue(now.Add(time.Hour))
	a.data.Tasks = append(a.data.Tasks, v)
	tt := ui.NewTesterWith(a.View, 720, 480, ui.TesterOptions{Now: now})
	defer tt.Close()
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("标记完成：检查动画"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if !a.data.Tasks[0].IsDone() || !tt.HasText("检查动画") || a.UndoMessage() == "" {
		t.Fatal(tt.Texts())
	}
	a.applyToggle("a")
	if !a.data.Tasks[0].IsDone() {
		t.Fatal("重复点击引起撤回")
	}
	tt.Advance(500 * time.Millisecond)
	d := a.data.Clone()
	d.Tasks = append(d.Tasks, model.NewTask("b", "后续速记", model.ProjectMisc, model.TypeFeat, now))
	d.Settings.Muted = true
	if !a.Commit(d) {
		t.Fatal("写入失败")
	}
	tt.Advance(320 * time.Millisecond)
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(400 * time.Millisecond)
	if !a.data.Settings.Muted || len(a.data.Tasks) != 2 || a.data.Tasks[0].Stage != model.StageVerify || !a.data.Tasks[0].Pinned {
		t.Fatal(a.data, tt.Texts())
	}
	d = a.data.Clone()
	d.DeleteTask("a")
	if !a.Commit(d) {
		t.Fatal("删除失败")
	}
	tt.Advance(6 * time.Second)
	if a.UndoMessage() != "" || len(a.data.Trash) != 1 {
		t.Fatal(a.data, tt.Texts())
	}
	a.trashOpen.Set(true)
	tt.Advance(380 * time.Millisecond)
	if err := tt.Click("恢复：检查动画"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(500 * time.Millisecond)
	saved, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	task, ok := saved.TaskByID("a")
	if !ok || task.Note != "备注" || task.DueAt == nil || len(saved.Trash) != 0 {
		t.Fatal(saved, tt.Texts())
	}
}

func TestBatchUndoAndReadOnly(t *testing.T) {
	a, st := newTestApp(t)
	for _, id := range []string{"x", "y"} {
		a.data.Tasks = append(a.data.Tasks, model.NewTask(id, id, model.ProjectMisc, model.TypeBug, testBase()))
		a.selected[id] = true
	}
	a.batch(nil)
	if len(a.data.Trash) != 2 || len(a.data.Tasks) != 0 || !a.UndoLast() {
		t.Fatal(a.data)
	}
	saved, err := st.Load()
	if err != nil || len(saved.Tasks) != 2 || len(saved.Trash) != 0 {
		t.Fatal(saved, err)
	}
	a.readOnly = true
	a.applyToggle("x")
	if a.data.Tasks[0].IsDone() || a.data.Tasks[1].IsDone() || a.UndoMessage() != "" {
		t.Fatal("只读失败不应替换快照")
	}
}

func TestUndoShortcutAndConflict(t *testing.T) {
	a, _ := newTestApp(t)
	a.data.Tasks = []model.Task{model.NewTask("x", "测试", model.ProjectMisc, model.TypeBug, testBase())}
	tt := ui.NewTesterWith(a.View, 880, 610, ui.TesterOptions{Now: testBase()})
	defer tt.Close()
	tt.Advance(time.Second)
	a.applyToggle("x")
	tt.Advance(6 * time.Second)
	if err := tt.Focus("新需求标题"); err != nil {
		t.Fatal(err)
	}
	tt.Type("编辑中的文字")
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if !a.data.Tasks[0].IsDone() || a.draftSig.Peek() == "编辑中的文字" {
		t.Fatal("文本撤销与任务撤销冲突")
	}
	a.ctx.Blur()
	tt.Key(ui.Ctrl, ui.KeyZ)
	tt.Frame()
	if a.data.Tasks[0].IsDone() {
		t.Fatal("Ctrl+Z 应可撤销最近一次操作")
	}
	a.applyToggle("x")
	d := a.data.Clone()
	d.Tasks[0].Note = "后来编辑的备注"
	a.Commit(d)
	if a.UndoLast() || a.data.Tasks[0].Note != "后来编辑的备注" {
		t.Fatal("撤销覆盖了后续编辑")
	}
}

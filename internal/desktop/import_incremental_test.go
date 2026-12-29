package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/importer"
	"kogyokufolio/internal/model"
)

type importTestHost struct {
	data        *model.Data
	commitCalls int
	importCalls int
	reports     []string
	dropCalls   [][]string
	dropHandled bool
}

func (h *importTestHost) Snapshot() *model.Data { return h.data }
func (h *importTestHost) Commit(d *model.Data) bool {
	h.commitCalls++
	h.data = d
	return true
}
func (h *importTestHost) Report(msg string) { h.reports = append(h.reports, msg) }

type backupImportHost struct {
	*importTestHost
	fail bool
}

func (h *backupImportHost) CommitImport(d *model.Data) bool {
	h.importCalls++
	if h.fail {
		return false
	}
	h.data = d
	return true
}

type dropImportHost struct {
	*importTestHost
}

func (h *dropImportHost) AttachDropped(paths []string) bool {
	h.dropCalls = append(h.dropCalls, append([]string(nil), paths...))
	return h.dropHandled
}

func newImportTestDialog(h Host, items []importer.Item) *ImportDialog {
	d := NewImportDialog(h)
	d.name = "需求清单.xlsx"
	d.project.Set(model.ProjectKogyokuFolio)
	d.items = items
	return d
}

func renderImportDialog(t *testing.T, d *ImportDialog) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(d.View, 720, 480)
	d.open.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return tt
}

func TestImportIncrementalPreviewStatsAndDefaultKeepsLocal(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	changed := model.NewTask("a", "旧标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
	changed.SourceID = "R-1"
	changed.Note = "本地备注"
	same := model.NewTask("b", "未变化", model.ProjectKogyokuFolio, model.TypeFeat, now)
	same.SourceID = "R-4"
	data.Tasks = append(data.Tasks, changed, same)
	h := &importTestHost{data: data}
	d := newImportTestDialog(h, []importer.Item{
		{Title: "新标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeBug, Note: "原表备注", Status: model.StatusDone, SourceStatus: "已完成", SourceID: "R-1", Version: "2.0"},
		{Title: "新任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-2", Version: "1.0"},
		{Title: "未变化", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-4"},
	})
	if d.Open() {
		t.Fatal("新建对话框默认应处于收起状态")
	}
	tt := renderImportDialog(t, d)
	defer tt.Close()
	if !d.Open() {
		t.Fatal("Open() 应反映当前展开状态")
	}
	for _, want := range []string{"导入预览 · 共 3 条", "新增 1", "变化 1", "状态 1", "相同 1", "待办 2  ·  已完成 1", "只新增", "同步状态", "保留本地", "覆盖"} {
		if !tt.HasText(want) {
			t.Fatalf("预览缺少 %q：%v", want, tt.Texts())
		}
	}
	// 最小窗口 720x480 内所有关键控件都应完整可见。
	for _, label := range []string{"导入预览 · 共 3 条", "只新增", "同步状态", "保留本地", "覆盖", "取消", "确认导入"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 720 || r.Y+r.H > 480 {
			t.Fatalf("控件 %q 超出 720x480 窗口：%+v ok=%v", label, r, ok)
		}
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if d.Open() {
		t.Fatal("确认后对话框应关闭")
	}
	if h.importCalls != 0 || h.commitCalls != 1 {
		t.Fatalf("未实现 CommitImport 时应回退 Host.Commit：import=%d commit=%d", h.importCalls, h.commitCalls)
	}
	if len(h.data.Tasks) != 3 {
		t.Fatalf("默认应只新增 1 条：%+v", h.data.Tasks)
	}
	gotChanged, _ := h.data.TaskByID("a")
	if gotChanged.Title != "旧标题" || gotChanged.Note != "本地备注" || gotChanged.Status != model.StatusTodo || gotChanged.Version != "" || gotChanged.Type != model.TypeFeat {
		t.Fatalf("默认模式覆盖了本地任务：%+v", gotChanged)
	}
	var added *model.Task
	for i := range h.data.Tasks {
		if h.data.Tasks[i].Title == "新任务" {
			added = &h.data.Tasks[i]
		}
	}
	if added == nil || added.SourceID != "R-2" || added.Version != "1.0" || added.ProjectID != model.ProjectKogyokuFolio {
		t.Fatalf("新增任务字段异常：%+v", added)
	}
}

func TestImportIncrementalSyncStatusMode(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	task := model.NewTask("a", "本地标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
	task.SourceID = "R-1"
	task.Note = "本地备注"
	data.Tasks = append(data.Tasks, task)
	h := &importTestHost{data: data}
	d := newImportTestDialog(h, []importer.Item{
		{Title: "原表标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeOpt, Note: "原表备注", Status: model.StatusDone, SourceStatus: "已实现", SourceID: "R-1"},
		{Title: "新增项", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-2"},
	})
	tt := renderImportDialog(t, d)
	defer tt.Close()
	if err := tt.Click("同步状态"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if len(h.data.Tasks) != 2 {
		t.Fatalf("同步状态模式应新增 1 条并保留已有任务：%+v", h.data.Tasks)
	}
	got := h.data.Tasks[0]
	if got.Status != model.StatusDone || got.CompletedAt == nil || got.SourceStatus != "已实现" {
		t.Fatalf("状态未同步：%+v", got)
	}
	if got.Title != "本地标题" || got.Note != "本地备注" || got.Type != model.TypeFeat {
		t.Fatalf("同步状态不应覆盖其它字段：%+v", got)
	}
}

func TestImportIncrementalAddOnlyAndKeepsLocal(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	for _, modeLabel := range []string{"只新增", "保留本地"} {
		t.Run(modeLabel, func(t *testing.T) {
			data := model.DefaultData()
			task := model.NewTask("a", "本地标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
			task.SourceID = "R-1"
			task.Note = "本地备注"
			data.Tasks = append(data.Tasks, task)
			h := &importTestHost{data: data}
			d := newImportTestDialog(h, []importer.Item{
				{Title: "原表标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeOpt, Note: "原表备注", Status: model.StatusDone, SourceID: "R-1", Version: "2.0"},
				{Title: "新增项", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-2"},
			})
			tt := renderImportDialog(t, d)
			defer tt.Close()
			if err := tt.Click(modeLabel); err != nil {
				t.Fatal(err, tt.Texts())
			}
			tt.Frame()
			if modeLabel == "只新增" && tt.HasText("覆盖") {
				t.Fatal("只新增模式不应显示逐项覆盖入口")
			}
			if err := tt.Click("确认导入"); err != nil {
				t.Fatal(err, tt.Texts())
			}
			tt.Frame()
			if len(h.data.Tasks) != 2 {
				t.Fatalf("应新增 1 条且保留已有任务：%+v", h.data.Tasks)
			}
			got := h.data.Tasks[0]
			if got.Title != "本地标题" || got.Note != "本地备注" || got.Type != model.TypeFeat || got.Status != model.StatusTodo || got.Version != "" {
				t.Fatalf("%s 模式不应覆盖本地任务：%+v", modeLabel, got)
			}
		})
	}
}

func TestImportIncrementalPerItemOverride(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	task := model.NewTask("a", "本地标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
	task.SourceID = "R-1"
	task.Note = "本地备注"
	task.Subtasks = []model.Subtask{{Title: "本地子任务"}}
	data.Tasks = append(data.Tasks, task)
	h := &importTestHost{data: data}
	d := newImportTestDialog(h, []importer.Item{
		{Title: "原表标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeOpt, Note: "原表备注", Status: model.StatusDone, SourceStatus: "已实现", SourceID: "R-1", Version: "2.0"},
	})
	tt := renderImportDialog(t, d)
	defer tt.Close()
	if err := tt.Click("覆盖"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("已覆盖") {
		t.Fatalf("覆盖按钮状态未更新：%v", tt.Texts())
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if len(h.data.Tasks) != 1 {
		t.Fatalf("逐项覆盖不应新增重复任务：%+v", h.data.Tasks)
	}
	got := h.data.Tasks[0]
	if got.Title != "原表标题" || got.Note != "原表备注" || got.Type != model.TypeOpt || got.Status != model.StatusDone || got.CompletedAt == nil || got.Version != "2.0" || got.SourceStatus != "已实现" {
		t.Fatalf("逐项覆盖未应用原表字段：%+v", got)
	}
	if len(got.Subtasks) != 1 || got.Subtasks[0].Title != "本地子任务" {
		t.Fatalf("逐项覆盖不应清掉本地子任务：%+v", got)
	}
}

func TestImportDiscardsOverrideAfterExternalEdit(t *testing.T) {
	data := model.DefaultData()
	task := model.NewTask("x", "原任务", model.ProjectKogyokuFolio, model.TypeFeat, time.Now())
	task.SourceID = "R-1"
	data.Tasks = append(data.Tasks, task)
	h := &importTestHost{data: data}
	d := newImportTestDialog(h, []importer.Item{{ProjectID: task.ProjectID, SourceID: task.SourceID, Title: "来自表格", Type: task.Type, Status: task.Status}})
	tt := renderImportDialog(t, d)
	defer tt.Close()
	if err := tt.Click("覆盖"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.data = data.Clone()
	h.data.Tasks[0].Title = "刚在抽屉修改"
	d.RefreshPreview()
	tt.Advance(time.Second)
	if tt.HasText("已覆盖") || len(d.overrides) > 0 {
		t.Fatal(tt.Texts())
	}
	d.confirm()
	if h.commitCalls != 0 || h.data.Tasks[0].Title != "刚在抽屉修改" {
		t.Fatal(h.data.Tasks)
	}
}

func TestImportIncrementalConflictNotAutoOverwritten(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	a := model.NewTask("a", "同名任务", model.ProjectKogyokuFolio, model.TypeFeat, now)
	a.Note = "本地 A"
	b := model.NewTask("b", "同名任务", model.ProjectKogyokuFolio, model.TypeFeat, now)
	b.Note = "本地 B"
	data.Tasks = append(data.Tasks, a, b)
	h := &importTestHost{data: data}
	d := newImportTestDialog(h, []importer.Item{
		{Title: "同名任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeOpt, Note: "原表内容", Status: model.StatusDone},
	})
	tt := renderImportDialog(t, d)
	defer tt.Close()
	if !tt.HasText("冲突 1") || !tt.HasText("冲突") {
		t.Fatalf("多对一冲突未展示：%v", tt.Texts())
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if h.commitCalls != 0 || h.importCalls != 0 {
		t.Fatalf("无改动时不应提交：commit=%d import=%d", h.commitCalls, h.importCalls)
	}
	if len(h.data.Tasks) != 2 || h.data.Tasks[0].Title != "同名任务" || h.data.Tasks[0].Status != model.StatusTodo || h.data.Tasks[1].Note != "本地 B" {
		t.Fatalf("冲突项不应新增或覆盖本地任务：%+v", h.data.Tasks)
	}
}

func TestImportUsesCommitImportWhenAvailable(t *testing.T) {
	base := &importTestHost{data: model.DefaultData()}
	h := &backupImportHost{importTestHost: base}
	d := newImportTestDialog(h, []importer.Item{{Title: "新任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo}})
	d.confirm()
	if h.importCalls != 1 || h.commitCalls != 0 {
		t.Fatalf("应优先调用 CommitImport：import=%d commit=%d", h.importCalls, h.commitCalls)
	}
	if len(h.data.Tasks) != 1 {
		t.Fatalf("导入未生效：%+v", h.data.Tasks)
	}

	h.fail = true
	base.data = model.DefaultData()
	d = newImportTestDialog(h, []importer.Item{{Title: "失败任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo}})
	d.open.Set(true)
	d.confirm()
	if h.importCalls != 2 || len(h.data.Tasks) != 0 || !d.Open() {
		t.Fatalf("CommitImport 失败时应保留对话框且不落盘：import=%d tasks=%d open=%v", h.importCalls, len(h.data.Tasks), d.Open())
	}
}

func TestImportOpenCancelAndDropPriority(t *testing.T) {
	base := &importTestHost{data: model.DefaultData(), dropHandled: true}
	h := &dropImportHost{importTestHost: base}
	d := NewImportDialog(h)
	if d.Open() {
		t.Fatal("初始应为收起")
	}

	// 宿主声明接管拖入文件时，即使路径数量不是 1 也不提示、不启动导入。
	d.drop([]string{"a.pdf", "b.pdf"})
	if h.dropHandled != true || len(base.dropCalls) != 1 || len(base.reports) != 0 || d.busy {
		t.Fatalf("托管拖入未优先停止导入：calls=%v reports=%v busy=%v", base.dropCalls, base.reports, d.busy)
	}
	// 单文件同样在托管时立即停止，不进入读取 / 导入流程。
	base.dropHandled = true
	d.drop([]string{"C:\\not-exists\\doc.xlsx"})
	if len(base.dropCalls) != 2 || len(base.reports) != 0 || d.busy {
		t.Fatalf("单文件托管拖入不应启动导入：calls=%v reports=%v busy=%v", base.dropCalls, base.reports, d.busy)
	}

	// 宿主不接管时保持原有行为：多文件提示，单文件进入导入流程。
	base.dropHandled = false
	d.drop([]string{"a.pdf", "b.pdf"})
	if len(base.dropCalls) != 3 || len(base.reports) != 1 || base.reports[0] != "请每次拖入一份文档" || d.busy {
		t.Fatalf("未托管多文件处理异常：reports=%v busy=%v", base.reports, d.busy)
	}

	// 取消按钮关闭对话框并更新 Open()。
	plain := &importTestHost{data: model.DefaultData()}
	d = newImportTestDialog(plain, []importer.Item{{Title: "任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo}})
	tt := renderImportDialog(t, d)
	defer tt.Close()
	if !d.Open() {
		t.Fatal("展开后 Open() 应为 true")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if d.Open() {
		t.Fatal("取消后 Open() 应为 false")
	}
	if plain.commitCalls != 0 || len(plain.data.Tasks) != 0 {
		t.Fatal("取消不应导入任务")
	}
}

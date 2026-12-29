package importer

import (
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"kogyokufolio/internal/model"
)

func TestParseExcelSourceIDAndVersion(t *testing.T) {
	raw := buildTestXLSX(t, func(f *excelize.File) {
		if err := f.SetSheetName("Sheet1", "需求清单"); err != nil {
			t.Fatal(err)
		}
		setSheetRows(t, f, "需求清单", [][]any{
			{"编号", "版本", "项目", "需求项", "类型", "状态", "需求说明", "备注"},
			{"REQ-1", "1.2", "小玉云笈", "实现增量导入", "功能", "未完成", "细节", "本地说明"},
		})
	})
	items, err := Parse("需求.xlsx", raw, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("解析条数 = %d，期望 1", len(items))
	}
	it := items[0]
	if it.SourceID != "REQ-1" || it.Version != "1.2" || it.Title != "实现增量导入" || it.ProjectID != model.ProjectKogyokuFolio {
		t.Fatalf("编号 / 版本未正确映射：%+v", it)
	}
	// 原有附加字段保留在备注中的行为不变，编号和版本也继续保留，兼容旧任务备注。
	for _, want := range []string{"编号：REQ-1", "版本：1.2", "需求说明：细节", "备注：本地说明"} {
		if !strings.Contains(it.Note, want) {
			t.Errorf("备注缺少 %q：%q", want, it.Note)
		}
	}

	csvItems, err := Parse("需求.csv", []byte("编号,版本,标题\nREQ-2,2.0,CSV 任务\n"), Options{})
	if err != nil || len(csvItems) != 1 || csvItems[0].SourceID != "REQ-2" || csvItems[0].Version != "2.0" {
		t.Fatalf("CSV 编号 / 版本解析异常：%+v err=%v", csvItems, err)
	}
}

func TestPlanMatchesSourceIDFirstAndIsolatesProjects(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	a := model.NewTask("a", "旧标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
	a.SourceID = "R-1"
	b := model.NewTask("b", "另一个", model.ProjectKogyokuBox, model.TypeFeat, now)
	b.SourceID = "R-2"
	data.Tasks = append(data.Tasks, a, b)

	plan, err := PlanImport(data, []Item{
		{Title: "旧标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-1"},
		{Title: "另一个", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-2"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Entries) != 2 || plan.Same != 1 || plan.New != 1 {
		t.Fatalf("统计异常：%+v", plan)
	}
	if plan.Entries[0].Kind != EntrySame || plan.Entries[0].TaskID != "a" || plan.Entries[0].MatchBy != MatchSourceID {
		t.Fatalf("编号匹配异常：%+v", plan.Entries[0])
	}
	if plan.Entries[1].Kind != EntryNew || plan.Entries[1].TaskID != "" {
		t.Fatalf("不同项目不应互相匹配：%+v", plan.Entries[1])
	}
	if len(data.Tasks) != 2 {
		t.Fatal("PlanImport 不应修改输入数据")
	}
}

func TestPlanMatchesLegacyNoteSourceIDAndVersion(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	note := "优先级：P1\n编号：OLD-2\n版本/阶段：1.0\n需求说明：细节"
	task := model.NewTask("legacy", "遗留任务", model.ProjectKogyokuFolio, model.TypeFeat, now)
	task.Note = note
	data.Tasks = append(data.Tasks, task)

	base := Item{Title: "遗留任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Note: note, SourceID: "OLD-2", Version: "1.0", Status: model.StatusTodo}
	plan, err := PlanImport(data, []Item{base}, true)
	if err != nil {
		t.Fatal(err)
	}
	e := plan.Entries[0]
	if e.Kind != EntrySame || e.TaskID != "legacy" || e.MatchBy != MatchLegacyNoteID {
		t.Fatalf("备注编号兼容匹配异常：%+v", e)
	}

	changed := base
	changed.Status = model.StatusDone
	plan, err = PlanImport(data, []Item{changed}, true)
	if err != nil {
		t.Fatal(err)
	}
	e = plan.Entries[0]
	if e.Kind != EntryChanged || !e.Changes.Status || e.Changes.Any() == false || plan.Changed != 1 || plan.StatusChanged != 1 {
		t.Fatalf("旧任务状态变化识别异常：%+v plan=%+v", e, plan)
	}
}

func TestPlanConservativeTitleMatchingAndAmbiguityProtection(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	data.Tasks = append(data.Tasks, model.NewTask("t1", "修复登录", model.ProjectKogyokuFolio, model.TypeFeat, now))

	plan, err := PlanImport(data, []Item{
		{Title: " 修复登录 ", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
		{Title: "修复登录问题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Same != 1 || plan.New != 1 || plan.Entries[0].MatchBy != MatchTitle || plan.Entries[1].Kind != EntryNew {
		t.Fatalf("保守标题匹配异常：%+v", plan.Entries)
	}

	// 同项目多条同名本地任务：不做多对一猜测，标记冲突并跳过。
	dup := data.Clone()
	dup.Tasks = append(dup.Tasks, model.NewTask("t2", "修复登录", model.ProjectKogyokuBox, model.TypeFeat, now))
	dup.Tasks = append(dup.Tasks, model.NewTask("t3", "修复登录", model.ProjectKogyokuFolio, model.TypeFeat, now))
	plan, err = PlanImport(dup, []Item{{Title: "修复登录", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Conflict != 1 || plan.Changed != 0 || plan.Same != 0 {
		t.Fatalf("多对一标题应标记冲突：%+v", plan)
	}
	result, res, err := ApplyPlan(dup, plan, ApplyOptions{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed() || len(result.Tasks) != len(dup.Tasks) || len(dup.Tasks) != 3 {
		t.Fatalf("冲突项不应新增或覆盖：%+v res=%+v", plan, res)
	}
}

func TestPlanIDTitleCrossConflictAndDuplicateSourceID(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	a := model.NewTask("a", "甲", model.ProjectKogyokuFolio, model.TypeFeat, now)
	a.SourceID = "R-1"
	b := model.NewTask("b", "乙", model.ProjectKogyokuFolio, model.TypeFeat, now)
	b.SourceID = "R-2"
	data.Tasks = append(data.Tasks, a, b)

	// 编号指向 A，但标题指向另一条 B：冲突保护，不覆盖任何一条。
	plan, err := PlanImport(data, []Item{{Title: "乙", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-1"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Conflict != 1 || plan.Entries[0].Kind != EntryConflict || !strings.Contains(plan.Entries[0].Conflict, "分别匹配") {
		t.Fatalf("编号与标题冲突未识别：%+v", plan.Entries)
	}

	// 原表两行共用同一编号但标题不同：第二行标记冲突。
	plan, err = PlanImport(data, []Item{
		{Title: "甲", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-1"},
		{Title: "新标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-1"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Same != 1 || plan.Conflict != 1 || plan.Entries[1].Kind != EntryConflict {
		t.Fatalf("原表重复编号保护异常：%+v", plan.Entries)
	}

	// 新编号 + 与其它编号任务同名：开启去重时跳过，关闭时作为新增。
	item := Item{Title: "甲", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "R-9"}
	plan, _ = PlanImport(data, []Item{item}, true)
	if plan.Duplicate != 1 || plan.New != 0 {
		t.Fatalf("同名新编号应受去重选项保护：%+v", plan)
	}
	plan, _ = PlanImport(data, []Item{item}, false)
	if plan.New != 1 || plan.Entries[0].Kind != EntryNew {
		t.Fatalf("关闭去重后新编号应新增：%+v", plan)
	}
}

func TestPlanIDPriorityWithSameTitleOtherTask(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	a := model.NewTask("a", "同名任务", model.ProjectKogyokuFolio, model.TypeFeat, now)
	a.SourceID = "R-1"
	b := model.NewTask("b", "同名任务", model.ProjectKogyokuFolio, model.TypeFeat, now)
	b.SourceID = "R-2"
	data.Tasks = append(data.Tasks, a, b)

	item := Item{Title: "同名任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusDone, SourceID: "R-1"}
	plan, err := PlanImport(data, []Item{item}, true)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Changed != 1 || plan.StatusChanged != 1 || plan.Conflict != 0 || plan.Entries[0].TaskID != "a" {
		t.Fatalf("编号一致且标题一致时不应因另一条同名任务判冲突：%+v", plan.Entries)
	}
}

func TestPlanDuplicateTitleOption(t *testing.T) {
	data := model.DefaultData()
	items := []Item{
		{Title: "录入", ProjectID: model.ProjectMisc, Type: model.TypeFeat, Status: model.StatusTodo},
		{Title: "录入", ProjectID: model.ProjectMisc, Type: model.TypeFeat, Status: model.StatusTodo},
	}
	plan, _ := PlanImport(data, items, true)
	if plan.New != 1 || plan.Duplicate != 1 || plan.Entries[1].Kind != EntryDuplicate {
		t.Fatalf("去重开启时重复标题应跳过：%+v", plan.Entries)
	}
	plan, _ = PlanImport(data, items, false)
	if plan.New != 2 {
		t.Fatalf("去重关闭时同样条目都应新增：%+v", plan)
	}
}

func TestApplyPlanNeverOverwritesByDefaultAndPreservesLocalFields(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	task := model.NewTask("a", "旧标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
	task.SourceID = "R-1"
	task.Version = "1.0"
	task.Note = "本地备注"
	task.Subtasks = []model.Subtask{{Title: "本地子任务"}}
	task.Links = []string{"https://local.example"}
	task.ReleaseNote = "本地发布说明"
	task.Pinned = true
	data.Tasks = append(data.Tasks, task)

	due := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local).UnixMilli()
	item := Item{
		Title: "新标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeOpt, Note: "原表备注",
		Status: model.StatusDone, SourceStatus: "已完成", SourceID: "R-1", Version: "2.0", DueAt: &due,
	}
	plan, err := PlanImport(data, []Item{item}, true)
	if err != nil || plan.Changed != 1 || plan.StatusChanged != 1 {
		t.Fatalf("计划异常：%+v err=%v", plan, err)
	}
	e := plan.Entries[0]
	if !e.Changes.Title || !e.Changes.Type || !e.Changes.Note || !e.Changes.Due || !e.Changes.Version || !e.Changes.Status || !e.Changes.SourceStatus {
		t.Fatalf("变化字段识别不完整：%+v", e.Changes)
	}

	for _, tc := range []struct {
		name string
		opts ApplyOptions
	}{
		{"默认保留本地", ApplyOptions{Now: now}},
		{"只新增模式", ApplyOptions{Mode: ModeAddOnly, Overrides: map[string]bool{"a": true}, Now: now}},
	} {
		got, res, err := ApplyPlan(data, plan, tc.opts)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		if res.Changed() || res.Skipped != 1 {
			t.Fatalf("%s 不应产生改动：%+v", tc.name, res)
		}
		if got.Tasks[0].Title != "旧标题" || got.Tasks[0].Status != model.StatusTodo || got.Tasks[0].Version != "1.0" {
			t.Fatalf("%s 覆盖了本地任务：%+v", tc.name, got.Tasks[0])
		}
	}

	// 保留本地 + 逐项选择覆盖：只更新原表可提供的字段，本地子任务 / 链接 / 发布说明保留。
	got, res, err := ApplyPlan(data, plan, ApplyOptions{Mode: ModeKeepLocal, Overrides: map[string]bool{"a": true}, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed() || res.Updated != 1 || len(got.Tasks) != 1 {
		t.Fatalf("逐项覆盖结果异常：%+v", res)
	}
	u := got.Tasks[0]
	if u.Title != "新标题" || u.Type != model.TypeOpt || u.Note != "原表备注" || u.Version != "2.0" || u.Status != model.StatusDone || u.CompletedAt == nil || u.SourceStatus != "已完成" || u.DueAt == nil || *u.DueAt != due {
		t.Fatalf("覆盖后的字段不符：%+v", u)
	}
	// 完成任务时 model.MarkDone 会按既有语义取消置顶，其余本地专属字段应保留。
	if len(u.Subtasks) != 1 || u.Subtasks[0].Title != "本地子任务" || len(u.Links) != 1 || u.ReleaseNote != "本地发布说明" || u.Pinned {
		t.Fatalf("本地专属字段被覆盖：%+v", u)
	}
	if data.Tasks[0].Title != "旧标题" || len(data.Tasks) != 1 {
		t.Fatal("ApplyPlan 不应修改原数据")
	}
}

func TestApplyPlanSyncStatusMode(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	task := model.NewTask("a", "本地标题", model.ProjectKogyokuFolio, model.TypeFeat, now)
	task.SourceID = "R-1"
	task.Note = "本地备注"
	data.Tasks = append(data.Tasks, task)

	item := Item{Title: "原表标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeOpt, Note: "原表备注", Status: model.StatusDone, SourceStatus: "已实现", SourceID: "R-1"}
	plan, err := PlanImport(data, []Item{item}, true)
	if err != nil {
		t.Fatal(err)
	}
	got, res, err := ApplyPlan(data, plan, ApplyOptions{Mode: ModeSyncStatus, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusSynced != 1 || res.Updated != 0 || res.Added != 0 {
		t.Fatalf("同步状态统计异常：%+v", res)
	}
	u := got.Tasks[0]
	if u.Status != model.StatusDone || u.CompletedAt == nil || u.SourceStatus != "已实现" {
		t.Fatalf("状态未同步：%+v", u)
	}
	if u.Title != "本地标题" || u.Note != "本地备注" || u.Type != model.TypeFeat {
		t.Fatalf("同步状态不应覆盖其它字段：%+v", u)
	}

	// 完成 -> 待办 撤回同步。
	back := Item{Title: "本地标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Note: "本地备注", Status: model.StatusTodo, SourceID: "R-1"}
	plan, err = PlanImport(got, []Item{back}, true)
	if err != nil {
		t.Fatal(err)
	}
	got2, res, err := ApplyPlan(got, plan, ApplyOptions{Mode: ModeSyncStatus, Now: now})
	if err != nil || res.StatusSynced != 1 || got2.Tasks[0].Status != model.StatusTodo || got2.Tasks[0].CompletedAt != nil {
		t.Fatalf("撤回状态同步异常：%+v %+v %v", res, got2.Tasks[0], err)
	}

	// 仅内容变化且状态未变：同步状态模式不改动任务。
	contentOnly := Item{Title: "又改标题", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Note: "本地备注", Status: model.StatusTodo, SourceID: "R-1"}
	plan, _ = PlanImport(got2, []Item{contentOnly}, true)
	if plan.Changed != 1 || plan.StatusChanged != 0 {
		t.Fatalf("内容变化计划异常：%+v", plan)
	}
	got3, res, err := ApplyPlan(got2, plan, ApplyOptions{Mode: ModeSyncStatus, Now: now})
	if err != nil || res.Changed() || got3.Tasks[0].Title != "本地标题" {
		t.Fatalf("同步状态模式不应更新内容：%+v %+v %v", res, got3.Tasks[0], err)
	}
}

func TestApplyPlanAddsNewWithSourceIDAndVersionAndValidatesProject(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	plan, err := PlanImport(data, []Item{
		{Title: "新任务", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeBug, Note: "备注", Status: model.StatusDone, SourceID: "R-7", Version: "3.1"},
		{Title: "同批重复", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
		{Title: "同批重复", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	got, res, err := ApplyPlan(data, plan, ApplyOptions{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 2 || res.Skipped != 1 || len(got.Tasks) != 2 || len(data.Tasks) != 0 {
		t.Fatalf("新增结果异常：res=%+v tasks=%d", res, len(got.Tasks))
	}
	first := got.Tasks[0]
	if first.SourceID != "R-7" || first.Version != "3.1" || first.Status != model.StatusDone || first.CompletedAt == nil {
		t.Fatalf("新增任务未映射编号 / 版本 / 状态：%+v", first)
	}

	badPlan, err := PlanImport(data, []Item{{Title: "坏项目", ProjectID: "missing", Type: model.TypeFeat, Status: model.StatusTodo}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyPlan(data, badPlan, ApplyOptions{Now: now}); err == nil {
		t.Fatal("不存在的项目应返回错误")
	}
}

func TestToTasksAndApplyMapSourceIDVersion(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	item := Item{Title: "任务", ProjectID: model.ProjectMisc, Type: model.TypeFeat, Status: model.StatusTodo, SourceID: "S-1", Version: "v1"}
	tasks := ToTasks([]Item{item}, model.DefaultData(), now)
	if len(tasks) != 1 || tasks[0].SourceID != "S-1" || tasks[0].Version != "v1" {
		t.Fatalf("ToTasks 未映射编号 / 版本：%+v", tasks)
	}
	got, added, err := Apply(model.DefaultData(), []Item{item}, true, now)
	if err != nil || added != 1 || got.Tasks[0].SourceID != "S-1" || got.Tasks[0].Version != "v1" {
		t.Fatalf("Apply 未映射编号 / 版本：%+v added=%d err=%v", got, added, err)
	}
}
func TestIncrementalOmittedFieldsPreserved(t *testing.T) {
	now := time.Now()
	d := model.DefaultData()
	v := model.NewTask("a", "旧标题", model.ProjectKogyokuBox, model.TypeBug, now)
	v.SourceID = "101"
	v.Note = "本地备注"
	v.SetDue(now)
	v.Reminded = true
	v.MarkDone(now)
	d.Tasks = append(d.Tasks, v)
	rows, err := Parse("sheet.csv", []byte("编号,标题\n101,新标题\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanImport(d, rows, true)
	if err != nil || plan.Changed != 1 || plan.StatusChanged != 0 {
		t.Fatal(err, plan)
	}
	next, _, err := ApplyPlan(d, plan, ApplyOptions{Overrides: map[string]bool{"a": true}, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	got := next.Tasks[0]
	if got.Title != "新标题" || got.Note != v.Note || got.Type != v.Type || !got.IsDone() || !got.Reminded || got.DueAt == nil {
		t.Fatal(got)
	}
}

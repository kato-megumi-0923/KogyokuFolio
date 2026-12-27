package model

import (
	"reflect"
	"testing"
	"time"
)

func taskIDs(tasks []Task) []string {
	ids := make([]string, len(tasks))
	for i := range tasks {
		ids[i] = tasks[i].ID
	}
	return ids
}

func cloneTasks(tasks []Task) []Task {
	out := make([]Task, len(tasks))
	for i := range tasks {
		out[i] = tasks[i].Clone()
	}
	return out
}

func assertTaskIDs(t *testing.T, label string, got []Task, want ...string) {
	t.Helper()
	gotIDs := taskIDs(got)
	if len(gotIDs) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(gotIDs, want) {
		t.Errorf("%s: 得到 %v，期望 %v", label, gotIDs, want)
	}
}

func assertEmptyNonNil(t *testing.T, label string, tasks []Task) {
	t.Helper()
	if tasks == nil {
		t.Errorf("%s: 应返回非 nil 空切片", label)
	}
	if len(tasks) != 0 {
		t.Errorf("%s: 期望空结果，实际 %v", label, taskIDs(tasks))
	}
}

func TestTodoLessAndSortTodos(t *testing.T) {
	nowMs := int64(1_800_000_000_000)
	due := func(v int64) *int64 { return &v }
	// 故意打乱输入顺序，覆盖：已逾期置顶、dueAt 升序、同 dueAt 按创建时间倒序、
	// 无提醒时间按创建时间倒序、创建时间相同按 ID 倒序。
	tasks := []Task{
		{ID: "pool-old", Title: "需求池-旧", CreatedAt: 1000},
		{ID: "future", Title: "远期", CreatedAt: 1000, DueAt: due(nowMs + 5000)},
		{ID: "pool-new-b", Title: "需求池-新B", CreatedAt: 3000},
		{ID: "overdue", Title: "已逾期", CreatedAt: 1000, DueAt: due(nowMs - 5000)},
		{ID: "soon-old", Title: "即将到期-旧", CreatedAt: 1000, DueAt: due(nowMs + 1000)},
		{ID: "pool-new-a", Title: "需求池-新A", CreatedAt: 3000},
		{ID: "soon-new", Title: "即将到期-新", CreatedAt: 1500, DueAt: due(nowMs + 1000)},
	}
	snapshot := cloneTasks(tasks)

	got := SortTodos(tasks)
	want := []string{"overdue", "soon-new", "soon-old", "future", "pool-new-b", "pool-new-a", "pool-old"}
	assertTaskIDs(t, "SortTodos", got, want...)

	// 入参不应被修改（顺序与内容均保持不变）。
	if !reflect.DeepEqual(tasks, snapshot) {
		t.Errorf("SortTodos 修改了入参切片")
	}

	// nil / 空输入。
	if got := SortTodos(nil); len(got) != 0 {
		t.Errorf("SortTodos(nil) 应返回空切片，实际 %v", taskIDs(got))
	}

	// TodoLess 与排序结果一致性抽查。
	if !TodoLess(got[0], got[1]) || TodoLess(got[1], got[0]) {
		t.Errorf("TodoLess 应满足反对称性")
	}
	if !TodoLess(got[4], got[5]) || got[4].ID != "pool-new-b" || got[5].ID != "pool-new-a" {
		t.Errorf("创建时间相同时应按 ID 倒序")
	}

	// 确定性：相同输入反复排序结果一致。
	for i := 0; i < 5; i++ {
		assertTaskIDs(t, "SortTodos 重复调用", SortTodos(tasks), want...)
	}
}

func TestPinnedTasksSortFirstEverywhere(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.Local)
	due := func(d time.Duration) *int64 { v := now.Add(d).UnixMilli(); return &v }
	tasks := []Task{
		{ID: "overdue", Title: "逾期未置顶", ProjectID: "p1", Type: TypeBug, Status: StatusTodo, CreatedAt: 1000, DueAt: due(-2 * time.Hour)},
		{ID: "pinned-pool", Title: "置顶需求池", ProjectID: "p2", Type: TypeOpt, Status: StatusTodo, CreatedAt: 1000, Pinned: true},
		{ID: "pool", Title: "普通需求池", ProjectID: "p1", Type: TypeFeat, Status: StatusTodo, CreatedAt: 2000},
		{ID: "pinned-due", Title: "置顶且今天到期", ProjectID: "p1", Type: TypeFeat, Status: StatusTodo, CreatedAt: 1500, DueAt: due(30 * time.Minute), Pinned: true},
		{ID: "done", Title: "已完成", ProjectID: "p1", Type: TypeFeat, Status: StatusDone, CreatedAt: 500, CompletedAt: due(-time.Hour)},
	}

	// 待办排序：置顶永远最前，置顶组内仍按原待办规则（有提醒时间优先）；SortTodos 不做状态过滤。
	assertTaskIDs(t, "SortTodos 置顶优先", SortTodos(tasks), "pinned-due", "pinned-pool", "overdue", "pool", "done")
	// 全部待办、即将到期、项目卷宗、搜索筛选都复用同一排序。
	assertTaskIDs(t, "全部待办", FilterTasks(tasks, Filter{View: ViewTodo}, now), "pinned-due", "pinned-pool", "overdue", "pool")
	assertTaskIDs(t, "即将到期", FilterTasks(tasks, Filter{View: ViewUrgent}, now), "pinned-due", "overdue")
	assertTaskIDs(t, "项目卷宗", FilterTasks(tasks, Filter{View: ViewProject, ProjectID: "p1"}, now), "pinned-due", "overdue", "pool")
	assertTaskIDs(t, "关键词筛选", FilterTasks(tasks, Filter{View: ViewTodo, Query: "需求池"}, now), "pinned-pool", "pool")
	// 已完成视图仍按完成时间排序，不受 pinned 字段残留影响。
	assertTaskIDs(t, "已完成", FilterTasks(tasks, Filter{View: ViewDone}, now), "done")

	// 分组：置顶单独成组排在最前，不再落入原时间分组。
	groups := GroupTodos(tasks[:4], now)
	assertTaskIDs(t, "置顶组", groups[GroupPinned], "pinned-due", "pinned-pool")
	assertTaskIDs(t, "已逾期 & 今天到期", groups[GroupOverdueToday], "overdue")
	assertTaskIDs(t, "近期排期", groups[GroupUpcoming])
	assertTaskIDs(t, "需求池", groups[GroupPool], "pool")
	if g := GroupOf(Task{Pinned: true, DueAt: due(24 * time.Hour)}, now); g != GroupPinned {
		t.Errorf("置顶任务分组 = %v，期望 GroupPinned", g)
	}
}

func TestSortDone(t *testing.T) {
	comp := func(v int64) *int64 { return &v }
	tasks := []Task{
		{ID: "done-old", CreatedAt: 100, CompletedAt: comp(3000)},
		{ID: "done-new-1", CreatedAt: 100, CompletedAt: comp(5000)},
		{ID: "done-new-2", CreatedAt: 200, CompletedAt: comp(5000)},
		{ID: "done-none", CreatedAt: 999}, // 正常数据不会出现，仅用于验证兜底为 0
	}
	snapshot := cloneTasks(tasks)

	got := SortDone(tasks)
	// 完成时间倒序；相同完成时间按创建时间倒序（200 在 100 前）；无完成时间排最后。
	assertTaskIDs(t, "SortDone", got, "done-new-2", "done-new-1", "done-old", "done-none")
	if !reflect.DeepEqual(tasks, snapshot) {
		t.Errorf("SortDone 修改了入参切片")
	}
	if got := SortDone(nil); len(got) != 0 {
		t.Errorf("SortDone(nil) 应返回空切片")
	}
}

func TestUrgentOverdueAndReminderFlags(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	nowMs := now.UnixMilli()
	ptr := func(v int64) *int64 { return &v }

	cases := []struct {
		name        string
		task        Task
		urgent      bool
		overdue     bool
		needsRemind bool
	}{
		{
			name: "待办未设提醒时间",
			task: Task{ID: "t", Status: StatusTodo},
		},
		{
			name:        "待办已逾期且未提醒",
			task:        Task{ID: "t", Status: StatusTodo, DueAt: ptr(nowMs - 1)},
			urgent:      true,
			overdue:     true,
			needsRemind: true,
		},
		{
			name:        "待办恰好到点",
			task:        Task{ID: "t", Status: StatusTodo, DueAt: ptr(nowMs)},
			urgent:      true,
			overdue:     false,
			needsRemind: true,
		},
		{
			name:    "待办恰好 1 小时后到期",
			task:    Task{ID: "t", Status: StatusTodo, DueAt: ptr(nowMs + int64(time.Hour/time.Millisecond))},
			urgent:  true,
			overdue: false,
		},
		{
			name:    "待办超过 1 小时后到期",
			task:    Task{ID: "t", Status: StatusTodo, DueAt: ptr(nowMs + int64(time.Hour/time.Millisecond) + 1)},
			urgent:  false,
			overdue: false,
		},
		{
			name:    "待办已逾期但已提醒",
			task:    Task{ID: "t", Status: StatusTodo, DueAt: ptr(nowMs - int64(time.Minute/time.Millisecond)), Reminded: true},
			urgent:  true,
			overdue: true,
		},
		{
			name: "已完成即使逾期且未提醒也不应触发",
			task: Task{ID: "t", Status: StatusDone, DueAt: ptr(nowMs - 1), Reminded: false, CompletedAt: ptr(nowMs)},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.task.IsUrgent(now); got != c.urgent {
				t.Errorf("IsUrgent = %v，期望 %v", got, c.urgent)
			}
			if got := c.task.IsOverdue(now); got != c.overdue {
				t.Errorf("IsOverdue = %v，期望 %v", got, c.overdue)
			}
			if got := c.task.NeedsReminder(now); got != c.needsRemind {
				t.Errorf("NeedsReminder = %v，期望 %v", got, c.needsRemind)
			}
		})
	}
}

// queryFixture 构造覆盖多项目、多类型、多状态、有/无提醒时间与备注关键词的测试数据。
func queryFixture() ([]Task, time.Time) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.Local)
	dueAt := func(d time.Duration) *int64 {
		v := now.Add(d).UnixMilli()
		return &v
	}
	base := time.UnixMilli(1_700_000_000_000)
	mk := func(id, title, project string, typ TaskType, status TaskStatus, createdOffset time.Duration, due, completed *int64, note string) Task {
		return Task{
			ID:          id,
			Title:       title,
			ProjectID:   project,
			Type:        typ,
			Note:        note,
			Status:      status,
			DueAt:       due,
			Reminded:    false,
			CreatedAt:   base.Add(createdOffset).UnixMilli(),
			CompletedAt: completed,
		}
	}
	tasks := []Task{
		mk("a", "修复登录崩溃", "p1", TypeBug, StatusTodo, 0, dueAt(-10*time.Minute), nil, "涉及 internal/auth.go"),
		mk("b", "新增导出功能", "p1", TypeFeat, StatusTodo, time.Second, nil, nil, "支持 JSON"),
		mk("c", "优化动画性能", "p2", TypeOpt, StatusTodo, 2*time.Second, dueAt(30*time.Minute), nil, ""),
		mk("d", "修复滚动条", "p2", TypeBug, StatusTodo, 3*time.Second, dueAt(2*time.Hour), nil, "UI alignment"),
		mk("e", "整理日志", "p1", TypeOpt, StatusTodo, 4*time.Second, nil, nil, "包含 JSON 示例"),
		mk("f", "已完成功能", "p1", TypeFeat, StatusDone, -10*time.Second, dueAt(-time.Hour), dueAt(-5*time.Minute), "JSON 导出"),
		mk("g", "已修复 Bug", "p2", TypeBug, StatusDone, -9*time.Second, nil, dueAt(-time.Minute), ""),
		mk("h", "更早完成", "p1", TypeFeat, StatusDone, -8*time.Second, nil, dueAt(-10*time.Minute), ""),
	}
	return tasks, now
}

func TestFilterTasks(t *testing.T) {
	tasks, now := queryFixture()
	snapshot := cloneTasks(tasks)

	cases := []struct {
		name string
		raw  []Task
		// filter 为 nil 时验证 Data.FilterTasks 方法；data 在子测试中单独提供。
		filter Filter
		want   []string
	}{
		{"全部待办按提醒时间与创建时间排序", tasks, Filter{View: ViewTodo}, []string{"a", "c", "d", "e", "b"}},
		{"视图为空按全部待办处理", tasks, Filter{}, []string{"a", "c", "d", "e", "b"}},
		{"即将到期含逾期与 1 小时内", tasks, Filter{View: ViewUrgent}, []string{"a", "c"}},
		{"已完成按完成时间倒序", tasks, Filter{View: ViewDone}, []string{"g", "f", "h"}},
		{"项目卷宗仅显示该项目待办", tasks, Filter{View: ViewProject, ProjectID: "p1"}, []string{"a", "e", "b"}},
		{"项目卷宗 p2", tasks, Filter{View: ViewProject, ProjectID: "p2"}, []string{"c", "d"}},
		{"项目卷宗缺少项目 ID 返回空", tasks, Filter{View: ViewProject}, nil},
		{"全部待办叠加项目筛选", tasks, Filter{View: ViewTodo, ProjectID: "p2"}, []string{"c", "d"}},
		{"已完成叠加项目筛选", tasks, Filter{View: ViewDone, ProjectID: "p2"}, []string{"g"}},
		{"即将到期叠加项目筛选", tasks, Filter{View: ViewUrgent, ProjectID: "p2"}, []string{"c"}},
		{"全部待办筛选 Bug", tasks, Filter{View: ViewTodo, Type: TypeBug}, []string{"a", "d"}},
		{"已完成筛选功能", tasks, Filter{View: ViewDone, Type: TypeFeat}, []string{"f", "h"}},
		{"TypeAll 等同于不过滤类型", tasks, Filter{View: ViewTodo, Type: TypeAll}, []string{"a", "c", "d", "e", "b"}},
		{"关键词同时匹配备注且不区分大小写", tasks, Filter{View: ViewTodo, Query: "  json "}, []string{"e", "b"}},
		{"已完成按备注关键词匹配", tasks, Filter{View: ViewDone, Query: "JSON"}, []string{"f"}},
		{"关键词匹配标题", tasks, Filter{View: ViewTodo, Query: "修复"}, []string{"a", "d"}},
		{"关键词匹配英文备注不区分大小写", tasks, Filter{View: ViewTodo, Query: "ui ALIGNMENT"}, []string{"d"}},
		{"关键词无匹配返回空", tasks, Filter{View: ViewTodo, Query: "不存在的关键词"}, nil},
		{"项目卷宗叠加类型与关键词", tasks, Filter{View: ViewProject, ProjectID: "p1", Type: TypeBug, Query: "登录"}, []string{"a"}},
		{"项目卷宗叠加关键词", tasks, Filter{View: ViewProject, ProjectID: "p1", Query: "json"}, []string{"e", "b"}},
		{"项目卷宗叠加类型", tasks, Filter{View: ViewProject, ProjectID: "p1", Type: TypeFeat}, []string{"b"}},
		{"未知类型筛选不到任何任务", tasks, Filter{View: ViewTodo, Type: TaskType("story")}, nil},
		{"未知视图返回空", tasks, Filter{View: View("settings")}, nil},
		{"nil 任务列表", nil, Filter{View: ViewTodo}, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := FilterTasks(c.raw, c.filter, now)
			assertTaskIDs(t, c.name, got, c.want...)
			if len(c.want) == 0 {
				assertEmptyNonNil(t, c.name, got)
			}
		})
	}

	// 入参顺序与内容不应被修改。
	if !reflect.DeepEqual(tasks, snapshot) {
		t.Errorf("FilterTasks 修改了入参切片")
	}

	// 返回的是副本：修改结果不应回写原任务（包括 DueAt 指针指向的值）。
	res := FilterTasks(tasks, Filter{View: ViewTodo}, now)
	if len(res) == 0 {
		t.Fatal("FilterTasks 结果不应为空")
	}
	origDue := *tasks[0].DueAt
	res[0].Title = "被改名"
	res[0].SetDueAt(123456789)
	if tasks[0].Title != "修复登录崩溃" {
		t.Errorf("修改筛选结果回写了原任务标题: %q", tasks[0].Title)
	}
	if *tasks[0].DueAt != origDue {
		t.Errorf("修改筛选结果回写了原任务 DueAt: %d != %d", *tasks[0].DueAt, origDue)
	}

	// Data.FilterTasks 便捷方法。
	d := DefaultData()
	d.Tasks = tasks
	assertTaskIDs(t, "Data.FilterTasks 全部待办", d.FilterTasks(Filter{View: ViewTodo}, now), "a", "c", "d", "e", "b")
	assertTaskIDs(t, "Data.FilterTasks 已完成", d.FilterTasks(Filter{View: ViewDone}, now), "g", "f", "h")
	var nilData *Data
	assertEmptyNonNil(t, "nil 数据 FilterTasks", nilData.FilterTasks(Filter{View: ViewTodo}, now))
}

func TestCounts(t *testing.T) {
	tasks, now := queryFixture()
	d := &Data{
		SchemaVersion: CurrentSchemaVersion,
		Settings:      DefaultSettings(),
		Projects: []Project{
			{ID: "p1", Name: "项目一", Color: "#bd354b"},
			{ID: "p2", Name: "项目二", Color: "#2d6ab3"},
			{ID: "p3", Name: "空项目", Color: "#a5661b"},
		},
		Tasks: tasks,
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("测试数据应合法: %v", err)
	}

	c := d.Counts(now)
	if c.Todo != 5 || c.Done != 3 || c.Urgent != 2 {
		t.Errorf("Counts = %+v，期望 Todo=5 Done=3 Urgent=2", c)
	}
	wantProjects := map[string]int{"p1": 3, "p2": 2, "p3": 0}
	if !reflect.DeepEqual(c.Projects, wantProjects) {
		t.Errorf("项目待办统计 = %v，期望 %v", c.Projects, wantProjects)
	}

	var nilData *Data
	empty := nilData.Counts(now)
	if empty.Todo != 0 || empty.Done != 0 || empty.Urgent != 0 || empty.Projects == nil || len(empty.Projects) != 0 {
		t.Errorf("nil 数据 Counts = %+v", empty)
	}
}

func TestGroupTodos(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.Local)
	at := func(y int, m time.Month, d, hh, mm, ss int) *int64 {
		v := time.Date(y, m, d, hh, mm, ss, 0, time.Local).UnixMilli()
		return &v
	}
	tasks := []Task{
		{ID: "pool-old", CreatedAt: 1000},
		{ID: "nextWeek", CreatedAt: 1000, DueAt: at(2027, 1, 3, 12, 0, 0)},
		{ID: "todayLate", CreatedAt: 1000, DueAt: at(2026, 12, 27, 23, 59, 59)},
		{ID: "pinnedPool", CreatedAt: 1000, Pinned: true},
		{ID: "overdue", CreatedAt: 1000, DueAt: at(2026, 12, 26, 10, 0, 0)},
		{ID: "tomorrowExact", CreatedAt: 1000, DueAt: at(2026, 12, 28, 0, 0, 0)},
		{ID: "pool-new", CreatedAt: 2000},
		{ID: "pinnedTomorrow", CreatedAt: 1000, Pinned: true, DueAt: at(2026, 12, 28, 9, 0, 0)},
		{ID: "todayEarly", CreatedAt: 1000, DueAt: at(2026, 12, 27, 9, 0, 0)},
		{ID: "overdueOlder", CreatedAt: 1000, DueAt: at(2026, 12, 20, 8, 0, 0)},
	}
	snapshot := cloneTasks(tasks)

	groups := GroupTodos(tasks, now)
	assertTaskIDs(t, "置顶", groups[GroupPinned], "pinnedTomorrow", "pinnedPool")
	assertTaskIDs(t, "已逾期 & 今天到期", groups[GroupOverdueToday], "overdueOlder", "overdue", "todayEarly", "todayLate")
	assertTaskIDs(t, "近期排期", groups[GroupUpcoming], "tomorrowExact", "nextWeek")
	assertTaskIDs(t, "需求池", groups[GroupPool], "pool-new", "pool-old")
	if !reflect.DeepEqual(tasks, snapshot) {
		t.Errorf("GroupTodos 修改了入参切片")
	}

	if g := GroupOf(Task{DueAt: at(2026, 12, 26, 10, 0, 0)}, now); g != GroupOverdueToday {
		t.Errorf("逾期任务分组 = %v，期望 GroupOverdueToday", g)
	}
	if g := GroupOf(Task{DueAt: at(2026, 12, 28, 0, 0, 0)}, now); g != GroupUpcoming {
		t.Errorf("明天 0 点任务分组 = %v，期望 GroupUpcoming", g)
	}
	if g := GroupOf(Task{}, now); g != GroupPool {
		t.Errorf("未设提醒时间任务分组 = %v，期望 GroupPool", g)
	}

	// 空结果时四个分组仍应为非 nil 切片。
	empty := GroupTodos(nil, now)
	for i := 0; i < TodoGroupCount; i++ {
		if empty[i] == nil {
			t.Errorf("空结果的分组 %d 不应为 nil", i)
		}
		if len(empty[i]) != 0 {
			t.Errorf("空结果的分组 %d 应为空，实际 %v", i, taskIDs(empty[i]))
		}
	}
}

func TestDueReminders(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	at := func(d time.Duration) *int64 {
		v := now.Add(d).UnixMilli()
		return &v
	}
	doneAt := now.UnixMilli()
	tasks := []Task{
		{ID: "overdue", Title: "逾期未提醒", ProjectID: "p1", Type: TypeBug, Status: StatusTodo, CreatedAt: 100, DueAt: at(-10 * time.Minute)},
		{ID: "reminded", Title: "逾期已提醒", ProjectID: "p1", Type: TypeBug, Status: StatusTodo, CreatedAt: 100, DueAt: at(-20 * time.Minute), Reminded: true},
		{ID: "due-now", Title: "恰好到点", ProjectID: "p1", Type: TypeFeat, Status: StatusTodo, CreatedAt: 200, DueAt: at(0)},
		{ID: "future", Title: "尚未到点", ProjectID: "p1", Type: TypeFeat, Status: StatusTodo, CreatedAt: 100, DueAt: at(time.Minute)},
		{ID: "no-due", Title: "未设时间", ProjectID: "p1", Type: TypeOpt, Status: StatusTodo, CreatedAt: 100},
		{ID: "done", Title: "已完成", ProjectID: "p1", Type: TypeBug, Status: StatusDone, CreatedAt: 100, DueAt: at(-5 * time.Minute), CompletedAt: &doneAt},
	}

	got := DueReminders(tasks, now)
	assertTaskIDs(t, "DueReminders", got, "overdue", "due-now")

	// 返回副本：修改结果不影响原任务。
	got[0].Title = "被改名"
	got[0].SetDueAt(1)
	if tasks[0].Title != "逾期未提醒" {
		t.Errorf("修改 DueReminders 结果影响了原任务标题")
	}
	if tasks[0].DueAt == nil || *tasks[0].DueAt != now.Add(-10*time.Minute).UnixMilli() {
		t.Errorf("修改 DueReminders 结果影响了原任务 DueAt")
	}

	d := DefaultData()
	d.Tasks = tasks
	assertTaskIDs(t, "Data.DueReminders", d.DueReminders(now), "overdue", "due-now")

	var nilData *Data
	assertEmptyNonNil(t, "nil 数据 DueReminders", nilData.DueReminders(now))
	assertEmptyNonNil(t, "空任务列表 DueReminders", DueReminders(nil, now))
	assertEmptyNonNil(t, "仅已提醒任务 DueReminders", DueReminders(tasks[1:2], now))
	assertEmptyNonNil(t, "仅未到点任务 DueReminders", DueReminders(tasks[3:4], now))
	assertEmptyNonNil(t, "仅未设时间任务 DueReminders", DueReminders(tasks[4:5], now))
}

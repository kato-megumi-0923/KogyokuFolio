package model

import (
	"encoding/json"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func int64Ptr(v int64) *int64 { return &v }

func TestDefaultData(t *testing.T) {
	d := DefaultData()
	if d == nil {
		t.Fatal("DefaultData 不应返回 nil")
	}
	if CurrentSchemaVersion != 1 {
		t.Fatalf("CurrentSchemaVersion = %d，期望 1", CurrentSchemaVersion)
	}
	if d.SchemaVersion != CurrentSchemaVersion {
		t.Fatalf("SchemaVersion = %d，期望 %d", d.SchemaVersion, CurrentSchemaVersion)
	}
	wantSettings := Settings{
		Theme:              ThemeLight,
		PageSize:           10,
		DockVisible:        true,
		DockOnClose:        true,
		DockXRatio:         0.5,
		HoverDelayMs:       150,
		Muted:              false,
		SnoozeMinutes:      10,
		AutoStart:          false,
		FullscreenSuppress: true,
		AppIcon:            IconMascot,
	}
	if d.Settings != wantSettings {
		t.Errorf("默认设置 = %+v，期望 %+v", d.Settings, wantSettings)
	}
	if d.Settings != DefaultSettings() {
		t.Errorf("DefaultData 内的设置应与 DefaultSettings 一致")
	}
	wantProjects := []Project{
		{ID: ProjectKogyokuBox, Name: "小玉工具箱", Color: "#bd354b"},
		{ID: ProjectKogyokuFolio, Name: "小玉云笈", Color: "#2d6ab3"},
		{ID: ProjectMisc, Name: "日常杂项", Color: "#a5661b"},
	}
	if !reflect.DeepEqual(d.Projects, wantProjects) {
		t.Errorf("默认项目 = %+v，期望 %+v", d.Projects, wantProjects)
	}
	if d.Tasks == nil || len(d.Tasks) != 0 {
		t.Errorf("默认任务应为非 nil 空切片，实际 %#v", d.Tasks)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("默认数据应通过校验: %v", err)
	}
}

func TestDefaultsReturnFreshCopies(t *testing.T) {
	d1 := DefaultData()
	d1.Projects[0].Name = "被修改"
	d1.Settings.PageSize = 50
	d1.Tasks = append(d1.Tasks, Task{ID: "x"})

	d2 := DefaultData()
	if d2.Projects[0].Name != "小玉工具箱" {
		t.Errorf("默认项目被共享修改: %q", d2.Projects[0].Name)
	}
	if d2.Settings.PageSize != 10 {
		t.Errorf("默认设置被共享修改: %d", d2.Settings.PageSize)
	}
	if len(d2.Tasks) != 0 {
		t.Errorf("默认任务被共享修改: %d", len(d2.Tasks))
	}
}

func assertJSONKeys(t *testing.T, raw map[string]json.RawMessage, want ...string) {
	t.Helper()
	got := make([]string, 0, len(raw))
	for k := range raw {
		got = append(got, k)
	}
	sort.Strings(got)
	wantSorted := append([]string(nil), want...)
	sort.Strings(wantSorted)
	if !reflect.DeepEqual(got, wantSorted) {
		t.Errorf("JSON 字段集合 = %v，期望 %v", got, wantSorted)
	}
}

func TestJSONSchemaMatchesDesign(t *testing.T) {
	d := DefaultData()
	todo := NewTask("t_1", "待办", ProjectKogyokuBox, TypeBug, time.UnixMilli(1735238400000))
	todo.Note = "备注"
	todo.SetDueAt(1735242000000)
	done := NewTask("t_2", "已完成", ProjectMisc, TypeOpt, time.UnixMilli(1735238400000))
	done.MarkDone(time.UnixMilli(1735238460000))
	pool := NewTask("t_3", "无提醒时间", ProjectKogyokuFolio, TypeFeat, time.UnixMilli(1735238400001))
	d.Tasks = []Task{todo, done, pool}

	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("反序列化根对象失败: %v", err)
	}
	assertJSONKeys(t, root, "schema_version", "settings", "projects", "tasks")

	var settings map[string]json.RawMessage
	if err := json.Unmarshal(root["settings"], &settings); err != nil {
		t.Fatalf("反序列化 settings 失败: %v", err)
	}
	assertJSONKeys(t, settings,
		"theme", "page_size", "dock_visible", "dock_on_close", "dock_x_ratio",
		"hover_delay_ms", "muted", "snooze_minutes", "auto_start", "fullscreen_suppress", "app_icon",
	)
	var appIcon string
	if err := json.Unmarshal(settings["app_icon"], &appIcon); err != nil {
		t.Fatalf("反序列化 settings.app_icon 失败: %v", err)
	}
	if appIcon != string(IconMascot) {
		t.Errorf("settings.app_icon = %q，期望 %q", appIcon, IconMascot)
	}

	var projects []map[string]json.RawMessage
	if err := json.Unmarshal(root["projects"], &projects); err != nil {
		t.Fatalf("反序列化 projects 失败: %v", err)
	}
	if len(projects) != 3 {
		t.Fatalf("默认项目数量 = %d，期望 3", len(projects))
	}
	for i, p := range projects {
		assertJSONKeys(t, p, "id", "name", "color")
		_ = i
	}

	var rawTasks []map[string]json.RawMessage
	if err := json.Unmarshal(root["tasks"], &rawTasks); err != nil {
		t.Fatalf("反序列化 tasks 失败: %v", err)
	}
	var tasks []map[string]any
	if err := json.Unmarshal(root["tasks"], &tasks); err != nil {
		t.Fatalf("反序列化 tasks 失败: %v", err)
	}
	if len(tasks) != 3 || len(rawTasks) != 3 {
		t.Fatalf("任务数量 = %d，期望 3", len(tasks))
	}
	taskKeys := []string{"id", "title", "project_id", "type", "note", "status", "pinned", "due_at", "reminded", "created_at", "completed_at"}
	for i := range rawTasks {
		assertJSONKeys(t, rawTasks[i], taskKeys...)
	}

	// 待办：due_at 为数字，completed_at 显式为 null。
	if tasks[0]["project_id"] != ProjectKogyokuBox || tasks[0]["type"] != "bug" || tasks[0]["status"] != "todo" {
		t.Errorf("待办字段值不符: %#v", tasks[0])
	}
	if v, ok := tasks[0]["due_at"].(float64); !ok || int64(v) != 1735242000000 {
		t.Errorf("due_at = %#v，期望 1735242000000", tasks[0]["due_at"])
	}
	if v, exists := tasks[0]["completed_at"]; !exists || v != nil {
		t.Errorf("待办的 completed_at 应显式为 null，实际 exists=%v value=%#v", exists, v)
	}
	if v, exists := tasks[0]["pinned"]; !exists || v != false {
		t.Errorf("待办的 pinned 应显式为 false，实际 exists=%v value=%#v", exists, v)
	}

	// 已完成：completed_at 为数字。
	if tasks[1]["status"] != "done" {
		t.Errorf("已完成任务状态 = %#v", tasks[1]["status"])
	}
	if v, ok := tasks[1]["completed_at"].(float64); !ok || int64(v) != 1735238460000 {
		t.Errorf("completed_at = %#v，期望 1735238460000", tasks[1]["completed_at"])
	}

	// 未设提醒时间：due_at 显式为 null。
	if v, exists := tasks[2]["due_at"]; !exists || v != nil {
		t.Errorf("未设提醒时间的 due_at 应显式为 null，实际 exists=%v value=%#v", exists, v)
	}
	if tasks[2]["type"] != "feat" || tasks[2]["project_id"] != ProjectKogyokuFolio {
		t.Errorf("需求池任务字段值不符: %#v", tasks[2])
	}
}

func TestNewTaskIDAndNewTask(t *testing.T) {
	now := time.UnixMilli(1735238400000)
	if got := NewTaskID(now); got != "t_1735238400000" {
		t.Errorf("NewTaskID = %q，期望 t_1735238400000", got)
	}

	task := NewTask("t_1735238400000", "  修复体力胶囊  ", ProjectKogyokuBox, TypeBug, now)
	if task.Title != "修复体力胶囊" {
		t.Errorf("标题应去除首尾空白，实际 %q", task.Title)
	}
	if task.ID != "t_1735238400000" || task.ProjectID != ProjectKogyokuBox || task.Type != TypeBug {
		t.Errorf("NewTask 基础字段不符: %+v", task)
	}
	if task.Status != StatusTodo || task.Reminded || task.DueAt != nil || task.CompletedAt != nil {
		t.Errorf("NewTask 默认状态不符: %+v", task)
	}
	if task.CreatedAt != 1735238400000 || task.Note != "" {
		t.Errorf("NewTask 创建时间或备注不符: %+v", task)
	}
	if err := task.Validate(); err != nil {
		t.Errorf("NewTask 结果应合法: %v", err)
	}

	fallback := NewTask("t_2", "未知类型回退", ProjectMisc, TaskType("story"), now)
	if fallback.Type != TypeFeat {
		t.Errorf("未知类型应回退为 feat，实际 %q", fallback.Type)
	}
}

func TestTaskLifecycleAndClone(t *testing.T) {
	now := time.UnixMilli(1735238400000)
	task := NewTask("t_1", "任务", ProjectKogyokuBox, TypeOpt, now)

	due := time.UnixMilli(1735242000000)
	task.SetDue(due)
	if task.DueAt == nil || *task.DueAt != 1735242000000 || task.Reminded {
		t.Fatalf("SetDue 后字段不符: %+v", task)
	}
	if got, ok := task.DueTime(); !ok || !got.Equal(due) {
		t.Errorf("DueTime = (%v, %v)，期望 %v", got, ok, due)
	}

	task.Reminded = true
	task.SetDueAt(1735245600000)
	if task.Reminded {
		t.Errorf("重设提醒时间后应复位 reminded")
	}
	if *task.DueAt != 1735245600000 {
		t.Errorf("SetDueAt 未生效: %d", *task.DueAt)
	}

	task.Reminded = true
	task.ClearDue()
	if task.DueAt != nil || task.Reminded {
		t.Errorf("ClearDue 后应清空 due_at 并复位 reminded: %+v", task)
	}
	if _, ok := task.DueTime(); ok {
		t.Errorf("未设置提醒时间时 DueTime 第二个返回值应为 false")
	}

	task.SetDue(due)
	task.Reminded = true
	task.SetDueAt(0)
	if task.DueAt != nil || task.Reminded {
		t.Errorf("SetDueAt(0) 应等价于 ClearDue: %+v", task)
	}

	// Clone 深拷贝：修改副本的时间戳不应影响原任务。
	task.SetDue(due)
	clone := task.Clone()
	if clone.DueAt == task.DueAt {
		t.Errorf("Clone 不应共享 DueAt 指针")
	}
	clone.SetDueAt(999)
	if *task.DueAt != 1735242000000 {
		t.Errorf("修改克隆的 DueAt 影响了原任务: %d", *task.DueAt)
	}
	clone.Reminded = true
	if task.Reminded {
		t.Errorf("修改克隆的 Reminded 影响了原任务")
	}

	// 完成与撤回：完成时同时取消置顶，避免已完成归档残留置顶状态。
	doneAt := time.UnixMilli(1735242100000)
	task.Reminded = true
	task.Pinned = true
	task.MarkDone(doneAt)
	if task.Status != StatusDone || !task.IsDone() || task.CompletedAt == nil || *task.CompletedAt != 1735242100000 {
		t.Fatalf("MarkDone 后字段不符: %+v", task)
	}
	if task.Pinned {
		t.Errorf("MarkDone 后应取消置顶")
	}
	if err := task.Validate(); err != nil {
		t.Errorf("已完成任务应合法: %v", err)
	}
	doneClone := task.Clone()
	if doneClone.CompletedAt == task.CompletedAt {
		t.Errorf("Clone 不应共享 CompletedAt 指针")
	}
	*doneClone.CompletedAt = 1
	if *task.CompletedAt != 1735242100000 {
		t.Errorf("修改克隆的 CompletedAt 影响了原任务: %d", *task.CompletedAt)
	}

	task.Reopen()
	if task.Status != StatusTodo || task.IsDone() || task.CompletedAt != nil {
		t.Fatalf("Reopen 后字段不符: %+v", task)
	}
	if task.DueAt == nil {
		t.Errorf("Reopen 不应清除提醒时间")
	}
	if err := task.Validate(); err != nil {
		t.Errorf("撤回后的任务应合法: %v", err)
	}
}

func TestTaskTypeHelpers(t *testing.T) {
	if !TypeFeat.Valid() || !TypeBug.Valid() || !TypeOpt.Valid() {
		t.Errorf("三种合法需求类型应通过 Valid")
	}
	if TaskType("story").Valid() || TaskType("").Valid() || TaskType("all").Valid() {
		t.Errorf("非法需求类型不应通过 Valid")
	}
	if TypeFeat.Label() != "功能" || TypeBug.Label() != "Bug" || TypeOpt.Label() != "优化" {
		t.Errorf("需求类型展示名不符: %q %q %q", TypeFeat.Label(), TypeBug.Label(), TypeOpt.Label())
	}
	if TaskType("x").Label() != "x" {
		t.Errorf("未知类型 Label 应原样返回")
	}
	if !StatusTodo.Valid() || !StatusDone.Valid() || TaskStatus("doing").Valid() || TaskStatus("").Valid() {
		t.Errorf("任务状态 Valid 判断有误")
	}
	if !ThemeLight.Valid() || !ThemeDark.Valid() || Theme("blue").Valid() {
		t.Errorf("主题 Valid 判断有误")
	}
	if TypeAll != TaskType("all") || TypeAll.Valid() {
		t.Errorf("TypeAll 应仅为筛选哨兵且不是合法任务类型")
	}
}

func TestSettingsHelpers(t *testing.T) {
	if got := AllowedPageSizes(); !reflect.DeepEqual(got, []int{10, 20, 50}) {
		t.Errorf("AllowedPageSizes = %v", got)
	}
	if got := AllowedHoverDelays(); !reflect.DeepEqual(got, []int{100, 150, 250}) {
		t.Errorf("AllowedHoverDelays = %v", got)
	}
	if got := AllowedSnoozeMinutes(); !reflect.DeepEqual(got, []int{5, 10, 15, 30}) {
		t.Errorf("AllowedSnoozeMinutes = %v", got)
	}
	// 返回的切片应为新副本，外部修改不影响后续调用。
	opts := AllowedPageSizes()
	opts[0] = 999
	if AllowedPageSizes()[0] != 10 {
		t.Errorf("AllowedPageSizes 应返回独立副本")
	}

	cases := []struct {
		in   float64
		want float64
	}{
		{math.NaN(), DefaultDockXRatio},
		{-1, 0},
		{0, 0},
		{0.25, 0.25},
		{1, 1},
		{2, 1},
		{math.Inf(1), 1},
		{math.Inf(-1), 0},
	}
	for _, c := range cases {
		if got := ClampDockXRatio(c.in); got != c.want {
			t.Errorf("ClampDockXRatio(%v) = %v，期望 %v", c.in, got, c.want)
		}
	}

	if IconFluent != "04" || IconMascot != "05" {
		t.Errorf("应用图标常量不符: IconFluent=%q IconMascot=%q", IconFluent, IconMascot)
	}
	if DefaultSettings().AppIcon != IconMascot {
		t.Errorf("默认应用图标 = %q，期望 %q", DefaultSettings().AppIcon, IconMascot)
	}
	if !IconFluent.Valid() || !IconMascot.Valid() {
		t.Errorf("04 / 05 应为合法应用图标")
	}
	if AppIcon("03").Valid() || AppIcon("").Valid() || AppIcon("06").Valid() {
		t.Errorf("03 / 空值 / 06 不应为合法设置项应用图标")
	}

	if err := DefaultSettings().Validate(); err != nil {
		t.Errorf("默认设置应通过校验: %v", err)
	}
	for _, icon := range []AppIcon{IconFluent, IconMascot} {
		s := DefaultSettings()
		s.AppIcon = icon
		if err := s.Validate(); err != nil {
			t.Errorf("应用图标 %q 应通过校验: %v", icon, err)
		}
	}
}

func TestDataValidate(t *testing.T) {
	base := func() *Data {
		d := DefaultData()
		d.Tasks = []Task{NewTask("t_1", "合法任务", ProjectKogyokuBox, TypeFeat, time.UnixMilli(1000))}
		return d
	}
	if err := base().Validate(); err != nil {
		t.Fatalf("基准数据应合法: %v", err)
	}

	var nilData *Data
	if err := nilData.Validate(); err == nil {
		t.Errorf("nil 数据应校验失败")
	}

	// 边界合法值。
	ok := base()
	ok.Settings.DockXRatio = 0
	ok.Projects[0].Color = "#ABCDEF"
	if err := ok.Validate(); err != nil {
		t.Errorf("边界合法值应通过校验: %v", err)
	}
	ok.Settings.DockXRatio = 1
	if err := ok.Validate(); err != nil {
		t.Errorf("dock_x_ratio=1 应通过校验: %v", err)
	}

	cases := []struct {
		name    string
		mutate  func(d *Data)
		wantErr string
	}{
		{"schema 版本过高", func(d *Data) { d.SchemaVersion = 2 }, "schema_version"},
		{"schema 版本为零", func(d *Data) { d.SchemaVersion = 0 }, "schema_version"},
		{"主题无效", func(d *Data) { d.Settings.Theme = "blue" }, "settings.theme"},
		{"应用图标为空", func(d *Data) { d.Settings.AppIcon = "" }, "app_icon"},
		{"应用图标仅为托盘 03", func(d *Data) { d.Settings.AppIcon = "03" }, "app_icon"},
		{"应用图标未知", func(d *Data) { d.Settings.AppIcon = "06" }, "app_icon"},
		{"每页条数无效", func(d *Data) { d.Settings.PageSize = 8 }, "page_size"},
		{"悬停延迟无效", func(d *Data) { d.Settings.HoverDelayMs = 200 }, "hover_delay_ms"},
		{"贪睡时长无效", func(d *Data) { d.Settings.SnoozeMinutes = 7 }, "snooze_minutes"},
		{"位置比例过小", func(d *Data) { d.Settings.DockXRatio = -0.01 }, "dock_x_ratio"},
		{"位置比例过大", func(d *Data) { d.Settings.DockXRatio = 1.01 }, "dock_x_ratio"},
		{"位置比例为 NaN", func(d *Data) { d.Settings.DockXRatio = math.NaN() }, "dock_x_ratio"},
		{"位置比例为无穷", func(d *Data) { d.Settings.DockXRatio = math.Inf(1) }, "dock_x_ratio"},
		{"没有项目", func(d *Data) { d.Projects = nil }, "至少需要保留一个项目"},
		{"项目列表为空", func(d *Data) { d.Projects = []Project{} }, "至少需要保留一个项目"},
		{"项目 ID 为空", func(d *Data) { d.Projects[0].ID = "  " }, "项目 ID 不能为空"},
		{"项目名称为空", func(d *Data) { d.Projects[0].Name = "  " }, "名称不能为空"},
		{"项目颜色缺少井号", func(d *Data) { d.Projects[0].Color = "bd354b" }, "颜色格式无效"},
		{"项目颜色过短", func(d *Data) { d.Projects[0].Color = "#bd354" }, "颜色格式无效"},
		{"项目颜色含非法字符", func(d *Data) { d.Projects[0].Color = "#bd354g" }, "颜色格式无效"},
		{"项目 ID 重复", func(d *Data) { d.Projects[1].ID = d.Projects[0].ID }, "项目 ID 重复"},
		{"项目名称重复", func(d *Data) { d.Projects[1].Name = d.Projects[0].Name }, "项目名称重复"},
		{"任务 ID 为空", func(d *Data) { d.Tasks[0].ID = " " }, "任务 ID 不能为空"},
		{"任务标题为空", func(d *Data) { d.Tasks[0].Title = " \t " }, "标题不能为空"},
		{"任务项目 ID 为空", func(d *Data) { d.Tasks[0].ProjectID = "" }, "项目 ID 不能为空"},
		{"任务类型无效", func(d *Data) { d.Tasks[0].Type = "story" }, "类型无效"},
		{"任务状态无效", func(d *Data) { d.Tasks[0].Status = "doing" }, "状态无效"},
		{"任务创建时间为零", func(d *Data) { d.Tasks[0].CreatedAt = 0 }, "created_at"},
		{"任务创建时间为负", func(d *Data) { d.Tasks[0].CreatedAt = -1 }, "created_at"},
		{"任务提醒时间为零", func(d *Data) { d.Tasks[0].DueAt = int64Ptr(0) }, "due_at"},
		{"任务提醒时间为负", func(d *Data) { d.Tasks[0].DueAt = int64Ptr(-1) }, "due_at"},
		{"任务引用不存在的项目", func(d *Data) { d.Tasks[0].ProjectID = "ghost" }, "不存在的项目"},
		{"任务 ID 重复", func(d *Data) { d.Tasks = append(d.Tasks, d.Tasks[0]) }, "任务 ID 重复"},
		{"已完成缺少完成时间", func(d *Data) { d.Tasks[0].Status = StatusDone }, "completed_at"},
		{"已完成完成时间为零", func(d *Data) {
			d.Tasks[0].Status = StatusDone
			d.Tasks[0].CompletedAt = int64Ptr(0)
		}, "completed_at"},
		{"待办带有完成时间", func(d *Data) { d.Tasks[0].CompletedAt = int64Ptr(500) }, "completed_at"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := base()
			c.mutate(d)
			err := d.Validate()
			if err == nil {
				t.Fatalf("期望校验失败，但通过了")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("错误信息 %q 未包含期望片段 %q", err.Error(), c.wantErr)
			}
		})
	}
}

func TestDataCloneAndLookup(t *testing.T) {
	d := DefaultData()
	due := time.UnixMilli(1735242000000)
	doneAt := time.UnixMilli(1735242100000)
	todo := NewTask("t_1", "待办", ProjectKogyokuBox, TypeBug, time.UnixMilli(1735238400000))
	todo.SetDue(due)
	done := NewTask("t_2", "已完成", ProjectMisc, TypeOpt, time.UnixMilli(1735238400000))
	done.MarkDone(doneAt)
	d.Tasks = []Task{todo, done}

	cp := d.Clone()
	if !reflect.DeepEqual(cp, d) {
		t.Fatalf("Clone 结果应与原数据深度相等")
	}

	cp.Projects[0].Name = "改名"
	cp.Settings.PageSize = 50
	cp.Tasks[0].Title = "改标题"
	*cp.Tasks[0].DueAt = 1
	*cp.Tasks[1].CompletedAt = 2
	cp.Tasks = append(cp.Tasks, Task{ID: "t_3"})

	if d.Projects[0].Name != "小玉工具箱" || d.Settings.PageSize != 10 {
		t.Errorf("修改克隆影响了原数据的项目或设置")
	}
	if d.Tasks[0].Title != "待办" || *d.Tasks[0].DueAt != 1735242000000 {
		t.Errorf("修改克隆影响了原任务字段: %+v", d.Tasks[0])
	}
	if *d.Tasks[1].CompletedAt != 1735242100000 || len(d.Tasks) != 2 {
		t.Errorf("修改克隆影响了已完成任务或原切片长度")
	}

	var nilData *Data
	if nilData.Clone() != nil {
		t.Errorf("nil 数据的 Clone 应返回 nil")
	}

	// ProjectByID / ProjectName
	if p, ok := d.ProjectByID(ProjectKogyokuFolio); !ok || p.Name != "小玉云笈" || p.Color != "#2d6ab3" {
		t.Errorf("ProjectByID 查找失败: %+v, %v", p, ok)
	}
	if _, ok := d.ProjectByID("ghost"); ok {
		t.Errorf("不存在的项目不应找到")
	}
	if got := d.ProjectName(ProjectMisc); got != "日常杂项" {
		t.Errorf("ProjectName = %q", got)
	}
	if got := d.ProjectName("ghost"); got != "" {
		t.Errorf("不存在项目的 ProjectName 应为空，实际 %q", got)
	}
	if nilData.ProjectName(ProjectMisc) != "" {
		t.Errorf("nil 数据 ProjectName 应为空")
	}
	if _, ok := nilData.ProjectByID(ProjectMisc); ok {
		t.Errorf("nil 数据 ProjectByID 不应找到项目")
	}

	// TaskByID 返回指向切片元素的指针。
	got, ok := d.TaskByID("t_2")
	if !ok || got.ID != "t_2" {
		t.Fatalf("TaskByID 查找失败: %+v, %v", got, ok)
	}
	got.Note = "直接修改"
	if d.Tasks[1].Note != "直接修改" {
		t.Errorf("TaskByID 应返回指向原切片元素的指针")
	}
	if _, ok := d.TaskByID("ghost"); ok {
		t.Errorf("不存在的任务不应找到")
	}
	if _, ok := nilData.TaskByID("t_1"); ok {
		t.Errorf("nil 数据 TaskByID 不应找到任务")
	}

	// 再次确认修改原数据后 Clone 依然独立。
	cp2 := d.Clone()
	d.Tasks[1].Note = "原数据再改"
	if cp2.Tasks[1].Note != "直接修改" {
		t.Errorf("Clone 应保持独立快照")
	}
}

func TestNextTaskID(t *testing.T) {
	now := time.UnixMilli(1735238400000)
	d := DefaultData()
	if got := d.NextTaskID(now); got != "t_1735238400000" {
		t.Fatalf("NextTaskID 首次 = %q", got)
	}

	// 同一毫秒连续生成时应自动顺延，避免 ID 重复。
	d.Tasks = append(d.Tasks, NewTask("t_1735238400000", "一", ProjectMisc, TypeFeat, now))
	if got := d.NextTaskID(now); got != "t_1735238400001" {
		t.Fatalf("NextTaskID 冲突顺延 = %q，期望 t_1735238400001", got)
	}
	d.Tasks = append(d.Tasks, NewTask("t_1735238400001", "二", ProjectMisc, TypeFeat, now))
	if got := d.NextTaskID(now); got != "t_1735238400002" {
		t.Fatalf("NextTaskID 连续顺延 = %q，期望 t_1735238400002", got)
	}

	var nilData *Data
	if got := nilData.NextTaskID(now); got != "t_1735238400000" {
		t.Errorf("nil 数据 NextTaskID = %q", got)
	}
	// 非正时间戳应回退为正数毫秒，保证生成的 ID 可读且不冲突。
	if got := nilData.NextTaskID(time.UnixMilli(0)); got != "t_1" {
		t.Errorf("零时间戳 NextTaskID = %q，期望 t_1", got)
	}
	if got := nilData.NextTaskID(time.UnixMilli(-500)); got != "t_1" {
		t.Errorf("负时间戳 NextTaskID = %q，期望 t_1", got)
	}
}

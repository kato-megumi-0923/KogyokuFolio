package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"kogyokufolio/internal/model"
)

// newTestStore 在临时目录的嵌套子目录中创建 Store，用于同时验证自动建目录。
func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nested", "KogyokuFolio", "data.json")
	return New(path), path
}

// sampleData 构造一份覆盖全部设置字段、自定义项目、待办 / 已完成、有 / 无提醒时间的测试数据。
func sampleData() *model.Data {
	d := model.DefaultData()
	d.Settings = model.Settings{
		Theme:              model.ThemeDark,
		PageSize:           50,
		DockVisible:        false,
		DockOnClose:        false,
		DockXRatio:         0.25,
		HoverDelayMs:       250,
		Muted:              true,
		SnoozeMinutes:      30,
		AutoStart:          true,
		FullscreenSuppress: false,
		AppIcon:            model.IconFluent,
	}
	d.Projects = append(d.Projects, model.Project{ID: "custom", Name: "自定义项目", Color: "#8a5c12"})

	base := time.UnixMilli(1735238400000)

	t1 := model.NewTask("t_1735238400000", "修复体力胶囊 staminaDroplet 左侧缺少 r.X 偏移的问题", model.ProjectKogyokuBox, model.TypeBug, base)
	t1.Note = "internal/app/ui_stamina.go 第 554-556 行"
	t1.Pinned = true
	t1.SetDue(base.Add(time.Hour))

	t2 := model.NewTask("t_1735238400001", "调研全屏游戏检测", model.ProjectKogyokuFolio, model.TypeFeat, base.Add(time.Millisecond))
	t2.Reminded = true

	t3 := model.NewTask("t_1735238400002", "整理群公告 FAQ", "custom", model.TypeOpt, base.Add(2*time.Millisecond))
	t3.Note = "第一行\n第二行"

	t4 := model.NewTask("t_1735238400003", "完成设计文档定稿", model.ProjectKogyokuFolio, model.TypeFeat, base.Add(3*time.Millisecond))
	t4.Note = "已对齐视觉规范"
	t4.Reminded = true
	t4.MarkDone(base.Add(10 * time.Minute))

	d.Tasks = []model.Task{t1, t2, t3, t4}
	return d
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件 %s 失败: %v", path, err)
	}
	return raw
}

func assertNoTmp(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("临时文件 %s.tmp 不应残留（err=%v）", path, err)
	}
}

func TestNewAndPath(t *testing.T) {
	if got := New("a/b/../data.json").Path(); got != filepath.Clean("a/b/../data.json") {
		t.Errorf("New 应清理路径，实际 %q", got)
	}
	if got := New("").Path(); got != "" {
		t.Errorf("空路径应保持为空，实际 %q", got)
	}
}

func TestEmptyOrNilStore(t *testing.T) {
	s := New("")
	if _, err := s.Load(); err == nil {
		t.Errorf("空路径 Load 应失败")
	}
	if err := s.Save(sampleData()); err == nil {
		t.Errorf("空路径 Save 应失败")
	}

	var nilStore *Store
	if nilStore.Path() != "" {
		t.Errorf("nil Store 的 Path 应为空")
	}
	if _, err := nilStore.Load(); err == nil {
		t.Errorf("nil Store Load 应失败")
	}
	if err := nilStore.Save(sampleData()); err == nil {
		t.Errorf("nil Store Save 应失败")
	}
}

func TestLoadFirstRunCreatesDefaultDataFile(t *testing.T) {
	s, path := newTestStore(t)
	if s.Path() != path {
		t.Fatalf("Store.Path = %q，期望 %q", s.Path(), path)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("首次 Load 前数据文件不应存在: %v", err)
	}

	data, err := s.Load()
	if err != nil {
		t.Fatalf("首次 Load 失败: %v", err)
	}
	if !reflect.DeepEqual(data, model.DefaultData()) {
		t.Errorf("首次 Load 应返回默认数据，实际 %+v", data)
	}
	assertNoTmp(t, path)

	raw := mustReadFile(t, path)
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Errorf("默认数据文件应以换行结尾")
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("默认数据文件不是合法 JSON: %v", err)
	}
	if decoded["schema_version"] != float64(1) {
		t.Errorf("schema_version = %#v，期望 1", decoded["schema_version"])
	}
	settings, ok := decoded["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings 不是对象: %#v", decoded["settings"])
	}
	if settings["theme"] != "light" || settings["page_size"] != float64(10) ||
		settings["dock_x_ratio"] != 0.5 || settings["app_icon"] != string(model.IconMascot) {
		t.Errorf("默认设置关键字段不符: %#v", settings)
	}
	projects, ok := decoded["projects"].([]any)
	if !ok || len(projects) != 3 {
		t.Errorf("默认项目应为 3 个，实际 %#v", decoded["projects"])
	}
	tasks, ok := decoded["tasks"].([]any)
	if !ok || len(tasks) != 0 {
		t.Errorf("默认任务应为空数组，实际 %#v", decoded["tasks"])
	}

	// 再次 Load 应直接读取已有文件，不重写内容。
	again, err := s.Load()
	if err != nil {
		t.Fatalf("第二次 Load 失败: %v", err)
	}
	if !reflect.DeepEqual(again, data) {
		t.Errorf("第二次 Load 结果与首次不一致")
	}
	if raw2 := mustReadFile(t, path); !bytes.Equal(raw, raw2) {
		t.Errorf("第二次 Load 不应改写数据文件")
	}
	assertNoTmp(t, path)
}

func TestSaveLoadRoundTrip(t *testing.T) {
	s, path := newTestStore(t)
	original := sampleData()
	snapshot := original.Clone()
	if err := original.Validate(); err != nil {
		t.Fatalf("测试数据应通过校验: %v", err)
	}

	if err := s.Save(original); err != nil {
		t.Fatalf("Save 失败: %v", err)
	}
	assertNoTmp(t, path)
	if !reflect.DeepEqual(original, snapshot) {
		t.Errorf("Save 不应修改传入的数据")
	}

	raw := mustReadFile(t, path)
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Errorf("数据文件应以换行结尾")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("保存的文件不是合法 JSON: %v", err)
	}
	var rawSettings map[string]any
	if err := json.Unmarshal(root["settings"], &rawSettings); err != nil {
		t.Fatalf("解析 settings 失败: %v", err)
	}
	if rawSettings["theme"] != "dark" || rawSettings["page_size"] != float64(50) ||
		rawSettings["dock_visible"] != false || rawSettings["dock_on_close"] != false ||
		rawSettings["dock_x_ratio"] != 0.25 || rawSettings["hover_delay_ms"] != float64(250) ||
		rawSettings["muted"] != true || rawSettings["snooze_minutes"] != float64(30) ||
		rawSettings["auto_start"] != true || rawSettings["fullscreen_suppress"] != false ||
		rawSettings["app_icon"] != string(model.IconFluent) {
		t.Errorf("settings 序列化结果不符: %#v", rawSettings)
	}

	var tasks []map[string]any
	if err := json.Unmarshal(root["tasks"], &tasks); err != nil {
		t.Fatalf("解析 tasks 失败: %v", err)
	}
	if len(tasks) != 4 {
		t.Fatalf("任务数量 = %d，期望 4", len(tasks))
	}
	// 第 1 条：待办，有提醒时间。
	if v, ok := tasks[0]["due_at"].(float64); !ok || int64(v) != 1735242000000 {
		t.Errorf("tasks[0].due_at = %#v，期望 1735242000000", tasks[0]["due_at"])
	}
	if tasks[0]["pinned"] != true {
		t.Errorf("tasks[0].pinned = %#v，期望 true", tasks[0]["pinned"])
	}
	if v, exists := tasks[0]["completed_at"]; !exists || v != nil {
		t.Errorf("待办 tasks[0].completed_at 应显式为 null，实际 exists=%v value=%#v", exists, v)
	}
	// 第 2 条：待办，无提醒时间，due_at 与 completed_at 均显式为 null。
	if v, exists := tasks[1]["due_at"]; !exists || v != nil {
		t.Errorf("无提醒时间任务的 due_at 应显式为 null，实际 exists=%v value=%#v", exists, v)
	}
	if v, exists := tasks[1]["completed_at"]; !exists || v != nil {
		t.Errorf("待办 tasks[1].completed_at 应显式为 null，实际 exists=%v value=%#v", exists, v)
	}
	// 第 4 条：已完成，completed_at 为数字。
	if v, ok := tasks[3]["completed_at"].(float64); !ok || int64(v) != 1735239000000 {
		t.Errorf("tasks[3].completed_at = %#v，期望 1735239000000", tasks[3]["completed_at"])
	}
	if tasks[3]["status"] != "done" {
		t.Errorf("tasks[3].status = %#v，期望 done", tasks[3]["status"])
	}
	if tasks[0]["project_id"] != model.ProjectKogyokuBox || tasks[2]["project_id"] != "custom" {
		t.Errorf("project_id 序列化不符: %#v / %#v", tasks[0]["project_id"], tasks[2]["project_id"])
	}

	loaded, err := s.Load()
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}
	if !reflect.DeepEqual(loaded, snapshot) {
		t.Errorf("Load 结果与保存前不一致\n得到: %#v\n期望: %#v", loaded, snapshot)
	}

	// 覆盖写入应整体替换旧内容。
	loaded.Tasks[0].Title = "修改后的标题"
	loaded.Settings.PageSize = 10
	loaded.Settings.Theme = model.ThemeLight
	loaded.Settings.AppIcon = model.IconMascot
	if err := s.Save(loaded); err != nil {
		t.Fatalf("覆盖 Save 失败: %v", err)
	}
	reloaded, err := s.Load()
	if err != nil {
		t.Fatalf("覆盖后 Load 失败: %v", err)
	}
	if !reflect.DeepEqual(reloaded, loaded) {
		t.Errorf("覆盖写入后读取结果不一致")
	}
	assertNoTmp(t, path)
}

// validTaskJSON 构造一个引用项目 p 的合法任务 JSON。
func validTaskJSON(id, status, projectID, completedAt string) string {
	return `{"id":"` + id + `","title":"任务 ` + id + `","project_id":"` + projectID +
		`","type":"bug","note":"","status":"` + status + `","due_at":null,"reminded":false,"created_at":1000,"completed_at":` + completedAt + `}`
}

func TestLoadCorruptFileIsNotOverwritten(t *testing.T) {
	const singleProject = `[{"id":"p","name":"项目","color":"#bd354b"}]`
	withTasks := func(tasks string) string {
		return `{"schema_version":1,"settings":{"theme":"light","page_size":10,"dock_visible":true,"dock_on_close":true,"dock_x_ratio":0.5,"hover_delay_ms":150,"muted":false,"snooze_minutes":10,"auto_start":false,"fullscreen_suppress":true,"app_icon":"05"},"projects":` + singleProject + `,"tasks":` + tasks + `}`
	}

	cases := []struct {
		name    string
		content string
	}{
		{"空文件", ""},
		{"仅空白字符", " \r\n\t "},
		{"截断的 JSON", `{"schema_version": 1, "tasks": [`},
		{"顶层为 null", "null"},
		{"顶层为数组", "[]"},
		{"顶层为字符串", `"data"`},
		{"顶层为数字", "42"},
		{"尾部有多余内容", `{"schema_version":1,"projects":` + singleProject + `,"tasks":[]} trailing`},
		{"缺少 schema_version", `{"settings":{},"projects":` + singleProject + `,"tasks":[]}`},
		{"schema_version 为 null", `{"schema_version":null,"projects":` + singleProject + `,"tasks":[]}`},
		{"schema_version 类型错误", `{"schema_version":"1","projects":` + singleProject + `,"tasks":[]}`},
		{"schema_version 过高", `{"schema_version":2,"settings":{},"projects":[],"tasks":[]}`},
		{"schema_version 为零", `{"schema_version":0,"settings":{},"projects":[],"tasks":[]}`},
		{"settings 类型错误", `{"schema_version":1,"settings":[],"projects":` + singleProject + `,"tasks":[]}`},
		{"tasks 类型错误", `{"schema_version":1,"projects":` + singleProject + `,"tasks":"oops"}`},
		{"projects 为 null", `{"schema_version":1,"projects":null,"tasks":[]}`},
		{"projects 为空数组", `{"schema_version":1,"projects":[],"tasks":[]}`},
		{"项目颜色非法", `{"schema_version":1,"projects":[{"id":"p","name":"项目","color":"red"}],"tasks":[]}`},
		{"settings.page_size 非法", `{"schema_version":1,"settings":{"page_size":999},"projects":` + singleProject + `,"tasks":[]}`},
		{"settings.theme 非法", `{"schema_version":1,"settings":{"theme":"blue"},"projects":` + singleProject + `,"tasks":[]}`},
		{"settings.app_icon 为仅托盘 03", `{"schema_version":1,"settings":{"app_icon":"03"},"projects":` + singleProject + `,"tasks":[]}`},
		{"settings.app_icon 非法", `{"schema_version":1,"settings":{"app_icon":"06"},"projects":` + singleProject + `,"tasks":[]}`},
		{"settings.app_icon 为空", `{"schema_version":1,"settings":{"app_icon":""},"projects":` + singleProject + `,"tasks":[]}`},
		{"settings.hover_delay_ms 非法", `{"schema_version":1,"settings":{"hover_delay_ms":200},"projects":` + singleProject + `,"tasks":[]}`},
		{"settings.dock_x_ratio 越界", `{"schema_version":1,"settings":{"dock_x_ratio":1.5},"projects":` + singleProject + `,"tasks":[]}`},
		{"任务状态非法", withTasks(`[` + validTaskJSON("t1", "doing", "p", "null") + `]`)},
		{"任务类型非法", strings.Replace(withTasks(`[`+validTaskJSON("t1", "todo", "p", "null")+`]`), `"type":"bug"`, `"type":"story"`, 1)},
		{"任务引用不存在的项目", withTasks(`[` + validTaskJSON("t1", "todo", "ghost", "null") + `]`)},
		{"任务 ID 重复", withTasks(`[` + validTaskJSON("t1", "todo", "p", "null") + `,` + validTaskJSON("t1", "todo", "p", "null") + `]`)},
		{"已完成任务缺少 completed_at", withTasks(`[` + validTaskJSON("t1", "done", "p", "null") + `]`)},
		{"待办任务带有 completed_at", withTasks(`[` + validTaskJSON("t1", "todo", "p", "1735238400000") + `]`)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "data.json")
			original := []byte(c.content)
			if err := os.WriteFile(path, original, 0o644); err != nil {
				t.Fatalf("写入测试文件失败: %v", err)
			}

			data, err := New(path).Load()
			if err == nil {
				t.Fatalf("损坏 / 非法数据文件应返回错误，实际得到 %+v", data)
			}
			if data != nil {
				t.Errorf("出错时 Load 应返回 nil 数据，实际 %+v", data)
			}
			if after := mustReadFile(t, path); !bytes.Equal(after, original) {
				t.Errorf("损坏文件被改写：原 %q，现 %q", string(original), string(after))
			}
			assertNoTmp(t, path)
		})
	}
}

func TestLoadPartialFileFillsDefaultsWithoutRewriting(t *testing.T) {
	raw := `{"schema_version":1,"settings":{"theme":"dark"},"tasks":[` +
		`{"id":"t_1","title":"部分文件任务","project_id":"kogyokubox","type":"bug","note":"","status":"todo","due_at":null,"reminded":false,"created_at":1000,"completed_at":null}]}`
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}

	data, err := New(path).Load()
	if err != nil {
		t.Fatalf("缺少 settings 子字段 / projects 的合法文件应能读取: %v", err)
	}
	wantSettings := model.DefaultSettings()
	wantSettings.Theme = model.ThemeDark
	if data.Settings != wantSettings {
		t.Errorf("缺失设置应回落默认值: 得到 %+v，期望 %+v", data.Settings, wantSettings)
	}
	if data.Settings.AppIcon != model.IconMascot {
		t.Errorf("缺少 app_icon 的旧版设置应回落为 05: 得到 %q", data.Settings.AppIcon)
	}
	if !reflect.DeepEqual(data.Projects, model.DefaultProjects()) {
		t.Errorf("缺失 projects 应补齐默认项目: %+v", data.Projects)
	}
	if len(data.Tasks) != 1 || data.Tasks[0].ID != "t_1" || data.Tasks[0].Title != "部分文件任务" || data.Tasks[0].Pinned {
		t.Errorf("任务解析不符: %+v", data.Tasks)
	}
	if after := mustReadFile(t, path); string(after) != raw {
		t.Errorf("Load 不应改写合法文件")
	}
	assertNoTmp(t, path)
}

func TestLoadLegacySettingsWithoutAppIconDefaultsWithoutRewriting(t *testing.T) {
	raw := `{"schema_version":1,"settings":{"theme":"dark","page_size":50,"dock_visible":false,"dock_on_close":false,"dock_x_ratio":0.25,"hover_delay_ms":250,"muted":true,"snooze_minutes":30,"auto_start":true,"fullscreen_suppress":false},"projects":[{"id":"p","name":"项目","color":"#bd354b"}],"tasks":[]}`
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}
	s := New(path)

	data, err := s.Load()
	if err != nil {
		t.Fatalf("旧版缺少 app_icon 的配置应能读取: %v", err)
	}
	if data.Settings.AppIcon != model.IconMascot {
		t.Fatalf("旧版缺少 app_icon 应回落为 05，实际 %q", data.Settings.AppIcon)
	}
	if data.Settings.Theme != model.ThemeDark || data.Settings.PageSize != 50 || !data.Settings.Muted {
		t.Errorf("旧版已有设置不应被覆盖: %+v", data.Settings)
	}
	if after := mustReadFile(t, path); string(after) != raw {
		t.Errorf("仅 Load 不应回写旧版配置文件")
	}
	assertNoTmp(t, path)

	// 保存后应显式写入 app_icon，并可重新加载。
	data.Settings.AppIcon = model.IconFluent
	if err := s.Save(data); err != nil {
		t.Fatalf("保存旧版载入的数据失败: %v", err)
	}
	saved := string(mustReadFile(t, path))
	if !strings.Contains(saved, `"app_icon": "04"`) {
		t.Errorf("保存后的文件应包含 app_icon 04:\n%s", saved)
	}
	reloaded, err := s.Load()
	if err != nil {
		t.Fatalf("重新加载失败: %v", err)
	}
	if reloaded.Settings.AppIcon != model.IconFluent || !reflect.DeepEqual(reloaded, data) {
		t.Errorf("重新加载结果不符: 得到 %+v，期望 %+v", reloaded, data)
	}
}

func TestSaveInvalidDataKeepsExistingFile(t *testing.T) {
	s, path := newTestStore(t)
	if err := s.Save(sampleData()); err != nil {
		t.Fatalf("准备合法数据文件失败: %v", err)
	}
	before := mustReadFile(t, path)

	cases := []struct {
		name string
		data *model.Data
	}{
		{"nil 数据", nil},
		{"schema 版本不受支持", func() *model.Data { d := sampleData(); d.SchemaVersion = 2; return d }()},
		{"没有项目", func() *model.Data { d := sampleData(); d.Projects = nil; return d }()},
		{"设置非法", func() *model.Data { d := sampleData(); d.Settings.PageSize = 999; return d }()},
		{"应用图标为仅托盘 03", func() *model.Data { d := sampleData(); d.Settings.AppIcon = "03"; return d }()},
		{"任务状态非法", func() *model.Data { d := sampleData(); d.Tasks[0].Status = "bogus"; return d }()},
		{"任务引用不存在的项目", func() *model.Data { d := sampleData(); d.Tasks[0].ProjectID = "ghost"; return d }()},
		{"任务 ID 重复", func() *model.Data { d := sampleData(); d.Tasks[1].ID = d.Tasks[0].ID; return d }()},
		{"待办带完成时间", func() *model.Data {
			d := sampleData()
			v := int64(1735238500000)
			d.Tasks[0].CompletedAt = &v
			return d
		}()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := s.Save(c.data); err == nil {
				t.Fatalf("非法数据 Save 应失败")
			}
			if after := mustReadFile(t, path); !bytes.Equal(before, after) {
				t.Errorf("Save 失败后原数据文件被改写")
			}
			assertNoTmp(t, path)
		})
	}

	// 目标文件尚不存在时，非法数据也不应创建文件或目录。
	freshPath := filepath.Join(t.TempDir(), "fresh", "data.json")
	bad := sampleData()
	bad.Tasks[0].Type = "story"
	if err := New(freshPath).Save(bad); err == nil {
		t.Fatalf("非法数据 Save 应失败")
	}
	if _, err := os.Stat(freshPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("非法数据不应创建数据文件（err=%v）", err)
	}
	if _, err := os.Stat(filepath.Dir(freshPath)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("校验失败时不应提前创建目录（err=%v）", err)
	}
	assertNoTmp(t, freshPath)
}

func TestSaveNilTasksWritesEmptyArray(t *testing.T) {
	s, path := newTestStore(t)
	d := &model.Data{
		SchemaVersion: model.CurrentSchemaVersion,
		Settings:      model.DefaultSettings(),
		Projects:      model.DefaultProjects(),
		Tasks:         nil,
	}
	if err := s.Save(d); err != nil {
		t.Fatalf("任务切片为 nil 时应规范化为空数组保存: %v", err)
	}
	if d.Tasks != nil {
		t.Errorf("Save 不应修改传入数据的 Tasks")
	}
	raw := string(mustReadFile(t, path))
	if !strings.Contains(raw, `"tasks": []`) {
		t.Errorf("数据文件应包含 \"tasks\": []，实际:\n%s", raw)
	}
	if strings.Contains(raw, `"tasks": null`) {
		t.Errorf("数据文件不应写出 \"tasks\": null")
	}
	loaded, err := s.Load()
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}
	if loaded.Tasks == nil || len(loaded.Tasks) != 0 {
		t.Errorf("读取后的 Tasks 应为非 nil 空切片，实际 %#v", loaded.Tasks)
	}
	if !reflect.DeepEqual(loaded, model.DefaultData()) {
		t.Errorf("读取结果应等于默认数据，实际 %+v", loaded)
	}
}

func TestResolvePathPortablePreference(t *testing.T) {
	root := t.TempDir()
	exeDir := filepath.Join(root, "app")
	appDataDir := filepath.Join(root, "appdata", "KogyokuFolio")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	portable := filepath.Join(exeDir, "data.json")
	appDataFile := filepath.Join(appDataDir, "data.json")

	// 1. 两边都没有 data.json：使用 AppData 路径。
	if got := ResolvePath(exeDir, appDataDir); got != appDataFile {
		t.Errorf("无便携文件时应使用 AppData 路径，实际 %q", got)
	}

	// 2. 仅 AppData 有 data.json：仍使用 AppData 路径。
	if err := os.WriteFile(appDataFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolvePath(exeDir, appDataDir); got != appDataFile {
		t.Errorf("仅 AppData 文件存在时应使用 AppData 路径，实际 %q", got)
	}

	// 3. exe 同目录存在 data.json：便携优先。
	if err := os.WriteFile(portable, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolvePath(exeDir, appDataDir); got != portable {
		t.Errorf("便携文件存在时应优先使用 %q，实际 %q", portable, got)
	}

	// 4. exe 同目录的 data.json 是目录而非文件：回退 AppData。
	if err := os.Remove(portable); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(portable, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ResolvePath(exeDir, appDataDir); got != appDataFile {
		t.Errorf("便携路径是目录时应回退 AppData 路径，实际 %q", got)
	}
}

func TestPortableStoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	exeDir := filepath.Join(root, "便携版")
	appDataDir := filepath.Join(root, "AppData", "KogyokuFolio")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	portablePath := filepath.Join(exeDir, "data.json")
	if err := New(portablePath).Save(sampleData()); err != nil {
		t.Fatalf("写入便携数据文件失败: %v", err)
	}
	resolved := ResolvePath(exeDir, appDataDir)
	if resolved != portablePath {
		t.Fatalf("ResolvePath 应返回便携路径 %q，实际 %q", portablePath, resolved)
	}

	loaded, err := New(resolved).Load()
	if err != nil {
		t.Fatalf("通过便携路径 Load 失败: %v", err)
	}
	if !reflect.DeepEqual(loaded, sampleData()) {
		t.Errorf("便携数据读取结果与写入不一致")
	}
	if _, err := os.Stat(filepath.Join(appDataDir, "data.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("便携模式下不应在 AppData 创建数据文件（err=%v）", err)
	}
	assertNoTmp(t, portablePath)
}

func TestDefaultPathAndAppDataDir(t *testing.T) {
	dir, err := AppDataDir()
	if err != nil {
		t.Fatalf("AppDataDir 失败: %v", err)
	}
	if filepath.Base(dir) != "KogyokuFolio" {
		t.Errorf("AppDataDir 末级目录应为 KogyokuFolio，实际 %q", dir)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("定位测试可执行文件失败: %v", err)
	}
	want := ResolvePath(filepath.Dir(exe), dir)

	got, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath 失败: %v", err)
	}
	if got != want {
		t.Errorf("DefaultPath = %q，期望 %q", got, want)
	}
	if filepath.Base(got) != "data.json" {
		t.Errorf("默认数据文件名应为 data.json，实际 %q", got)
	}

	s, err := OpenDefault()
	if err != nil {
		t.Fatalf("OpenDefault 失败: %v", err)
	}
	if s.Path() != want {
		t.Errorf("OpenDefault 路径 = %q，期望 %q", s.Path(), want)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "深层", "目录", "demo.txt")

	if err := WriteFileAtomic(path, []byte("第一版\n")); err != nil {
		t.Fatalf("首次原子写入失败: %v", err)
	}
	if got := string(mustReadFile(t, path)); got != "第一版\n" {
		t.Errorf("首次写入内容 = %q", got)
	}
	assertNoTmp(t, path)

	if err := WriteFileAtomic(path, []byte("第二版\n")); err != nil {
		t.Fatalf("覆盖原子写入失败: %v", err)
	}
	if got := string(mustReadFile(t, path)); got != "第二版\n" {
		t.Errorf("覆盖写入内容 = %q", got)
	}
	assertNoTmp(t, path)

	if err := WriteFileAtomic("", []byte("x")); err == nil {
		t.Errorf("空路径应失败")
	}

	// 目标路径是目录：替换失败，临时文件被清理，目录保持不变。
	dirTarget := filepath.Join(root, "作为目录的目标")
	if err := os.MkdirAll(dirTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(dirTarget, []byte("x")); err == nil {
		t.Errorf("目标为目录时写入应失败")
	}
	assertNoTmp(t, dirTarget)
	if info, err := os.Stat(dirTarget); err != nil || !info.IsDir() {
		t.Errorf("失败后目标目录应保持完好: info=%v err=%v", info, err)
	}
}

func TestBackup(t *testing.T) {
	s, path := newTestStore(t)
	data := sampleData()
	if err := s.Save(data); err != nil {
		t.Fatalf("准备数据文件失败: %v", err)
	}
	before := mustReadFile(t, path)

	dst := filepath.Join(t.TempDir(), "导出", "kogyokufolio-backup.json")
	if err := s.Backup(dst, data); err != nil {
		t.Fatalf("Backup 失败: %v", err)
	}
	assertNoTmp(t, dst)
	if after := mustReadFile(t, path); !bytes.Equal(before, after) {
		t.Errorf("Backup 不应修改当前数据文件")
	}

	loaded, err := New(dst).Load()
	if err != nil {
		t.Fatalf("备份文件应可被 Load 读取: %v", err)
	}
	if !reflect.DeepEqual(loaded, data) {
		t.Errorf("备份内容与当前数据不一致")
	}

	// 非法数据备份失败时，已有备份文件与数据文件均保持不变。
	backupBefore := mustReadFile(t, dst)
	invalid := sampleData()
	invalid.Tasks[0].Status = "bogus"
	if err := s.Backup(dst, invalid); err == nil {
		t.Errorf("非法数据 Backup 应失败")
	}
	if !bytes.Equal(backupBefore, mustReadFile(t, dst)) {
		t.Errorf("Backup 失败不应改写已有备份文件")
	}
	if !bytes.Equal(before, mustReadFile(t, path)) {
		t.Errorf("Backup 失败不应改写当前数据文件")
	}
	assertNoTmp(t, dst)

	// 参数与同路径保护。
	if err := s.Backup(s.Path(), data); err == nil {
		t.Errorf("备份路径与数据文件相同时应失败")
	}
	if runtime.GOOS == "windows" {
		if err := s.Backup(strings.ToUpper(s.Path()), data); err == nil {
			t.Errorf("Windows 下与数据文件仅大小写不同的备份路径也应失败")
		}
	}
	if err := s.Backup("  ", data); err == nil {
		t.Errorf("空白备份路径应失败")
	}
	if err := s.Backup(filepath.Join(t.TempDir(), "x.json"), nil); err == nil {
		t.Errorf("nil 数据 Backup 应失败")
	}
}

func TestConcurrentLoadAndSave(t *testing.T) {
	s, path := newTestStore(t)
	want := sampleData()
	if err := s.Save(want); err != nil {
		t.Fatalf("准备数据文件失败: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 8; i++ {
				loaded, err := s.Load()
				if err != nil {
					t.Errorf("并发 Load 失败: %v", err)
					return
				}
				if !reflect.DeepEqual(loaded, want) {
					t.Errorf("并发 Load 读到了不完整数据")
					return
				}
				if err := s.Save(sampleData()); err != nil {
					t.Errorf("并发 Save 失败: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	loaded, err := s.Load()
	if err != nil {
		t.Fatalf("并发结束后 Load 失败: %v", err)
	}
	if !reflect.DeepEqual(loaded, want) {
		t.Errorf("并发结束后数据不一致")
	}
	assertNoTmp(t, path)
}

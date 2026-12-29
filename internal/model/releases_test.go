package model

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func releaseTestData() *Data {
	d := DefaultData()
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	mk := func(id, version string, typ TaskType, status TaskStatus, note, relNote string) Task {
		t := NewTask(id, "标题 "+id, ProjectKogyokuFolio, typ, base)
		t.Version = version
		t.Note = note
		t.ReleaseNote = relNote
		if status == StatusDone {
			t.MarkDone(base.Add(time.Hour))
		}
		d.Tasks = append(d.Tasks, t)
		return t
	}
	mk("t1", "v1.2.0", TypeFeat, StatusDone, "私有备注：内部 token", "  支持 **版本管理**\n与归档  ")
	mk("t2", "v1.2.0", TypeBug, StatusTodo, "私有备注 bug", "")
	mk("t3", "v1.2.0", TypeBug, StatusDone, "", "")
	mk("t4", "v1.2.0", TypeOpt, StatusDone, "机密", "优化\t移动端   体验")
	mk("t5", " v1.9.0 ", TypeFeat, StatusTodo, "", "")
	mk("t6", "", TypeFeat, StatusDone, "", "")
	mk("t7", "v1.10.0", TypeFeat, StatusDone, "", "")
	other := NewTask("o1", "别的项目", ProjectMisc, TypeFeat, base)
	other.Version = "v9.9.9"
	d.Tasks = append(d.Tasks, other)
	d.Releases = append(d.Releases,
		Release{ProjectID: ProjectKogyokuFolio, Version: "v2.0.0", PublishedAt: 0},
		Release{ProjectID: ProjectKogyokuFolio, Version: "v1.10.0", PublishedAt: 0},
		Release{ProjectID: ProjectMisc, Version: "v8.0.0", PublishedAt: 0},
	)
	return d
}

func TestVersionsFor(t *testing.T) {
	d := releaseTestData()
	got := d.VersionsFor(ProjectKogyokuFolio)
	want := []string{"v2.0.0", "v1.10.0", "v1.9.0", "v1.2.0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("VersionsFor = %v, want %v", got, want)
	}
	for _, v := range got {
		if strings.TrimSpace(v) == "" {
			t.Fatal("VersionsFor 不应包含未排期")
		}
	}
	if got := d.VersionsFor(ProjectMisc); !reflect.DeepEqual(got, []string{"v9.9.9", "v8.0.0"}) {
		t.Fatalf("misc VersionsFor = %v", got)
	}
	if got := d.VersionsFor(ProjectKogyokuBox); len(got) != 0 {
		t.Fatalf("空项目 VersionsFor = %v", got)
	}
	var nilData *Data
	if got := nilData.VersionsFor(ProjectKogyokuFolio); len(got) != 0 {
		t.Fatalf("nil Data VersionsFor = %v", got)
	}
	if got := d.VersionsFor(""); len(got) != 0 {
		t.Fatalf("空项目 ID VersionsFor = %v", got)
	}
}

func TestVersionsForDedupTrim(t *testing.T) {
	d := DefaultData()
	d.Releases = append(d.Releases, Release{ProjectID: ProjectMisc, Version: " v1.0.0 "})
	d.Tasks = append(d.Tasks,
		Task{ID: "a", Title: "a", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "v1.0.0"},
		Task{ID: "b", Title: "b", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "  "},
	)
	if got := d.VersionsFor(ProjectMisc); !reflect.DeepEqual(got, []string{"v1.0.0"}) {
		t.Fatalf("去重/裁剪失败: %v", got)
	}
}

func TestCompareVersionsAndBump(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.10.0", "v1.9.0", 1},
		{"v1.2.0", "1.2.0", 0},
		{"V2.0", "v1.99.99", 1},
		{"v1.0.0-beta.1", "v1.0.0", -1},
		{"v1.0.0-beta.2", "v1.0.0-beta.10", -1},
		{"v1.0.0+build.5", "v1.0.0", 0},
		{"2026.12.27", "2026.12.8", 1},
		{"v1.2.0", "v1.2.0-rc.1", 1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q,%q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		if got := CompareVersions(tc.b, tc.a); got != -tc.want {
			t.Errorf("CompareVersions(%q,%q) 反对称性失败: %d", tc.b, tc.a, got)
		}
	}
	bumps := map[string]string{
		"v1.2.0":        "v1.2.1",
		"v1.2.9":        "v1.2.10",
		"1.2":           "1.3",
		"v1.2.0-beta.1": "v1.2.0-beta.2",
		"v9":            "v10",
		"v1.0.09":       "v1.0.10",
		"版本":            "版本.1",
		"":              "v1.0.0",
	}
	for in, want := range bumps {
		if got := BumpVersion(in); got != want {
			t.Errorf("BumpVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNextVersion(t *testing.T) {
	versions := []string{"v2.0.0", "v1.3.0", "v1.2.0"}
	if got := NextVersion(versions, "v1.2.0"); got != "v1.3.0" {
		t.Fatalf("NextVersion = %q", got)
	}
	if got := NextVersion(versions, "v2.0.0"); got != "v2.0.1" {
		t.Fatalf("NextVersion 递增 = %q", got)
	}
	if got := NextVersion(nil, ""); got != "v1.0.0" {
		t.Fatalf("NextVersion 空 = %q", got)
	}
}

func TestNextVersionForSkipsPublished(t *testing.T) {
	d := DefaultData()
	d.Tasks = append(d.Tasks,
		Task{ID: "a", Title: "a", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "v1.0.0"},
		Task{ID: "b", Title: "b", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "v1.1.0"},
		Task{ID: "c", Title: "c", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "v1.2.0"},
	)
	d.Releases = append(d.Releases,
		Release{ProjectID: ProjectMisc, Version: "v1.1.0", PublishedAt: 123},
		Release{ProjectID: ProjectMisc, Version: "v1.0.1", PublishedAt: 100},
	)
	if got := d.NextVersionFor(ProjectMisc, "v1.0.0"); got != "v1.2.0" {
		t.Fatalf("应跳过已发布的 v1.1.0，实际 %q", got)
	}
	// 已是最高版本时自动递增。
	if got := d.NextVersionFor(ProjectMisc, "v1.2.0"); got != "v1.2.1" {
		t.Fatalf("最高版本递增 = %q", got)
	}
	d2 := DefaultData()
	d2.Tasks = append(d2.Tasks, Task{ID: "a", Title: "a", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "v1.0.0"})
	d2.Releases = append(d2.Releases, Release{ProjectID: ProjectMisc, Version: "v1.0.1", PublishedAt: 100})
	if got := d2.NextVersionFor(ProjectMisc, "v1.0.0"); got != "v1.0.2" {
		t.Fatalf("应跳过已发布补丁版本，实际 %q", got)
	}
	if got := d.NextVersionFor(ProjectMisc, ""); got != "v1.0.0" {
		t.Fatalf("空当前版本 = %q", got)
	}
}

func TestCarryUsesExistingVersionSpelling(t *testing.T) {
	d := DefaultData()
	task := NewTask("x", "后续改动", ProjectMisc, TypeFeat, time.Now())
	task.Version = "v1.0.0"
	d.Tasks = append(d.Tasks, task)
	d.Releases = []Release{{ProjectID: ProjectMisc, Version: "1.0.1", PublishedAt: 1}}
	if got := d.NextVersionFor(ProjectMisc, task.Version); got != "v1.0.2" {
		t.Fatal(got)
	}
	if _, err := d.PublishRelease(ProjectMisc, task.Version, "v1.0.1", time.Now()); err == nil {
		t.Fatal("不能通过前缀差异顺延到已发布版本")
	}
	d.RegisterVersion(ProjectMisc, "v1.0.2")
	result, err := d.PublishRelease(ProjectMisc, task.Version, "1.0.2", time.Now())
	if err != nil || result.CreatedCarryTo || result.CarryTo != "v1.0.2" || d.Tasks[0].Version != "v1.0.2" {
		t.Fatal(result, err, d.Tasks)
	}
}

func TestRegisterVersionAndQueries(t *testing.T) {
	d := DefaultData()
	if !d.RegisterVersion(ProjectMisc, " v1.0.0 ") {
		t.Fatal("首次登记应成功")
	}
	if d.RegisterVersion(ProjectMisc, "v1.0.0") {
		t.Fatal("重复登记不应成功")
	}
	if d.RegisterVersion(ProjectMisc, "  ") || d.RegisterVersion("missing", "v1.0.0") {
		t.Fatal("非法登记不应成功")
	}
	rel, ok := d.ReleaseFor(ProjectMisc, "v1.0.0")
	if !ok || rel.PublishedAt != 0 || rel.Version != "v1.0.0" {
		t.Fatalf("ReleaseFor = %+v, %v", rel, ok)
	}
}

func TestVersionTasksAndProgress(t *testing.T) {
	d := releaseTestData()
	done, total := d.VersionProgress(ProjectKogyokuFolio, "v1.2.0")
	if done != 3 || total != 4 {
		t.Fatalf("v1.2.0 progress = %d/%d, want 3/4", done, total)
	}
	if tasks := d.VersionTasks(ProjectKogyokuFolio, "v1.2.0"); len(tasks) != 4 || tasks[0].ID != "t1" {
		t.Fatalf("VersionTasks = %+v", tasks)
	}
	// 返回的是副本，修改不应影响原数据。
	tasks := d.VersionTasks(ProjectKogyokuFolio, "v1.2.0")
	tasks[0].Title = "改副本"
	if d.Tasks[0].Title == "改副本" {
		t.Fatal("VersionTasks 应返回副本")
	}
	// 未排期：version 为空只匹配空版本任务。
	if tasks := d.VersionTasks(ProjectKogyokuFolio, ""); len(tasks) != 1 || tasks[0].ID != "t6" {
		t.Fatalf("未排期任务 = %+v", tasks)
	}
	if done, total := d.VersionProgress(ProjectKogyokuFolio, ""); done != 1 || total != 1 {
		t.Fatalf("未排期进度 = %d/%d", done, total)
	}
}

func TestPublishReleaseArchivesAndCarries(t *testing.T) {
	d := releaseTestData()
	at := time.Date(2026, 12, 27, 9, 30, 0, 0, time.UTC)
	res, err := d.PublishRelease(ProjectKogyokuFolio, "v1.2.0", "v1.2.1", at)
	if err != nil {
		t.Fatalf("PublishRelease: %v", err)
	}
	if res.Version != "v1.2.0" || res.PublishedAt != at.UnixMilli() || res.Completed != 3 || res.Carried != 1 || res.CarryTo != "v1.2.1" || !res.CreatedCarryTo {
		t.Fatalf("PublishResult = %+v", res)
	}
	rel, ok := d.ReleaseFor(ProjectKogyokuFolio, "v1.2.0")
	if !ok || rel.PublishedAt != at.UnixMilli() {
		t.Fatalf("已发布记录 = %+v, %v", rel, ok)
	}
	target, ok := d.ReleaseFor(ProjectKogyokuFolio, "v1.2.1")
	if !ok || target.PublishedAt != 0 {
		t.Fatalf("顺延目标登记 = %+v, %v", target, ok)
	}
	task, _ := d.TaskByID("t2")
	if task.Version != "v1.2.1" || task.Status != StatusTodo {
		t.Fatalf("未完成任务应顺延: %+v", task)
	}
	for _, id := range []string{"t1", "t3", "t4"} {
		got, _ := d.TaskByID(id)
		if got.Version != "v1.2.0" || got.Status != StatusDone {
			t.Fatalf("已完成任务应保留在发布版本: %+v", got)
		}
	}
	// 已发布版本不能重复归档。
	if _, err := d.PublishRelease(ProjectKogyokuFolio, "v1.2.0", "", at); err == nil {
		t.Fatal("重复发布应报错")
	}
	// 顺延到已有未发布版本不重复登记。
	d.Releases = append(d.Releases, Release{ProjectID: ProjectKogyokuFolio, Version: "v2.0.0"})
	res2, err := d.PublishRelease(ProjectKogyokuFolio, "v2.0.0", "", at)
	if err != nil || res2.Completed != 0 || res2.Carried != 0 || res2.CreatedCarryTo {
		t.Fatalf("空版本发布: %+v, %v", res2, err)
	}
	// 注意：v2.0.0 原本就在 d.Releases 中登记过（releaseTestData），此处应为更新而不是重复。
	count := 0
	for _, r := range d.Releases {
		if r.ProjectID == ProjectKogyokuFolio && r.Version == "v2.0.0" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("v2.0.0 记录数 = %d, want 1", count)
	}
}

func TestPublishReleaseWithoutUnfinished(t *testing.T) {
	d := DefaultData()
	task := NewTask("a", "完成的需求", ProjectMisc, TypeFeat, time.Now())
	task.Version = "v1.0.0"
	task.MarkDone(time.Now())
	d.Tasks = append(d.Tasks, task)
	at := time.UnixMilli(1700000000000)
	res, err := d.PublishRelease(ProjectMisc, "v1.0.0", "ignored", at)
	if err != nil || res.Carried != 0 || res.CarryTo != "" || res.Completed != 1 || res.CreatedCarryTo {
		t.Fatalf("PublishResult = %+v, %v", res, err)
	}
	if len(d.Releases) != 1 || d.Releases[0].PublishedAt != at.UnixMilli() {
		t.Fatalf("Releases = %+v", d.Releases)
	}
	if _, ok := d.ReleaseFor(ProjectMisc, "ignored"); ok {
		t.Fatal("没有未完成需求时不应登记顺延版本")
	}
}

func TestPublishReleaseErrorsAreAtomic(t *testing.T) {
	at := time.UnixMilli(1700000000000)
	cases := []struct {
		name   string
		mutate func(*Data)
		call   func(*Data) (PublishResult, error)
	}{
		{"nil", func(*Data) {}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "v1.0.0", "", at) }},
		{"项目不存在", func(*Data) {}, func(d *Data) (PublishResult, error) { return d.PublishRelease("nope", "v1.0.0", "", at) }},
		{"空版本", func(*Data) {}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "  ", "", at) }},
		{"缺少顺延目标", func(*Data) {}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "v1.0.0", "", at) }},
		{"顺延到当前版本", func(*Data) {}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "v1.0.0", "v1.0.0", at) }},
		{"顺延到更低版本", func(*Data) {}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "v1.0.0", "v0.9.0", at) }},
		{"顺延到已发布版本", func(d *Data) {
			d.Releases = append(d.Releases, Release{ProjectID: ProjectMisc, Version: "v1.1.0", PublishedAt: 99})
		}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "v1.0.0", "v1.1.0", at) }},
		{"已发布版本", func(d *Data) {
			d.Releases = append(d.Releases, Release{ProjectID: ProjectMisc, Version: "v1.0.0", PublishedAt: 99})
		}, func(d *Data) (PublishResult, error) { return d.PublishRelease(ProjectMisc, "v1.0.0", "", at) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := DefaultData()
			todo := NewTask("todo", "未完成", ProjectMisc, TypeFeat, time.Now())
			todo.Version = "v1.0.0"
			done := NewTask("done", "已完成", ProjectMisc, TypeFeat, time.Now())
			done.Version = "v1.0.0"
			done.MarkDone(time.Now())
			d.Tasks = append(d.Tasks, todo, done)
			tc.mutate(d)
			before := d.Clone()
			var err error
			if tc.name == "nil" {
				var nilData *Data
				_, err = nilData.PublishRelease(ProjectMisc, "v1.0.0", "", at)
			} else {
				_, err = tc.call(d)
			}
			if err == nil {
				t.Fatal("期望报错")
			}
			if !reflect.DeepEqual(d.Tasks, before.Tasks) || !reflect.DeepEqual(d.Releases, before.Releases) {
				t.Fatalf("失败时不应修改数据:\n got tasks=%+v releases=%+v\nwant tasks=%+v releases=%+v", d.Tasks, d.Releases, before.Tasks, before.Releases)
			}
		})
	}
}

func TestCarryOverUnfinished(t *testing.T) {
	d := releaseTestData()
	beforeDone, _ := d.TaskByID("t1")
	n, err := d.CarryOverUnfinished(ProjectKogyokuFolio, "v1.2.0", "v1.3.0")
	if err != nil || n != 1 {
		t.Fatalf("CarryOverUnfinished = %d, %v", n, err)
	}
	todo, _ := d.TaskByID("t2")
	if todo.Version != "v1.3.0" {
		t.Fatalf("未完成需求未顺延: %+v", todo)
	}
	done, _ := d.TaskByID("t1")
	if done.Version != beforeDone.Version || done.Status != StatusDone {
		t.Fatalf("已完成需求不应移动: %+v", done)
	}
	if rel, ok := d.ReleaseFor(ProjectKogyokuFolio, "v1.3.0"); !ok || rel.PublishedAt != 0 {
		t.Fatalf("目标版本未登记: %+v %v", rel, ok)
	}
	if _, err := d.CarryOverUnfinished(ProjectKogyokuFolio, "v1.2.0", "v1.3.0"); err != nil {
		t.Fatalf("再次调用无未完成需求应无错: %v", err)
	}
	for _, bad := range [][3]string{
		{"missing", "v1.2.0", "v1.3.0"},
		{ProjectMisc, "v1.0.0", ""},
		{ProjectMisc, "v1.0.0", "v1.0.0"},
		{ProjectMisc, "v1.0.0", "v0.5.0"},
	} {
		if _, err := d.CarryOverUnfinished(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("CarryOverUnfinished(%v) 应报错", bad)
		}
	}
	d.Releases = append(d.Releases, Release{ProjectID: ProjectMisc, Version: "v2.0.0", PublishedAt: 5})
	d.Tasks = append(d.Tasks, Task{ID: "m", Title: "m", ProjectID: ProjectMisc, Type: TypeFeat, Status: StatusTodo, CreatedAt: 1, Version: "v1.0.0"})
	if _, err := d.CarryOverUnfinished(ProjectMisc, "v1.0.0", "v2.0.0"); err == nil {
		t.Fatal("不能顺延到已发布版本")
	}
}

func TestReleaseNotesOnlyCompletedAndUseReleaseNote(t *testing.T) {
	d := releaseTestData()
	sections := d.ReleaseSections(ProjectKogyokuFolio, "v1.2.0")
	if len(sections) != 3 {
		t.Fatalf("分组数 = %d: %+v", len(sections), sections)
	}
	order := []TaskType{TypeFeat, TypeBug, TypeOpt}
	labels := []string{"新功能", "Bug 修复", "体验优化"}
	for i, sec := range sections {
		if sec.Type != order[i] || sec.Label != labels[i] {
			t.Fatalf("分组顺序错误 [%d] = %+v", i, sec)
		}
	}
	if len(sections[0].Entries) != 1 || sections[0].Entries[0].Text != "支持 **版本管理** 与归档" || !sections[0].Entries[0].Custom {
		t.Fatalf("自定义文案错误: %+v", sections[0].Entries)
	}
	if len(sections[1].Entries) != 1 || sections[1].Entries[0].TaskID != "t3" || sections[1].Entries[0].Text != "标题 t3" || sections[1].Entries[0].Custom {
		t.Fatalf("Bug 分组错误（未完成 t2 不应进入）: %+v", sections[1].Entries)
	}
	if sections[2].Entries[0].Text != "优化 移动端 体验" {
		t.Fatalf("体验优化文案 = %q", sections[2].Entries[0].Text)
	}

	md := d.GitHubMarkdown(ProjectKogyokuFolio, "v1.2.0")
	wantMD := "## 小玉云笈 v1.2.0\n\n### 新功能\n- 支持 **版本管理** 与归档\n\n### Bug 修复\n- 标题 t3\n\n### 体验优化\n- 优化 移动端 体验"
	if md != wantMD {
		t.Fatalf("GitHubMarkdown:\n%s\nwant:\n%s", md, wantMD)
	}
	qq := d.QQAnnouncement(ProjectKogyokuFolio, "v1.2.0")
	wantQQ := "【小玉云笈 v1.2.0 更新】\n新功能：支持 **版本管理** 与归档\nBug 修复：标题 t3\n体验优化：优化 移动端 体验"
	if qq != wantQQ {
		t.Fatalf("QQAnnouncement:\n%s\nwant:\n%s", qq, wantQQ)
	}
	for _, out := range []string{md, qq} {
		for _, secret := range []string{"私有备注", "内部 token", "机密", "标题 t2", "标题 t6", "标题 t7"} {
			if strings.Contains(out, secret) {
				t.Errorf("公告泄露了 %q:\n%s", secret, out)
			}
		}
	}
	// 无已完成需求 / 未排期 / 不存在版本时返回空字符串。
	if got := d.GitHubMarkdown(ProjectKogyokuFolio, "v1.9.0"); got != "" {
		t.Fatalf("仅未完成版本公告应为空: %q", got)
	}
	if got := d.QQAnnouncement(ProjectKogyokuFolio, ""); got != "" {
		t.Fatalf("未排期不应生成公告: %q", got)
	}
	if got := d.GitHubMarkdown(ProjectKogyokuFolio, "v404"); got != "" {
		t.Fatalf("不存在版本公告应为空: %q", got)
	}
	var nilData *Data
	if nilData.GitHubMarkdown(ProjectMisc, "v1.0.0") != "" || len(nilData.ReleaseSections(ProjectMisc, "v1.0.0")) != 0 {
		t.Fatal("nil Data 应安全返回空")
	}
}

func TestReleaseNotesUnknownTypeAndFallbackName(t *testing.T) {
	d := &Data{Tasks: []Task{
		{ID: "u", Title: "自定义类型", ProjectID: "ghost", Type: TaskType("misc"), Status: StatusDone, CreatedAt: 1, Version: "v0.1"},
	}}
	md := d.GitHubMarkdown("ghost", "v0.1")
	if !strings.Contains(md, "## ghost v0.1") || !strings.Contains(md, "自定义类型") {
		t.Fatalf("未知项目/类型公告 = %q", md)
	}
}

func TestNormalizeProjectPath(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"   ":                 "",
		`  "D:\Code\Folio"  `: `D:\Code\Folio`,
		`'D:\Code\Folio\'`:    `D:\Code\Folio`,
		`D:\Code\Folio\`:      `D:\Code\Folio`,
		`D:\Code\\Folio`:      `D:\Code\Folio`,
		`""`:                  "",
	}
	for in, want := range cases {
		if got := NormalizeProjectPath(in); got != want {
			t.Errorf("NormalizeProjectPath(%q) = %q, want %q", in, got, want)
		}
	}
}

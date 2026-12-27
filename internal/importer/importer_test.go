package importer

import (
	"testing"
	"time"

	"kogyokufolio/internal/model"
)

func TestParseMarkdownChecklist(t *testing.T) {
	items, err := Parse("todo.md", []byte("# 清单\n- [ ] 新功能\n- [x] 已完成\n• 普通条目\n"), Options{DefaultProjectID: model.ProjectMisc})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Status != model.StatusTodo || items[1].Status != model.StatusDone || items[2].Title != "普通条目" {
		t.Fatalf("解析结果不符合预期：%+v", items)
	}
}

func TestParseCSVHeaderAndDue(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	items, err := Parse("items.csv", []byte("标题,项目,类型,提醒时间,备注,状态\n修复入口,小玉工具箱,Bug,2026-12-27 10:30,回归测试,待办\n"), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Type != model.TypeBug || items[0].ProjectID != model.ProjectKogyokuBox || items[0].DueAt == nil || items[0].Note != "回归测试" {
		t.Fatalf("解析结果不符合预期：%+v", items)
	}
}

func TestParseTextSkipsComments(t *testing.T) {
	items, err := Parse("notes.txt", []byte("# 标题\n第一条\n\n第二条\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Title != "第一条" {
		t.Fatalf("解析结果不符合预期：%+v", items)
	}
}

func TestParseMarkdownTableAndExcelSerial(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	items, err := Parse("items.csv", []byte("标题,项目,提醒时间\n表格导入,小玉云笈,2026-12-27 12:00\n"), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ProjectID != model.ProjectKogyokuFolio {
		t.Fatalf("项目名未映射：%+v", items)
	}

	items, err = Parse("items.md", []byte("| 标题 | 项目 | 类型 | 备注 | 状态 |\n| --- | --- | --- | --- | --- |\n| 表格需求 | 小玉云笈 | 优化 | 备注内容 | 已完成 |\n"), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ProjectID != model.ProjectKogyokuFolio || items[0].Type != model.TypeOpt || items[0].Status != model.StatusDone || items[0].Note != "备注内容" {
		t.Fatalf("Markdown 表格映射异常：%+v", items)
	}
}

func TestParseRejectsUnsupportedExtension(t *testing.T) {
	if _, err := Parse("items.pdf", []byte("任意内容"), Options{}); err == nil {
		t.Fatal("期望不支持格式错误")
	}
	if _, err := Parse("items.xls", []byte("任意内容"), Options{}); err == nil {
		t.Fatal("期望 .xls 返回不支持格式错误")
	}
}

func TestParseCSVWithoutHeaderUsesFirstColumn(t *testing.T) {
	items, err := Parse("items.csv", []byte("直接作为标题,忽略列\n"), Options{DefaultProjectID: model.ProjectMisc})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "直接作为标题" || items[0].ProjectID != model.ProjectMisc {
		t.Fatalf("无表头 CSV 解析异常：%+v", items)
	}
}

func TestParseRejectsNonUTF8(t *testing.T) {
	if _, err := Parse("items.txt", []byte{0xff, 0xfe}, Options{}); err == nil {
		t.Fatal("期望返回非 UTF-8 编码错误")
	}
}

func TestToTasksGeneratesUniqueIDsWithoutMutatingInput(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	items := []Item{
		{Title: "第一条", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
		{Title: "第二条", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeBug, Status: model.StatusDone},
	}
	tasks := ToTasks(items, data, now)
	if len(tasks) != 2 || tasks[0].ID == tasks[1].ID || len(data.Tasks) != 0 {
		t.Fatalf("任务转换或输入保护异常：tasks=%+v input=%+v", tasks, data.Tasks)
	}
	if tasks[1].Status != model.StatusDone || tasks[1].CompletedAt == nil {
		t.Fatalf("已完成状态未正确转换：%+v", tasks[1])
	}
}

func TestApplySkipsDuplicatesAndDoesNotMutateInput(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := model.DefaultData()
	data.Tasks = append(data.Tasks, model.NewTask("existing", "已有需求", model.ProjectKogyokuFolio, model.TypeFeat, now))
	result, added, err := Apply(data, []Item{
		{Title: " 已有需求 ", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
		{Title: "新需求", ProjectID: model.ProjectKogyokuFolio, Type: model.TypeFeat, Status: model.StatusTodo},
	}, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if added != 1 || len(result.Tasks) != 2 || len(data.Tasks) != 1 {
		t.Fatalf("导入合并异常：added=%d result=%d input=%d", added, len(result.Tasks), len(data.Tasks))
	}
}

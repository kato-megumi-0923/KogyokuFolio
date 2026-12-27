package importer

import (
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"kogyokufolio/internal/model"
)

func TestWorkbookSeparatesChecklistFromEvaluation(t *testing.T) {
	raw := buildTestXLSX(t, func(f *excelize.File) {
		if err := f.SetSheetName("Sheet1", "总览"); err != nil {
			t.Fatal(err)
		}
		setSheetRows(t, f, "总览", [][]any{{"说明"}, {"状态", "数量"}, {"四、使用说明"}})
		for _, name := range []string{"需求收集评估", "需求清单", "文档统计", "状态说明"} {
			if _, err := f.NewSheet(name); err != nil {
				t.Fatal(err)
			}
		}
		setSheetRows(t, f, "需求收集评估", [][]any{
			{"收集 / 评估"}, {"用途"}, {"流程"}, {"统计"}, {1}, {},
			{"编号", "需求标题", "模块", "类型", "优先级\n(自动)", "状态", "备注 / 决策记录"},
			{"REQ-001", "示例优化", "仓库", "体验优化", "P1", "已排期", "已讨论"},
			{"REQ-002", " ", "", "", "P3"}, {"使用说明"},
		})
		head := []any{"编号", "版本/阶段", "模块/分类", "需求项", "需求说明", "状态", "下一步 / 备注"}
		setSheetRows(t, f, "需求清单", [][]any{head,
			{"A", "1.0", "仓库", "新功能", "细节", "已实现", "归档"}, head,
			{"B", "1.1", "列表", "工具栏错位修复", "说明", "待实机验证", "待复测"},
			{"C", "1.2", "小玉工具箱", "重写排序", "描述", "已决策"},
			{"D", "1.2", "背包", "添加入口", "描述", "未实现"},
		})
		setSheetRows(t, f, "文档统计", [][]any{{"标题", "数量"}, {"章节", 8}})
		setSheetRows(t, f, "状态说明", [][]any{{"已实现", "已开发"}})
	})
	opts := Options{DefaultProjectID: model.ProjectMisc}
	s, err := ParseWorkbook(raw, opts)
	if err != nil || len(s) != 2 || s[0].Name != "需求清单" || s[0].HeaderRow != 1 || len(s[0].Items) != 4 || s[1].HeaderRow != 7 || len(s[1].Items) != 1 {
		t.Fatalf("%v %+v", err, s)
	}
	assessment := s[1].Items[0]
	if assessment.Title != "示例优化" || assessment.Type != model.TypeOpt || assessment.ProjectID != model.ProjectMisc || !strings.Contains(assessment.Note, "优先级 (自动)：P1") || !strings.Contains(assessment.Note, "已讨论") {
		t.Fatal(assessment)
	}
	items, err := Parse("需求.xlsx", raw, opts)
	if err != nil || len(items) != 4 {
		t.Fatal(err, items)
	}
	if items[0].Status != model.StatusDone || items[1].Type != model.TypeBug || items[2].Type != model.TypeOpt || items[2].ProjectID != model.ProjectMisc || !strings.Contains(items[1].Note, "下一步 / 备注：待复测") {
		t.Fatal(items)
	}
	d, n, err := Apply(model.DefaultData(), items, true, time.Now())
	if err != nil || n != 4 || len(model.FilterTasks(d.Tasks, model.Filter{}, time.Now())) != 3 || len(model.FilterTasks(d.Tasks, model.Filter{Query: "已决策"}, time.Now())) != 1 {
		t.Fatal(err, d)
	}
	_, n, err = Apply(d, items, true, time.Now())
	if err != nil || n != 0 {
		t.Fatal(err, n)
	}
}

func TestWorkbookNoTitleDoesNotImportCover(t *testing.T) {
	raw := buildTestXLSX(t, func(f *excelize.File) {
		setSheetRows(t, f, "Sheet1", [][]any{{"统计与使用说明"}, {"一、概况"}})
		if _, err := f.NewSheet("记录"); err != nil {
			t.Fatal(err)
		}
		setSheetRows(t, f, "记录", [][]any{{"编号", "状态"}, {"001", "未实现"}})
	})
	if items, err := Parse("测试.xlsx", raw, Options{}); err == nil || len(items) != 0 {
		t.Fatal(err, items)
	}
}

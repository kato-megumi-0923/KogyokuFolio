package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/importer"
	"kogyokufolio/internal/model"
)

func TestWorkbookPreviewSwitchAndConfirm(t *testing.T) {
	h := &testHost{model.DefaultData()}
	d := NewImportDialog(h)
	d.name = "需求清单.xlsx"
	d.project.Set(model.ProjectMisc)
	for _, title := range []string{"甲", "乙", "丙", "丁", "戊", "己", "庚"} {
		d.items = append(d.items, importer.Item{Title: title, ProjectID: missingProject, Status: model.StatusDone, SourceStatus: "已实现"})
	}
	d.items = append(d.items, importer.Item{Title: "验证结果", ProjectID: missingProject, Status: model.StatusTodo, SourceStatus: "待实机验证"})
	d.sheets = []importer.Sheet{{Name: "需求清单", HeaderRow: 1, Items: d.items}, {Name: "需求收集评估", HeaderRow: 7, Items: []importer.Item{{Title: "评估项", ProjectID: missingProject, Status: model.StatusTodo}}}}
	tt := ui.NewTester(d.View, 720, 480)
	defer tt.Close()
	d.open.Set(true)
	for _, step := range [][2]string{{"", "待办 1  ·  已完成 7"}, {"›", "验证结果"}, {"需求收集评估", "评估项"}, {"需求清单", "1 / 2"}, {"仅待办", "导入预览 · 共 1 条"}, {"全部导入", "导入预览 · 共 8 条"}, {"仅待办", "验证结果"}, {"确认导入", ""}} {
		if step[0] != "" {
			if err := tt.Click(step[0]); err != nil {
				t.Fatal(step, err, tt.Texts())
			}
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if step[1] != "" && !tt.HasExactText(step[1]) {
			t.Fatal(step, tt.Texts())
		}
	}
	if len(h.data.Tasks) != 1 || h.data.Tasks[0].Title != "验证结果" || h.data.Tasks[0].ProjectID != model.ProjectMisc || h.data.Tasks[0].SourceStatus != "待实机验证" {
		t.Fatal(h.data.Tasks)
	}
}

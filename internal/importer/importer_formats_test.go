package importer

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"

	"kogyokufolio/internal/model"
)

// encodeGBK 将 UTF-8 文本编码为 GBK 字节，用于构造 GBK CSV 测试数据。
func encodeGBK(t *testing.T, text string) []byte {
	t.Helper()
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatalf("GBK 编码测试数据失败：%v", err)
	}
	return b
}

func TestParseCSVGBK(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	src := "标题,项目,类型,提醒时间,备注,状态\r\n" +
		"修复登录,小玉云笈,Bug,2026-12-27 10:30,GBK 中文备注,未完成\r\n" +
		"优化动画,小玉工具箱,优化,,,已完成\r\n"
	items, err := Parse("需求.csv", encodeGBK(t, src), Options{Now: now})
	if err != nil {
		t.Fatalf("解析 GBK CSV 失败：%v", err)
	}
	if len(items) != 2 {
		t.Fatalf("解析条数 = %d，期望 2：%+v", len(items), items)
	}
	first := items[0]
	wantDue := time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local).UnixMilli()
	if first.Title != "修复登录" || first.ProjectID != model.ProjectKogyokuFolio || first.Type != model.TypeBug ||
		first.Note != "GBK 中文备注" || first.Status != model.StatusTodo || first.DueAt == nil || *first.DueAt != wantDue {
		t.Errorf("GBK CSV 第一行解析不符：%+v", first)
	}
	second := items[1]
	if second.Title != "优化动画" || second.ProjectID != model.ProjectKogyokuBox || second.Type != model.TypeOpt ||
		second.Status != model.StatusDone || second.DueAt != nil || second.Note != "" {
		t.Errorf("GBK CSV 第二行解析不符：%+v", second)
	}
}

func TestParseCSVGBKStatusAndPlaceholder(t *testing.T) {
	src := "标题,状态\r\n未完成任务,未完成\r\n进行中任务,进行中\r\n完成任务,完成\r\n"
	items, err := Parse("gbk.csv", encodeGBK(t, src), Options{DefaultProjectID: "__UI_DEFAULT_PROJECT__"})
	if err != nil {
		t.Fatalf("解析 GBK CSV 失败：%v", err)
	}
	if len(items) != 3 {
		t.Fatalf("解析条数 = %d，期望 3", len(items))
	}
	wantStatus := []model.TaskStatus{model.StatusTodo, model.StatusTodo, model.StatusDone}
	for i, item := range items {
		if item.Status != wantStatus[i] {
			t.Errorf("第 %d 条状态 = %q，期望 %q", i, item.Status, wantStatus[i])
		}
		// 缺省项目占位符应原样保留，供界面后续替换。
		if item.ProjectID != "__UI_DEFAULT_PROJECT__" {
			t.Errorf("第 %d 条缺省项目 = %q，期望原样保留占位符", i, item.ProjectID)
		}
	}
}

func TestParseCSVEncodingHandling(t *testing.T) {
	// 带 UTF-8 BOM 的 CSV 应正常去除 BOM 并识别表头。
	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte("标题,备注\r\nBOM 标题,BOM 备注\r\n")...)
	items, err := Parse("bom.csv", bom, Options{})
	if err != nil {
		t.Fatalf("解析带 BOM 的 UTF-8 CSV 失败：%v", err)
	}
	if len(items) != 1 || items[0].Title != "BOM 标题" || items[0].Note != "BOM 备注" {
		t.Fatalf("BOM CSV 解析不符：%+v", items)
	}

	// 既不是 UTF-8 也不是合法 GBK 的字节序列应返回编码错误。
	if _, err := Parse("bad.csv", []byte{0xff, 0xfe, 0xff, 0x00}, Options{}); err == nil {
		t.Errorf("非法编码 CSV 应返回错误")
	}
}

func TestParseMarkdownTableHeaderMappingAndRemarkRows(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	md := `# 需求表

| 备注 | 状态 | 标题 | 类型 | 项目 | 提醒时间 |
| :--- | :---: | --- | --- | --- | ---: |
| 备注 | 未完成 | 修复登录 | Bug | 小玉云笈 | 2026-12-27 10:30 |
| 说明 | 已完成 | 新增导出 | 功能 | 小玉工具箱 | |
| 备注 | done | 完成样式 | 优化 | 小玉云笈 | |
| 备注 | 已合入 | 合入需求 | 优化 | 日常杂项 | |
| 备注 | 未合入 | 等待评审 | 优化 | 日常杂项 | |
| 备注 | undone | 取消勾选 | Bug | 小玉工具箱 | |
| 备注 | not done | 英文否定 | Bug | 小玉工具箱 | |
| 备注 | 完成 | 真正完成 | 功能 | 小玉工具箱 | |

- [ ] 清单待办
- [x] 清单完成
`
	items, err := Parse("plan.md", []byte(md), Options{Now: now})
	if err != nil {
		t.Fatalf("解析 Markdown 表格失败：%v", err)
	}
	if len(items) != 10 {
		t.Fatalf("解析条数 = %d，期望 10：%+v", len(items), items)
	}

	want := []struct {
		title   string
		note    string
		status  model.TaskStatus
		typ     model.TaskType
		project string
		hasDue  bool
	}{
		{"修复登录", "备注", model.StatusTodo, model.TypeBug, model.ProjectKogyokuFolio, true},
		{"新增导出", "说明", model.StatusDone, model.TypeFeat, model.ProjectKogyokuBox, false},
		{"完成样式", "备注", model.StatusDone, model.TypeOpt, model.ProjectKogyokuFolio, false},
		{"合入需求", "备注", model.StatusDone, model.TypeOpt, model.ProjectMisc, false},
		{"等待评审", "备注", model.StatusTodo, model.TypeOpt, model.ProjectMisc, false},
		{"取消勾选", "备注", model.StatusTodo, model.TypeBug, model.ProjectKogyokuBox, false},
		{"英文否定", "备注", model.StatusTodo, model.TypeBug, model.ProjectKogyokuBox, false},
		{"真正完成", "备注", model.StatusDone, model.TypeFeat, model.ProjectKogyokuBox, false},
	}
	for i, w := range want {
		got := items[i]
		if got.Title != w.title || got.Note != w.note || got.Status != w.status || got.Type != w.typ || got.ProjectID != w.project {
			t.Errorf("表格第 %d 条解析不符：得到 %+v，期望 %+v", i+1, got, w)
		}
		if (got.DueAt != nil) != w.hasDue {
			t.Errorf("表格第 %d 条提醒时间存在性不符：%+v", i+1, got)
		}
	}
	wantDue := time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local).UnixMilli()
	if items[0].DueAt == nil || *items[0].DueAt != wantDue {
		t.Errorf("表格首行提醒时间 = %v，期望 %d", items[0].DueAt, wantDue)
	}
	if items[8].Title != "清单待办" || items[8].Status != model.StatusTodo {
		t.Errorf("清单待办解析不符：%+v", items[8])
	}
	if items[9].Title != "清单完成" || items[9].Status != model.StatusDone {
		t.Errorf("清单完成解析不符：%+v", items[9])
	}
}

func TestParseMarkdownHeaderlessTableKeepsRemarkRows(t *testing.T) {
	// 无分隔行、也无标题列别名：首行是数据行，备注单元格恰好为“备注”不能被当成表头丢弃。
	md := "| 修复A | 小玉工具箱 | Bug | 备注 | 未完成 |\n" +
		"| 新增B | 小玉云笈 | 优化 | 说明 | 已完成 |\n"
	items, err := Parse("table.md", []byte(md), Options{})
	if err != nil {
		t.Fatalf("解析无表头 Markdown 表格失败：%v", err)
	}
	if len(items) != 2 {
		t.Fatalf("解析条数 = %d，期望 2：%+v", len(items), items)
	}
	if items[0].Title != "修复A" || items[0].ProjectID != model.ProjectKogyokuBox || items[0].Type != model.TypeBug ||
		items[0].Note != "备注" || items[0].Status != model.StatusTodo {
		t.Errorf("无表头表格首行解析不符：%+v", items[0])
	}
	if items[1].Title != "新增B" || items[1].ProjectID != model.ProjectKogyokuFolio || items[1].Type != model.TypeOpt ||
		items[1].Note != "说明" || items[1].Status != model.StatusDone {
		t.Errorf("无表头表格次行解析不符：%+v", items[1])
	}
}

func TestParseMarkdownSloppyHeaderWithoutSeparator(t *testing.T) {
	// 省略分隔行但首行含标题列别名：仍按表头映射，且后续备注为“备注”的数据行保留。
	md := "| 标题 | 项目 | 类型 | 备注 | 状态 |\n" +
		"| 无分隔线标题 | 小玉云笈 | 优化 | 备注 | 未完成 |\n" +
		"| 第二行 | 小玉工具箱 | Bug | 说明 | 已完成 |\n"
	items, err := Parse("sloppy.md", []byte(md), Options{})
	if err != nil {
		t.Fatalf("解析省略分隔行的 Markdown 表格失败：%v", err)
	}
	if len(items) != 2 {
		t.Fatalf("解析条数 = %d，期望 2：%+v", len(items), items)
	}
	if items[0].Title != "无分隔线标题" || items[0].ProjectID != model.ProjectKogyokuFolio || items[0].Type != model.TypeOpt ||
		items[0].Note != "备注" || items[0].Status != model.StatusTodo {
		t.Errorf("省略分隔行表格首条解析不符：%+v", items[0])
	}
	if items[1].Title != "第二行" || items[1].Status != model.StatusDone || items[1].Note != "说明" {
		t.Errorf("省略分隔行表格第二条解析不符：%+v", items[1])
	}
}

func TestParseMarkdownTableWithoutTitleHeaderFallsBackToFirstColumn(t *testing.T) {
	md := "| 名称 | 类型 | 备注 |\n" +
		"| --- | --- | --- |\n" +
		"| 第一列标题 | 优化 | 备注 |\n"
	items, err := Parse("no-title-header.md", []byte(md), Options{DefaultProjectID: model.ProjectMisc})
	if err != nil {
		t.Fatalf("解析缺少标题列的 Markdown 表格失败：%v", err)
	}
	if len(items) != 1 {
		t.Fatalf("解析条数 = %d，期望 1：%+v", len(items), items)
	}
	got := items[0]
	if got.Title != "第一列标题" || got.Type != model.TypeOpt || got.Note != "备注" ||
		got.ProjectID != model.ProjectMisc || got.Status != model.StatusTodo {
		t.Errorf("缺少标题列时默认取第 1 列作为标题的解析不符：%+v", got)
	}
}

func TestParseMarkdownTableInvalidDue(t *testing.T) {
	md := "| 标题 | 提醒时间 |\n| --- | --- |\n| 错误时间任务 | 不是时间 |\n"
	if _, err := Parse("bad-due.md", []byte(md), Options{}); err == nil {
		t.Errorf("Markdown 表格中无效的提醒时间应返回错误")
	}
}

func TestIsDone(t *testing.T) {
	done := []string{"完成", "已完成", "done", "DONE", "已合入", "已合并", "x", "X", "true", "1", "是", "✓", "✓ 已完成", "已完成（done）"}
	for _, raw := range done {
		if !isDone(raw) {
			t.Errorf("isDone(%q) = false，期望 true", raw)
		}
	}
	todo := []string{
		"", "待办", "未完成", "尚未完成", "没完成", "没有完成", "未能完成", "无法完成", "未做完", "待完成",
		"进行中", "未合入", "未开始", "未处理", "todo", "TODO", "pending", "doing", "in progress",
		"undone", "not done", "not done yet", "notdone", "incomplete", "wip", "0", "false", "否", "随便写点状态",
	}
	for _, raw := range todo {
		if isDone(raw) {
			t.Errorf("isDone(%q) = true，期望 false", raw)
		}
	}
}

// buildTestXLSX 在内存中构造 xlsx 工作簿并返回字节内容。
func buildTestXLSX(t *testing.T, fill func(f *excelize.File)) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() {
		_ = f.Close()
	}()
	fill(f)
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("生成测试 xlsx 失败：%v", err)
	}
	return buf.Bytes()
}

// setSheetRows 将二维值写入指定工作表，单元格值可为 string、time.Time 等。
func setSheetRows(t *testing.T, f *excelize.File, sheet string, rows [][]any) {
	t.Helper()
	for r, row := range rows {
		for c, val := range row {
			cell, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				t.Fatalf("计算单元格坐标失败：%v", err)
			}
			if err := f.SetCellValue(sheet, cell, val); err != nil {
				t.Fatalf("写入单元格 %s 失败：%v", cell, err)
			}
		}
	}
}

func TestParseExcelFirstSheetHeaderMapping(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	const sheetName = "需求清单"
	data := buildTestXLSX(t, func(f *excelize.File) {
		if err := f.SetSheetName("Sheet1", sheetName); err != nil {
			t.Fatalf("重命名首个工作表失败：%v", err)
		}
		// 列顺序故意打乱，验证按表头映射而非按位置读取。
		setSheetRows(t, f, sheetName, [][]any{
			{"状态", "标题", "项目", "类型", "提醒时间", "备注"},
			{"未完成", "修复登录", "小玉云笈", "Bug", time.Date(2026, 12, 27, 10, 30, 0, 0, time.UTC), "Excel 备注"},
			{"已完成", "新增导出", "小玉工具箱", "功能", "2026-12-27 12:00", "字符串时间"},
			{"已合入", "优化动画", "日常杂项", "优化", "12/27 14:00", ""},
			{"未完成", "需求池任务", "", "优化", "", "无提醒"},
		})
		if _, err := f.NewSheet("忽略表"); err != nil {
			t.Fatalf("创建第二张工作表失败：%v", err)
		}
		setSheetRows(t, f, "忽略表", [][]any{
			{"标题", "备注"},
			{"第二个工作表不应导入", "应被忽略"},
		})
	})

	const placeholder = "__UI_DEFAULT_PROJECT__"
	items, err := Parse("需求.xlsx", data, Options{Now: now, DefaultProjectID: placeholder})
	if err != nil {
		t.Fatalf("解析 Excel 失败：%v", err)
	}
	if len(items) != 4 {
		t.Fatalf("解析条数 = %d，期望 4（仅首个工作表）：%+v", len(items), items)
	}

	wantLocal := func(hh, mm int) int64 {
		return time.Date(2026, 12, 27, hh, mm, 0, 0, time.Local).UnixMilli()
	}
	checks := []struct {
		title   string
		project string
		typ     model.TaskType
		note    string
		status  model.TaskStatus
		due     *int64
	}{
		{"修复登录", model.ProjectKogyokuFolio, model.TypeBug, "Excel 备注", model.StatusTodo, int64Ptr(wantLocal(10, 30))},
		{"新增导出", model.ProjectKogyokuBox, model.TypeFeat, "字符串时间", model.StatusDone, int64Ptr(wantLocal(12, 0))},
		{"优化动画", model.ProjectMisc, model.TypeOpt, "", model.StatusDone, int64Ptr(wantLocal(14, 0))},
		{"需求池任务", placeholder, model.TypeOpt, "无提醒", model.StatusTodo, nil},
	}
	for i, w := range checks {
		got := items[i]
		if got.Title != w.title || got.ProjectID != w.project || got.Type != w.typ || got.Note != w.note || got.Status != w.status {
			t.Errorf("Excel 第 %d 条解析不符：得到 %+v，期望 %+v", i+1, got, w)
		}
		if (got.DueAt == nil) != (w.due == nil) {
			t.Errorf("Excel 第 %d 条提醒时间存在性不符：%+v", i+1, got)
		} else if w.due != nil && *got.DueAt != *w.due {
			t.Errorf("Excel 第 %d 条提醒时间 = %d，期望 %d", i+1, *got.DueAt, *w.due)
		}
	}
}

func TestParseExcelHeaderlessUsesFirstColumn(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	data := buildTestXLSX(t, func(f *excelize.File) {
		setSheetRows(t, f, "Sheet1", [][]any{
			{"直接作为标题", "忽略列"},
			{"第二行标题", "也忽略"},
		})
	})
	items, err := Parse("无表头.xlsx", data, Options{Now: now, DefaultProjectID: model.ProjectMisc})
	if err != nil {
		t.Fatalf("解析无表头 Excel 失败：%v", err)
	}
	if len(items) != 2 || items[0].Title != "直接作为标题" || items[1].Title != "第二行标题" {
		t.Fatalf("无表头 Excel 解析不符：%+v", items)
	}
	for i, item := range items {
		if item.ProjectID != model.ProjectMisc || item.Type != model.TypeFeat || item.Status != model.StatusTodo ||
			item.Note != "" || item.DueAt != nil {
			t.Errorf("无表头 Excel 第 %d 条默认值不符：%+v", i, item)
		}
	}
}

func TestParseExcelEmptyAndInvalid(t *testing.T) {
	// 空工作表：返回空结果而非报错。
	empty := buildTestXLSX(t, func(f *excelize.File) {})
	items, err := Parse("empty.xlsx", empty, Options{})
	if err != nil {
		t.Fatalf("空 Excel 工作表不应报错：%v", err)
	}
	if len(items) != 0 {
		t.Fatalf("空 Excel 工作表应返回 0 条，实际 %+v", items)
	}

	// 非法 xlsx 内容 / 空字节：返回明确错误。
	if _, err := Parse("bad.xlsx", []byte("这不是一个 xlsx 文件"), Options{}); err == nil {
		t.Errorf("非法 xlsx 内容应返回错误")
	}
	if _, err := Parse("empty.xlsx", nil, Options{}); err == nil {
		t.Errorf("空 xlsx 内容应返回错误")
	}
}

func TestParseExcelInvalidDue(t *testing.T) {
	data := buildTestXLSX(t, func(f *excelize.File) {
		setSheetRows(t, f, "Sheet1", [][]any{
			{"标题", "提醒时间"},
			{"错误时间任务", "不是时间"},
		})
	})
	if _, err := Parse("bad-due.xlsx", data, Options{}); err == nil {
		t.Errorf("Excel 中无效的提醒时间应返回错误")
	}
}

func TestParseDefaultProjectPlaceholder(t *testing.T) {
	const placeholder = "__DEFAULT_PROJECT_FROM_UI__"

	csvItems, err := Parse("items.csv", []byte("标题,类型\n占位任务,功能\n"), Options{DefaultProjectID: placeholder})
	if err != nil || len(csvItems) != 1 || csvItems[0].ProjectID != placeholder {
		t.Errorf("CSV 缺省项目占位符未原样保留：items=%+v err=%v", csvItems, err)
	}

	mdItems, err := Parse("items.md", []byte("| 标题 | 状态 |\n| --- | --- |\n| Markdown 占位 | 待办 |\n"), Options{DefaultProjectID: placeholder})
	if err != nil || len(mdItems) != 1 || mdItems[0].ProjectID != placeholder {
		t.Errorf("Markdown 缺省项目占位符未原样保留：items=%+v err=%v", mdItems, err)
	}

	txtItems, err := Parse("items.txt", []byte("文本占位\n"), Options{DefaultProjectID: placeholder})
	if err != nil || len(txtItems) != 1 || txtItems[0].ProjectID != placeholder {
		t.Errorf("TXT 缺省项目占位符未原样保留：items=%+v err=%v", txtItems, err)
	}

	// 文件中显式填写了项目列时，仍以文件内容为准。
	explicit, err := Parse("items.csv", []byte("标题,项目\n显式项目,小玉云笈\n"), Options{DefaultProjectID: placeholder})
	if err != nil || len(explicit) != 1 || explicit[0].ProjectID != model.ProjectKogyokuFolio {
		t.Errorf("文件内显式项目应优先于缺省占位符：items=%+v err=%v", explicit, err)
	}
}

func TestBatchIDAllocationUniqueAndSequential(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	const total = 3000
	items := make([]Item, total)
	for i := range items {
		items[i] = Item{
			Title:     fmt.Sprintf("批量任务 %d", i),
			ProjectID: model.ProjectKogyokuFolio,
			Type:      model.TypeFeat,
			Status:    model.StatusTodo,
		}
	}

	// 预置占用起始毫秒及其后 4 个毫秒的 ID，验证批量生成会顺延避开已有 ID。
	data := model.DefaultData()
	for i := 0; i < 5; i++ {
		id := model.NewTaskID(now.Add(time.Duration(i) * time.Millisecond))
		data.Tasks = append(data.Tasks, model.NewTask(id, fmt.Sprintf("已有 %d", i), model.ProjectKogyokuFolio, model.TypeFeat, now))
	}

	tasks := ToTasks(items, data, now)
	if len(tasks) != total {
		t.Fatalf("ToTasks 数量 = %d，期望 %d", len(tasks), total)
	}
	if len(data.Tasks) != 5 {
		t.Errorf("ToTasks 不应修改传入数据，实际任务数 %d", len(data.Tasks))
	}
	seen := make(map[string]struct{}, len(data.Tasks)+len(tasks))
	for _, existing := range data.Tasks {
		seen[existing.ID] = struct{}{}
	}
	for i, task := range tasks {
		if task.ID == "" {
			t.Fatalf("第 %d 个任务 ID 为空", i)
		}
		if _, dup := seen[task.ID]; dup {
			t.Fatalf("第 %d 个任务生成了重复 ID：%s", i, task.ID)
		}
		seen[task.ID] = struct{}{}
		wantID := model.NewTaskID(now.Add(time.Duration(5+i) * time.Millisecond))
		if task.ID != wantID {
			t.Fatalf("第 %d 个任务 ID = %s，期望 %s", i, task.ID, wantID)
		}
	}

	// Apply 复用同一批量分配策略：新增任务 ID 唯一、与已有任务不冲突且从顺延位置连续分配。
	result, added, err := Apply(data, items[:500], false, now)
	if err != nil {
		t.Fatalf("Apply 失败：%v", err)
	}
	if added != 500 || len(result.Tasks) != 505 || len(data.Tasks) != 5 {
		t.Fatalf("Apply 数量异常：added=%d result=%d input=%d", added, len(result.Tasks), len(data.Tasks))
	}
	resultSeen := make(map[string]struct{}, len(result.Tasks))
	for i, task := range result.Tasks {
		if _, dup := resultSeen[task.ID]; dup {
			t.Fatalf("Apply 结果存在重复 ID：%s", task.ID)
		}
		resultSeen[task.ID] = struct{}{}
		if i >= len(data.Tasks) {
			wantID := model.NewTaskID(now.Add(time.Duration(5+i-len(data.Tasks)) * time.Millisecond))
			if task.ID != wantID {
				t.Fatalf("Apply 第 %d 个新增任务 ID = %s，期望 %s", i-len(data.Tasks), task.ID, wantID)
			}
		}
	}
}

func TestReadAllGBKCSV(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	raw := encodeGBK(t, "标题,状态\r\n从 Reader 读取,未完成\r\n")
	items, err := ReadAll("reader.csv", bytes.NewReader(raw), Options{Now: now})
	if err != nil {
		t.Fatalf("ReadAll 解析 GBK CSV 失败：%v", err)
	}
	if len(items) != 1 || items[0].Title != "从 Reader 读取" || items[0].Status != model.StatusTodo {
		t.Fatalf("ReadAll 解析结果不符：%+v", items)
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestParseDueFormats(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	cases := []struct {
		raw  string
		want time.Time
	}{
		{"2026-12-27 10:30", time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local)},
		{"2026/12/27 10:30", time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local)},
		{"2026-12-27", time.Date(2026, 12, 27, 0, 0, 0, 0, time.Local)},
		{"12/27 10:30", time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local)},
		{"12-27 10:30", time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local)},
		{"2026-12-27T10:30:00Z", time.Date(2026, 12, 27, 10, 30, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got, err := parseDue(c.raw, now)
		if err != nil {
			t.Errorf("parseDue(%q) 返回错误：%v", c.raw, err)
			continue
		}
		if got != c.want.UnixMilli() {
			t.Errorf("parseDue(%q) = %d，期望 %d", c.raw, got, c.want.UnixMilli())
		}
	}
	// Excel 序列日期 46383.4375 对应 2026-12-27 10:30（本地时间），浮点误差应四舍五入到毫秒。
	serial, err := parseDue("46383.4375", now)
	if err != nil {
		t.Fatalf("解析 Excel 序列日期失败：%v", err)
	}
	if want := time.Date(2026, 12, 27, 10, 30, 0, 0, time.Local).UnixMilli(); serial != want {
		t.Errorf("Excel 序列日期解析 = %d，期望 %d", serial, want)
	}
	for _, bad := range []string{"", "不是时间", "2026-13-40 99:99"} {
		if _, err := parseDue(bad, now); err == nil {
			t.Errorf("parseDue(%q) 应返回错误", bad)
		}
	}
	// 确保 Markdown 表格单元格内的首尾空白不影响解析。
	if got, err := parseDue("  2026-12-27 10:30  ", now); err != nil || got != cases[0].want.UnixMilli() {
		t.Errorf("带空白的时间解析异常：got=%d err=%v", got, err)
	}
}

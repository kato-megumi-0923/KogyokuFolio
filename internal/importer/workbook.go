package importer

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"kogyokufolio/internal/model"
)

// Sheet 是一个独立导入候选；清单和评估表可能描述同一批需求，不能自动拼接。
type Sheet struct {
	Name      string
	HeaderRow int // 从 1 开始，0 表示单表无表头
	Items     []Item
	Err       error
}

// ParseWorkbook 仅推荐能找到标题列的工作表。多表无法识别时不猜测首页内容。
func ParseWorkbook(data []byte, options Options) ([]Sheet, error) {
	if options.DefaultProjectID == "" {
		options.DefaultProjectID = model.ProjectKogyokuBox
	}
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	if len(data) == 0 {
		return nil, errors.New("Excel 文件内容为空")
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("Excel 解析失败：%w", err)
	}
	defer f.Close()
	names := f.GetSheetList()
	var sheets []Sheet
	for _, name := range names {
		if isReferenceSheet(name) {
			continue
		}
		rows, err := f.GetRows(name, excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, fmt.Errorf("读取工作表 %q 失败：%w", name, err)
		}
		if len(rows) == 0 {
			continue
		}
		index, cols := excelHeader(rows)
		sheet := Sheet{Name: name, HeaderRow: index + 1}
		if index < 0 {
			if len(names) != 1 {
				continue
			}
			sheet.Items, sheet.Err = parseRows(rows, options, "Excel ")
		} else {
			sheet.Items, sheet.Err = excelItems(name, rows, index, cols, options)
		}
		if len(sheet.Items) > 0 || sheet.Err != nil {
			sheets = append(sheets, sheet)
		}
	}
	if len(sheets) == 0 && (len(names) > 1 || len(names) == 1 && isReferenceSheet(names[0])) {
		return nil, errors.New("未找到可导入的需求表，请检查标题列（需求项、需求标题、标题等）")
	}
	priority := func(s Sheet) int {
		if s.Err != nil {
			return 0
		}
		switch normalizeHeader(s.Name) {
		case "需求清单", "任务清单", "待办清单", "需求列表", "任务列表", "待办列表", "tasks", "todo":
			return 3
		}
		if strings.Contains(s.Name, "评估") {
			return 1
		}
		return 2
	}
	sort.SliceStable(sheets, func(i, j int) bool { return priority(sheets[i]) > priority(sheets[j]) })
	return sheets, nil
}

func isReferenceSheet(name string) bool {
	switch normalizeHeader(name) {
	case "总览", "概览", "汇总", "目录", "统计", "使用说明", "说明", "状态说明", "文档统计", "summary", "overview":
		return true
	}
	return false
}

func excelHeader(rows [][]string) (int, columnMap) {
	// 同时出现标题和其他字段时优先，避免把封面单元格「需求」当成表头。
	first := -1
	var fallback columnMap
	for i, row := range rows[:min(50, len(rows))] {
		cols, ok := mapHeader(row, true)
		if !ok {
			continue
		}
		if len(cols) > 1 {
			return i, cols
		}
		if first < 0 {
			first, fallback = i, cols
		}
	}
	return first, fallback
}

func excelItems(name string, rows [][]string, index int, cols columnMap, options Options) ([]Item, error) {
	header := rows[index]
	// 「模块/分类」描述子系统。兼容旧模板以「模块」填写项目名的用法。
	module := -1
	delete(cols, "project")
	type extraColumn struct {
		index int
		label string
	}
	var extras []extraColumn
	for i, h := range header {
		key := normalizeHeader(strings.Join(strings.Fields(h), ""))
		switch key {
		case "模块", "模块/分类", "所属模块":
			module = i
		case "项目", "project", "所属项目", "项目名称":
			if _, exists := cols["project"]; !exists {
				cols["project"] = i
			}
			continue
		}
		col := headerColumn(key)
		// 编号与版本既映射到结构化字段，也继续保留在备注中，兼容旧任务备注与阅读习惯。
		if key == "" || (col != "" && key != "模块" && col != "source" && col != "version") {
			continue
		}
		extras = append(extras, extraColumn{i, strings.Join(strings.Fields(h), " ")})
	}
	var items []Item
	for i := index + 1; i < len(rows); i++ {
		row := rows[i]
		cell := func(j int) string {
			if j < 0 || j >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[j])
		}
		if sameHeader(row, header, cols) {
			continue
		}
		item, ok, err := itemFromCells(row, cols, options)
		if err != nil {
			return nil, fmt.Errorf("%s 第 %d 行提醒时间无效：%w", name, i+1, err)
		}
		if !ok {
			continue
		}
		if _, explicit := cols["project"]; !explicit && module >= 0 && normalizeHeader(header[module]) == "模块" {
			id := projectID(cell(module))
			for _, project := range model.DefaultProjects() {
				if project.ID == id {
					item.ProjectID = id
					break
				}
			}
		}
		if j, exists := cols["status"]; exists {
			item.SourceStatus = cell(j)
		}
		typeCol, typed := cols["type"]
		if !typed || cell(typeCol) == "" {
			item.Type = parseType(item.Title + " " + cell(module))
		}
		// 保留编号、背景、原始状态、依据和下一步，标题只取需求本身。
		var notes []string
		for _, col := range extras {
			v := cell(col.index)
			if v == "" || v == "—" {
				continue
			}
			notes = append(notes, col.label+"："+v)
		}
		if len(notes) > 0 {
			if typed && cell(typeCol) != "" {
				notes = append(notes, "原表类型："+cell(typeCol))
			}
			if item.Note != "" {
				notes = append(notes, "备注："+item.Note)
			}
			item.Note = strings.Join(notes, "\n")
		}
		items = append(items, item)
	}
	return items, nil
}

func sameHeader(row, header []string, cols columnMap) bool {
	for _, i := range cols {
		if i >= len(row) || row[i] != header[i] {
			return false
		}
	}
	return true
}

// Package importer 解析可导入为待办的 Excel、CSV、Markdown 与纯文本内容。
package importer

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"kogyokufolio/internal/model"
)

// Item 是解析后的导入草稿；ID 与创建时间由确认导入时的调用方生成。
type Item struct {
	// 缺列时的默认值只供新建使用，更新本地记录时不能视为原表明确给出的值。
	missingStatus, missingType bool
	Title                      string
	ProjectID                  string
	Type                       model.TaskType
	Note                       string
	Status                     model.TaskStatus
	SourceStatus               string
	SourceID                   string
	Version                    string
	DueAt                      *int64
}

// Options 指定缺省项目与解析时间。Now 为空时使用当前时间解析无年份的提醒日期。
// DefaultProjectID 为空时回落到“小玉工具箱”；非空值（包括界面自定义的占位符）在解析阶段会原样
// 写入缺省项目，导入器不校验其是否存在，便于界面在预览确认前统一替换。
type Options struct {
	DefaultProjectID string
	Now              time.Time
}

// Parse 按文件名扩展名解析 Excel(.xlsx)、CSV、Markdown 或 TXT 内容。
// CSV 自动兼容 UTF-8（含 BOM）与 GBK 编码；Markdown 与 TXT 要求 UTF-8。
func Parse(filename string, data []byte, options Options) ([]Item, error) {
	if options.DefaultProjectID == "" {
		options.DefaultProjectID = model.ProjectKogyokuBox
	}
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	dot := strings.LastIndex(filename, ".")
	if dot < 0 {
		return nil, fmt.Errorf("文件缺少扩展名：%s", filename)
	}
	switch strings.ToLower(filename[dot:]) {
	case ".xlsx":
		sheets, err := ParseWorkbook(data, options)
		if err != nil || len(sheets) == 0 {
			return nil, err
		}
		return sheets[0].Items, sheets[0].Err
	case ".csv":
		text, err := decodeCSV(data)
		if err != nil {
			return nil, err
		}
		return parseCSV(text, options)
	case ".md", ".markdown":
		text, err := decodeUTF8Text(data)
		if err != nil {
			return nil, err
		}
		return parseMarkdown(text, options)
	case ".txt":
		text, err := decodeUTF8Text(data)
		if err != nil {
			return nil, err
		}
		return parseText(text, options), nil
	default:
		return nil, fmt.Errorf("不支持的导入格式：%s", filename)
	}
}

// idAllocator 批量生成互不冲突的任务 ID。
// 初始化时只扫描一次现有任务，之后每次分配仅检查并递增毫秒基准，
// 使批量导入整体保持 O(n) 而不是反复扫描全部任务。
type idAllocator struct {
	used   map[string]struct{}
	nextMs int64
}

// newIDAllocator 基于现有任务与起始时间创建 ID 分配器，语义与逐次调用 Data.NextTaskID 一致。
func newIDAllocator(data *model.Data, now time.Time) *idAllocator {
	used := make(map[string]struct{})
	if data != nil {
		for _, t := range data.Tasks {
			used[t.ID] = struct{}{}
		}
		for _, e := range data.Trash {
			used[e.Task.ID] = struct{}{}
		}
	}
	ms := now.UnixMilli()
	if ms <= 0 {
		ms = 1
	}
	return &idAllocator{used: used, nextMs: ms}
}

// next 返回下一个未被占用的任务 ID（形如 t_1735238400000）。
func (a *idAllocator) next() string {
	for {
		ms := a.nextMs
		a.nextMs++
		id := model.NewTaskID(time.UnixMilli(ms))
		if _, exists := a.used[id]; exists {
			continue
		}
		a.used[id] = struct{}{}
		return id
	}
}

// buildTask 将导入草稿转换为任务值；ID 由调用方通过分配器提供。
func buildTask(id string, item Item, now time.Time) model.Task {
	task := model.NewTask(id, item.Title, item.ProjectID, item.Type, now)
	task.Note = item.Note
	task.SourceStatus = item.SourceStatus
	task.SourceID = strings.TrimSpace(item.SourceID)
	task.Version = strings.TrimSpace(item.Version)
	if item.DueAt != nil {
		task.SetDueAt(*item.DueAt)
	}
	if item.Status == model.StatusDone {
		task.MarkDone(now)
	}
	return task
}

// ToTasks 将导入草稿转换为可加入 Data.Tasks 的任务，并批量生成不重复 ID。
// 不会修改 data；即使 data 中已有占用同一毫秒的任务，生成的 ID 也会自动顺延避开。
func ToTasks(items []Item, data *model.Data, now time.Time) []model.Task {
	if now.IsZero() {
		now = time.Now()
	}
	ids := newIDAllocator(data, now)
	tasks := make([]model.Task, 0, len(items))
	for _, item := range items {
		tasks = append(tasks, buildTask(ids.next(), item, now))
	}
	return tasks
}

// Apply 将导入草稿合并到现有数据并返回新数据，不修改原对象。
// skipDuplicateTitle 为 true 时，同一项目中标题（忽略大小写与首尾空白）相同的任务会跳过。
func Apply(data *model.Data, items []Item, skipDuplicateTitle bool, now time.Time) (*model.Data, int, error) {
	if data == nil {
		return nil, 0, errors.New("当前数据为空")
	}
	if now.IsZero() {
		now = time.Now()
	}
	result := data.Clone()
	if result.Tasks == nil {
		result.Tasks = []model.Task{}
	}
	ids := newIDAllocator(result, now)
	seen := make(map[string]struct{}, len(result.Tasks)+len(items))
	if skipDuplicateTitle {
		for _, task := range result.Tasks {
			seen[duplicateKey(task.ProjectID, task.Title)] = struct{}{}
		}
	}
	added := 0
	for _, item := range items {
		if strings.TrimSpace(item.Title) == "" {
			continue
		}
		if _, ok := result.ProjectByID(item.ProjectID); !ok {
			return nil, 0, fmt.Errorf("项目 %q 不存在，请先选择有效项目", item.ProjectID)
		}
		if skipDuplicateTitle {
			key := duplicateKey(item.ProjectID, item.Title)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
		}
		result.Tasks = append(result.Tasks, buildTask(ids.next(), item, now))
		added++
	}
	if err := result.Validate(); err != nil {
		return nil, 0, fmt.Errorf("导入数据校验失败：%w", err)
	}
	return result, added, nil
}

func duplicateKey(projectID, title string) string {
	return strings.ToLower(strings.TrimSpace(projectID)) + "\x00" + strings.ToLower(strings.TrimSpace(title))
}

// decodeUTF8Text 校验并解码 UTF-8 文本，自动去除 UTF-8 BOM。
func decodeUTF8Text(data []byte) (string, error) {
	if !utf8.Valid(data) {
		return "", errors.New("文件不是有效的 UTF-8 文本；请先另存为 UTF-8 编码")
	}
	return strings.TrimPrefix(string(data), "\uFEFF"), nil
}

// decodeCSV 解码 CSV 文本：合法 UTF-8（含 BOM）直接使用，否则按 GBK 解码。
func decodeCSV(data []byte) (string, error) {
	if utf8.Valid(data) {
		return strings.TrimPrefix(string(data), "\uFEFF"), nil
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(data)
	if err != nil {
		return "", fmt.Errorf("CSV 编码转换失败：%w", err)
	}
	text := string(decoded)
	// GBK 解码器会把无法识别的字节替换为 U+FFFD，这里据此拒绝既非 UTF-8 也非 GBK 的内容。
	if strings.ContainsRune(text, utf8.RuneError) {
		return "", errors.New("CSV 文件编码无法识别；仅支持 UTF-8 与 GBK 编码")
	}
	return strings.TrimPrefix(text, "\uFEFF"), nil
}

// columnMap 保存“列含义 -> 列下标”的映射，列含义取值见 headerColumn。
type columnMap map[string]int

// mapHeader 从表头行建立列映射，同名列只取首次出现。
// 匹配到标题列别名时返回 ok=true；requireTitle 为 true 且未匹配标题列时返回 ok=false
// （此时仍保留已识别的其他列，供调用方决定是否退回无表头模式）；
// requireTitle 为 false 表示首行已知是表头，未匹配标题列时按规范默认取第 1 列作为标题。
func mapHeader(header []string, requireTitle bool) (columnMap, bool) {
	cols := make(columnMap)
	for i, cell := range header {
		col := headerColumn(normalizeHeader(cell))
		if col == "" {
			continue
		}
		if _, exists := cols[col]; !exists {
			cols[col] = i
		}
	}
	if _, hasTitle := cols["title"]; hasTitle {
		return cols, true
	}
	if requireTitle {
		return cols, false
	}
	cols["title"] = 0
	return cols, true
}

// itemFromCells 按列映射从一行单元格构造导入草稿；标题为空时 ok 为 false。
func itemFromCells(row []string, cols columnMap, options Options) (Item, bool, error) {
	get := func(key string) string {
		idx, ok := cols[key]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}
	title := get("title")
	if title == "" {
		return Item{}, false, nil
	}
	item := Item{Title: title, ProjectID: options.DefaultProjectID, Type: model.TypeFeat, Status: model.StatusTodo}
	if project := get("project"); project != "" {
		item.ProjectID = projectID(project)
	}
	item.Type = parseType(get("type"))
	item.missingStatus = get("status") == ""
	item.missingType = get("type") == ""
	item.Note = get("note")
	item.SourceID = get("source")
	item.Version = get("version")
	if isDone(get("status")) {
		item.Status = model.StatusDone
	}
	if due := get("due"); due != "" {
		ms, err := parseDue(due, options.Now)
		if err != nil {
			return Item{}, false, err
		}
		item.DueAt = &ms
	}
	return item, true, nil
}

// parseRows 解析二维表格（CSV / Excel 共用）。
// 首行匹配到标题列别名时视为表头并跳过，其余行按表头映射；
// 未匹配到标题列时按无表头处理：首行也是数据，默认取第 1 列作为标题。
func parseRows(rows [][]string, options Options, source string) ([]Item, error) {
	if len(rows) == 0 {
		return []Item{}, nil
	}
	cols, hasHeader := mapHeader(rows[0], true)
	start := 0
	if hasHeader {
		start = 1
	} else {
		cols["title"] = 0
	}
	items := make([]Item, 0, len(rows)-start)
	for i := start; i < len(rows); i++ {
		item, ok, err := itemFromCells(rows[i], cols, options)
		if err != nil {
			return nil, fmt.Errorf("%s第 %d 行提醒时间无效：%w", source, i+1, err)
		}
		if ok {
			items = append(items, item)
		}
	}
	return items, nil
}

func parseCSV(text string, options Options) ([]Item, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV 解析失败：%w", err)
	}
	return parseRows(rows, options, "CSV ")
}

// markdownRow 是 Markdown 表格块中的一行；separator 表示 `| --- |` 这类分隔行。
type markdownRow struct {
	cells     []string
	separator bool
}

func parseMarkdown(text string, options Options) ([]Item, error) {
	items := make([]Item, 0)
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "|") {
			// 收集连续的表格行，交给 parseMarkdownTable 按表头映射解析。
			block := make([]markdownRow, 0, 4)
			for ; i < len(lines); i++ {
				rowLine := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
				if !strings.HasPrefix(rowLine, "|") {
					break
				}
				cells := splitMarkdownRow(rowLine)
				if len(cells) == 0 {
					continue
				}
				block = append(block, markdownRow{cells: cells, separator: isMarkdownSeparator(cells)})
			}
			i-- // 外层循环会自增，回退到表格块后的第一行
			tableItems, err := parseMarkdownTable(block, options)
			if err != nil {
				return nil, err
			}
			items = append(items, tableItems...)
			continue
		}
		status := model.StatusTodo
		missingStatus := false
		if len(line) >= 6 && (strings.HasPrefix(line, "- [x]") || strings.HasPrefix(line, "- [X]") || strings.HasPrefix(line, "* [x]") || strings.HasPrefix(line, "* [X]")) {
			status = model.StatusDone
			line = strings.TrimSpace(line[5:])
		} else if len(line) >= 6 && (strings.HasPrefix(line, "- [ ]") || strings.HasPrefix(line, "* [ ]")) {
			line = strings.TrimSpace(line[5:])
		} else {
			missingStatus = true
			line = strings.TrimSpace(strings.TrimLeft(line, "-*• "))
		}
		if line != "" {
			items = append(items, Item{Title: line, ProjectID: options.DefaultProjectID, Type: model.TypeFeat, Status: status, missingStatus: missingStatus, missingType: true})
		}
	}
	return items, nil
}

// parseMarkdownTable 解析单个 Markdown 表格块。
//   - 标准 GFM 表格（首行后紧跟 `| --- |` 分隔行）：首行一定是表头，按表头列名映射；
//     未匹配到标题列时默认取第 1 列作为标题；
//   - 省略分隔行的表格：仅当首行能匹配到标题列别名时才视为表头，否则按无表头表格
//     以固定列序（标题 / 项目 / 类型 / 备注 / 状态）解析，避免备注内容恰好为“备注”的数据行被当成表头丢弃。
func parseMarkdownTable(block []markdownRow, options Options) ([]Item, error) {
	for len(block) > 0 && block[0].separator {
		block = block[1:]
	}
	if len(block) == 0 {
		return nil, nil
	}
	var cols columnMap
	hasHeader := false
	if len(block) > 1 && block[1].separator {
		cols, _ = mapHeader(block[0].cells, false)
		hasHeader = true
	} else if c, ok := mapHeader(block[0].cells, true); ok {
		cols = c
		hasHeader = true
	}
	items := make([]Item, 0, len(block))
	for rowIdx, row := range block {
		if row.separator {
			continue
		}
		if hasHeader {
			if rowIdx == 0 {
				continue
			}
			item, ok, err := itemFromCells(row.cells, cols, options)
			if err != nil {
				return nil, fmt.Errorf("Markdown 表格第 %d 行提醒时间无效：%w", rowIdx+1, err)
			}
			if ok {
				items = append(items, item)
			}
			continue
		}
		item := itemFromMarkdownCells(row.cells, options)
		if item.Title != "" {
			items = append(items, item)
		}
	}
	return items, nil
}

// itemFromMarkdownCells 在无表头 Markdown 表格中按固定列序
// （标题 / 项目 / 类型 / 备注 / 状态）解析一行。
func itemFromMarkdownCells(cells []string, options Options) Item {
	get := func(i int) string {
		if i < 0 || i >= len(cells) {
			return ""
		}
		return strings.TrimSpace(cells[i])
	}
	item := Item{Title: get(0), ProjectID: options.DefaultProjectID, Type: model.TypeFeat, Status: model.StatusTodo}
	item.missingType = get(2) == ""
	item.missingStatus = get(4) == ""
	if len(cells) > 1 && get(1) != "" {
		item.ProjectID = projectID(get(1))
	}
	if len(cells) > 2 {
		item.Type = parseType(get(2))
	}
	if len(cells) > 3 {
		item.Note = get(3)
	}
	if len(cells) > 4 && isDone(get(4)) {
		item.Status = model.StatusDone
	}
	return item
}

func parseText(text string, options Options) []Item {
	items := make([]Item, 0)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		items = append(items, Item{Title: line, ProjectID: options.DefaultProjectID, Type: model.TypeFeat, Status: model.StatusTodo, missingStatus: true, missingType: true})
	}
	return items
}

func normalizeHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.Trim(s, "\"'` ")))
	return strings.NewReplacer(" ", "", "_", "", "-", "").Replace(s)
}

func headerColumn(key string) string {
	switch key {
	case "标题", "需求", "任务", "事项", "title", "需求项", "需求标题", "需求名称", "任务标题", "任务名称", "工作项", "事项名称":
		return "title"
	case "项目", "模块", "project":
		return "project"
	case "类型", "分类", "type", "需求类型", "任务类型":
		return "type"
	case "提醒时间", "截止时间", "时间", "due":
		return "due"
	case "备注", "说明", "实现思路", "note":
		return "note"
	case "状态", "status", "需求状态", "任务状态":
		return "status"
	case "编号", "需求编号", "任务编号", "事项编号", "原表编号", "原编号", "来源编号", "id", "sourceid", "reqid", "requirementid", "编号/id":
		return "source"
	case "版本", "版本号", "版本/阶段", "版本阶段", "阶段版本", "version":
		return "version"
	default:
		return ""
	}
}

func parseType(raw string) model.TaskType {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "bug"), strings.Contains(s, "缺陷"), strings.Contains(s, "修复"):
		return model.TypeBug
	case strings.Contains(s, "优化"), strings.Contains(s, "重构"), strings.Contains(s, "重写"), strings.Contains(s, "改进"), s == "opt":
		return model.TypeOpt
	default:
		return model.TypeFeat
	}
}

func projectID(raw string) string {
	value := strings.TrimSpace(raw)
	defaults := model.DefaultProjects()
	for _, project := range defaults {
		if strings.EqualFold(value, project.ID) || value == project.Name {
			return project.ID
		}
	}
	return value
}

// isDone 判断状态文本是否表示已完成。
// 先排除“未完成 / 待完成 / 进行中 / undone / not done”等否定或进行中语义，
// 再匹配“完成 / done / 已合入”等完成标记，避免把“未完成”误判为 done。
func isDone(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return false
	}
	for _, neg := range []string{
		"未完成", "没完成", "没有完成", "未能完成", "无法完成", "未做完", "没做完", "待完成",
		"未开始", "未处理", "未合入", "待办", "待处理", "进行中", "暂未", "尚未",
		"todo", "to do", "pending", "doing", "in progress", "undone", "not done", "notdone", "incomplete", "wip", "open",
	} {
		if strings.Contains(s, neg) {
			return false
		}
	}
	switch s {
	case "x", "true", "1", "是", "yes", "y", "✓", "✔", "√", "已实现":
		return true
	}
	for _, pos := range []string{"已完成", "完成", "已合入", "合入", "已合并", "done", "finished", "completed", "closed"} {
		if strings.Contains(s, pos) {
			return true
		}
	}
	return false
}

func parseDue(raw string, now time.Time) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("时间为空")
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 20000 && n < 100000 {
		// Excel 日期序列以 1899-12-30 为基准，小数部分表示当天时间；四舍五入到毫秒避免浮点误差。
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, now.Location())
		return base.UnixMilli() + int64(math.Round(n*float64(24*time.Hour/time.Millisecond))), nil
	}
	layouts := []string{
		"2006-01-02 15:04:05", "2006-01-02 15:04", "2006/01/02 15:04:05", "2006/01/02 15:04",
		"2006-01-02", "2006/01/02",
		"2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04",
		"01/02 15:04", "1/2 15:04", "01-02 15:04", "1-2 15:04",
	}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, s, now.Location())
		if err != nil {
			continue
		}
		if strings.HasPrefix(layout, "01") || strings.HasPrefix(layout, "1") {
			// 无年份格式使用当前年份。
			parsed = time.Date(now.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), 0, now.Location())
		}
		return parsed.UnixMilli(), nil
	}
	return 0, fmt.Errorf("无法识别 %q", s)
}

func splitMarkdownRow(line string) []string {
	line = strings.Trim(strings.TrimSpace(line), "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// isMarkdownSeparator 判断一行是否为 Markdown 表格分隔行，例如 `| --- | :---: | ---: |`。
func isMarkdownSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		c := strings.TrimSpace(cell)
		c = strings.TrimPrefix(c, ":")
		c = strings.TrimSuffix(c, ":")
		if c == "" {
			return false
		}
		for i := 0; i < len(c); i++ {
			if c[i] != '-' {
				return false
			}
		}
	}
	return true
}

// ReadAll 读取文件内容后按扩展名解析。
func ReadAll(filename string, r io.Reader, options Options) ([]Item, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("读取导入文件失败：%w", err)
	}
	return Parse(filename, data, options)
}

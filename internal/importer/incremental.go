package importer

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"kogyokufolio/internal/model"
)

// ImportMode 控制已匹配到本地任务的原表条目如何应用。
// 任何模式都不会删除本地任务；新增条目始终会被加入。
type ImportMode string

const (
	// ModeAddOnly 只导入未匹配的新增条目，已匹配的本地任务完全保持不动。
	ModeAddOnly ImportMode = "add"
	// ModeSyncStatus 新增条目并同步已匹配任务的完成状态与原始状态，不改其它字段。
	ModeSyncStatus ImportMode = "status"
	// ModeKeepLocal 新增条目，已匹配的变化项默认保留本地，可逐项选择覆盖。
	ModeKeepLocal ImportMode = "local"
)

// EntryKind 描述一条导入草稿相对本地任务的归类。
type EntryKind string

const (
	EntryNew       EntryKind = "new"       // 未匹配，新增
	EntryChanged   EntryKind = "changed"   // 已匹配但存在差异（变化）
	EntrySame      EntryKind = "same"      // 已匹配且无差异
	EntryConflict  EntryKind = "conflict"  // 匹配不唯一或存在冲突，不自动处理
	EntryDuplicate EntryKind = "duplicate" // 原表内重复条目，已跳过
)

// MatchBy 说明条目是通过哪种依据匹配到本地任务的。
const (
	MatchSourceID     = "source_id"      // 命中 task.SourceID
	MatchLegacyNoteID = "source_id_note" // 命中旧任务备注中的“编号：…”
	MatchTitle        = "title"          // 保守标题匹配
)

// ChangeSet 标记已匹配任务与原表条目之间发生变化的字段。
type ChangeSet struct {
	Title        bool
	Type         bool
	Note         bool
	Due          bool
	Version      bool
	Status       bool
	SourceStatus bool
}

// Any 表示是否存在任何变化。
func (c ChangeSet) Any() bool {
	return c.Title || c.Type || c.Note || c.Due || c.Version || c.Status || c.SourceStatus
}

// Labels 返回变化字段的中文名称，用于预览摘要。
func (c ChangeSet) Labels() []string {
	labels := make([]string, 0, 7)
	if c.Status {
		labels = append(labels, "状态")
	}
	if c.Title {
		labels = append(labels, "标题")
	}
	if c.Type {
		labels = append(labels, "类型")
	}
	if c.Note {
		labels = append(labels, "备注")
	}
	if c.Due {
		labels = append(labels, "提醒时间")
	}
	if c.Version {
		labels = append(labels, "版本")
	}
	if c.SourceStatus {
		labels = append(labels, "原状态")
	}
	return labels
}

// Entry 是导入计划中的一条记录。
type Entry struct {
	Item     Item
	Kind     EntryKind
	TaskID   string    // 已匹配的本地任务 ID；新增 / 冲突时为空
	MatchBy  string    // 匹配依据，取值见 Match* 常量
	Changes  ChangeSet // Kind == EntryChanged 时有效
	Conflict string    // Kind == EntryConflict / EntryDuplicate 时的说明
}

// ImportPlan 是一次增量导入对比结果，按原表条目顺序保存每条归类。
type ImportPlan struct {
	Entries       []Entry
	New           int // 新增
	Changed       int // 变化
	Same          int // 相同
	Conflict      int // 匹配冲突（不自动覆盖）
	Duplicate     int // 重复跳过
	StatusChanged int // 变化项中状态发生变化的数量
}

// ApplyOptions 控制如何把导入计划应用到数据副本。
type ApplyOptions struct {
	Mode      ImportMode
	Overrides map[string]bool // 按本地任务 ID 标记是否逐项覆盖（仅对 EntryChanged 生效）
	Now       time.Time
}

// ApplyResult 汇总一次增量导入实际产生的改动。
type ApplyResult struct {
	Added        int // 新增任务
	Updated      int // 按覆盖选择更新的已有任务
	StatusSynced int // 按同步状态更新的已有任务
	Unchanged    int // 相同的已有任务
	Skipped      int // 保留本地、冲突或重复而跳过的条目
}

// Changed 表示本次应用是否需要写回数据。
func (r ApplyResult) Changed() bool {
	return r.Added > 0 || r.Updated > 0 || r.StatusSynced > 0
}

func titleKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func sourceIDKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func projectKey(projectID, value string) string {
	return projectID + "\x00" + value
}

// noteField 从备注中读取旧版导入写入的“字段：值”行。
func noteField(note string, labels ...string) string {
	for _, raw := range strings.Split(note, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		idx := strings.IndexAny(line, ":：")
		if idx <= 0 {
			continue
		}
		key := line[:idx]
		rest := line[idx:]
		var value string
		if strings.HasPrefix(rest, "：") {
			value = rest[len("："):]
		} else {
			value = rest[1:]
		}
		normalized := normalizeHeader(key)
		for _, label := range labels {
			if normalized == label {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

var legacySourceIDLabels = []string{"编号", "需求编号", "任务编号", "事项编号", "原表编号", "原编号", "来源编号", "id", "sourceid", "reqid", "requirementid"}
var legacyVersionLabels = []string{"版本", "版本号", "版本/阶段", "版本阶段", "阶段版本", "version"}

// legacySourceID 读取旧版导入保存在备注中的原表编号。
func legacySourceID(note string) string {
	return noteField(note, legacySourceIDLabels...)
}

// legacyVersion 读取旧版导入保存在备注中的版本。
func legacyVersion(note string) string {
	return noteField(note, legacyVersionLabels...)
}

func effectiveSourceID(t model.Task) (string, bool) {
	if id := strings.TrimSpace(t.SourceID); id != "" {
		return id, false
	}
	if id := legacySourceID(t.Note); id != "" {
		return id, true
	}
	return "", false
}

func effectiveVersion(t model.Task) string {
	if v := strings.TrimSpace(t.Version); v != "" {
		return v
	}
	return legacyVersion(t.Note)
}

func sameDue(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func diffTask(task model.Task, item Item) ChangeSet {
	var c ChangeSet
	c.Title = strings.TrimSpace(task.Title) != strings.TrimSpace(item.Title)
	c.Type = !item.missingType && item.Type.Valid() && task.Type != item.Type
	c.Note = item.Note != "" && task.Note != item.Note
	c.Due = item.DueAt != nil && !sameDue(task.DueAt, item.DueAt)
	if item.Version != "" {
		c.Version = effectiveVersion(task) != item.Version
	}
	c.Status = !item.missingStatus && item.Status.Valid() && task.Status != item.Status
	if item.SourceStatus != "" {
		c.SourceStatus = task.SourceStatus != item.SourceStatus
	}
	return c
}

// PlanImport 对比现有数据与原表条目，生成只读的增量导入计划，不修改 data。
//
// 匹配规则（仅在同一项目内）：
//  1. 原表有编号时优先按 task.SourceID 匹配；旧任务没有 SourceID 时兼容读取备注中的“编号：…”。
//  2. 原表编号未命中（或原表无编号）时，才用规范化后的完整标题做保守匹配；不做模糊 / 包含匹配。
//  3. 一个编号或标题对应多条本地任务、多条原表记录指向同一任务、编号与标题分别指向不同任务时，
//     标记为冲突并跳过，不自动覆盖，也不会作为新增重复写入。
//  4. skipDuplicateTitle 为 true 时，原表内同项目同名条目以及与原表编号不同但标题重复的新增条目会被跳过。
func PlanImport(data *model.Data, items []Item, skipDuplicateTitle bool) (*ImportPlan, error) {
	if data == nil {
		return nil, errors.New("当前数据为空")
	}
	tasks := data.Tasks
	effIDs := make([]string, len(tasks))
	effFromNote := make([]bool, len(tasks))
	byID := make(map[string][]int, len(tasks))
	byTitle := make(map[string][]int, len(tasks))
	unnumberedByTitle := make(map[string][]int, len(tasks))

	for i := range tasks {
		t := &tasks[i]
		project := t.ProjectID
		title := titleKey(t.Title)
		if title != "" {
			key := projectKey(project, title)
			byTitle[key] = append(byTitle[key], i)
		}
		if id, fromNote := effectiveSourceID(*t); id != "" {
			effIDs[i] = id
			effFromNote[i] = fromNote
			key := projectKey(project, sourceIDKey(id))
			byID[key] = append(byID[key], i)
		} else if title != "" {
			key := projectKey(project, title)
			unnumberedByTitle[key] = append(unnumberedByTitle[key], i)
		}
	}

	plan := &ImportPlan{Entries: make([]Entry, 0, len(items))}
	seenTitle := make(map[string]struct{}, len(items))
	seenSourceID := make(map[string]struct{}, len(items))
	claimedTask := make(map[string]struct{}, len(items))

	addEntry := func(entry Entry) {
		plan.Entries = append(plan.Entries, entry)
		switch entry.Kind {
		case EntryNew:
			plan.New++
		case EntryChanged:
			plan.Changed++
			if entry.Changes.Status {
				plan.StatusChanged++
			}
		case EntrySame:
			plan.Same++
		case EntryConflict:
			plan.Conflict++
		case EntryDuplicate:
			plan.Duplicate++
		}
	}

	for _, item := range items {
		item.Title = strings.TrimSpace(item.Title)
		if item.Title == "" {
			continue
		}
		project := item.ProjectID
		tKey := projectKey(project, titleKey(item.Title))
		idKey := ""
		if strings.TrimSpace(item.SourceID) != "" {
			idKey = projectKey(project, sourceIDKey(item.SourceID))
		}

		// 原表内同项目同名条目：开启去重时只保留第一条。
		if skipDuplicateTitle {
			if _, exists := seenTitle[tKey]; exists {
				addEntry(Entry{Item: item, Kind: EntryDuplicate, Conflict: "标题重复，已跳过"})
				continue
			}
		}
		seenTitle[tKey] = struct{}{}

		// 原表内同一编号出现在多行：编号唯一标识任务，不猜测合并。
		if idKey != "" {
			if _, exists := seenSourceID[idKey]; exists {
				addEntry(Entry{Item: item, Kind: EntryConflict, Conflict: "原表编号重复，已跳过"})
				continue
			}
			seenSourceID[idKey] = struct{}{}
		}

		target := -1
		matchBy := ""
		conflict := ""

		if idKey != "" {
			ids := byID[idKey]
			switch len(ids) {
			case 0:
				// 编号未命中时，仅回退到没有编号的本地任务做保守标题匹配。
				cands := unnumberedByTitle[tKey]
				switch len(cands) {
				case 0:
				case 1:
					target = cands[0]
					matchBy = MatchTitle
				default:
					conflict = "标题匹配到多条本地任务"
				}
			case 1:
				target = ids[0]
				if fromNote := effFromNote[target]; fromNote {
					matchBy = MatchLegacyNoteID
				} else {
					matchBy = MatchSourceID
				}
				// 冲突保护：编号命中的任务标题已变，而原表标题仍命中另一条本地任务。
				if target >= 0 && titleKey(tasks[target].Title) != titleKey(item.Title) && len(byTitle[tKey]) > 0 {
					conflict = "原表编号与标题分别匹配不同本地任务"
				}
			default:
				conflict = "原表编号匹配到多条本地任务"
			}
		} else {
			cands := byTitle[tKey]
			switch len(cands) {
			case 0:
			case 1:
				target = cands[0]
				matchBy = MatchTitle
			default:
				conflict = "标题匹配到多条本地任务"
			}
		}

		if conflict != "" {
			addEntry(Entry{Item: item, Kind: EntryConflict, TaskID: taskIDAt(tasks, target), MatchBy: matchBy, Conflict: conflict})
			continue
		}

		if target >= 0 {
			taskID := tasks[target].ID
			if _, claimed := claimedTask[taskID]; claimed {
				addEntry(Entry{Item: item, Kind: EntryConflict, TaskID: taskID, MatchBy: matchBy, Conflict: "多条原表记录匹配同一本地任务"})
				continue
			}
			claimedTask[taskID] = struct{}{}
			changes := diffTask(tasks[target], item)
			entry := Entry{Item: item, TaskID: taskID, MatchBy: matchBy, Changes: changes}
			if changes.Any() {
				entry.Kind = EntryChanged
			} else {
				entry.Kind = EntrySame
			}
			addEntry(entry)
			continue
		}

		// 新增条目：沿用“自动跳过重复标题”选项，避免给已有编号任务再塞一条同名任务。
		if skipDuplicateTitle && len(byTitle[tKey]) > 0 {
			addEntry(Entry{Item: item, Kind: EntryDuplicate, Conflict: "标题与已有任务重复，已跳过"})
			continue
		}
		addEntry(Entry{Item: item, Kind: EntryNew})
	}
	return plan, nil
}

func taskIDAt(tasks []model.Task, index int) string {
	if index < 0 || index >= len(tasks) {
		return ""
	}
	return tasks[index].ID
}

// overwriteTask 只把原表可提供的字段写入任务，保留子任务、链接、发布说明、置顶等本地字段。
func overwriteTask(task *model.Task, item Item, now time.Time) {
	if task.SourceID == "" {
		if legacy := legacySourceID(task.Note); legacy != "" {
			task.SourceID = legacy
		}
	}
	if task.Version == "" {
		if legacy := legacyVersion(task.Note); legacy != "" {
			task.Version = legacy
		}
	}
	task.Title = strings.TrimSpace(item.Title)
	if !item.missingType && item.Type.Valid() {
		task.Type = item.Type
	}
	if item.Note != "" {
		task.Note = item.Note
	}
	if id := strings.TrimSpace(item.SourceID); id != "" {
		task.SourceID = id
	}
	if v := strings.TrimSpace(item.Version); v != "" {
		task.Version = v
	}
	if item.DueAt != nil && *item.DueAt > 0 && !sameDue(task.DueAt, item.DueAt) {
		task.SetDueAt(*item.DueAt)
	}
	syncTaskStatus(task, item, now)
}

// syncTaskStatus 仅同步状态相关字段，返回是否有改动。
func syncTaskStatus(task *model.Task, item Item, now time.Time) bool {
	if item.missingStatus || !item.Status.Valid() {
		return false
	}
	changed := false
	if item.Status == model.StatusDone {
		if task.Status != model.StatusDone {
			task.MarkDone(now)
			changed = true
		}
	} else if task.Status != model.StatusTodo {
		task.Reopen()
		changed = true
	}
	if item.SourceStatus != "" && task.SourceStatus != item.SourceStatus {
		task.SourceStatus = item.SourceStatus
		changed = true
	}
	return changed
}

// ApplyPlan 按计划与选项把增量导入应用到数据副本，不修改原数据。
// 默认（ModeKeepLocal / ModeAddOnly 且未勾选覆盖）不会改动任何已有本地任务。
func ApplyPlan(data *model.Data, plan *ImportPlan, options ApplyOptions) (*model.Data, ApplyResult, error) {
	var result ApplyResult
	if data == nil {
		return nil, result, errors.New("当前数据为空")
	}
	if plan == nil {
		return nil, result, errors.New("导入计划为空")
	}
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	mode := options.Mode
	if mode != ModeAddOnly && mode != ModeSyncStatus && mode != ModeKeepLocal {
		mode = ModeKeepLocal
	}
	resultData := data.Clone()
	if resultData.Tasks == nil {
		resultData.Tasks = []model.Task{}
	}
	ids := newIDAllocator(resultData, options.Now)

	for _, entry := range plan.Entries {
		switch entry.Kind {
		case EntryNew:
			if _, ok := resultData.ProjectByID(entry.Item.ProjectID); !ok {
				return nil, ApplyResult{}, fmt.Errorf("项目 %q 不存在，请先选择有效项目", entry.Item.ProjectID)
			}
			resultData.Tasks = append(resultData.Tasks, buildTask(ids.next(), entry.Item, options.Now))
			result.Added++
		case EntrySame:
			result.Unchanged++
		case EntryConflict, EntryDuplicate:
			result.Skipped++
		case EntryChanged:
			if entry.TaskID == "" {
				result.Skipped++
				continue
			}
			task, ok := resultData.TaskByID(entry.TaskID)
			if !ok {
				return nil, ApplyResult{}, fmt.Errorf("本地任务 %q 已不存在，请重新打开导入预览", entry.TaskID)
			}
			if mode != ModeAddOnly && options.Overrides[entry.TaskID] {
				overwriteTask(task, entry.Item, options.Now)
				result.Updated++
				continue
			}
			if mode == ModeSyncStatus && (entry.Changes.Status || entry.Changes.SourceStatus) {
				if syncTaskStatus(task, entry.Item, options.Now) {
					result.StatusSynced++
				} else {
					result.Skipped++
				}
				continue
			}
			result.Skipped++
		default:
			result.Skipped++
		}
	}
	if err := resultData.Validate(); err != nil {
		return nil, ApplyResult{}, fmt.Errorf("导入数据校验失败：%w", err)
	}
	return resultData, result, nil
}

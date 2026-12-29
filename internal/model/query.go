package model

import (
	"sort"
	"strings"
	"time"
)

// TypeAll 仅用于筛选条件，表示“全部类型”，不是合法的任务类型。
const TypeAll TaskType = "all"

// View 主界面 / 抽屉的列表视图。
type View string

const (
	ViewTodo    View = "todo"    // 全部待办
	ViewUrgent  View = "urgent"  // 即将到期：待办中 1 小时内到期或已逾期的需求
	ViewDone    View = "done"    // 已完成归档
	ViewProject View = "project" // 项目卷宗：指定 ProjectID 下的待办
)

// Filter 列表筛选条件；零值等价于“全部待办、不限项目、不限类型、无关键词”。
type Filter struct {
	View      View     // 视图类型；为空时按 ViewTodo 处理
	ProjectID string   // ViewProject 时必填；其他视图下非空则进一步限定项目
	Type      TaskType // 为空或 TypeAll 时不过滤类型
	Query     string   // 关键词，去除首尾空白后不区分大小写匹配标题与备注
}

// IsUrgent 判断任务是否为“即将到期”：待办且提醒时间在 1 小时内（含已逾期）。
func (t Task) IsUrgent(now time.Time) bool {
	if t.Status != StatusTodo || t.DueAt == nil {
		return false
	}
	return *t.DueAt <= now.Add(time.Hour).UnixMilli()
}

// IsOverdue 判断任务是否已逾期：待办且提醒时间早于 now。
func (t Task) IsOverdue(now time.Time) bool {
	if t.Status != StatusTodo || t.DueAt == nil {
		return false
	}
	return *t.DueAt < now.UnixMilli()
}

// NeedsReminder 判断任务此刻是否应触发到点提醒：
// status == todo && !reminded && dueAt != nil && dueAt <= now。
func (t Task) NeedsReminder(now time.Time) bool {
	if t.Status != StatusTodo || t.Reminded || t.DueAt == nil {
		return false
	}
	return *t.DueAt <= now.UnixMilli()
}

// TodoLess 定义待办排序规则：
// 置顶优先，其后为进行中、待验证，组内按提醒时间排序；
// 其余任务有提醒时间的排在前面并按 dueAt 升序（已逾期自然靠前）；
// 无提醒时间的排在后面并按创建时间倒序；
// 其余情况依次按创建时间倒序、ID 倒序作为确定性兜底。
func TodoLess(a, b Task) bool {
	if a.Pinned != b.Pinned {
		return a.Pinned
	}
	if a.Pinned && a.PinOrder != b.PinOrder {
		return a.PinOrder < b.PinOrder
	}
	if !a.Pinned && a.Stage != b.Stage {
		return a.Stage == StageDoing || b.Stage == StageTodo
	}
	switch {
	case a.DueAt != nil && b.DueAt != nil:
		if *a.DueAt != *b.DueAt {
			return *a.DueAt < *b.DueAt
		}
	case a.DueAt != nil:
		return true
	case b.DueAt != nil:
		return false
	}
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt > b.CreatedAt
	}
	return a.ID > b.ID
}

// DoneLess 定义已完成列表排序规则：完成时间倒序，
// 其余依次按创建时间倒序、ID 倒序作为确定性兜底。
func DoneLess(a, b Task) bool {
	var ac, bc int64
	if a.CompletedAt != nil {
		ac = *a.CompletedAt
	}
	if b.CompletedAt != nil {
		bc = *b.CompletedAt
	}
	if ac != bc {
		return ac > bc
	}
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt > b.CreatedAt
	}
	return a.ID > b.ID
}

// SortTodos 返回按待办规则排序后的新切片，不修改入参，也不做状态过滤。
func SortTodos(tasks []Task) []Task {
	out := append([]Task(nil), tasks...)
	sort.SliceStable(out, func(i, j int) bool {
		return TodoLess(out[i], out[j])
	})
	return out
}

// SortDone 返回按完成时间倒序排列的新切片，不修改入参，也不做状态过滤。
func SortDone(tasks []Task) []Task {
	out := append([]Task(nil), tasks...)
	sort.SliceStable(out, func(i, j int) bool {
		return DoneLess(out[i], out[j])
	})
	return out
}

// FilterTasks 按视图、项目、类型与关键词筛选任务，并返回排好序的副本。
// 待办类视图按 TodoLess 排序，已完成视图按 DoneLess 排序；
// 返回的元素是任务值的副本，修改返回值不会回写原切片，需要变更时请用 Data.TaskByID 定位原任务。
func FilterTasks(tasks []Task, f Filter, now time.Time) []Task {
	view := f.View
	if view == "" {
		view = ViewTodo
	}
	switch view {
	case ViewTodo, ViewUrgent, ViewDone, ViewProject:
	default:
		return []Task{}
	}

	query := strings.ToLower(strings.TrimSpace(f.Query))
	typeFilter := f.Type
	if typeFilter == TypeAll {
		typeFilter = ""
	}

	out := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		switch view {
		case ViewTodo:
			if t.Status != StatusTodo {
				continue
			}
		case ViewUrgent:
			if !t.IsUrgent(now) {
				continue
			}
		case ViewDone:
			if t.Status != StatusDone {
				continue
			}
		case ViewProject:
			if f.ProjectID == "" || t.Status != StatusTodo || t.ProjectID != f.ProjectID {
				continue
			}
		}
		// 非项目视图下，ProjectID 作为额外的项目限定条件。
		if view != ViewProject && f.ProjectID != "" && t.ProjectID != f.ProjectID {
			continue
		}
		if typeFilter != "" && t.Type != typeFilter {
			continue
		}
		if query != "" {
			titleHit := strings.Contains(strings.ToLower(t.Title), query)
			noteHit := strings.Contains(strings.ToLower(t.Note), query)
			if !titleHit && !noteHit && !strings.Contains(strings.ToLower(t.SourceStatus), query) && !t.matchesWork(query) {
				continue
			}
		}
		out = append(out, t.Clone())
	}

	if view == ViewDone {
		sort.SliceStable(out, func(i, j int) bool {
			return DoneLess(out[i], out[j])
		})
	} else {
		sort.SliceStable(out, func(i, j int) bool {
			return TodoLess(out[i], out[j])
		})
	}
	return out
}

// FilterTasks 对 Data.Tasks 应用筛选，是 FilterTasks 的便捷方法。
func (d *Data) FilterTasks(f Filter, now time.Time) []Task {
	if d == nil {
		return []Task{}
	}
	return FilterTasks(d.Tasks, f, now)
}

// Counts 各视图与项目的待办统计。
type Counts struct {
	Todo     int            // 全部待办数
	Done     int            // 已完成数
	Urgent   int            // 即将到期数（1 小时内到期或已逾期）
	Projects map[string]int // 每个项目下的待办数；d.Projects 中的项目即使为 0 也会出现
}

// Counts 统计待办、已完成、即将到期数量以及各项目待办数量。
func (d *Data) Counts(now time.Time) Counts {
	c := Counts{Projects: map[string]int{}}
	if d == nil {
		return c
	}
	for _, p := range d.Projects {
		c.Projects[p.ID] = 0
	}
	for i := range d.Tasks {
		t := &d.Tasks[i]
		switch t.Status {
		case StatusDone:
			c.Done++
		case StatusTodo:
			c.Todo++
			c.Projects[t.ProjectID]++
			if t.IsUrgent(now) {
				c.Urgent++
			}
		}
	}
	return c
}

// DueReminders 返回到点且尚未提醒的待办（status == todo、!reminded、dueAt <= now），
// 按待办排序规则排列（即逾期最久的排在最前），用于重启 / 休眠唤醒后的补提醒汇总。
// 返回的元素是任务值的副本。
func DueReminders(tasks []Task, now time.Time) []Task {
	out := make([]Task, 0)
	for _, t := range tasks {
		if t.NeedsReminder(now) {
			out = append(out, t.Clone())
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return TodoLess(out[i], out[j])
	})
	return out
}

// DueReminders 对 Data.Tasks 计算待补提醒任务，是 DueReminders 的便捷方法。
func (d *Data) DueReminders(now time.Time) []Task {
	if d == nil {
		return []Task{}
	}
	return DueReminders(d.Tasks, now)
}

// TodoGroup 主界面待办列表的时间分组。
type TodoGroup int

const (
	GroupPinned TodoGroup = iota // 置顶（无论原提醒时间归属，始终排在列表最前）
	GroupDoing
	GroupVerify
	GroupOverdueToday // 已逾期 & 今天到期
	GroupUpcoming     // 近期排期（明天及以后）
	GroupPool         // 需求池（未设提醒时间）
)

// TodoGroupCount 时间分组数量。
const TodoGroupCount = 6

// GroupOf 返回任务归属的时间分组。
// 置顶任务归入 GroupPinned；其余按 now 所在时区的自然日划分：
// 提醒时间早于次日 0 点（含逾期与今天）归入 GroupOverdueToday，
// 明天及以后归入 GroupUpcoming，未设提醒时间归入 GroupPool。
func GroupOf(t Task, now time.Time) TodoGroup {
	if t.Pinned {
		return GroupPinned
	}
	switch t.Stage {
	case StageDoing:
		return GroupDoing
	case StageVerify:
		return GroupVerify
	}
	if t.DueAt == nil {
		return GroupPool
	}
	y, m, d := now.Date()
	tomorrow := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
	if *t.DueAt < tomorrow.UnixMilli() {
		return GroupOverdueToday
	}
	return GroupUpcoming
}

// GroupTodos 按置顶、开发阶段和提醒时间分组，
// 组内按 TodoLess 排序；每个分组都会返回非 nil 切片。
func GroupTodos(tasks []Task, now time.Time) [TodoGroupCount][]Task {
	var groups [TodoGroupCount][]Task
	for i := range groups {
		groups[i] = []Task{}
	}
	for _, t := range SortTodos(tasks) {
		g := GroupOf(t, now)
		groups[g] = append(groups[g], t.Clone())
	}
	return groups
}

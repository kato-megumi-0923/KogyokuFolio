package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TaskType 需求类型，取值与文档 schema 一致。
type TaskType string

const (
	TypeFeat TaskType = "feat" // 新功能
	TypeBug  TaskType = "bug"  // Bug 修复
	TypeOpt  TaskType = "opt"  // 体验优化
)

// Valid 判断需求类型是否为受支持的取值。
func (t TaskType) Valid() bool {
	switch t {
	case TypeFeat, TypeBug, TypeOpt:
		return true
	default:
		return false
	}
}

// Label 返回需求类型的展示名称（Bug 保留英文，与原型保持一致）。
func (t TaskType) Label() string {
	switch t {
	case TypeBug:
		return "Bug"
	case TypeOpt:
		return "优化"
	case TypeFeat:
		return "功能"
	default:
		return string(t)
	}
}

// TaskStatus 任务状态。
type TaskStatus string

const (
	StatusTodo TaskStatus = "todo" // 待办
	StatusDone TaskStatus = "done" // 已完成
)

// Valid 判断任务状态是否为受支持的取值。
func (s TaskStatus) Valid() bool {
	return s == StatusTodo || s == StatusDone
}

// Subtask 是需求下的一个验收项。
type Subtask struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type Stage string

const (
	StageTodo   Stage = ""
	StageDoing  Stage = "doing"
	StageVerify Stage = "verify"
)

func (s Stage) Label() string {
	switch s {
	case StageDoing:
		return "进行中"
	case StageVerify:
		return "待验证"
	default:
		return "待办"
	}
}

// Task 使用毫秒时间戳，未设置的 DueAt 与 CompletedAt 序列化为 null。
type Task struct {
	Stage        Stage      `json:"stage,omitempty"`
	Version      string     `json:"version,omitempty"`
	ReleaseNote  string     `json:"release_note,omitempty"`
	SourceID     string     `json:"source_id,omitempty"`
	Subtasks     []Subtask  `json:"subtasks,omitempty"`
	Links        []string   `json:"links,omitempty"`
	PinOrder     int        `json:"pin_order,omitempty"`
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	ProjectID    string     `json:"project_id"`
	Type         TaskType   `json:"type"`
	Note         string     `json:"note"`
	Status       TaskStatus `json:"status"`
	SourceStatus string     `json:"source_status,omitempty"` // 导入时的原始状态，不随完成或撤回改写
	Pinned       bool       `json:"pinned"`                  // 是否置顶：在所有待办视图与浮窗抽屉中优先排在最前
	DueAt        *int64     `json:"due_at"`
	Reminded     bool       `json:"reminded"`
	CreatedAt    int64      `json:"created_at"`
	CompletedAt  *int64     `json:"completed_at"`
}

// NewTaskID 根据当前时间生成任务 ID，形如 t_1735238400000。
func NewTaskID(now time.Time) string {
	return "t_" + strconv.FormatInt(now.UnixMilli(), 10)
}

// NewTask 构造一条待办任务（不会自动加入 Data.Tasks）。
// 标题会去除首尾空白；未知类型回退为 feat；其余字段使用 schema 默认值。
func NewTask(id, title, projectID string, typ TaskType, now time.Time) Task {
	if !typ.Valid() {
		typ = TypeFeat
	}
	return Task{
		ID:        id,
		Title:     strings.TrimSpace(title),
		ProjectID: projectID,
		Type:      typ,
		Note:      "",
		Status:    StatusTodo,
		DueAt:     nil,
		Reminded:  false,
		CreatedAt: now.UnixMilli(),
	}
}

// Clone 返回任务的深拷贝（时间戳指针不与原任务共享）。
func (t Task) Clone() Task {
	cp := t
	cp.Subtasks = slices.Clone(t.Subtasks)
	cp.Links = slices.Clone(t.Links)
	cp.DueAt = cloneMillis(t.DueAt)
	cp.CompletedAt = cloneMillis(t.CompletedAt)
	return cp
}

// IsDone 判断任务是否已完成。
func (t Task) IsDone() bool {
	return t.Status == StatusDone
}

// DueTime 返回提醒时间；未设置时第二个返回值为 false。
func (t Task) DueTime() (time.Time, bool) {
	if t.DueAt == nil {
		return time.Time{}, false
	}
	return time.UnixMilli(*t.DueAt), true
}

// SetDueAt 设置提醒时间（毫秒时间戳），并重新武装提醒标记。
// ms <= 0 等价于清除提醒时间。
func (t *Task) SetDueAt(ms int64) {
	if ms <= 0 {
		t.ClearDue()
		return
	}
	v := ms
	t.DueAt = &v
	t.Reminded = false
}

// SetDue 按 time.Time 设置提醒时间，并重新武装提醒标记。
func (t *Task) SetDue(at time.Time) {
	t.SetDueAt(at.UnixMilli())
}

// ClearDue 清除提醒时间，同时复位提醒标记。
func (t *Task) ClearDue() {
	t.DueAt = nil
	t.Reminded = false
}

// MarkDone 将任务标记为已完成并记录完成时间；置顶仅用于待办排序，完成时一并取消。
func (t *Task) MarkDone(at time.Time) {
	v := at.UnixMilli()
	t.Status = StatusDone
	t.Pinned = false
	t.PinOrder = 0
	t.Stage = StageTodo
	t.CompletedAt = &v
}

// Reopen 将已完成任务撤回为待办，并清空完成时间。
func (t *Task) Reopen() {
	t.Status = StatusTodo
	t.CompletedAt = nil
}

// Validate 校验任务自身的字段约束（不检查项目引用与 ID 唯一性，那由 Data.Validate 负责）。
func (t Task) Validate() error {
	if t.Stage != StageTodo && t.Stage != StageDoing && t.Stage != StageVerify {
		return fmt.Errorf("任务 %q 的阶段无效", t.ID)
	}
	for _, sub := range t.Subtasks {
		if strings.TrimSpace(sub.Title) == "" {
			return fmt.Errorf("子任务不能为空")
		}
	}
	if strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("任务 ID 不能为空")
	}
	if strings.TrimSpace(t.Title) == "" {
		return fmt.Errorf("任务 %q 的标题不能为空", t.ID)
	}
	if strings.TrimSpace(t.ProjectID) == "" {
		return fmt.Errorf("任务 %q 的项目 ID 不能为空", t.ID)
	}
	if !t.Type.Valid() {
		return fmt.Errorf("任务 %q 的类型无效: %q（可选 feat / bug / opt）", t.ID, t.Type)
	}
	if !t.Status.Valid() {
		return fmt.Errorf("任务 %q 的状态无效: %q（可选 todo / done）", t.ID, t.Status)
	}
	if t.CreatedAt <= 0 {
		return fmt.Errorf("任务 %q 的 created_at 必须为正整数毫秒时间戳", t.ID)
	}
	if t.DueAt != nil && *t.DueAt <= 0 {
		return fmt.Errorf("任务 %q 的 due_at 必须为正整数毫秒时间戳或 null", t.ID)
	}
	switch t.Status {
	case StatusDone:
		if t.CompletedAt == nil || *t.CompletedAt <= 0 {
			return fmt.Errorf("已完成任务 %q 必须带有正整数毫秒时间戳 completed_at", t.ID)
		}
	case StatusTodo:
		if t.CompletedAt != nil {
			return fmt.Errorf("未完成任务 %q 不应带有 completed_at", t.ID)
		}
	}
	return nil
}

// cloneMillis 深拷贝毫秒时间戳指针。
func cloneMillis(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

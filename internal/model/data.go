package model

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CurrentSchemaVersion 当前支持的数据文件 schema 版本。
const CurrentSchemaVersion = 1

// 默认项目 ID，与文档 schema 保持一致。
const (
	ProjectKogyokuBox   = "kogyokubox"   // 小玉工具箱
	ProjectKogyokuFolio = "kogyokufolio" // 小玉云笈
	ProjectMisc         = "misc"         // 日常杂项
)

// Project 表示一个项目卷宗。
type Project struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// DefaultProjects 返回默认的三个项目卷宗；每次调用都会返回新的切片，可安全修改。
func DefaultProjects() []Project {
	return []Project{
		{ID: ProjectKogyokuBox, Name: "小玉工具箱", Color: "#bd354b"},
		{ID: ProjectKogyokuFolio, Name: "小玉云笈", Color: "#2d6ab3"},
		{ID: ProjectMisc, Name: "日常杂项", Color: "#a5661b"},
	}
}

// Validate 校验项目字段是否合法。
func (p Project) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("项目 ID 不能为空")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("项目 %q 的名称不能为空", p.ID)
	}
	if !isHexColor(p.Color) {
		return fmt.Errorf("项目 %q 的颜色格式无效: %q（应为 #RRGGBB）", p.ID, p.Color)
	}
	return nil
}

// Data 是 data.json 的完整内存模型。
type Data struct {
	SchemaVersion int       `json:"schema_version"`
	Settings      Settings  `json:"settings"`
	Projects      []Project `json:"projects"`
	Tasks         []Task    `json:"tasks"`
}

// DefaultData 返回首次启动时写入的默认数据。
func DefaultData() *Data {
	return &Data{
		SchemaVersion: CurrentSchemaVersion,
		Settings:      DefaultSettings(),
		Projects:      DefaultProjects(),
		Tasks:         []Task{},
	}
}

// Validate 校验整份数据：schema 版本、设置、项目、任务及引用关系。
func (d *Data) Validate() error {
	if d == nil {
		return errors.New("数据为空")
	}
	if d.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf("schema_version 不受支持: %d（当前支持 %d）", d.SchemaVersion, CurrentSchemaVersion)
	}
	if err := d.Settings.Validate(); err != nil {
		return err
	}
	if len(d.Projects) == 0 {
		return errors.New("至少需要保留一个项目")
	}
	projectIDs := make(map[string]struct{}, len(d.Projects))
	projectNames := make(map[string]struct{}, len(d.Projects))
	for i, p := range d.Projects {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("projects[%d]: %w", i, err)
		}
		if _, dup := projectIDs[p.ID]; dup {
			return fmt.Errorf("项目 ID 重复: %q", p.ID)
		}
		if _, dup := projectNames[p.Name]; dup {
			return fmt.Errorf("项目名称重复: %q", p.Name)
		}
		projectIDs[p.ID] = struct{}{}
		projectNames[p.Name] = struct{}{}
	}
	taskIDs := make(map[string]struct{}, len(d.Tasks))
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if err := t.Validate(); err != nil {
			return fmt.Errorf("tasks[%d]: %w", i, err)
		}
		if _, dup := taskIDs[t.ID]; dup {
			return fmt.Errorf("任务 ID 重复: %q", t.ID)
		}
		if _, ok := projectIDs[t.ProjectID]; !ok {
			return fmt.Errorf("tasks[%d]: 任务 %q 引用了不存在的项目 %q", i, t.ID, t.ProjectID)
		}
		taskIDs[t.ID] = struct{}{}
	}
	return nil
}

// Clone 返回数据的深拷贝；nil 接收者返回 nil。
func (d *Data) Clone() *Data {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Projects = append([]Project{}, d.Projects...)
	cp.Tasks = make([]Task, len(d.Tasks))
	for i := range d.Tasks {
		cp.Tasks[i] = d.Tasks[i].Clone()
	}
	return &cp
}

// ProjectByID 按 ID 查找项目。
func (d *Data) ProjectByID(id string) (Project, bool) {
	if d == nil {
		return Project{}, false
	}
	for _, p := range d.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

// ProjectName 返回项目 ID 对应的名称；找不到时返回空字符串。
func (d *Data) ProjectName(id string) string {
	p, ok := d.ProjectByID(id)
	if !ok {
		return ""
	}
	return p.Name
}

// TaskByID 按 ID 查找任务，返回指向 Data.Tasks 中元素的指针；
// 追加或删除任务后该指针可能失效，需要重新查找。
func (d *Data) TaskByID(id string) (*Task, bool) {
	if d == nil {
		return nil, false
	}
	for i := range d.Tasks {
		if d.Tasks[i].ID == id {
			return &d.Tasks[i], true
		}
	}
	return nil, false
}

// NextTaskID 基于当前时间生成一个不与现有任务冲突的任务 ID。
// 若同一毫秒已被占用，则顺延毫秒数，保证在一次导入 / 批量录入中 ID 唯一。
func (d *Data) NextTaskID(now time.Time) string {
	base := now.UnixMilli()
	if base <= 0 {
		base = 1
	}
	var used map[string]struct{}
	if d != nil && len(d.Tasks) > 0 {
		used = make(map[string]struct{}, len(d.Tasks))
		for i := range d.Tasks {
			used[d.Tasks[i].ID] = struct{}{}
		}
	}
	for ms := base; ; ms++ {
		id := "t_" + strconv.FormatInt(ms, 10)
		if _, exists := used[id]; !exists {
			return id
		}
	}
}

// isHexColor 判断是否为 #RRGGBB 格式的颜色值。
func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

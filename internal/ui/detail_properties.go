package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// 属性沿标题左缘排列，仅在悬停或展开时显示底色。
func (a *App) detailProperties(t model.Task) {
	p := a.pal
	property := func(label, value string, glyph *ui.SVG, fg s.Color, opts []popOption) {
		open := ui.NewSignal(false)
		anchor := motionButton().Label(label).Style(s.Height(24), s.Radius(6), s.Padding(0, 5), s.Gap(5),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(p.surface))).OnClick(func() { open.Set(!open.Peek()) })
		anchor.Children(func() {
			if glyph == nil {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(fg))
			} else {
				ui.Icon(glyph).Style(s.Width(12), s.Height(12), s.TextColor(fg))
			}
			ui.Text(value).Style(s.MaxWidth(134), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(11.5), s.TextColor(p.muted))
			ui.Icon(iconChevron).Style(s.Width(9), s.Height(9), s.TextColor(p.muted))
		})
		for i, opt := range opts {
			opts[i].Action = func() { open.Set(false); opt.Action() }
		}
		a.showOptionPopover(anchor, open, 158, opts)
	}
	custom := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center), s.Wrap(true)).Children(func() {
		var projects, types, reminders []popOption
		for _, project := range a.data.Projects {
			projects = append(projects, popOption{project.Name, t.ProjectID == project.ID, func() {
				a.editDetail(t.ID, func(v *model.Task) { v.ProjectID = project.ID })
			}})
		}
		property("修改项目", a.projectName(t.ProjectID), nil, a.projectColor(t.ProjectID), projects)
		for _, typ := range composerTypeChoices {
			types = append(types, popOption{typ.Label, typ.Value == t.Type, func() {
				a.editDetail(t.ID, func(v *model.Task) { v.Type = typ.Value })
			}})
		}
		property("修改类型", t.Type.Label(), iconTag, p.muted, types)
		if t.IsDone() {
			if t.CompletedAt != nil {
				ui.Text("完成于 "+formatClockMinute(*t.CompletedAt, a.now())).Style(s.FontSize(11.5), s.TextColor(p.success))
			}
		} else {
			for _, choice := range dueChoices {
				reminders = append(reminders, popOption{choice.Label, t.DueAt == nil && choice.Key == "none", func() {
					if choice.Key == "custom" {
						custom.Set(true)
						return
					}
					a.editDetail(t.ID, func(v *model.Task) {
						if due := resolveDue(choice.Key, nil, a.now()); due != nil {
							v.SetDue(*due)
						} else {
							v.ClearDue()
						}
					})
				}})
			}
			value, fg := "未设提醒", p.muted
			if due, ok := t.DueTime(); ok {
				value, fg = formatDueDate(due, a.now()), p.accent
			}
			property("修改提醒", value, iconClock, fg, reminders)
			var stages []popOption
			for _, v := range developmentStages {
				stages = append(stages, popOption{v.Label(), v == t.Stage, func() { a.editDetail(t.ID, func(task *model.Task) { task.Stage = v }) }})
			}
			property("修改阶段", t.Stage.Label(), nil, p.accent, stages)
		}
		ver := t.Version
		if ver == "" {
			ver = "未排期"
		}
		motionButton().Label("安排版本").Style(s.Height(24), s.Padding(0, 6), s.Radius(6), s.Background(p.accentSoft), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.hover))).Children(func() {
			ui.Text(ver).Style(s.FontSize(11.5), s.TextColor(p.accent), s.MaxWidth(112), s.SingleLine(true), s.Ellipsis("…"))
		}).OnClick(func() { a.openPlan([]string{t.ID}) })
		if t.SourceStatus != "" && t.SourceStatus != "待办" && t.SourceStatus != "未完成" {
			ui.Text("原表："+t.SourceStatus).Style(s.FontSize(11), s.TextColor(p.muted), s.MaxWidth(140), s.SingleLine(true), s.Ellipsis("…")).Tooltip(t.SourceStatus)
		}
	})
	ui.Show(custom, func() {
		when, ok := t.DueTime()
		if !ok {
			when = a.now().Add(time.Hour)
		}
		value := ui.NewSignal(when.Truncate(time.Minute))
		a.duePicker(value, func() {
			if chosen := value.Peek(); !chosen.IsZero() {
				a.editDetail(t.ID, func(v *model.Task) { v.SetDue(chosen.Truncate(time.Minute)) })
			}
		}, func() { custom.Set(false) })
	})
}

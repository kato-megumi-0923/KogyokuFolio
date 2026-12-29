package ui

import (
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

var (
	detailBackdropMotion = &ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true, ExitDuration: 160 * time.Millisecond, ExitEase: ui.CubicBezier(.4, 0, 1, 1),
	}
	detailPanelMotion = &ui.Transition{
		Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:      true, Opacity: true, ExitDuration: 170 * time.Millisecond, ExitEase: ui.CubicBezier(.4, 0, 1, 1),
	}
	iconTrash = icon.Must("trash-2")
	iconTag   = icon.Must("tag")
)

func (a *App) openDetailCard(id string) {
	if _, ok := a.data.TaskByID(id); !ok {
		return
	}
	a.closePopovers()
	a.detailID = id
	switch {
	case a.readOnly || a.store == nil:
		a.detailSave.Set("仅本次使用")
	case a.dirty:
		a.detailSave.Set("未保存")
	default:
		a.detailSave.Set("已保存")
	}
	a.detailOpen.Set(true)
}

func (a *App) detailDialog() {
	ui.Watch(a.detailOpen.Get, func(open, _ bool) {
		if !open {
			if a.dirty {
				a.saveNow()
			}
			a.invalidate() // 更新标题和备注命中的搜索结果。
		}
	})
	ui.DialogBase(a.detailOpen, func(back, panel ui.Element) {
		id := a.detailID
		if _, ok := a.data.TaskByID(id); !ok {
			return
		}
		dim := s.RGBA(22, 20, 32, .16)
		if a.dark {
			dim = s.RGBA(0, 0, 0, .38)
		}
		back.Style(s.Background(dim), ui.Animate(detailBackdropMotion), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
		// 在列表上使用不透明纸面，避免底层文字在标题和备注之间留下色块。
		title := ui.NewMemo(func() string {
			a.rev.Get()
			if current, ok := a.data.TaskByID(id); ok {
				return current.Title
			}
			return ""
		})
		panel.Label(func() string { return "需求详情：" + title.Get() }).Style(
			s.Width(560), s.MaxHeight(s.Percent(92)), s.Padding(20, 22, 14), s.Gap(14),
			s.Radius(20), s.BorderWidth(1), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				a.rev.Get()
				return s.Of(s.Background(a.pal.paper), s.BorderColor(a.pal.lineSubtle), s.Shadow(a.pal.popShadow))
			}),
			ui.Animate(detailPanelMotion), s.Enter(s.Opacity(0), s.Translate(0, 10), s.Scale(.975)),
			s.Exit(s.Opacity(0), s.Translate(0, 6), s.Scale(.985)),
		).Children(func() {
			ui.DynamicOn(func() bool { a.rev.Get(); return a.dark }, func(bool) {
				if task, ok := a.data.TaskByID(id); ok {
					a.detailBody(task.Clone(), title)
				}
			})
		})
	})
}

// 只刷新头部属性和底部操作，保留两个文本框的选区、撤销历史和输入法状态。
func (a *App) detailBody(task model.Task, title *ui.Memo[string]) {
	p := a.pal
	draft := ui.NewSignal(task.Title)
	ui.Watch(title.Get, func(value, _ string) { draft.Set(value) })
	// 标题失焦会在鼠标按下时保存。此时不能卸载刚按下的属性按钮，否则收不到松手。
	properties := ui.NewMemo(func() string {
		a.rev.Get()
		if v, ok := a.data.TaskByID(task.ID); ok {
			meta := *v
			meta.Title = ""
			return taskDisplayVersion(meta)
		}
		return ""
	})
	refresh := func(draw func(model.Task)) {
		ui.Dynamic(func() {
			properties.Get()
			if current, ok := a.data.TaskByID(task.ID); ok {
				draw(current.Clone())
			}
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10), s.NoShrink(true)).Children(func() {
		refresh(func(t model.Task) {
			label, edge, fill := "标记完成", p.muted.Alpha(.52), s.Transparent
			if t.IsDone() {
				label, edge, fill = "撤回到待办", p.success, p.success
			}
			check := motionButton().Label(label).Style(s.Margin(5, 0, 0, 0), s.Width(20), s.Height(20), s.Radius(10),
				s.BorderWidth(1.5), s.BorderColor(edge), s.Background(fill), s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(p.accent)))
			check.Children(func() {
				if t.IsDone() {
					ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(s.Hex("#ffffff")))
				}
			})
			check.Tooltip(label).OnClick(func() {
				a.editDetail(t.ID, func(v *model.Task) {
					if v.IsDone() {
						v.Reopen()
					} else {
						v.MarkDone(a.now())
					}
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			a.detailTitle(task.ID, draft)
			refresh(a.detailProperties)
		})
		motionButton().Key("detail-close").Label("关闭详情").Style(s.Width(29), s.Height(29), s.Radius(15),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(p.surface))).Children(func() {
			ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
		}).Tooltip("关闭（Esc）").OnClick(func() { a.detailOpen.Set(false) })
	})
	dividerEl(p.lineSubtle, 0, 0)
	a.detailNoteEditor(task, title, draft)
	refresh(a.detailFooter)
}

func (a *App) editDetail(id string, change func(*model.Task)) bool {
	d := a.data.Clone()
	if t, ok := d.TaskByID(id); ok {
		change(t)
		if a.Commit(d) {
			return true
		}
		a.detailSave.Set("保存失败")
	}
	return false
}

func (a *App) detailTitle(id string, text *ui.Signal[string]) {
	p := a.pal
	commit := func() {
		v, ok := a.data.TaskByID(id)
		if !ok || text.Peek() == v.Title {
			return
		}
		value := strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(text.Peek()))
		if value == "" {
			value = v.Title
		}
		text.Set(value)
		if value != v.Title && !a.editDetail(id, func(item *model.Task) { item.Title = value }) {
			text.Set(v.Title)
		}
	}
	field := ui.TextAreaBase(text).Lines(1, 3).Placeholder("需求标题")
	field.Label("编辑需求标题").Style(s.Width(s.Fill), s.MinHeight(30), s.Padding(1, 0), s.Overflow(s.Clip),
		s.FontSize(18), s.FontWeight(s.Semibold), s.LineHeight(1.45), s.TextColor(p.ink),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Transparent), s.Hover(s.BorderColor(p.line)), s.Focused(s.BorderColor(p.accent)))
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEnter {
			return false
		}
		a.ctx.Blur()
		return true
	})
	field.OnFocusLeave(commit)
}

func (a *App) detailNoteEditor(t model.Task, title *ui.Memo[string], draft *ui.Signal[string]) {
	p := a.pal
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Gap(9)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("备注与实现思路").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(p.ink))
			ui.Dynamic(func() {
				status := a.detailSave.Get()
				if draft.Get() != title.Get() {
					status = "编辑中…"
				}
				fg := p.muted
				if status == "保存失败" || status == "删除失败" {
					fg = p.danger
				}
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					if status == "已保存" {
						ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(p.success))
					}
					ui.Text(status).Style(s.FontSize(11), s.TextColor(fg))
				}).Tooltip("备注自动保存 · Ctrl+Enter 立即保存")
			})
		})
		note := ui.NewSignal(t.Note)
		area := ui.TextAreaBase(note).Placeholder("补充实现思路、文件路径或验收条件…").Lines(6, 11).OnSubmit(a.saveNow)
		area.Label(func() string { return "备注：" + title.Get() }).Style(s.Width(s.Fill), s.MinHeight(86), s.MaxHeight(254), s.Overflow(s.Clip),
			s.Padding(12, 14), s.Radius(12), s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(s.Transparent),
			s.Hover(s.BorderColor(p.line)), s.Focused(s.BorderColor(p.accent.Alpha(.52))), s.FontSize(13), s.LineHeight(1.6), s.TextColor(p.ink))
		area.OnChange(func() { a.updateNote(t.ID, note.Peek()) })
		area.OnFocusLeave(func() {
			if a.dirty {
				a.saveNow()
			}
		})
	})
}

func (a *App) detailFooter(t model.Task) {
	p := a.pal
	confirm := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill), s.Height(29), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Show(confirm, func() {
			ui.Text("移至最近删除？30 天内可恢复").Style(s.Grow(1), s.FontSize(12), s.TextColor(p.danger))
			a.softPillButton("确认删除", nil, p.dangerSoft, p.danger, p.danger, p.paper, func() {
				d := a.data.Clone()
				if !d.DeleteTask(t.ID) || !a.Commit(d) {
					a.detailSave.Set("删除失败")
				}
			})
			a.softPillButton("取消", nil, p.surface, p.muted, p.hover, p.ink, func() { confirm.Set(false) })
		}, func() {
			ui.Text("创建于 "+formatDueDate(time.UnixMilli(t.CreatedAt), a.now())).Style(s.Grow(1), s.FontSize(11.5), s.TextColor(p.muted))
			a.softPillButton("开发清单", nil, p.surface, p.ink, p.hover, p.accent, func() { a.openWork(t.ID) }).Tooltip("子任务、关联资料和对外更新说明")
			a.softPillButton("复制为开发任务", iconCopy, p.accentSoft, p.accent, p.hover, p.accent, func() { a.copyDevelopment([]string{t.ID}) }).Tooltip("包含备注、项目路径、关联资料与验收清单")
			if !t.IsDone() {
				label, fg := "置顶", p.muted
				if t.Pinned {
					label, fg = "取消置顶", p.accent
				}
				a.softPillButton(label, iconPin, s.Transparent, fg, p.surface, p.accent, func() {
					a.editDetail(t.ID, func(v *model.Task) { v.Pinned = !v.Pinned })
				})
			}
			a.softPillButton("删除", iconTrash, s.Transparent, p.muted, p.dangerSoft, p.danger, func() { confirm.Set(true) })
		})
	})
}

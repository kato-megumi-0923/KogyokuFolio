package ui

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
)

// 需求详情卡片的弹层动效，沿用「小玉工具箱」弹窗的克制节奏：
// 遮罩 160ms 淡入淡出，卡片 200ms 轻抬淡入、160ms 淡出，阻尼无回弹。
var (
	detailBackdropMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:      true,
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
	detailPanelMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 170 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
)

// openDetailCard 打开某条需求的详情卡片；点击卡片标题或右侧详情按钮时调用。
func (a *App) openDetailCard(id string) {
	if _, ok := a.data.TaskByID(id); !ok {
		return
	}
	a.closePopovers()
	a.detailID = id
	a.detailOpen.Set(true)
}

// detailDialog 是挂在主窗口根视图上的需求详情弹窗，点击卡片标题后以卡片形式弹出。
// 参考「小玉工具箱」详情弹窗：轻遮罩 + 液态玻璃圆角卡片 + 圆形关闭按钮 + 可滚动正文。
func (a *App) detailDialog() {
	// 弹窗关闭时立即落盘尚未触发的备注防抖（点击遮罩、Esc 或右上角关闭都会触发）。
	ui.Watch(a.detailOpen.Get, func(open bool, _ bool) {
		if !open && a.dirty {
			a.saveNow()
		}
	})
	ui.DialogBase(a.detailOpen, func(back, panel ui.Element) {
		task, ok := a.data.TaskByID(a.detailID)
		if !ok {
			back.Style(s.Background(s.Transparent), s.Padding(0))
			return
		}
		t := task.Clone()
		pal := a.pal
		material, border, shadow, dim := a.detailGlassSpec(pal)
		back.Style(
			s.Background(dim),
			ui.Animate(detailBackdropMotion),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
		)
		panel.Label("需求详情："+t.Title).Style(
			s.Width(560), s.Padding(0), s.Gap(0),
			s.Radius(20), s.BorderWidth(1), s.BorderColor(border),
			s.Overflow(s.Clip), s.Shadow(shadow),
			ui.Animate(detailPanelMotion),
			s.Enter(s.Opacity(0), s.Translate(0, 14), s.Scale(.94)),
			s.Exit(s.Opacity(0), s.Translate(0, 8), s.Scale(.97)),
		).Material(material).Children(func() {
			a.detailHeader(pal)
			a.detailBody(t, pal)
		})
	})
}

// detailGlassSpec 返回与「小玉工具箱」一致的弹窗液态玻璃外壳参数与遮罩色。
func (a *App) detailGlassSpec(pal palette) (glass.Glass, s.Color, s.BoxShadow, s.Color) {
	if a.dark {
		return glass.Glass{Style: glass.Regular, Tint: s.RGBA(22, 24, 30, 0.76), Clarity: 0.65},
			s.RGBA(255, 255, 255, 0.16),
			s.BoxShadow{X: 0, Y: 20, Blur: 52, Color: s.RGBA(0, 0, 0, 0.48)},
			s.RGBA(0, 0, 0, 0.36)
	}
	return glass.Glass{Style: glass.Regular, Tint: s.RGBA(250, 251, 255, 0.74), Clarity: 0.65},
		s.RGBA(255, 255, 255, 0.72),
		s.BoxShadow{X: 0, Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.22)},
		s.RGBA(15, 18, 28, 0.18)
}

// detailHeader 是详情卡片顶栏：左侧书卷小徽标 +「需求详情」，右侧圆形关闭按钮。
func (a *App) detailHeader(pal palette) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(54), s.NoShrink(true),
		s.Padding(0, 16, 0, 22), s.Align(s.Center), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(pal.lineSubtle),
	).Children(func() {
		ui.Box().Style(
			s.Width(28), s.Height(28), s.Radius(9), s.NoShrink(true),
			s.Background(pal.accentSoft), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(iconBook).Style(s.Width(14), s.Height(14), s.TextColor(pal.accent))
		})
		ui.Text("需求详情").Style(
			s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(pal.ink),
			s.Grow(1), s.NoWrap(true),
		)
		b := motionButton().Key("detail-close").Label("关闭详情").Style(
			s.Width(30), s.Height(30), s.Radius(15), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Background(pal.surface), s.Hover(s.Background(pal.hover)),
		).Children(func() {
			ui.Icon(iconClose).Style(s.Width(14), s.Height(14), s.TextColor(pal.muted))
		})
		b.Tooltip("关闭（Esc）")
		b.OnClick(func() { a.detailOpen.Set(false) })
	})
}

// detailBody 是详情卡片正文：大标题、语义标签、备注编辑区与底部提示。
func (a *App) detailBody(t model.Task, pal palette) {
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(18, 22, 18, 22), s.Gap(12),
	).Children(func() {
		// 标题与语义标签。
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(t.Title).Style(
				s.FontSize(19), s.FontWeight(s.Bold), s.LineHeight(1.38), s.TextColor(pal.ink),
				s.MaxLines(4), s.Ellipsis("…"),
			)
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				a.detailTags(t, pal)
			})
		})

		// 备注编辑区。
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("备注与实现思路").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(pal.ink))
				ui.Text("自动保存").Style(s.FontSize(11), s.TextColor(pal.muted))
			})
			a.detailNoteEditor(t, pal)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text("备注停顿后自动保存到本地 · Ctrl+Enter 立即保存").Style(s.FontSize(11), s.TextColor(pal.muted))
				ui.Text("Esc 关闭").Style(s.FontSize(11), s.TextColor(pal.muted), s.NoShrink(true))
			})
		})
	})
}

// detailTags 渲染详情卡片标题下方的标签行；与任务卡片保持同一套语义色。
func (a *App) detailTags(t model.Task, pal palette) {
	done := t.IsDone()
	if !done && t.Pinned {
		tagEl("置顶", pal.accentSoft, pal.accent, iconPin)
	}
	typeBG, typeFG := a.typeColors(t.Type)
	tagEl(t.Type.Label(), typeBG, typeFG, nil)
	tagEl(a.projectName(t.ProjectID), pal.surface, pal.muted, nil)
	if !done && t.SourceStatus != "" && t.SourceStatus != "待办" && t.SourceStatus != "未完成" {
		status := []rune(t.SourceStatus)
		if len(status) > 12 {
			status = append(status[:12], '…')
		}
		tagEl("原表："+string(status), pal.surface, pal.muted, nil)
	}
	if done {
		completed := int64(0)
		if t.CompletedAt != nil {
			completed = *t.CompletedAt
		}
		tagEl("完成于 "+formatClockMinute(completed, a.now()), pal.successSoft, pal.success, nil)
	} else if t.DueAt != nil {
		a.dueTag(t)
	}
}

// detailNoteEditor 是详情卡片内的多行备注输入框：停顿 600ms 自动保存，
// 失焦或 Ctrl+Enter 立即落盘；关闭弹窗时也会兜底保存。
func (a *App) detailNoteEditor(t model.Task, pal palette) {
	noteSig := ui.NewSignal(t.Note)
	ui.Watch(noteSig.Get, func(v, prev string) {
		if v == prev {
			return
		}
		a.updateNote(t.ID, v)
	})
	area := ui.TextArea(noteSig).
		Placeholder("补充实现思路、文件路径或验收条件…").
		Lines(5, 12).
		OnSubmit(func() { a.saveNow() })
	area.Label("备注：" + t.Title)
	area.Style(
		s.Width(s.Fill), s.MinHeight(132), s.MaxHeight(240),
		s.Padding(10, 12), s.Radius(12),
		s.Background(pal.canvas), s.BorderWidth(1), s.BorderColor(pal.line),
		s.Focused(s.BorderColor(pal.accent)),
		s.FontSize(13), s.LineHeight(1.6), s.TextColor(pal.ink),
	)
	area.OnFocusLeave(func() {
		if a.dirty {
			a.saveNow()
		}
	})
}

package ui

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// deleteDialog 是批量删除需求的二次确认弹窗，常驻根视图。
// 打开时遮罩淡入、卡片自下方轻抬弹入；确认、取消、Esc 或点击遮罩关闭时
// 遮罩淡出、卡片沿原路回落淡出（从哪来回哪去），按钮使用 CrychicUI 的
// Destructive / Ghost 组件并继承小玉主题色。
func (a *App) deleteDialog() {
	ui.DialogBase(a.delOpen, func(back, panel ui.Element) {
		pal := a.pal
		count := a.delCount
		backdrop := s.RGBA(15, 18, 28, 0.22)
		shadow := s.BoxShadow{X: 0, Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.22)}
		if a.dark {
			backdrop = s.RGBA(0, 0, 0, 0.36)
			shadow = s.BoxShadow{X: 0, Y: 20, Blur: 52, Color: s.RGBA(0, 0, 0, 0.48)}
		}
		back.Style(
			s.Background(backdrop),
			ui.Animate(confirmBackdropMotion),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
		)
		panel.Label(fmt.Sprintf("删除需求：%d 条", count)).Style(
			s.Width(368), s.Padding(22, 22, 16, 22), s.Gap(14), s.Radius(18),
			s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.line),
			s.Shadow(shadow),
			ui.Animate(confirmPanelMotion),
			s.Enter(s.Opacity(0), s.Translate(0, 10), s.Scale(0.95)),
			s.Exit(s.Opacity(0), s.Translate(0, 8), s.Scale(0.97)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
				ui.Box().Style(
					s.Width(40), s.Height(40), s.Radius(radiusPill), s.NoShrink(true),
					s.Background(pal.dangerSoft), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Icon(icon.Must("triangle-alert")).Style(s.Width(19), s.Height(19), s.TextColor(pal.danger))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.Text(fmt.Sprintf("永久删除这 %d 条需求？", count)).Style(
						s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(pal.ink), s.LineHeight(1.4),
					)
					ui.Text("删除后无法恢复，需求备注也会一并移除。若只是暂时不想看到，可以先将它们标记完成。").Style(
						s.FontSize(12.5), s.TextColor(pal.muted), s.LineHeight(1.6),
					)
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				button.Ghost("保留", func() { a.delOpen.Set(false) })
				button.Destructive(fmt.Sprintf("确认永久删除 %d 条", count), func() {
					a.delOpen.Set(false)
					a.batch(nil)
				})
			})
		})
	})
}

package ui

import (
	"kogyokufolio/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// motionButton 提供与小玉工具箱一致的按下微缩反馈（不接颜色过渡，避免重建时闪白底）。
func motionButton() ui.Element {
	return ui.ButtonBase().Style(ui.Animate(motionPress), s.Pressed(s.Scale(0.96)))
}

// motionPillButton 是带裁切与按下反馈的胶囊按钮，供主题切换与下拉胶囊复用。
func motionPillButton() ui.Element {
	return ui.ButtonBase().Style(
		ui.Animate(motionPress), s.Pressed(s.Scale(0.96)), s.Overflow(s.Clip),
	)
}

// primaryButton 是速录「录入」按钮：玫红到樱粉的克制渐变 + 轻投影 + 白字。
func (a *App) primaryButton(label string, onClick func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(
		ui.Animate(motionPress),
		s.Pressed(s.Scale(0.97)),
		s.Height(32), s.Padding(0, 15), s.Radius(radiusControl),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(a.pal.accentFill),
		ui.GradientFill(a.ctaGradient),
		s.Shadow(s.BoxShadow{X: 0, Y: 3, Blur: 10, Color: a.pal.ctaShadow}),
		s.Hover(s.Opacity(0.93)),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")), s.NoWrap(true))
	})
	b.OnClick(onClick)
	return b
}

// primarySmallButton 是弹出小面板里的确认主按钮。
func (a *App) primarySmallButton(label string, onClick func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(
		ui.Animate(motionPress),
		s.Pressed(s.Scale(0.96)),
		s.Height(28), s.Padding(0, 12), s.Radius(radiusSmall),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		ui.GradientFill(a.ctaGradient),
		s.Hover(s.Opacity(0.93)),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")), s.NoWrap(true))
	})
	b.OnClick(onClick)
	return b
}

// softPillButton 是浅底胶囊按钮（复制更新日志、打开数据目录、取消等），悬停时文字与图标一起过渡到指定色。
func (a *App) softPillButton(label string, icon *ui.SVG, bg, fg, hoverBg, hoverFg s.Color, onClick func()) ui.Element {
	hover := ui.NewSignal(false)
	b := ui.ButtonBase().Label(label).Style(
		ui.Animate(motionPress),
		s.Pressed(s.Scale(0.96)),
		s.Height(28), s.Padding(0, 11), s.Radius(radiusPill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Background(bg), s.Hover(s.Background(hoverBg)),
		s.Cursor(s.CursorPointer),
	)
	b.OnHover(hover.Set)
	b.Children(func() {
		fgAttr := func() s.Attr {
			if hover.Get() {
				return s.TextColor(hoverFg)
			}
			return s.TextColor(fg)
		}
		if icon != nil {
			ui.Icon(icon).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.Dynamic(fgAttr))
		}
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.NoWrap(true), s.Dynamic(fgAttr))
	})
	b.OnClick(onClick)
	return b
}

// selectPill 是速录面板 / 分页条里的下拉胶囊：右侧带小折线箭头，展开时切换为浅粉底。
func (a *App) selectPill(label string, open *ui.Signal[bool]) ui.Element {
	pal := a.pal
	hover := ui.NewSignal(false)
	b := motionPillButton().Label(label).Style(
		s.Height(27), s.Padding(0, 10), s.Radius(radiusPill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
		s.BorderWidth(1), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			switch {
			case open.Get():
				return s.Of(s.Background(pal.accentSoft), s.BorderColor(s.Transparent))
			case hover.Get():
				return s.Of(s.Background(pal.hover), s.BorderColor(pal.line))
			default:
				return s.Of(s.Background(pal.surface), s.BorderColor(pal.line))
			}
		}),
	)
	b.OnHover(hover.Set)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(pal.ink), s.NoWrap(true))
		ui.Icon(iconChevron).Style(s.Width(10), s.Height(10), s.NoShrink(true), s.TextColor(pal.muted))
	})
	b.OnClick(func() { open.Set(!open.Peek()) })
	return b
}

// popOption 描述下拉浮层中的一个选项。
type popOption struct {
	Label    string
	Selected bool
	Action   func()
}

// showOptionPopover 在锚点胶囊下方展开一个克制的单选浮层（白卡 + 细描边 + 轻阴影）。
// 面板外点击或 Esc 由 MyGo 的 Popover 自动关闭；选中某项后由 Action 负责关闭信号。
func (a *App) showOptionPopover(anchor ui.Element, open *ui.Signal[bool], width float32, opts []popOption) {
	ui.Popover(anchor, open, func(panel ui.Element) {
		pal := a.pal
		panel.Style(
			s.MinWidth(width), s.Padding(6), s.Radius(radiusCard),
			s.Background(pal.paper), s.BorderWidth(1), s.BorderColor(pal.line),
			s.Shadow(pal.popShadow),
			ui.Animate(popoverMotion), s.Origin(0.5, 0),
			s.Enter(s.Translate(0, -6), s.Scale(.97), s.Opacity(0)),
			s.Exit(s.Translate(0, -6), s.Scale(.97), s.Opacity(0)),
		)
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			for _, raw := range opts {
				opt := raw
				pal := pal
				fg := pal.ink
				weight := s.Medium
				if opt.Selected {
					fg = pal.accent
					weight = s.Bold
				}
				b := motionButton().Label(opt.Label).Style(
					s.Width(s.Fill), s.Height(32), s.Padding(0, 9), s.Radius(radiusSmall),
					s.Align(s.Center), s.Justify(s.Start), s.Gap(6),
					s.Background(s.Transparent), s.Hover(s.Background(pal.hover)),
					s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						if opt.Selected {
							ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(pal.accent))
						}
					})
					ui.Text(opt.Label).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true), s.Grow(1))
				})
				b.OnClick(opt.Action)
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}

// typeColors 返回需求类型标签的前景与底色（见 DESIGN.md 2.3 语义色）。
func (a *App) typeColors(t model.TaskType) (bg, fg s.Color) {
	p := a.pal
	switch t {
	case model.TypeBug:
		return p.dangerSoft, p.danger
	case model.TypeOpt:
		return p.goldSoft, p.gold
	default:
		return p.infoSoft, p.info
	}
}

// typeFullLabel 返回速录类型胶囊使用的完整中文名称。
func typeFullLabel(t model.TaskType) string {
	switch t {
	case model.TypeBug:
		return "Bug 修复"
	case model.TypeOpt:
		return "体验优化"
	default:
		return "新功能"
	}
}

// tagEl 是任务卡上的小圆角语义标签。
func tagEl(text string, bg, fg s.Color, icon *ui.SVG) ui.Element {
	el := ui.Row().Style(
		s.Padding(2, 8), s.Radius(radiusPill), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.NoShrink(true),
	).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.TextColor(fg))
		}
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg), s.NoWrap(true), s.LineHeight(1.3))
	})
	return el
}

// dividerEl 是一条 1px 的细水平分割线。
func dividerEl(color s.Color, padX, padY float32) ui.Element {
	return ui.Box().Style(s.Width(s.Fill), s.Padding(padY, padX)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(color))
	})
}

package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/assets/icons"
	"kogyokufolio/internal/model"
)

// 速记面板尺寸（DIP）：内容高约 282px，卡片上下各留 12px 给阴影与圆角。
const quickInputH = 124

var (
	quickIn = &ui.Transition{
		Animation: ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Opacity:   true,
	}
	quickPress = &ui.Transition{
		Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Pose:      true,
	}
	quickPop = &ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 110 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.32, 0, .2, 1),
	}
	// 极简线性图标，与浮窗抽屉的图钉保持同一笔触。
	quickChevron = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>`))
	quickCheck   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>`))
)

// quickPalette 是速记面板的浅 / 深两套配色：Office 风格的干净纸面，只在强调处使用克制的玫红。
type quickPalette struct {
	card, field                    s.Color
	ink, muted, faint              s.Color
	accent, accentFill, accentSoft s.Color
	border, divider, hover, chip   s.Color
	success, selection             s.Color
	shadow                         s.BoxShadow
	popShadow                      s.Color
	ctaShadow                      s.Color
}

func quickColors(dark bool) quickPalette {
	if dark {
		return quickPalette{
			card:       s.Hex("#222229"),
			field:      s.Hex("#1a1a20"),
			ink:        s.Hex("#f3f3f6"),
			muted:      s.Hex("#b2b2be"),
			faint:      s.Hex("#908f9c"),
			accent:     s.Hex("#f27b8e"),
			accentFill: s.Hex("#ae2e43"),
			accentSoft: s.Hex("#3b242d"),
			border:     s.RGBA(255, 255, 255, 0.12),
			divider:    s.Hex("#32323d"),
			hover:      s.Hex("#2f2f39"),
			chip:       s.Hex("#2a2a33"),
			success:    s.Hex("#4cc38a"),
			selection:  s.RGBA(242, 123, 142, 0.28),
			shadow:     s.BoxShadow{X: 0, Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.50)},
			popShadow:  s.RGBA(0, 0, 0, 0.45),
			ctaShadow:  s.RGBA(0, 0, 0, 0.30),
		}
	}
	return quickPalette{
		card:       s.Hex("#ffffff"),
		field:      s.Hex("#f7f7fa"),
		ink:        s.Hex("#1d1d1f"),
		muted:      s.Hex("#5c5c64"),
		faint:      s.Hex("#7c7c86"),
		accent:     s.Hex("#bd354b"),
		accentFill: s.Hex("#ae2e43"),
		accentSoft: s.Hex("#fbeaf0"),
		border:     s.Hex("#e4e4ea"),
		divider:    s.Hex("#ececf1"),
		hover:      s.Hex("#f1f1f4"),
		chip:       s.Hex("#f5f5f8"),
		success:    s.Hex("#1d8a56"),
		selection:  s.RGBA(189, 53, 75, 0.16),
		shadow:     s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.RGBA(24, 22, 32, 0.20)},
		popShadow:  s.RGBA(24, 22, 32, 0.16),
		ctaShadow:  s.RGBA(174, 46, 67, 0.25),
	}
}

// quickChoice 是下拉浮层里的一个选项：label 为文案，dot 用于项目色点，action 在选择后执行。
type quickChoice struct {
	label    string
	selected bool
	hasDot   bool
	dot      s.Color
	action   func()
}

// newQuickWindow 创建居中的无边框透明速记面板。窗口隐藏创建，由 present 定位并显示。
// 速记只激活这一扇窗口；它不设置 DisableFocus，因为需要键盘输入。
func newQuickWindow(_ *Controller, q *quickCapture) quickWindow {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: title, Panel: true, Hidden: true, Width: quickPanelW, Height: quickPanelH,
		Frameless: true, Transparent: true, DisableResize: true, DisableMinimize: true, DisableMaximize: true,
		SkipTaskbar: true, AlwaysOnTop: true, DisableShadow: true, BackgroundColor: "transparent",
		Content: ui.View(q.view),
	})
	win.OnBlur(func() { q.handleBlur() })
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			q.handleClose()
		}
	})
	return win
}

// view 只在窗口首次挂载时执行一次；内容随 rev 变化重建（每次打开面板、主题或项目列表更新）。
func (q *quickCapture) view() {
	ctx := ui.Current()
	q.ctx = ctx
	// 焦点不在输入框时（例如 Tab 到了胶囊按钮）也能用这些键；输入框聚焦时由 OnTextKey 先处理。
	ui.Shortcut(0, ui.KeyEscape, func() {
		if q.closePopovers() {
			return
		}
		q.dismiss(true)
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if q.closePopovers() {
			return
		}
		q.save(false)
	})
	ui.Shortcut(ui.Shift, ui.KeyEnter, func() {
		if q.closePopovers() {
			return
		}
		q.save(true)
	})
	ui.DynamicOn(q.rev.Get, func(_ int) { q.build() })
	if q.open {
		// 首次打开时视图在 Show 之后才挂载，这里补一次聚焦。
		ctx.Post(func() {
			if q.open {
				q.focusInput()
			}
		})
	}
}

// build 画出速记卡片：标题、多行输入、状态行、三个选项胶囊、分隔线与底部操作。
func (q *quickCapture) build() {
	c := q.ctrl
	if c == nil || c.host == nil {
		return
	}
	d := c.host.Snapshot()
	if d == nil {
		return
	}
	if q.ctx != nil {
		ApplyMotion(q.ctx, d.Settings.Motion)
	}
	p := quickColors(d.Settings.Theme == model.ThemeDark)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.NoShrink(true),
			s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(16), s.Shadow(p.shadow),
			s.Padding(16, 20, 14),
			ui.Animate(quickIn), s.Enter(s.Opacity(0), s.Translate(0, 6)),
		).Children(func() {
			q.header(d, p)
			ui.Box().Style(s.Height(12), s.NoShrink(true))
			q.editor(p)
			ui.Box().Style(s.Height(8), s.NoShrink(true))
			q.status(p)
			ui.Box().Style(s.Height(10), s.NoShrink(true))
			q.options(d, p, false)
			ui.Box().Style(s.Height(12), s.NoShrink(true))
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(p.divider))
			ui.Box().Style(s.Height(10), s.NoShrink(true))
			q.footer(p)
		})
	})
}

func (q *quickCapture) header(d *model.Data, p quickPalette) {
	ui.Row().Style(s.Width(s.Fill), s.Height(26), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Image(icons.Bitmap(d.Settings.AppIcon)).Style(s.Width(22), s.Height(22), s.NoShrink(true))
		ui.Text("速记").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(p.ink), s.NoWrap(true))
		ui.Box().Style(s.Width(1), s.Height(12), s.NoShrink(true), s.Background(p.divider))
		ui.Text(title).Style(s.FontSize(11.5), s.TextColor(p.muted), s.NoWrap(true))
		ui.Box().Style(s.Grow(1))
		if q.registered != "" {
			ui.Box().Style(s.Padding(2, 8), s.Radius(6), s.NoShrink(true), s.Background(p.chip), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
				ui.Text(q.registered).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(p.muted), s.NoWrap(true), s.LineHeight(1.3))
			})
		}
	})
}

func (q *quickCapture) editor(p quickPalette) {
	area := ui.TextArea(q.draft).
		Placeholder("记下一条需求，粘贴多行可批量录入…").
		OnTextKey(q.onTextKey).
		OnChange(func() { q.notice.Set(quickNotice{}) }).
		AutoFocus()
	area.Label("速记内容")
	area.Style(
		s.Width(s.Fill), s.Height(quickInputH), s.MinHeight(0), s.NoShrink(true),
		s.Padding(10, 12), s.FontSize(14.5), s.LineHeight(1.55), s.TextColor(p.ink),
		s.Background(p.field), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(12),
		s.Focused(s.BorderColor(p.accent)),
		s.CaretColor(p.accent), s.PlaceholderColor(p.faint), s.SelectionColor(p.selection),
		s.Cursor(s.CursorText),
	)
	q.input = area
}

// status 显示校验 / 保存结果；没有提示时显示批量行数或操作说明。
func (q *quickCapture) status(p quickPalette) {
	ui.Row().Style(s.Width(s.Fill), s.Height(18), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			if n := q.notice.Get(); n.text != "" {
				return n.text
			}
			if n := len(quickLines(q.draft.Get())); n > 1 {
				return fmt.Sprintf("已识别 %d 行，保存后批量录入 %d 条", n, n)
			}
			return "支持粘贴多行文本，每行生成一条需求"
		}).Style(
			s.Width(s.Fill), s.FontSize(11), s.LineHeight(1.3), s.SingleLine(true), s.NoWrap(true), s.Ellipsis("…"),
			s.Dynamic(func() s.Attr {
				n := q.notice.Get()
				switch {
				case n.text != "" && n.ok:
					return s.Of(s.TextColor(p.success), s.FontWeight(s.Medium))
				case n.text != "":
					return s.Of(s.TextColor(p.accent), s.FontWeight(s.Medium))
				case len(quickLines(q.draft.Get())) > 1:
					return s.Of(s.TextColor(p.accent), s.FontWeight(s.Medium))
				default:
					return s.Of(s.TextColor(p.faint))
				}
			}),
		)
	})
}

// options 是项目、类型、提醒三个胶囊；点开后的浮层向胶囊上方展开（下方空间不足，MyGo 会自动翻转）。
func (q *quickOptions) options(d *model.Data, p quickPalette, compact bool) {
	gap := 8
	if compact {
		gap = 5
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Gap(gap)).Children(func() {
		q.popPill(p, compact, "选择项目", q.projectOpen, 214, func() s.Color {
			if pr, ok := d.ProjectByID(q.project.Get()); ok {
				return s.Hex(pr.Color)
			}
			return p.faint
		}, func() string {
			if name := d.ProjectName(q.project.Get()); name != "" {
				return "项目：" + name
			}
			return "项目：未选择"
		}, func() []quickChoice {
			choices := make([]quickChoice, 0, len(d.Projects))
			for _, raw := range d.Projects {
				pr := raw
				choices = append(choices, quickChoice{
					label: pr.Name, selected: pr.ID == q.project.Peek(), hasDot: true, dot: s.Hex(pr.Color),
					action: func() {
						q.project.Set(pr.ID)
						q.notice.Set(quickNotice{})
					},
				})
			}
			return choices
		})

		q.popPill(p, compact, "选择类型", q.typeOpen, 150, nil, func() string {
			return "类型：" + model.TaskType(q.taskType.Get()).Label()
		}, func() []quickChoice {
			choices := make([]quickChoice, 0, len(quickTypeChoices))
			for _, raw := range quickTypeChoices {
				typ := raw
				choices = append(choices, quickChoice{
					label: typ.Label(), selected: string(typ) == q.taskType.Peek(),
					action: func() {
						q.taskType.Set(string(typ))
						q.notice.Set(quickNotice{})
					},
				})
			}
			return choices
		})

		q.popPill(p, compact, "选择提醒", q.dueOpen, 172, nil, func() string {
			return "提醒：" + quickDueLabel(q.due.Get())
		}, func() []quickChoice {
			choices := make([]quickChoice, 0, len(quickDueChoices))
			for _, raw := range quickDueChoices {
				choice := raw
				choices = append(choices, quickChoice{
					label: choice.Label, selected: choice.Key == q.due.Peek(),
					action: func() {
						q.due.Set(choice.Key)
						q.notice.Set(quickNotice{})
					},
				})
			}
			return choices
		})
	})
}

// popPill 画一个保留输入焦点的下拉胶囊及其浮层；选择选项不会打断继续打字。
func (q *quickOptions) popPill(p quickPalette, compact bool, name string, open *ui.Signal[bool], width float32, dot func() s.Color, label func() string, choices func() []quickChoice) {
	hover := ui.NewSignal(false)
	height, pad, gap, font := 30, float32(11), 6, float32(12)
	if compact {
		height, pad, gap, font = 27, 7, 3, 11
	}
	btn := ui.ButtonBase().KeepFocus().Label(name).Style(
		s.Height(height), s.Padding(0, pad), s.Radius(999), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(gap),
		s.BorderWidth(1), s.Cursor(s.CursorPointer),
		ui.Animate(quickPress), s.Pressed(s.Scale(.97)),
		s.Dynamic(func() s.Attr {
			switch {
			case open.Get():
				return s.Of(s.Background(p.accentSoft), s.BorderColor(p.accent))
			case hover.Get():
				return s.Of(s.Background(p.hover), s.BorderColor(p.border))
			default:
				return s.Of(s.Background(p.chip), s.BorderColor(p.border))
			}
		}),
	)
	if compact {
		switch open {
		case q.projectOpen:
			btn.Style(s.Width(126))
		case q.typeOpen:
			btn.Style(s.Width(84))
		case q.dueOpen:
			btn.Style(s.Grow(1), s.MinWidth(0))
		}
	}
	btn.OnHover(hover.Set)
	btn.Children(func() {
		if dot != nil {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(dot))
		}
		ui.Text(label).Style(s.FontSize(font), s.FontWeight(s.Medium), s.TextColor(p.ink), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.NoWrap(true)).TooltipTruncated()
		ui.Icon(quickChevron).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.TextColor(p.faint))
	})
	btn.OnClick(func() {
		next := !open.Peek()
		q.closePopovers()
		open.Set(next)
	})
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(
			s.Width(width), s.Padding(6), s.Radius(12), s.NoShrink(true),
			s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.border),
			s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 26, Color: p.popShadow}),
			ui.Animate(quickPop), s.Origin(0.5, 1),
			s.Enter(s.Opacity(0), s.Translate(0, 6), s.Scale(.98)), s.Exit(s.Opacity(0), s.Translate(0, 4), s.Scale(.98)),
		)
		items := choices()
		maxHeight, rowHeight := float32(184), 32
		if compact {
			// 空列表时抽屉也只有一行高，菜单始终在胶囊上方滚动。
			maxHeight = min(maxHeight, max(56, ui.Current().Size().Peek().Height-72))
			// 仅一条待办或空态时也完整展示五档提醒，长项目列表仍可滚动。
			rowHeight = 28
			if open == q.dueOpen && len(items) > 0 {
				rowHeight = max(20, min(rowHeight, (int(maxHeight)+2)/len(items)-2))
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxHeight(maxHeight), s.NoShrink(true), s.Gap(2), s.Overflow(s.Scroll)).Children(func() {
			for _, raw := range items {
				opt := raw
				fg, weight := p.ink, s.Medium
				if opt.selected {
					fg, weight = p.accent, s.Semibold
				}
				b := ui.ButtonBase().KeepFocus().Label(opt.label).Style(
					s.Width(s.Fill), s.Height(rowHeight), s.Padding(0, 9), s.Radius(8), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Start), s.Gap(7),
					s.Background(s.Transparent), s.Hover(s.Background(p.hover)), s.Cursor(s.CursorPointer),
					ui.Animate(quickPress), s.Pressed(s.Scale(.985)),
				).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						switch {
						case opt.selected:
							ui.Icon(quickCheck).Style(s.Width(12), s.Height(12), s.TextColor(p.accent))
						case opt.hasDot:
							ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(opt.dot))
						}
					})
					ui.Text(opt.label).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
				})
				b.OnClick(func() {
					open.Set(false)
					opt.action()
				})
			}
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6})
}

func (q *quickCapture) footer(p quickPalette) {
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text("Enter 保存并关闭 · Shift+Enter 保存并继续 · Esc 取消").Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(p.faint), s.SingleLine(true), s.NoWrap(true), s.Ellipsis("…"),
		)
		q.footerButton("取消", false, p, func() { q.dismiss(true) })
		q.footerButton("保存", true, p, func() { q.save(false) })
	})
}

func (q *quickCapture) footerButton(label string, primary bool, p quickPalette, fn func()) ui.Element {
	fg, bg, bc := p.ink, p.chip, p.border
	hover := s.Hover(s.Background(p.hover))
	if primary {
		fg, bg, bc = s.Hex("#ffffff"), p.accentFill, p.accentFill
		hover = s.Hover(s.Opacity(.9))
	}
	b := ui.ButtonBase().KeepFocus().Label(label).Style(
		s.Height(30), s.Padding(0, 14), s.Radius(9), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(bc), hover,
		ui.Animate(quickPress), s.Pressed(s.Scale(.96)),
	)
	if primary {
		b.Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 8, Color: p.ctaShadow}))
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg), s.NoWrap(true))
	})
	b.OnClick(fn)
	return b
}

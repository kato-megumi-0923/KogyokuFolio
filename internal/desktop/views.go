package desktop

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

type colors struct{ paper, surface, ink, muted, accent, soft, success, border s.Color }

func floatingColors(dark, glass bool) colors {
	if dark {
		bg := s.Hex("#222229")
		if glass {
			bg = s.RGBA(30, 29, 36, .82)
		}
		return colors{bg, s.Hex("#32323d"), s.Hex("#f3f3f6"), s.Hex("#a1a1ad"), s.Hex("#f27b8e"), s.Hex("#3b242d"), s.Hex("#4cc38a"), s.RGBA(255, 255, 255, .12)}
	}
	bg := s.Hex("#fafbff")
	if glass {
		bg = s.RGBA(250, 251, 255, .8)
	}
	return colors{bg, s.Hex("#ececf1"), s.Hex("#1d1d1f"), s.Hex("#595960"), s.Hex("#bd354b"), s.Hex("#fbeaf0"), s.Hex("#1d8a56"), s.RGBA(48, 40, 50, .10)}
}

var enter = &ui.Transition{Animation: ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, Opacity: true, Pose: true}

// drawerGlassMotion 是顶部液态玻璃抽屉的展开 / 收起动效，参考 macOS 菜单栏浮层：
// 展开时自顶部锚点（Origin 0.5, 0）以低回弹物理弹簧轻轻落下并淡入；
// 收起时沿原路向上缩回、淡出（从哪来回哪去），随后才隐藏窗口并恢复顶部细条。
var drawerGlassMotion = &ui.Transition{
	Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.14}},
	Pose:         true,
	Opacity:      true,
	ExitDuration: 220 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
}

// drawerExitWait 略大于抽屉退场动画时长，等内容完全收回后再隐藏浮窗。
const drawerExitWait = 240 * time.Millisecond

// drawerPin 是浮窗抽屉里的置顶图钉，与主界面顶栏 / 任务卡保持同一线性风格。
var drawerPin = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3.5h6"/><path d="M10 3.5l-.7 6.2L6 13.2v1.3h12v-1.3l-3.3-3.5L14 3.5"/><path d="M12 14.5V21"/></svg>`))

func (c *Controller) strip() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorMove)).OnHover(c.hover).OnPointer(c.drag).Children(func() {
		ui.Dynamic(func() {
			bg := s.RGBA(242, 123, 142, .76)
			alpha := s.Opacity(1)
			if c.urgent.Get() {
				bg = s.Hex("#bd354b")
				pulse := ui.Loop(2800*time.Millisecond, ui.Bounce(ui.EaseInOut))
				alpha = s.Opacity(func() float32 { return .68 + .32*pulse.Get() })
			}
			ui.Box().PassThrough(true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(0, 0, 6, 6), s.Background(bg), alpha)
		})
	})
}

func smallButton(label string, fg, bg s.Color, fn func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(s.Padding(0, 10), s.Height(27), s.Radius(9), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(.8))).OnClick(fn).Children(func() {
		ui.Text(label).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(fg), s.FontWeight(s.Medium))
	})
}

func (c *Controller) drawerView() {
	glass := ui.Current().Vibrancy()
	shown := c.drawerShown
	if shown == nil {
		// 单测直接渲染视图时未走 Install，默认视为展开状态。
		shown = ui.NewSignal(true)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).OnHover(c.hover).Children(func() {
		// 显隐放在 ui.Show 里：展开插入时播放弹簧入场，收起时先完整播放退场动画再卸载，
		// 外层容器在整个展开期间保持不变，数据刷新（c.bump）不会重播入场动画。
		ui.Show(shown.Get, func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill),
				ui.Animate(drawerGlassMotion),
				s.Origin(0.5, 0.02),
				s.Enter(s.Opacity(0), s.Translate(0, -14), s.Scale(0.94)),
				s.Exit(s.Opacity(0), s.Translate(0, -10), s.Scale(0.96)),
			).Children(func() {
				ui.Dynamic(func() {
					c.revision.Get()
					data := c.host.Snapshot()
					p := floatingColors(data.Settings.Theme == model.ThemeDark, glass.Get())
					now := time.Now()
					counts := data.Counts(now)
					view := model.ViewTodo
					if c.done {
						view = model.ViewDone
					}
					tasks, page, pages := pageOf(data.FilterTasks(model.Filter{View: view}, now), c.page)
					c.page = page
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper), s.Radius(18), s.BorderWidth(1), s.BorderColor(p.border), s.Padding(6, 12, 10)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center)).Children(func() {
							ui.Row().Style(s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Gap(7), s.Cursor(s.CursorMove)).OnPointer(c.drag).Children(func() {
								ui.Box().Style(s.Width(18), s.Height(18)).Draw(func(g *ui.Painter, r ui.Rect) {
									x, y := r.X, r.Y
									g.StrokePolyline([][2]float32{{x + 9, y + 4}, {x + 1, y + 2}, {x + 1, y + 14}, {x + 9, y + 16}, {x + 17, y + 14}, {x + 17, y + 2}, {x + 9, y + 4}, {x + 9, y + 16}}, 1.4, p.accent)
								})
								ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(p.ink))
							})
							ui.Row().Style(s.Background(p.surface), s.Padding(3), s.Radius(99)).Children(func() {
								for i, label := range []string{fmt.Sprintf("待办 %d", counts.Todo), fmt.Sprintf("已完成 %d", counts.Done)} {
									selected := (i == 1) == c.done
									ui.ButtonBase().Label(label).Style(s.Height(25), s.Padding(0, 11), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).OnClick(func() {
										if !selected {
											c.done = i == 1
											c.page = 1
											c.typing = false
											c.place()
											c.bump()
										}
									}).Children(func() {
										fg := p.muted
										if selected {
											fg = p.accent
											ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Right(0), s.Radius(99), s.Background(p.paper), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}, Match: "dock-tab"}))
										}
										ui.Text(label).Style(s.FontSize(11.5), s.TextColor(fg), s.FontWeight(s.Semibold))
									})
								}
							})
						})
						if len(tasks) == 0 {
							msg := "暂无待办"
							if c.done {
								msg = "还没有已完成的需求"
							}
							ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text(msg).Style(s.TextColor(p.muted), s.FontSize(12)) })
						}
						for _, t := range tasks {
							c.drawerTask(p, data, t)
						}
						if pages > 1 {
							ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Gap(9)).Children(func() {
								smallButton("‹", p.muted, s.Transparent, func() {
									if page > 1 {
										c.page--
										c.bump()
									}
								})
								ui.Text(fmt.Sprintf("%d / %d", page, pages)).Style(s.FontSize(11.5), s.TextColor(p.muted))
								smallButton("›", p.muted, s.Transparent, func() {
									if page < pages {
										c.page++
										c.bump()
									}
								})
							})
						}
						if !c.done {
							ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center)).Children(func() {
								input := ui.TextInput(c.draft).Placeholder("＋ 速记一条需求，回车保存…").OnSubmit(c.add)
								input.Style(s.Width(s.Fill), s.Height(33), s.Padding(0, 10), s.FontSize(12), s.TextColor(p.ink), s.Background(p.surface), s.BorderWidth(0), s.Radius(10))
								input.OnFocus(func(in bool) {
									c.typing = in
									if in {
										c.cancelDelay()
										if c.drawer != nil {
											c.drawer.Focus()
										}
									} else {
										c.hover(false)
									}
								})
							})
						}
					})
				})
			})
		})
	})
}

func (c *Controller) drawerTask(p colors, d *model.Data, t model.Task) {
	hover := ui.NewSignal(false)
	ui.Row().Key(t.ID).Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Gap(9), s.Radius(10), s.Padding(0, 6), s.Hover(s.Background(p.surface))).OnHover(hover.Set).Children(func() {
		color, mark, label, operation := p.muted, "", "完成 "+t.Title, complete
		detail := d.ProjectName(t.ProjectID) + " · " + t.Type.Label()
		if t.IsDone() {
			color, mark, label, operation = p.success, "✓", "撤回 "+t.Title, reopen
			detail += " · 完成于 " + time.UnixMilli(*t.CompletedAt).Format("01/02 15:04")
		} else if at, ok := t.DueTime(); ok {
			detail += " · " + at.Format("01/02 15:04")
			if t.IsUrgent(time.Now()) {
				color = p.accent
			}
		}
		ui.ButtonBase().Label(label).Style(s.Width(18), s.Height(18), s.Padding(0), s.Radius(9), s.BorderWidth(1.3), s.BorderColor(color), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).OnClick(func() { c.act(t.ID, operation) }).Children(func() {
			if mark != "" {
				ui.Text(mark).Style(s.FontSize(12), s.TextColor(color))
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(s.Width(s.Fill), s.FontSize(12.5), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.ink))
			ui.Text(detail).Style(s.Width(s.Fill), s.FontSize(10.5), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(color))
		})
		if !t.IsDone() {
			ui.Dynamic(func() {
				if hover.Get() {
					smallButton(fmt.Sprintf("+%dm", d.Settings.SnoozeMinutes), p.accent, p.soft, func() { c.act(t.ID, snooze) })
				}
			})
			// 浮窗抽屉内也能直接置顶 / 取消置顶；置顶任务始终排在抽屉列表最前。
			pinLabel, fg, bg := "置顶 "+t.Title, p.muted, s.Transparent
			if t.Pinned {
				pinLabel, fg, bg = "取消置顶 "+t.Title, p.accent, p.soft
			}
			pin := ui.ButtonBase().Label(pinLabel).Style(
				s.Width(22), s.Height(22), s.Padding(0), s.Radius(7), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Background(bg), s.Hover(s.Background(p.surface)),
			).Children(func() {
				ui.Icon(drawerPin).Style(s.Width(12), s.Height(12), s.TextColor(fg))
			})
			pin.OnClick(func() { c.act(t.ID, pinToggle) })
		}
	})
}

func (c *Controller) reminder() {
	glass := ui.Current().Vibrancy()
	ui.Dynamic(func() {
		c.revision.Get()
		data := c.host.Snapshot()
		task, ok := data.TaskByID(c.active)
		if !ok || task.DueAt == nil {
			return
		}
		t := task.Clone()
		p := floatingColors(data.Settings.Theme == model.ThemeDark, glass.Get())
		ui.Row().Key(t.ID).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(18), s.Padding(14, 12), s.Gap(12), ui.Animate(enter), s.Enter(s.Opacity(0), s.Translate(0, 10))).Children(func() {
			ui.Box().Style(s.Width(4), s.Height(s.Fill)).Draw(func(g *ui.Painter, r ui.Rect) {
				g.FillGradient(r, ui.LinearGradient{From: s.Hex("#bd354b"), To: s.Hex("#f27b8e"), Angle: 90}, 2)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(7)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(title+" · 需求到点提醒").Style(s.FontSize(12), s.TextColor(p.accent), s.FontWeight(s.Semibold), s.Grow(1))
					ui.Text(time.UnixMilli(*t.DueAt).Format("01/02 15:04")).Style(s.FontSize(11), s.TextColor(p.muted))
				})
				ui.Text(t.Title).Style(s.Width(s.Fill), s.MaxLines(2), s.Ellipsis("…"), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(p.ink))
				ui.Text(data.ProjectName(t.ProjectID)+"  ·  "+t.Type.Label()).Style(s.SingleLine(true), s.TextColor(p.muted), s.FontSize(11.5))
				ui.Box().Style(s.Grow(1))
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Justify(s.SpaceBetween)).Children(func() {
					smallButton("已完成", s.Hex("#ffffff"), s.Hex("#ae2e43"), func() { c.act(t.ID, complete) })
					smallButton(fmt.Sprintf("%d 分钟后再提醒", data.Settings.SnoozeMinutes), p.accent, p.soft, func() { c.act(t.ID, snooze) })
					smallButton("知道了", p.muted, p.surface, func() { c.act(t.ID, dismiss) })
				})
			})
		})
	})
}

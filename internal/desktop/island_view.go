package desktop

import (
	"fmt"
	"math"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/assets/icons"
	"kogyokufolio/internal/model"
)

func (a *reminderIsland) showing() bool {
	return a.phase != islandIdle || a.lift != nil && (!a.lift.Settled() || a.lift.Peek() > 0)
}

func (a *reminderIsland) settled() bool {
	return a.lift.Settled() && a.reveal.Settled() && a.height.Settled()
}

func (a *reminderIsland) extent() (int, int) {
	if a.phase == islandExpanded || a.reveal != nil && a.reveal.Peek() > 0 {
		h := a.panelHeight()
		if a.height != nil {
			h = max(h, int(math.Ceil(float64(a.height.Peek()))))
		}
		return drawerWidth, h + islandGap
	}
	return pillWidth, pillHeight + islandGap
}

// 细条→胶囊和胶囊→列表分开驱动，反向时沿用 MyGo 弹簧的即时速度。
func (c *Controller) islandFrame(base mygo.Rectangle, windowWidth int, lift, reveal, depth float32) mygo.Rectangle {
	lift = max(0, min(1, lift))
	reveal = max(0, min(1, reveal))
	mix := func(lo, hi int, t float32) int { return lo + int(math.Round(float64(float32(hi-lo)*t))) }
	wide := func(t float32) float32 { return 1 - (1-t)*(1-t) }
	w := mix(base.Width, mix(pillWidth, drawerWidth, wide(reveal)), wide(lift))
	h := mix(base.Height, mix(pillHeight, int(math.Round(float64(depth))), reveal), lift)
	x := (windowWidth - w) / 2
	if c.display.Bounds.Width > 0 {
		x = c.dockRect(w, 1).X - c.dockRect(windowWidth, 1).X
	}
	return mygo.Rectangle{X: max(0, x), Y: mix(0, islandGap, lift), Width: w, Height: h}
}

func (c *Controller) reminderBadge(p colors) {
	ui.Dynamic(func() {
		c.reminderRevision.Get()
		if n := len(c.island.ids); n > 0 {
			ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Padding(0, 8, 0, 0)).Children(func() {
				ui.Icon(icon.Must("clock")).Style(s.Width(13), s.Height(13), s.TextColor(p.accent))
				ui.Text(fmt.Sprint(n)).Style(s.FontSize(11), s.TextColor(p.accent))
			})
		}
	})
}

func (c *Controller) islandView(frame func() mygo.Rectangle) {
	a := &c.island
	ctx := ui.Current()
	ui.Dynamic(func() {
		c.reminderRevision.Get()
		d := c.host.Snapshot()
		dark := d.Settings.Theme == model.ThemeDark
		p := floatingColors(dark, false)
		pref := ctx.Preferences()
		if !pref.ReduceTransparency && !pref.HighContrast {
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Radius(drawerRadius), s.Opacity(.25)).Material(glass.Glass{Style: glass.Regular, Tint: floatingColors(dark, true).paper, Clarity: .65})
		}
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.BorderWidth(1), s.Radius(drawerRadius), s.BorderColor(p.border))
		if a.phase == islandIdle {
			return
		}
		if a.phase == islandFeedback {
			ui.Row().PassThrough(true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(quickCheck).Style(s.Width(16), s.Height(16), s.TextColor(p.success))
				ui.Text(a.feedback).Style(s.FontSize(13), s.TextColor(p.ink))
			})
			return
		}
		if len(a.ids) == 0 {
			return
		}
		ui.Show(func() bool { return a.reveal.Get() < .6 }, func() {
			pill := ui.ButtonBase().Label("展开到期提醒").IgnoreInput(func() bool { return a.reveal.Get() > .2 }).Style(s.Position(s.Absolute), s.Top(0), s.Width(pillWidth), s.Height(pillHeight), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
				alpha := max(0, min(1, (a.lift.Get()-.55)/.45)) * max(0, 1-a.reveal.Get()*2)
				return s.Of(s.Left((frame().Width-pillWidth)/2), s.Opacity(alpha))
			})).OnClick(func() {
				if len(a.ids) > 0 {
					c.setIsland(islandExpanded)
				}
			})
			pill.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(0, 12)).Children(func() {
					if len(a.ids) == 0 {
						return
					}
					t, ok := d.TaskByID(a.ids[0])
					if !ok {
						return
					}
					ui.Image(icons.Bitmap(d.Settings.AppIcon)).Style(s.Width(23), s.Height(23), s.NoShrink(true))
					ui.Text(t.Title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.ink))
					if n := len(a.ids); n > 1 {
						ui.Text(fmt.Sprintf("+%d", n-1)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(p.accent), s.NoShrink(true))
					} else {
						ui.Icon(icon.Must("clock")).Style(s.Width(15), s.Height(15), s.TextColor(p.accent))
					}
				})
			})
		})
		ui.Show(func() bool { return a.reveal.Get() > .34 }, func() {
			ui.Column().IgnoreInput(func() bool { return a.phase != islandExpanded || a.reveal.Get() < .85 }).Style(s.Position(s.Absolute), s.Top(0), s.Width(drawerWidth), s.Padding(6, 14, 8), s.Dynamic(func() s.Attr {
				t := max(0, min(1, (a.reveal.Get()-.38)/.6))
				return s.Of(s.Left((frame().Width-drawerWidth)/2), s.Opacity(t), s.Translate(0, -6*(1-t)))
			})).OnScroll(func(ev ui.ScrollEvent) bool { return c.scrollPage(ev, a.pages()) }).Children(func() { c.reminderPanel(d, p) })
		})
	})
}

func islandButton(label, name string, fg, bg s.Color, fn func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(14), s.Cursor(s.CursorPointer), s.Background(bg), s.Hover(s.Opacity(.72)), s.Pressed(s.Scale(.91)), ui.Animate(dockPress)).OnClick(fn)
	b.Children(func() { ui.Icon(icon.Must(name)).Style(s.Width(15), s.Height(15), s.TextColor(fg)) })
	return b
}

func (c *Controller) changeReminderPage(delta int) {
	a := &c.island
	if next := max(1, min(a.pages(), a.page+delta)); next != a.page {
		a.page = next
		a.choice = ""
		c.refreshIsland()
	}
}

func (c *Controller) reminderPanel(d *model.Data, p colors) {
	a := &c.island
	n := len(a.ids)
	multi := n > 1
	ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Image(icons.Bitmap(d.Settings.AppIcon)).Style(s.Width(23), s.Height(23))
		ui.Text(title).Style(s.FontSize(13), s.TextColor(p.ink), s.FontWeight(s.Semibold))
		caption := "到点了"
		if multi {
			caption = fmt.Sprintf("%d 条到期", n)
		}
		if a.problem != "" {
			caption = a.problem
		}
		ui.Text(caption).Style(s.FontSize(11.5), s.TextColor(p.accent), s.Grow(1))
		if pages := a.pages(); pages > 1 {
			for _, dir := range []int{-1, 1} {
				if dir == 1 {
					ui.Text(fmt.Sprintf("%d / %d", a.page, pages)).Style(s.FontSize(11), s.TextColor(p.muted))
				}
				text := "‹"
				if dir == 1 {
					text = "›"
				}
				smallButton(text, p.muted, p.surface, func() { c.changeReminderPage(dir) })
			}
		}
		if !multi {
			id := a.ids[0]
			smallButton("知道了", p.muted, s.Transparent, func() { c.resolveReminder(id, dismiss, 0) })
		}
		if c.visible {
			islandButton("查看待办", "list-todo", p.muted, s.Transparent, c.openReminderDrawer).Tooltip("查看待办")
		}
	})
	for _, id := range a.rows() {
		t, ok := d.TaskByID(id)
		if !ok || t.DueAt == nil {
			continue
		}
		c.reminderRow(d, p, *t, multi)
		if a.choice == id {
			ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(6), s.Justify(s.Center)).Children(func() {
				for _, m := range model.AllowedSnoozeMinutes() {
					smallButton(fmt.Sprintf("%d 分钟", m), p.accent, p.soft, func() { c.resolveReminder(id, snooze, m) })
				}
			})
		}
	}
	if multi {
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			smallButton("全部知道了", p.muted, s.Transparent, func() { c.resolveReminder("", dismiss, 0) })
			smallButton(fmt.Sprintf("全部推迟 %d 分钟", d.Settings.SnoozeMinutes), p.accent, p.soft, func() { c.resolveReminder("", snooze, 0) })
		})
	}
}

// 已展开的提醒与抽屉等宽。直接从当前面板高度接续，避免先退回细条再重开。
func (c *Controller) openReminderDrawer() {
	a := &c.island
	if !c.visible || c.blocked || a.phase != islandExpanded {
		return
	}
	h := a.height.Peek()
	a.pending = true
	c.setIsland(islandIdle)
	a.lift.Jump(0)
	a.reveal.Jump(0)
	c.setOpen(true)
	if !c.instantIsland() {
		c.travel.Jump(1)
		c.depth.Jump(h)
		c.depth.Set(float32(c.targetHeight()))
		c.place()
	}
}

func (c *Controller) reminderRow(d *model.Data, p colors, t model.Task, multi bool) {
	h, lines, font := 68, 2, float32(14.5)
	if multi {
		h, lines, font = 52, 1, 13
	}
	ui.Row().Key(t.ID).Style(s.Width(s.Fill), s.Height(h), s.Align(s.Center), s.Gap(5), ui.Animate(&ui.Transition{Animation: dockResize, Match: "due-" + t.ID, Pose: true})).Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4)).Children(func() {
			ui.Text(t.Title).Style(s.Width(s.Fill), s.MaxLines(lines), s.Ellipsis("…"), s.FontSize(font), s.FontWeight(s.Semibold), s.TextColor(p.ink)).Tooltip(t.Title)
			ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
				dot := p.accent
				if pr, ok := d.ProjectByID(t.ProjectID); ok {
					if col, err := s.ParseHex(pr.Color); err == nil {
						dot = col
					}
				}
				ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true), s.Radius(3), s.Background(dot))
				ui.Text(d.ProjectName(t.ProjectID)+" · "+t.Type.Label()).Style(s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(11), s.TextColor(p.muted))
				ui.Text(time.UnixMilli(*t.DueAt).Format("01/02 15:04")).Style(s.FontSize(11), s.NoShrink(true), s.TextColor(p.accent))
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Background(p.surface), s.Radius(15), s.NoShrink(true)).Children(func() {
			islandButton("推迟 "+t.Title, "clock", p.muted, s.Transparent, func() { c.resolveReminder(t.ID, snooze, 0) }).Tooltip(fmt.Sprintf("推迟 %d 分钟", d.Settings.SnoozeMinutes))
			if !multi {
				ui.Text(fmt.Sprintf("%dm", d.Settings.SnoozeMinutes)).Style(s.FontSize(11.5), s.TextColor(p.muted)).OnClick(func() { c.resolveReminder(t.ID, snooze, 0) })
			}
			islandButton("选择推迟时间 "+t.Title, "chevron-down", p.muted, s.Transparent, func() {
				if c.island.choice == t.ID {
					c.island.choice = ""
				} else {
					c.island.choice = t.ID
				}
				c.refreshIsland()
			}).Tooltip("选择推迟时间")
		})
		islandButton("完成 "+t.Title, "check", p.accent, p.soft, func() { c.resolveReminder(t.ID, complete, 0) }).Tooltip("完成")
		if multi {
			islandButton("知道了 "+t.Title, "x", p.muted, s.Transparent, func() { c.resolveReminder(t.ID, dismiss, 0) }).Tooltip("知道了")
		}
	})
}

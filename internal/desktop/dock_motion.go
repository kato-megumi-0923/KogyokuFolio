package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

var (
	dockExpand   = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}
	dockCollapse = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .25, 1)}
	dockResize   = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}
)

func (c *Controller) refreshDrawer() {
	for id, check := range c.checks {
		t, ok := c.host.Snapshot().TaskByID(id)
		if !ok || check.reopen == t.IsDone() {
			delete(c.checks, id)
		}
	}
	c.syncTitleEdit()
	c.syncDeleteConfirm()
	c.ensureDockOptions(c.host.Snapshot())
	if !c.showDockOptions() {
		c.dockOptions.closePopovers()
	}
	if c.depth != nil && c.drawerShown.Peek() {
		h := float32(c.targetHeight())
		if c.host.Snapshot().Settings.Motion == "off" {
			c.depth.Jump(h)
		} else if c.depth.Target() != h {
			c.depth.Set(h)
		}
	}
	c.place()
	c.bump()
}

// 运动期间用一次扩大的透明窗口容纳整段轨迹。只有裁切框变形，文字始终
// 以最终宽度排版；贴近屏幕左右端时从细条的真实位置长出。
func dockFrame(progress, depth float32, offset int) mygo.Rectangle {
	// 横向先铺开，两侧的标题和胶囊在内容淡入前就有足够的空间。
	remain := float64(1 - progress)
	w := drawerWidth - int(math.Round(remain*remain*(drawerWidth-barWidth)))
	h := barHeight + int(math.Round(float64(progress*(depth-barHeight))))
	// 左右留白共用取整后的剩余宽度，贴右时也不会多出或缺少一个像素。
	x := int(math.Round(float64((drawerWidth-w)*offset) / (drawerWidth - barWidth)))
	return mygo.Rectangle{X: x, Width: w, Height: h}
}

func (c *Controller) drawerView() {
	ctx := ui.Current()
	c.dockCtx = ctx
	c.ensureDockMood()
	c.ensurePinDrag()
	c.ensureDockOptions(c.host.Snapshot())
	c.titleEdit = ui.NewSignal[*drawerTitleEdit](nil)
	c.deleteConfirm = ui.NewSignal[*drawerDeleteConfirm](nil)
	c.checks = make(map[string]*drawerCheck)
	c.checkLoop = ui.OnFrame(c.advanceChecks)
	c.checkLoop.Stop()
	flashDone := ui.NewAnimated(0, ui.Animation{Duration: dockDoneFlash, Ease: ui.EaseOut, NonMotion: true})
	flashBase := c.dockFlash.Peek()
	ui.Watch(c.dockFlash.Get, func(gen, prev int) {
		if gen > prev && gen > flashBase && c.host.Snapshot().Settings.Motion != "off" {
			flashDone.Jump(1)
			flashDone.Animate(0, ui.Animation{Duration: dockDoneFlash, Ease: ui.EaseOut, NonMotion: true})
		}
	})
	ctx.Root().Style(s.Background(s.Transparent), s.Overflow(s.Clip))
	size := ctx.Size()
	shown := c.drawerShown
	initial := float32(0)
	if shown.Peek() {
		initial = 1
	}
	travel := ui.NewAnimated(initial, dockExpand)
	depth := ui.NewAnimated(float32(c.targetHeight()), dockResize)
	c.travel, c.depth = travel, depth
	a := &c.island
	a.lift = ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: .08}})
	a.reveal = ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: .09}})
	a.height = ui.NewAnimated(float32(a.panelHeight()), dockResize)
	// 初次到期时窗口可能刚创建，等 MyGo 挂载完再接手之前排队的提醒。
	ctx.Post(c.resumeReminder)
	// 弹簧最后几帧可能落在同一个整数像素内，MyGo 无需再次呈现，
	// 因此原生边界的收紧不能只依赖最后一次 AfterFrame。
	ui.Watch(a.settled, func(rest, prev bool) {
		if rest && !prev {
			ctx.Post(c.finishDockMotion)
		}
	})
	ui.Watch(shown.Get, func(open, _ bool) {
		if c.host.Snapshot().Settings.Motion == "off" {
			if open {
				travel.Jump(1)
			} else {
				travel.Jump(0)
			}
		} else if open {
			travel.Animate(1, dockExpand)
		} else {
			travel.Animate(0, dockCollapse)
		}
	})
	ctx.Root().OnKey(func(k ui.KeyEvent) bool {
		if k.Key != ui.KeyEscape || !shown.Peek() || c.dragging {
			return false
		}
		if c.dockOptions.closePopovers() {
			return true
		}
		if c.deleteConfirm.Peek() != nil {
			c.clearDeleteConfirm()
			return true
		}
		if edit := c.titleEdit.Peek(); edit != nil {
			c.endTitleEdit(edit, false)
			return true
		}
		c.setOpen(false)
		return true
	})
	frame := func() mygo.Rectangle {
		c.revision.Get()
		x := (drawerWidth - barWidth) / 2
		if c.display.Bounds.Width > 0 {
			x = c.dockRect(barWidth, barHeight).X - c.dockRect(drawerWidth, 1).X
		}
		if size.Get().Width < drawerWidth-1 {
			x = 0
		}
		r := dockFrame(travel.Get(), depth.Get(), x)
		if lift := a.lift.Get(); lift > 0 {
			w := int(math.Round(float64(size.Get().Width)))
			r = c.islandFrame(r, w, lift, a.reveal.Get(), a.height.Get())
			if a.floating {
				r.Y = 0
			}
		}
		return r
	}
	hot := ui.NewSignal(false)
	panel := ui.Column().Label("顶部抽屉").Style(s.Position(s.Absolute), s.Top(0), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
		r := frame()
		p := max(travel.Get(), min(1, a.lift.Get()))
		bg := dockBarColor(c.dockMood.Get(), flashDone.Get(), hot.Get())
		pref := ctx.Preferences()
		pal := floatingColors(c.host.Snapshot().Settings.Theme == model.ThemeDark, false)
		paper := pal.paper
		if !pref.ReduceTransparency && !pref.HighContrast {
			paper = paper.Alpha(.94)
		}
		radius := float32(6) + (drawerRadius-6)*p
		top := min(1, max(0, a.lift.Get())) * drawerRadius
		return s.Of(s.Top(r.Y), s.Left(r.X), s.Width(r.Width), s.Height(r.Height), s.Radius(top, top, radius, radius), s.Background(bg.Mix(paper, min(1, p*2.2))))
	})).OnHover(func(in bool) { hot.Set(in); c.hover(in) })
	panel.Children(func() {
		ui.Show(func() bool { return shown.Get() || !travel.Settled() || travel.Get() > 0 }, func() {
			// DWM 的整窗背景会盖住圆角外的桌面。MyGo 玻璃材质只在面板内着色。
			ui.Dynamic(func() {
				c.revision.Get()
				pref := ctx.Preferences()
				if pref.ReduceTransparency || pref.HighContrast {
					return
				}
				tint := floatingColors(c.host.Snapshot().Settings.Theme == model.ThemeDark, true).paper
				ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(-drawerRadius), s.Bottom(0), s.Radius(drawerRadius), s.Opacity(func() float32 { return .28 * max(0, (travel.Get()-.86)/.14) })).Material(glass.Glass{Style: glass.Regular, Tint: tint, Clarity: .65})
			})
			ui.Column().IgnoreInput(func() bool { return !shown.Get() || travel.Get() < .82 }).Style(s.Position(s.Absolute), s.Top(0), s.Width(drawerWidth), s.Origin(.5, 0), s.Dynamic(func() s.Attr {
				p := travel.Get()
				r := frame()
				alpha := max(0, min(1, (p-.57)/.41))
				return s.Of(s.Left((r.Width-drawerWidth)/2), s.Opacity(alpha), s.Scale(1-.22*(1-p)), s.Translate(0, -20*(1-p)))
			})).Children(c.drawerContent)
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(-18), s.Bottom(0), s.Radius(18), s.BorderWidth(1), s.Dynamic(func() s.Attr {
				c.revision.Get()
				return s.Of(s.Opacity(travel.Get()), s.BorderColor(floatingColors(c.host.Snapshot().Settings.Theme == model.ThemeDark, false).border))
			}))
		})
		ui.Show(func() bool { return a.lift.Get() > 0 }, func() { c.islandView(frame) })
		ui.Show(func() bool { return travel.Get() == 0 && !shown.Get() && a.lift.Get() <= 0 }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative), s.Cursor(s.CursorMove)).OnPointer(c.drag).Children(func() {
				ui.Show(func() bool { return dockBreathing(c.dockMood.Get(), flashDone.Get()) }, func() {
					pulse := ui.Loop(2800*time.Millisecond, ui.Bounce(ui.EaseInOut))
					ui.Box().PassThrough(true).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#f27b8e")), s.Opacity(func() float32 { return .46 * (1 - pulse.Get()) }))
				})
				ui.Show(func() bool { return dockDoingSegment(c.dockMood.Get(), flashDone.Get()) }, func() {
					ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(12), s.Top(2), s.Width(24), s.Height(2), s.Radius(1), s.Background(s.Hex("#bd354b")))
				})
			})
		})
	})
	ui.AfterFrame(func() {
		if c.drawer == nil || c.stopped || c.dragging || c.blocked || !c.drawer.IsVisible() {
			return
		}
		r := frame()
		if !travel.Settled() || !depth.Settled() || !a.settled() {
			c.setRegion(r)
			return
		}
		c.setRegion(mygo.Rectangle{})
		if sz := size.Get(); !c.visible && !a.showing() || math.Abs(float64(sz.Width)-float64(r.Width)) > .75 || math.Abs(float64(sz.Height)-float64(r.Height+r.Y)) > .75 {
			// 改原生尺寸会触发同步重绘，等当前帧提交完再收紧边界。
			ctx.Post(c.finishDockMotion)
			return
		}
	})
}

func (c *Controller) finishDockMotion() {
	a := &c.island
	if c.drawer == nil || c.stopped || c.dragging || c.blocked || !c.travel.Settled() || !c.depth.Settled() || !a.settled() {
		return
	}
	if !c.visible && !a.showing() && !a.pending {
		c.drawer.Hide()
		return
	}
	a.floating = a.phase != islandIdle
	c.place()
	c.setRegion(mygo.Rectangle{})
}

func (c *Controller) scrollPage(ev ui.ScrollEvent, pages int) bool {
	if pages <= 1 || c.dragging || c.typing || c.dockOptions.menuOpen() || ev.DY == 0 || ev.Momentum {
		return false
	}
	now := ui.Current().Now()
	if ev.Precise {
		if now.Sub(c.wheelAt) > 200*time.Millisecond || ev.Phase == ui.ScrollBegan || c.wheel*ev.DY < 0 {
			c.wheel = 0
		}
		c.wheelAt = now
		c.wheel += ev.DY
		if c.wheel > -48 && c.wheel < 48 {
			return true
		}
		c.wheel = 0
	}
	delta := 1
	if ev.DY < 0 {
		delta = -1
	}
	if c.island.phase == islandExpanded {
		c.changeReminderPage(delta)
	} else if next := max(1, min(pages, c.page+delta)); next != c.page {
		c.changePage(next)
	}
	return true
}

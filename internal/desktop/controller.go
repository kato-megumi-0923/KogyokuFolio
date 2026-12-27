package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const title = "小玉云笈"

// 所有方法由主线程调用。主窗口与浮窗共享数据，修改先通过主窗口的保存入口。
type Host interface {
	Snapshot() *model.Data
	Commit(*model.Data) bool
	Report(string)
}

type Controller struct {
	host                                                     Host
	main, bar, drawer, notice                                *mygo.Window
	tray                                                     *mygo.Tray
	display                                                  mygo.Display
	visible, open, typing, dragging, blocked, quiet, stopped bool
	dragOffset, page                                         int
	done                                                     bool
	active                                                   string
	delay                                                    *time.Timer
	generation                                               int
	draft                                                    *ui.Signal[string]
	revision                                                 *ui.Signal[int]
	urgent                                                   *ui.Signal[bool]

	// 抽屉显隐信号与退场定时器：收起时先播完上收淡出动画，再隐藏浮窗、恢复顶部细条。
	drawerShown  *ui.Signal[bool]
	drawerTimer  *time.Timer
	drawerGen    int
	drawerHiding bool
}

func Install(main *mygo.Window, host Host, minimized bool) (*Controller, error) {
	c := &Controller{main: main, host: host, display: mygo.Screen.PrimaryDisplay(), page: 1, draft: ui.NewSignal(""), revision: ui.NewSignal(0), urgent: ui.NewSignal(false), drawerShown: ui.NewSignal(false)}
	icon := bookIcon()
	_ = main.SetIcon(icon)
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "kogyokufolio", Icon: icon, ToolTip: title})
	if err != nil {
		return nil, err
	}
	c.tray = tray
	tray.OnClick(c.Show)
	tray.OnRightClick(func() { tray.SetMenu(c.menu()); defer tray.SetMenu(nil); tray.PopUpMenu() })
	main.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			c.hide()
		}
	})
	mygo.App.OnSecondInstance(func(_ []string, _ string) { c.Show() })
	mygo.Screen.OnDisplaysChanged(func() { c.display = mygo.Screen.PrimaryDisplay(); c.place() })
	stop := make(chan struct{})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if !c.stopped {
			c.stopped = true
			c.cancelDelay()
			close(stop)
			tray.Destroy()
		}
	})
	if minimized {
		c.hide()
	} else {
		main.Show()
	}
	c.tick()
	// 不依赖主窗口重绘；收进托盘或休眠唤醒后仍会检查所有过期待办。
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				mygo.RunOnMain(c.tick)
			}
		}
	}()
	return c, nil
}

func (c *Controller) Show() {
	if c.stopped {
		return
	}
	c.visible = false
	c.setOpen(false)
	c.syncDock()
	if c.main.IsMinimized() {
		c.main.Restore()
	}
	c.main.Show()
	c.main.Focus()
}

func (c *Controller) hide() {
	c.main.Hide()
	settings := c.host.Snapshot().Settings
	c.visible = settings.DockOnClose && settings.DockVisible
	c.tick()
}

func (c *Controller) menu() *mygo.Menu {
	settings := c.host.Snapshot().Settings
	item := func(label string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	check := func(label string, on bool, fn func()) *mygo.MenuItem {
		it := item(label, fn)
		it.Type = mygo.MenuItemCheckbox
		it.Checked = on
		return it
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		item("打开主界面", c.Show),
		check("显示顶部横条", c.visible, func() {
			d := c.host.Snapshot().Clone()
			d.Settings.DockVisible = !c.visible
			if c.host.Commit(d) {
				c.visible = d.Settings.DockVisible
				c.syncDock()
			}
		}),
		check("深色主题", settings.Theme == model.ThemeDark, func() {
			d := c.host.Snapshot().Clone()
			if d.Settings.Theme == model.ThemeDark {
				d.Settings.Theme = model.ThemeLight
			} else {
				d.Settings.Theme = model.ThemeDark
			}
			c.host.Commit(d)
		}),
		check("提示音静音", settings.Muted, func() { d := c.host.Snapshot().Clone(); d.Settings.Muted = !d.Settings.Muted; c.host.Commit(d) }),
		check("勿扰模式", c.quiet, func() { c.quiet = !c.quiet; c.tick() }),
		check("开机自启动", settings.AutoStart, func() { d := c.host.Snapshot().Clone(); d.Settings.AutoStart = !d.Settings.AutoStart; c.host.Commit(d) }),
		mygo.Separator(), item("彻底退出", func() { mygo.App.Quit() }),
	})
}

func (c *Controller) tick() {
	if c.stopped {
		return
	}
	data := c.host.Snapshot()
	now := time.Now()
	c.blocked = data.Settings.FullscreenSuppress && suppressed()
	urgent := false
	for i := range data.Tasks {
		if data.Tasks[i].IsUrgent(now) {
			urgent = true
			break
		}
	}
	c.urgent.Set(urgent)
	c.syncDock()
	next := nextReminder(data, c.active, now, c.blocked || c.quiet)
	if next == c.active {
		return
	}
	c.active = next
	if next == "" {
		if c.notice != nil {
			c.notice.Hide()
		}
		return
	}
	if c.notice == nil {
		c.notice = c.panel(344, 172, false, c.reminder)
	}
	c.bump()
	c.place()
	c.notice.ShowInactive()
	if !data.Settings.Muted {
		PlayChime()
	}
}

func (c *Controller) bump() { c.revision.Update(func(n int) int { return n + 1 }) }
func (c *Controller) Changed() {
	if c == nil || c.stopped {
		return
	}
	c.bump()
	c.place()
	c.tick()
}

func (c *Controller) panel(w, h int, focus bool, view func()) *mygo.Window {
	opts := mygo.WindowOptions{Title: title, Panel: true, Hidden: true, Width: w, Height: h, Frameless: true, Transparent: true, DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFocus: !focus, SkipTaskbar: true, AlwaysOnTop: true, DisableShadow: true, BackgroundColor: "transparent", Content: ui.View(view)}
	if h > 6 {
		opts.Vibrancy = mygo.VibrancySidebar
		opts.CornerRadius = 18
	}
	win := mygo.NewWindow(opts)
	if focus {
		protectFocus(win.NativeHandle())
		win.OnBlur(func() { c.typing = false; c.hover(false) })
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			if focus {
				c.setOpen(false)
			}
		}
	})
	return win
}

func (c *Controller) syncDock() {
	if !c.visible || c.blocked {
		if c.open {
			c.setOpen(false)
		}
		if c.bar != nil && c.bar.IsVisible() {
			c.cancelDelay()
			c.dragging = false
			c.bar.Hide()
		}
		return
	}
	if c.open {
		return
	}
	// 抽屉正在播放收拢退场动画：等它完全收回并隐藏后再露出顶部细条，
	// 视觉上像抽屉缩回成细条，而不是两扇窗同时闪现。
	if c.drawerHiding {
		return
	}
	if c.bar == nil {
		c.bar = c.panel(barWidth, 6, false, c.strip)
	}
	if !c.bar.IsVisible() {
		c.place()
		c.bar.ShowInactive()
	}
}

func (c *Controller) place() {
	bounds := c.display.Bounds
	ratio := c.host.Snapshot().Settings.DockXRatio
	if c.bar != nil && !c.dragging {
		c.bar.SetPosition(bounds.X+left(ratio, bounds.Width, barWidth), bounds.Y)
	}
	if c.drawer != nil && c.open && !c.dragging {
		counts := c.host.Snapshot().Counts(time.Now())
		n := counts.Todo
		h := 104
		if c.done {
			n = counts.Done
			h = 62
		}
		h += max(1, min(pageSize, n)) * 46
		if n > pageSize {
			h += 30
		}
		c.drawer.SetBounds(mygo.Rectangle{X: bounds.X + left(ratio, bounds.Width, drawerWidth), Y: bounds.Y, Width: drawerWidth, Height: h})
	}
	if c.notice != nil {
		r := c.display.WorkArea
		c.notice.SetPosition(r.X+r.Width-344-16, r.Y+r.Height-172-16)
	}
}

func (c *Controller) setOpen(open bool) {
	c.cancelDelay()
	c.dragging = false
	c.typing = false
	c.open = open
	if open {
		// 若退场动画尚未结束就被重新唤出，取消隐藏并从当前帧继续弹开。
		c.cancelDrawerHide()
		c.done = false
		c.page = 1
		if c.drawer == nil {
			c.drawer = c.panel(drawerWidth, 150, true, c.drawerView)
			if c.drawerShown == nil {
				c.drawerShown = ui.NewSignal(true)
			}
		}
		c.bump()
		c.place()
		if c.drawerShown != nil {
			c.drawerShown.Set(true)
		}
		c.drawer.ShowInactive()
		c.bar.Hide()
		c.hover(true)
	} else if c.drawer != nil {
		if c.drawerShown != nil {
			// 先收起内容（弹簧 / 缓动退场），drawerExitWait 后再真正隐藏窗口；
			// 若窗口本就不可见（从未展开或已隐藏），直接收信号即可。
			c.drawerShown.Set(false)
		}
		if !c.drawer.IsVisible() {
			return
		}
		c.cancelDrawerHide()
		c.drawerHiding = true
		gen := c.drawerGen
		c.drawerTimer = time.AfterFunc(drawerExitWait, func() {
			mygo.RunOnMain(func() {
				if c.stopped || gen != c.drawerGen || c.open || c.drawer == nil {
					return
				}
				c.drawerHiding = false
				c.drawerTimer = nil
				c.drawer.Hide()
				// 抽屉完全收回后再恢复顶部细条或按需隐藏（例如切到主界面 / 全屏避让）。
				c.syncDock()
			})
		})
	}
}

// cancelDrawerHide 取消尚未触发的抽屉隐藏定时器，用于展开打断退场。
func (c *Controller) cancelDrawerHide() {
	c.drawerGen++
	if c.drawerTimer != nil {
		c.drawerTimer.Stop()
		c.drawerTimer = nil
	}
	c.drawerHiding = false
}

func (c *Controller) cancelDelay() {
	c.generation++
	if c.delay != nil {
		c.delay.Stop()
		c.delay = nil
	}
}
func (c *Controller) hover(in bool) {
	c.cancelDelay()
	if c.dragging || c.typing || in == c.open || !c.visible || c.blocked {
		return
	}
	delay := 240 * time.Millisecond
	if in {
		delay = time.Duration(c.host.Snapshot().Settings.HoverDelayMs) * time.Millisecond
	}
	generation := c.generation
	c.delay = time.AfterFunc(delay, func() {
		mygo.RunOnMain(func() {
			if c.stopped || generation != c.generation || c.dragging || c.typing {
				return
			}
			if c.inside() != in {
				return
			}
			c.setOpen(in)
			c.syncDock()
		})
	})
}

func (c *Controller) inside() bool {
	w := c.bar
	if c.open {
		w = c.drawer
	}
	if w == nil {
		return false
	}
	r := w.Bounds()
	p := mygo.Screen.CursorScreenPoint()
	return p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.Width && p.Y < r.Y+r.Height
}

func (c *Controller) drag(ev ui.PointerEvent) {
	if ev.Button != 0 && ev.Kind != ui.PointerCancel {
		return
	}
	win, width := c.bar, barWidth
	if c.open {
		win, width = c.drawer, drawerWidth
	}
	r := c.display.Bounds
	switch ev.Kind {
	case ui.PointerPress:
		c.cancelDelay()
		c.dragging = true
		x, _ := win.Position()
		c.dragOffset = mygo.Screen.CursorScreenPoint().X - x
	case ui.PointerMove:
		if c.dragging {
			target := mygo.Screen.CursorScreenPoint().X - c.dragOffset
			win.SetPosition(max(r.X, min(target, r.X+r.Width-width)), r.Y)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !c.dragging {
			return
		}
		c.dragging = false
		if ev.Kind == ui.PointerRelease && r.Width > 0 {
			x, _ := win.Position()
			d := c.host.Snapshot().Clone()
			if x != r.X+left(d.Settings.DockXRatio, r.Width, width) {
				d.Settings.DockXRatio = model.ClampDockXRatio(float64(x-r.X+width/2) / float64(r.Width))
				c.host.Commit(d)
			}
		}
		c.place()
		c.hover(c.inside())
	}
}

func (c *Controller) act(id string, act action) {
	d := c.host.Snapshot().Clone()
	if applyAction(d, id, act, time.Now()) {
		c.host.Commit(d)
	}
}
func (c *Controller) add() {
	text := strings.TrimSpace(c.draft.Peek())
	if text == "" {
		return
	}
	d := c.host.Snapshot().Clone()
	if len(d.Projects) == 0 {
		return
	}
	now := time.Now()
	d.Tasks = append(d.Tasks, model.NewTask(d.NextTaskID(now), text, d.Projects[0].ID, model.TypeFeat, now))
	if c.host.Commit(d) {
		c.draft.Set("")
		c.typing = false
		c.hover(c.inside())
	}
}

// 托盘图标使用像素对齐的白色书页剪影。
func bookIcon() []byte {
	im := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			dx, dy := math.Abs(float64(x)-31.5), math.Abs(float64(y)-31.5)
			if math.Hypot(max(0, dx-16), max(0, dy-16)) > 15 {
				continue
			}
			col := color.RGBA{189, 53, 75, 255}
			if dx > 1.5 && dx < 20 && y >= 16+int((20-dx)*.23) && y <= 43+int((20-dx)*.23) {
				col = color.RGBA{255, 250, 250, 255}
			}
			im.SetRGBA(x, y, col)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, im)
	return buf.Bytes()
}

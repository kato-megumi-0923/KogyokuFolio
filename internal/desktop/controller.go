package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/assets/icons"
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
	host                                               Host
	main, drawer, notice                               *mygo.Window
	tray                                               *mygo.Tray
	display                                            mygo.Display
	visible, typing, dragging, blocked, quiet, stopped bool
	locked, sleeping                                   bool
	wake                                               *time.Timer
	watchingFullscreen                                 bool
	page                                               int
	done                                               bool
	active                                             string
	draft                                              *ui.Signal[string]
	revision                                           *ui.Signal[int]
	reminderRevision                                   *ui.Signal[int]
	urgent                                             *ui.Signal[bool]

	drawerShown         *ui.Signal[bool]
	titleEdit           *ui.Signal[*drawerTitleEdit]
	deleteConfirm       *ui.Signal[*drawerDeleteConfirm]
	checks              map[string]*drawerCheck
	checkLoop           *ui.FrameLoop
	titleDrafts         map[string]*drawerTitleEdit
	dockCtx             *ui.Context
	travel, depth       *ui.Animated
	cancelHover         func()
	dragStart, dragLeft int
	moved               bool
	waitForLeave        bool
	previousFocus       uintptr
	region              mygo.Rectangle
	wheel               float32
	wheelAt             time.Time
	quick               quickCapture
	dockOptions         quickOptions
	dockDefaultProject  string
	optionsExpanded     bool

	dockMood     *ui.Signal[dockMood]
	dockFlash    *ui.Signal[int]
	dockTodoSeen int
	dockDoneSeen int
	dockSeen     bool
	pinPulse     map[string]time.Time
	pinDrag      *drawerPinDrag
}

func Install(main *mygo.Window, host Host, minimized bool) (*Controller, error) {
	c := &Controller{
		main: main, host: host, display: mygo.Screen.PrimaryDisplay(), page: 1,
		draft: ui.NewSignal(""), revision: ui.NewSignal(0), reminderRevision: ui.NewSignal(0),
		urgent: ui.NewSignal(false), drawerShown: ui.NewSignal(false),
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "kogyokufolio", Icon: icons.TrayPNG(), ToolTip: title})
	if err != nil {
		return nil, err
	}
	c.tray = tray
	c.syncQuickKey()
	tray.OnClick(c.Show)
	tray.OnRightClick(func() { tray.SetMenu(c.menu()); defer tray.SetMenu(nil); tray.PopUpMenu() })
	main.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			c.hide()
		}
	})
	mygo.App.OnSecondInstance(func(_ []string, _ string) { c.Show() })
	unsubscribe := []func(){
		mygo.Screen.OnDisplaysChanged(c.refreshDisplay),
		mygo.Power.OnSuspend(func() { c.sleeping = true; c.tick() }),
		mygo.Power.OnResume(func() { c.sleeping = false; c.refreshDisplay() }),
		mygo.Power.OnLockScreen(func() { c.locked = true; c.tick() }),
		mygo.Power.OnUnlockScreen(func() { c.locked = false; c.refreshDisplay() }),
	}
	// MyGo 管理自身窗口和电源事件；其他程序的前台切换、F11 和系统校时由 Windows 通知。
	off, watching := watchDesktop(main, c.tick)
	c.watchingFullscreen = watching
	unsubscribe = append(unsubscribe, off)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if !c.stopped {
			c.stopped = true
			c.stopQuickKey()
			c.cancelDelay()
			for _, off := range unsubscribe {
				off()
			}
			if c.wake != nil {
				c.wake.Stop()
			}
			tray.Destroy()
		}
	})
	if minimized {
		c.hide()
	} else {
		main.Show()
		c.tick()
	}
	return c, nil
}

func (c *Controller) Show() {
	if c.stopped {
		return
	}
	c.visible = false
	c.tick()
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
				c.tick()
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
	c.blocked = c.locked || c.sleeping || (data.Settings.FullscreenSuppress && suppressed(c.display))
	if c.blocked && c.quick.open {
		c.quick.dismiss(false)
	}
	urgent, wake := reminderSchedule(data, now)
	next := nextReminder(data, c.active, now, c.blocked || c.quiet)
	// 只在浮窗或提醒需要避让时兜底检查未发 Shell 通知的无边框窗口。
	if data.Settings.FullscreenSuppress && (c.visible || next != "" || c.blocked) {
		interval := 3 * time.Second
		if !c.watchingFullscreen {
			interval = time.Second
		}
		wake = min(wake, interval)
	}
	if c.wake != nil {
		c.wake.Stop()
	}
	if !c.locked && !c.sleeping {
		// 即使主窗口从未显示，也必须能收到提醒。任务变更和解锁会重新计算期限。
		c.wake = time.AfterFunc(wake, func() { mygo.RunOnMain(c.tick) })
	}
	c.urgent.Set(urgent)
	c.syncDockMood(data, now)
	c.syncDock()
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
	c.place()
	c.reminderRevision.Update(func(n int) int { return n + 1 })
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
	c.syncQuickKey()
	c.refreshDrawer()
	c.reminderRevision.Update(func(n int) int { return n + 1 })
	c.tick()
}

func (c *Controller) panel(w, h int, focus bool, view func()) *mygo.Window {
	content := func() {
		ctx := ui.Current()
		ui.Effect(func() { c.revision.Get(); ApplyMotion(ctx, c.host.Snapshot().Settings.Motion) })
		view()
	}
	opts := mygo.WindowOptions{Title: title, Panel: true, Hidden: true, Width: w, Height: h, Frameless: true, Transparent: true, DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFocus: !focus, SkipTaskbar: true, AlwaysOnTop: true, DisableShadow: true, BackgroundColor: "transparent", Content: ui.View(content)}
	if !focus {
		opts.Vibrancy = mygo.VibrancySidebar
		opts.CornerRadius = 18
	}
	win := mygo.NewWindow(opts)
	if focus {
		protectFocus(win.NativeHandle())
		win.OnBlur(func() {
			c.previousFocus = 0
			if c.dockCtx != nil {
				c.dockCtx.Blur()
			}
			c.typing = false
			c.hover(c.inside())
		})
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

func (c *Controller) act(id string, act action) {
	d := c.host.Snapshot().Clone()
	if applyAction(d, id, act, time.Now()) {
		c.host.Commit(d)
	}
}
func (c *Controller) add() {
	if c.dockOptions.closePopovers() {
		return
	}
	text := strings.TrimSpace(c.draft.Peek())
	if text == "" {
		return
	}
	data := c.host.Snapshot()
	if len(data.Projects) == 0 {
		return
	}
	c.ensureDockOptions(data)
	d := c.dockOptions.withTasks(data, []string{text}, time.Now())
	if c.host.Commit(d) {
		c.draft.Set("")
		c.dockDefaultProject = d.Settings.QuickProject
		c.dockOptions.project.Set(d.Settings.QuickProject)
		c.dockOptions.taskType.Set(string(model.TypeFeat))
		c.dockOptions.due.Set("none")
		if c.optionsExpanded {
			c.toggleDockOptions()
		}
		if c.dockCtx != nil {
			c.dockCtx.Blur()
		}
		c.typing = false
		c.releaseInput()
		c.hover(c.inside())
	}
}

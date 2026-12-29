package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/assets/icons"
	"kogyokufolio/internal/desktop"
	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
)

// AppName 是所有界面可见标题唯一使用的中文名称（禁止出现英文副标题）。
const AppName = "小玉云笈"

// toastState 是底部轻提示的状态快照；Seq 用于区分连续触发的新提示。
type toastState struct {
	Seq int
	Msg string
}

type navPillKey string

// navPillMatch 是所有侧栏导航项共享的选中白卡 Match Key，用于滑动过渡。
const navPillMatch navPillKey = "folio-nav-pill"

// App 聚合窗口、数据与全部界面交互状态。
// 数据读写统一通过 internal/store 的原子持久化完成，条目筛选与排序复用 internal/model。
type App struct {
	historyOpen, trashOpen, releasesOpen, workOpen, planOpen *ui.Signal[bool]
	releaseProject, workID                                   string
	versionProject, versionFilter                            string
	planIDs                                                  []string
	undo                                                     *taskUndo
	undoUntil                                                time.Time
	undoCancel                                               func()
	flushWork                                                func()
	undoOpen                                                 *ui.Signal[bool]
	finishing                                                map[string]model.Task
	imports                                                  *desktop.ImportDialog
	onSaved                                                  func()
	selected                                                 map[string]bool
	anchor                                                   string
	collapsed                                                [model.TodoGroupCount]bool
	win                                                      *mygo.Window
	store                                                    *store.Store
	data                                                     *model.Data

	storePath string // 当前 data.json 路径，用于设置页展示与打开目录
	readOnly  bool   // 启动读取失败时为 true：仅在内存中临时使用，绝不覆盖损坏的原文件
	loadErr   error

	dark        bool
	pal         palette
	ctaGradient ui.LinearGradient
	rootCtx     *ui.Context
	ctx         *ui.Context // 视图内的界面上下文，供界面时钟、定时器与剪贴板使用
	themeOff    func()

	// 视图与筛选状态
	viewKind     model.View // todo / urgent / done / project
	projectID    string     // viewKind == project 时生效
	settingsOpen bool       // 是否处于设置页
	typeFilter   model.TaskType
	query        string // 已归一化（去首尾空白 + 小写）的搜索词
	page         int
	pageSize     int
	detailID     string // 当前打开的需求详情卡片对应的任务 ID

	// 速录状态（录入后保留用户选择，便于连续录入同项目需求）
	composerProject string
	composerType    model.TaskType
	dueKey          string
	customDue       *time.Time

	// 跨 Dynamic 重建持久存在的局部信号
	rev         *ui.Signal[int]
	clock       *ui.Signal[int64]
	searchSig   *ui.Signal[string]
	draftSig    *ui.Signal[string]
	toastSig    *ui.Signal[toastState]
	toastOpen   *ui.Signal[bool]
	detailOpen  *ui.Signal[bool]
	detailSave  *ui.Signal[string]
	customOpen  *ui.Signal[bool]
	customDueAt *ui.Signal[time.Time] // 自定义提醒时间选择器的当前值
	projPop     *ui.Signal[bool]
	typePop     *ui.Signal[bool]
	duePop      *ui.Signal[bool]
	sizePop     *ui.Signal[bool]

	// 批量删除二次确认弹窗（挂在根视图上，保证确认 / 取消都能完整播放退场动画）
	delOpen  *ui.Signal[bool]
	delCount int

	// 启动动画（仅正式入口开启；测试默认关闭，不干扰交互断言）
	launch     bool
	launchDone *ui.Signal[bool]
	launchAt   time.Time

	listScroll ui.Element // 当前列表滚动容器，用于翻页 / 切换筛选后回到顶部

	cancelClock func()
	noteGen     int
	noteCancel  func()
	toastSeq    int
	dirty       bool // 内存数据是否有尚未落盘的改动
}

// New 构造界面应用。loadErr 非空时进入只读临时模式：仍可体验界面，但不会写回本地文件。
func New(st *store.Store, data *model.Data, loadErr error) *App {
	if data == nil {
		data = model.DefaultData()
	}
	if len(data.Projects) == 0 {
		data.Projects = model.DefaultProjects()
	}
	if !data.Settings.Theme.Valid() {
		data.Settings.Theme = model.ThemeLight
	}
	a := &App{
		historyOpen:  ui.NewSignal(false),
		trashOpen:    ui.NewSignal(false),
		releasesOpen: ui.NewSignal(false),
		workOpen:     ui.NewSignal(false),
		planOpen:     ui.NewSignal(false),
		undoOpen:     ui.NewSignal(false),
		finishing:    make(map[string]model.Task),
		store:        st,
		data:         data,
		loadErr:      loadErr,
		readOnly:     loadErr != nil,
		viewKind:     model.ViewTodo,
		typeFilter:   model.TypeAll,
		page:         1,
		pageSize:     sanitizePageSize(data.Settings.PageSize),
		composerType: model.TypeFeat,
		dueKey:       "30m",

		rev:         ui.NewSignal(0),
		clock:       ui.NewSignal(int64(0)),
		searchSig:   ui.NewSignal(""),
		draftSig:    ui.NewSignal(""),
		toastSig:    ui.NewSignal(toastState{}),
		toastOpen:   ui.NewSignal(false),
		detailOpen:  ui.NewSignal(false),
		detailSave:  ui.NewSignal(""),
		customOpen:  ui.NewSignal(false),
		customDueAt: ui.NewSignal(time.Time{}),
		delOpen:     ui.NewSignal(false),
		launchDone:  ui.NewSignal(false),
		projPop:     ui.NewSignal(false),
		typePop:     ui.NewSignal(false),
		duePop:      ui.NewSignal(false),
		sizePop:     ui.NewSignal(false),
	}
	if st != nil {
		if a.storePath = st.Path(); a.storePath == "" {
			if p, err := store.DefaultPath(); err == nil {
				a.storePath = p
			}
		}
	}
	if len(data.Projects) > 0 {
		a.composerProject = data.Projects[0].ID
	}
	a.imports = desktop.NewImportDialog(a)
	a.selected = make(map[string]bool)
	a.dark = data.Settings.Theme == model.ThemeDark
	a.applyCurrentTheme(a.dark)
	return a
}

// AttachWindow 绑定由 main 创建的主窗口，供顶栏按钮与主题切换使用。
func (a *App) AttachWindow(w *mygo.Window) {
	a.win = w
	a.applyWindowIcon()
	a.imports.Attach(w)
	w.OnHide(a.stopClock)
	w.OnShow(a.startClock)
	if !w.IsVisible() {
		a.stopClock()
	}
}

func (a *App) applyWindowIcon() {
	if a.win != nil {
		if err := a.win.SetIcon(icons.WindowPNG(a.data.Settings.AppIcon)); err != nil {
			a.Report("窗口图标更新失败：" + err.Error())
		}
	}
}

func (a *App) OnSaved(fn func())     { a.onSaved = fn }
func (a *App) Snapshot() *model.Data { return a.data }
func (a *App) Report(msg string)     { a.showToast(msg) }

// 跨窗口和批量修改仅在落盘成功后替换当前快照。
func (a *App) Commit(next *model.Data) bool {
	return a.commitData(next, true)
}

func (a *App) commitData(next *model.Data, record bool) bool {
	if a.readOnly || a.store == nil {
		a.showToast("只读临时模式，无法保存改动")
		return false
	}
	prev := a.data.Settings
	var undo *taskUndo
	// 版本归档会同时改变登记表和多个任务的归属，禁止仅撤销其中的任务变动。
	if record && !slices.Equal(a.data.Releases, next.Releases) {
		record = false
	}
	if record {
		undo = prepareUndo(a.data, next, a.now())
		if undo != nil && undo.removed > 1 && !a.beforeChange("delete") {
			return false
		}
	}
	next.PruneTrash(a.now())
	if prev.AutoStart != next.Settings.AutoStart {
		if err := desktop.SetAutoStart(next.Settings.AutoStart); err != nil {
			a.showToast("启动项修改失败：" + err.Error())
			return false
		}
	}
	if err := a.store.Save(next); err != nil {
		if prev.AutoStart != next.Settings.AutoStart {
			if rollback := desktop.SetAutoStart(prev.AutoStart); rollback != nil {
				a.showToast("保存失败，请检查系统启动项：" + rollback.Error())
				return false
			}
		}
		a.showToast("保存失败：" + err.Error())
		return false
	}
	if a.noteCancel != nil {
		a.noteCancel()
		a.noteCancel = nil
	}
	a.dirty = false
	a.data = next
	if a.imports.Open() {
		a.imports.RefreshPreview()
	}
	for id, prevTask := range a.finishing {
		if t, ok := next.TaskByID(id); !record || !ok || t.Status == prevTask.Status {
			delete(a.finishing, id)
		}
	}
	if undo != nil || !record {
		a.setUndo(undo)
	}
	if prev.Motion != next.Settings.Motion && a.ctx != nil {
		desktop.ApplyMotion(a.ctx, next.Settings.Motion)
	}
	if a.detailOpen.Peek() {
		if _, ok := next.TaskByID(a.detailID); !ok {
			a.workOpen.Set(false)
			a.detailOpen.Set(false)
		} else {
			a.detailSave.Set("已保存")
		}
	}
	for id := range a.selected {
		if _, ok := next.TaskByID(id); !ok {
			delete(a.selected, id)
		}
	}
	a.pageSize = next.Settings.PageSize
	if prev.AppIcon != next.Settings.AppIcon {
		a.applyWindowIcon()
	}
	if prev.Theme != next.Settings.Theme {
		dark := next.Settings.Theme == model.ThemeDark
		a.applyCurrentTheme(dark)
		if a.win != nil {
			if dark {
				mygo.Theme.SetSource(mygo.ThemeDark)
			} else {
				mygo.Theme.SetSource(mygo.ThemeLight)
			}
		}
	}
	a.invalidate()
	if a.onSaved != nil {
		a.onSaved()
	}
	return true
}

// sanitizePageSize 把设置里的每页条数限制为 DESIGN.md 允许的 10 / 20 / 50。
func sanitizePageSize(n int) int {
	switch n {
	case 10, 20, 50:
		return n
	default:
		return model.DefaultPageSize
	}
}

// now 返回界面时钟。在真实窗口中即系统时间；在测试器中跟随虚拟时钟。
func (a *App) now() time.Time {
	if a.ctx != nil {
		return a.ctx.Now()
	}
	return time.Now()
}

// invalidate 请求下一帧重建全部由 rev 驱动的动态区域。
func (a *App) invalidate() {
	if a.ctx != nil && a.data.Settings.Motion == "off" {
		a.ctx.DisableAnimations()
	}
	a.rev.Update(func(n int) int { return n + 1 })
}

// applyCurrentTheme 切换调色板、渐变与 MyGo 主题 / 提示浮层样式。
func (a *App) applyCurrentTheme(dark bool) {
	a.dark = dark
	a.pal = paletteFor(dark)
	a.ctaGradient = ui.LinearGradient{From: a.pal.accentFill, To: a.pal.sakura, Angle: 135}
	if a.rootCtx != nil {
		a.rootCtx.SetTheme(nativeTheme(a.pal, dark))
		a.rootCtx.SetTooltipStyle(tooltipStyle(a.pal, dark))
	}
}

// 托盘驻留时暂停主界面倒计时；到点提醒有独立调度，不依赖主窗口重绘。
func (a *App) stopClock() {
	if a.cancelClock != nil {
		a.cancelClock()
		a.cancelClock = nil
	}
}

func (a *App) startClock() {
	if a.cancelClock != nil || a.ctx == nil {
		return
	}
	last := time.UnixMilli(a.clock.Peek())
	if a.clock.Peek() == 0 {
		last = a.now()
	}
	var tick func()
	tick = func() {
		if a.ctx == nil {
			return
		}
		now := a.now()
		refresh := last.YearDay() != now.YearDay() || last.Year() != now.Year()
		if a.viewKind == model.ViewUrgent && !a.settingsOpen {
			for _, task := range a.data.Tasks {
				if task.IsUrgent(last) != task.IsUrgent(now) {
					refresh = true
					break
				}
			}
		}
		last = now
		a.clock.Set(now.UnixMilli())
		if refresh {
			a.invalidate()
		}
		a.cancelClock = a.ctx.After(time.Second, tick)
	}
	tick()
}

// View 返回主窗口的根视图，只在窗口创建时执行一次。
func (a *App) View() {
	c := ui.Current()
	a.rootCtx = c
	a.ctx = c
	desktop.ApplyMotion(c, a.data.Settings.Motion)
	ui.Shortcut(ui.Ctrl, ui.KeyZ, func() {
		if !c.FocusTakesText() && !c.FocusInOverlay() && !c.ShortcutRepeated() {
			a.UndoLast()
		}
	})
	a.applyCurrentTheme(a.data.Settings.Theme == model.ThemeDark)
	if a.themeOff == nil {
		// 框架级主题变化（例如系统外观切换或托盘菜单）时同步重绘。
		a.themeOff = mygo.Theme.OnUpdated(func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.applyCurrentTheme(mygo.Theme.IsDark())
				a.invalidate()
			})
		})
		ui.OnCleanup(func() {
			if a.themeOff != nil {
				a.themeOff()
				a.themeOff = nil
			}
		})
	}
	if a.win == nil || a.win.IsVisible() {
		a.startClock()
	}
	ui.OnCleanup(a.stopClock)

	// 第一层：整窗壳体（顶栏 + 侧栏直接生长在这一层上，无横线也无竖线分割）。
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip), s.Gap(0),
		s.Dynamic(func() s.Attr {
			_ = a.rev.Get()
			return s.Background(a.pal.sidebar)
		}),
	).Children(func() {
		a.topBar()
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			a.sideBar()
			// 第二层：浮在第一层之上的右侧主内容大卡片（四边全圆角，右边与底边留出壳体边距）。
			ui.Box().Style(
				s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
				s.Padding(0, paneGap, paneGap, 0),
			).Children(func() {
				ui.Box().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Radius(radiusPane), s.BorderWidth(1), s.Overflow(s.Clip),
					s.Dynamic(func() s.Attr {
						_ = a.rev.Get()
						return s.Of(
							s.Background(a.pal.paper),
							s.BorderColor(a.pal.lineSubtle),
							s.Shadow(a.pal.cardShadow),
						)
					}),
				).Children(func() {
					ui.DynamicOn(a.paneKey, func(string) {
						// 视图 / 设置页切换：白卡内容 280ms 轻微上浮淡入，旧页立即让位。
						ui.Column().Style(
							s.Width(s.Fill), s.Height(s.Fill),
							ui.Animate(paneSwapMotion),
							s.Enter(s.Opacity(0), s.Translate(0, 10)),
						).Children(func() { a.paneContent() })
					})
				})
			})
		})
	})

	a.toastOverlay()
	a.detailDialog()
	a.deleteDialog()
	a.imports.View()
	a.historyDialog()
	a.trashDialog()
	a.releasesDialog()
	a.workDialog()
	a.planDialog()
	a.undoBanner()
	a.launchOverlay()
}

// paneKey 决定右侧白卡何时整体重建：列表视图切换或进出设置页时重建，
// 同一视图内的录入、筛选、翻页只通过 rev 刷新局部 Dynamic 区域，保留输入框焦点。
func (a *App) paneKey() string {
	// 必须读取 rev，键的 memo 才会在 invalidate 后重新求值并触发白卡重建。
	_ = a.rev.Get()
	key := "todo"
	switch {
	case a.settingsOpen:
		key = "settings"
	case a.viewKind == model.ViewProject:
		key = "project:" + a.projectID
	case a.viewKind == model.ViewUrgent:
		key = "urgent"
	case a.viewKind == model.ViewDone:
		key = "done"
	}
	// 主题也纳入 Key：换肤时整张白卡一并重建，静态底色与描边不会残留旧主题。
	if !a.settingsOpen && a.versionProject != "" {
		key += "/" + a.versionProject + "/" + a.versionFilter
	}
	if a.dark {
		return "dark:" + key
	}
	return "light:" + key
}

// paneContent 渲染右侧白卡内的页面。
func (a *App) paneContent() {
	if a.settingsOpen {
		a.settingsPane()
		return
	}
	a.listPane()
}

// topBar 是 46px 一体化顶栏：左侧软件图标 +「小玉云笈」，右侧主题切换、最小化与关闭。
func (a *App) topBar() {
	ui.Dynamic(func() {
		_ = a.rev.Get()
		pal := a.pal
		ui.Row().Style(
			s.Height(TopBarHeight), s.Width(s.Fill), s.NoShrink(true),
			s.Padding(0, 12, 0, 16), s.Align(s.Center),
			s.Background(pal.sidebar),
		).DragWindow().Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Image(icons.Bitmap(a.data.Settings.AppIcon)).Style(s.Width(32), s.Height(32), s.NoShrink(true))
				ui.Text(AppName).Style(
					s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(pal.ink),
					s.NoWrap(true), s.LetterSpacing(0.2),
				)
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(0))

			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
				// 深浅主题切换。
				themeLabel, themeIcon, themeTip := "深色", iconMoon, "切换到深色主题"
				if a.dark {
					themeLabel, themeIcon, themeTip = "浅色", iconSun, "切换到浅色主题"
				}
				themeBtn := motionPillButton().Key("theme-toggle").Label("切换主题").Style(
					s.Height(28), s.Padding(0, 11), s.Radius(radiusPill),
					s.Background(pal.surface), s.BorderWidth(1), s.BorderColor(pal.line),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
					s.Hover(s.Background(pal.hover)), s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Icon(themeIcon).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(pal.ink))
					ui.Text(themeLabel).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(pal.ink), s.NoWrap(true))
				})
				themeBtn.Tooltip(themeTip)
				themeBtn.OnClick(a.toggleTheme)

				ui.Box().Style(s.Width(4))

				a.topIconButton("minimize", "最小化", iconMin, pal.muted, pal.hover, pal.ink, func() {
					if a.win != nil {
						a.win.Minimize()
					}
				})
				a.topIconButton("close", "关闭", iconClose, pal.muted, pal.accent, s.Hex("#ffffff"), func() {
					if a.win != nil {
						a.win.Close()
					}
				})
			})
		})
	})
}

// topIconButton 是顶栏的最小化 / 关闭方形图标按钮，悬停时底色与图标色一起变化。
func (a *App) topIconButton(key, label string, icon *ui.SVG, fg, hoverBg, hoverFg s.Color, onClick func()) ui.Element {
	hover := ui.NewSignal(false)
	b := closeButton().Key("win-"+key).Label(label).Style(
		s.Width(30), s.Height(28), s.Radius(radiusSmall),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Transparent), s.Hover(s.Background(hoverBg)),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Icon(icon).Style(s.Width(15), s.Height(15), s.Dynamic(func() s.Attr {
			if hover.Get() {
				return s.TextColor(hoverFg)
			}
			return s.TextColor(fg)
		}))
	})
	b.OnHover(hover.Set)
	b.OnClick(onClick)
	return b
}

// closeButton 对应工具箱里按压更深的关闭类按钮。
func closeButton() ui.Element {
	return ui.ButtonBase().Style(ui.Animate(motionPress), s.Pressed(s.Scale(0.88)))
}

// sideBar 是 174px 左侧导航栏：直接落在壳体上，顶部主视图 + 项目卷宗，底部固定设置入口。
func (a *App) sideBar() {
	ui.Column().Style(
		s.Width(sidebarW), s.Height(s.Fill), s.NoShrink(true),
		s.Padding(6, sidebarPadX, paneGap+2, sidebarPadX),
		s.Justify(s.SpaceBetween), s.Overflow(s.Clip),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.rev.Get()
			a.sidebarNav()
		})
		ui.Dynamic(func() {
			_ = a.rev.Get()
			a.sidebarFooter()
		})
	})
}

// sidebarNav 渲染主视图与项目卷宗两组导航项。
func (a *App) sidebarNav() {
	pal := a.pal
	now := a.now()
	counts := a.data.Counts(now)
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		a.navItem("view-todo", "全部待办", iconTodo, nil,
			func() string { return strconv.Itoa(counts.Todo) },
			a.isView(model.ViewTodo, ""), func() { a.selectView(model.ViewTodo, "") })
		a.navItem("view-urgent", "即将到期", iconClock, nil,
			func() string { _ = a.clock.Get(); return strconv.Itoa(a.data.Counts(a.now()).Urgent) },
			a.isView(model.ViewUrgent, ""), func() { a.selectView(model.ViewUrgent, "") })
		a.navItem("view-done", "已完成", iconDone, nil,
			func() string { return strconv.Itoa(counts.Done) },
			a.isView(model.ViewDone, ""), func() { a.selectView(model.ViewDone, "") })

		// 极细水平分割线下面放项目卷宗。
		dividerEl(pal.line, 8, 8)

		for _, raw := range a.data.Projects {
			project := raw
			n := counts.Projects[project.ID]
			var dot *s.Color
			if col, err := s.ParseHex(project.Color); err == nil {
				dot = &col
			}
			a.navItem("project-"+project.ID, project.Name, nil, dot,
				func() string { return strconv.Itoa(n) },
				a.isView(model.ViewProject, project.ID), func() { a.selectView(model.ViewProject, project.ID) })
		}
	})
}

// sidebarFooter 渲染底部固定的极简设置入口。
func (a *App) sidebarFooter() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		a.navItem("settings", "设置", iconGear, nil, nil, a.settingsOpen, a.openSettings)
	})
}

// isView 判断某个导航项是否为当前选中项。
func (a *App) isView(kind model.View, projectID string) bool {
	if a.settingsOpen || a.viewKind != kind {
		return false
	}
	if kind == model.ViewProject {
		return a.projectID == projectID
	}
	return true
}

// navItem 渲染单个侧栏导航项：选中态为纯白圆角卡片 + 左侧 3px 玫红竖条 + 玫红文字与图标，
// 未选中项悬停时底色与文字一起提亮。白卡通过共享 Match Key 在导航项之间平滑滑动。
func (a *App) navItem(key, label string, icon *ui.SVG, dot *s.Color, count func() string, selected bool, onClick func()) ui.Element {
	pal := a.pal
	hover := ui.NewSignal(false)

	pillBg := pal.paper
	if a.dark {
		pillBg = pal.surface
	}
	fgAttr := func() s.Attr {
		if selected {
			return s.TextColor(pal.accent)
		}
		if hover.Get() {
			return s.TextColor(pal.ink)
		}
		return s.TextColor(pal.muted)
	}

	attrs := []s.Attr{
		ui.Animate(motionPress), s.Pressed(s.Scale(0.98)),
		s.Position(s.Relative), s.Width(s.Fill), s.Height(navItemHeight),
		s.Padding(0, 10, 0, 11), s.Radius(radiusControl),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(9),
		s.Background(s.Transparent), s.Cursor(s.CursorPointer), s.NoShrink(true),
	}
	if selected {
		attrs = append(attrs, s.ZIndex(1))
	} else {
		attrs = append(attrs, s.Hover(s.Background(pal.hover)))
	}

	b := motionButton().Key("nav-" + key).Label(label).Style(attrs...)
	if count != nil {
		b.Label(label + "（" + count() + " 项）")
	}
	b.OnHover(hover.Set)
	b.Children(func() {
		if selected {
			a.navPill(pillBg)
		}
		if dot != nil {
			// 项目色点对齐到与线性图标相同的 15px 视觉槽位。
			ui.Box().Style(
				s.Position(s.Relative), s.ZIndex(2), s.Width(15), s.Height(15),
				s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(*dot))
			})
		} else if icon != nil {
			ui.Icon(icon).Style(s.Position(s.Relative), s.ZIndex(2), s.Width(15), s.Height(15), s.NoShrink(true), s.Dynamic(fgAttr))
		}

		weight := s.Medium
		if selected {
			weight = s.Bold
		}
		ui.Text(label).Style(
			s.Position(s.Relative), s.ZIndex(2), s.FontSize(13), s.FontWeight(weight),
			s.NoWrap(true), s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.Dynamic(fgAttr),
		)

		if count != nil {
			badgeAttrs := []s.Attr{
				s.Position(s.Relative), s.ZIndex(2), s.FontSize(11), s.FontWeight(s.Bold),
				s.Padding(1, 6), s.Radius(radiusPill), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if selected {
						return s.Of(s.Background(pal.accentSoft), s.TextColor(pal.accent))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(pal.muted))
				}),
			}
			ui.Text(count).Style(badgeAttrs...)
		}
	})
	b.OnClick(onClick)
	return b
}

// navPill 是侧栏当前选中项的纯白圆角卡片 + 左侧 3px 玫红竖条。
func (a *App) navPill(bg s.Color) ui.Element {
	return ui.Box().PassThrough(true).Style(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(0),
		s.Background(bg), s.Radius(radiusControl), s.Shadow(a.pal.selectedShadow),
		ui.Animate(&ui.Transition{Animation: motionSelect, Match: navPillMatch}),
	).Children(func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(9), s.Bottom(9), s.Width(3),
			s.Radius(2), s.Background(a.pal.accent),
		)
	}).Key("nav-pill").Label("侧栏选中项")
}

// closePopovers 收起全部下拉浮层信号。
func (a *App) closePopovers() {
	a.projPop.Set(false)
	a.typePop.Set(false)
	a.duePop.Set(false)
	a.sizePop.Set(false)
}

// resetScroll 把右侧列表滚回顶部。
func (a *App) resetScroll() {
	if a.listScroll.Valid() {
		a.listScroll.ScrollTo(0, 0)
	}
}

// selectView 切换到指定列表视图（主视图或项目卷宗），自动回到第 1 页。
func (a *App) selectView(kind model.View, projectID string) {
	a.versionProject, a.versionFilter = "", ""
	clear(a.finishing)
	a.clearSelection()
	a.closePopovers()
	a.settingsOpen = false
	a.viewKind = kind
	a.projectID = ""
	if kind == model.ViewProject {
		a.projectID = projectID
		// 进入项目卷宗时把速录所属项目同步为该卷宗，避免录到别的项目里看不到。
		if _, ok := a.data.ProjectByID(projectID); ok {
			a.composerProject = projectID
		}
	}
	a.page = 1
	a.resetScroll()
	a.invalidate()
}

// openSettings 打开克制的设置页。
func (a *App) openSettings() {
	a.clearSelection()
	a.closePopovers()
	a.settingsOpen = true
	a.resetScroll()
	a.invalidate()
}

// viewTitle 返回右上白卡标题与副标题。
func (a *App) viewTitle() (title, sub string) {
	if a.settingsOpen {
		return "设置", "外观、贴边抽屉、提醒与本地数据"
	}
	if a.versionProject != "" {
		v := a.versionFilter
		if v == "" {
			v = "未排期"
		}
		kind := "待办"
		if a.viewKind == model.ViewDone {
			kind = "已完成"
		}
		return v, a.projectName(a.versionProject) + " · " + kind
	}
	switch a.viewKind {
	case model.ViewUrgent:
		return "即将到期", "1 小时内到期或已到点的优先需求"
	case model.ViewDone:
		return "已完成归档", "支持撤回误点 · 可一键整理成更新日志"
	case model.ViewProject:
		name := a.projectName(a.projectID)
		return name, "当前项目卷宗下的待办需求"
	default:
		return "全部待办", "点击标题查看详情 · 右键安排版本或复制开发任务"
	}
}

// projectName 返回项目展示名；未知项目回退为原始 ID，避免出现空白标签。
func (a *App) projectName(id string) string {
	if n := a.data.ProjectName(id); n != "" {
		return n
	}
	if id == "" {
		return "未归类"
	}
	return id
}

// projectColor 返回项目圆点颜色，未知或非法色值回退为次级文字色。
func (a *App) projectColor(id string) s.Color {
	if p, ok := a.data.ProjectByID(id); ok {
		if col, err := s.ParseHex(p.Color); err == nil {
			return col
		}
	}
	return a.pal.muted
}

// saveNow 立即把内存数据原子落盘；只读临时模式或未绑定存储时静默跳过。
func (a *App) saveNow() {
	if a.noteCancel != nil {
		a.noteCancel()
		a.noteCancel = nil
	}
	if a.store == nil || a.data == nil || a.readOnly {
		a.dirty = false
		return
	}
	a.data.PruneTrash(a.now())
	if err := a.store.Save(a.data); err != nil {
		a.dirty = true
		a.detailSave.Set("保存失败")
		a.showToast("保存失败：" + err.Error())
		return
	}
	a.dirty = false
	a.detailSave.Set("已保存")
	if a.onSaved != nil {
		a.onSaved()
	}
}

// Flush 立即落盘尚未保存的备注或设置改动，在窗口关闭与应用退出前调用。
func (a *App) Flush() {
	if a.workOpen.Peek() && a.flushWork != nil {
		a.flushWork()
	}
	a.noteGen++
	if a.noteCancel != nil {
		a.noteCancel()
		a.noteCancel = nil
	}
	if !a.dirty || a.store == nil || a.data == nil || a.readOnly {
		a.dirty = false
		return
	}
	a.saveNow()
}

// scheduleNoteSave 在备注停顿 600ms 后自动落盘，连续输入只保留最后一次防抖。
func (a *App) scheduleNoteSave() {
	a.dirty = true
	if !a.readOnly && a.store != nil {
		a.detailSave.Set("保存中…")
	}
	a.noteGen++
	gen := a.noteGen
	if a.noteCancel != nil {
		a.noteCancel()
		a.noteCancel = nil
	}
	if a.readOnly || a.ctx == nil {
		return
	}
	a.noteCancel = a.ctx.After(600*time.Millisecond, func() {
		a.noteCancel = nil
		if gen == a.noteGen {
			a.saveNow()
		}
	})
}

// updateNote 即时更新内存中的备注并安排防抖保存；不触发 rev 重建，避免打断正在输入的备注框。
func (a *App) updateNote(id, note string) {
	t, ok := a.data.TaskByID(id)
	if !ok || t.Note == note {
		return
	}
	t.Note = note
	a.scheduleNoteSave()
}

// updateSettings 修改设置并立即落盘，然后刷新界面。
func (a *App) updateSettings(mut func(*model.Settings)) {
	next := a.data.Clone()
	mut(&next.Settings)
	a.Commit(next)
}

// toggleTheme 在浅色与深色之间切换，并同步设置、框架外观与托盘。
func (a *App) toggleTheme() {
	if a.dark {
		a.setTheme(model.ThemeLight)
	} else {
		a.setTheme(model.ThemeDark)
	}
}

// setTheme 应用并持久化主题偏好。
func (a *App) setTheme(theme model.Theme) {
	if !theme.Valid() {
		theme = model.ThemeLight
	}
	if a.data.Settings.Theme != theme {
		a.updateSettings(func(st *model.Settings) { st.Theme = theme })
	}
}

// setPageSize 修改主界面每页条数并回到第 1 页。
func (a *App) setPageSize(size int) {
	size = sanitizePageSize(size)
	if a.data.Settings.PageSize != size {
		a.updateSettings(func(st *model.Settings) { st.PageSize = size })
	}
	a.clearSelection()
	a.pageSize = a.data.Settings.PageSize
	a.page = 1
	a.sizePop.Set(false)
	a.resetScroll()
	a.invalidate()
}

// openDataDir 在资源管理器中定位当前数据文件；路径未知时给出轻提示。
func (a *App) openDataDir() {
	if a.storePath == "" {
		a.showToast("尚未确定本地数据文件位置")
		return
	}
	dir := filepath.Dir(a.storePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.showToast("无法创建数据目录：" + err.Error())
		return
	}
	if runtime.GOOS == "windows" {
		// explorer 在定位已存在文件时会选中它，这里优先选中 data.json 方便备份。
		if _, err := os.Stat(a.storePath); err == nil {
			_ = exec.Command("explorer.exe", "/select,", a.storePath).Start()
			return
		}
	}
	if err := exec.Command("explorer.exe", dir).Start(); err != nil {
		a.showToast("无法打开数据目录：" + err.Error())
	}
}

// showToast 在窗口底部弹出一条 2.2 秒的轻提示。
func (a *App) showToast(msg string) {
	if msg == "" {
		return
	}
	a.toastSeq++
	seq := a.toastSeq
	a.toastSig.Set(toastState{Seq: seq, Msg: msg})
	a.toastOpen.Set(true)
	if a.ctx == nil {
		return
	}
	a.ctx.After(2200*time.Millisecond, func() {
		if a.toastSig.Peek().Seq == seq {
			// 只收起开关，保留当前文案让 Snackbar 沿原路滑落退场，不硬切消失。
			a.toastOpen.Set(false)
		}
	})
}

// toastOverlay 是挂在根视图底部的轻提示层，不拦截指针。
// 采用 CrychicUI 的 feedback.Snackbar：自下方滑入、到点沿原路滑落淡出（从哪来回哪去）。
func (a *App) toastOverlay() {
	ui.Box().PassThrough(true).Style(
		s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(24), s.ZIndex(50),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Dynamic(func() {
			t := a.toastSig.Get()
			if t.Seq == 0 || t.Msg == "" {
				return
			}
			feedback.Snackbar(t.Msg, "", nil, a.toastOpen)
		})
	})
}

// humanDuration 把正时长压缩成克制的中文时长（分钟 / 小时 / 天）。
func humanDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		sec := int(d.Round(time.Second) / time.Second)
		if sec < 1 {
			sec = 1
		}
		return fmt.Sprintf("%d 秒", sec)
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟", int(d/time.Minute))
	case d < 24*time.Hour:
		h := int(d / time.Hour)
		m := int((d % time.Hour) / time.Minute)
		if m == 0 {
			return fmt.Sprintf("%d 小时", h)
		}
		return fmt.Sprintf("%d 小时 %d 分", h, m)
	default:
		days := int(d / (24 * time.Hour))
		h := int((d % (24 * time.Hour)) / time.Hour)
		if h == 0 {
			return fmt.Sprintf("%d 天", days)
		}
		return fmt.Sprintf("%d 天 %d 小时", days, h)
	}
}

// formatRemaining 生成「即将到期」或「已逾期」的相对时间文案。
func formatRemaining(due, now time.Time) string {
	diff := due.Sub(now)
	if diff <= 0 {
		late := -diff
		if late < time.Minute {
			return "已到点"
		}
		return "已逾期 " + humanDuration(late)
	}
	if diff < time.Minute {
		sec := int((diff + time.Second - 1) / time.Second)
		return fmt.Sprintf("%d 秒后", sec)
	}
	if diff < time.Hour {
		min := int((diff + time.Minute - 1) / time.Minute)
		return fmt.Sprintf("%d 分钟后", min)
	}
	if diff < 24*time.Hour {
		min := int((diff + time.Minute - 1) / time.Minute)
		h := min / 60
		m := min % 60
		if m == 0 {
			return fmt.Sprintf("%d 小时后", h)
		}
		return fmt.Sprintf("%d 小时 %d 分后", h, m)
	}
	// 超过一天时直接展示具体日期时间，避免「27 小时后」难以换算。
	return formatDueDate(due, now)
}

// formatDueDate 生成提醒时间的绝对日期文案：同年省略年份，跨年补全年份。
func formatDueDate(due, now time.Time) string {
	if due.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日 %02d:%02d", int(due.Month()), due.Day(), due.Hour(), due.Minute())
	}
	return fmt.Sprintf("%d年%d月%d日 %02d:%02d", due.Year(), int(due.Month()), due.Day(), due.Hour(), due.Minute())
}

// formatClockMinute 生成「12-27 03:40」样式的完成时间；同一天只显示时分。
func formatClockMinute(ms int64, now time.Time) string {
	t := time.UnixMilli(ms).In(now.Location())
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
	}
	if t.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日 %02d:%02d", int(t.Month()), t.Day(), t.Hour(), t.Minute())
	}
	return fmt.Sprintf("%d年%d月%d日 %02d:%02d", t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute())
}

// trimQuery 归一化搜索词：去掉首尾空白并转小写，便于与 model.FilterTasks 匹配。
func trimQuery(q string) string {
	return strings.ToLower(strings.TrimSpace(q))
}

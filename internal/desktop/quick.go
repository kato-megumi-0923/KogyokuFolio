package desktop

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// 速记面板窗口尺寸（DIP）：外圈 12px 留给圆角与柔和阴影，内层卡片居中。
const (
	quickPanelW = 548
	quickPanelH = 344
)

const (
	quickDefaultAccelerator = "Ctrl+Alt+Space"
	quickHotkeyID           = "quick-capture"
)

// quickCapture 保存全局快捷键速记的运行时状态。零值可用，Install 时无需显式初始化。
type quickCapture struct {
	ctrl       *Controller
	registered string // 当前已通过 MyGo 注册的加速键；空表示未注册
	panel      quickWindow
	open       bool
	prevFocus  uintptr // 按下快捷键前的前台窗口，关闭面板时归还
	closing    bool

	ready bool
	ctx   *ui.Context
	input ui.Element
	draft *ui.Signal[string]
	rev   *ui.Signal[int]
	quickOptions
}

// 全局面板和抽屉复用选项与录入逻辑，各自持有选择和弹层状态。
type quickOptions struct {
	project     *ui.Signal[string]
	taskType    *ui.Signal[string]
	due         *ui.Signal[string]
	notice      *ui.Signal[quickNotice]
	projectOpen *ui.Signal[bool]
	typeOpen    *ui.Signal[bool]
	dueOpen     *ui.Signal[bool]
}

// quickNotice 是面板状态行上的一条提示；ok 为 true 时用成功色显示。
type quickNotice struct {
	text string
	ok   bool
}

// quickWindow 是速记面板实际用到的窗口能力，测试可替换为假窗口而不启动真实桌面。
type quickWindow interface {
	Show()
	Focus()
	Hide()
	IsVisible() bool
	IsFocused() bool
	NativeHandle() uintptr
	SetBounds(r mygo.Rectangle)
}

// 以下变量是测试缝：生产环境走 MyGo 原生 API，测试替换后不需要真实桌面。
var (
	quickRegisterHotkey = func(acc string, fn func()) error {
		return mygo.GlobalShortcut.RegisterWith(acc, mygo.GlobalShortcutOptions{
			ID:          quickHotkeyID,
			Description: "小玉云笈速记",
		}, fn)
	}
	quickUnregisterHotkey    = func(acc string) { mygo.GlobalShortcut.Unregister(acc) }
	quickForegroundWindow    = func() uintptr { h, _, _ := foregroundWindow.Call(); return h }
	quickSetForegroundWindow = func(h uintptr) { setForeground.Call(h) }
	quickSuppressed          = suppressed
	quickNewWindow           = newQuickWindow
)

var (
	quickProblemMu sync.RWMutex
	quickProblem   string
)

// QuickKeyProblem 返回全局快捷键速记当前不可用的原因；空字符串表示正常（已注册或已关闭）。
//
// 典型情况是设置里的快捷键已被其他程序注册：此时不会抢占，只在此报告，
// 设置界面可据此提示用户换用其它备选快捷键。
func QuickKeyProblem() string {
	quickProblemMu.RLock()
	defer quickProblemMu.RUnlock()
	return quickProblem
}

func quickSetProblem(text string) {
	quickProblemMu.Lock()
	quickProblem = text
	quickProblemMu.Unlock()
}

// quickAccelerator 把 Settings.QuickKey 规范成 MyGo 加速键。
// 空值取默认 Ctrl+Alt+Space；"off" 表示关闭；另外支持两个备选；ok=false 表示设置值不受支持。
func quickAccelerator(raw string) (acc string, ok bool) {
	compact := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), " ", ""))
	switch compact {
	case "":
		return quickDefaultAccelerator, true
	case "off":
		return "", true
	case "ctrl+alt+space":
		return "Ctrl+Alt+Space", true
	case "ctrl+shift+space":
		return "Ctrl+Shift+Space", true
	case "alt+space":
		return "Alt+Space", true
	default:
		return "", false
	}
}

// syncQuickKey 在 Install 时与每次 Changed 时调用：按 Settings.QuickKey 注册、切换或释放速记快捷键。
func (c *Controller) syncQuickKey() {
	if c == nil {
		return
	}
	q := &c.quick
	q.init(c)
	if c.stopped {
		q.release()
		quickSetProblem("")
		return
	}
	var raw string
	if c.host != nil {
		if d := c.host.Snapshot(); d != nil {
			raw = d.Settings.QuickKey
		}
	}
	acc, ok := quickAccelerator(raw)
	if !ok {
		q.release()
		quickSetProblem(fmt.Sprintf("速记快捷键设置无效：%q，请在设置中选择可用快捷键", strings.TrimSpace(raw)))
		return
	}
	if acc == "" {
		q.release()
		quickSetProblem("")
		q.refresh()
		return
	}
	if q.registered == acc {
		quickSetProblem("")
		q.refresh()
		return
	}
	// 先释放本应用此前注册的加速键（只释放自己的），再注册新的；新键冲突时绝不抢占。
	q.release()
	if err := quickRegisterHotkey(acc, c.quickTrigger); err != nil {
		quickSetProblem(fmt.Sprintf("快捷键 %s 已被其他程序占用，速记暂不可用；可在设置中换用其他快捷键", acc))
		return
	}
	q.registered = acc
	quickSetProblem("")
	q.refresh()
}

// stopQuickKey 在退出时调用：收起速记面板、释放本应用注册的快捷键并清空状态。
func (c *Controller) stopQuickKey() {
	if c == nil {
		return
	}
	c.quick.dismiss(false)
	c.quick.release()
	quickSetProblem("")
}

// release 只注销 quickCapture 自己登记的加速键；没有登记时什么也不做。
func (q *quickCapture) release() {
	if q.registered == "" {
		return
	}
	acc := q.registered
	q.registered = ""
	quickUnregisterHotkey(acc)
}

// quickTrigger 是全局快捷键的回调（MyGo 保证在主线程执行）。
func (c *Controller) quickTrigger() {
	if c == nil || c.stopped {
		return
	}
	if c.quickBlockedNow() {
		// 全屏游戏 / 视频、锁屏或休眠期间不弹速记面板，也不抢占前台。
		if c.quick.open {
			c.quick.dismiss(true)
		}
		return
	}
	c.quick.present(c)
}

// quickBlockedNow 判断此刻是否应避让：锁屏、休眠，或开启了全屏避让且前台是全屏应用。
func (c *Controller) quickBlockedNow() bool {
	if c.locked || c.sleeping {
		return true
	}
	if c.host == nil {
		return false
	}
	d := c.host.Snapshot()
	if d == nil || !d.Settings.FullscreenSuppress {
		return false
	}
	return quickSuppressed(c.display)
}

// init 按需创建面板信号；零值 quickCapture 由 Install 时的 syncQuickKey 首次初始化。
func (q *quickCapture) init(c *Controller) {
	q.ctrl = c
	if q.ready {
		return
	}
	q.ready = true
	q.draft = ui.NewSignal("")
	q.rev = ui.NewSignal(0)
	q.quickOptions = newQuickOptions("")
}

func newQuickOptions(project string) quickOptions {
	var q quickOptions
	q.project = ui.NewSignal(project)
	q.taskType = ui.NewSignal(string(model.TypeFeat))
	q.due = ui.NewSignal("none")
	q.notice = ui.NewSignal(quickNotice{})
	q.projectOpen = ui.NewSignal(false)
	q.typeOpen = ui.NewSignal(false)
	q.dueOpen = ui.NewSignal(false)
	return q
}

// refresh 在数据或设置变更后校正面板：项目被删除时退回有效项目。
// 面板开着时不重建输入框，避免 Shift+Enter 连续录入时丢焦点和草稿。
func (q *quickCapture) refresh() {
	if !q.ready || !q.open || q.ctrl == nil || q.ctrl.host == nil {
		return
	}
	d := q.ctrl.host.Snapshot()
	if d == nil {
		return
	}
	if _, ok := d.ProjectByID(q.project.Peek()); !ok {
		q.project.Set(quickProjectChoice(d))
	}
}

// present 在主显示器工作区居中展示面板，并把键盘焦点交给输入框。
func (q *quickCapture) present(c *Controller) {
	if c == nil || c.stopped {
		return
	}
	q.init(c)
	if q.open && q.panel != nil {
		// 已打开时再按快捷键：只把面板提到前台并聚焦输入框，保留打开前的焦点记录。
		q.panel.Show()
		q.panel.Focus()
		q.focusLater()
		return
	}
	if q.panel == nil {
		q.panel = quickNewWindow(c, q)
		if q.panel == nil {
			return
		}
	}
	var d *model.Data
	if c.host != nil {
		d = c.host.Snapshot()
	}
	q.open = true
	// 记录按下快捷键前的前台窗口，关闭时归还；速记只激活自己的面板，绝不唤出托盘里的主窗口。
	q.prevFocus = quickForegroundWindow()
	q.project.Set(quickProjectChoice(d))
	q.taskType.Set(string(model.TypeFeat))
	q.due.Set("none")
	q.notice.Set(quickNotice{})
	q.closePopovers()
	q.rev.Update(func(n int) int { return n + 1 })
	q.panel.SetBounds(quickPanelBounds(quickWorkArea(c)))
	q.panel.Show()
	q.panel.Focus()
	q.focusLater()
}

// quickWorkArea 优先返回显示器的可用工作区，缺失时退回整块屏幕范围。
func quickWorkArea(c *Controller) mygo.Rectangle {
	area := c.display.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = c.display.Bounds
	}
	return area
}

// quickPanelBounds 把面板居中放进工作区；工作区比面板小时贴齐左上角，不越出屏幕。
func quickPanelBounds(area mygo.Rectangle) mygo.Rectangle {
	x, y := area.X, area.Y
	if area.Width > quickPanelW {
		x += (area.Width - quickPanelW) / 2
	}
	if area.Height > quickPanelH {
		y += (area.Height - quickPanelH) / 2
	}
	return mygo.Rectangle{X: x, Y: y, Width: quickPanelW, Height: quickPanelH}
}

// focusLater 在下一轮消息循环把键盘焦点交给输入框，等窗口真正显示、视图挂载完成。
func (q *quickCapture) focusLater() {
	if q.ctx == nil {
		return
	}
	q.ctx.Post(func() {
		if q.open {
			q.focusInput()
		}
	})
}

func (q *quickCapture) focusInput() {
	q.input.Focus()
}

// dismiss 关闭面板。restore 为 true 且面板仍持有前台时，先把前台还给打开前的窗口再隐藏，
// 避免 Windows 在隐藏后把焦点交给同进程的主窗口或其它置顶浮窗。
func (q *quickCapture) dismiss(restore bool) {
	if q.closing {
		return
	}
	q.closing = true
	defer func() { q.closing = false }()
	wasOpen := q.open
	q.open = false
	q.closePopovers()
	if q.panel != nil {
		if restore && wasOpen && q.panel.IsFocused() && q.prevFocus != 0 && q.prevFocus != q.panel.NativeHandle() {
			quickSetForegroundWindow(q.prevFocus)
		}
		if q.panel.IsVisible() {
			q.panel.Hide()
		}
	}
	q.prevFocus = 0
	if q.ctrl != nil && q.ctrl.island.pending {
		q.ctrl.resumeReminder()
	}
}

// handleBlur 处理面板失焦：用户点到了别的窗口，只收起面板，不抢回焦点。
func (q *quickCapture) handleBlur() {
	if q.closing || !q.open {
		return
	}
	q.dismiss(false)
}

// handleClose 处理面板的关闭请求（Alt+F4 等）：与 Esc 一样归还焦点。
func (q *quickCapture) handleClose() {
	q.dismiss(true)
}

// closePopovers 收起所有下拉浮层，并报告此前是否有浮层展开。
func (q *quickOptions) closePopovers() bool {
	if q.projectOpen == nil {
		return false
	}
	was := q.projectOpen.Peek() || q.typeOpen.Peek() || q.dueOpen.Peek()
	q.projectOpen.Set(false)
	q.typeOpen.Set(false)
	q.dueOpen.Set(false)
	return was
}

// onTextKey 处理输入框里的功能键：Esc 关闭并归还焦点，Enter 保存关闭，Shift+Enter 保存继续。
func (q *quickCapture) onTextKey(k ui.TextKey) bool {
	switch k.Key {
	case ui.KeyEscape:
		if k.Mods != 0 {
			return false
		}
		if q.closePopovers() {
			return true
		}
		q.dismiss(true)
		return true
	case ui.KeyEnter:
		// 下拉浮层展开时，Enter 先收起浮层，避免误把半截内容存进去。
		if q.closePopovers() {
			return true
		}
		if k.Mods == 0 {
			q.save(false)
			return true
		}
		if k.Mods == ui.Shift {
			q.save(true)
			return true
		}
	}
	return false
}

// save 把输入框里的每一行非空文本保存为一条待办，并把所选项目记入 Settings.QuickProject。
// keepOpen 为 true 时清空输入框、保留当前项目 / 类型 / 提醒并继续录入；否则保存后关闭面板。
func (q *quickCapture) save(keepOpen bool) bool {
	c := q.ctrl
	if c == nil || c.host == nil {
		return false
	}
	lines := quickLines(q.draft.Peek())
	if len(lines) == 0 {
		q.notice.Set(quickNotice{text: "先写点内容再保存"})
		return false
	}
	prev := c.host.Snapshot()
	if prev == nil || len(prev.Projects) == 0 {
		q.notice.Set(quickNotice{text: "没有可用的项目卷宗，无法保存"})
		return false
	}
	d := q.withTasks(prev, lines, time.Now())
	if !c.host.Commit(d) {
		q.notice.Set(quickNotice{text: "保存失败，请重试"})
		return false
	}
	q.project.Set(d.Settings.QuickProject)
	q.draft.Set("")
	if keepOpen {
		q.notice.Set(quickNotice{text: fmt.Sprintf("已保存 %d 条，继续记录下一条", len(lines)), ok: true})
		q.focusLater()
	} else {
		q.notice.Set(quickNotice{})
		q.dismiss(true)
	}
	return true
}

// 仅在保存时计算相对提醒时间；项目记忆与任务使用同一份待提交的副本。
func (q *quickOptions) withTasks(prev *model.Data, lines []string, now time.Time) *model.Data {
	d := prev.Clone()
	pid := quickResolveProject(d, q.project.Peek())
	typ := model.TaskType(q.taskType.Peek())
	due := quickDueAt(q.due.Peek(), now)
	for _, line := range lines {
		t := model.NewTask(d.NextTaskID(now), line, pid, typ, now)
		if due != nil {
			t.SetDueAt(*due)
		}
		d.Tasks = append(d.Tasks, t)
	}
	d.Settings.QuickProject = pid
	return d
}

// quickLines 把输入拆成待办标题：兼容 CRLF / CR，去掉每行首尾空白并跳过空行，不改写标题内容本身。
func quickLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var lines []string
	for _, raw := range strings.Split(text, "\n") {
		if line := strings.TrimSpace(raw); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// quickProjectChoice 返回速记面板默认选中的项目：优先 Settings.QuickProject（记忆项目），
// 为空或已失效时退回第一个项目。
func quickProjectChoice(d *model.Data) string {
	if d == nil || len(d.Projects) == 0 {
		return ""
	}
	if _, ok := d.ProjectByID(d.Settings.QuickProject); ok {
		return d.Settings.QuickProject
	}
	return d.Projects[0].ID
}

// quickResolveProject 返回本次保存实际使用的项目 ID：所选项目已不存在时退回有效项目。
func quickResolveProject(d *model.Data, chosen string) string {
	if d == nil || len(d.Projects) == 0 {
		return ""
	}
	if _, ok := d.ProjectByID(chosen); ok {
		return chosen
	}
	return quickProjectChoice(d)
}

// quickTypeChoices 是速记面板里可选的三种需求类型，顺序与主界面一致。
var quickTypeChoices = []model.TaskType{model.TypeFeat, model.TypeBug, model.TypeOpt}

// quickDueChoices 是速记面板里可选的提醒时间；默认「不设提醒」，录制时解析为具体时间。
var quickDueChoices = []struct {
	Key   string
	Label string
}{
	{"none", "不设提醒"},
	{"30m", "30 分钟后"},
	{"2h", "2 小时后"},
	{"today20", "今天 20:00"},
	{"tomorrow10", "明天 10:00"},
}

// quickDueLabel 返回提醒选项的展示文案；未知取值回退为「不设提醒」。
func quickDueLabel(key string) string {
	for _, c := range quickDueChoices {
		if c.Key == key {
			return c.Label
		}
	}
	return quickDueChoices[0].Label
}

// quickDueAt 把提醒选项解析为本地时间毫秒时间戳；「不设提醒」或未知取值返回 nil。
// 今天 20:00 已过时顺延到明天 20:00，与主界面速记录入条一致。
func quickDueAt(key string, now time.Time) *int64 {
	var at time.Time
	switch key {
	case "30m":
		at = now.Add(30 * time.Minute)
	case "2h":
		at = now.Add(2 * time.Hour)
	case "today20":
		y, m, d := now.Date()
		at = time.Date(y, m, d, 20, 0, 0, 0, now.Location())
		if !at.After(now) {
			at = at.AddDate(0, 0, 1)
		}
	case "tomorrow10":
		y, m, d := now.Date()
		at = time.Date(y, m, d+1, 10, 0, 0, 0, now.Location())
	default:
		return nil
	}
	ms := at.UnixMilli()
	return &ms
}

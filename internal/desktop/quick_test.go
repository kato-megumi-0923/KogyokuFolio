package desktop

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"kogyokufolio/internal/model"
)

// quickHost 是只存在内存里的 Host 测试替身：不读写真实 data.json，也不碰全局设置。
type quickHost struct {
	data    *model.Data
	commits int
	fail    bool
}

func (h *quickHost) Snapshot() *model.Data { return h.data }
func (h *quickHost) Commit(d *model.Data) bool {
	if h.fail {
		return false
	}
	h.commits++
	h.data = d
	return true
}
func (h *quickHost) Report(string) {}

// quickFakeHotkeys 模拟 MyGo GlobalShortcut 的登记表；foreign 表示被其他程序占用的加速键。
type quickFakeHotkeys struct {
	mu              sync.Mutex
	ours            map[string]func()
	foreign         map[string]error
	registerCalls   []string
	unregisterCalls []string
}

func newQuickFakeHotkeys() *quickFakeHotkeys {
	return &quickFakeHotkeys{ours: map[string]func(){}, foreign: map[string]error{}}
}

func (f *quickFakeHotkeys) register(acc string, fn func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registerCalls = append(f.registerCalls, acc)
	if err, taken := f.foreign[acc]; taken {
		return err
	}
	if _, dup := f.ours[acc]; dup {
		return errors.New("mygo: shortcut " + acc + " is already registered")
	}
	f.ours[acc] = fn
	return nil
}

func (f *quickFakeHotkeys) unregister(acc string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unregisterCalls = append(f.unregisterCalls, acc)
	delete(f.ours, acc)
}

func (f *quickFakeHotkeys) fire(acc string) {
	f.mu.Lock()
	fn := f.ours[acc]
	f.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (f *quickFakeHotkeys) active() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for acc := range f.ours {
		out = append(out, acc)
	}
	slices.Sort(out)
	return out
}

const (
	quickFakePanelHandle = uintptr(0x7777)
	quickFakePrevHandle  = uintptr(0x1111)
)

// quickFakeWindow 实现 quickWindow，用来验证打开、居中、失焦收起与归还前台，而不启动真实桌面。
type quickFakeWindow struct {
	visible, focused                  bool
	bounds                            mygo.Rectangle
	shows, hides, focuses, boundsSets int
	beforeHide                        func()
}

func (w *quickFakeWindow) Show()  { w.shows++; w.visible = true; w.focused = true }
func (w *quickFakeWindow) Focus() { w.focuses++; w.focused = true }
func (w *quickFakeWindow) Hide() {
	if w.beforeHide != nil {
		w.beforeHide()
	}
	w.hides++
	w.visible = false
	w.focused = false
}
func (w *quickFakeWindow) IsVisible() bool            { return w.visible }
func (w *quickFakeWindow) IsFocused() bool            { return w.focused }
func (w *quickFakeWindow) NativeHandle() uintptr      { return quickFakePanelHandle }
func (w *quickFakeWindow) SetBounds(r mygo.Rectangle) { w.boundsSets++; w.bounds = r }

// quickRig 替换全部测试缝：快捷键登记、前台窗口、全屏检测与面板窗口都换成内存替身。
type quickRig struct {
	data       *model.Data
	host       *quickHost
	ctrl       *Controller
	hotkeys    *quickFakeHotkeys
	win        *quickFakeWindow
	windows    int
	fullscreen bool
	order      []string
	restores   []uintptr
}

func newQuickRig(t *testing.T, data *model.Data) *quickRig {
	t.Helper()
	if data == nil {
		data = model.DefaultData()
	}
	rig := &quickRig{data: data, host: &quickHost{data: data}, hotkeys: newQuickFakeHotkeys(), win: &quickFakeWindow{}}
	rig.win.beforeHide = func() { rig.order = append(rig.order, "hide") }
	rig.ctrl = &Controller{
		host:    rig.host,
		display: mygo.Display{WorkArea: mygo.Rectangle{Width: 1920, Height: 1040}, Bounds: mygo.Rectangle{Width: 1920, Height: 1080}},
	}
	oldRegister, oldUnregister := quickRegisterHotkey, quickUnregisterHotkey
	oldForeground, oldSetForeground := quickForegroundWindow, quickSetForegroundWindow
	oldSuppressed, oldNewWindow := quickSuppressed, quickNewWindow

	quickRegisterHotkey = rig.hotkeys.register
	quickUnregisterHotkey = rig.hotkeys.unregister
	quickForegroundWindow = func() uintptr { return quickFakePrevHandle }
	quickSetForegroundWindow = func(h uintptr) {
		rig.restores = append(rig.restores, h)
		rig.order = append(rig.order, "foreground")
		if rig.win.focused {
			rig.win.focused = false
		}
	}
	quickSuppressed = func(mygo.Display) bool { return rig.fullscreen }
	quickNewWindow = func(*Controller, *quickCapture) quickWindow {
		rig.windows++
		return rig.win
	}
	quickSetProblem("")
	t.Cleanup(func() {
		quickRegisterHotkey, quickUnregisterHotkey = oldRegister, oldUnregister
		quickForegroundWindow, quickSetForegroundWindow = oldForeground, oldSetForeground
		quickSuppressed, quickNewWindow = oldSuppressed, oldNewWindow
		quickSetProblem("")
	})
	return rig
}

func TestQuickAccelerator(t *testing.T) {
	cases := []struct {
		raw string
		acc string
		ok  bool
	}{
		{"", "Ctrl+Alt+Space", true},
		{"   ", "Ctrl+Alt+Space", true},
		{"Ctrl+Alt+Space", "Ctrl+Alt+Space", true},
		{"ctrl + alt + space", "Ctrl+Alt+Space", true},
		{"Ctrl+Shift+Space", "Ctrl+Shift+Space", true},
		{"ctrl+shift+space", "Ctrl+Shift+Space", true},
		{"Alt+Space", "Alt+Space", true},
		{" alt+space ", "Alt+Space", true},
		{"off", "", true},
		{" OFF ", "", true},
		{"Ctrl+Space", "", false},
		{"Win+K", "", false},
		{"Alt+F4", "", false},
		{"none", "", false},
		{"开启", "", false},
	}
	for _, c := range cases {
		acc, ok := quickAccelerator(c.raw)
		if acc != c.acc || ok != c.ok {
			t.Errorf("quickAccelerator(%q) = (%q, %v)，期望 (%q, %v)", c.raw, acc, ok, c.acc, c.ok)
		}
	}
}

func TestQuickLines(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{" \t\r\n\n ", nil},
		{"单条", []string{"单条"}},
		{"  前后留白  ", []string{"前后留白"}},
		{"第一条\n\n 第二条 \n第三条\n", []string{"第一条", "第二条", "第三条"}},
		{"甲\r\n乙\r丙\r\n\r\n", []string{"甲", "乙", "丙"}},
		{"a\n   \nb", []string{"a", "b"}},
		{"- 保留原有符号", []string{"- 保留原有符号"}},
	}
	for _, c := range cases {
		got := quickLines(c.in)
		if !slices.Equal(got, c.want) {
			t.Errorf("quickLines(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestQuickDueAt(t *testing.T) {
	loc := time.FixedZone("quick-test", 8*3600)
	morning := time.Date(2026, 12, 29, 10, 30, 0, 0, loc)
	evening := time.Date(2026, 12, 29, 21, 15, 0, 0, loc)

	ms := func(at time.Time) int64 { return at.UnixMilli() }

	if got := quickDueAt("none", morning); got != nil {
		t.Fatalf("不设提醒应返回 nil，得到 %d", *got)
	}
	if got := quickDueAt("unknown", morning); got != nil {
		t.Fatalf("未知提醒应返回 nil，得到 %d", *got)
	}
	if got := quickDueAt("30m", morning); got == nil || *got != ms(morning.Add(30*time.Minute)) {
		t.Fatalf("30 分钟后解析错误: %v", got)
	}
	if got := quickDueAt("2h", morning); got == nil || *got != ms(morning.Add(2*time.Hour)) {
		t.Fatalf("2 小时后解析错误: %v", got)
	}
	if got := quickDueAt("today20", morning); got == nil || *got != ms(time.Date(2026, 12, 29, 20, 0, 0, 0, loc)) {
		t.Fatalf("今天 20:00 解析错误: %v", got)
	}
	if got := quickDueAt("today20", evening); got == nil || *got != ms(time.Date(2026, 12, 30, 20, 0, 0, 0, loc)) {
		t.Fatalf("已过 20:00 应顺延到明天 20:00: %v", got)
	}
	if got := quickDueAt("tomorrow10", evening); got == nil || *got != ms(time.Date(2026, 12, 30, 10, 0, 0, 0, loc)) {
		t.Fatalf("明天 10:00 解析错误: %v", got)
	}
	if quickDueLabel("today20") != "今天 20:00" || quickDueLabel("nope") != "不设提醒" {
		t.Fatalf("提醒文案错误: %q / %q", quickDueLabel("today20"), quickDueLabel("nope"))
	}
}

func TestQuickProjectChoice(t *testing.T) {
	d := model.DefaultData()
	if got := quickProjectChoice(d); got != model.ProjectKogyokuBox {
		t.Fatalf("QuickProject 为空时应取第一个项目，得到 %q", got)
	}
	d.Settings.QuickProject = model.ProjectMisc
	if got := quickProjectChoice(d); got != model.ProjectMisc {
		t.Fatalf("应优先使用记忆的项目，得到 %q", got)
	}
	if got := quickResolveProject(d, model.ProjectKogyokuFolio); got != model.ProjectKogyokuFolio {
		t.Fatalf("有效选择应被采用，得到 %q", got)
	}
	d.Settings.QuickProject = "gone"
	if got := quickProjectChoice(d); got != model.ProjectKogyokuBox {
		t.Fatalf("失效的记忆项目应回退到第一个项目，得到 %q", got)
	}
	if got := quickResolveProject(d, "gone"); got != model.ProjectKogyokuBox {
		t.Fatalf("失效的选择应回退到第一个项目，得到 %q", got)
	}
	if got := quickProjectChoice(nil); got != "" {
		t.Fatalf("nil 数据应返回空项目，得到 %q", got)
	}
	if got := quickProjectChoice(&model.Data{}); got != "" {
		t.Fatalf("没有项目时应返回空，得到 %q", got)
	}
}

func TestQuickHotkeySyncLifecycle(t *testing.T) {
	rig := newQuickRig(t, nil)
	c := rig.ctrl

	// 空值：默认 Ctrl+Alt+Space。
	c.syncQuickKey()
	if got := rig.hotkeys.active(); !slices.Equal(got, []string{"Ctrl+Alt+Space"}) {
		t.Fatalf("默认快捷键未注册: %v", got)
	}
	if QuickKeyProblem() != "" {
		t.Fatalf("默认快捷键不应报告问题: %q", QuickKeyProblem())
	}
	if len(rig.hotkeys.registerCalls) != 1 {
		t.Fatalf("首次同步应只注册一次: %v", rig.hotkeys.registerCalls)
	}
	// 重复同步幂等，不重复注册。
	c.syncQuickKey()
	if len(rig.hotkeys.registerCalls) != 1 || len(rig.hotkeys.unregisterCalls) != 0 {
		t.Fatalf("重复同步不应重新注册: reg=%v unreg=%v", rig.hotkeys.registerCalls, rig.hotkeys.unregisterCalls)
	}
	// 回调确实打开了面板。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if rig.windows != 1 || !c.quick.open || !rig.win.visible {
		t.Fatalf("快捷键回调未打开面板: windows=%d open=%v visible=%v", rig.windows, c.quick.open, rig.win.visible)
	}
	// 退出：收起面板、释放快捷键、清空状态；重复调用安全。
	c.stopQuickKey()
	if c.quick.open || rig.win.visible {
		t.Fatalf("退出后面板应收起: open=%v visible=%v", c.quick.open, rig.win.visible)
	}
	if got := rig.hotkeys.active(); len(got) != 0 {
		t.Fatalf("退出后快捷键应释放: %v", got)
	}
	if QuickKeyProblem() != "" || c.quick.registered != "" {
		t.Fatalf("退出后状态应清空: problem=%q registered=%q", QuickKeyProblem(), c.quick.registered)
	}
	unregs := len(rig.hotkeys.unregisterCalls)
	c.stopQuickKey()
	if len(rig.hotkeys.unregisterCalls) != unregs {
		t.Fatalf("重复 stopQuickKey 不应再注销: %v", rig.hotkeys.unregisterCalls)
	}
}

func TestQuickHotkeySwitchConflictAndInvalid(t *testing.T) {
	rig := newQuickRig(t, nil)
	c := rig.ctrl
	d := rig.data
	c.syncQuickKey() // 默认 Ctrl+Alt+Space

	// 切换到 Ctrl+Shift+Space：先释放自己的旧键，再登记新键。
	d.Settings.QuickKey = "Ctrl+Shift+Space"
	c.syncQuickKey()
	if got := rig.hotkeys.active(); !slices.Equal(got, []string{"Ctrl+Shift+Space"}) {
		t.Fatalf("切换后登记表错误: %v", got)
	}
	if !slices.Contains(rig.hotkeys.unregisterCalls, "Ctrl+Alt+Space") {
		t.Fatalf("切换时应释放旧快捷键: %v", rig.hotkeys.unregisterCalls)
	}
	if QuickKeyProblem() != "" {
		t.Fatalf("切换成功不应报告问题: %q", QuickKeyProblem())
	}

	// Alt+Space 被其他程序占用：不抢占、不注销别人的键，并给出状态。
	rig.hotkeys.foreign["Alt+Space"] = errors.New("The hot key is already registered.")
	regsBefore := len(rig.hotkeys.registerCalls)
	unregsBefore := len(rig.hotkeys.unregisterCalls)
	d.Settings.QuickKey = "Alt+Space"
	c.syncQuickKey()
	if got := rig.hotkeys.active(); len(got) != 0 {
		t.Fatalf("冲突时不应注册任何加速键: %v", got)
	}
	if _, still := rig.hotkeys.foreign["Alt+Space"]; !still {
		t.Fatal("冲突时不应动其他程序占用的快捷键")
	}
	if got := rig.hotkeys.unregisterCalls[unregsBefore:]; !slices.Equal(got, []string{"Ctrl+Shift+Space"}) {
		t.Fatalf("只应释放自己的旧快捷键，实际注销了 %v", got)
	}
	if len(rig.hotkeys.registerCalls) != regsBefore+1 || rig.hotkeys.registerCalls[regsBefore] != "Alt+Space" {
		t.Fatalf("应尝试注册 Alt+Space 一次: %v", rig.hotkeys.registerCalls[regsBefore:])
	}
	problem := QuickKeyProblem()
	if problem == "" || !strings.Contains(problem, "Alt+Space") || !strings.Contains(problem, "占用") {
		t.Fatalf("冲突状态不明确: %q", problem)
	}
	if c.quick.registered != "" {
		t.Fatalf("冲突时不应记作已注册: %q", c.quick.registered)
	}

	// 再次同步（例如其它数据变更）会重试；仍冲突时状态保持。
	c.syncQuickKey()
	if len(rig.hotkeys.registerCalls) != regsBefore+2 || QuickKeyProblem() == "" {
		t.Fatalf("冲突未解除时应重试并保持状态: calls=%v problem=%q", rig.hotkeys.registerCalls, QuickKeyProblem())
	}
	// 其它程序释放后，再同步即可恢复。
	delete(rig.hotkeys.foreign, "Alt+Space")
	c.syncQuickKey()
	if got := rig.hotkeys.active(); !slices.Equal(got, []string{"Alt+Space"}) {
		t.Fatalf("冲突解除后应注册成功: %v", got)
	}
	if QuickKeyProblem() != "" {
		t.Fatalf("注册成功后状态应清空: %q", QuickKeyProblem())
	}

	// off：释放且不报告问题。
	d.Settings.QuickKey = "off"
	c.syncQuickKey()
	if got := rig.hotkeys.active(); len(got) != 0 || QuickKeyProblem() != "" {
		t.Fatalf("off 应关闭速记且无问题: active=%v problem=%q", got, QuickKeyProblem())
	}
	// 无效设置：不注册并报告无效；若此前有登记也应释放。
	d.Settings.QuickKey = "Ctrl+Shift+Space"
	c.syncQuickKey()
	regsBefore = len(rig.hotkeys.registerCalls)
	d.Settings.QuickKey = "Win+K"
	c.syncQuickKey()
	if len(rig.hotkeys.registerCalls) != regsBefore {
		t.Fatalf("无效设置不应尝试注册: %v", rig.hotkeys.registerCalls[regsBefore:])
	}
	if got := rig.hotkeys.active(); len(got) != 0 {
		t.Fatalf("无效设置应释放旧的登记: %v", got)
	}
	if p := QuickKeyProblem(); !strings.Contains(p, "无效") || !strings.Contains(p, "Win+K") {
		t.Fatalf("无效设置的状态不明确: %q", p)
	}

	// 清空恢复默认，再次切换后模拟退出流程。
	d.Settings.QuickKey = ""
	c.syncQuickKey()
	if got := rig.hotkeys.active(); !slices.Equal(got, []string{"Ctrl+Alt+Space"}) || QuickKeyProblem() != "" {
		t.Fatalf("清空应恢复默认快捷键: %v / %q", got, QuickKeyProblem())
	}
	d.Settings.QuickKey = "Ctrl+Shift+Space"
	c.syncQuickKey()
	c.stopped = true
	c.syncQuickKey()
	if got := rig.hotkeys.active(); len(got) != 0 || QuickKeyProblem() != "" {
		t.Fatalf("stopped 后同步应释放快捷键: %v / %q", got, QuickKeyProblem())
	}
	d.Settings.QuickKey = "Ctrl+Shift+Space"
	c.stopped = false
}

func TestQuickNilAndStoppedController(t *testing.T) {
	var nilCtrl *Controller
	nilCtrl.syncQuickKey()
	nilCtrl.stopQuickKey()

	rig := newQuickRig(t, nil)
	rig.ctrl.stopped = true
	rig.ctrl.syncQuickKey()
	if len(rig.hotkeys.registerCalls) != 0 || QuickKeyProblem() != "" {
		t.Fatalf("已停止的控制器不应注册快捷键: %v / %q", rig.hotkeys.registerCalls, QuickKeyProblem())
	}
}

func TestQuickTriggerRespectsFullscreenLockAndSleep(t *testing.T) {
	rig := newQuickRig(t, nil)
	c := rig.ctrl
	d := rig.data
	c.syncQuickKey()

	// 默认开启全屏避让：前台为全屏应用时忽略快捷键，不建窗、不抢前台。
	rig.fullscreen = true
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if c.quick.open || rig.windows != 0 || rig.win.shows != 0 {
		t.Fatalf("全屏时应避让: open=%v windows=%d shows=%d", c.quick.open, rig.windows, rig.win.shows)
	}
	// 关闭全屏避让后允许弹出，即使前台仍处于全屏。
	d.Settings.FullscreenSuppress = false
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if !c.quick.open || rig.windows != 1 || !rig.win.visible {
		t.Fatalf("关闭全屏避让后应能弹出: open=%v windows=%d", c.quick.open, rig.windows)
	}
	// 面板开着时若此刻已被判定应避让（例如重新开启全屏避让），收起并归还焦点。
	d.Settings.FullscreenSuppress = true
	rig.win.focused = true
	c.quickTrigger()
	if c.quick.open || rig.win.visible {
		t.Fatal("应避让并收起正在显示的速记面板")
	}
	if len(rig.restores) != 1 || rig.restores[0] != quickFakePrevHandle {
		t.Fatalf("避让收起时应归还焦点: %v", rig.restores)
	}

	// 锁屏与休眠期间同样避让，与全屏开关无关。
	d.Settings.FullscreenSuppress = false
	rig.fullscreen = false
	c.locked = true
	shows := rig.win.shows
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if c.quick.open || rig.win.shows != shows {
		t.Fatal("锁屏时应避让")
	}
	c.locked = false
	c.sleeping = true
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if c.quick.open || rig.win.shows != shows {
		t.Fatal("休眠时应避让")
	}
	c.sleeping = false
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if !c.quick.open || rig.win.shows != shows+1 {
		t.Fatal("解锁并唤醒后应恢复响应")
	}
	c.stopQuickKey()
}

func TestQuickPanelCenterFocusRestoreAndBlur(t *testing.T) {
	rig := newQuickRig(t, nil)
	c := rig.ctrl
	d := rig.data
	d.Settings.QuickProject = model.ProjectMisc
	c.syncQuickKey()
	q := &c.quick
	rig.win.beforeHide = func() { rig.order = append(rig.order, "hide") }

	// 首次按快捷键：只创建速记面板窗口，居中于工作区并记录打开前的前台窗口。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if q.open != true || rig.windows != 1 || !rig.win.visible || !rig.win.focused {
		t.Fatalf("面板未正常打开: open=%v windows=%d visible=%v focused=%v", q.open, rig.windows, rig.win.visible, rig.win.focused)
	}
	wantBounds := mygo.Rectangle{X: (1920 - quickPanelW) / 2, Y: (1040 - quickPanelH) / 2, Width: quickPanelW, Height: quickPanelH}
	if rig.win.bounds != wantBounds {
		t.Fatalf("面板未居中于工作区: %+v，期望 %+v", rig.win.bounds, wantBounds)
	}
	if rig.win.shows != 1 || rig.win.boundsSets == 0 {
		t.Fatalf("首次展示应设置位置并显示: shows=%d boundsSets=%d", rig.win.shows, rig.win.boundsSets)
	}
	if q.prevFocus != quickFakePrevHandle {
		t.Fatalf("应记住打开前的前台窗口: %#x", q.prevFocus)
	}
	if q.project.Peek() != model.ProjectMisc || q.taskType.Peek() != string(model.TypeFeat) || q.due.Peek() != "none" {
		t.Fatalf("初始选项错误: project=%q type=%q due=%q", q.project.Peek(), q.taskType.Peek(), q.due.Peek())
	}

	// 已打开时再按快捷键：不重复建窗、不覆盖之前记录的前台窗口，只重新聚焦。
	rig.win.focused = false
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if rig.windows != 1 || rig.win.shows != 2 || !rig.win.focused || q.prevFocus != quickFakePrevHandle {
		t.Fatalf("重复触发处理错误: windows=%d shows=%d focused=%v prev=%#x", rig.windows, rig.win.shows, rig.win.focused, q.prevFocus)
	}

	// 失焦（用户点了别的窗口）：只收起，不把焦点抢回来。
	q.handleBlur()
	if q.open || rig.win.visible || len(rig.restores) != 0 || q.prevFocus != 0 {
		t.Fatalf("失焦应静默收起: open=%v visible=%v restores=%v prev=%#x", q.open, rig.win.visible, rig.restores, q.prevFocus)
	}

	// 再次打开后走关闭请求（Alt+F4 / Esc 路径）：先归还前台，再隐藏，避免主窗口被误激活。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if !q.open || !rig.win.focused {
		t.Fatal("再次打开失败")
	}
	rig.order = nil
	rig.restores = nil
	q.handleClose()
	if q.open || rig.win.visible || q.prevFocus != 0 {
		t.Fatalf("关闭后面板状态错误: open=%v visible=%v prev=%#x", q.open, rig.win.visible, q.prevFocus)
	}
	if !slices.Equal(rig.restores, []uintptr{quickFakePrevHandle}) {
		t.Fatalf("关闭时应把前台还给打开前的窗口: %v", rig.restores)
	}
	if !slices.Equal(rig.order, []string{"foreground", "hide"}) {
		t.Fatalf("应先归还前台再隐藏面板，实际顺序: %v", rig.order)
	}

	// 面板已不在前台（用户已切走）时关闭：不抢焦点，只隐藏。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	rig.win.focused = false
	rig.order = nil
	rig.restores = nil
	q.handleClose()
	if q.open || rig.win.visible || len(rig.restores) != 0 {
		t.Fatalf("非前台关闭不应抢回焦点: restores=%v", rig.restores)
	}

	// 退出时（stopQuickKey）收起面板且不抢前台。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	rig.restores = nil
	c.stopQuickKey()
	if q.open || rig.win.visible || len(rig.restores) != 0 {
		t.Fatalf("退出时不应抢回焦点: open=%v visible=%v restores=%v", q.open, rig.win.visible, rig.restores)
	}

	// 工作区小于面板时贴齐左上角，不越出屏幕。
	if got := quickPanelBounds(mygo.Rectangle{X: -1280, Y: 40, Width: 400, Height: 300}); got != (mygo.Rectangle{X: -1280, Y: 40, Width: quickPanelW, Height: quickPanelH}) {
		t.Fatalf("小工作区定位错误: %+v", got)
	}
	// 副屏（负坐标）居中。
	if got := quickPanelBounds(mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1040}); got.X != -1920+(1920-quickPanelW)/2 || got.Y != (1040-quickPanelH)/2 {
		t.Fatalf("负坐标屏幕居中错误: %+v", got)
	}
}

func TestQuickSaveBatchContinueAndMemory(t *testing.T) {
	rig := newQuickRig(t, nil)
	c := rig.ctrl
	d := rig.data
	d.Settings.QuickProject = model.ProjectMisc
	c.syncQuickKey()
	q := &c.quick

	// 打开：初始项目来自 QuickProject（记忆项目）。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if q.project.Peek() != model.ProjectMisc {
		t.Fatalf("初始项目应为记忆项目: %q", q.project.Peek())
	}

	// 空草稿：不提交、不关闭，只提示。
	before := c.host.Snapshot()
	q.save(false)
	if rig.host.commits != 0 || !q.open || q.notice.Peek().text == "" {
		t.Fatalf("空草稿不应提交: commits=%d open=%v notice=%+v", rig.host.commits, q.open, q.notice.Peek())
	}

	// 改选项目、输入多行：Shift+Enter 保存并继续，不关闭、不重建面板。
	q.project.Set(model.ProjectKogyokuBox)
	q.draft.Set("  第一条\r\n\r\n第二条  \r\n第三条")
	if q.save(true) != true {
		t.Fatal("批量保存失败")
	}
	if !q.open || rig.win.visible == false {
		t.Fatal("保存继续不应关闭面板")
	}
	if q.draft.Peek() != "" {
		t.Fatalf("保存继续后应清空输入框: %q", q.draft.Peek())
	}
	if n := q.notice.Peek(); !n.ok || !strings.Contains(n.text, "已保存 3 条") {
		t.Fatalf("保存继续后的提示错误: %+v", n)
	}
	if q.project.Peek() != model.ProjectKogyokuBox || q.taskType.Peek() != string(model.TypeFeat) || q.due.Peek() != "none" {
		t.Fatal("保存继续应保留项目 / 类型 / 提醒选择")
	}
	got := c.host.Snapshot()
	if len(got.Tasks) != 3 {
		t.Fatalf("应保存 3 条任务，得到 %d", len(got.Tasks))
	}
	for i, title := range []string{"第一条", "第二条", "第三条"} {
		task := got.Tasks[i]
		if task.Title != title || task.ProjectID != model.ProjectKogyokuBox || task.Type != model.TypeFeat || task.DueAt != nil {
			t.Fatalf("第 %d 条任务字段错误: %+v", i, task)
		}
	}
	if got.Settings.QuickProject != model.ProjectKogyokuBox {
		t.Fatalf("应记住本次保存使用的项目: %q", got.Settings.QuickProject)
	}
	if len(before.Tasks) != 0 || before.Settings.QuickProject != model.ProjectMisc {
		t.Fatal("保存不应就地改写旧快照")
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("保存结果未通过模型校验: %v", err)
	}

	// 换成 Bug + 30 分钟后，再保存继续。
	q.taskType.Set(string(model.TypeBug))
	q.due.Set("30m")
	q.draft.Set("第四条")
	start := time.Now().UnixMilli()
	if !q.save(true) {
		t.Fatal("第四条保存失败")
	}
	end := time.Now().UnixMilli()
	got = c.host.Snapshot()
	if len(got.Tasks) != 4 {
		t.Fatalf("应有 4 条任务，得到 %d", len(got.Tasks))
	}
	last := got.Tasks[3]
	if last.Title != "第四条" || last.Type != model.TypeBug || last.ProjectID != model.ProjectKogyokuBox || last.DueAt == nil {
		t.Fatalf("第四条任务字段错误: %+v", last)
	}
	lo, hi := start+int64(30*time.Minute/time.Millisecond), end+int64(30*time.Minute/time.Millisecond)
	if *last.DueAt < lo || *last.DueAt > hi {
		t.Fatalf("30 分钟后提醒时间偏差过大: %d 不在 [%d, %d]", *last.DueAt, lo, hi)
	}
	if got.Tasks[3].Reminded || got.Tasks[3].IsDone() {
		t.Fatal("新任务状态错误")
	}

	// 保存失败（只读 / 磁盘错误）：保留草稿与面板，提示重试。
	rig.host.fail = true
	q.draft.Set("第五条")
	if q.save(false) {
		t.Fatal("Commit 失败时不应报告保存成功")
	}
	if !q.open || q.draft.Peek() != "第五条" || q.notice.Peek().text != "保存失败，请重试" {
		t.Fatalf("保存失败后的状态错误: open=%v draft=%q notice=%+v", q.open, q.draft.Peek(), q.notice.Peek())
	}
	rig.host.fail = false

	// Enter 保存并关闭：清空草稿、归还焦点、记住项目。
	rig.order = nil
	rig.restores = nil
	if !q.save(false) {
		t.Fatal("关闭保存失败")
	}
	if q.open || rig.win.visible || q.draft.Peek() != "" {
		t.Fatalf("保存关闭后状态错误: open=%v visible=%v draft=%q", q.open, rig.win.visible, q.draft.Peek())
	}
	if !slices.Equal(rig.restores, []uintptr{quickFakePrevHandle}) {
		t.Fatalf("保存关闭应归还焦点: %v", rig.restores)
	}
	if !slices.Equal(rig.order, []string{"foreground", "hide"}) {
		t.Fatalf("应先归还前台再隐藏: %v", rig.order)
	}
	got = c.host.Snapshot()
	if len(got.Tasks) != 5 || got.Tasks[4].Title != "第五条" || got.Tasks[4].Type != model.TypeBug {
		t.Fatalf("关闭保存的任务错误: %+v", got.Tasks)
	}

	// 再次打开：项目仍为上次保存时使用的项目，类型与提醒恢复默认，草稿为空。
	rig.hotkeys.fire("Ctrl+Alt+Space")
	if q.project.Peek() != model.ProjectKogyokuBox || q.taskType.Peek() != string(model.TypeFeat) || q.due.Peek() != "none" || q.draft.Peek() != "" {
		t.Fatalf("再次打开时状态错误: project=%q type=%q due=%q draft=%q", q.project.Peek(), q.taskType.Peek(), q.due.Peek(), q.draft.Peek())
	}
	// 选择在当前数据中已不存在的项目时退回有效项目（这里把选择改成未知 ID）。
	q.project.Set("removed")
	q.draft.Set("第六条")
	if !q.save(false) {
		t.Fatal("无效项目选择应回退到有效项目并保存成功")
	}
	got = c.host.Snapshot()
	if got.Tasks[5].ProjectID != model.ProjectKogyokuBox || got.Settings.QuickProject != model.ProjectKogyokuBox {
		t.Fatalf("无效项目未回退: %+v", got.Tasks[5])
	}
	c.stopQuickKey()
}

func TestQuickSaveWithoutProjects(t *testing.T) {
	rig := newQuickRig(t, nil)
	c := rig.ctrl
	c.syncQuickKey()
	q := &c.quick
	rig.hotkeys.fire("Ctrl+Alt+Space")
	q.draft.Set("没有项目时")
	empty := model.DefaultData()
	empty.Projects = nil
	rig.host.data = empty
	if q.save(false) {
		t.Fatal("没有项目时不应保存成功")
	}
	if !q.open || rig.host.commits != 0 || !strings.Contains(q.notice.Peek().text, "没有可用的项目") {
		t.Fatalf("没有项目时的状态错误: open=%v commits=%d notice=%+v", q.open, rig.host.commits, q.notice.Peek())
	}
	c.stopQuickKey()
}

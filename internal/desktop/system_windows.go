// Package desktop 负责 Windows 托盘、贴边抽屉与提醒浮窗。
package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	queryState       = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
	playSound        = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")
	user32           = windows.NewLazySystemDLL("user32.dll")
	foregroundWindow = user32.NewProc("GetForegroundWindow")
	setForeground    = user32.NewProc("SetForegroundWindow")
	windowRect       = user32.NewProc("GetWindowRect")
	windowPID        = user32.NewProc("GetWindowThreadProcessId")
	className        = user32.NewProc("GetClassNameW")
	zoomed           = user32.NewProc("IsZoomed")
	getLong          = user32.NewProc("GetWindowLongW")
	setLong          = user32.NewProc("SetWindowLongW")
	comctl           = windows.NewLazySystemDLL("comctl32.dll")
	subclass         = comctl.NewProc("SetWindowSubclass")
	defProc          = comctl.NewProc("DefSubclassProc")
	noActivate       = windows.NewCallback(func(hwnd, msg, wp, lp, id, data uintptr) uintptr {
		// WM_MOUSEACTIVATE：允许点击，只有速记和标题编辑会主动请求键盘焦点。
		if msg == 0x21 {
			return 3
		}
		result, _, _ := defProc.Call(hwnd, msg, wp, lp)
		return result
	})
)

func protectFocus(hwnd uintptr) {
	const exStyle = 0xffffffec
	flags, _, _ := getLong.Call(hwnd, exStyle)
	setLong.Call(hwnd, exStyle, flags|0x08000000|0x80)
	subclass.Call(hwnd, noActivate, 1, 0)
}

// MyGo 的 Window.Blur 在 Windows 上会激活 Z 序里的下一扇窗，可能是另一扇置顶窗。
// 输入结束时只归还原前台；用户已经切走时不改变焦点。
func (c *Controller) focusInput() {
	if c.drawer != nil && !c.drawer.IsFocused() {
		c.previousFocus, _, _ = foregroundWindow.Call()
		c.drawer.Focus()
	}
}

func (c *Controller) releaseInput() {
	if c.drawer != nil && c.drawer.IsFocused() && c.previousFocus != 0 {
		setForeground.Call(c.previousFocus)
	}
	c.previousFocus = 0
}

// MyGo 的窗口事件只针对本应用。前台切换由系统的辅助功能事件通知，
// 同一窗口按 F11 则由 Shell 通知；不订阅位置变化，也不截获键鼠输入。
// 复用主窗口的消息循环，ABM_NEW 只登记回调，不预留工作区。
func watchDesktop(main *mygo.Window, refresh func()) (off func(), watching bool) {
	const (
		eventForeground  = 3
		abmNew           = 0
		abmRemove        = 1
		abnFullscreenApp = 2
		wmTimeChange     = 0x1e
		wmNCDestroy      = 0x82
	)
	var pending, closed bool
	changed := func() {
		if pending || closed {
			return
		}
		pending = true
		// 回调可能发生在 Windows 布局期间，下一轮消息循环再读前台尺寸。
		main.Update(func() {
			pending = false
			if !closed {
				refresh()
			}
		})
	}
	foreground := windows.NewCallback(func(hook, event, window, obj, child, thread, at uintptr) uintptr {
		changed()
		return 0
	})
	hook, _, _ := user32.NewProc("SetWinEventHook").Call(eventForeground, eventForeground, 0, foreground, 0, 0, 0)
	hwnd := main.NativeHandle()
	appbar := windows.NewLazySystemDLL("shell32.dll").NewProc("SHAppBarMessage")
	message, _ := windows.UTF16PtrFromString("KogyokuFolio.FullscreenChanged")
	id, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(message)))
	var data struct {
		size          uint32
		window        uintptr
		message, edge uint32
		rect          windows.Rect
		param         uintptr
	}
	data.size, data.window, data.message = uint32(unsafe.Sizeof(data)), hwnd, uint32(id)
	var registered, installed, proc uintptr
	off = func() {
		if closed {
			return
		}
		closed = true
		if hook != 0 {
			user32.NewProc("UnhookWinEvent").Call(hook)
		}
		if registered != 0 {
			appbar.Call(abmRemove, uintptr(unsafe.Pointer(&data)))
		}
		if installed != 0 {
			comctl.NewProc("RemoveWindowSubclass").Call(hwnd, proc, 1)
		}
	}
	proc = windows.NewCallback(func(h, msg, wp, lp, subID, ref uintptr) uintptr {
		if msg == wmNCDestroy {
			off()
		} else if msg == wmTimeChange || (id != 0 && msg == id && wp == abnFullscreenApp) {
			changed()
		}
		result, _, _ := defProc.Call(h, msg, wp, lp)
		return result
	})
	installed, _, _ = subclass.Call(hwnd, proc, 1, 0)
	if installed != 0 && id != 0 {
		registered, _, _ = appbar.Call(abmNew, uintptr(unsafe.Pointer(&data)))
	}
	return off, hook != 0 && registered != 0
}

// MyGo 的 IsFullScreen 只查询自己的窗口。这里补上前台应用的实际像素范围，
// 以识别不改变 Shell 通知状态的无边框游戏及 F11 视频。
func suppressed(display mygo.Display) bool {
	var state uint32
	hr, _, _ := queryState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		state = 0
	}
	if state == 1 || state == 4 {
		return true
	}
	hwnd, _, _ := foregroundWindow.Call()
	if hwnd == 0 {
		return state == 2 || state == 3
	}
	var pid uint32
	windowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == uint32(os.Getpid()) {
		return false
	}
	var name [64]uint16
	className.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	switch windows.UTF16ToString(name[:]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return false
	}
	var frame windows.Rect
	ok, _, _ := windowRect.Call(hwnd, uintptr(unsafe.Pointer(&frame)))
	if ok == 0 {
		return state == 2 || state == 3
	}
	maximized, _, _ := zoomed.Call(hwnd)
	return coversDock(display, frame, state, maximized != 0)
}

func coversDock(display mygo.Display, frame windows.Rect, state uint32, maximized bool) bool {
	// 浮窗跟随主显示器，主屏原点为 (0,0)，Bounds 以 DIP 为单位。
	b := display.Bounds
	px := func(dip int) int32 { return int32(math.Round(float64(dip) * display.ScaleFactor)) }
	l, t, r, bottom := px(b.X), px(b.Y), px(b.X+b.Width), px(b.Y+b.Height)
	if frame.Right <= l+1 || frame.Left >= r-1 || frame.Bottom <= t+1 || frame.Top >= bottom-1 {
		return false
	}
	if state == 3 {
		return true
	}
	if maximized {
		return false
	}
	return state == 2 || (frame.Left <= l+1 && frame.Top <= t+1 && frame.Right >= r-1 && frame.Bottom >= bottom-1)
}

// SetAutoStart 仅在用户切换开关时修改当前用户的启动项。
func SetAutoStart(enable bool) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if enable {
		return key.SetStringValue("KogyokuFolio", `"`+path+`" --minimized`)
	}
	err = key.DeleteValue("KogyokuFolio")
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// 两个带短起音和指数衰减的音符，直接生成单声道 PCM，避免依赖外部音频文件。
func chime() []byte {
	const rate = 22050
	const count = rate * 7 / 10
	var buf bytes.Buffer
	write := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	buf.WriteString("RIFF")
	write(uint32(36 + count*2))
	buf.WriteString("WAVEfmt ")
	write(uint32(16))
	write(uint16(1))
	write(uint16(1))
	write(uint32(rate))
	write(uint32(rate * 2))
	write(uint16(2))
	write(uint16(16))
	buf.WriteString("data")
	write(uint32(count * 2))
	tone := func(t, hz float64) float64 {
		if t < 0 {
			return 0
		}
		return math.Sin(2*math.Pi*t*hz) * math.Min(1, t*90) * math.Exp(-10*t)
	}
	for i := 0; i < count; i++ {
		t := float64(i) / rate
		write(int16(5200 * (tone(t, 659.26) + tone(t-.145, 880))))
	}
	return buf.Bytes()
}

func PlayChime() {
	go func() { wav := chime(); playSound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, 0x4|0x2) }()
}

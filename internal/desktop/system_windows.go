// Package desktop 负责 Windows 托盘、贴边抽屉与提醒浮窗。
package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	queryState = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
	playSound  = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")
	user32     = windows.NewLazySystemDLL("user32.dll")
	getLong    = user32.NewProc("GetWindowLongW")
	setLong    = user32.NewProc("SetWindowLongW")
	comctl     = windows.NewLazySystemDLL("comctl32.dll")
	subclass   = comctl.NewProc("SetWindowSubclass")
	defProc    = comctl.NewProc("DefSubclassProc")
	noActivate = windows.NewCallback(func(hwnd, msg, wp, lp, id, data uintptr) uintptr {
		// WM_MOUSEACTIVATE：允许点击，只有速记输入框会主动请求键盘焦点。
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

func suppressed() bool {
	var state uint32
	hr, _, _ := queryState.Call(uintptr(unsafe.Pointer(&state)))
	// 锁屏、忙碌、全屏游戏、演示模式。
	return hr == 0 && state >= 1 && state <= 4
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

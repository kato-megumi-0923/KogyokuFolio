// 小玉云笈（KogyokuFolio）原生桌面端入口。
// 只负责装配数据存储、主题偏好、主窗口与界面应用；界面与交互逻辑全部位于 internal/ui。
package main

import (
	"log"
	"os"
	"slices"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	"github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"

	"kogyokufolio/internal/desktop"
	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
	"kogyokufolio/internal/ui"
)

func main() {
	// 所有界面可见标题只显示中文「小玉云笈」，不出现英文副标题或工程代号。
	mygo.App.SetName(ui.AppName)
	// CrychicUI 组件默认每个动作都播放合成音效；小玉的提示音只由到点提醒的
	// winmm 双音提示负责（并受设置里的静音开关控制），这里先全局静音组件库音效。
	sound.SetEnabled(false)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	// 1. 打开本地数据文件（便携模式优先，其次 %AppData%\KogyokuFolio\data.json）。
	st, err := store.OpenDefault()
	var (
		data    *model.Data
		loadErr error
	)
	if err != nil {
		// 连路径都无法确定时仍允许进入界面，但以只读临时模式运行，不写任何文件。
		loadErr = err
		data = model.DefaultData()
	} else {
		data, loadErr = st.Load()
		if loadErr != nil {
			// 数据文件损坏或校验失败：保留原文件不动，以只读临时模式启动并给出提示。
			data = model.DefaultData()
		}
	}

	// 2. 创建窗口前先把保存的主题偏好交给框架，避免启动瞬间出现另一套配色。
	if data.Settings.Theme == model.ThemeDark {
		mygo.Theme.SetSource(mygo.ThemeDark)
	} else {
		mygo.Theme.SetSource(mygo.ThemeLight)
	}

	// 3. 构造界面应用，并在退出前兜底落盘尚未触发的备注防抖。
	app := ui.New(st, data, loadErr)
	// 正式启动时播放一次克制的开屏动画（测试构造的 App 默认不开启）。
	app.EnableLaunchAnimation()
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		app.Flush()
	})

	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Hidden:            true,
			Title:             ui.AppName, // 仅中文「小玉云笈」
			Width:             880,        // 建议尺寸：880 × 610
			Height:            610,
			MinWidth:          720, // 支持缩放，最小 720 × 480
			MinHeight:         480,
			StateKey:          "main", // 记忆窗口位置与尺寸
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    ui.TopBarHeight,
			HideWindowButtons: true, // 顶栏按钮由原生 UI 自绘
			BackgroundColor:   "light-dark(#ececef, #141418)",
			Content:           myui.View(app.View),
		})
		app.AttachWindow(window)
		window.OnClose(func(_ *mygo.CloseEvent) { app.Flush() })
		controller, err := desktop.Install(window, app, loadErr == nil && slices.Contains(os.Args[1:], "--minimized"))
		if err != nil {
			window.Show()
			app.Report("托盘启动失败，关闭窗口将退出：" + err.Error())
			return
		}
		app.OnSaved(controller.Changed)
	})

	if err := mygo.App.Run(); err != nil {
		log.Printf("小玉云笈启动失败: %v", err)
	}
	app.Flush()
}

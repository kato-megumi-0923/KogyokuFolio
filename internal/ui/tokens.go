// Package ui 实现小玉云笈的 MyGo 原生桌面界面。
//
// 视觉基线对齐「小玉工具箱」与 prototype/index.html：
// 底层整窗浅灰壳体 + 右侧悬浮白卡，174px 侧栏，玫红选中态，
// 克制配色、1px 细边线、浅层次阴影与短促的 cubic-bezier 动效。
package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 全局布局尺寸（单位：DIP）。
const (
	TopBarHeight  = 46  // 一体化顶栏高度，与 MyGo 隐藏标题栏后的自绘顶栏一致
	sidebarW      = 174 // 左侧导航栏宽度
	paneGap       = 10  // 右侧悬浮白卡与窗口右 / 下边缘露出的壳体间距
	radiusPane    = 14  // 右侧主内容悬浮白卡圆角
	radiusCard    = 12  // 速记面板、任务卡片、分组卡片圆角
	radiusControl = 10  // 普通控件、导航选中块圆角
	radiusSmall   = 8   // 顶栏图标按钮、小分页按钮圆角
	radiusPill    = 999 // 胶囊圆角
	mainPadX      = 22  // 主内容区左右内边距
	mainPadTop    = 18  // 主内容区顶部内边距
	mainPadBottom = 10  // 主内容区底部内边距
	sidebarPadX   = 10  // 侧栏左右内边距
	navItemHeight = 36  // 侧栏导航项高度
)

// pillMatchKey 是共享 Match Key 的类型，用于胶囊 / 分段选中块在不同按钮之间平滑滑动。
type pillMatchKey string

// 动效节奏：沿用「小玉工具箱」的 cubic-bezier 与短时长参数。
var (
	// motionSelect 是选中胶囊 / 白色选中卡的滑动曲线（240ms，阻尼无回弹）。
	motionSelect = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}
	// motionComplete 是任务卡片完成 / 撤回时的收起曲线（170ms）。
	motionComplete = ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}
	// motionPress 是按钮按下的微缩反馈，时长与「小玉工具箱」的 main 按钮一致（240ms ease-out）。
	motionPress = &ui.Transition{
		Animation: ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut},
		Pose:      true,
	}
	// motionToast 是底部轻提示的淡入上浮。
	motionToast = &ui.Transition{
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 130 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.32, 0, .2, 1),
	}
	// paneSwapMotion 是主白卡内视图 / 设置页切换的入场动效：
	// 对齐「小玉工具箱」pageSwapMotion：旧页立即让位，新页 300ms 由下向上 10px 轻盈淡入。
	paneSwapMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		ExitDuration: -1,
	}
	// composerPanelMotion 是速录自定义时间面板的展收动效：
	// 展开放松下落到自然位置，收起沿原路收拢高度并淡出（从哪来回哪去）。
	composerPanelMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 170 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
	// confirmBackdropMotion 是二次确认弹窗遮罩的淡入淡出动效（与详情卡同一节奏）。
	confirmBackdropMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:      true,
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
	// confirmPanelMotion 是二次确认弹窗卡片的弹入 / 退回动效：
	// 自下方轻抬弹入，取消或确认后沿原路回落淡出，不突兀闪现。
	confirmPanelMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
	// listRowMotion 是需求卡片与分组的增删 / 换页动效：
	// 新卡片上浮淡入，移除的卡片收起高度并淡出，其余卡片用 Position 平滑补位。
	listRowMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		Position:     true,
		ExitDuration: 180 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, .2, 1),
	}
	// popoverMotion 是下拉单选浮层的展开 / 收起动效，沿用「小玉工具箱」180ms / 130ms 节奏。
	popoverMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 130 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.32, 0, .2, 1),
	}
)

// palette 是浅色 / 深色主题下的全部语义色 token，取值见 DESIGN.md 第 2 节。
type palette struct {
	canvas     s.Color // 主工作区内的浅底 / 任务卡底色
	sidebar    s.Color // 底层整窗壳体（顶栏 + 侧栏）
	paper      s.Color // 右侧悬浮白卡、浮层底色
	surface    s.Color // 次级胶囊、筛选控件底色
	hover      s.Color // 悬停态底色
	ink        s.Color // 主文字
	muted      s.Color // 次级文字、时间戳
	line       s.Color // 1px 细分割线与描边
	lineSubtle s.Color // 更淡的分隔线

	accent     s.Color // 小玉标志玫红
	accentFill s.Color // 实心主按钮渐变起点
	sakura     s.Color // 樱粉高光、实心主按钮渐变终点
	accentSoft s.Color // 选中态 / 浅粉底色

	warn        s.Color
	warnSoft    s.Color
	success     s.Color
	successSoft s.Color
	info        s.Color
	infoSoft    s.Color
	danger      s.Color
	dangerSoft  s.Color
	gold        s.Color
	goldSoft    s.Color

	glassBg     s.Color // 轻浮层底色
	glassBorder s.Color // 轻浮层高光描边

	cardShadow     s.BoxShadow // 右侧悬浮白卡的浅阴影
	selectedShadow s.BoxShadow // 侧栏选中白卡的浅阴影
	popShadow      s.BoxShadow // 弹层阴影
	ctaShadow      s.Color     // 主按钮底部的淡玫红投影
}

// paletteFor 返回对应主题的调色板。
func paletteFor(dark bool) palette {
	if dark {
		return palette{
			canvas:      s.Hex("#19191e"),
			sidebar:     s.Hex("#141418"),
			paper:       s.Hex("#222229"),
			surface:     s.Hex("#2a2a33"),
			hover:       s.Hex("#32323d"),
			ink:         s.Hex("#f3f3f6"),
			muted:       s.Hex("#a1a1ad"),
			line:        s.Hex("#32323d"),
			lineSubtle:  s.RGBA(255, 255, 255, 0.08),
			accent:      s.Hex("#f27b8e"),
			accentFill:  s.Hex("#ae2e43"),
			sakura:      s.Hex("#f27b8e"),
			accentSoft:  s.Hex("#3b242d"),
			warn:        s.Hex("#e9a853"),
			warnSoft:    s.RGBA(233, 168, 83, 0.16),
			success:     s.Hex("#4cc38a"),
			successSoft: s.RGBA(76, 195, 138, 0.16),
			info:        s.Hex("#6aa7f5"),
			infoSoft:    s.RGBA(106, 167, 245, 0.16),
			danger:      s.Hex("#f06a6a"),
			dangerSoft:  s.RGBA(240, 106, 106, 0.16),
			gold:        s.Hex("#eab95c"),
			goldSoft:    s.RGBA(234, 185, 92, 0.16),
			glassBg:     s.RGBA(30, 29, 36, 0.82),
			glassBorder: s.RGBA(255, 255, 255, 0.12),

			cardShadow:     s.BoxShadow{X: 0, Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, 0.28)},
			selectedShadow: s.BoxShadow{X: 0, Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.30)},
			popShadow:      s.BoxShadow{X: 0, Y: 10, Blur: 26, Color: s.RGBA(0, 0, 0, 0.42)},
			ctaShadow:      s.RGBA(0, 0, 0, 0.30),
		}
	}
	return palette{
		canvas:      s.Hex("#f7f7f9"),
		sidebar:     s.Hex("#ececef"),
		paper:       s.Hex("#ffffff"),
		surface:     s.Hex("#f0f0f3"),
		hover:       s.Hex("#e6e6eb"),
		ink:         s.Hex("#1d1d1f"),
		muted:       s.Hex("#595960"),
		line:        s.Hex("#e0e0e5"),
		lineSubtle:  s.RGBA(0, 0, 0, 0.07),
		accent:      s.Hex("#bd354b"),
		accentFill:  s.Hex("#ae2e43"),
		sakura:      s.Hex("#f27b8e"),
		accentSoft:  s.Hex("#fbeaf0"),
		warn:        s.Hex("#a5661b"),
		warnSoft:    s.Hex("#fdf3e3"),
		success:     s.Hex("#1d8a56"),
		successSoft: s.Hex("#e6f5ec"),
		info:        s.Hex("#2d6ab3"),
		infoSoft:    s.Hex("#eaf2fb"),
		danger:      s.Hex("#cf3737"),
		dangerSoft:  s.Hex("#fdecec"),
		gold:        s.Hex("#8a5c12"),
		goldSoft:    s.Hex("#faf0d7"),
		glassBg:     s.RGBA(250, 251, 255, 0.84),
		glassBorder: s.RGBA(255, 255, 255, 0.78),

		cardShadow:     s.BoxShadow{X: 0, Y: 4, Blur: 16, Color: s.RGBA(29, 29, 31, 0.05)},
		selectedShadow: s.BoxShadow{X: 0, Y: 2, Blur: 8, Color: s.RGBA(29, 29, 31, 0.06)},
		popShadow:      s.BoxShadow{X: 0, Y: 10, Blur: 26, Color: s.RGBA(29, 29, 31, 0.12)},
		ctaShadow:      s.RGBA(189, 53, 75, 0.18),
	}
}

// nativeTheme 基于 MyGo 默认主题覆盖为小玉系配色与字体栈。
func nativeTheme(p palette, dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.canvas
	t.Surface = p.paper
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.hover
	t.Border = p.line
	t.Text = p.ink
	t.TextMuted = p.muted
	// 语义色也同步为小玉色板，保证 CrychicUI 的 Danger / Warning / Success 组件与自有组件同色。
	t.Danger = p.danger
	t.Warning = p.warn
	t.Success = p.success
	t.Accent = p.accent
	t.AccentHover = p.accent
	t.AccentPressed = p.accentFill
	t.AccentText = s.Hex("#ffffff")
	t.Selection = p.accentSoft
	t.Focus = p.accent
	if dark {
		t.Inverse = p.surface
	} else {
		t.Inverse = p.paper
	}
	t.InverseText = p.ink
	t.Radius = radiusCard
	t.Spacing = 4
	t.FontSize = 14
	// 与原型字体栈一致：中文优先 HarmonyOS Sans SC / MiSans / 微软雅黑，拉丁字母回退 Segoe UI。
	t.Font = "HarmonyOS Sans SC, MiSans, Microsoft YaHei UI, Segoe UI, sans-serif"
	return t
}

// tooltipStyle 将原生 Tooltip 统一为白底细描边的轻浮层，避免默认黑底反色浮窗。
func tooltipStyle(p palette, dark bool) s.Attr {
	bg := p.paper
	border := s.RGBA(0, 0, 0, 0.08)
	shadow := s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: s.RGBA(29, 29, 31, 0.12)}
	if dark {
		bg = p.surface
		border = s.RGBA(255, 255, 255, 0.12)
		shadow = s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.42)}
	}
	return s.Of(
		s.MaxWidth(300),
		s.Padding(5, 9),
		s.Radius(radiusSmall),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(border),
		s.TextColor(p.ink),
		s.FontSize(11.5),
		s.FontWeight(s.Medium),
		s.LineHeight(1.4),
		s.Shadow(shadow),
	)
}

package ui

import (
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 启动动画时长与节奏（参考「小玉工具箱」开屏动画的仪式感，但更克制短促）：
// 0~340ms 徽标弹性弹出 + 标题上浮；300~660ms 徽标 135° 斜向扫光；
// 640~1120ms 全屏幕布淡出 + 柔光环扩散揭晓主界面。
const launchTotal = 1120 * time.Millisecond

// EnableLaunchAnimation 由正式入口调用，开启一次性启动动画。
// 测试与无头构造默认关闭，避免幕布遮挡交互断言与像素校验。
func (a *App) EnableLaunchAnimation() { a.launch = true }

// launchOverlay 是覆盖整窗、不拦截输入的启动幕布：
// 仅按首帧起算的时间线自绘，结束或系统开启「减弱动态效果」时自动卸载。
func (a *App) launchOverlay() {
	if !a.launch {
		return
	}
	if ui.Untrack(func() bool { return ui.Current().Preferences().ReduceMotion }) {
		return
	}
	ui.Dynamic(func() {
		if a.launchDone.Get() {
			return
		}
		pal := a.pal
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.ZIndex(999),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			// 底层（子元素之下）：0~640ms 全屏主题幕布 + 徽标背后绯红柔光晕。
			now := p.Now()
			if a.launchAt.IsZero() {
				a.launchAt = now
			}
			gone := now.Sub(a.launchAt)
			if p.ReduceMotion() || gone >= launchTotal {
				a.launchDone.Set(true)
				return
			}
			p.AnimationFrame()
			t := float32(gone.Milliseconds())
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			if t < 640 {
				p.Fill(r, pal.canvas, 0)
			}
			glow := outCubic(launchSpan(t, 0, 260)) * (1 - inOutCubic(launchSpan(t, 560, 1000)))
			if glow > 0 {
				gA := float32(0.16)
				if a.dark {
					gA = 0.26
				}
				core := ui.Rect{X: cx - 56, Y: cy - 26 - 56, W: 112, H: 112}
				p.Shadow(core, 56, 0, 0, 200, 44, pal.accent.Alpha(gA*glow))
			}
		}).DrawOver(func(p *ui.Painter, r ui.Rect) {
			// 上层（徽标与标题之上）：640ms 起同一块主题幕布向透明淡出，连同徽标、标题
			// 一起柔和揭幕，避免元素在结尾瞬间消失；扩散柔光环叠在幕布之上散开。
			if a.launchAt.IsZero() {
				return
			}
			now := p.Now()
			gone := now.Sub(a.launchAt)
			if p.ReduceMotion() || gone >= launchTotal {
				a.launchDone.Set(true)
				return
			}
			p.AnimationFrame()
			t := float32(gone.Milliseconds())
			if t < 640 {
				return
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			reveal := launchSpan(t, 640, 1120)
			veil := 1 - outCubic(reveal)
			if veil > 0 {
				p.Fill(r, pal.canvas.Alpha(veil), 0)
			}
			expand := 26 * outCubic(reveal)
			half := 34 + expand
			p.Border(
				ui.Rect{X: cx - half, Y: cy - 26 - half, W: half * 2, H: half * 2},
				pal.accent.Alpha(0.34*veil), 2, half,
			)
		}).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
			).Children(func() {
				// 品牌徽标：玫红到樱粉的渐变，弹簧放大登场，135° 斜向高光扫过。
				badge := ui.Box().Key("launch-badge").Style(
					s.Width(68), s.Height(68), s.Radius(19), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					ui.GradientFill(a.ctaGradient),
					s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 24, Color: pal.ctaShadow}),
					ui.Animate(&ui.Transition{
						Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.2}},
						Pose:      true,
						Opacity:   true,
					}),
					s.Enter(s.Scale(0.64), s.Opacity(0)),
				)
				badge.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if a.launchAt.IsZero() {
						return
					}
					t := float32(p.Now().Sub(a.launchAt).Milliseconds())
					g := launchSpan(t, 300, 660)
					if g <= 0 || g >= 1 {
						return
					}
					p.AnimationFrame()
					at := -0.26 + 1.52*inOutCubic(g)
					peak := float32(0.34)
					if a.dark {
						peak = 0.22
					}
					white := s.RGB(255, 255, 255)
					p.FillGradient(r, ui.LinearGradient{
						Angle: 135,
						Stops: []ui.GradientStop{
							{Color: white.Alpha(0), At: at - 0.18},
							{Color: white.Alpha(peak), At: at},
							{Color: white.Alpha(0), At: at + 0.18},
						},
					}, 19)
				})
				badge.Children(func() {
					ui.Icon(icon.Must("book-open")).Style(s.Width(32), s.Height(32), s.TextColor(s.Hex("#ffffff")))
				})

				// 标题与副标题：自下方 8px 轻盈上浮淡入，与徽标同拍。
				ui.Column().Style(
					s.Align(s.Center), s.Gap(4),
					ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
						Pose:      true,
						Opacity:   true,
					}),
					s.Enter(s.Opacity(0), s.Translate(0, 8)),
				).Children(func() {
					ui.Text(AppName).Style(
						s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(pal.ink),
						s.LetterSpacing(0.6), s.NoWrap(true),
					)
					ui.Text("轻量需求管理与到点提醒").Style(
						s.FontSize(11.5), s.TextColor(pal.muted), s.NoWrap(true),
					)
				})
			})
		})
	})
}

// launchSpan 把时间线位置映射为 0..1 的区间进度。
func launchSpan(t, from, to float32) float32 {
	if t <= from {
		return 0
	}
	if t >= to {
		return 1
	}
	return (t - from) / (to - from)
}

func outCubic(x float32) float32 { y := 1 - x; return 1 - y*y*y }

func inOutCubic(x float32) float32 {
	if x < 0.5 {
		return 4 * x * x * x
	}
	y := -2*x + 2
	return 1 - y*y*y/2
}

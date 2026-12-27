package ui

import (
	"github.com/egoist/mygo"
	"kogyokufolio/internal/desktop"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
)

// settingsPane 是克制的设置页：分组标题 + 浅灰圆角分组卡片 + 右侧分段胶囊。
func (a *App) settingsPane() {
	pal := a.pal
	title, sub := a.viewTitle()
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Padding(mainPadTop, mainPadX, mainPadBottom, mainPadX), s.Gap(12),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(pal.ink), s.LineHeight(1.25))
			ui.Text(sub).Style(s.FontSize(12), s.TextColor(pal.muted), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"))
		})

		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(18), s.Padding(0, 0, 6, 0)).Children(func() {
				// 1. 外观与显示
				a.settingsGroup("外观与显示", "主题配色与列表分页密度 · 修改即时生效", func() {
					a.settingsRow("界面主题", "在浅色纸面与夜间深色主题之间切换，窗口与主界面即时生效。", func() {
						a.segmentedControl("theme", []segItem{
							{Label: "浅色", Selected: a.data.Settings.Theme != model.ThemeDark},
							{Label: "深色", Selected: a.data.Settings.Theme == model.ThemeDark},
						}, func(i int) {
							if i == 0 {
								a.setTheme(model.ThemeLight)
							} else {
								a.setTheme(model.ThemeDark)
							}
						})
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.lineSubtle))
					a.settingsRow("主界面每页条数", "列表较长时按页展示，底部翻页条与这里保持同步。", func() {
						sizes := model.AllowedPageSizes()
						items := make([]segItem, 0, len(sizes))
						for _, n := range sizes {
							items = append(items, segItem{Label: strconv.Itoa(n) + " 条", Selected: n == sanitizePageSize(a.data.Settings.PageSize)})
						}
						a.segmentedControl("page-size", items, func(i int) {
							if i >= 0 && i < len(sizes) {
								a.setPageSize(sizes[i])
							}
						})
					})
				})

				a.settingsGroup("顶部贴边抽屉", "拖动细条或抽屉标题栏可调整位置", func() {
					a.settingsRow("关闭后显示顶部细条", "关闭主窗口后仍可从托盘打开。", func() {
						a.toggleControl("dock-on-close", a.data.Settings.DockOnClose && a.data.Settings.DockVisible, func(st *model.Settings, v bool) { st.DockOnClose = v; st.DockVisible = v })
					})
					a.settingsRow("悬停展开延迟", "短暂停留后再展开，减少误触。", func() {
						a.numberControl("hover-delay", model.AllowedHoverDelays(), a.data.Settings.HoverDelayMs, " ms", func(st *model.Settings, n int) { st.HoverDelayMs = n })
					})
					a.settingsRow("细条水平位置", "", func() {
						a.softPillButton("恢复居中", nil, pal.surface, pal.ink, pal.hover, pal.accent, func() { a.updateSettings(func(st *model.Settings) { st.DockXRatio = .5 }) })
					})
				})
				a.settingsGroup("提醒与防打扰", "", func() {
					a.settingsRow("到点提示音", "", func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							a.softPillButton("试听", nil, pal.accentSoft, pal.accent, pal.hover, pal.accent, desktop.PlayChime)
							a.toggleControl("muted", !a.data.Settings.Muted, func(st *model.Settings, v bool) { st.Muted = !v })
						})
					})
					a.settingsRow("默认推迟时长", "用于提醒卡与顶部抽屉。", func() {
						a.numberControl("snooze", model.AllowedSnoozeMinutes(), a.data.Settings.SnoozeMinutes, " 分钟", func(st *model.Settings, n int) { st.SnoozeMinutes = n })
					})
					a.settingsRow("全屏自动避让", "退出游戏或演示后补发提醒。", func() {
						a.toggleControl("fullscreen", a.data.Settings.FullscreenSuppress, func(st *model.Settings, v bool) { st.FullscreenSuppress = v })
					})
				})
				a.settingsGroup("系统与数据", "数据仅保存在本机", func() {
					a.settingsRow("开机自启动", "登录 Windows 后静默进入托盘。", func() {
						a.toggleControl("auto-start", a.data.Settings.AutoStart, func(st *model.Settings, v bool) { st.AutoStart = v })
					})
					desc := a.storePath
					if desc == "" {
						desc = "尚未确定本地数据文件位置"
					}
					if a.readOnly {
						desc += "（当前为只读临时模式，原文件不会被覆盖）"
					}
					a.settingsRow("本地数据文件", desc, func() {
						a.softPillButton("打开数据目录", iconFolder, pal.surface, pal.ink, pal.hover, pal.ink, a.openDataDir)
					})
					a.settingsRow("备份数据", "包含所有项目、任务、备注与设置。", func() {
						a.softPillButton("导出 JSON 备份", nil, pal.accentSoft, pal.accent, pal.hover, pal.accent, a.backup)
					})
				})
			})
		})
	})
}

// settingsGroup 渲染一个分组标题与说明，以及承载多行设置的浅灰圆角卡片。
func (a *App) settingsGroup(title, sub string, rows func()) {
	pal := a.pal
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(pal.ink), s.NoWrap(true))
			ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(pal.muted), s.NoWrap(true))
		})
		ui.Column().Style(
			s.Width(s.Fill), s.Background(pal.canvas),
			s.BorderWidth(1), s.BorderColor(pal.line), s.Radius(radiusCard),
			s.Padding(2, 14),
		).Children(rows)
	})
}

// settingsRow 是分组卡片内的一行：左侧标签与说明，右侧控件。
func (a *App) settingsRow(label, desc string, control func()) {
	pal := a.pal
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(12, 0), s.Align(s.Center), s.Gap(14),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(pal.ink), s.NoWrap(true))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(pal.muted), s.LineHeight(1.55))
			}
		})
		ui.Box().Style(s.NoShrink(true)).Children(func() { ui.Dynamic(func() { _ = a.rev.Get(); control() }) })
	})
}

func (a *App) toggleControl(key string, on bool, set func(*model.Settings, bool)) {
	a.segmentedControl(key, []segItem{{"关", !on}, {"开", on}}, func(i int) { a.updateSettings(func(st *model.Settings) { set(st, i == 1) }) })
}
func (a *App) numberControl(key string, values []int, cur int, unit string, set func(*model.Settings, int)) {
	items := make([]segItem, len(values))
	for i, n := range values {
		items[i] = segItem{strconv.Itoa(n) + unit, n == cur}
	}
	a.segmentedControl(key, items, func(i int) { a.updateSettings(func(st *model.Settings) { set(st, values[i]) }) })
}
func (a *App) backup() {
	if a.win == nil {
		return
	}
	name := "小玉云笈-" + a.now().Format("20060102-150405") + ".json"
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "导出 JSON 备份", ButtonLabel: "导出", DefaultPath: name, Filters: []mygo.FileFilter{{Name: "JSON 文件", Extensions: []string{"json"}}}})
		a.win.Update(func() {
			if err != nil {
				a.Report("打开保存窗口失败：" + err.Error())
				return
			}
			if path == "" {
				return
			}
			if err := a.store.Backup(path, a.data); err != nil {
				a.Report("备份失败：" + err.Error())
				return
			}
			a.Report("备份已导出")
		})
	}()
}

// segItem 是分段胶囊中的一个选项。
type segItem struct {
	Label    string
	Selected bool
}

// segmentedControl 是右侧的分段胶囊（浅色 / 深色、10 / 20 / 50 条）。
// key 用于共享 Match Key：同一控件的选中白块在分段之间以 240ms 阻尼曲线平滑滑动。
func (a *App) segmentedControl(key string, items []segItem, onPick func(int)) {
	pal := a.pal
	ui.Row().Style(
		s.Padding(2), s.Radius(radiusPill), s.Background(pal.surface),
		s.BorderWidth(1), s.BorderColor(pal.line), s.Gap(2), s.NoShrink(true),
		s.Align(s.Center),
	).Children(func() {
		for rawIdx, raw := range items {
			idx := rawIdx
			item := raw
			attrs := []s.Attr{
				ui.Animate(motionPress), s.Pressed(s.Scale(0.96)),
				s.Height(26), s.Padding(0, 12), s.Radius(radiusPill),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Position(s.Relative), s.Cursor(s.CursorPointer),
			}
			fg := pal.muted
			weight := s.Medium
			if item.Selected {
				attrs = append(attrs, s.Background(s.Transparent), s.ZIndex(1))
				fg = pal.accent
				weight = s.Bold
			} else {
				attrs = append(attrs, s.Background(s.Transparent), s.Hover(s.Background(pal.hover)))
			}
			selected := item.Selected
			b := motionButton().Label(item.Label).Style(attrs...).Children(func() {
				if selected {
					thumb := pal.paper
					if a.dark {
						thumb = pal.hover
					}
					ui.Box().PassThrough(true).Style(
						s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(0),
						s.Radius(radiusPill), s.Background(thumb), s.Shadow(pal.selectedShadow),
						ui.Animate(&ui.Transition{Animation: motionSelect, Match: pillMatchKey("seg:" + key)}),
					)
				}
				ui.Text(item.Label).Style(
					s.Position(s.Relative), s.ZIndex(2),
					s.FontSize(12), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true),
				)
			})
			if selected {
				b.Label(item.Label + "（已选）")
			}
			b.OnClick(func() { onPick(idx) })
		}
	})
}

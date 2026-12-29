package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
)

var (
	iconHistory  = icon.Must("history")
	iconRestore  = icon.Must("rotate-ccw")
	iconBackupUp = icon.Must("file-up")
	iconWarn     = icon.Must("triangle-alert")
)

// historyReadOnlyRestoreMsg 是只读临时模式下禁止用备份覆盖原文件的统一提示。
const historyReadOnlyRestoreMsg = "只读临时模式：原数据文件已损坏或无法读取，不会用备份覆盖它。请先修复或移走原文件后重新启动。"

// historyTarget 是一次待确认的恢复目标：预览信息 + 已校验的独立数据副本。
type historyTarget struct {
	Info     store.BackupInfo
	Data     *model.Data
	FromFile bool
}

// openBackupFilePicker 弹出系统文件选择窗口，选择要恢复的备份 JSON。
// 独立成包级变量便于测试注入临时文件路径，避免测试弹出真实窗口。
var openBackupFilePicker = func(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       "选择备份文件",
		ButtonLabel: "选择",
		Filters:     []mygo.FileFilter{{Name: "JSON 备份", Extensions: []string{"json"}}},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// openHistory 打开「备份与恢复」弹窗；列表每次打开时重新读取备份目录。
func (a *App) openHistory() {
	if a == nil || a.historyOpen == nil {
		return
	}
	a.closePopovers()
	a.historyOpen.Set(true)
}

// historyDialog 是挂在根视图上的备份与恢复弹窗，视觉与删除确认弹窗保持一致：
// 遮罩淡入、卡片轻抬弹入，关闭时沿原路回落淡出；内容区按列表 / 二次确认两种状态切换。
func (a *App) historyDialog() {
	if a == nil || a.historyOpen == nil {
		return
	}
	ui.DialogBase(a.historyOpen, func(back, panel ui.Element) {
		back.Style(
			s.Dynamic(func() s.Attr {
				_ = a.rev.Get()
				if a.dark {
					return s.Background(s.RGBA(0, 0, 0, 0.36))
				}
				return s.Background(s.RGBA(15, 18, 28, 0.22))
			}),
			ui.Animate(confirmBackdropMotion),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
		)
		// 弹窗每次打开都会重建：这些局部信号只属于本次打开，关闭后随界面一起释放。
		target := ui.NewSignal[*historyTarget](nil)
		notice := ui.NewSignal("")
		listRev := ui.NewSignal(0)
		clearNotice := func() { notice.Set("") }
		backToList := func() {
			clearNotice()
			target.Set(nil)
			listRev.Update(func(n int) int { return n + 1 })
		}
		panel.Label("备份与恢复").Style(
			s.Width(580), s.Height(440), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(94)),
			s.Padding(20, 22, 16, 22), s.Gap(0), s.Radius(20), s.Overflow(s.Clip),
			// 面板底色随主题变化（例如系统外观切换）时与内容一起更新，不会残留旧主题色。
			s.Dynamic(func() s.Attr {
				_ = a.rev.Get()
				p := a.pal
				shadow := s.BoxShadow{X: 0, Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.22)}
				if a.dark {
					shadow = s.BoxShadow{X: 0, Y: 20, Blur: 52, Color: s.RGBA(0, 0, 0, 0.48)}
				}
				return s.Of(s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.line), s.Shadow(shadow))
			}),
			ui.Animate(confirmPanelMotion),
			s.Enter(s.Opacity(0), s.Translate(0, 10), s.Scale(0.96)),
			s.Exit(s.Opacity(0), s.Translate(0, 8), s.Scale(0.975)),
		).Children(func() {
			ui.Dynamic(func() {
				_ = a.rev.Get()
				note := notice.Get()
				if t := target.Get(); t != nil {
					a.historyConfirmBody(t, note, backToList, func() {
						if msg := a.applyHistoryRestore(t); msg != "" {
							notice.Set(msg)
							return
						}
						a.historyOpen.Set(false)
						a.showToast("已恢复备份，恢复前的数据已自动备份")
					})
					return
				}
				_ = listRev.Get()
				backups, listErr := a.historyBackups()
				a.historyListBody(backups, listErr, note, func() {
					if a.readOnly {
						// 只读横幅已常驻说明原因，这里不再重复叠加提示。
						return
					}
					if a.store == nil {
						notice.Set("未绑定本地存储，无法读取备份文件。")
						return
					}
					a.pickHistoryBackupFile(func(path string, err error) {
						if err != nil {
							notice.Set("打开文件选择窗口失败：" + err.Error())
							return
						}
						if strings.TrimSpace(path) == "" {
							return
						}
						info, data, err := store.InspectBackup(path)
						if err != nil {
							notice.Set("无法使用该文件恢复：" + err.Error())
							return
						}
						clearNotice()
						target.Set(&historyTarget{Info: info, Data: data, FromFile: true})
					})
				}, func() {
					a.historyOpen.Set(false)
				}, func(info store.BackupInfo) {
					inspected, data, err := store.InspectBackup(info.Path)
					if err != nil {
						notice.Set("无法读取该备份（可能已被移除或损坏）：" + err.Error())
						listRev.Update(func(n int) int { return n + 1 })
						return
					}
					clearNotice()
					target.Set(&historyTarget{Info: inspected, Data: data})
				})
			})
		})
	})
}

// historyBackups 读取当前备份列表；未绑定存储或读取失败时返回可展示的错误说明。
func (a *App) historyBackups() ([]store.BackupInfo, string) {
	if a.store == nil {
		return nil, "未绑定本地存储，无法读取备份列表。"
	}
	list, err := a.store.ListBackups()
	if err != nil {
		return nil, "读取备份列表失败：" + err.Error()
	}
	return list, ""
}

// pickHistoryBackupFile 调用文件选择器并在界面线程回传结果。
// 没有真实窗口（测试器）时同步调用，不启动额外 goroutine。
func (a *App) pickHistoryBackupFile(done func(path string, err error)) {
	if a.win == nil {
		path, err := openBackupFilePicker(nil)
		done(path, err)
		return
	}
	go func() {
		path, err := openBackupFilePicker(a.win)
		a.win.Update(func() { done(path, err) })
	}()
}

// historyListBody 渲染备份列表：时间、原因徽标、数量与内容摘要，底部提供文件恢复与关闭。
func (a *App) historyListBody(backups []store.BackupInfo, listErr, note string, onPickFile, onClose func(), onOpen func(store.BackupInfo)) {
	pal := a.pal
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
		a.historyHeader()
		if a.readOnly {
			a.historyNoticeBox(historyReadOnlyRestoreMsg)
		}
		if listErr != "" {
			a.historyNoticeBox(listErr)
		} else if note != "" && !(a.readOnly && note == historyReadOnlyRestoreMsg) {
			a.historyNoticeBox(note)
		}

		if listErr != "" && len(backups) == 0 {
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("暂时无法读取备份列表").Style(s.FontSize(12.5), s.TextColor(pal.muted))
			})
		} else if len(backups) == 0 {
			a.historyEmptyState()
		} else {
			ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 2, 0, 0)).Children(func() {
					for _, raw := range backups {
						info := raw
						a.historyBackupRow(info, func() { onOpen(info) })
					}
				})
			})
		}

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Text(fmt.Sprintf("自动备份保留 %d 天", store.BackupRetentionDays)).Style(
				s.FontSize(11), s.TextColor(pal.muted), s.Grow(1), s.MinWidth(0),
				s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"),
			)
			a.softPillButton("从文件恢复…", iconBackupUp, pal.accentSoft, pal.accent, pal.hover, pal.accent, onPickFile)
			a.softPillButton("关闭", nil, pal.surface, pal.ink, pal.hover, pal.ink, onClose)
		})
	})
}

// historyHeader 是弹窗顶部的图标、标题与说明。
func (a *App) historyHeader() {
	p := a.pal
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Box().Style(
			s.Width(38), s.Height(38), s.Radius(radiusPill), s.NoShrink(true),
			s.Background(p.accentSoft), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(iconHistory).Style(s.Width(18), s.Height(18), s.TextColor(p.accent))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text("备份与恢复").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
			ui.Text(fmt.Sprintf("每日首次修改前自动备份，保留 %d 天；恢复前也会先备份当前数据。", store.BackupRetentionDays)).Style(
				s.FontSize(11.5), s.TextColor(p.muted), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"),
			)
		})
	})
}

// historyNoticeBox 在弹窗内展示只读、错误等需要用户留意的说明（不依赖会被遮罩盖住的底部轻提示）。
func (a *App) historyNoticeBox(msg string) {
	p := a.pal
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 11), s.Radius(radiusControl),
		s.Background(p.warnSoft), s.Align(s.Center), s.Gap(8),
	).Children(func() {
		ui.Icon(iconWarn).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(p.warn))
		ui.Text(msg).Style(s.FontSize(11.5), s.TextColor(p.warn), s.Grow(1), s.MinWidth(0), s.LineHeight(1.45))
	})
}

// historyEmptyState 是尚无任何备份时的克制空状态。
func (a *App) historyEmptyState() {
	p := a.pal
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(6), s.Padding(0, 28),
	).Children(func() {
		ui.Box().Style(
			s.Width(44), s.Height(44), s.Radius(radiusPill), s.NoShrink(true),
			s.Background(p.surface), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(iconHistory).Style(s.Width(20), s.Height(20), s.TextColor(p.muted))
		})
		ui.Text("还没有可恢复的备份").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(p.ink))
		ui.Text("每日首次修改前会自动备份原数据；也可以从已有的 JSON 备份文件恢复。").Style(
			s.FontSize(11.5), s.TextColor(p.muted), s.LineHeight(1.5),
		)
	})
}

// historyKindStyle 返回备份来源对应的徽标底色、前景色与图标。
func historyKindStyle(p palette, kind store.BackupKind) (bg, fg s.Color, ic *ui.SVG) {
	switch kind {
	case store.BackupKindDaily:
		return p.infoSoft, p.info, iconHistory
	case store.BackupKindSnapshot:
		return p.accentSoft, p.accent, iconRestore
	default:
		return p.warnSoft, p.warn, iconBackupUp
	}
}

// historyBackupRow 是列表中的一份备份：时间、原因徽标、数量与内容预览，整行可点击进入二次确认。
func (a *App) historyBackupRow(info store.BackupInfo, onClick func()) {
	p := a.pal
	badgeBg, badgeFg, ic := historyKindStyle(p, info.Kind)
	timeText := formatBackupTime(info.CreatedAt, a.now())
	label := "恢复备份：" + timeText + " · " + info.Reason
	row := motionButton().Key("backup-"+info.Name).Label(label).Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 12), s.Radius(radiusCard),
		s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
		s.Align(s.Center), s.Gap(10), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(p.hover), s.BorderColor(p.accent)),
	).Children(func() {
		ui.Box().Style(
			s.Width(32), s.Height(32), s.Radius(radiusPill), s.NoShrink(true),
			s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(badgeFg))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				ui.Text(timeText).Style(
					s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(p.ink),
					s.NoWrap(true), s.NoShrink(true),
				)
				ui.Box().Style(
					s.NoShrink(true), s.Padding(1, 7), s.Radius(radiusPill), s.Background(badgeBg),
				).Children(func() {
					ui.Text(clipBackupReason(info.Reason, 14)).Style(
						s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(badgeFg), s.NoWrap(true),
					)
				})
			})
			ui.Text(formatBackupCounts(info)).Style(
				s.FontSize(11.5), s.TextColor(p.muted), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"),
			)
			ui.Text(formatBackupPreview(info)).Style(
				s.FontSize(11), s.TextColor(p.muted), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
			ui.Text("恢复").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(p.accent), s.NoWrap(true))
			ui.Icon(iconChevron).Style(s.Width(11), s.Height(11), s.Rotate(-90), s.TextColor(p.accent))
		})
	})
	row.Tooltip("查看详情并确认恢复")
	row.OnClick(onClick)
}

// historyConfirmBody 是恢复前的二次确认：列出备份详情与影响，确认后才真正恢复。
func (a *App) historyConfirmBody(t *historyTarget, note string, onCancel, onConfirm func()) {
	p := a.pal
	info := t.Info
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12), s.NoShrink(true)).Children(func() {
			ui.Box().Style(
				s.Width(38), s.Height(38), s.Radius(radiusPill), s.NoShrink(true),
				s.Background(p.accentSoft), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(iconHistory).Style(s.Width(18), s.Height(18), s.TextColor(p.accent))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text("确认恢复这份备份？").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(p.ink), s.LineHeight(1.35))
				ui.Text("当前数据会先自动备份为「恢复前」，再替换为下面的备份内容。恢复后仍可从备份再次恢复。").Style(
					s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.55),
				)
			})
		})
		if a.readOnly {
			a.historyNoticeBox(historyReadOnlyRestoreMsg)
		}
		if note != "" && !(a.readOnly && note == historyReadOnlyRestoreMsg) {
			a.historyNoticeBox(note)
		}
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
				s.Radius(radiusCard), s.Padding(12, 14), s.Gap(8),
			).Children(func() {
				a.historyDetailRow("备份时间", formatBackupTime(info.CreatedAt, a.now()), false)
				a.historyDetailRow("备份原因", info.Reason, false)
				if t.FromFile {
					a.historyDetailRow("备份文件", info.Name, false)
				}
				a.historyDetailRow("数据数量", formatBackupCounts(info), false)
				preview := "没有待办需求"
				if len(info.Preview) > 0 {
					preview = strings.Join(info.Preview, " / ")
				}
				a.historyDetailRow("内容预览", preview, true)
				a.historyDetailRow("本机设置", "开机自启动保留本机当前设置，其余设置随备份恢复", true)
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.NoShrink(true)).Children(func() {
			button.Ghost("取消", onCancel)
			button.Destructive("确认恢复", onConfirm)
		})
	})
}

// historyDetailRow 是确认页详情卡片里的一行「标签 + 值」。
func (a *App) historyDetailRow(label, value string, wrap bool) {
	p := a.pal
	attrs := []s.Attr{s.FontSize(12), s.TextColor(p.ink), s.Grow(1), s.MinWidth(0), s.LineHeight(1.5)}
	if wrap {
		attrs = append(attrs, s.Wrap(true))
	} else {
		attrs = append(attrs, s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"))
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(p.muted), s.NoWrap(true), s.NoShrink(true))
		ui.Text(value).Style(attrs...)
	})
}

// applyHistoryRestore 执行恢复：校验目标 → 保留本机自启动设置 → 恢复前备份 → 交给 restoreSnapshot 落盘。
// 返回空字符串表示成功；否则返回应展示在确认页内的错误说明。
func (a *App) applyHistoryRestore(t *historyTarget) string {
	if t == nil || t.Data == nil {
		return "没有可恢复的备份数据。"
	}
	if a.readOnly {
		return historyReadOnlyRestoreMsg
	}
	if a.store == nil || a.data == nil {
		return "未绑定本地存储或数据，无法恢复。"
	}
	next := t.Data.Clone()
	if next == nil {
		return "备份数据为空，无法恢复。"
	}
	// 开机自启动是本机系统状态：始终沿用当前设置，恢复流程不调用注册表相关接口。
	next.Settings.AutoStart = a.data.Settings.AutoStart
	if err := next.Validate(); err != nil {
		return "备份数据无效，无法恢复：" + err.Error()
	}
	// 先把尚未落盘的备注防抖保存清掉，避免恢复完成后旧草稿再次写回覆盖恢复结果。
	a.Flush()
	if err := a.store.SnapshotBefore("恢复前", a.data); err != nil {
		return "恢复前自动备份失败，已取消恢复：" + err.Error()
	}
	if !a.restoreSnapshot(next) {
		return "恢复失败：数据未写入，原数据保持不变。"
	}
	return ""
}

// formatBackupTime 生成「12月29日 14:30:05」样式的备份时间；跨年补全年份。
func formatBackupTime(t time.Time, now time.Time) string {
	if t.IsZero() {
		return "时间未知"
	}
	t = t.In(now.Location())
	if t.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日 %02d:%02d:%02d", int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second())
	}
	return fmt.Sprintf("%d年%d月%d日 %02d:%02d:%02d", t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second())
}

// formatBackupCounts 汇总备份数量，供列表与确认页预览。
func formatBackupCounts(info store.BackupInfo) string {
	todo := info.Tasks - info.Done
	if todo < 0 {
		todo = 0
	}
	parts := []string{
		fmt.Sprintf("任务 %d 条（待办 %d · 已完成 %d）", info.Tasks, todo, info.Done),
		fmt.Sprintf("回收站 %d", info.Trash),
		fmt.Sprintf("项目 %d 个", info.Projects),
	}
	if info.Releases > 0 {
		parts = append(parts, fmt.Sprintf("更新日志 %d 条", info.Releases))
	}
	return strings.Join(parts, " · ")
}

// formatBackupPreview 汇总备份中前几条任务的标题。
func formatBackupPreview(info store.BackupInfo) string {
	if len(info.Preview) == 0 {
		return "内容预览：没有待办需求"
	}
	return "内容预览：" + strings.Join(info.Preview, " / ")
}

// clipBackupReason 限制徽标中的原因长度，避免用户自定义的长原因挤占时间与数量。
func clipBackupReason(reason string, maxRunes int) string {
	reason = strings.TrimSpace(reason)
	runes := []rune(reason)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return reason
	}
	return string(runes[:maxRunes]) + "…"
}

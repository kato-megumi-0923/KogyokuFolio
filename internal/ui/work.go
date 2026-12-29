package ui

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
)

const (
	// workAssetsDir 与 data.json 同目录，用来保存从拖入或剪贴板附加的本地图片。
	workAssetsDir = "work-assets"
	// workMaxImageBytes 限制单张附加图片的大小，避免误粘贴超大位图阻塞界面。
	workMaxImageBytes = 32 << 20
)

var (
	workIconLink  = icon.Must("link")
	workIconClip  = icon.Must("paperclip")
	workIconImage = icon.Must("image")
	workIconOpen  = icon.Must("external-link")
	workIconPlus  = icon.Must("plus")

	// 测试钩子：隔离资源管理器与系统文件选择器，避免测试触碰真实桌面。
	workRevealHook func(abs string) error
	workFilePicker func(a *App) ([]string, error)
)

// openWork 打开指定需求的开发面板；由详情底部入口调用。
func (a *App) openWork(id string) {
	if a.data == nil {
		return
	}
	if _, ok := a.data.TaskByID(id); !ok {
		return
	}
	a.closePopovers()
	a.workID = id
	if a.workOpen != nil {
		a.workOpen.Set(true)
	}
}

// workDialog 是开发面板弹层：子任务、关联资料与对外更新说明。
func (a *App) workDialog() {
	if a.workOpen == nil {
		return
	}
	ui.Watch(a.workOpen.Get, func(open, prev bool) {
		if open {
			return
		}
		if prev && a.flushWork != nil {
			f := a.flushWork
			a.flushWork = nil
			f()
			return
		}
		a.flushWork = nil
	})
	// 外部删除当前任务时自动收起面板，避免留下空白弹层。
	ui.Watch(func() bool {
		_ = a.rev.Get()
		if !a.workOpen.Get() {
			return true
		}
		_, ok := a.data.TaskByID(a.workID)
		return ok
	}, func(exists, prev bool) {
		if !exists && prev && a.workOpen.Peek() {
			a.workOpen.Set(false)
		}
	})

	ui.DialogBase(a.workOpen, func(back, panel ui.Element) {
		dim := s.RGBA(22, 20, 32, .16)
		if a.dark {
			dim = s.RGBA(0, 0, 0, .38)
		}
		back.Style(s.Background(dim), ui.Animate(detailBackdropMotion), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
		title := ui.NewMemo(func() string {
			a.rev.Get()
			if current, ok := a.data.TaskByID(a.workID); ok {
				return current.Title
			}
			return ""
		})
		panel.Label(func() string { return "开发面板：" + title.Get() }).Style(
			s.Width(560), s.MaxWidth(s.Percent(94)), s.Height(s.Percent(88)), s.MaxHeight(640),
			s.Padding(20, 22, 16), s.Gap(12), s.Radius(20), s.BorderWidth(1), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				a.rev.Get()
				return s.Of(s.Background(a.pal.paper), s.BorderColor(a.pal.lineSubtle), s.Shadow(a.pal.popShadow))
			}),
			ui.Animate(detailPanelMotion), s.Enter(s.Opacity(0), s.Translate(0, 10), s.Scale(.975)),
			s.Exit(s.Opacity(0), s.Translate(0, 6), s.Scale(.985)),
		).Children(func() {
			ui.DynamicOn(func() string { a.rev.Get(); return a.workID }, func(id string) {
				if task, ok := a.data.TaskByID(id); ok {
					a.flushWork = a.workBody(task.Clone())
				}
			})
		})
	})
}

// workBody 渲染面板内容并返回关闭前需要执行的更新说明落盘回调。
func (a *App) workBody(task model.Task) func() {
	p := a.pal
	id := task.ID
	ctx := ui.Current()
	ui.Shortcut(ui.Ctrl, ui.KeyV, func() {
		if a.workOpen.Peek() && !ctx.FocusTakesText() && !ctx.ShortcutRepeated() {
			a.pasteWorkScreenshot(id)
		}
	})
	subtaskDraft := ui.NewSignal("")
	linkDraft := ui.NewSignal("")
	note := ui.NewSignal(task.ReleaseNote)
	status := ui.NewSignal(a.workInitialStatus())

	var timer func()
	timerGen := 0
	cancelTimer := func() {
		timerGen++
		if timer != nil {
			timer()
			timer = nil
		}
	}
	ui.OnCleanup(cancelTimer)

	syncing := false
	commitNote := func(silent bool) bool {
		cancelTimer()
		cur, ok := a.data.TaskByID(id)
		if !ok {
			return false
		}
		value := strings.TrimSpace(note.Peek())
		if value == cur.ReleaseNote {
			if note.Peek() != cur.ReleaseNote {
				syncing = true
				note.Set(cur.ReleaseNote)
				syncing = false
			}
			if !silent {
				// 失焦保存失败后紧接着点「保存」时，保留失败提示，不被无改动分支覆盖。
				switch status.Peek() {
				case "编辑中…", "保存中…", "已保存":
					status.Set("已保存")
				}
			}
			return true
		}
		if !silent {
			status.Set("保存中…")
		}
		if a.editDetail(id, func(v *model.Task) { v.ReleaseNote = value }) {
			if note.Peek() != value {
				syncing = true
				note.Set(value)
				syncing = false
			}
			if !silent {
				status.Set("已保存")
			}
			return true
		}
		syncing = true
		note.Set(cur.ReleaseNote)
		syncing = false
		status.Set("保存失败")
		return false
	}
	noteChanged := func() {
		if syncing {
			return
		}
		cancelTimer()
		cur, ok := a.data.TaskByID(id)
		if !ok {
			return
		}
		if strings.TrimSpace(note.Peek()) == cur.ReleaseNote {
			status.Set("已保存")
			return
		}
		status.Set("编辑中…")
		if a.readOnly || a.store == nil || a.ctx == nil {
			return
		}
		gen := timerGen
		timer = a.ctx.After(600*time.Millisecond, func() {
			timer = nil
			if gen == timerGen {
				commitNote(false)
			}
		})
	}

	addSubtask := func() {
		title := strings.TrimSpace(subtaskDraft.Peek())
		if title == "" {
			a.showToast("先输入子任务内容")
			return
		}
		if !a.editDetail(id, func(v *model.Task) {
			v.Subtasks = append(v.Subtasks, model.Subtask{Title: title})
		}) {
			return
		}
		subtaskDraft.Set("")
	}
	toggleSubtask := func(i int) {
		cur, ok := a.data.TaskByID(id)
		if !ok || i < 0 || i >= len(cur.Subtasks) {
			return
		}
		a.editDetail(id, func(v *model.Task) {
			if i < len(v.Subtasks) {
				v.Subtasks[i].Done = !v.Subtasks[i].Done
			}
		})
	}
	removeSubtask := func(i int) {
		cur, ok := a.data.TaskByID(id)
		if !ok || i < 0 || i >= len(cur.Subtasks) {
			return
		}
		a.editDetail(id, func(v *model.Task) {
			if i < len(v.Subtasks) {
				v.Subtasks = append(v.Subtasks[:i], v.Subtasks[i+1:]...)
			}
		})
	}

	addLink := func() {
		value, err := a.normalizeWorkLink(linkDraft.Peek())
		if err != nil {
			a.showToast(err.Error())
			return
		}
		if !a.appendWorkLinks(id, []string{value}) {
			return
		}
		linkDraft.Set("")
	}

	// 顶部标题与关闭按钮。
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(workIconClip).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(p.accent))
				ui.Text("开发面板").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(p.ink), s.LineHeight(1.3))
			})
			ui.Dynamic(func() {
				_ = a.rev.Get()
				if current, ok := a.data.TaskByID(id); ok {
					ui.Text(current.Title).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
		})
		motionButton().Key("work-close").Label("关闭开发面板").Style(s.Width(29), s.Height(29), s.Radius(15),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(p.surface))).Children(func() {
			ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
		}).Tooltip("关闭（Esc）").OnClick(func() { a.workOpen.Set(false) })
	})
	dividerEl(p.lineSubtle, 0, 0)

	// 中段可滚动内容：小窗口下保持标题与底部操作始终可达。
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(0, 0, 4, 0)).Children(func() {
			// 1. 子任务：创建、勾选、移除与进度。
			ui.Column().Style(
				s.Width(s.Fill), s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
				s.Radius(radiusCard), s.Padding(12, 14), s.Gap(9),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("子任务").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
					ui.Box().Style(s.Grow(1))
					ui.Dynamic(func() {
						_ = a.rev.Get()
						cur, ok := a.data.TaskByID(id)
						if !ok {
							return
						}
						done, total := workProgress(cur.Subtasks)
						ui.Text(fmt.Sprintf("已完成 %d / %d", done, total)).Style(s.FontSize(11.5), s.TextColor(p.muted), s.NoWrap(true))
					})
				})
				ui.Dynamic(func() {
					_ = a.rev.Get()
					cur, ok := a.data.TaskByID(id)
					if !ok {
						return
					}
					done, total := workProgress(cur.Subtasks)
					ratio := float32(0)
					if total > 0 {
						ratio = float32(done) * 100 / float32(total)
					}
					ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(p.line), s.Overflow(s.Clip)).Children(func() {
						if done > 0 && total > 0 {
							ui.Box().Style(s.Width(s.Percent(ratio)), s.Height(6), s.Radius(3), s.Background(p.accent))
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					input := ui.TextInput(subtaskDraft).Placeholder("拆解下一步…").OnSubmit(addSubtask)
					input.Label("新子任务")
					input.Style(
						s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 9), s.Radius(radiusSmall),
						s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.line),
						s.Hover(s.BorderColor(p.accent.Alpha(.42))), s.Focused(s.BorderColor(p.accent.Alpha(.6))),
						s.FontSize(12.5), s.TextColor(p.ink),
					)
					a.primarySmallButton("添加子任务", addSubtask)
				})
				ui.Dynamic(func() {
					_ = a.rev.Get()
					cur, ok := a.data.TaskByID(id)
					if !ok {
						return
					}
					if len(cur.Subtasks) == 0 {
						ui.Text("还没有子任务，拆成几步更好推进").Style(s.FontSize(11.5), s.TextColor(p.muted))
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for i, raw := range cur.Subtasks {
							idx := i
							sub := raw
							label := "标记子任务完成：" + sub.Title
							edge, fill := p.muted.Alpha(.52), s.Transparent
							if sub.Done {
								label, edge, fill = "撤回子任务："+sub.Title, p.success, p.success
							}
							ui.Row().Style(s.Width(s.Fill), s.MinHeight(28), s.Align(s.Center), s.Gap(8)).Children(func() {
								check := motionButton().Key(fmt.Sprintf("work-sub-%d", idx)).Label(label).Style(
									s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true),
									s.BorderWidth(1.5), s.BorderColor(edge), s.Background(fill),
									s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(p.accent)),
								).Children(func() {
									if sub.Done {
										ui.Icon(iconCheck).Style(s.Width(11), s.Height(11), s.TextColor(s.Hex("#ffffff")))
									}
								})
								check.Tooltip(label).OnClick(func() { toggleSubtask(idx) })
								fg, weight := p.ink, s.Medium
								if sub.Done {
									fg, weight = p.muted, s.Regular
								}
								ui.Text(sub.Title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(weight),
									s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…")).Tooltip(sub.Title)
								a.workIconButton(fmt.Sprintf("work-sub-del-%d", idx), "移除子任务："+sub.Title, iconClose,
									"移除子任务", p.muted, func() { removeSubtask(idx) })
							})
						}
					})
				})
			})

			// 2. 关联资料：路径、http(s) 链接、文件选择、截图粘贴与拖入。
			ui.Column().Style(
				s.Width(s.Fill), s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
				s.Radius(radiusCard), s.Padding(12, 14), s.Gap(9),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("关联资料").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
					ui.Box().Style(s.Grow(1))
					ui.Text("拖入文件可直接附加").Style(s.FontSize(11), s.TextColor(p.muted), s.NoWrap(true))
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					input := ui.TextInput(linkDraft).Placeholder("输入文件路径或 http(s) 链接…").OnSubmit(addLink)
					input.Label("关联路径或链接")
					input.Style(
						s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 9), s.Radius(radiusSmall),
						s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.line),
						s.Hover(s.BorderColor(p.accent.Alpha(.42))), s.Focused(s.BorderColor(p.accent.Alpha(.6))),
						s.FontSize(12.5), s.TextColor(p.ink),
					)
					a.softPillButton("关联", nil, p.accentSoft, p.accent, p.hover, p.accent, addLink)
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					a.softPillButton("选择文件…", workIconClip, p.surface, p.ink, p.hover, p.accent, func() { a.chooseWorkFiles(id) })
					a.softPillButton("粘贴截图", workIconImage, p.surface, p.ink, p.hover, p.accent, func() { a.pasteWorkScreenshot(id) })
					ui.Text("Ctrl+V 粘贴截图 · 本地文件仅定位").Style(s.FontSize(11), s.TextColor(p.muted))
				})
				ui.Dynamic(func() {
					_ = a.rev.Get()
					cur, ok := a.data.TaskByID(id)
					if !ok {
						return
					}
					if len(cur.Links) == 0 {
						ui.Text("可拖入文件、粘贴截图，或关联路径与 http(s) 链接").Style(s.FontSize(11.5), s.TextColor(p.muted))
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for i, raw := range cur.Links {
							idx := i
							link := raw
							glyph, kind := workLinkVisual(link)
							ui.Row().Style(s.Width(s.Fill), s.MinHeight(32), s.Align(s.Center), s.Gap(7), s.Padding(0, 3)).Children(func() {
								ui.Icon(glyph).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(p.muted))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
									ui.Text(workLinkDisplay(link)).Style(s.FontSize(12.5), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…")).Tooltip(link)
									ui.Text(kind).Style(s.FontSize(10.5), s.TextColor(p.muted), s.NoWrap(true))
								})
								if _, ok := safeWorkURL(link); ok {
									a.workIconButton(fmt.Sprintf("work-link-open-%d", idx), "打开链接："+link, workIconOpen,
										"用默认浏览器打开 http(s) 链接", p.muted, func() { a.openWorkLink(link) })
									a.workIconButton(fmt.Sprintf("work-link-copy-%d", idx), "复制链接："+link, iconCopy,
										"复制链接", p.muted, func() { a.copyWorkLink(link) })
								} else {
									a.workIconButton(fmt.Sprintf("work-link-open-%d", idx), "定位："+link, iconFolder,
										"在资源管理器中定位（不直接运行文件）", p.muted, func() { a.openWorkLink(link) })
									a.workIconButton(fmt.Sprintf("work-link-copy-%d", idx), "复制路径："+link, iconCopy,
										"复制完整路径", p.muted, func() { a.copyWorkLink(link) })
								}
								a.workIconButton(fmt.Sprintf("work-link-del-%d", idx), "移除关联："+link, iconClose,
									"移除关联", p.muted, func() { a.removeWorkLink(id, link) })
							})
						}
					})
				})
			})

			// 3. 对外更新说明：随任务持久化，支持防抖自动保存、失焦保存与手动保存。
			ui.Column().Style(
				s.Width(s.Fill), s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
				s.Radius(radiusCard), s.Padding(12, 14), s.Gap(9),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("对外更新说明").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
					ui.Box().Style(s.Grow(1))
					ui.Dynamic(func() {
						st := status.Get()
						fg := p.muted
						if st == "保存失败" {
							fg = p.danger
						}
						ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
							if st == "已保存" {
								ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(p.success))
							}
							ui.Text(st).Style(s.FontSize(11), s.TextColor(fg))
						})
					})
				})
				area := ui.TextAreaBase(note).Placeholder("写清这次更新对外带来了哪些变化…").Lines(3, 6).OnSubmit(func() { commitNote(false) })
				area.Label("编辑对外更新说明")
				area.Style(
					s.Width(s.Fill), s.MinHeight(72), s.MaxHeight(150), s.Overflow(s.Clip),
					s.Padding(10, 12), s.Radius(radiusSmall), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.line),
					s.Hover(s.BorderColor(p.accent.Alpha(.42))), s.Focused(s.BorderColor(p.accent.Alpha(.6))),
					s.FontSize(12.5), s.LineHeight(1.55), s.TextColor(p.ink),
				)
				area.OnChange(noteChanged)
				area.OnFocusLeave(func() { commitNote(false) })
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("会随更新日志对外展示，仅保存在本机").Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(p.muted))
					a.softPillButton("保存更新说明", nil, p.surface, p.ink, p.hover, p.accent, func() { commitNote(false) })
				})
			})
		})
	})

	return func() { commitNote(true) }
}

func (a *App) workInitialStatus() string {
	switch {
	case a.readOnly || a.store == nil:
		return "仅本次使用"
	case a.dirty:
		return "未保存"
	default:
		return "已保存"
	}
}

// workProgress 统计子任务完成数与总数。
func workProgress(subs []model.Subtask) (done, total int) {
	total = len(subs)
	for _, sub := range subs {
		if sub.Done {
			done++
		}
	}
	return done, total
}

// workIconButton 是开发面板里的轻量图标操作按钮。
func (a *App) workIconButton(key, label string, glyph *ui.SVG, tip string, fg s.Color, onClick func()) ui.Element {
	p := a.pal
	b := closeButton().Key(key).Label(label).Style(
		s.Width(26), s.Height(26), s.Radius(7), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.Hover(s.Background(p.hover)), s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Icon(glyph).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(fg))
	})
	b.Tooltip(tip).OnClick(onClick)
	return b
}

// AttachDropped 处理拖入窗口的文件：只有详情或开发面板打开时接管。
// 返回 true 表示事件已被开发面板消费，调用方应阻止普通导入流程。
func (a *App) AttachDropped(paths []string) bool {
	if a.data == nil {
		return false
	}
	target := ""
	if a.workOpen != nil && a.workOpen.Peek() {
		if _, ok := a.data.TaskByID(a.workID); ok {
			target = a.workID
		}
	}
	if target == "" && a.detailOpen != nil && a.detailOpen.Peek() {
		if _, ok := a.data.TaskByID(a.detailID); ok {
			target = a.detailID
		}
	}
	if target == "" {
		return false
	}
	if len(paths) > 0 {
		a.attachWorkPaths(target, paths)
	}
	return true
}

func (a *App) attachWorkPaths(id string, paths []string) {
	if a.readOnly {
		a.showToast("只读临时模式，无法保存关联资料")
		return
	}
	cur, ok := a.data.TaskByID(id)
	if !ok {
		return
	}
	existing := make(map[string]bool, len(cur.Links))
	for _, l := range cur.Links {
		existing[l] = true
	}
	var added, copied []string
	var firstErr error
	recordErr := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	add := func(value string) {
		if value == "" || existing[value] {
			return
		}
		existing[value] = true
		added = append(added, value)
	}
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.ContainsRune(raw, 0) {
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			recordErr(err)
			continue
		}
		abs = filepath.Clean(abs)
		info, err := os.Stat(abs)
		if err != nil {
			recordErr(err)
			continue
		}
		if info.IsDir() {
			add(abs)
			continue
		}
		if rel, ok := a.workRelIfAsset(abs); ok {
			add(rel)
			continue
		}
		if info.Mode().IsRegular() && info.Size() <= workMaxImageBytes {
			if data, err := os.ReadFile(abs); err == nil {
				if ext, ok := detectWorkImage(data); ok {
					base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
					rel, saved, created, err := a.saveWorkImage(id, base, ext, data)
					if err != nil {
						recordErr(err)
						continue
					}
					if created {
						copied = append(copied, saved)
					}
					add(rel)
					continue
				}
			}
		}
		// 非图片文件、目录及过大的图片只记录路径，不复制也不执行。
		add(abs)
	}
	if len(added) == 0 {
		if firstErr != nil {
			a.showToast("附加失败：" + firstErr.Error())
		} else {
			a.showToast("这些资料已在关联列表中")
		}
		return
	}
	if !a.editDetail(id, func(v *model.Task) {
		have := make(map[string]bool, len(v.Links))
		for _, l := range v.Links {
			have[l] = true
		}
		for _, item := range added {
			if !have[item] {
				v.Links = append(v.Links, item)
				have[item] = true
			}
		}
	}) {
		for _, saved := range copied {
			_ = os.Remove(saved)
		}
		return
	}
	if firstErr != nil {
		a.showToast(fmt.Sprintf("已附加 %d 项，部分文件无法读取", len(added)))
	} else {
		a.showToast(fmt.Sprintf("已附加 %d 项资料", len(added)))
	}
}

func (a *App) appendWorkLinks(id string, values []string) bool {
	cur, ok := a.data.TaskByID(id)
	if !ok {
		return false
	}
	seen := make(map[string]bool, len(cur.Links))
	for _, l := range cur.Links {
		seen[l] = true
	}
	added := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		added = append(added, value)
	}
	if len(added) == 0 {
		a.showToast("该资料已在关联列表中")
		return false
	}
	if !a.editDetail(id, func(v *model.Task) {
		have := make(map[string]bool, len(v.Links))
		for _, l := range v.Links {
			have[l] = true
		}
		for _, item := range added {
			if !have[item] {
				v.Links = append(v.Links, item)
				have[item] = true
			}
		}
	}) {
		return false
	}
	a.showToast(fmt.Sprintf("已关联 %d 项资料", len(added)))
	return true
}

func (a *App) removeWorkLink(id, raw string) {
	cur, ok := a.data.TaskByID(id)
	if !ok {
		return
	}
	found := false
	for _, l := range cur.Links {
		if l == raw {
			found = true
			break
		}
	}
	if !found {
		return
	}
	a.editDetail(id, func(v *model.Task) {
		for i, l := range v.Links {
			if l == raw {
				v.Links = append(v.Links[:i], v.Links[i+1:]...)
				break
			}
		}
	})
}

func (a *App) chooseWorkFiles(id string) {
	if workFilePicker != nil {
		paths, err := workFilePicker(a)
		if err != nil {
			a.showToast("打开文件选择器失败：" + err.Error())
			return
		}
		if len(paths) > 0 {
			a.attachWorkPaths(id, paths)
		}
		return
	}
	if a.win == nil {
		a.showToast("当前窗口无法打开文件选择器")
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win, Title: "选择关联文件", ButtonLabel: "关联", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "所有文件", Extensions: []string{"*"}}},
		})
		a.win.Update(func() {
			if err != nil {
				a.showToast("打开文件选择器失败：" + err.Error())
				return
			}
			if len(paths) > 0 {
				a.attachWorkPaths(id, paths)
			}
		})
	}()
}

// normalizeWorkLink 只接受 http(s) 链接或本地路径；其余协议（file:、javascript: 等）一律拒绝。
func (a *App) normalizeWorkLink(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("请输入文件路径或 http(s) 链接")
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return "", errors.New("关联内容不能包含换行或控制字符")
	}
	if u, ok := safeWorkURL(value); ok {
		return u, nil
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") || strings.Contains(value, "://") {
		return "", errors.New("链接格式无效，仅支持 http(s) 链接")
	}
	if workScheme(value) != "" {
		return "", errors.New("仅支持 http(s) 链接或本地路径")
	}
	abs, err := filepath.Abs(filepath.Clean(value))
	if err != nil {
		return "", errors.New("无法解析本地路径：" + err.Error())
	}
	return abs, nil
}

// safeWorkURL 严格校验可打开的 http(s) 链接。
func safeWorkURL(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" || strings.ContainsAny(value, "\r\n\x00 \t") {
		return "", false
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Host == "" {
		return "", false
	}
	return value, true
}

// workScheme 返回非 Windows 盘符的 URL 协议名；普通路径返回空字符串。
func workScheme(raw string) string {
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if i == 0 {
			if !isASCIIAlpha(c) {
				return ""
			}
			continue
		}
		if c == ':' {
			scheme := raw[:i]
			if len(scheme) == 1 && len(raw) > i+1 && (raw[i+1] == '\\' || raw[i+1] == '/') {
				return "" // Windows 盘符路径，如 C:\dir 或 C:/dir
			}
			return strings.ToLower(scheme)
		}
		if !isASCIIAlpha(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return ""
		}
	}
	return ""
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func workLinkVisual(raw string) (*ui.SVG, string) {
	if _, ok := safeWorkURL(raw); ok {
		return workIconLink, "链接"
	}
	if workScheme(raw) != "" {
		return workIconLink, "已拦截的不安全链接"
	}
	if filepath.IsAbs(raw) {
		switch strings.ToLower(filepath.Ext(raw)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
			return workIconImage, "图片文件"
		default:
			return workIconClip, "本地文件"
		}
	}
	return workIconImage, "附加图片"
}

func workLinkDisplay(raw string) string {
	if _, ok := safeWorkURL(raw); ok {
		return raw
	}
	if workScheme(raw) != "" {
		return raw
	}
	base := filepath.Base(filepath.FromSlash(raw))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return raw
	}
	return base
}

// resolveWorkPath 把附加相对路径解析到 data.json 同目录内；绝对路径保持原样。
func (a *App) resolveWorkPath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || strings.ContainsRune(value, 0) {
		return "", errors.New("路径为空")
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value), nil
	}
	if workScheme(value) != "" {
		return "", errors.New("仅支持本地路径或 http(s) 链接")
	}
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, "\\") {
		return "", errors.New("无法打开不安全的关联路径")
	}
	if a.storePath == "" {
		return "", errors.New("尚未确定本地数据目录")
	}
	base, err := filepath.Abs(filepath.Dir(a.storePath))
	if err != nil {
		return "", err
	}
	abs := filepath.Clean(filepath.Join(base, filepath.FromSlash(value)))
	rel, err := filepath.Rel(base, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("无法打开超出数据目录的关联路径")
	}
	return abs, nil
}

// openWorkLink 对 http(s) 链接只交给浏览器；本地文件只在资源管理器中定位，绝不直接执行。
func (a *App) openWorkLink(raw string) {
	if u, ok := safeWorkURL(raw); ok {
		if a.ctx != nil {
			a.ctx.OpenURL(u)
			return
		}
		if err := mygo.Shell.OpenExternal(u); err != nil {
			a.showToast("无法打开链接：" + err.Error())
		}
		return
	}
	if workScheme(raw) != "" {
		a.showToast("仅支持打开 http(s) 链接，已阻止不安全链接")
		return
	}
	abs, err := a.resolveWorkPath(raw)
	if err != nil {
		a.showToast(err.Error())
		return
	}
	if _, err := os.Stat(abs); err != nil {
		a.showToast("关联资料不存在：" + filepath.Base(abs))
		return
	}
	if workRevealHook != nil {
		err = workRevealHook(abs)
	} else {
		err = revealInFileManager(abs)
	}
	if err != nil {
		a.showToast("无法定位关联资料：" + err.Error())
		return
	}
	a.showToast("已在资源管理器中定位")
}

func revealInFileManager(abs string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", "/select,", abs).Start()
	case "darwin":
		return exec.Command("open", "-R", abs).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(abs)).Start()
	}
}

func (a *App) copyWorkLink(raw string) {
	if u, ok := safeWorkURL(raw); ok {
		a.copyWorkText(u)
		a.showToast("已复制链接")
		return
	}
	if workScheme(raw) != "" {
		a.showToast("仅支持复制 http(s) 链接或本地路径")
		return
	}
	abs, err := a.resolveWorkPath(raw)
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.copyWorkText(abs)
	a.showToast("已复制路径")
}

func (a *App) copyWorkText(text string) {
	if a.ctx != nil {
		a.ctx.WriteClipboard(text)
		return
	}
	ui.Current().WriteClipboard(text)
}

func (a *App) readWorkClipboard() transfer.Data {
	if a.ctx != nil {
		return a.ctx.Clipboard().Data()
	}
	if d, err := mygo.Clipboard.Read(); err == nil {
		return d
	}
	return transfer.Data{}
}

// pasteWorkScreenshot 从 MyGo 剪贴板读取截图，保存到 data.json 同目录的 work-assets/<任务>/ 下并记录相对路径。
func (a *App) pasteWorkScreenshot(id string) {
	if a.readOnly {
		a.showToast("只读临时模式，无法附加截图")
		return
	}
	if a.storePath == "" {
		a.showToast("尚未确定本地数据目录，无法附加截图")
		return
	}
	if _, ok := a.data.TaskByID(id); !ok {
		return
	}
	data := a.readWorkClipboard()
	formats := data.Formats()
	preferred := []transfer.Format{transfer.PNG, transfer.Format("image/jpeg"), transfer.Format("image/gif"), transfer.Format("image/webp"), transfer.Format("image/bmp")}
	seen := map[transfer.Format]bool{}
	check := func(format transfer.Format) bool {
		if seen[format] {
			return false
		}
		seen[format] = true
		raw, err := data.Read(format)
		if err != nil || len(raw) == 0 {
			return false
		}
		if len(raw) > workMaxImageBytes {
			a.showToast("截图文件过大，无法附加")
			return true
		}
		ext, ok := detectWorkImage(raw)
		if !ok {
			return false
		}
		rel, saved, created, err := a.saveWorkImage(id, "screenshot-"+a.now().Format("20060102-150405"), ext, raw)
		if err != nil {
			a.showToast("保存截图失败：" + err.Error())
			return true
		}
		if !a.appendWorkLinks(id, []string{rel}) {
			if created {
				_ = os.Remove(saved)
			}
			return true
		}
		a.showToast("已附加截图")
		return true
	}
	for _, f := range preferred {
		if check(f) {
			return
		}
	}
	for _, f := range formats {
		if strings.HasPrefix(string(f), "image/") {
			if check(f) {
				return
			}
		}
	}
	a.showToast("剪贴板里没有可粘贴的截图")
}

// detectWorkImage 只把常见栅格图片当作可附加图片；SVG 等文本型图片不在此列。
func detectWorkImage(raw []byte) (string, bool) {
	switch http.DetectContentType(raw) {
	case "image/png":
		return ".png", true
	case "image/jpeg":
		return ".jpg", true
	case "image/gif":
		return ".gif", true
	case "image/webp":
		return ".webp", true
	case "image/bmp":
		return ".bmp", true
	default:
		return "", false
	}
}

// saveWorkImage 将图片写入 work-assets/<安全任务ID>/<名称>，返回持久化相对路径、绝对路径以及是否新建。
func (a *App) saveWorkImage(id, base, ext string, data []byte) (rel, abs string, created bool, err error) {
	if a.readOnly {
		return "", "", false, errors.New("只读临时模式无法附加图片")
	}
	if a.storePath == "" {
		return "", "", false, errors.New("尚未确定本地数据目录")
	}
	dirID := safeWorkFileID(id)
	dir := filepath.Join(filepath.Dir(a.storePath), workAssetsDir, dirID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", false, err
	}
	name := sanitizeWorkName(base)
	if name == "" {
		name = "image"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	abs, created, err = writeUniqueWorkFile(dir, name, ext, data)
	if err != nil {
		return "", "", false, err
	}
	rel = workAssetsDir + "/" + dirID + "/" + filepath.Base(abs)
	return rel, abs, created, nil
}

func writeUniqueWorkFile(dir, base, ext string, data []byte) (string, bool, error) {
	for n := 1; n <= 10000; n++ {
		name := base + ext
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", base, n, ext)
		}
		target := filepath.Join(dir, name)
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			if existing, readErr := os.ReadFile(target); readErr == nil && bytes.Equal(existing, data) {
				return target, false, nil
			}
			continue
		}
		if err != nil {
			return "", false, err
		}
		_, writeErr := f.Write(data)
		closeErr := f.Close()
		if writeErr != nil {
			_ = os.Remove(target)
			return "", false, writeErr
		}
		if closeErr != nil {
			_ = os.Remove(target)
			return "", false, closeErr
		}
		return target, true, nil
	}
	return "", false, errors.New("同名图片文件过多")
}

func (a *App) workRelIfAsset(abs string) (string, bool) {
	if a.storePath == "" {
		return "", false
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(a.storePath), workAssetsDir))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return workAssetsDir + "/" + filepath.ToSlash(rel), true
}

func safeWorkFileID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return "task"
	}
	if runes := []rune(out); len(runes) > 48 {
		out = string(runes[:48])
	}
	return out
}

func sanitizeWorkName(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == ' ' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), " .")
	if runes := []rune(out); len(runes) > 48 {
		out = strings.Trim(string(runes[:48]), " .")
	}
	return out
}

package desktop

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/assets/icons"
	"kogyokufolio/internal/model"
)

type colors struct{ paper, surface, ink, muted, accent, soft, success, border s.Color }

func floatingColors(dark, glass bool) colors {
	if dark {
		bg := s.Hex("#222229")
		if glass {
			bg = s.RGBA(30, 29, 36, .82)
		}
		return colors{bg, s.Hex("#32323d"), s.Hex("#f3f3f6"), s.Hex("#a1a1ad"), s.Hex("#f27b8e"), s.Hex("#3b242d"), s.Hex("#4cc38a"), s.RGBA(255, 255, 255, .12)}
	}
	bg := s.Hex("#fafbff")
	if glass {
		bg = s.RGBA(250, 251, 255, .8)
	}
	return colors{bg, s.Hex("#ececf1"), s.Hex("#1d1d1f"), s.Hex("#595960"), s.Hex("#bd354b"), s.Hex("#fbeaf0"), s.Hex("#1d8a56"), s.RGBA(48, 40, 50, .10)}
}

var enter = &ui.Transition{Animation: ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, Opacity: true, Pose: true}

var dockPress = &ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: .08}}, Pose: true}

// drawerPin 是浮窗抽屉里的置顶图钉，与主界面顶栏 / 任务卡保持同一线性风格。
var drawerPin = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3.5h6"/><path d="M10 3.5l-.7 6.2L6 13.2v1.3h12v-1.3l-3.3-3.5L14 3.5"/><path d="M12 14.5V21"/></svg>`))

func smallButton(label string, fg, bg s.Color, fn func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(s.Padding(0, 10), s.Height(27), s.Radius(9), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Opacity(.8)), ui.Animate(dockPress), s.Pressed(s.Scale(.96))).OnClick(fn).Children(func() {
		ui.Text(label).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(fg), s.FontWeight(s.Medium))
	})
}

func (c *Controller) drawerPage(data *model.Data, now time.Time) ([]model.Task, int, int) {
	if c.done {
		tasks := data.FilterTasks(model.Filter{View: model.ViewDone}, now)
		for _, check := range c.checks {
			if !check.reopen {
				continue
			}
			i := slices.IndexFunc(tasks, func(t model.Task) bool { return model.DoneLess(check.task, t) })
			if i < 0 {
				i = len(tasks)
			}
			tasks = slices.Insert(tasks, i, check.task)
		}
		return pageOf(tasks, c.page)
	}
	tasks := data.FilterTasks(model.Filter{View: model.ViewTodo}, now)
	for _, check := range c.checks {
		if check.reopen {
			continue
		}
		i := slices.IndexFunc(tasks, func(t model.Task) bool { return model.TodoLess(check.task, t) })
		if i < 0 {
			i = len(tasks)
		}
		tasks = slices.Insert(tasks, i, check.task)
	}
	return pageOf(tasks, c.page)
}

func (c *Controller) changePage(page int) {
	c.dockOptions.closePopovers()
	c.page = page
	c.clearChecks()
	c.clearDeleteConfirm()
	c.refreshDrawer()
}

func (c *Controller) drawerContent() {
	ui.Dynamic(func() {
		c.revision.Get()
		data := c.host.Snapshot()
		p := floatingColors(data.Settings.Theme == model.ThemeDark, false)
		now := time.Now()
		counts := data.Counts(now)
		tasks, page, pages := c.drawerPage(data, now)
		c.page = page
		nextPinned := ""
		if !c.done && len(c.checks) == 0 {
			nextPinned = nextPinnedAfterPage(data, now, page, len(tasks))
		}
		ui.Column().Style(s.Width(drawerWidth), s.Height(c.targetHeight()), s.NoShrink(true), s.Padding(6, 12, 10)).
			OnScroll(func(ev ui.ScrollEvent) bool { return c.scrollPage(ev, pages) }).
			OnDragMove[drawerPinDragValue](func(v drawerPinDragValue, at ui.Point) { c.pinDragMove(v.id, at.Y, tasks, nextPinned) }).
			OnDrop[drawerPinDragValue](func(v drawerPinDragValue, at ui.Point) { c.pinDrop(v.id, at.Y, tasks, nextPinned) }).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Gap(7), s.Cursor(s.CursorMove)).OnPointer(c.drag).Children(func() {
						ui.Image(icons.Bitmap(data.Settings.AppIcon)).Style(s.Width(24), s.Height(24), s.NoShrink(true))
						ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(p.ink))
					})
					ui.Row().Style(s.Background(p.surface), s.Padding(3), s.Radius(99)).Children(func() {
						for i, label := range []string{fmt.Sprintf("待办 %d", counts.Todo), fmt.Sprintf("已完成 %d", counts.Done)} {
							selected := (i == 1) == c.done
							ui.ButtonBase().Label(label).Style(s.Height(25), s.Padding(0, 11), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), ui.Animate(dockPress), s.Pressed(s.Scale(.96))).OnClick(func() {
								if !selected {
									c.done = i == 1
									c.typing = false
									c.changePage(1)
								}
							}).Children(func() {
								fg := p.muted
								if selected {
									fg = p.accent
									ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Right(0), s.Radius(99), s.Background(p.paper), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}, Match: "dock-tab"}))
								}
								ui.Text(label).Style(s.FontSize(11.5), s.TextColor(fg), s.FontWeight(s.Semibold))
							})
						}
					})
				})
				if len(tasks) == 0 {
					if c.done {
						ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text("还没有已完成的需求").Style(s.TextColor(p.muted), s.FontSize(12)) })
					} else if counts.Todo == 0 && counts.Done > 0 {
						// 全部完成时用 05 小玉图标和一句轻松的空态代替「暂无待办」。
						ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Image(icons.Bitmap(model.IconMascot)).Style(s.Width(28), s.Height(28), s.NoShrink(true))
							ui.Text("辛苦啦").Style(s.TextColor(p.ink), s.FontSize(12.5), s.FontWeight(s.Medium))
						})
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text("暂无待办").Style(s.TextColor(p.muted), s.FontSize(12)) })
					}
				}
				for _, t := range tasks {
					c.drawerTask(p, data, t)
				}
				if pages > 1 {
					// 末页不足五条时，翻页和速记仍留在原位。
					ui.Box().Style(s.Height((pageSize - len(tasks)) * 46))
					ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Gap(9)).Children(func() {
						smallButton("‹", p.muted, s.Transparent, func() {
							if page > 1 {
								c.changePage(page - 1)
							}
						})
						ui.Text(fmt.Sprintf("%d / %d", page, pages)).Style(s.FontSize(11.5), s.TextColor(p.muted))
						smallButton("›", p.muted, s.Transparent, func() {
							if page < pages {
								c.changePage(page + 1)
							}
						})
					})
				}
				if !c.done {
					// 速记输入框始终保留在树里；撤销条作为同高覆盖层出现，不卸载输入框也不抢焦点。
					ui.Box().Style(s.Width(s.Fill), s.Height(42), s.Position(s.Relative), ui.Animate(&ui.Transition{Animation: dockResize, Match: "drawer-quick-entry"})).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
							input := ui.TextInput(c.draft).Placeholder("＋ 速记一条需求，回车保存…").OnSubmit(c.add)
							input.Style(s.Width(s.Fill), s.Height(33), s.Padding(0, 36, 0, 10), s.FontSize(12), s.TextColor(p.ink), s.Background(p.surface), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Focused(s.BorderColor(p.accent)), s.Radius(10))
							input.OnFocus(func(in bool) {
								c.typing = in
								if in {
									c.cancelDelay()
									c.focusInput()
								} else {
									c.hover(c.inside())
								}
							})
						})
						c.dockOptionsButton(p, data)
						ui.Dynamic(func() {
							msg := c.undoMessage()
							if msg == "" {
								return
							}
							ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).Children(func() { c.drawerUndoBar(p, msg) })
						})
					})
					if c.showDockOptions() {
						ui.Box().Style(s.Width(s.Fill), s.Height(dockOptionsHeight), s.Align(s.Center), ui.Animate(enter), s.Enter(s.Opacity(0), s.Translate(0, -4))).Children(func() {
							c.dockOptions.options(data, quickColors(data.Settings.Theme == model.ThemeDark), true)
						})
					}
				} else {
					// 已完成视图没有速记框，但有可撤销操作时在底部让出同样的 42px。
					ui.Dynamic(func() {
						msg := c.undoMessage()
						if msg == "" {
							return
						}
						ui.Box().Style(s.Width(s.Fill), s.Height(42)).Children(func() { c.drawerUndoBar(p, msg) })
					})
				}
			})
	})
}

func (c *Controller) drawerTask(p colors, d *model.Data, t model.Task) {
	hover := ui.NewSignal(false)
	check := c.checks[t.ID]
	row := ui.Row().Key(t.ID).Style(s.Width(s.Fill), s.Height(drawerRowStep), s.Position(s.Relative), s.Align(s.Center), s.Gap(9), s.Radius(10), s.Padding(0, 6),
		ui.Animate(&ui.Transition{Animation: dockResize, Match: "drawer-row-" + t.ID, Pose: true, Opacity: check == nil, Colors: true}))
	if check != nil {
		row.IgnoreInput(true).AccessHidden(true).Style(s.Opacity(check.opacity.Get))
		if check.slide != nil {
			row.Style(s.Translate(check.slide.Get(), 0))
		}
	} else {
		row.Style(s.Hover(s.Background(p.surface)), s.Enter(s.Opacity(0), s.Translate(0, 4))).OnHover(hover.Set)
		if t.Pinned && !t.IsDone() {
			// 只有置顶待办可以把整行拖到其他置顶行之前；轻点标题、图钉等按钮仍按原动作处理。
			row.DragFrom(func() any { return drawerPinDragValue{id: t.ID} }).
				DragStartDistance(pinDragStart).
				DragLook(s.Opacity(.96), s.Background(p.paper), s.Radius(10), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 12, Color: s.RGBA(20, 16, 24, .18)})).
				OnDragging(func(on bool) {
					if on {
						c.pinDragStart()
					} else {
						c.pinDragEnd()
					}
				})
		}
	}
	row.Children(func() {
		color, label := p.muted, "完成 "+t.Title
		detail := d.ProjectName(t.ProjectID) + " · " + t.Type.Label()
		if !t.IsDone() && (t.Stage == model.StageDoing || t.Stage == model.StageVerify) {
			detail += " · " + t.Stage.Label()
		}
		if t.IsDone() {
			color, label = p.success, "撤回 "+t.Title
			detail += " · 完成于 " + time.UnixMilli(*t.CompletedAt).Format("01/02 15:04")
		} else if at, ok := t.DueTime(); ok {
			detail += " · " + at.Format("01/02 15:04")
			if t.IsUrgent(time.Now()) {
				color = p.accent
			}
		}
		if check != nil {
			check.circle(p)
		} else {
			ui.ButtonBase().Label(label).Style(s.Width(18), s.Height(18), s.Padding(0), s.Radius(9), s.BorderWidth(1.3), s.BorderColor(color), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), ui.Animate(dockPress), s.Hover(s.BorderColor(p.accent)), s.Pressed(s.Scale(.88))).OnClick(func() {
				if t.IsDone() {
					c.reopenTask(t)
				} else {
					c.checkTask(t)
				}
			}).Children(func() {
				if t.IsDone() {
					ui.Text("✓").Style(s.FontSize(12), s.TextColor(color))
				}
			})
		}
		editing := ui.NewMemo(func() bool { e := c.titleEdit.Get(); return e != nil && e.id == t.ID })
		confirming := ui.NewMemo(func() bool { e := c.deleteConfirm.Get(); return e != nil && e.id == t.ID })
		ui.Dynamic(func() {
			if editing.Get() {
				edit := c.titleEdit.Peek()
				c.drawerTitleEditor(edit, p, detail, color)
				return
			}
			if confirming.Get() {
				c.drawerDeletePrompt(c.deleteConfirm.Peek(), p, t)
				return
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				label := ui.ButtonBase().KeepFocus().Label("编辑标题 "+t.Title).Style(s.Width(s.Fill), s.Justify(s.Start), s.Cursor(s.CursorText)).OnClick(func() { c.startTitleEdit(t) })
				label.Children(func() {
					ui.Text(t.Title).Style(s.Width(s.Fill), s.FontSize(12.5), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.ink), s.Hover(s.TextColor(p.accent)))
				})
				label.Tooltip("单击编辑标题")
				subtitle := detail
				if draft := c.titleDrafts[t.ID]; draft != nil && draft.original == t.Title {
					subtitle = "有未保存的修改 · " + detail
				}
				ui.Text(subtitle).Style(s.Width(s.Fill), s.FontSize(10.5), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(color))
			})
			if t.IsDone() {
				c.drawerDeleteButton(p, t)
				return
			}
			ui.Dynamic(func() {
				if hover.Get() {
					smallButton(fmt.Sprintf("+%dm", d.Settings.SnoozeMinutes), p.accent, p.soft, func() { c.act(t.ID, snooze) }).Style(ui.Animate(enter), s.Enter(s.Opacity(0), s.Translate(4, 0)), s.Pressed(s.Scale(.95)))
				}
			})
			// 删除图标位于图钉左侧，图钉保持最右位置不被挪动。
			c.drawerDeleteButton(p, t)
			// 浮窗抽屉内也能直接置顶 / 取消置顶；置顶任务始终排在抽屉列表最前。
			pinLabel, fg, bg := "置顶 "+t.Title, p.muted, s.Transparent
			if t.Pinned {
				pinLabel, fg, bg = "取消置顶 "+t.Title, p.accent, p.soft
			}
			pop := c.pinPop(t.ID)
			pin := ui.ButtonBase().Label(pinLabel).Style(
				s.Width(22), s.Height(22), s.Padding(0), s.Radius(7), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Background(bg), s.Hover(s.Background(p.soft)), ui.Animate(dockPress), s.Pressed(s.Scale(.9)),
			).Children(func() {
				ui.Icon(drawerPin).Style(s.Width(12), s.Height(12), s.TextColor(fg))
			})
			if pop != nil {
				pin.Style(s.Dynamic(func() s.Attr { return s.Scale(1 + .22*pop.Get()) }))
			}
			pin.OnClick(func() { c.togglePin(t.ID) })
		})
		if t.Pinned && t.ID != "" {
			ui.Dynamic(func() {
				if c.pinDrag == nil || !c.pinDrag.active.Get() {
					return
				}
				before := c.pinDrag.before.Get()
				switch {
				case before == t.ID:
					ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(6), s.Right(6), s.Top(0), s.Height(2), s.Radius(1), s.Background(p.accent))
				case before == "" && c.pinDrag.tail.Get() == t.ID:
					ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(6), s.Right(6), s.Bottom(0), s.Height(2), s.Radius(1), s.Background(p.accent))
				}
			})
		}
	})
}

func (c *Controller) reminder() {
	glass := ui.Current().Vibrancy()
	ui.Dynamic(func() {
		c.reminderRevision.Get()
		data := c.host.Snapshot()
		task, ok := data.TaskByID(c.active)
		if !ok || task.DueAt == nil {
			return
		}
		t := task.Clone()
		p := floatingColors(data.Settings.Theme == model.ThemeDark, glass.Get())
		ui.Row().Key(t.ID).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(18), s.Padding(14, 12), s.Gap(12), ui.Animate(enter), s.Enter(s.Opacity(0), s.Translate(0, 10))).Children(func() {
			ui.Box().Style(s.Width(4), s.Height(s.Fill)).Draw(func(g *ui.Painter, r ui.Rect) {
				g.FillGradient(r, ui.LinearGradient{From: s.Hex("#bd354b"), To: s.Hex("#f27b8e"), Angle: 90}, 2)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(7)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(title+" · 需求到点提醒").Style(s.FontSize(12), s.TextColor(p.accent), s.FontWeight(s.Semibold), s.Grow(1))
					ui.Text(time.UnixMilli(*t.DueAt).Format("01/02 15:04")).Style(s.FontSize(11), s.TextColor(p.muted))
				})
				ui.Text(t.Title).Style(s.Width(s.Fill), s.MaxLines(2), s.Ellipsis("…"), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(p.ink))
				ui.Text(data.ProjectName(t.ProjectID)+"  ·  "+t.Type.Label()).Style(s.SingleLine(true), s.TextColor(p.muted), s.FontSize(11.5))
				ui.Box().Style(s.Grow(1))
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Justify(s.SpaceBetween)).Children(func() {
					smallButton("已完成", s.Hex("#ffffff"), s.Hex("#ae2e43"), func() { c.act(t.ID, complete) })
					smallButton(fmt.Sprintf("%d 分钟后再提醒", data.Settings.SnoozeMinutes), p.accent, p.soft, func() { c.act(t.ID, snooze) })
					smallButton("知道了", p.muted, p.surface, func() { c.act(t.ID, dismiss) })
				})
			})
		})
	})
}

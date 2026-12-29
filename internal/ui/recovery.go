package ui

import (
	"fmt"
	"reflect"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// 仅保留受影响的任务。撤销不能回滚之后的速记、设置或其它任务的提醒。
type taskUndo struct {
	before, after map[string]model.Task
	removed       int
	message       string
}

func prepareUndo(old, next *model.Data, now time.Time) *taskUndo {
	byID := make(map[string]*model.Task, len(next.Tasks))
	for i := range next.Tasks {
		t := &next.Tasks[i]
		byID[t.ID] = t
		if !t.Pinned {
			t.PinOrder = 0
		}
	}
	u := &taskUndo{before: map[string]model.Task{}, after: map[string]model.Task{}}
	for _, prev := range old.Tasks {
		cur := byID[prev.ID]
		if cur == nil {
			next.Trash = append(next.Trash, model.DeletedTask{Task: prev.Clone(), DeletedAt: now.UnixMilli()})
			u.removed++
			u.message = "已移至最近删除"
		} else {
			switch {
			case prev.Status != cur.Status:
				u.message = "已完成"
				if !cur.IsDone() {
					u.message = "已撤回"
				}
			case prev.ProjectID != cur.ProjectID:
				u.message = "已更改项目"
			case prev.Version != cur.Version:
				u.message = "已调整版本"
			case prev.Stage != cur.Stage:
				u.message = "已调整阶段"
			case !reflect.DeepEqual(prev.DueAt, cur.DueAt):
				u.message = "已更改提醒"
			case prev.Pinned != cur.Pinned || prev.PinOrder != cur.PinOrder:
				u.message = "已调整置顶"
			default:
				continue
			}
			u.after[prev.ID] = cur.Clone()
		}
		u.before[prev.ID] = prev.Clone()
	}
	if len(u.before) == 0 {
		return nil
	}
	u.message = fmt.Sprintf("%s · %d 条", u.message, len(u.before))
	return u
}

func (a *App) setUndo(u *taskUndo) {
	if a.undoCancel != nil {
		a.undoCancel()
		a.undoCancel = nil
	}
	a.undo = u
	a.undoOpen.Set(u != nil)
	if u == nil {
		return
	}
	a.undoUntil = a.now().Add(5 * time.Second)
	if a.ctx != nil {
		a.undoCancel = a.ctx.After(5*time.Second, func() {
			a.undoCancel = nil
			a.undoOpen.Set(false)
			if a.onSaved != nil {
				a.onSaved()
			}
		})
	}
}

func (a *App) UndoMessage() string {
	if a.undo == nil || !a.undoOpen.Peek() || !a.now().Before(a.undoUntil) {
		return ""
	}
	return a.undo.message
}

func (a *App) UndoLast() bool {
	if a.undo == nil {
		return false
	}
	d := a.data.Clone()
	for id, old := range a.undo.before {
		expected, exists := a.undo.after[id]
		if !exists {
			if !d.RestoreTask(id, a.now()) {
				a.showToast("任务已恢复或已过期")
				return false
			}
			continue
		}
		cur, found := d.TaskByID(id)
		if !found || !reflect.DeepEqual(*cur, expected) {
			a.showToast("任务已变更，已保留最新内容")
			return false
		}
		*cur = old.Clone()
	}
	if !a.commitData(d, false) {
		return false
	}
	a.clearSelection()
	a.invalidate()
	a.showToast("已撤销操作")
	return true
}

func (a *App) undoBanner() {
	ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(sidebarW), s.Right(0), s.Bottom(68), s.ZIndex(48), s.Align(s.Center)).Children(func() {
		ui.Dynamic(func() {
			a.rev.Get()
			if !a.undoOpen.Get() || a.undo == nil || a.settingsOpen || a.detailOpen.Get() || len(a.selected) > 0 {
				return
			}
			p := a.pal
			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(5, 6, 5, 14), s.Background(p.paper), s.Radius(20), s.Shadow(p.popShadow), s.BorderWidth(1), s.BorderColor(p.line), ui.Animate(motionToast), s.Enter(s.Translate(0, 5), s.Opacity(0)), s.Exit(s.Opacity(0))).Children(func() {
				ui.Text(a.undo.message).Style(s.FontSize(12), s.TextColor(p.ink))
				a.softPillButton("撤销", nil, p.accentSoft, p.accent, p.hover, p.accent, func() { a.UndoLast() }).Tooltip("撤销最近一次操作 · Ctrl+Z")
			})
		})
	})
}

func (a *App) beforeChange(reason string) bool {
	if a.readOnly || a.store == nil {
		a.showToast("只读模式下无法修改数据")
		return false
	}
	if err := a.store.SnapshotBefore(reason, a.data); err != nil {
		a.showToast("备份失败，未修改数据：" + err.Error())
		return false
	}
	return true
}
func (a *App) CommitImport(next *model.Data) bool {
	return a.beforeChange("import") && a.commitData(next, false)
}

func (a *App) restoreSnapshot(d *model.Data) bool {
	if d == nil || d.Validate() != nil {
		a.showToast("备份数据无效")
		return false
	}
	next := d.Clone()
	next.Settings.AutoStart = a.data.Settings.AutoStart
	if !a.commitData(next, false) {
		return false
	}
	a.composerProject = next.Projects[0].ID
	a.clearSelection()
	a.closePopovers()
	a.versionProject = ""
	a.versionFilter = ""
	a.page = 1
	a.searchSig.Set("")
	a.query = ""
	a.typeFilter = model.TypeAll
	a.collapsed = [model.TodoGroupCount]bool{}
	a.invalidate()
	return true
}

func (a *App) trashDialog() {
	ui.DialogBase(a.trashOpen, func(back, panel ui.Element) {
		p := a.pal
		back.Style(s.Background(s.RGBA(18, 15, 25, .23)))
		panel.Label("最近删除").Style(s.Width(484), s.Height(360), s.MaxHeight(s.Percent(88)), s.Padding(20), s.Gap(12), s.Radius(18), s.Background(p.paper), s.Shadow(p.popShadow), ui.Animate(detailPanelMotion), s.Enter(s.Opacity(0), s.Translate(0, 8))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("最近删除").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(p.ink))
				a.softPillButton("关闭", nil, p.surface, p.muted, p.hover, p.ink, func() { a.trashOpen.Set(false) })
			})
			ui.Text("保留 30 天 · 恢复时保留原项目、备注与提醒时间").Style(s.FontSize(12), s.TextColor(p.muted))
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					cut := a.now().AddDate(0, 0, -30).UnixMilli()
					count := 0
					for i := len(a.data.Trash) - 1; i >= 0; i-- {
						entry := a.data.Trash[i]
						if entry.DeletedAt <= cut {
							continue
						}
						count++
						task := entry.Task
						ui.Row().Style(s.Width(s.Fill), s.Padding(9, 4), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.lineSubtle)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(task.Title).Style(s.FontSize(13), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…")).Tooltip(task.Title)
								ui.Text(a.projectName(task.ProjectID)+"  ·  "+time.UnixMilli(entry.DeletedAt).Format("01-02 15:04")+" 删除").Style(s.FontSize(11), s.TextColor(p.muted))
							})
							a.softPillButton("恢复", nil, p.accentSoft, p.accent, p.hover, p.accent, func() {
								d := a.data.Clone()
								if d.RestoreTask(task.ID, a.now()) && a.commitData(d, false) {
									a.showToast("已恢复需求")
								} else {
									a.showToast("恢复失败，请检查数据文件")
								}
							}).Label("恢复：" + task.Title)
						})
					}
					if count == 0 {
						ui.Text("近 30 天没有删除的需求").Style(s.Margin(36, 0), s.FontSize(13), s.TextColor(p.muted))
					}
				})
			})
		})
	})
}

package desktop

import (
	"slices"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// drawerDeleteConfirm 是抽屉行内的删除二次确认：同一时间只保留一行，
// 切换页签、翻页、收起或目标任务离开当前列表时清除。
type drawerDeleteConfirm struct {
	id      string
	problem *ui.Signal[string]
}

func (c *Controller) clearDeleteConfirm() {
	if c.deleteConfirm != nil && c.deleteConfirm.Peek() != nil {
		c.deleteConfirm.Set(nil)
	}
}

// 动态列表重建会直接卸载消失的行，这里在数据变化后同步清理确认状态。
func (c *Controller) syncDeleteConfirm() {
	if c.deleteConfirm == nil {
		return
	}
	e := c.deleteConfirm.Peek()
	if e == nil {
		return
	}
	d := c.host.Snapshot()
	if _, ok := d.TaskByID(e.id); !ok || c.checks[e.id] != nil {
		c.clearDeleteConfirm()
		return
	}
	tasks, _, _ := c.drawerPage(d, time.Now())
	if !slices.ContainsFunc(tasks, func(t model.Task) bool { return t.ID == e.id }) {
		c.clearDeleteConfirm()
	}
}

func (c *Controller) startDeleteConfirm(t model.Task) {
	if c.deleteConfirm == nil {
		return
	}
	if e := c.deleteConfirm.Peek(); e != nil && e.id == t.ID {
		return
	}
	c.cancelDelay()
	c.deleteConfirm.Set(&drawerDeleteConfirm{id: t.ID, problem: ui.NewSignal("")})
}

// confirmDelete 在副本上删除，只有主程序原子写入成功才算完成；失败时保留
// 原数据和当前确认行，并在行内显示可见提示。
func (c *Controller) confirmDelete(e *drawerDeleteConfirm) {
	if c.deleteConfirm == nil || c.deleteConfirm.Peek() != e {
		return
	}
	d := c.host.Snapshot().Clone()
	if !d.DeleteTask(e.id) {
		e.problem.Set("任务已不存在")
		return
	}
	if !c.host.Commit(d) {
		e.problem.Set("删除失败，请重试")
		return
	}
	// 未通知 Changed 的宿主也要更新最后一页与编辑草稿。
	if c.deleteConfirm.Peek() == e {
		c.refreshDrawer()
	}
}

// drawerDeleteButton 是行右侧常显的低调删除入口。它排在图钉左侧，图钉仍
// 保持最右位置；悬停行时出现的推迟按钮只挤占标题宽度，不会挪动两者。
func (c *Controller) drawerDeleteButton(p colors, t model.Task) {
	trash := ui.ButtonBase().KeepFocus().Label("删除 "+t.Title).Style(
		s.Width(22), s.Height(22), s.Padding(0), s.Radius(7), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(s.Transparent), s.Hover(s.Background(p.soft)),
		ui.Animate(dockPress), s.Pressed(s.Scale(.9)),
	).OnClick(func() { c.startDeleteConfirm(t) })
	trash.Tooltip("删除需求")
	trash.Children(func() {
		ui.Icon(icon.Must("trash-2")).Style(s.Width(13), s.Height(13), s.TextColor(p.muted), s.Hover(s.TextColor(p.accent)))
	})
}

// drawerDeletePrompt 在 46px 行高内替换标题与操作区：左侧勾选不变，右侧
// 「取消」放在原删除图标的位置，连续双击不会落到左边的「确认删除」。
// 按钮保持键盘焦点且不请求窗口前台，避免打断速记或标题编辑。
func (c *Controller) drawerDeletePrompt(e *drawerDeleteConfirm, p colors, t model.Task) {
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(t.Title).Style(s.Width(s.Fill), s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.ink)).TooltipTruncated()
			ui.Dynamic(func() {
				msg := "删除后 30 天内可恢复"
				if problem := e.problem.Get(); problem != "" {
					msg = problem
				}
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(10.5), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.accent))
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
			confirm := ui.ButtonBase().KeepFocus().Label("确认删除").Style(
				s.Height(26), s.Padding(0, 9), s.Radius(8), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Background(p.accent), s.Hover(s.Opacity(.86)),
				ui.Animate(dockPress), s.Pressed(s.Scale(.94)),
			).OnClick(func() { c.confirmDelete(e) })
			confirm.Children(func() {
				ui.Text("确认删除").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(p.paper), s.SingleLine(true))
			})
			cancel := ui.ButtonBase().KeepFocus().Label("取消").Style(
				s.Width(56), s.Height(26), s.Padding(0), s.Radius(8), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Background(p.surface), s.Hover(s.Background(p.soft)),
				ui.Animate(dockPress), s.Pressed(s.Scale(.94)),
			).OnClick(func() { c.clearDeleteConfirm() })
			cancel.Children(func() {
				ui.Text("取消").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(p.muted), s.SingleLine(true))
			})
		})
	})
}

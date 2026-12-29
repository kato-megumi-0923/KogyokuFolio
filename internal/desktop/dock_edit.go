package desktop

import (
	"slices"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

type drawerTitleEdit struct {
	id, original  string
	text, problem *ui.Signal[string]
}

// 动态列表重建会直接卸载消失的行，不会触发它的 OnFocusLeave。
func (c *Controller) syncTitleEdit() {
	if c.titleEdit == nil {
		return
	}
	d := c.host.Snapshot()
	for id, draft := range c.titleDrafts {
		if t, ok := d.TaskByID(id); !ok || t.Title != draft.original {
			delete(c.titleDrafts, id)
		}
	}
	if e := c.titleEdit.Peek(); e != nil {
		t, ok := d.TaskByID(e.id)
		if !ok || t.Title != e.original {
			c.endTitleEdit(e, false)
			return
		}
		tasks, _, _ := c.drawerPage(d, time.Now())
		if c.checks[e.id] != nil || !slices.ContainsFunc(tasks, func(t model.Task) bool { return t.ID == e.id }) {
			c.endTitleEdit(e, true)
		}
	}
}

func (c *Controller) startTitleEdit(t model.Task) {
	// 标题按钮按下时保留焦点，松手确认点击后再切换，避免 Windows 在按下与松手之间激活别的窗口。
	if prev := c.titleEdit.Peek(); prev != nil {
		c.endTitleEdit(prev, true)
	}
	e := c.titleDrafts[t.ID]
	if e == nil || e.original != t.Title {
		e = &drawerTitleEdit{t.ID, t.Title, ui.NewSignal(t.Title), ui.NewSignal("")}
	}
	c.cancelDelay()
	c.focusInput()
	c.titleEdit.Set(e)
}

// 切换窗口、翻页或点击其他任务时暂存草稿。只有显式保存才写入数据。
func (c *Controller) endTitleEdit(e *drawerTitleEdit, keepDraft bool) {
	if c.titleEdit.Peek() != e {
		return
	}
	if keepDraft && e.text.Peek() != e.original {
		if c.titleDrafts == nil {
			c.titleDrafts = make(map[string]*drawerTitleEdit)
		}
		c.titleDrafts[e.id] = e
	} else {
		delete(c.titleDrafts, e.id)
	}
	c.titleEdit.Set(nil)
	c.typing = false
	// 点其他控件时，失焦发生在鼠标按下时。此时切走前台会吞掉松手事件，
	// 和速记失焦一样留到抽屉收起再归还；显式保存或取消则立即归还。
	if !keepDraft {
		c.releaseInput()
	}
	if c.drawer != nil {
		c.hover(c.inside())
	}
}

func (c *Controller) saveTitle(e *drawerTitleEdit) {
	if c.titleEdit.Peek() != e {
		return
	}
	text := strings.TrimSpace(e.text.Peek())
	if text == "" {
		e.problem.Set("标题不能为空")
		return
	}
	if text != e.original {
		// 提交时重新按 ID 取最新快照，保留编辑期间发生的推迟、置顶和归档。
		d := c.host.Snapshot().Clone()
		t, ok := d.TaskByID(e.id)
		if !ok || t.Title != e.original {
			e.problem.Set("任务已变更，请重新打开")
			return
		}
		t.Title = text
		if !c.host.Commit(d) {
			e.problem.Set("保存失败，请重试")
			return
		}
		c.bump()
	}
	c.endTitleEdit(e, false)
}

func (c *Controller) drawerTitleEditor(e *drawerTitleEdit, p colors, detail string, color s.Color) {
	save := func() { c.saveTitle(e) }
	cancel := func() { c.endTitleEdit(e, false) }
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4)).OnFocusLeave(func() {
		c.endTitleEdit(e, true)
	}).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			input := ui.TextInput(e.text).Placeholder("需求标题").OnSubmit(save).OnChange(func() { e.problem.Set("") })
			input.Label("编辑需求标题").Style(s.Width(s.Fill), s.Height(25), s.MinHeight(0), s.Padding(0, 6), s.FontSize(12.5), s.TextColor(p.ink), s.Background(p.paper), s.Radius(7), s.Focused(s.BorderColor(p.accent)))
			input.OnFocus(func(in bool) {
				if in {
					c.typing = true
					c.cancelDelay()
				}
			}).AutoFocus()
			ui.Dynamic(func() {
				msg, fg := detail, color
				if problem := e.problem.Get(); problem != "" {
					msg, fg = problem, p.accent
				}
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(10.5), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"))
			})
		})
		button := func(name, label, hint string, fg, bg s.Color, fn func()) {
			b := ui.ButtonBase().KeepFocus().Label(label).OnClick(fn).Style(s.Width(26), s.Height(26), s.Radius(8), s.Cursor(s.CursorPointer), s.Background(bg), s.Hover(s.Background(p.soft)), ui.Animate(dockPress), s.Pressed(s.Scale(.93)))
			b.Children(func() { ui.Icon(icon.Must(name)).Style(s.Width(15), s.Height(15), s.TextColor(fg)) })
			b.Tooltip(hint)
		}
		button("check", "保存标题", "保存（Enter）", p.accent, p.soft, save)
		button("x", "取消编辑", "取消（Esc）", p.muted, s.Transparent, cancel)
	})
}

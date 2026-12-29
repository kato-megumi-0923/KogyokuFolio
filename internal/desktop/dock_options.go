package desktop

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

const dockOptionsHeight = 34

func (c *Controller) ensureDockOptions(data *model.Data) {
	q := &c.dockOptions
	project := quickProjectChoice(data)
	if q.project == nil {
		*q = newQuickOptions(project)
	} else if _, ok := data.ProjectByID(q.project.Peek()); !ok ||
		(q.project.Peek() == c.dockDefaultProject && !c.optionsExpanded && !c.typing && c.draft.Peek() == "") {
		// 空闲时跟随全局速记上次保存的项目，保留正在编辑的草稿和手动选择。
		q.project.Set(project)
	}
	c.dockDefaultProject = project
}

func (c *Controller) showDockOptions() bool {
	return c.optionsExpanded && !c.done && c.undoMessage() == ""
}

func (q *quickOptions) menuOpen() bool {
	return q.projectOpen != nil && (q.projectOpen.Peek() || q.typeOpen.Peek() || q.dueOpen.Peek())
}

func (c *Controller) toggleDockOptions() {
	c.dockOptions.closePopovers()
	c.optionsExpanded = !c.optionsExpanded
	c.refreshDrawer()
}

// 箭头放在输入框预留的右侧内边距内，不改变收起时的行高或点击输入框时的焦点。
func (c *Controller) dockOptionsButton(p colors, data *model.Data) {
	q := &c.dockOptions
	label := "展开速记选项"
	angle := 0
	if c.optionsExpanded {
		label = "收起速记选项"
		angle = 180
	}
	btn := ui.ButtonBase().KeepFocus().Label(label).Style(
		s.Position(s.Absolute), s.Right(4), s.Top(7), s.Width(28), s.Height(28), s.Radius(8),
		s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(p.paper)), ui.Animate(dockPress), s.Pressed(s.Scale(.92)),
	).OnClick(c.toggleDockOptions)
	btn.Children(func() {
		ui.Icon(quickChevron).Style(s.Width(16), s.Height(16), s.Rotate(angle), ui.Animate(dockPress), s.Dynamic(func() s.Attr {
			if c.optionsExpanded || q.due.Get() != "none" || q.taskType.Get() != string(model.TypeFeat) || q.project.Get() != quickProjectChoice(data) {
				return s.TextColor(p.accent)
			}
			return s.TextColor(p.muted)
		}))
	})
	btn.Tooltip(func() string {
		return fmt.Sprintf("%s · %s · %s", data.ProjectName(q.project.Get()), model.TaskType(q.taskType.Get()).Label(), quickDueLabel(q.due.Get()))
	})
}

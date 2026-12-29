package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// undoHost 是宿主可选的撤销能力：最近一次操作的消息与撤销入口。
// 没有实现它的宿主（例如旧测试替身）不会显示撤销条。
type undoHost interface {
	UndoMessage() string
	UndoLast() bool
}

func (c *Controller) undoMessage() string {
	if h, ok := c.host.(interface{ UndoMessage() string }); ok {
		return h.UndoMessage()
	}
	return ""
}

// undoLast 调用宿主的撤销；宿主未在 Commit 中通知 Changed 时补一次抽屉刷新。
// 不改变焦点、不结束标题编辑，也不清空正在输入的速记草稿。
func (c *Controller) undoLast() {
	h, ok := c.host.(interface{ UndoLast() bool })
	if !ok {
		return
	}
	rev := c.revision.Peek()
	if !h.UndoLast() {
		return
	}
	if c.revision.Peek() == rev {
		c.refreshDrawer()
	}
}

// drawerUndoBar 占据底部速记的位置：消息在左，撤销按钮在右。
// 按钮保持现有焦点（KeepFocus），不主动索取键盘焦点。
func (c *Controller) drawerUndoBar(p colors, msg string) {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Padding(0, 10), s.Background(p.paper), s.Radius(10)).Children(func() {
		ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.ink))
		undo := ui.ButtonBase().KeepFocus().Label("撤销").Style(
			s.Height(26), s.Padding(0, 11), s.Radius(8), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Background(p.soft), s.Hover(s.Opacity(.86)),
			ui.Animate(dockPress), s.Pressed(s.Scale(.95)),
		).OnClick(c.undoLast)
		undo.Tooltip("撤销最近一次操作")
		undo.Children(func() {
			ui.Text("撤销").Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(p.accent), s.SingleLine(true))
		})
	})
}

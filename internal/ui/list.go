package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/feedback"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
)

// listPage 是一次列表求值的结果：筛选排序后的全部条目与当前页切片。
type listPage struct {
	all      []model.Task
	items    []model.Task
	total    int
	pages    int
	page     int
	pageSize int
}

// listPage 复用 model.FilterTasks 完成视图 / 项目 / 类型 / 关键词筛选与排序，
// 并按设置里的每页条数切出当前页；筛选结果变化导致页码越界时自动回落到最后一页。
func (a *App) listPage() listPage {
	return a.pageFor(a.data.Tasks, true)
}

func (a *App) pageFor(tasks []model.Task, updatePage bool) listPage {
	now := a.now()
	filter := model.Filter{View: a.viewKind, Type: a.typeFilter, Query: a.query}
	if a.viewKind == model.ViewProject {
		filter.ProjectID = a.projectID
	}
	all := model.FilterTasks(tasks, filter, now)
	if a.versionProject != "" {
		all = slices.DeleteFunc(all, func(t model.Task) bool {
			return t.ProjectID != a.versionProject || model.NormalizeVersion(t.Version) != a.versionFilter
		})
	}

	size := sanitizePageSize(a.pageSize)
	pages := 1
	if len(all) > 0 {
		pages = (len(all) + size - 1) / size
	}
	page := a.page
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	if updatePage && len(a.finishing) == 0 {
		a.page = page
	}

	start := (page - 1) * size
	end := start + size
	if start > len(all) {
		start = len(all)
	}
	if end > len(all) {
		end = len(all)
	}
	items := append([]model.Task(nil), all[start:end]...)
	return listPage{all: all, items: items, total: len(all), pages: pages, page: page, pageSize: size}
}

// listPane 渲染右侧白卡内的列表页面：视图标题、只读提示、速录条、搜索筛选、任务列表与翻页条。
func (a *App) listPane() {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Padding(mainPadTop, mainPadX, mainPadBottom, mainPadX), s.Gap(12),
	).Children(func() {
		// 1. 视图标题与（已完成视图的）复制更新日志按钮
		ui.Dynamic(func() {
			_ = a.rev.Get()
			a.listHeader()
		})

		// 2. 启动读取失败时的只读提示条
		if a.loadErr != nil {
			a.warnBanner("读取本地数据失败，当前以只读临时模式运行，不会覆盖原文件：" + a.loadErr.Error())
		}

		// 3. 速记录入条（已完成视图下隐藏）
		if a.viewKind != model.ViewDone {
			a.composer()
		}

		// 4. 轻量搜索与类型筛选条
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(10)).Children(func() {
			a.searchField()
			ui.Dynamic(func() {
				_ = a.rev.Get()
				a.typePills()
			})
		})

		// 5. 需求卡片列表：隐藏滚动条，卡片右边缘与上方录入框像素级对齐
		a.listScroll = ui.ScrollView().Scrollbars(false).Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		)
		a.listScroll.Children(func() {
			// 列表行由持久存在的 ui.For 渲染并读取 listRows 信号，换页 / 筛选 / 完成时保留行身份做动画。
			a.taskListBody()
		})

		// 6. 底部固定翻页条
		ui.Dynamic(func() {
			_ = a.rev.Get()
			if len(a.selected) > 0 {
				a.batchBar()
				return
			}
			a.paginationBar()
		})
	})
}

// warnBanner 是克制的小号告警条，用于提示只读临时模式。
func (a *App) warnBanner(text string) {
	pal := a.pal
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 11), s.Radius(radiusSmall),
		s.Background(pal.dangerSoft), s.Align(s.Center), s.Gap(7),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.TextColor(pal.danger), s.LineHeight(1.45))
	})
}

// listHeader 渲染当前视图的标题、副标题与已完成视图专属的「复制为更新日志」。
func (a *App) listHeader() {
	pal := a.pal
	title, sub := a.viewTitle()
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(pal.ink),
				s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"), s.LineHeight(1.25),
			)
			ui.Text(sub).Style(
				s.FontSize(12), s.TextColor(pal.muted),
				s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"),
			)
		})
		if a.versionProject != "" {
			a.softPillButton("清除筛选", nil, pal.surface, pal.muted, pal.hover, pal.ink, func() { a.selectView(a.viewKind, a.projectID) })
		}
		a.softPillButton("版本管理", iconTag, pal.surface, pal.ink, pal.accentSoft, pal.accent, a.openReleases)
		if a.viewKind == model.ViewDone {
			btn := a.softPillButton("复制为更新日志", iconCopy, pal.accentSoft, pal.accent, pal.hover, pal.accent, a.copyChangelog)
			if a.versionProject != "" {
				btn.Tooltip("复制此版本中符合筛选条件的已完成需求")
			} else {
				btn.Tooltip("复制全部已完成需求，优先使用对外更新说明")
			}
		} else {
			a.softPillButton("导入 Excel / 文档", iconFolder, pal.surface, pal.ink, pal.accentSoft, pal.accent, func() {
				if a.win != nil {
					a.imports.Pick(a.composerProject)
				}
			}).Tooltip("支持拖入 xlsx、csv、md 或 txt 文档")
		}
	})
}

// copyChangelog 把全部已完成条目按完成时间倒序整理成 Markdown 列表写入剪贴板。
func (a *App) copyChangelog() {
	done := model.FilterTasks(a.data.Tasks, model.Filter{View: model.ViewDone}, a.now())
	if a.versionProject != "" {
		done = a.listPage().all
	}
	if len(done) == 0 {
		a.showToast("还没有已完成条目可复制")
		return
	}
	var b strings.Builder
	for i, t := range done {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("- [")
		b.WriteString(a.projectName(t.ProjectID))
		b.WriteString("] ")
		if strings.TrimSpace(t.ReleaseNote) != "" {
			b.WriteString(t.ReleaseNote)
		} else {
			b.WriteString(t.Title)
		}
	}
	if a.ctx != nil {
		a.ctx.WriteClipboard(b.String())
	} else {
		ui.Current().WriteClipboard(b.String())
	}
	a.showToast(fmt.Sprintf("已复制 %d 条更新日志到剪贴板", len(done)))
}

// searchField 是白底卡片上的轻量搜索框：实时匹配标题与备注，输入后右侧出现清空按钮。
// 输入框绑定持久信号 searchSig，不随列表重建而丢失焦点。
func (a *App) searchField() {
	pal := a.pal

	// 搜索词变化时归一化写入 a.query，回到第 1 页并只重建由 rev 驱动的区域。
	ui.Watch(a.searchSig.Get, func(v, prev string) {
		if v == prev {
			return
		}
		q := trimQuery(v)
		if q == a.query {
			return
		}
		a.query = q
		a.clearSelection()
		a.page = 1
		a.closePopovers()
		a.resetScroll()
		a.invalidate()
	})

	ui.Row().Style(
		s.Grow(1), s.MinWidth(0), s.Height(34), s.Radius(radiusControl),
		s.Padding(0, 8, 0, 10), s.Gap(7), s.Align(s.Center),
		s.Background(pal.canvas), s.BorderWidth(1), s.BorderColor(pal.line),
	).Children(func() {
		ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(pal.muted))
		in := ui.TextInput(a.searchSig).Placeholder("搜索需求标题或备注…")
		in.Label("搜索需求")
		in.Style(
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0),
			s.BorderWidth(0), s.Background(s.Transparent),
			s.FontSize(12.5), s.TextColor(pal.ink),
		)
		ui.Dynamic(func() {
			if a.searchSig.Get() == "" {
				return
			}
			clear := closeButton().Label("清空搜索").Style(
				s.Width(20), s.Height(20), s.Radius(10), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent),
				s.Hover(s.Background(pal.hover)), s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Icon(iconClose).Style(s.Width(11), s.Height(11), s.TextColor(pal.muted))
			})
			clear.OnClick(func() { a.searchSig.Set("") })
		})
	})
}

// typePills 渲染类型筛选胶囊：全部 / Bug / 功能 / 优化；选中浅粉底通过共享 Match Key 滑动切换。
func (a *App) typePills() {
	pal := a.pal
	choices := []struct {
		Value model.TaskType
		Label string
	}{
		{model.TypeAll, "全部"},
		{model.TypeBug, "Bug"},
		{model.TypeFeat, "功能"},
		{model.TypeOpt, "优化"},
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		for _, raw := range choices {
			choice := raw
			selected := a.typeFilter == choice.Value
			attrs := []s.Attr{
				ui.Animate(motionPress), s.Pressed(s.Scale(0.96)),
				s.Height(26), s.Padding(0, 10), s.Radius(radiusPill), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1),
				s.Position(s.Relative), s.Cursor(s.CursorPointer),
			}
			fg := pal.muted
			weight := s.Bold
			label := choice.Label + "类型筛选"
			if choice.Value == model.TypeAll {
				label = "全部类型筛选"
			}
			if selected {
				attrs = append(attrs, s.Background(s.Transparent), s.BorderColor(s.Transparent), s.ZIndex(1))
				fg = pal.accent
			} else {
				attrs = append(attrs, s.Background(pal.canvas), s.BorderColor(pal.line),
					s.Hover(s.Background(pal.hover), s.TextColor(pal.ink)))
			}
			sel := selected
			b := ui.ButtonBase().Key("type-filter-" + string(choice.Value)).Label(label).Style(attrs...).Children(func() {
				if sel {
					ui.Box().PassThrough(true).Style(
						s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(0),
						s.Radius(radiusPill), s.Background(pal.accentSoft),
						ui.Animate(&ui.Transition{Animation: motionSelect, Match: pillMatchKey("type-filter")}),
					)
				}
				ui.Text(choice.Label).Style(
					s.Position(s.Relative), s.ZIndex(2),
					s.FontSize(11.5), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true),
				)
			})
			b.OnClick(func() { a.setTypeFilter(choice.Value) })
		}
	})
}

// setTypeFilter 切换类型筛选，自动回到第 1 页。
func (a *App) setTypeFilter(t model.TaskType) {
	if t == "" {
		t = model.TypeAll
	}
	if a.typeFilter == t {
		return
	}
	a.typeFilter = t
	a.clearSelection()
	a.page = 1
	a.closePopovers()
	a.resetScroll()
	a.invalidate()
}

// taskListEntry 是主列表的一行（分组标题或任务卡片），供 ui.For 按键做增删动画。
// 字段全部是可比较值：任务内容变化由 Version 体现，For 会据此重建对应行。
type taskListEntry struct {
	Key       string
	Header    bool
	Group     model.TodoGroup
	Count     int
	Collapsed bool
	TaskID    string
	Version   string
}

// taskDisplayVersion 汇总卡片上展示的任务字段，用于判断行是否需要重建。
func taskDisplayVersion(t model.Task) string {
	var due, completed int64
	if t.DueAt != nil {
		due = *t.DueAt
	}
	if t.CompletedAt != nil {
		completed = *t.CompletedAt
	}
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t\x00%s\x00%d\x00%d\x00%s\x00%s\x00%d/%d",
		t.Title, t.ProjectID, t.Type, t.Status, t.Pinned, t.SourceStatus, due, completed, t.Stage, t.Version, t.CheckedCount(), len(t.Subtasks))
}

// computeListEntries 按当前视图 / 筛选 / 页码 / 折叠状态生成列表行快照。
func (a *App) computeListEntries() []taskListEntry {
	tasks := a.data.Tasks
	if len(a.finishing) > 0 {
		tasks = slices.Clone(tasks)
		for i, t := range tasks {
			if prev, ok := a.finishing[t.ID]; ok && t.IsDone() != prev.IsDone() {
				tasks[i] = prev
			}
		}
	}
	pv := a.pageFor(tasks, len(a.finishing) == 0)
	entries := make([]taskListEntry, 0, len(pv.items)+model.TodoGroupCount)
	if len(pv.items) == 0 {
		return entries
	}
	if a.viewKind == model.ViewDone {
		for _, task := range pv.items {
			entries = append(entries, taskListEntry{Key: "t:" + task.ID, TaskID: task.ID, Version: taskDisplayVersion(task)})
		}
		return entries
	}
	groups := model.GroupTodos(pv.items, a.now())
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		entries = append(entries, taskListEntry{
			Key: fmt.Sprintf("g:%d", i), Header: true, Group: model.TodoGroup(i),
			Count: len(group), Collapsed: a.collapsed[i],
		})
		if a.collapsed[i] {
			continue
		}
		for _, task := range group {
			entries = append(entries, taskListEntry{Key: "t:" + task.ID, TaskID: task.ID, Version: taskDisplayVersion(task)})
		}
	}
	return entries
}

// taskListBody 渲染当前页的任务卡片；无结果时给出与视图 / 筛选条件对应的空状态。
// 列表行由持久存在的 Memo + ui.For 驱动（随 rev 重新求值），
// 使换页、筛选、完成与置顶都具备入场 / 收起 / 补位动画，同时不整表重建。
func (a *App) taskListBody() {
	rows := ui.NewMemoFunc(func() []taskListEntry {
		_ = a.rev.Get()
		return a.computeListEntries()
	}, func(x, y []taskListEntry) bool {
		if len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	})
	ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 0, 2, 0)).Children(func() {
			ui.For(rows, func(e taskListEntry) string { return e.Key }, func(e taskListEntry) {
				a.taskListRow(e)
			})
		})
	}, func() {
		ui.Dynamic(func() {
			_ = a.rev.Get()
			if len(rows.Peek()) == 0 {
				a.emptyState()
			}
		})
	})
}

// taskListRow 是 ui.For 的单行外壳：任务卡片入场轻微上浮淡入、移除时收起高度并淡出；
// 分组标题保持稳定，不做入场闪动。
func (a *App) taskListRow(e taskListEntry) {
	if e.Header {
		ui.Box().Style(
			s.Width(s.Fill),
			ui.Animate(listRowMotion),
			s.Exit(s.Collapse(true), s.Opacity(0)),
		).Children(func() {
			a.groupHeader(int(e.Group), e.Count)
		})
		return
	}
	task, ok := a.data.TaskByID(e.TaskID)
	if !ok {
		return
	}
	t := task.Clone()
	if prev, leaving := a.finishing[t.ID]; leaving && prev.IsDone() != t.IsDone() {
		t = prev
	}
	ui.Box().Style(
		s.Width(s.Fill),
		ui.Animate(listRowMotion),
		s.Enter(s.Opacity(0), s.Translate(0, 8)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
	).Children(func() {
		a.taskCard(t)
	})
}

// emptyState 在列表为空时居中展示 CrychicUI 的 feedback.EmptyState：
// 图标圆盘 + 标题 + 说明自下方轻盈上浮入场，文案仍沿用各视图原有的中文提示。
func (a *App) emptyState() {
	glyph := "book-open"
	message := "云笈里暂时空空如也，记一条新需求吧"
	hint := "在上方输入框写下第一条需求，按 Enter 即可收入"
	filtered := strings.TrimSpace(a.query) != "" || (a.typeFilter != "" && a.typeFilter != model.TypeAll)
	switch {
	case filtered:
		glyph, message, hint = "search", "没有匹配当前筛选条件的需求", "试试换个关键词，或把类型筛选切回「全部」"
	case a.versionProject != "":
		glyph, message, hint = "tag", "这个版本下暂无对应需求", "可从版本管理查看进度，或清除版本筛选"
	case a.viewKind == model.ViewDone:
		glyph, message, hint = "circle-check-big", "还没有已归档的需求", "完成一条需求后，它会带着完成时间归档到这里"
	case a.viewKind == model.ViewUrgent:
		glyph, message, hint = "clock", "当前没有 1 小时内到期或已逾期的需求", "设置提醒时间后，临期与逾期需求会自动汇集到此处"
	case a.viewKind == model.ViewProject:
		glyph, message, hint = "folder-open", "这个项目卷宗下暂时没有待办需求", "在上方把「项目」切到本卷宗后录入即可"
	}
	ui.Box().Style(
		s.Width(s.Fill), s.MinHeight(s.Percent(100)), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		feedback.EmptyState(glyph, message, hint, "", nil)
	})
}

// dueTag 是待办卡片上的提醒时间标签：1 小时内到期或已逾期显示为告警红，其余为玫红；
// 文案与配色都读取界面时钟，跨过阈值时无需重建整张卡片。
func (a *App) dueTag(t model.Task) ui.Element {
	pal := a.pal
	dueMs := *t.DueAt
	colors := func(now time.Time) (bg, fg s.Color) {
		if dueMs <= now.Add(time.Hour).UnixMilli() {
			return pal.dangerSoft, pal.danger
		}
		return pal.accentSoft, pal.accent
	}
	fgAttr := func() s.Attr {
		_ = a.clock.Get()
		_, fg := colors(a.now())
		return s.TextColor(fg)
	}
	return ui.Row().Style(
		s.Padding(2, 8), s.Radius(radiusPill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
		s.Dynamic(func() s.Attr {
			_ = a.clock.Get()
			bg, _ := colors(a.now())
			return s.Background(bg)
		}),
	).Children(func() {
		ui.Icon(iconClock).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.Dynamic(fgAttr))
		ui.Text(func() string {
			_ = a.clock.Get()
			now := a.now()
			return formatRemaining(time.UnixMilli(dueMs).In(now.Location()), now)
		}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.NoWrap(true), s.LineHeight(1.3), s.Dynamic(fgAttr))
	})
}

// taskCard 渲染单条需求卡片：圆形勾选框（完成 / 撤回）+ 标题 + 语义标签 + 备注展开指示。
func (a *App) taskCard(t model.Task) ui.Element {
	pal := a.pal
	done := t.IsDone()
	checkHover := ui.NewSignal(false)

	card := ui.Column().Style(
		s.Width(s.Fill), s.BorderWidth(1),
		s.Radius(radiusCard), s.Padding(11, 13), s.Gap(0),
		// 多选高亮通过动态样式响应 rev，选中 / 取消时 150ms 平滑过渡底色与描边。
		s.Dynamic(func() s.Attr {
			_ = a.rev.Get()
			if a.selected[t.ID] {
				return s.Of(s.Background(pal.accentSoft), s.BorderColor(pal.accent))
			}
			return s.Of(s.Background(pal.canvas), s.BorderColor(pal.line))
		}),
		s.Hover(s.BorderColor(s.RGBA(pal.accent.R, pal.accent.G, pal.accent.B, 0.32))),
		ui.Animate(&ui.Transition{
			Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true,
		}),
	)
	card.IgnoreInput(func() bool { a.rev.Get(); _, leaving := a.finishing[t.ID]; return leaving }).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
			// 圆形勾选框：待办时悬停淡粉底 + 浅勾提示；已完成时实心成功绿 + 白勾。
			checkLabel := "标记完成：" + t.Title
			if done {
				checkLabel = "撤回到待办：" + t.Title
			}
			check := motionButton().Key("check-"+t.ID).Label(checkLabel).Style(
				s.Width(20), s.Height(20), s.Radius(radiusPill), s.NoShrink(true), s.Margin(1, 0, 0, 0),
				s.BorderWidth(2), s.Align(s.Center), s.Justify(s.Center),
				s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.88)),
				s.Dynamic(func() s.Attr {
					a.rev.Get()
					if _, leaving := a.finishing[t.ID]; leaving {
						if done {
							return s.Of(s.Background(s.Transparent), s.BorderColor(pal.line))
						}
						return s.Of(s.Background(pal.accentSoft), s.BorderColor(pal.accent))
					}
					if done {
						return s.Of(s.Background(pal.success), s.BorderColor(pal.success))
					}
					if checkHover.Get() {
						return s.Of(s.Background(pal.accentSoft), s.BorderColor(pal.accent))
					}
					return s.Of(s.Background(s.Transparent), s.BorderColor(pal.line))
				}),
			).Children(func() {
				ui.Icon(iconCheck).Style(s.Width(11), s.Height(11), s.Dynamic(func() s.Attr {
					a.rev.Get()
					if _, leaving := a.finishing[t.ID]; leaving {
						return s.TextColor(s.Transparent)
					}
					if done {
						return s.TextColor(s.Hex("#ffffff"))
					}
					if checkHover.Get() {
						return s.TextColor(pal.accent)
					}
					return s.TextColor(s.Transparent)
				}))
			})
			var started time.Time
			check.Draw(func(p *ui.Painter, r ui.Rect) {
				if _, leaving := a.finishing[t.ID]; !leaving {
					started = time.Time{}
					return
				}
				if started.IsZero() {
					started = p.Now()
				}
				span := min(float32(1), float32(p.Now().Sub(started))/float32(155*time.Millisecond))
				if span < 1 {
					p.AnimationFrame()
				}
				col := pal.accent
				if done {
					col = pal.success
					span = 1 - span
				}
				x, y := r.X+r.W/2, r.Y+r.H/2
				first := min(float32(1), span/.36)
				if first > 0 {
					p.Line(x-5, y, x-5+first*3.5, y+first*3.5, 1.9, col)
				}
				if span > .36 {
					rest := (span - .36) / .64
					p.Line(x-1.5, y+3.5, x-1.5+rest*6.5, y+3.5-rest*7, 1.9, col)
				}
			})
			check.OnHover(checkHover.Set)
			check.OnClick(func() { a.applyToggle(t.ID) })

			// 标题与标签：点击正文区域展开 / 收起多行备注框。
			titleColor := pal.ink
			titleWeight := s.Semibold
			if done {
				titleColor = pal.muted
				titleWeight = s.Medium
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5), s.Cursor(s.CursorPointer)).
				OnClick(func() { a.cardClick(t.ID, ui.Current().Modifiers()) }).
				Children(func() {
					ui.Text(t.Title).Style(
						s.FontSize(13.5), s.FontWeight(titleWeight), s.LineHeight(1.42),
						s.TextColor(titleColor), s.Strikethrough(done),
						s.MaxLines(2), s.Ellipsis("…"),
					)
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						if !done && t.Pinned {
							tagEl("置顶", pal.accentSoft, pal.accent, iconPin)
						}
						typeBG, typeFG := a.typeColors(t.Type)
						tagEl(t.Type.Label(), typeBG, typeFG, nil)
						tagEl(a.projectName(t.ProjectID), pal.surface, pal.muted, nil)
						if !done && t.Stage != model.StageTodo {
							tagEl(t.Stage.Label(), pal.accentSoft, pal.accent, nil)
						}
						if t.Version != "" {
							v := []rune(t.Version)
							if len(v) > 16 {
								v = append(v[:16], '…')
							}
							tagEl(string(v), pal.surface, pal.muted, iconTag)
						}
						if len(t.Subtasks) > 0 {
							tagEl(fmt.Sprintf("%d/%d", t.CheckedCount(), len(t.Subtasks)), pal.surface, pal.muted, iconCheck)
						}
						if !done && t.SourceStatus != "" && t.SourceStatus != "待办" && t.SourceStatus != "未完成" {
							status := []rune(t.SourceStatus)
							if len(status) > 12 {
								status = append(status[:12], '…')
							}
							tagEl("原表："+string(status), pal.surface, pal.muted, nil)
						}
						if done {
							completed := int64(0)
							if t.CompletedAt != nil {
								completed = *t.CompletedAt
							}
							tagEl("完成于 "+formatClockMinute(completed, a.now()), pal.successSoft, pal.success, nil)
						} else if t.DueAt != nil {
							a.dueTag(t)
						}
					})
				})

			// 右侧操作区：待办卡片提供图钉置顶按钮，最右为打开详情卡片的箭头。
			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
				if !done {
					a.cardPinButton(t)
				}
				detail := motionButton().Key("detail-open-"+t.ID).Label("查看详情："+t.Title).Style(
					s.Width(24), s.Height(24), s.Radius(7), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent),
					s.Hover(s.Background(pal.hover)), s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Icon(iconChevron).Style(s.Width(13), s.Height(13), s.TextColor(pal.muted), s.Rotate(-90))
				})
				detail.Tooltip("查看需求详情")
				detail.OnClick(func() { a.openDetailCard(t.ID) })
			})
		})
	})
	card.ContextMenu(func(m *ui.Menu) {
		m.Item("复制为开发任务").OnClick(func() { a.copyDevelopment([]string{t.ID}) })
		m.Item("安排版本").OnClick(func() { a.openPlan([]string{t.ID}) })
		if !done {
			m.Separator()
			for _, stage := range developmentStages {
				m.Item("设为" + stage.Label()).OnClick(func() {
					a.editDetail(t.ID, func(task *model.Task) {
						if !task.IsDone() {
							task.Stage = stage
						}
					})
				})
			}
		}
	})
	return card
}

// cardPinButton 是任务卡片右侧的置顶按钮：未置顶时为灰色图钉，置顶后以玫红图标与浅粉底标记。
func (a *App) cardPinButton(t model.Task) {
	pal := a.pal
	label, tip := "置顶："+t.Title, "置顶此需求"
	if t.Pinned {
		label, tip = "取消置顶："+t.Title, "取消置顶"
	}
	pin := motionButton().Key("pin-"+t.ID).Label(label).Style(
		s.Width(24), s.Height(24), s.Radius(7), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if t.Pinned {
				return s.Of(s.Background(pal.accentSoft), s.Hover(s.Background(pal.hover)))
			}
			return s.Of(s.Background(s.Transparent), s.Hover(s.Background(pal.hover)))
		}),
	).Children(func() {
		fg := pal.muted
		if t.Pinned {
			fg = pal.accent
		}
		ui.Icon(iconPin).Style(s.Width(13), s.Height(13), s.TextColor(fg))
	})
	pin.Tooltip(tip)
	pin.OnClick(func() { a.togglePin(t.ID) })
}

// togglePin 切换待办置顶并立即落盘；置顶任务会移动至所有视图与浮窗列表的最前。
func (a *App) togglePin(id string) {
	d := a.data.Clone()
	t, ok := d.TaskByID(id)
	if !ok || t.IsDone() {
		return
	}
	t.Pinned = !t.Pinned
	a.Commit(d)
}

// applyToggle 完成或撤回一条任务并原子写入本地数据；列表行由 ui.For 播放收起 / 入场动画。
func (a *App) applyToggle(id string) {
	if _, leaving := a.finishing[id]; leaving {
		return
	}
	d := a.data.Clone()
	t, ok := d.TaskByID(id)
	if !ok {
		a.invalidate()
		return
	}
	prev := t.Clone()
	if t.IsDone() {
		t.Reopen()
	} else {
		t.MarkDone(a.now())
	}
	animate := a.ctx != nil && d.Settings.Motion != "off" && !a.ctx.Preferences().ReduceMotion
	if animate {
		a.finishing[id] = prev
	}
	if !a.Commit(d) {
		delete(a.finishing, id)
		return
	}
	if animate {
		a.ctx.After(270*time.Millisecond, func() { delete(a.finishing, id); a.invalidate() })
	}
	a.clearSelection()
	a.invalidate()
}

// pageNumbers 生成页码按钮序列；0 表示省略号。
// 总页数不超过 7 时全部展示，否则固定首尾页并展示当前页左右各一页。
func pageNumbers(cur, total int) []int {
	if total <= 0 {
		return nil
	}
	if total <= 7 {
		out := make([]int, 0, total)
		for p := 1; p <= total; p++ {
			out = append(out, p)
		}
		return out
	}
	var out []int
	for p := 1; p <= total; p++ {
		if p == 1 || p == total || (p >= cur-1 && p <= cur+1) {
			out = append(out, p)
			continue
		}
		if len(out) > 0 && out[len(out)-1] != 0 {
			out = append(out, 0)
		}
	}
	return out
}

// paginationBar 是列表底部固定翻页条：左侧条数与每页条数，右侧上一页 / 页码 / 下一页。
func (a *App) paginationBar() {
	pv := a.listPage()
	pal := a.pal
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.line))
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(9, 0, 0, 0),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
				ui.Text(fmt.Sprintf("共 %d 条 · 第 %d / %d 页", pv.total, pv.page, pv.pages)).Style(
					s.FontSize(12), s.TextColor(pal.muted), s.NoWrap(true),
				)
				sizePill := a.selectPill(strconv.Itoa(pv.pageSize)+" 条 / 页", a.sizePop)
				opts := make([]popOption, 0, len(model.AllowedPageSizes()))
				for _, n := range model.AllowedPageSizes() {
					size := n
					opts = append(opts, popOption{
						Label:    strconv.Itoa(size) + " 条 / 页",
						Selected: size == pv.pageSize,
						Action:   func() { a.setPageSize(size) },
					})
				}
				a.showOptionPopover(sizePill, a.sizePop, 130, opts)
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
				a.pagerButton("上一页", "上一页", pv.page <= 1, false, func() { a.goPage(pv.page - 1) })
				for _, n := range pageNumbers(pv.page, pv.pages) {
					if n == 0 {
						ui.Text("…").Style(s.FontSize(11.5), s.TextColor(pal.muted), s.Padding(0, 2))
						continue
					}
					p := n
					a.pagerButton(strconv.Itoa(p), "第 "+strconv.Itoa(p)+" 页", false, p == pv.page, func() { a.goPage(p) })
				}
				a.pagerButton("下一页", "下一页", pv.page >= pv.pages, false, func() { a.goPage(pv.page + 1) })
			})
		})
	})
}

// pagerButton 是翻页条上的小号文字按钮；当前页为玫红实心，禁用时降低透明度。
func (a *App) pagerButton(text, label string, disabled, active bool, onClick func()) ui.Element {
	pal := a.pal
	attrs := []s.Attr{
		ui.Animate(motionPress), s.Pressed(s.Scale(0.95)),
		s.Height(26), s.MinWidth(26), s.Padding(0, 9), s.Radius(radiusSmall),
		s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
	}
	fg := pal.ink
	if active {
		attrs = append(attrs, s.Background(pal.accent), s.BorderColor(s.Transparent))
		fg = s.Hex("#ffffff")
	} else {
		attrs = append(attrs, s.Background(pal.canvas), s.BorderColor(pal.line))
		if !disabled {
			attrs = append(attrs, s.Hover(s.Background(pal.hover)))
		}
	}
	b := motionButton().Key("pager-" + label).Label(label).Style(attrs...).Children(func() {
		ui.Text(text).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(fg), s.NoWrap(true))
	})
	if disabled {
		b.Disabled(true).DimDisabled(false).Style(s.Opacity(0.4), s.Cursor(s.CursorDefault))
	} else {
		b.OnClick(onClick)
	}
	return b
}

// goPage 跳转到指定页码（限制在 1..总页数 内），并回到列表顶部。
func (a *App) goPage(p int) {
	pv := a.listPage()
	if p < 1 || p > pv.pages || p == pv.page {
		return
	}
	a.page = p
	a.clearSelection()
	a.sizePop.Set(false)
	a.resetScroll()
	a.invalidate()
}

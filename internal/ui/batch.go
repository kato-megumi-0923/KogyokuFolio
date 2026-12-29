package ui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

func (a *App) groupHeader(index, count int) {
	label := []string{"置顶", "进行中", "待验证", "已逾期 & 今天到期", "近期排期", "需求池（未设时间）"}[index]
	rotation := float32(0)
	if a.collapsed[index] {
		rotation = -90
	}
	motionButton().Label(label).Style(s.Height(21), s.Align(s.Center), s.Justify(s.Start), s.Gap(5), s.Cursor(s.CursorPointer)).OnClick(func() {
		a.clearSelection()
		a.collapsed[index] = !a.collapsed[index]
		a.invalidate()
	}).Children(func() {
		ui.Icon(iconChevron).Style(s.Width(11), s.Height(11), s.Rotate(rotation), s.TextColor(a.pal.muted))
		ui.Text(fmt.Sprintf("%s  ·  %d", label, count)).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
	})
}

func (a *App) clearSelection() { clear(a.selected); a.anchor = "" }

func (a *App) cardClick(id string, mods ui.Modifiers) {
	if mods&(ui.Ctrl|ui.Shift) == 0 {
		a.clearSelection()
		a.openDetailCard(id)
		return
	}
	if mods&ui.Shift != 0 && a.anchor != "" {
		items := a.listPage().items
		start, end := -1, -1
		for i, t := range items {
			if t.ID == a.anchor {
				start = i
			}
			if t.ID == id {
				end = i
			}
		}
		if start >= 0 && end >= 0 {
			if mods&ui.Ctrl == 0 {
				clear(a.selected)
			}
			for _, t := range items[min(start, end) : max(start, end)+1] {
				if a.viewKind == model.ViewDone || !a.collapsed[model.GroupOf(t, a.now())] {
					a.selected[t.ID] = true
				}
			}
			a.invalidate()
			return
		}
	}
	if a.selected[id] {
		delete(a.selected, id)
	} else {
		a.selected[id] = true
	}
	a.anchor = id
	a.invalidate()
}

// 在一个快照中完成整批修改，删除需二次确认。只处理本页中仍符合筛选条件的任务。
func (a *App) batch(edit func(*model.Task)) {
	ids := make(map[string]bool)
	for _, t := range a.listPage().items {
		if a.selected[t.ID] {
			ids[t.ID] = true
		}
	}
	if len(ids) != len(a.selected) {
		a.clearSelection()
		a.invalidate()
		a.Report("列表已变化，请重新选择")
		return
	}
	d := a.data.Clone()
	out := d.Tasks[:0]
	for _, t := range d.Tasks {
		if ids[t.ID] {
			if edit == nil {
				continue
			}
			edit(&t)
		}
		out = append(out, t)
	}
	clear(d.Tasks[len(out):])
	d.Tasks = out
	if a.Commit(d) {
		a.clearSelection()
		a.invalidate()
	}
}

func (a *App) batchBar() {
	p := a.pal
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(41), s.Padding(0, 9), s.Radius(12), s.Background(p.accentSoft), s.Align(s.Center), s.Gap(5), ui.Animate(motionToast), s.Enter(s.Opacity(0), s.Translate(0, 6)), s.Exit(s.Opacity(0), s.Translate(0, 6))).Children(func() {
		ui.Text(fmt.Sprintf("已选 %d 条", len(a.selected))).Style(s.FontSize(12), s.TextColor(p.accent), s.FontWeight(s.Semibold))
		ui.Box().Style(s.Grow(1))
		more := ui.NewSignal(false)
		moreOpts := []popOption{
			{Label: "安排版本", Action: func() { more.Set(false); a.openPlan(a.selectedIDs()) }},
			{Label: "复制为开发任务", Action: func() { more.Set(false); a.copyDevelopment(a.selectedIDs()) }},
		}
		if a.viewKind != model.ViewDone {
			for _, stage := range developmentStages {
				moreOpts = append(moreOpts, popOption{Label: "设为" + stage.Label(), Action: func() { more.Set(false); a.batch(func(t *model.Task) { t.Stage = stage }) }})
			}
		}
		a.showOptionPopover(a.selectPill("更多", more), more, 156, moreOpts)
		project := ui.NewSignal(false)
		opts := []popOption{}
		for _, proj := range a.data.Projects {
			opts = append(opts, popOption{Label: proj.Name, Action: func() { project.Set(false); a.batch(func(t *model.Task) { t.ProjectID = proj.ID }) }})
		}
		a.showOptionPopover(a.selectPill("改项目", project), project, 148, opts)
		label := "完成"
		if a.viewKind == model.ViewDone {
			label = "撤回"
		} else {
			due := ui.NewSignal(false)
			opts = nil
			for _, choice := range []struct {
				name  string
				delay time.Duration
			}{{"30 分钟后", 30 * time.Minute}, {"2 小时后", 2 * time.Hour}, {"明天 10:00", -1}, {"不设时间", 0}} {
				opts = append(opts, popOption{Label: choice.name, Action: func() {
					due.Set(false)
					now := a.now()
					when := now.Add(choice.delay)
					if choice.delay < 0 {
						when = time.Date(now.Year(), now.Month(), now.Day()+1, 10, 0, 0, 0, now.Location())
					}
					a.batch(func(t *model.Task) {
						if choice.delay == 0 {
							t.ClearDue()
						} else {
							t.SetDue(when)
						}
					})
				}})
			}
			a.showOptionPopover(a.selectPill("设提醒", due), due, 144, opts)
		}
		a.softPillButton(label, nil, p.paper, p.accent, p.hover, p.accent, func() {
			now := a.now()
			a.batch(func(t *model.Task) {
				if t.IsDone() {
					t.Reopen()
				} else {
					t.MarkDone(now)
				}
			})
		})
		// 删除走根视图上的二次确认弹窗：带遮罩淡入与卡片弹入 / 回落退场动画，
		// 确认后才真正批量删除，取消或 Esc 保持当前选择不变。
		a.softPillButton("删除", nil, p.paper, p.danger, p.dangerSoft, p.danger, func() {
			a.delCount = len(a.selected)
			a.delOpen.Set(true)
		})
		a.softPillButton("取消", nil, s.Transparent, p.muted, p.paper, p.ink, func() { a.clearSelection(); a.invalidate() })
	})
}

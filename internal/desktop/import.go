package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/importer"
	"kogyokufolio/internal/model"
)

const missingProject = "\x00default"

// importCommitter 是可选的主机能力：真实导入应用时由主机先做备份再落盘。
// Host 接口本身保持不变，未实现时回退到 Host.Commit。
type importCommitter interface {
	CommitImport(*model.Data) bool
}

// dropHandler 是可选的主机能力：主窗口拖入文件时优先交给详情附件等逻辑处理。
type dropHandler interface {
	AttachDropped([]string) bool
}

type ImportDialog struct {
	host        Host
	win         *mygo.Window
	open        *ui.Signal[bool]
	project     *ui.Signal[string]
	skip        *ui.Signal[bool]
	name        string
	items       []importer.Item
	sheets      []importer.Sheet
	sheet       *ui.Signal[int]
	todoOnly    *ui.Signal[bool]
	mode        *ui.Signal[importer.ImportMode]
	overrides   map[string]bool
	overrideRev *ui.Signal[int]
	previewRev  *ui.Signal[int]
	busy        bool
}

func NewImportDialog(host Host) *ImportDialog {
	return &ImportDialog{
		host: host, open: ui.NewSignal(false), project: ui.NewSignal(""), skip: ui.NewSignal(true),
		sheet: ui.NewSignal(0), todoOnly: ui.NewSignal(false), mode: ui.NewSignal(importer.ModeKeepLocal),
		overrides: map[string]bool{}, overrideRev: ui.NewSignal(0), previewRev: ui.NewSignal(0),
	}
}

// Open 返回导入对话框当前是否展开。
func (d *ImportDialog) Open() bool {
	if d == nil || d.open == nil {
		return false
	}
	return d.open.Peek()
}

// 预览期间其它窗口也能改任务。撤回先前的覆盖选择，按最新快照重新对比。
func (d *ImportDialog) RefreshPreview() {
	d.resetOverrides()
	d.previewRev.Update(func(n int) int { return n + 1 })
}

func (d *ImportDialog) Attach(win *mygo.Window) {
	d.win = win
	win.OnFileDrop(func(e *mygo.FileDropEvent) { d.drop(e.Paths) })
}

// drop 处理主窗口拖入的文件：宿主若声明接管（例如详情附件），直接停止导入流程。
func (d *ImportDialog) drop(paths []string) {
	if handler, ok := d.host.(dropHandler); ok && handler.AttachDropped(paths) {
		return
	}
	if len(paths) != 1 {
		d.host.Report("请每次拖入一份文档")
		return
	}
	d.load(paths[0])
}

func (d *ImportDialog) Pick(project string) { d.project.Set(project); d.load("") }

func (d *ImportDialog) load(path string) {
	if d.busy || d.open.Peek() {
		return
	}
	d.busy = true
	go func() {
		var err error
		if path == "" {
			var paths []string
			paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.win, Title: "导入 Excel / 文档", ButtonLabel: "预览", Filters: []mygo.FileFilter{{Name: "需求文档", Extensions: []string{"xlsx", "csv", "md", "markdown", "txt"}}}})
			if len(paths) > 0 {
				path = paths[0]
			}
		}
		var items []importer.Item
		var sheets []importer.Sheet
		if err == nil && path != "" {
			var raw []byte
			raw, err = os.ReadFile(path)
			if err == nil {
				opts := importer.Options{DefaultProjectID: missingProject}
				if strings.EqualFold(filepath.Ext(path), ".xlsx") {
					sheets, err = importer.ParseWorkbook(raw, opts)
					if err == nil && len(sheets) > 0 {
						items, err = sheets[0].Items, sheets[0].Err
					}
				} else {
					items, err = importer.Parse(filepath.Base(path), raw, opts)
				}
			}
		}
		d.win.Update(func() {
			d.busy = false
			if err != nil {
				d.host.Report("导入失败：" + err.Error())
				return
			}
			if path == "" {
				return
			}
			if len(items) == 0 {
				d.host.Report("没有找到可导入的条目")
				return
			}
			data := d.host.Snapshot()
			if _, ok := data.ProjectByID(d.project.Peek()); !ok {
				d.project.Set(data.Projects[0].ID)
			}
			d.name = filepath.Base(path)
			d.items = items
			d.sheets = sheets
			d.sheet.Set(0)
			d.todoOnly.Set(false)
			d.mode.Set(importer.ModeKeepLocal)
			d.resetOverrides()
			d.open.Set(true)
		})
	}()
}

func (d *ImportDialog) selection() []importer.Item {
	items := d.items
	if len(d.sheets) > 0 {
		items = d.sheets[d.sheet.Get()].Items
	}
	if !d.todoOnly.Get() {
		return items
	}
	todo := make([]importer.Item, 0, len(items))
	for _, it := range items {
		if it.Status != model.StatusDone {
			todo = append(todo, it)
		}
	}
	return todo
}

// resolvedSelection 把缺省项目占位符替换为界面当前选中的项目，供与本地任务对比及导入使用。
func (d *ImportDialog) resolvedSelection() []importer.Item {
	items := append([]importer.Item(nil), d.selection()...)
	project := d.project.Get()
	for i := range items {
		if items[i].ProjectID == missingProject {
			items[i].ProjectID = project
		}
	}
	return items
}

func (d *ImportDialog) planFor(data *model.Data) (*importer.ImportPlan, error) {
	return importer.PlanImport(data, d.resolvedSelection(), d.skip.Get())
}

func (d *ImportDialog) resetOverrides() {
	d.overrides = map[string]bool{}
	if d.overrideRev != nil {
		d.overrideRev.Update(func(n int) int { return n + 1 })
	}
}

func (d *ImportDialog) toggleOverride(taskID string) {
	if taskID == "" {
		return
	}
	next := make(map[string]bool, len(d.overrides)+1)
	for id, on := range d.overrides {
		next[id] = on
	}
	if next[taskID] {
		delete(next, taskID)
	} else {
		next[taskID] = true
	}
	d.overrides = next
	if d.overrideRev != nil {
		d.overrideRev.Update(func(n int) int { return n + 1 })
	}
}

func (d *ImportDialog) confirm() {
	items := d.resolvedSelection()
	if len(items) == 0 {
		return
	}
	data := d.host.Snapshot()
	plan, err := importer.PlanImport(data, items, d.skip.Get())
	if err != nil {
		d.host.Report(err.Error())
		return
	}
	next, result, err := importer.ApplyPlan(data, plan, importer.ApplyOptions{
		Mode: d.mode.Get(), Overrides: d.overrides, Now: time.Now(),
	})
	if err != nil {
		d.host.Report(err.Error())
		return
	}
	if result.Changed() {
		var committed bool
		if committer, ok := d.host.(importCommitter); ok {
			committed = committer.CommitImport(next)
		} else {
			committed = d.host.Commit(next)
		}
		if !committed {
			return
		}
	}
	d.open.Set(false)
	skipped := len(items) - result.Added - result.Updated - result.StatusSynced
	if result.Updated > 0 || result.StatusSynced > 0 {
		d.host.Report(fmt.Sprintf("已导入 %d 条（新增 %d、更新 %d），跳过 %d 条", result.Added+result.Updated+result.StatusSynced, result.Added, result.Updated+result.StatusSynced, skipped))
		return
	}
	d.host.Report(fmt.Sprintf("已导入 %d 条，跳过 %d 条", result.Added, skipped))
}

func (d *ImportDialog) View() {
	ui.DialogBase(d.open, func(back, panel ui.Element) {
		data := d.host.Snapshot()
		p := floatingColors(data.Settings.Theme == model.ThemeDark, false)
		page := ui.NewSignal(0)
		back.Style(s.Background(s.RGBA(18, 17, 23, .22)))
		panel.Style(s.Width(640), s.Height(440), s.Padding(16, 20), s.Gap(8), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(18), s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: s.RGBA(20, 20, 32, .13)}), ui.Animate(enter), s.Enter(s.Translate(0, 10), s.Scale(.97), s.Opacity(0)), s.Exit(s.Translate(0, 6), s.Scale(.98), s.Opacity(0))).Children(func() {
			ui.Dynamic(func() {
				d.previewRev.Get()
				data := d.host.Snapshot()
				items := d.selection()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
					ui.Text(fmt.Sprintf("导入预览 · 共 %d 条", len(items))).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(p.ink), s.NoShrink(true))
					ui.Text(d.name).Style(s.Grow(1), s.MinWidth(0), s.TextColor(p.muted), s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"))
				})
				if len(d.sheets) > 0 {
					idx := d.sheet.Get()
					sheet := d.sheets[idx]
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text("工作表").Style(s.TextColor(p.muted), s.FontSize(12))
						move := func(delta int) {
							page.Set(0)
							d.todoOnly.Set(false)
							d.resetOverrides()
							d.sheet.Set((idx + delta + len(d.sheets)) % len(d.sheets))
						}
						if len(d.sheets) <= 3 {
							for i, sh := range d.sheets {
								fg, bg := p.muted, p.surface
								if i == idx {
									fg, bg = p.accent, p.soft
								}
								smallButton(sh.Name, fg, bg, func() { move(i - idx) }).Style(s.MaxWidth(132))
							}
						} else {
							smallButton("上张", p.muted, p.surface, func() { move(-1) })
							ui.Text(fmt.Sprintf("%d/%d · %s", idx+1, len(d.sheets), sheet.Name)).Style(s.MaxWidth(245), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(12), s.TextColor(p.accent))
							smallButton("下张", p.muted, p.surface, func() { move(1) })
						}
						if sheet.HeaderRow > 0 {
							ui.Text(fmt.Sprintf("第 %d 行表头", sheet.HeaderRow)).Style(s.FontSize(11), s.TextColor(p.muted))
						} else {
							ui.Text("未识别表头，取第一列").Style(s.FontSize(11), s.TextColor(p.accent))
						}
					})
				}
				d.preview(p, data, items, page)
			})
		})
	})
}

func (d *ImportDialog) preview(p colors, data *model.Data, items []importer.Item, page *ui.Signal[int]) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text("默认项目").Style(s.TextColor(p.muted), s.FontSize(12))
		ui.Dynamic(func() {
			selected := d.project.Get()
			for _, proj := range data.Projects {
				fg, bg := p.muted, p.surface
				if proj.ID == selected {
					fg, bg = p.accent, p.soft
				}
				smallButton(proj.Name, fg, bg, func() {
					if d.project.Peek() != proj.ID {
						d.resetOverrides()
						d.project.Set(proj.ID)
					}
				})
			}
		})
	})
	// 增量对比统计 + 处理策略：只新增 / 同步状态 / 保留本地（默认，逐项覆盖）。
	ui.Row().Style(s.Width(s.Fill), s.Height(27), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			plan, err := d.planFor(data)
			mode := d.mode.Get()
			if err != nil {
				ui.Text(err.Error()).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(12), s.TextColor(p.accent))
			} else {
				summary := fmt.Sprintf("新增 %d  ·  变化 %d（状态 %d）  ·  相同 %d", plan.New, plan.Changed, plan.StatusChanged, plan.Same)
				if plan.Conflict > 0 {
					summary += fmt.Sprintf("  ·  冲突 %d", plan.Conflict)
				}
				if plan.Duplicate > 0 {
					summary += fmt.Sprintf("  ·  重复 %d", plan.Duplicate)
				}
				ui.Text(summary).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(12), s.TextColor(p.muted))
			}
			for _, opt := range []struct {
				label string
				mode  importer.ImportMode
			}{
				{"只新增", importer.ModeAddOnly},
				{"同步状态", importer.ModeSyncStatus},
				{"保留本地", importer.ModeKeepLocal},
			} {
				opt := opt
				fg, bg := p.muted, p.surface
				if mode == opt.mode {
					fg, bg = p.accent, p.soft
				}
				smallButton(opt.label, fg, bg, func() {
					if d.mode.Peek() != opt.mode {
						d.resetOverrides()
						d.mode.Set(opt.mode)
					}
				})
			}
		})
	})
	all := d.items
	if len(d.sheets) > 0 {
		all = d.sheets[d.sheet.Get()].Items
	}
	done := 0
	for _, it := range all {
		if it.Status == model.StatusDone {
			done++
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(fmt.Sprintf("待办 %d  ·  已完成 %d", len(all)-done, done)).Style(s.TextColor(p.muted), s.FontSize(12), s.Grow(1))
		if done > 0 && done < len(all) {
			for i, label := range []string{"全部导入", "仅待办"} {
				fg, bg := p.muted, p.surface
				if (i == 1) == d.todoOnly.Get() {
					fg, bg = p.accent, p.soft
				}
				smallButton(label, fg, bg, func() { page.Set(0); d.resetOverrides(); d.todoOnly.Set(i == 1) })
			}
		}
	})
	const perPage = 6
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Radius(11), s.Background(p.surface), s.Padding(6, 10)).Children(func() {
		ui.Dynamic(func() {
			start := page.Get() * perPage
			if len(d.sheets) > 0 && d.sheets[d.sheet.Get()].Err != nil {
				ui.Text(d.sheets[d.sheet.Get()].Err.Error()).Style(s.FontSize(12), s.TextColor(p.accent))
				return
			}
			plan, err := d.planFor(data)
			if err != nil {
				ui.Text(err.Error()).Style(s.FontSize(12), s.TextColor(p.accent))
				return
			}
			d.overrideRev.Get()
			overrides := d.overrides
			mode := d.mode.Get()
			if start >= len(plan.Entries) {
				return
			}
			for _, entry := range plan.Entries[start:min(len(plan.Entries), start+perPage)] {
				d.entryRow(p, data, entry, mode, overrides)
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			prefix := "○  "
			if d.skip.Get() {
				prefix = "✓  "
			}
			smallButton(prefix+"自动跳过重复标题", p.accent, p.soft, func() { d.resetOverrides(); d.skip.Set(!d.skip.Peek()) })
		})
		ui.Box().Style(s.Grow(1))
		if len(items) > perPage {
			smallButton("‹", p.muted, p.surface, func() { page.Set(max(0, page.Peek()-1)) })
			ui.Dynamic(func() {
				ui.Text(fmt.Sprintf("%d / %d", page.Get()+1, (len(items)+perPage-1)/perPage)).Style(s.TextColor(p.muted), s.FontSize(11))
			})
			smallButton("›", p.muted, p.surface, func() { page.Set(min((len(items)-1)/perPage, page.Peek()+1)) })
		}
		smallButton("取消", p.ink, p.surface, func() { d.open.Set(false) })
		smallButton("确认导入", s.Hex("#ffffff"), s.Hex("#ae2e43"), d.confirm).Disabled(len(items) == 0)
	})
}

func (d *ImportDialog) entryRow(p colors, data *model.Data, entry importer.Entry, mode importer.ImportMode, overrides map[string]bool) {
	item := entry.Item
	fg := p.ink
	label := item.Title
	if item.Status == model.StatusDone {
		label = "✓  " + label
		fg = p.success
	}
	badge, badgeFg, badgeBg := importEntryBadge(entry.Kind, p)
	meta := ""
	if entry.Kind == importer.EntryNew || entry.Kind == importer.EntrySame {
		project := item.ProjectID
		name := data.ProjectName(project)
		if name == "" {
			name = "未知项目：" + project
		}
		meta = name + " · " + item.Type.Label()
	}
	detail := ""
	detailColor := p.muted
	switch entry.Kind {
	case importer.EntryChanged:
		detail = "改：" + strings.Join(entry.Changes.Labels(), "、")
		detailColor = p.accent
	case importer.EntryConflict:
		detail = entry.Conflict
		detailColor = p.accent
	case importer.EntryDuplicate:
		detail = entry.Conflict
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center), s.Gap(7)).Children(func() {
		if item.SourceStatus != "" {
			ui.Text(item.SourceStatus).Style(s.Width(62), s.NoShrink(true), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(fg), s.FontSize(11))
		}
		importBadge(badge, badgeFg, badgeBg)
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(12.5), s.TextColor(fg))
		if detail != "" {
			ui.Text(detail).Style(s.MaxWidth(170), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(11), s.TextColor(detailColor))
		}
		if entry.Kind == importer.EntryChanged && entry.TaskID != "" && mode != importer.ModeAddOnly {
			active := overrides[entry.TaskID]
			btnLabel := "覆盖"
			bfg, bbg := p.accent, p.soft
			if active {
				btnLabel = "已覆盖"
				bfg, bbg = s.Hex("#ffffff"), p.accent
			}
			smallButton(btnLabel, bfg, bbg, func() { d.toggleOverride(entry.TaskID) })
		}
		if meta != "" {
			ui.Text(meta).Style(s.MaxWidth(120), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.muted), s.FontSize(11))
		}
	})
}

func importEntryBadge(kind importer.EntryKind, p colors) (string, s.Color, s.Color) {
	switch kind {
	case importer.EntryNew:
		return "新增", p.accent, p.soft
	case importer.EntryChanged:
		return "变化", p.accent, p.soft
	case importer.EntrySame:
		return "相同", p.muted, p.paper
	case importer.EntryConflict:
		return "冲突", p.accent, p.soft
	case importer.EntryDuplicate:
		return "跳过", p.muted, p.paper
	default:
		return "", p.muted, p.paper
	}
}

func importBadge(label string, fg, bg s.Color) ui.Element {
	return ui.Row().Style(s.Padding(1, 6), s.Radius(6), s.Background(bg), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(fg), s.SingleLine(true))
	})
}

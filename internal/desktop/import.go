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

type ImportDialog struct {
	host     Host
	win      *mygo.Window
	open     *ui.Signal[bool]
	project  *ui.Signal[string]
	skip     *ui.Signal[bool]
	name     string
	items    []importer.Item
	sheets   []importer.Sheet
	sheet    *ui.Signal[int]
	todoOnly *ui.Signal[bool]
	busy     bool
}

func NewImportDialog(host Host) *ImportDialog {
	return &ImportDialog{host: host, open: ui.NewSignal(false), project: ui.NewSignal(""), skip: ui.NewSignal(true), sheet: ui.NewSignal(0), todoOnly: ui.NewSignal(false)}
}
func (d *ImportDialog) Attach(win *mygo.Window) {
	d.win = win
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if len(e.Paths) != 1 {
			d.host.Report("请每次拖入一份文档")
			return
		}
		d.load(e.Paths[0])
	})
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

func (d *ImportDialog) confirm() {
	items := append([]importer.Item(nil), d.selection()...)
	if len(items) == 0 {
		return
	}
	for i := range items {
		if items[i].ProjectID == missingProject {
			items[i].ProjectID = d.project.Peek()
		}
	}
	data, n, err := importer.Apply(d.host.Snapshot(), items, d.skip.Peek(), time.Now())
	if err != nil {
		d.host.Report(err.Error())
		return
	}
	if n != 0 && !d.host.Commit(data) {
		return
	}
	d.open.Set(false)
	d.host.Report(fmt.Sprintf("已导入 %d 条，跳过 %d 条", n, len(items)-n))
}

func (d *ImportDialog) View() {
	ui.DialogBase(d.open, func(back, panel ui.Element) {
		data := d.host.Snapshot()
		p := floatingColors(data.Settings.Theme == model.ThemeDark, false)
		page := ui.NewSignal(0)
		back.Style(s.Background(s.RGBA(18, 17, 23, .22)))
		panel.Style(s.Width(612), s.Height(418), s.Padding(16, 20), s.Gap(10), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(18), s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: s.RGBA(20, 20, 32, .13)}), ui.Animate(enter), s.Enter(s.Translate(0, 10), s.Scale(.97), s.Opacity(0)), s.Exit(s.Translate(0, 6), s.Scale(.98), s.Opacity(0))).Children(func() {
			ui.Dynamic(func() {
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
				smallButton(proj.Name, fg, bg, func() { d.project.Set(proj.ID) })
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
				smallButton(label, fg, bg, func() { page.Set(0); d.todoOnly.Set(i == 1) })
			}
		}
	})
	const perPage = 6
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Radius(11), s.Background(p.surface), s.Padding(6, 10)).Children(func() {
		ui.Dynamic(func() {
			start := page.Get() * perPage
			selected := d.project.Get()
			if len(d.sheets) > 0 && d.sheets[d.sheet.Get()].Err != nil {
				ui.Text(d.sheets[d.sheet.Get()].Err.Error()).Style(s.FontSize(12), s.TextColor(p.accent))
				return
			}
			if start >= len(items) {
				return
			}
			for _, item := range items[start:min(len(items), start+perPage)] {
				project := item.ProjectID
				if project == missingProject {
					project = selected
				}
				name := data.ProjectName(project)
				if name == "" {
					name = "未知项目：" + project
				}
				fg := p.ink
				label := item.Title
				if item.Status == model.StatusDone {
					label = "✓  " + label
					fg = p.success
				}
				due := ""
				if item.DueAt != nil {
					due = time.UnixMilli(*item.DueAt).Format("01/02 15:04")
				}
				ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center), s.Gap(8)).Children(func() {
					if item.SourceStatus != "" {
						ui.Text(item.SourceStatus).Style(s.Width(66), s.NoShrink(true), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(fg), s.FontSize(11))
					}
					ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(12.5), s.TextColor(fg))
					ui.Text(due).Style(s.TextColor(p.muted), s.FontSize(11))
					ui.Text(name+" · "+item.Type.Label()).Style(s.MaxWidth(160), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(p.muted), s.FontSize(11))
				})
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			prefix := "○  "
			if d.skip.Get() {
				prefix = "✓  "
			}
			smallButton(prefix+"自动跳过重复标题", p.accent, p.soft, func() { d.skip.Set(!d.skip.Peek()) })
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

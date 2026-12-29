package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

var developmentStages = []model.Stage{model.StageTodo, model.StageDoing, model.StageVerify}

func (a *App) selectedIDs() []string {
	var ids []string
	for _, t := range a.listPage().items {
		if a.selected[t.ID] {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) != len(a.selected) {
		a.showToast("列表已更新，请重新选择")
		return nil
	}
	return ids
}

func (a *App) showVersion(projectID, version string, done bool) {
	if _, ok := a.data.ProjectByID(projectID); !ok {
		return
	}
	a.releasesOpen.Set(false)
	a.searchSig.Set("")
	a.query = ""
	a.typeFilter = model.TypeAll
	kind := model.ViewProject
	if done {
		kind = model.ViewDone
	}
	a.selectView(kind, projectID)
	a.versionProject = projectID
	a.versionFilter = version
	a.collapsed = [model.TodoGroupCount]bool{}
	a.invalidate()
}

func (a *App) openPlan(ids []string) {
	if len(ids) == 0 {
		return
	}
	a.planIDs = ids
	a.planOpen.Set(true)
}

func (a *App) planDialog() {
	ui.DialogBase(a.planOpen, func(back, panel ui.Element) {
		ids := a.planIDs
		if len(ids) == 0 {
			return
		}
		first, ok := a.data.TaskByID(ids[0])
		if !ok {
			return
		}
		p := a.pal
		pid := first.ProjectID
		initial := first.Version
		for _, id := range ids {
			if t, ok := a.data.TaskByID(id); !ok || t.ProjectID != pid || t.Version != initial {
				initial = ""
				break
			}
		}
		value := ui.NewSignal(initial)
		errText := ui.NewSignal("")
		assign := func(version string) {
			v := strings.TrimSpace(version)
			if strings.ContainsAny(v, "\x00\r\n") || len([]rune(v)) > 64 {
				errText.Set("请填写 64 字以内的单行版本号")
				return
			}
			d := a.data.Clone()
			resolved := make(map[string]string)
			for _, id := range ids {
				t, ok := d.TaskByID(id)
				if !ok {
					errText.Set("选择的需求已变更，请重新选择")
					return
				}
				version, known := resolved[t.ProjectID]
				if !known {
					version = a.data.ResolveVersion(t.ProjectID, v)
					resolved[t.ProjectID] = version
				}
				if r, ok := d.ReleaseFor(t.ProjectID, version); ok && r.PublishedAt != 0 && t.Version != version {
					errText.Set(version + " 已发布，请选择新版本")
					return
				}
				t.Version = version
			}
			if !a.Commit(d) {
				errText.Set("保存失败，请检查本地数据文件")
				return
			}
			a.clearSelection()
			a.planOpen.Set(false)
			a.invalidate()
		}
		save := func() {
			if strings.TrimSpace(value.Peek()) == "" {
				errText.Set("请填写版本号，或选择「移至未排期」")
				return
			}
			assign(value.Peek())
		}
		back.Style(s.Background(s.RGBA(14, 12, 20, .22)))
		panel.Label("安排版本").Style(s.Width(380), s.Padding(20), s.Radius(18), s.Gap(13), s.Background(p.paper), s.Shadow(p.popShadow), ui.Animate(detailPanelMotion), s.Enter(s.Translate(0, 6), s.Opacity(0))).Children(func() {
			ui.Text(fmt.Sprintf("安排版本 · %d 条需求", len(ids))).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(p.ink))
			in := ui.TextInput(value).Placeholder("输入新版本，或选择下方版本，如 v0.8.0").OnSubmit(save)
			in.Label("目标版本").Style(s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Radius(9), s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line), s.Focused(s.BorderColor(p.accent)), s.FontSize(13), s.TextColor(p.ink))
			var versions []string
			for _, v := range a.data.VersionsFor(pid) {
				if r, _ := a.data.ReleaseFor(pid, v); r.PublishedAt == 0 {
					versions = append(versions, v)
				}
			}
			if len(versions) > 0 {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(116)).Children(func() {
					for _, v := range versions {
						motionButton().Label("选择版本："+v).Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Justify(s.Start), s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.surface))).OnClick(func() { value.Set(v); errText.Set("") }).Children(func() { ui.Text(v).Style(s.TextColor(p.accent), s.FontSize(12), s.SingleLine(true), s.Ellipsis("…")) })
					}
				})
			}
			ui.Dynamic(func() {
				if msg := errText.Get(); msg != "" {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(p.danger))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				a.softPillButton("移至未排期", nil, s.Transparent, p.muted, p.hover, p.ink, func() { assign("") })
				ui.Box().Style(s.Grow(1))
				a.softPillButton("取消", nil, p.surface, p.muted, p.hover, p.ink, func() { a.planOpen.Set(false) })
				a.softPillButton("保存版本", nil, p.accentSoft, p.accent, p.hover, p.accent, save)
			})
		})
	})
}

func (a *App) developmentText(ids []string) string {
	d := a.data
	var out strings.Builder
	for _, id := range ids {
		t, ok := d.TaskByID(id)
		if !ok {
			return ""
		}
		proj, _ := d.ProjectByID(t.ProjectID)
		if out.Len() > 0 {
			out.WriteString("\n---\n\n")
		}
		fmt.Fprintf(&out, "## 开发任务：%s\n\n项目：%s\n", t.Title, proj.Name)
		if proj.Path != "" {
			fmt.Fprintf(&out, "项目路径：%s\n", proj.Path)
		}
		fmt.Fprintf(&out, "需求类型：%s\n", t.Type.Label())
		if t.Version != "" {
			fmt.Fprintf(&out, "目标版本：%s\n", t.Version)
		}
		if !t.IsDone() {
			fmt.Fprintf(&out, "当前阶段：%s\n", t.Stage.Label())
		}
		if strings.TrimSpace(t.Note) != "" {
			fmt.Fprintf(&out, "\n### 备注与实现思路\n\n%s\n", strings.TrimSpace(t.Note))
		}
		if len(t.Links) > 0 {
			out.WriteString("\n### 关联资料\n\n")
			for _, link := range t.Links {
				if strings.HasPrefix(link, workAssetsDir+"/") {
					if abs, err := a.resolveWorkPath(link); err == nil {
						link = abs
					}
				}
				fmt.Fprintf(&out, "- %s\n", link)
			}
		}
		if len(t.Subtasks) > 0 {
			out.WriteString("\n### 验收清单\n\n")
			for _, sub := range t.Subtasks {
				mark := " "
				if sub.Done {
					mark = "x"
				}
				fmt.Fprintf(&out, "- [%s] %s\n", mark, sub.Title)
			}
		}
	}
	return strings.TrimSpace(out.String())
}

func (a *App) copyDevelopment(ids []string) {
	text := a.developmentText(ids)
	if text == "" || a.ctx == nil {
		return
	}
	a.ctx.WriteClipboard(text)
	a.showToast(fmt.Sprintf("已复制 %d 条开发任务 · 含备注与关联资料", len(ids)))
}

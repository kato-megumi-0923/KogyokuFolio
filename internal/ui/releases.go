package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
)

// 版本管理对话框专用图标（复用的通用图标仍使用 icons.go 中的 iconCopy / iconCheck 等）。
var (
	releaseIconRocket  = icon.Must("rocket")
	releaseIconPlus    = icon.Must("plus")
	releaseIconArchive = icon.Must("archive")
	releaseIconFolder  = icon.Must("folder-git-2")
	releaseIconShield  = icon.Must("shield-check")
	releaseIconList    = icon.Must("list-checks")
	releaseIconCarry   = icon.Must("corner-up-right")
)

// 提示条语义。
const (
	relNoticeNone = iota
	relNoticeOK
	relNoticeWarn
	relNoticeErr
)

// releaseNotice 是版本管理对话框底部的内联提示（复制成功、发布结果或校验错误）。
type releaseNotice struct {
	Text string
	Kind int
}

// releaseState 是对话框打开期间存在的局部信号集合；关闭后自动丢弃，重新打开时回到默认选中。
type releaseState struct {
	selected     *ui.Signal[string]
	creating     *ui.Signal[bool]
	newDraft     *ui.Signal[string]
	newErr       *ui.Signal[string]
	publishing   *ui.Signal[bool]
	publishDraft *ui.Signal[string]
	publishErr   *ui.Signal[string]
	pathEditing  *ui.Signal[bool]
	pathDraft    *ui.Signal[string]
	notice       *ui.Signal[releaseNotice]
}

func newReleaseState(selected, path string) *releaseState {
	return &releaseState{
		selected:     ui.NewSignal(selected),
		creating:     ui.NewSignal(false),
		newDraft:     ui.NewSignal(""),
		newErr:       ui.NewSignal(""),
		publishing:   ui.NewSignal(false),
		publishDraft: ui.NewSignal(""),
		publishErr:   ui.NewSignal(""),
		pathEditing:  ui.NewSignal(false),
		pathDraft:    ui.NewSignal(path),
		notice:       ui.NewSignal(releaseNotice{}),
	}
}

// releaseRow 是左侧版本列表中的一行汇总。
type releaseRow struct {
	Version     string
	PublishedAt int64
	Done        int
	Total       int
	Registered  bool
}

// releaseRowsFor 把项目的全部已知版本拆分为「待发布」（按版本号从新到旧）与「已发布」（按归档时间从新到旧）。
func releaseRowsFor(d *model.Data, projectID string) (planned, published []releaseRow) {
	if d == nil {
		return nil, nil
	}
	for _, v := range d.VersionsFor(projectID) {
		done, total := d.VersionProgress(projectID, v)
		rel, ok := d.ReleaseFor(projectID, v)
		row := releaseRow{Version: v, Done: done, Total: total, Registered: ok}
		if ok && rel.PublishedAt > 0 {
			row.PublishedAt = rel.PublishedAt
			published = append(published, row)
		} else {
			planned = append(planned, row)
		}
	}
	sort.SliceStable(published, func(i, j int) bool {
		if published[i].PublishedAt != published[j].PublishedAt {
			return published[i].PublishedAt > published[j].PublishedAt
		}
		if c := model.CompareVersions(published[i].Version, published[j].Version); c != 0 {
			return c > 0
		}
		return published[i].Version > published[j].Version
	})
	return planned, published
}

// releaseDefaultVersion 返回打开对话框或切换项目时的默认选中项：最新的待发布版本，其次是已发布版本，最后是未排期。
func releaseDefaultVersion(planned, published []releaseRow) string {
	if len(planned) > 0 {
		return planned[0].Version
	}
	if len(published) > 0 {
		return published[0].Version
	}
	return ""
}

// releaseResolveVersion 把信号中的选中值校正为当前仍存在的版本；空字符串表示未排期。
func releaseResolveVersion(want string, planned, published []releaseRow) string {
	if want == "" {
		return ""
	}
	for _, r := range planned {
		if r.Version == want {
			return want
		}
	}
	for _, r := range published {
		if r.Version == want {
			return want
		}
	}
	return releaseDefaultVersion(planned, published)
}

// releaseSuggestVersion 为新版本输入框给出一个尚未占用的建议版本号。
func releaseSuggestVersion(d *model.Data, projectID string) string {
	versions := d.VersionsFor(projectID)
	if len(versions) == 0 {
		return "v1.0.0"
	}
	return model.NextVersion(versions, versions[0])
}

// releaseDisplayText 返回进入公告的公开文案：优先 ReleaseNote，否则回退标题；绝不读取私有备注。
func releaseDisplayText(t model.Task) (text string, custom bool) {
	if note := strings.Join(strings.Fields(t.ReleaseNote), " "); note != "" {
		return note, true
	}
	return strings.Join(strings.Fields(t.Title), " "), false
}

// releaseCarryTargetError 校验顺延目标版本；返回空字符串表示合法。
func releaseCarryTargetError(d *model.Data, projectID, from, target string) string {
	to := model.NormalizeVersion(target)
	if to == "" {
		return "请填写顺延目标版本"
	}
	if d == nil {
		return "数据为空"
	}
	from = model.NormalizeVersion(from)
	if to == from || model.CompareVersions(to, from) <= 0 {
		return "顺延版本应高于当前版本 " + from
	}
	if rel, ok := d.ReleaseFor(projectID, to); ok && rel.PublishedAt > 0 {
		return "不能顺延到已发布版本 " + to
	}
	return ""
}

// openReleases 打开版本管理对话框；若尚未指定或指定的项目已不存在，则回退到当前视图所在项目或第一个项目。
func (a *App) openReleases() {
	if a.data == nil || len(a.data.Projects) == 0 || a.releasesOpen == nil {
		return
	}
	if a.versionProject != "" {
		a.releaseProject = a.versionProject
	} else if a.viewKind == model.ViewProject {
		a.releaseProject = a.projectID
	}
	if _, ok := a.data.ProjectByID(a.releaseProject); !ok {
		pid := ""
		if _, ok := a.data.ProjectByID(a.projectID); ok {
			pid = a.projectID
		}
		if pid == "" {
			if _, ok := a.data.ProjectByID(a.versionProject); ok {
				pid = a.versionProject
			}
		}
		if pid == "" {
			if _, ok := a.data.ProjectByID(a.composerProject); ok {
				pid = a.composerProject
			}
		}
		if pid == "" {
			pid = a.data.Projects[0].ID
		}
		a.releaseProject = pid
	}
	a.closePopovers()
	a.releasesOpen.Set(true)
}

// releasesDialog 是常驻根视图的原生版本管理对话框：按项目管理版本、查看任务进度、发布归档与复制公告。
func (a *App) releasesDialog() {
	if a.releasesOpen == nil {
		return
	}
	ui.DialogBase(a.releasesOpen, func(back, panel ui.Element) {
		a.releaseDialogBody(back, panel)
	})
}

// releaseDialogBody 在每次打开时构建对话框内容；局部信号随关闭一起释放。
func (a *App) releaseDialogBody(back, panel ui.Element) {
	p := a.pal
	dim := s.RGBA(22, 20, 32, .16)
	if a.dark {
		dim = s.RGBA(0, 0, 0, .38)
	}
	back.Style(s.Background(dim), ui.Animate(detailBackdropMotion), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
	if a.data == nil || len(a.data.Projects) == 0 {
		return
	}
	pid := a.releaseProject
	if _, ok := a.data.ProjectByID(pid); !ok {
		pid = a.data.Projects[0].ID
		a.releaseProject = pid
	}
	planned, published := releaseRowsFor(a.data, pid)
	project, _ := a.data.ProjectByID(pid)
	st := newReleaseState(releaseDefaultVersion(planned, published), project.Path)
	if pid == a.versionProject {
		st.selected.Set(a.versionFilter)
	}

	panel.Label("版本管理").Style(
		s.Width(840), s.MaxWidth(s.Percent(94)), s.Height(s.Percent(90)), s.MaxHeight(640),
		s.Padding(16, 18, 14, 18), s.Gap(10), s.Radius(20), s.BorderWidth(1), s.Overflow(s.Clip),
		s.Background(p.paper), s.BorderColor(p.lineSubtle), s.Shadow(p.popShadow),
		ui.Animate(detailPanelMotion), s.Enter(s.Opacity(0), s.Translate(0, 10), s.Scale(.975)),
		s.Exit(s.Opacity(0), s.Translate(0, 6), s.Scale(.985)),
	).Children(func() {
		// 1. 头部：标题 + 项目胶囊 + 关闭。
		ui.Dynamic(func() {
			_ = a.rev.Get()
			a.releaseHeader(st)
		})
		// 2. 项目路径条（供智能体定位仓库）。
		a.releasePathBar(st)
		// 3. 细分隔线。
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.lineSubtle), s.NoShrink(true))
		// 4. 主体：左侧版本列表 + 右侧版本详情 / 新建 / 发布。
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				_ = a.rev.Get()
				_ = a.dark
				want := st.selected.Get()
				creating := st.creating.Get()
				livePID := a.releaseProject
				plannedNow, publishedNow := releaseRowsFor(a.data, livePID)
				sel := releaseResolveVersion(want, plannedNow, publishedNow)
				a.releaseLeftPane(st, livePID, plannedNow, publishedNow, sel, creating)
			})
			ui.Dynamic(func() {
				_ = a.rev.Get()
				_ = a.dark
				want := st.selected.Get()
				creating := st.creating.Get()
				publishing := st.publishing.Get()
				livePID := a.releaseProject
				plannedNow, publishedNow := releaseRowsFor(a.data, livePID)
				sel := releaseResolveVersion(want, plannedNow, publishedNow)
				switch {
				case creating:
					a.releaseCreatePane(st, livePID)
				case publishing && sel != "":
					a.releasePublishPane(st, livePID, sel)
				default:
					a.releaseDetailPane(st, livePID, sel)
				}
			})
		})
	})
}

// releaseHeader 渲染标题行：左侧图标与标题，中间项目切换胶囊，右侧关闭按钮。
func (a *App) releaseHeader(st *releaseState) {
	p := a.pal
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Box().Style(
			s.Width(28), s.Height(28), s.Radius(9), s.NoShrink(true),
			s.Background(p.accentSoft), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(releaseIconRocket).Style(s.Width(15), s.Height(15), s.TextColor(p.accent))
		})
		ui.Text("版本管理").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))

		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			for _, raw := range a.data.Projects {
				project := raw
				active := project.ID == a.releaseProject
				hover := ui.NewSignal(false)
				bg, edge, fg := p.surface, s.Transparent, p.muted
				weight := s.Medium
				if active {
					bg, edge, fg, weight = p.accentSoft, p.accent.Alpha(.35), p.accent, s.Bold
				}
				pill := motionPillButton().Key("rel-project-"+project.ID).Label("项目："+project.Name).Style(
					s.Height(26), s.Padding(0, 10), s.Radius(radiusPill), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
					s.BorderWidth(1), s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if active {
							return s.Of(s.Background(bg), s.BorderColor(edge))
						}
						if hover.Get() {
							return s.Of(s.Background(p.hover), s.BorderColor(p.line), s.TextColor(p.ink))
						}
						return s.Of(s.Background(bg), s.BorderColor(edge))
					}),
				)
				pill.OnHover(hover.Set)
				pill.Children(func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(a.projectColor(project.ID)))
					ui.Text(project.Name).Style(
						s.FontSize(11.5), s.FontWeight(weight), s.NoWrap(true),
						s.TextColor(fg),
					)
				})
				pill.Tooltip("切换到项目：" + project.Name)
				pill.OnClick(func() {
					if project.ID == a.releaseProject {
						return
					}
					a.releaseProject = project.ID
					nextPlanned, nextPublished := releaseRowsFor(a.data, project.ID)
					st.selected.Set(releaseDefaultVersion(nextPlanned, nextPublished))
					st.creating.Set(false)
					st.publishing.Set(false)
					st.newErr.Set("")
					st.publishErr.Set("")
					st.notice.Set(releaseNotice{})
					st.pathEditing.Set(false)
					st.pathDraft.Set(project.Path)
					a.invalidate()
				})
			}
		})

		motionButton().Key("rel-close").Label("关闭版本管理").Style(
			s.Width(28), s.Height(28), s.Radius(14), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent),
			s.Hover(s.Background(p.surface)), s.Cursor(s.CursorPointer),
		).Children(func() {
			ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(p.muted))
		}).Tooltip("关闭（Esc）").OnClick(func() { a.releasesOpen.Set(false) })
	})
}

// releasePathBar 渲染项目路径条：展示、复制、编辑并持久化 Project.Path，供智能体定位仓库。
func (a *App) releasePathBar(st *releaseState) {
	ui.Dynamic(func() {
		_ = a.rev.Get()
		_ = a.dark
		p := a.pal
		pid := a.releaseProject
		project, ok := a.data.ProjectByID(pid)
		if !ok {
			return
		}
		path := strings.TrimSpace(project.Path)
		save := func() {
			livePID := a.releaseProject
			next := a.data.Clone()
			idx := -1
			for i := range next.Projects {
				if next.Projects[i].ID == livePID {
					idx = i
					break
				}
			}
			if idx < 0 {
				return
			}
			cleaned := model.NormalizeProjectPath(st.pathDraft.Peek())
			st.pathDraft.Set(cleaned)
			if next.Projects[idx].Path == cleaned {
				st.pathEditing.Set(false)
				return
			}
			next.Projects[idx].Path = cleaned
			if !a.Commit(next) {
				st.notice.Set(releaseNotice{Text: "项目路径保存失败", Kind: relNoticeErr})
				return
			}
			st.pathEditing.Set(false)
			st.notice.Set(releaseNotice{})
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Gap(6),
			s.Padding(0, 8), s.Radius(8), s.Background(p.canvas),
			s.BorderWidth(1), s.BorderColor(p.lineSubtle),
		).Children(func() {
			ui.Icon(releaseIconFolder).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(p.muted))
			ui.Show(st.pathEditing,
				func() {
					field := ui.TextInputBase(st.pathDraft).Placeholder(`例如 D:\Code\KogyokuFolio`)
					field.Label("项目路径").Style(
						s.Grow(1), s.MinWidth(0), s.Height(24), s.Padding(0, 8), s.Radius(6),
						s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.line),
						s.Focused(s.BorderColor(p.accent)), s.FontSize(11.5), s.TextColor(p.ink),
					)
					field.OnSubmit(save)
					field.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEscape {
							st.pathEditing.Set(false)
							return true
						}
						return false
					})
					a.primarySmallButton("保存路径", save)
					a.releaseSmallButton("取消路径", func() { st.pathEditing.Set(false) })
				},
				func() {
					text, fg, weight := path, p.ink, s.Medium
					tip := path
					if text == "" {
						text = "未设置项目路径（用于智能体定位仓库与改动）"
						fg, weight = p.muted, s.Regular
						tip = "设置项目路径后，智能体可直接定位本地仓库；路径只保存在本地数据文件中。"
					}
					ui.Text(text).Style(
						s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
						s.FontSize(11.5), s.FontWeight(weight), s.TextColor(fg),
					).Tooltip(tip)
					if path != "" {
						a.releaseSmallButton("复制路径", func() {
							a.copyReleaseText(path)
							st.notice.Set(releaseNotice{Text: "已复制项目路径", Kind: relNoticeOK})
						})
					}
					label := "设置路径"
					if path != "" {
						label = "修改路径"
					}
					a.releaseSmallButton(label, func() {
						st.pathDraft.Set(path)
						st.pathEditing.Set(true)
						st.notice.Set(releaseNotice{})
					})
				},
			)
		})
	})
}

// releaseSmallButton 是对话框内高度 24 的浅底小胶囊按钮，悬停时文字转为玫红。
func (a *App) releaseSmallButton(label string, onClick func()) ui.Element {
	p := a.pal
	hover := ui.NewSignal(false)
	b := motionPillButton().Label(label).Style(
		s.Height(24), s.Padding(0, 9), s.Radius(radiusPill), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if hover.Get() {
				return s.Of(s.Background(p.hover), s.TextColor(p.accent))
			}
			return s.Of(s.Background(p.surface), s.TextColor(p.ink))
		}),
	)
	b.OnHover(hover.Set)
	b.Children(func() {
		ui.Text(label).Style(
			s.FontSize(11), s.FontWeight(s.Semibold), s.NoWrap(true),
			s.Dynamic(func() s.Attr {
				if hover.Get() {
					return s.TextColor(p.accent)
				}
				return s.TextColor(p.ink)
			}),
		)
	})
	b.OnClick(onClick)
	return b
}

// releaseLeftPane 是左侧版本导航：待发布、已发布与未排期分组，带进度条与新建入口。
func (a *App) releaseLeftPane(st *releaseState, pid string, planned, published []releaseRow, sel string, creating bool) {
	p := a.pal
	unscheduled := len(a.data.VersionTasks(pid, ""))
	ui.Column().Style(
		s.Width(188), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0),
		s.Padding(10), s.Gap(8), s.Radius(radiusCard),
		s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.lineSubtle),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Icon(releaseIconList).Style(s.Width(13), s.Height(13), s.TextColor(p.muted))
				ui.Text("版本").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
			})
			hover := ui.NewSignal(false)
			newBtn := motionPillButton().Key("rel-new-version").Label("新建版本").Style(
				s.Height(24), s.Padding(0, 9), s.Radius(radiusPill), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(3), s.Cursor(s.CursorPointer),
				s.BorderWidth(1),
				s.Dynamic(func() s.Attr {
					bg := p.accentSoft
					edge := s.Transparent
					if hover.Get() {
						edge = p.accent.Alpha(.35)
					}
					if creating {
						bg = p.hover
					}
					return s.Of(s.Background(bg), s.BorderColor(edge))
				}),
			)
			newBtn.OnHover(hover.Set)
			newBtn.Children(func() {
				ui.Icon(releaseIconPlus).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.TextColor(p.accent))
				ui.Text("新建").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(p.accent), s.NoWrap(true))
			})
			newBtn.Tooltip("新建版本")
			newBtn.OnClick(func() {
				if st.creating.Peek() {
					st.creating.Set(false)
					st.newErr.Set("")
					return
				}
				st.publishing.Set(false)
				st.publishErr.Set("")
				st.newErr.Set("")
				st.notice.Set(releaseNotice{})
				st.newDraft.Set(releaseSuggestVersion(a.data, a.releaseProject))
				st.creating.Set(true)
			})
		})

		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(0, 0, 4, 0)).Children(func() {
				if len(planned) == 0 && len(published) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(6, 4), s.Gap(3)).Children(func() {
						ui.Text("还没有版本").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(p.ink))
						ui.Text("点击「新建」登记版本，或直接在需求详情中填写版本号。").Style(s.FontSize(10.5), s.TextColor(p.muted), s.LineHeight(1.55))
					})
				}
				if len(planned) > 0 {
					a.releaseSectionTitle("待发布", fmt.Sprintf("%d 个版本", len(planned)))
					for _, row := range planned {
						a.releaseSideCard(st, row, row.Version == sel, false)
					}
				}
				if len(published) > 0 {
					a.releaseSectionTitle("已发布", fmt.Sprintf("%d 个版本", len(published)))
					for _, row := range published {
						a.releaseSideCard(st, row, row.Version == sel, true)
					}
				}
				a.releaseSectionTitle("未排期", fmt.Sprintf("%d 条", unscheduled))
				done, total := a.data.VersionProgress(pid, "")
				a.releaseUnscheduledCard(st, done, total, sel == "")
			})
		})
	})
}

// releaseSectionTitle 是左侧分组标题：名称在左、数量在右。
func (a *App) releaseSectionTitle(title, trailing string) {
	p := a.pal
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 4, 0, 4), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(p.muted), s.NoWrap(true), s.LetterSpacing(0.3))
		ui.Text(trailing).Style(s.FontSize(10.5), s.TextColor(p.muted), s.NoWrap(true))
	})
}

// releaseSideCard 是左侧可点击的版本卡片：版本号 + 状态标签 + 进度条 + 完成计数。
func (a *App) releaseSideCard(st *releaseState, row releaseRow, selected, isPublished bool) {
	p := a.pal
	hover := ui.NewSignal(false)
	card := motionButton().Key("rel-version-"+row.Version).Label("选择版本 "+row.Version).Style(
		s.Width(s.Fill), s.Padding(8, 8, 8, 9), s.Radius(9), s.Cursor(s.CursorPointer),
		s.BorderWidth(1), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			switch {
			case selected:
				return s.Of(s.Background(p.accentSoft), s.BorderColor(p.accent.Alpha(.42)))
			case hover.Get():
				return s.Of(s.Background(p.hover), s.BorderColor(s.Transparent))
			default:
				return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent))
			}
		}),
	)
	card.OnHover(hover.Set)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).Children(func() {
				fg := p.ink
				weight := s.Semibold
				if selected {
					fg = p.accent
					weight = s.Bold
				}
				ui.Text(row.Version).Style(
					s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.NoWrap(true),
					s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg),
				)
				tagText, tagBg, tagFg := "待发布", p.paper, p.muted
				if isPublished {
					tagText, tagBg, tagFg = "已发布", p.successSoft, p.success
				}
				ui.Text(tagText).Style(
					s.Padding(1, 5), s.Radius(radiusPill), s.Background(tagBg), s.NoShrink(true),
					s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(tagFg), s.NoWrap(true), s.LineHeight(1.35),
				)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				fill := p.accent
				if isPublished {
					fill = p.success
				}
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					releaseProgressBar(p, row.Done, row.Total, fill, 4)
				})
				ui.Text(releaseCountLabel(row.Done, row.Total)).Style(
					s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(p.muted), s.NoWrap(true),
				)
			})
		})
	})
	card.Tooltip(row.Version + " · " + releaseCountLabel(row.Done, row.Total))
	card.OnClick(func() {
		st.selected.Set(row.Version)
		st.creating.Set(false)
		st.publishing.Set(false)
		st.newErr.Set("")
		st.publishErr.Set("")
		st.notice.Set(releaseNotice{})
	})
}

// releaseUnscheduledCard 是左侧的「未排期」入口。
func (a *App) releaseUnscheduledCard(st *releaseState, done, total int, selected bool) {
	p := a.pal
	hover := ui.NewSignal(false)
	card := motionButton().Key("rel-version-unscheduled").Label(fmt.Sprintf("选择未排期（%d 条）", total)).Style(
		s.Width(s.Fill), s.Padding(8, 8, 8, 9), s.Radius(9), s.Cursor(s.CursorPointer),
		s.BorderWidth(1), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			switch {
			case selected:
				return s.Of(s.Background(p.accentSoft), s.BorderColor(p.accent.Alpha(.42)))
			case hover.Get():
				return s.Of(s.Background(p.hover), s.BorderColor(s.Transparent))
			default:
				return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent))
			}
		}),
	)
	card.OnHover(hover.Set)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			fg, weight := p.ink, s.Semibold
			if selected {
				fg, weight = p.accent, s.Bold
			}
			ui.Text("未排期").Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					releaseProgressBar(p, done, total, p.muted, 4)
				})
				ui.Text(releaseCountLabel(done, total)).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(p.muted), s.NoWrap(true))
			})
		})
	})
	card.Tooltip(fmt.Sprintf("未排期需求 · %d 条", total))
	card.OnClick(func() {
		st.selected.Set("")
		st.creating.Set(false)
		st.publishing.Set(false)
		st.newErr.Set("")
		st.publishErr.Set("")
		st.notice.Set(releaseNotice{})
	})
}

// releaseCountLabel 把完成进度压缩为「2/5」（空版本显示「0 条」）。
func releaseCountLabel(done, total int) string {
	if total == 0 {
		return "0 条"
	}
	return fmt.Sprintf("%d/%d", done, total)
}

// releaseProgressBar 是高度可调的圆角进度条，按完成比例填充。
func releaseProgressBar(p palette, done, total int, fill s.Color, height float32) ui.Element {
	pct := float32(0)
	if total > 0 {
		pct = float32(done) * 100 / float32(total)
	}
	return ui.Box().Style(s.Width(s.Fill), s.Height(height), s.Radius(radiusPill), s.Background(p.line), s.Overflow(s.Clip)).Children(func() {
		if pct > 0 {
			ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(pct)), s.Radius(radiusPill), s.Background(fill))
		}
	})
}

// releaseDetailPane 是右侧的版本详情：状态、进度、已完成 / 未完成任务列表与底部操作。
func (a *App) releaseDetailPane(st *releaseState, pid, ver string) {
	p := a.pal
	isUnscheduled := ver == ""
	var row releaseRow
	isPublished := false
	found := isUnscheduled
	if !isUnscheduled {
		planned, published := releaseRowsFor(a.data, pid)
		for _, r := range planned {
			if r.Version == ver {
				row, found = r, true
			}
		}
		for _, r := range published {
			if r.Version == ver {
				row, isPublished, found = r, true, true
			}
		}
	}
	tasks := a.data.VersionTasks(pid, ver)
	doneTasks := make([]model.Task, 0, len(tasks))
	todoTasks := make([]model.Task, 0, len(tasks))
	for _, t := range tasks {
		if t.IsDone() {
			doneTasks = append(doneTasks, t)
		} else {
			todoTasks = append(todoTasks, t)
		}
	}
	done, total := row.Done, row.Total
	if isUnscheduled || !found {
		done, total = len(doneTasks), len(tasks)
	}
	pct := 0
	if total > 0 {
		pct = done * 100 / total
	}
	title := ver
	if isUnscheduled {
		title = "未排期需求"
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		// 标题行：版本号 + 状态 + 归档时间。
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true),
				s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(166), s.MinWidth(0),
			)
			switch {
			case isPublished:
				tagEl("已发布", p.successSoft, p.success, nil)
				ui.Text("归档于 "+formatDueDate(time.UnixMilli(row.PublishedAt), a.now())).Style(
					s.FontSize(11.5), s.TextColor(p.muted), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
				)
			case !isUnscheduled:
				tagEl("待发布", p.accentSoft, p.accent, nil)
				ui.Box().Style(s.Grow(1), s.MinWidth(0))
			default:
				tagEl("待安排", p.surface, p.muted, nil)
				ui.Box().Style(s.Grow(1), s.MinWidth(0))
			}
			if !isPublished || len(todoTasks) > 0 {
				a.releaseSmallButton("待办列表", func() { a.showVersion(pid, ver, false) }).Label("查看版本待办").Tooltip("筛选此版本，可直接录入或批量操作")
			}
			if len(doneTasks) > 0 {
				a.releaseSmallButton("已完成列表", func() { a.showVersion(pid, ver, true) }).Label("查看版本已完成")
			}
		})

		// 进度行：进度条 + 完成比例。
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			fill := p.accent
			if isPublished {
				fill = p.success
			}
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				releaseProgressBar(p, done, total, fill, 5)
			})
			ui.Text(fmt.Sprintf("已完成 %d / %d · %d%%", done, total, pct)).Style(
				s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(p.muted), s.NoWrap(true),
			)
		})

		// 状态提示行：未完成顺延预告 / 空版本 / 未排期。
		hint, hintColor := "", p.muted
		switch {
		case isUnscheduled:
			if total == 0 {
				hint = "还没有未排期的需求，所有需求都已安排版本"
			} else {
				hint = "尚未指定版本 · 在需求详情中填写版本后即可参与发布归档"
			}
		case total == 0 && isPublished:
			hint = "已发布 · 没有可复制的更新说明"
		case total == 0:
			hint = "这个版本下还没有需求 · 在需求详情中填写版本号即可归入"
		case !isPublished && len(todoTasks) > 0:
			hint = fmt.Sprintf("未完成 %d 条 · 发布时顺延至 %s", len(todoTasks), a.data.NextVersionFor(pid, ver))
			hintColor = p.warn
		case !isPublished:
			hint = "全部需求已完成，可以发布归档"
			hintColor = p.success
		case len(todoTasks) > 0:
			hint = fmt.Sprintf("仍有 %d 条未完成需求挂在该已发布版本，可顺延到新版本", len(todoTasks))
			hintColor = p.warn
		default:
			hint = "该版本的全部需求均已归档"
			hintColor = p.success
		}
		ui.Text(hint).Style(
			s.Width(s.Fill), s.FontSize(11.5), s.TextColor(hintColor), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"), s.NoShrink(true),
		).Tooltip(hint)

		// 任务列表（可滚动）：已完成在前（进入公告），未完成在后（顺延或排除）。
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(0, 2, 4, 0)).Children(func() {
				switch {
				case total == 0 && isUnscheduled:
					a.releaseEmptyState(iconSpark, "暂无未排期需求", "新录入或未填写版本号的需求会出现在这里。")
				case total == 0 && isPublished:
					a.releaseEmptyState(releaseIconArchive, "这个版本下还没有需求", "版本已归档。新增需求请安排到待发布版本。")
				case total == 0:
					a.releaseEmptyState(releaseIconArchive, "这个版本下还没有需求", "在需求详情里把版本设为 "+ver+"，或从其他版本顺延未完成需求过来。")
				case isUnscheduled:
					if len(todoTasks) > 0 {
						a.releaseGroupHeader(iconTodo, p.muted, "待办", len(todoTasks), "尚未指定版本")
						for _, t := range todoTasks {
							a.releaseTaskRow(t, false, false)
						}
					}
					if len(doneTasks) > 0 {
						a.releaseGroupHeader(iconCheck, p.success, "已完成", len(doneTasks), "不进入任何版本公告")
						for _, t := range doneTasks {
							a.releaseTaskRow(t, false, false)
						}
					}
				default:
					a.releaseGroupHeader(iconCheck, p.success, "已完成", len(doneTasks), "进入发布公告 · 使用发布文案或标题")
					if len(doneTasks) == 0 {
						ui.Text("还没有已完成的需求；把需求勾选完成后才会出现在公告里。").Style(
							s.Padding(2, 2, 4, 4), s.FontSize(11.5), s.TextColor(p.muted), s.LineHeight(1.5),
						)
					} else {
						for _, t := range doneTasks {
							a.releaseTaskRow(t, true, true)
						}
					}
					if len(todoTasks) > 0 {
						rightHint := "发布时顺延 · 不进入公告"
						if isPublished {
							rightHint = "不进入公告"
						}
						a.releaseGroupHeader(iconClock, p.warn, "未完成", len(todoTasks), rightHint)
						for _, t := range todoTasks {
							a.releaseTaskRow(t, false, true)
						}
					}
				}
			})
		})

		// 底部：隐私提示 / 操作反馈 + 操作按钮。
		a.releaseFooter(st, pid, ver, isUnscheduled, isPublished, len(todoTasks))
	})
}

// releaseEmptyState 是任务列表的空状态。
func (a *App) releaseEmptyState(glyph *ui.SVG, title, desc string) {
	p := a.pal
	ui.Column().Style(s.Width(s.Fill), s.Padding(20, 12), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.Radius(17), s.Background(p.canvas), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(glyph).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
		})
		ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(p.ink), s.TextAlign(s.Center))
		ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(p.muted), s.LineHeight(1.55), s.TextAlign(s.Center), s.MaxWidth(300))
	})
}

// releaseGroupHeader 是任务列表的分组小标题。
func (a *App) releaseGroupHeader(glyph *ui.SVG, glyphColor s.Color, label string, count int, hint string) {
	p := a.pal
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5), s.Padding(4, 2, 2, 2), s.NoShrink(true)).Children(func() {
		ui.Icon(glyph).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(glyphColor))
		ui.Text(fmt.Sprintf("%s · %d", label, count)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
		ui.Box().Style(s.Grow(1), s.MinWidth(0))
		ui.Text(hint).Style(s.FontSize(10.5), s.TextColor(p.muted), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"))
	})
}

// releaseTaskRow 是只读需求行：已完成且属于版本时展示公开文案（ReleaseNote 优先，带「自定义文案」标记）；
// 其他情况只展示标题，避免把发布文案误当成未完成内容，也绝不展示私有备注。
func (a *App) releaseTaskRow(t model.Task, public, inVersion bool) {
	p := a.pal
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(6, 8), s.Radius(8), s.Gap(6), s.Align(s.Center),
		s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.lineSubtle),
	).Children(func() {
		bg, fg := a.typeColors(t.Type)
		tagEl(t.Type.Label(), bg, fg, nil)
		if public {
			text, custom := releaseDisplayText(t)
			if text == "" {
				text = t.Title
			}
			ui.Text(text).Style(
				s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium),
				s.TextColor(p.ink), s.LineHeight(1.45), s.Wrap(true),
			)
			if custom {
				badge := tagEl("自定义文案", p.accentSoft, p.accent, nil)
				badge.Tooltip("已使用发布文案 · 原标题：" + t.Title)
			}
			return
		}
		ui.Text(t.Title).Style(
			s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium),
			s.TextColor(p.ink), s.LineHeight(1.45),
		)
		if inVersion && t.Stage != model.StageTodo {
			tagEl(t.Stage.Label(), p.warnSoft, p.warn, nil)
		}
	})
}

// releaseFooter 渲染版本详情底部：默认展示隐私提示，操作后展示内联反馈，以及复制 / 发布按钮。
func (a *App) releaseFooter(st *releaseState, pid, ver string, isUnscheduled, isPublished bool, pending int) {
	ui.Dynamic(func() {
		p := a.pal
		note := st.notice.Get()
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
			noticeRow := func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(16), s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
					if note.Text == "" {
						ui.Icon(releaseIconShield).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(p.muted))
						ui.Text("公告仅使用发布文案或标题，不会导出私有备注").Style(
							s.Grow(1), s.MinWidth(0), s.FontSize(10.5), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.NoWrap(true),
						)
						return
					}
					fg := p.ink
					switch note.Kind {
					case relNoticeOK:
						fg = p.success
					case relNoticeWarn:
						fg = p.warn
					case relNoticeErr:
						fg = p.danger
					}
					if note.Kind == relNoticeOK {
						ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(fg))
					}
					ui.Text(note.Text).Style(
						s.Grow(1), s.MinWidth(0), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(fg),
						s.SingleLine(true), s.Ellipsis("…"), s.NoWrap(true),
					).Tooltip(note.Text)
				})
			}

			if isUnscheduled {
				if note.Text != "" {
					noticeRow()
				}
				ui.Row().Style(s.Width(s.Fill), s.Height(16), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					ui.Icon(releaseIconShield).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(p.muted))
					ui.Text("未排期需求不参与发布归档 · 先在需求详情中为它们填写版本号").Style(
						s.FontSize(11), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0),
					)
				})
				return
			}
			noticeRow()

			hasNotes := len(a.data.ReleaseSections(pid, ver)) > 0
			copyFg := p.ink
			if !hasNotes {
				copyFg = p.muted.Alpha(.62)
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				gh := a.softPillButton("复制 GitHub Markdown", iconCopy, p.surface, copyFg, p.hover, p.accent, func() {
					text := a.data.GitHubMarkdown(a.releaseProject, ver)
					if text == "" {
						st.notice.Set(releaseNotice{Text: "该版本还没有已完成的需求，暂时没有可复制的公告", Kind: relNoticeWarn})
						return
					}
					a.copyReleaseText(text)
					st.notice.Set(releaseNotice{Text: "已复制 GitHub Markdown 到剪贴板", Kind: relNoticeOK})
				})
				gh.Tooltip("按类型分组，仅包含已完成需求；支持 ReleaseNote 发布文案，不含私有备注")
				qq := a.softPillButton("复制 QQ 简洁公告", iconCopy, p.surface, copyFg, p.hover, p.accent, func() {
					text := a.data.QQAnnouncement(a.releaseProject, ver)
					if text == "" {
						st.notice.Set(releaseNotice{Text: "该版本还没有已完成的需求，暂时没有可复制的公告", Kind: relNoticeWarn})
						return
					}
					a.copyReleaseText(text)
					st.notice.Set(releaseNotice{Text: "已复制 QQ 简洁公告到剪贴板", Kind: relNoticeOK})
				})
				qq.Tooltip("纯文本简洁公告，按类型分组，仅包含已完成需求")
				ui.Box().Style(s.Grow(1), s.MinWidth(0))
				switch {
				case !isPublished:
					openPublish := func() {
						st.notice.Set(releaseNotice{})
						st.creating.Set(false)
						st.newErr.Set("")
						st.publishing.Set(false)
						st.publishErr.Set("")
						st.publishDraft.Set(a.data.NextVersionFor(a.releaseProject, ver))
						st.publishing.Set(true)
					}
					btn := a.primaryButton("发布归档", openPublish)
					btn.Label("发布归档 " + ver)
					if pending > 0 {
						btn.Tooltip(fmt.Sprintf("归档已完成需求，并把 %d 条未完成需求顺延到 %s", pending, a.data.NextVersionFor(a.releaseProject, ver)))
					} else {
						btn.Tooltip("归档该版本并记录发布时间")
					}
				case pending > 0:
					btn := a.primaryButton("顺延未完成", func() {
						st.notice.Set(releaseNotice{})
						st.creating.Set(false)
						st.newErr.Set("")
						st.publishing.Set(false)
						st.publishErr.Set("")
						st.publishDraft.Set(a.data.NextVersionFor(a.releaseProject, ver))
						st.publishing.Set(true)
					})
					btn.Tooltip(fmt.Sprintf("把仍挂在已发布版本的 %d 条未完成需求顺延到新版本", pending))
				}
			})
		})
	})
}

// releaseCreatePane 是右侧的「新建版本」表单：登记一个未发布版本，不修改任何需求。
func (a *App) releaseCreatePane(st *releaseState, pid string) {
	p := a.pal
	projectName := a.data.ProjectName(pid)
	if projectName == "" {
		projectName = pid
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Width(28), s.Height(28), s.Radius(9), s.NoShrink(true), s.Background(p.accentSoft), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(releaseIconPlus).Style(s.Width(15), s.Height(15), s.TextColor(p.accent))
			})
			ui.Text("新建版本").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(p.ink), s.NoWrap(true))
		})
		ui.Text("为「"+projectName+"」登记一个版本号。也可以直接从需求上填写的版本派生，无需提前创建；提前登记后可在左侧列表中跟踪进度。").Style(
			s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.6),
		)
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.Text("版本号").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(p.ink), s.NoWrap(true))
			field := ui.TextInputBase(st.newDraft).Placeholder("例如 v1.3.0")
			field.Label("新版本号").Style(
				s.Width(s.Fill), s.Height(34), s.Padding(0, 11), s.Radius(radiusSmall),
				s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
				s.Focused(s.BorderColor(p.accent)), s.FontSize(13), s.TextColor(p.ink),
			)
			field.OnSubmit(func() { a.submitNewVersion(st) })
			field.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					st.creating.Set(false)
					st.newErr.Set("")
					return true
				}
				return false
			})
			field.OnChange(func() {
				if st.newErr.Peek() != "" {
					st.newErr.Set("")
				}
			})
			ui.Dynamic(func() {
				if msg := st.newErr.Get(); msg != "" {
					ui.Text(msg).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(p.danger), s.LineHeight(1.5))
					return
				}
				ui.Text("支持 v1.2.0、1.2.0、2026.12 等写法；已存在的版本不会重复登记。").Style(s.FontSize(11), s.TextColor(p.muted), s.LineHeight(1.5))
			})
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.NoShrink(true)).Children(func() {
			a.softPillButton("取消新建", nil, p.surface, p.ink, p.hover, p.accent, func() {
				st.creating.Set(false)
				st.newErr.Set("")
			})
			a.primaryButton("创建版本", func() { a.submitNewVersion(st) })
		})
	})
}

// submitNewVersion 校验并登记新版本；成功后选中该版本并落盘。
func (a *App) submitNewVersion(st *releaseState) {
	pid := a.releaseProject
	if _, ok := a.data.ProjectByID(pid); !ok {
		st.newErr.Set("项目不存在，无法创建版本")
		return
	}
	ver := model.NormalizeVersion(st.newDraft.Peek())
	st.newDraft.Set(ver)
	if ver == "" {
		st.newErr.Set("请输入版本号")
		return
	}
	for _, existing := range a.data.VersionsFor(pid) {
		if strings.EqualFold(existing, ver) || model.CompareVersions(existing, ver) == 0 {
			st.newErr.Set("版本 " + existing + " 已存在")
			return
		}
	}
	next := a.data.Clone()
	if !next.RegisterVersion(pid, ver) {
		st.newErr.Set("无法登记该版本，请检查版本号")
		return
	}
	if !a.Commit(next) {
		st.newErr.Set("保存失败，未创建版本")
		return
	}
	st.creating.Set(false)
	st.newErr.Set("")
	st.selected.Set(ver)
	st.notice.Set(releaseNotice{Text: "已创建版本 " + ver, Kind: relNoticeOK})
	a.invalidate()
}

// releasePublishPane 是右侧的发布归档 / 顺延未完成表单：
// 未发布版本执行发布归档，可选择未完成需求的顺延目标；已发布版本只顺延仍挂着的未完成需求。
func (a *App) releasePublishPane(st *releaseState, pid, ver string) {
	p := a.pal
	rel, ok := a.data.ReleaseFor(pid, ver)
	isPublished := ok && rel.PublishedAt > 0
	done, total := a.data.VersionProgress(pid, ver)
	pending := total - done
	title := "发布归档 " + ver
	if isPublished {
		title = "顺延未完成需求"
	}
	titleColor := p.ink
	desc := "确认后该版本会标记为已发布并记录归档时间，移入左侧「已发布」分组。发布公告只包含已完成需求，使用发布文案或标题，不会导出私有备注。"
	if isPublished {
		desc = "版本 " + ver + " 已发布归档，但仍有未完成需求挂在它下面。请把这些需求顺延到高于当前版本、且尚未发布的目标版本。"
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Width(28), s.Height(28), s.Radius(9), s.NoShrink(true), s.Background(p.accentSoft), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(releaseIconArchive).Style(s.Width(15), s.Height(15), s.TextColor(p.accent))
			})
			ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(titleColor), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"))
		})

		// 概要卡片：归档 / 顺延数量。
		ui.Column().Style(
			s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.Radius(10),
			s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.lineSubtle),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(22), s.Align(s.Center), s.Wrap(true)).Children(func() {
				releaseStat(p, "已完成并归档", fmt.Sprintf("%d 条", done), p.success)
				if pending > 0 {
					releaseStat(p, "未完成顺延", fmt.Sprintf("%d 条", pending), p.warn)
				} else {
					releaseStat(p, "未完成顺延", "0 条", p.muted)
				}
			})
			ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(p.muted), s.LineHeight(1.6))
		})

		if pending > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Text("顺延到版本").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(p.ink), s.NoWrap(true))
				field := ui.TextInputBase(st.publishDraft).Placeholder("例如 " + a.data.NextVersionFor(pid, ver))
				field.Label("顺延目标版本").Style(
					s.Width(s.Fill), s.Height(34), s.Padding(0, 11), s.Radius(radiusSmall),
					s.Background(p.canvas), s.BorderWidth(1), s.BorderColor(p.line),
					s.Focused(s.BorderColor(p.accent)), s.FontSize(13), s.TextColor(p.ink),
				)
				field.OnSubmit(func() { a.submitReleasePublish(st, ver) })
				field.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						st.publishing.Set(false)
						st.publishErr.Set("")
						return true
					}
					return false
				})
				field.OnChange(func() {
					if st.publishErr.Peek() != "" {
						st.publishErr.Set("")
					}
				})
				ui.Dynamic(func() {
					if msg := st.publishErr.Get(); msg != "" {
						ui.Text(msg).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(p.danger), s.LineHeight(1.5))
						return
					}
					target := a.data.ResolveVersion(pid, st.publishDraft.Get())
					if problem := releaseCarryTargetError(a.data, pid, ver, target); problem != "" {
						ui.Text(problem).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(p.danger), s.LineHeight(1.5))
						return
					}
					hint, fg := "", p.warn
					known := false
					for _, v := range a.data.VersionsFor(pid) {
						if v == target {
							known = true
							break
						}
					}
					if known {
						hint = fmt.Sprintf("将把 %d 条未完成需求顺延至已有版本 %s", pending, target)
					} else {
						hint = fmt.Sprintf("保存后会自动登记新版本 %s，并把 %d 条未完成需求顺延过去", target, pending)
					}
					ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(fg), s.LineHeight(1.5))
				})
			})
		} else {
			ui.Dynamic(func() {
				if msg := st.publishErr.Get(); msg != "" {
					ui.Text(msg).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(p.danger), s.LineHeight(1.5))
					return
				}
				ui.Text("该版本的需求均已完成，发布时无需顺延。").Style(s.FontSize(11.5), s.TextColor(p.success), s.LineHeight(1.5))
			})
		}

		ui.Box().Style(s.Grow(1), s.MinHeight(0))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			a.softPillButton("返回版本详情", nil, p.surface, p.ink, p.hover, p.accent, func() {
				st.publishing.Set(false)
				st.publishErr.Set("")
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(0))
			if isPublished {
				if pending > 0 {
					a.primaryButton("确认顺延未完成", func() { a.submitReleasePublish(st, ver) })
				}
			} else {
				a.primaryButton("确认发布归档", func() { a.submitReleasePublish(st, ver) })
			}
		})
	})
}

// releaseStat 是发布概要卡片里的一个数字指标。
func releaseStat(p palette, label, value string, color s.Color) {
	ui.Column().Style(s.Gap(1)).Children(func() {
		ui.Text(value).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true))
		ui.Text(label).Style(s.FontSize(10.5), s.TextColor(p.muted), s.NoWrap(true))
	})
}

// submitReleasePublish 校验顺延目标并执行发布归档（或已发布版本的顺延未完成），成功后全部落盘。
func (a *App) submitReleasePublish(st *releaseState, ver string) {
	pid := a.releaseProject
	if _, ok := a.data.ProjectByID(pid); !ok {
		st.publishErr.Set("项目不存在，无法发布")
		return
	}
	rel, ok := a.data.ReleaseFor(pid, ver)
	isPublished := ok && rel.PublishedAt > 0
	done, total := a.data.VersionProgress(pid, ver)
	pending := total - done
	target := a.data.ResolveVersion(pid, st.publishDraft.Peek())
	if pending > 0 {
		st.publishDraft.Set(target)
		if problem := releaseCarryTargetError(a.data, pid, ver, target); problem != "" {
			st.publishErr.Set(problem)
			return
		}
	}
	next := a.data.Clone()
	if isPublished {
		n, err := next.CarryOverUnfinished(pid, ver, target)
		if err != nil {
			st.publishErr.Set(err.Error())
			return
		}
		if !a.Commit(next) {
			st.publishErr.Set("保存失败，未顺延需求")
			return
		}
		st.publishing.Set(false)
		st.publishErr.Set("")
		st.notice.Set(releaseNotice{Text: fmt.Sprintf("已将 %d 条未完成需求顺延至 %s", n, target), Kind: relNoticeOK})
		a.invalidate()
		return
	}
	res, err := next.PublishRelease(pid, ver, target, a.now())
	if err != nil {
		st.publishErr.Set(err.Error())
		return
	}
	if !a.Commit(next) {
		st.publishErr.Set("保存失败，未发布版本")
		return
	}
	st.selected.Set(ver)
	st.publishing.Set(false)
	st.publishErr.Set("")
	msg := "已发布 " + ver + " 并完成归档"
	if res.Carried > 0 {
		msg = fmt.Sprintf("已发布 %s，%d 条未完成需求已顺延至 %s", ver, res.Carried, res.CarryTo)
	}
	st.notice.Set(releaseNotice{Text: msg, Kind: relNoticeOK})
	a.invalidate()
}

// copyReleaseText 写入剪贴板：优先使用视图上下文（测试器可捕获），否则回退到当前上下文。
func (a *App) copyReleaseText(text string) {
	if a.ctx != nil {
		a.ctx.WriteClipboard(text)
		return
	}
	ui.Current().WriteClipboard(text)
}

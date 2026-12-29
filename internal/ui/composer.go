package ui

import (
	"strings"
	"time"

	"github.com/ELY-Open-Source/CrychicUI/datetime"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
)

// dueChoice 描述速录面板里「提醒时间」胶囊的一个候选值。
// Key 是内部标识，Label 是下拉浮层与胶囊上展示的中文文案。
type dueChoice struct {
	Key   string
	Label string
}

// dueChoices 是提醒时间候选项：四个快捷选项 + 自定义日期时间 + 不设时间。
// 默认选中「30 分钟后」，与原型保持一致。
var dueChoices = []dueChoice{
	{"30m", "30 分钟后"},
	{"2h", "2 小时后"},
	{"today20", "今天 20:00"},
	{"tomorrow10", "明天 10:00"},
	{"custom", "自定义日期时间…"},
	{"none", "不设时间"},
}

// composerTypeChoices 是速录面板里「需求类型」的三个选项。
var composerTypeChoices = []struct {
	Value model.TaskType
	Label string
}{
	{model.TypeFeat, "新功能"},
	{model.TypeBug, "Bug 修复"},
	{model.TypeOpt, "体验优化"},
}

// composer 渲染速记录入条：浅底圆角面板，单行输入 + 回车即录 + 三个下拉胶囊。
// 它位于白卡内的列表页面里，同一视图内只随 rev 刷新胶囊行，输入框保持挂载以留住焦点。
func (a *App) composer() {
	pal := a.pal
	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Background(pal.canvas), s.BorderWidth(1), s.BorderColor(pal.line),
		s.Radius(radiusCard), s.Padding(10, 12), s.Gap(8),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			input := ui.TextInput(a.draftSig).
				Placeholder("输入一条新需求或实现点，回车直接收入云笈…").
				OnSubmit(a.submitDraft)
			input.Label("新需求标题")
			input.Style(
				s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(0, 2),
				s.BorderWidth(0), s.Background(s.Transparent),
				s.FontSize(14), s.TextColor(a.pal.ink),
			)
			a.primaryButton("录入", a.submitDraft)
		})

		// 输入与选项之间的极淡分隔线（原型为虚线，这里用 70% 透明度的 1px 细线保持克制）。
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.line), s.Opacity(0.7))

		ui.Dynamic(func() {
			_ = a.rev.Get()
			a.composerMeta()
		})

		// 仅在选择了「自定义日期时间…」后展开的日期时间小面板：
		// 自胶囊行下缘轻落展开，收起时沿原路收拢高度并淡出（从哪来回哪去）。
		ui.Show(a.customOpen.Get, func() {
			ui.Box().Style(
				s.Width(s.Fill),
				ui.Animate(composerPanelMotion),
				s.Enter(s.Opacity(0), s.Translate(0, -6)),
				s.Exit(s.Collapse(true), s.Opacity(0)),
			).Children(func() { a.customDueRow() })
		})
	})
}

// composerMeta 渲染所属项目、需求类型、提醒时间三个胶囊及其单选浮层。
func (a *App) composerMeta() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		// 所属项目
		projBtn := a.selectPill("项目："+a.projectName(a.composerProject), a.projPop)
		projOpts := make([]popOption, 0, len(a.data.Projects))
		for _, raw := range a.data.Projects {
			p := raw
			projOpts = append(projOpts, popOption{
				Label:    p.Name,
				Selected: p.ID == a.composerProject,
				Action: func() {
					a.projPop.Set(false)
					a.composerProject = p.ID
					a.invalidate()
				},
			})
		}
		a.showOptionPopover(projBtn, a.projPop, 172, projOpts)

		// 需求类型
		typeBtn := a.selectPill("类型："+typeFullLabel(a.composerType), a.typePop)
		typeOpts := make([]popOption, 0, len(composerTypeChoices))
		for _, raw := range composerTypeChoices {
			choice := raw
			typeOpts = append(typeOpts, popOption{
				Label:    choice.Label,
				Selected: choice.Value == a.composerType,
				Action: func() {
					a.typePop.Set(false)
					a.composerType = choice.Value
					a.invalidate()
				},
			})
		}
		a.showOptionPopover(typeBtn, a.typePop, 158, typeOpts)

		// 提醒时间
		dueBtn := a.selectPill("提醒："+a.composerDueLabel(), a.duePop)
		dueOpts := make([]popOption, 0, len(dueChoices))
		for _, raw := range dueChoices {
			choice := raw
			dueOpts = append(dueOpts, popOption{
				Label:    choice.Label,
				Selected: choice.Key == a.dueKey,
				Action:   func() { a.chooseDue(choice.Key) },
			})
		}
		a.showOptionPopover(dueBtn, a.duePop, 184, dueOpts)
	})
}

// composerDueLabel 返回提醒时间胶囊当前展示的文案。
func (a *App) composerDueLabel() string {
	if a.dueKey == "custom" {
		if a.customDue != nil {
			return a.customDue.In(a.now().Location()).Format("2006-01-02 15:04")
		}
		return "自定义日期时间"
	}
	for _, c := range dueChoices {
		if c.Key == a.dueKey {
			return c.Label
		}
	}
	return dueChoices[0].Label
}

// chooseDue 处理提醒时间下拉的选择：快捷项直接生效，自定义项展开日期时间输入行。
func (a *App) chooseDue(key string) {
	a.duePop.Set(false)
	if key == "custom" {
		if a.customDue == nil {
			// 首次展开时预填一小时后（精确到分钟），减少逐项点选。
			base := a.now().Add(time.Hour)
			a.customDueAt.Set(time.Date(base.Year(), base.Month(), base.Day(), base.Hour(), base.Minute(), 0, 0, base.Location()))
		}
		a.customOpen.Set(true)
		return
	}
	a.customOpen.Set(false)
	a.dueKey = key
	a.invalidate()
}

// customDueRow 是自定义日期时间选择行：采用 CrychicUI 的 datetime.DateTimePicker，
// 日期字段点击展开 MyGo 日历浮层，时间字段为可分段输入 / 上下键步进的时间控件；
// 右侧「确定 / 取消」保留小玉的按压与悬停反馈。
func (a *App) customDueRow() {
	pal := a.pal
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusSmall),
		s.Background(pal.surface), s.Gap(6),
	).Children(func() {
		a.duePicker(a.customDueAt, a.confirmCustomDue, func() { a.customOpen.Set(false) })
		ui.Text("点击日期打开日历选择，时间分段可用上下键或直接输入；确认后到点由系统提醒并播放提示音").Style(
			s.FontSize(11), s.TextColor(pal.muted),
		)
	})
}

func (a *App) duePicker(value *ui.Signal[time.Time], confirm, cancel func()) {
	p := a.pal
	ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
		datetime.DateTimePicker("自定义提醒", value, datetime.DateTimePickerOptions{Date: "提醒日期", Time: "提醒时间"})
		a.primarySmallButton("确定", confirm)
		a.softPillButton("取消", nil, p.paper, p.muted, p.hover, p.ink, cancel)
	})
}

// confirmCustomDue 读取日期时间选择器的当前值，回来后写入速录提醒状态。
func (a *App) confirmCustomDue() {
	chosen := a.customDueAt.Peek()
	if chosen.IsZero() {
		a.showToast("请选择提醒的日期与时间")
		return
	}
	// 归一到本地时区并抹掉秒与纳秒，保证与手输时代「精确到分钟」的提醒语义一致。
	loc := a.now().Location()
	t := chosen.In(loc)
	chosen = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc)
	a.customDue = &chosen
	a.dueKey = "custom"
	a.customOpen.Set(false)
	a.invalidate()
}

// resolveComposerDue 根据当前速录选项计算录入瞬间的提醒时间；返回 nil 表示不设提醒。
func (a *App) resolveComposerDue(now time.Time) *time.Time {
	return resolveDue(a.dueKey, a.customDue, now)
}

func resolveDue(key string, custom *time.Time, now time.Time) *time.Time {
	switch key {
	case "none":
		return nil
	case "2h":
		t := now.Add(2 * time.Hour)
		return &t
	case "today20":
		y, m, d := now.Date()
		t := time.Date(y, m, d, 20, 0, 0, 0, now.Location())
		if !t.After(now) {
			// 已过今天 20:00 时顺延到明天 20:00，与原型一致。
			t = t.AddDate(0, 0, 1)
		}
		return &t
	case "tomorrow10":
		y, m, d := now.Date()
		t := time.Date(y, m, d+1, 10, 0, 0, 0, now.Location())
		return &t
	case "custom":
		if custom == nil {
			return nil
		}
		t := *custom
		return &t
	default: // "30m"
		t := now.Add(30 * time.Minute)
		return &t
	}
}

// submitDraft 把速录输入框中的标题立即录入为待办，并保留当前项目 / 类型 / 提醒选项。
func (a *App) submitDraft() {
	title := strings.TrimSpace(a.draftSig.Peek())
	if title == "" {
		a.showToast("先写点需求内容再录入")
		return
	}
	if a.data == nil || len(a.data.Projects) == 0 {
		a.showToast("没有可用的项目卷宗，无法录入")
		return
	}
	now := a.now()
	pid := a.composerProject
	if _, ok := a.data.ProjectByID(pid); !ok {
		pid = a.data.Projects[0].ID
		a.composerProject = pid
	}
	typ := a.composerType
	if !typ.Valid() {
		typ = model.TypeFeat
	}
	task := model.NewTask(a.data.NextTaskID(now), title, pid, typ, now)
	if pid == a.versionProject {
		if r, ok := a.data.ReleaseFor(pid, a.versionFilter); ok && r.PublishedAt > 0 {
			a.showToast("此版本已发布，请先切换版本或清除筛选")
			return
		}
		task.Version = a.versionFilter
	}
	if due := a.resolveComposerDue(now); due != nil {
		task.SetDue(*due)
	}
	if a.readOnly {
		a.data.Tasks = append(a.data.Tasks, task)
		a.showToast("只读临时模式：本条仅保存在本次会话中")
	} else {
		d := a.data.Clone()
		d.Tasks = append(d.Tasks, task)
		if !a.Commit(d) {
			return
		}
	}
	a.draftSig.Set("")
	a.page = 1
	a.resetScroll()
	a.invalidate()
}

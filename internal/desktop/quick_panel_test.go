package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
)

// newQuickTester 在纯内存的 ui.Tester 里挂载速记面板视图，不创建任何真实窗口。
func newQuickTester(t *testing.T, data *model.Data) (*Controller, *quickCapture, *ui.Tester) {
	t.Helper()
	host := &quickHost{data: data}
	c := &Controller{host: host}
	q := &c.quick
	q.init(c)
	q.registered = "Ctrl+Alt+Space"
	q.open = true
	q.project.Set(quickProjectChoice(host.Snapshot()))
	q.taskType.Set(string(model.TypeFeat))
	q.due.Set("none")
	tt := ui.NewTester(q.view, quickPanelW, quickPanelH)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	return c, q, tt
}

func quickInsidePanel(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q，当前文本: %v", label, tt.Texts())
	}
	if r.X < 0 || r.Y < 0 || r.X+r.W > quickPanelW || r.Y+r.H > quickPanelH {
		t.Fatalf("%q 超出面板 %dx%d: %+v", label, quickPanelW, quickPanelH, r)
	}
	return r
}

func TestQuickPanelEnterSavesAndCloses(t *testing.T) {
	data := model.DefaultData()
	c, q, tt := newQuickTester(t, data)

	for _, label := range []string{"速记", "小玉云笈", "Ctrl+Alt+Space", "项目：小玉工具箱", "类型：功能", "提醒：不设提醒", "取消", "保存"} {
		if !tt.HasExactText(label) {
			t.Fatalf("面板缺少 %q: %v", label, tt.Texts())
		}
		quickInsidePanel(t, tt, label)
	}
	quickInsidePanel(t, tt, "Enter 保存并关闭 · Shift+Enter 保存并继续 · Esc 取消")
	if !tt.Focused("速记内容") {
		t.Fatal("打开后输入框应自动获得焦点")
	}

	// 空内容回车：不保存、不关闭，给出提示。
	tt.Key(0, ui.KeyEnter)
	if !q.open || len(c.host.Snapshot().Tasks) != 0 || c.host.(*quickHost).commits != 0 {
		t.Fatalf("空内容不应保存或关闭: open=%v tasks=%d commits=%d", q.open, len(c.host.Snapshot().Tasks), c.host.(*quickHost).commits)
	}
	if !tt.HasExactText("先写点内容再保存") {
		t.Fatalf("空内容应显示提示: %v", tt.Texts())
	}

	// 开始输入后提示自动消失。
	tt.Type("修复登录页布局")
	tt.Frame()
	if q.notice.Peek().text != "" || !tt.HasExactText("支持粘贴多行文本，每行生成一条需求") {
		t.Fatalf("用户输入后应清掉旧提示: %+v / %v", q.notice.Peek(), tt.Texts())
	}

	// Enter 保存并关闭。
	tt.Key(0, ui.KeyEnter)
	if q.open {
		t.Fatal("Enter 保存后应关闭面板")
	}
	got := c.host.Snapshot()
	if len(got.Tasks) != 1 {
		t.Fatalf("应保存 1 条任务: %d", len(got.Tasks))
	}
	task := got.Tasks[0]
	if task.Title != "修复登录页布局" || task.ProjectID != model.ProjectKogyokuBox || task.Type != model.TypeFeat ||
		task.DueAt != nil || task.Status != model.StatusTodo || task.CompletedAt != nil {
		t.Fatalf("任务字段错误: %+v", task)
	}
	if got.Settings.QuickProject != model.ProjectKogyokuBox {
		t.Fatalf("保存后应记住项目: %q", got.Settings.QuickProject)
	}
	if q.draft.Peek() != "" {
		t.Fatalf("保存后应清空草稿: %q", q.draft.Peek())
	}
	if len(data.Tasks) != 0 {
		t.Fatal("不应就地改写传入的旧数据")
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("保存结果未通过校验: %v", err)
	}
}

func TestQuickPanelShiftEnterContinuesAndRemembersProject(t *testing.T) {
	data := model.DefaultData()
	data.Settings.QuickProject = model.ProjectKogyokuFolio
	c, q, tt := newQuickTester(t, data)
	if !tt.HasExactText("项目：小玉云笈") {
		t.Fatalf("应使用记忆的项目: %v", tt.Texts())
	}

	// Shift+Enter：保存后保持打开、清空输入框、焦点仍在输入框。
	tt.Type("第一条")
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	got := c.host.Snapshot()
	if len(got.Tasks) != 1 || got.Tasks[0].Title != "第一条" || got.Tasks[0].ProjectID != model.ProjectKogyokuFolio {
		t.Fatalf("Shift+Enter 保存结果错误: %+v", got.Tasks)
	}
	if !q.open || q.draft.Peek() != "" {
		t.Fatalf("保存继续后应保持打开并清空输入框: open=%v draft=%q", q.open, q.draft.Peek())
	}
	if n := q.notice.Peek(); !n.ok || !strings.Contains(n.text, "已保存 1 条") {
		t.Fatalf("保存继续后的提示错误: %+v", n)
	}
	if !tt.HasExactText("已保存 1 条，继续记录下一条") || !tt.Focused("速记内容") {
		t.Fatalf("提示或焦点未保留: focused=%v texts=%v", tt.Focused("速记内容"), tt.Texts())
	}

	// 点开项目浮层：向上展开、不超出面板；选项目不打断输入焦点。
	if err := tt.Click("项目：小玉云笈"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if !q.projectOpen.Peek() {
		t.Fatal("点击项目胶囊应展开浮层")
	}
	if !tt.Focused("速记内容") {
		t.Fatal("展开浮层不应夺走输入框焦点")
	}
	for _, label := range []string{"小玉工具箱", "日常杂项"} {
		quickInsidePanel(t, tt, label)
	}
	if err := tt.Click("小玉工具箱"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(260 * time.Millisecond)
	if q.projectOpen.Peek() || q.project.Peek() != model.ProjectKogyokuBox {
		t.Fatalf("选择项目失败: open=%v project=%q", q.projectOpen.Peek(), q.project.Peek())
	}
	if !tt.HasExactText("项目：小玉工具箱") || !tt.Focused("速记内容") {
		t.Fatalf("选择项目后胶囊或焦点错误: focused=%v texts=%v", tt.Focused("速记内容"), tt.Texts())
	}

	// 选择类型与提醒同样保持焦点。
	if err := tt.Click("类型：功能"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("优化"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("提醒：不设提醒"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("2 小时后"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(260 * time.Millisecond)
	if !tt.HasExactText("类型：优化") || !tt.HasExactText("提醒：2 小时后") || !tt.Focused("速记内容") {
		t.Fatalf("类型 / 提醒选择失败: focused=%v texts=%v", tt.Focused("速记内容"), tt.Texts())
	}

	// 再录入一条并 Enter 关闭：项目被记住，类型 / 提醒重置为默认。
	tt.Type("第二条")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	got = c.host.Snapshot()
	if len(got.Tasks) != 2 {
		t.Fatalf("应有 2 条任务: %d", len(got.Tasks))
	}
	second := got.Tasks[1]
	if second.Title != "第二条" || second.ProjectID != model.ProjectKogyokuBox || second.Type != model.TypeOpt || second.DueAt == nil {
		t.Fatalf("第二条任务字段错误: %+v", second)
	}
	if got.Settings.QuickProject != model.ProjectKogyokuBox {
		t.Fatalf("应记住刚使用的项目: %q", got.Settings.QuickProject)
	}
	if q.open {
		t.Fatal("Enter 保存后应关闭")
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("保存结果未通过校验: %v", err)
	}
}

func TestQuickPanelPasteMultipleLinesBatch(t *testing.T) {
	const pasted = "  第一条  \r\n\r\n第二条\r\n第三条\n"
	// MyGo 的文本输入把剪贴板里的换行统一成 \n；空行与首尾空白原样保留，保存时再逐行规整。
	const pastedLF = "  第一条  \n\n第二条\n第三条\n"
	data := model.DefaultData()
	c, q, tt := newQuickTester(t, data)

	tt.SetClipboard(pasted)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if q.draft.Peek() != pastedLF {
		t.Fatalf("粘贴多行文本后草稿错误: %q", q.draft.Peek())
	}
	if !tt.Focused("速记内容") {
		t.Fatal("粘贴后焦点应仍在输入框")
	}
	if !tt.HasExactText("已识别 3 行，保存后批量录入 3 条") {
		t.Fatalf("应提示批量行数: %v", tt.Texts())
	}

	// 选 Bug 类型。
	if err := tt.Click("类型：功能"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("Bug"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(260 * time.Millisecond)
	if !tt.HasExactText("类型：Bug") {
		t.Fatalf("类型未切换为 Bug: %v", tt.Texts())
	}

	// 选 30 分钟后提醒；浮层在面板内向上展开。
	if err := tt.Click("提醒：不设提醒"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	for _, label := range []string{"30 分钟后", "2 小时后", "今天 20:00", "明天 10:00"} {
		quickInsidePanel(t, tt, label)
	}
	if err := tt.Click("30 分钟后"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Advance(260 * time.Millisecond)
	if !tt.HasExactText("提醒：30 分钟后") || !tt.Focused("速记内容") {
		t.Fatalf("提醒未切换或焦点丢失: focused=%v texts=%v", tt.Focused("速记内容"), tt.Texts())
	}

	start := time.Now().UnixMilli()
	tt.Key(0, ui.KeyEnter)
	end := time.Now().UnixMilli()
	if q.open {
		t.Fatal("Enter 保存后应关闭")
	}
	got := c.host.Snapshot()
	if len(got.Tasks) != 3 {
		t.Fatalf("多行粘贴应批量生成 3 条任务，得到 %d", len(got.Tasks))
	}
	wantTitles := []string{"第一条", "第二条", "第三条"}
	lo := start + int64(30*time.Minute/time.Millisecond)
	hi := end + int64(30*time.Minute/time.Millisecond)
	for i, task := range got.Tasks {
		if task.Title != wantTitles[i] || task.ProjectID != model.ProjectKogyokuBox || task.Type != model.TypeBug {
			t.Fatalf("第 %d 条任务字段错误: %+v", i, task)
		}
		if task.DueAt == nil || *task.DueAt < lo || *task.DueAt > hi {
			t.Fatalf("第 %d 条任务提醒时间错误: %v 不在 [%d, %d]", i, task.DueAt, lo, hi)
		}
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("批量保存结果未通过校验: %v", err)
	}
	if QuickKeyProblem() != "" {
		t.Fatalf("测试不应污染快捷键状态: %q", QuickKeyProblem())
	}
}

func TestQuickPanelEscapeClosesPopoverThenPanel(t *testing.T) {
	data := model.DefaultData()
	c, q, tt := newQuickTester(t, data)

	tt.Type("保留草稿")
	tt.Frame()
	if err := tt.Click("提醒：不设提醒"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if !q.dueOpen.Peek() {
		t.Fatal("提醒浮层未展开")
	}
	// 第一次 Esc：只收起浮层，面板与草稿保留。
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)
	if q.dueOpen.Peek() || !q.open || q.draft.Peek() != "保留草稿" || !tt.Focused("速记内容") {
		t.Fatalf("第一次 Esc 应只收起浮层: popover=%v open=%v draft=%q focused=%v", q.dueOpen.Peek(), q.open, q.draft.Peek(), tt.Focused("速记内容"))
	}
	// 第二次 Esc：关闭面板，保留本次运行中的草稿，不写入任何任务。
	tt.Key(0, ui.KeyEscape)
	if q.open || q.draft.Peek() != "保留草稿" || len(c.host.Snapshot().Tasks) != 0 || c.host.(*quickHost).commits != 0 {
		t.Fatalf("第二次 Esc 应关闭且不保存: open=%v draft=%q tasks=%d commits=%d", q.open, q.draft.Peek(), len(c.host.Snapshot().Tasks), c.host.(*quickHost).commits)
	}
}

func TestQuickPanelEscapeWorksWhenFocusLeavesInput(t *testing.T) {
	data := model.DefaultData()
	c, q, tt := newQuickTester(t, data)

	if err := tt.Focus("选择项目"); err != nil {
		t.Fatalf("无法把焦点移到胶囊按钮: %v", err)
	}
	if tt.Focused("速记内容") {
		t.Fatal("前置条件：焦点应已离开输入框")
	}
	// 即使焦点被 Tab 到了胶囊按钮，Esc 仍由窗口级快捷键兜底关闭面板。
	tt.Key(0, ui.KeyEscape)
	if q.open || len(c.host.Snapshot().Tasks) != 0 {
		t.Fatalf("焦点不在输入框时 Esc 也应关闭面板: open=%v", q.open)
	}
}

func TestQuickPanelEnterWithPopoverOnlyClosesPopover(t *testing.T) {
	data := model.DefaultData()
	c, q, tt := newQuickTester(t, data)

	if err := tt.Click("项目：小玉工具箱"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if !q.projectOpen.Peek() || !tt.Focused("速记内容") {
		t.Fatalf("项目浮层应展开且焦点留在输入框: popover=%v focused=%v", q.projectOpen.Peek(), tt.Focused("速记内容"))
	}
	tt.Type("半截内容")
	tt.Frame()
	// 浮层展开时按 Enter：只收起浮层，不保存。
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if q.projectOpen.Peek() || !q.open || len(c.host.Snapshot().Tasks) != 0 {
		t.Fatalf("浮层展开时 Enter 不应保存: popover=%v open=%v tasks=%d", q.projectOpen.Peek(), q.open, len(c.host.Snapshot().Tasks))
	}
	if q.draft.Peek() != "半截内容" || !tt.Focused("速记内容") {
		t.Fatalf("收起浮层不应影响草稿或焦点: draft=%q focused=%v", q.draft.Peek(), tt.Focused("速记内容"))
	}
	// 再按 Enter 才保存并关闭。
	tt.Key(0, ui.KeyEnter)
	got := c.host.Snapshot()
	if q.open || len(got.Tasks) != 1 || got.Tasks[0].Title != "半截内容" {
		t.Fatalf("第二次 Enter 应保存并关闭: open=%v tasks=%+v", q.open, got.Tasks)
	}
}

func TestQuickPanelCancelButtonKeepsDraftAndDoesNotSave(t *testing.T) {
	data := model.DefaultData()
	c, q, tt := newQuickTester(t, data)

	tt.Type("取消不保存")
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if q.open || len(c.host.Snapshot().Tasks) != 0 || c.host.(*quickHost).commits != 0 || q.draft.Peek() != "取消不保存" {
		t.Fatalf("取消按钮行为错误: open=%v tasks=%d commits=%d draft=%q", q.open, len(c.host.Snapshot().Tasks), c.host.(*quickHost).commits, q.draft.Peek())
	}
}

func TestQuickPanelLayoutBothThemesAndManyProjects(t *testing.T) {
	for _, theme := range []model.Theme{model.ThemeLight, model.ThemeDark} {
		t.Run(string(theme), func(t *testing.T) {
			data := model.DefaultData()
			data.Settings.Theme = theme
			for i := range 8 {
				data.Projects = append(data.Projects, model.Project{
					ID: fmt.Sprintf("p%d", i), Name: fmt.Sprintf("项目卷宗 %d", i+1), Color: "#2d6ab3",
				})
			}
			_, q, tt := newQuickTester(t, data)
			if !tt.Focused("速记内容") {
				t.Fatal("输入框应自动聚焦")
			}
			for _, label := range []string{
				"速记", "小玉云笈", "Ctrl+Alt+Space", "项目：小玉工具箱", "类型：功能", "提醒：不设提醒",
				"支持粘贴多行文本，每行生成一条需求", "取消", "保存",
				"Enter 保存并关闭 · Shift+Enter 保存并继续 · Esc 取消",
			} {
				quickInsidePanel(t, tt, label)
			}
			// 胶囊与底部按钮不重叠，全部在卡片内。
			pill := quickInsidePanel(t, tt, "项目：小玉工具箱")
			typePill := quickInsidePanel(t, tt, "类型：功能")
			duePill := quickInsidePanel(t, tt, "提醒：不设提醒")
			if !(pill.X < typePill.X && typePill.X < duePill.X) || pill.Y != typePill.Y || typePill.Y != duePill.Y {
				t.Fatalf("三个胶囊排布异常: project=%+v type=%+v due=%+v", pill, typePill, duePill)
			}
			cancel := quickInsidePanel(t, tt, "取消")
			save := quickInsidePanel(t, tt, "保存")
			if cancel.X >= save.X || duePill.Y+duePill.H >= save.Y {
				t.Fatalf("底部按钮位置异常: cancel=%+v save=%+v due=%+v", cancel, save, duePill)
			}

			// 很多项目时浮层仍不超出面板，且可滚动选择后面的项目。
			if err := tt.Click("项目：小玉工具箱"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(260 * time.Millisecond)
			if !q.projectOpen.Peek() {
				t.Fatal("项目浮层未展开")
			}
			first := quickInsidePanel(t, tt, "项目卷宗 1")
			// 在浮层内向下滚轮，后面的项目进入可视区域后点选。
			tt.Scroll(ui.Point{X: first.X + 40, Y: first.Y + first.H/2}, 0, 400)
			tt.Advance(260 * time.Millisecond)
			if err := tt.Click("项目卷宗 8"); err != nil {
				t.Fatalf("滚动后应能点选最后一个项目: %v / %v", err, tt.Texts())
			}
			tt.Advance(260 * time.Millisecond)
			if q.project.Peek() != "p7" || !tt.HasExactText("项目：项目卷宗 8") || q.projectOpen.Peek() {
				t.Fatalf("选择靠后的项目失败: project=%q popover=%v texts=%v", q.project.Peek(), q.projectOpen.Peek(), tt.Texts())
			}
		})
	}
}

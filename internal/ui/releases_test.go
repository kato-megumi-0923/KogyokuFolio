package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
)

// releaseSeedTask 向应用内存追加一条带版本、备注与发布文案的任务。
func releaseSeedTask(a *App, id, title, projectID, version string, typ model.TaskType, status model.TaskStatus, note, relNote string, stage model.Stage, created, completed int64) {
	task := model.Task{
		ID: id, Title: title, ProjectID: projectID, Type: typ, Status: status,
		Note: note, ReleaseNote: relNote, Version: version, Stage: stage, CreatedAt: created,
	}
	if status == model.StatusDone {
		v := completed
		if v <= 0 {
			v = created + 1000
		}
		task.CompletedAt = &v
	}
	a.data.Tasks = append(a.data.Tasks, task)
}

// seedReleaseSuite 构造版本管理测试数据：
// 小玉云笈：v1.2.0（2 完成 2 未完成）、v1.1.0（已发布，1 完成）、v1.3.0（待发布，1 未完成）、2 条未排期；
// 日常杂项：v9.0.0 与 1 条未排期。
func seedReleaseSuite(a *App) {
	base := testBase()
	c := base.Add(-72 * time.Hour).UnixMilli()
	doneAt := base.Add(-2 * time.Hour).UnixMilli()
	releaseSeedTask(a, "f1", "版本管理原始标题", model.ProjectKogyokuFolio, "v1.2.0", model.TypeFeat, model.StatusDone, "私有备注：不要外泄 A", "全新的版本管理面板", "", c, doneAt)
	releaseSeedTask(a, "f2", "修复发布归档时的时间显示", model.ProjectKogyokuFolio, "v1.2.0", model.TypeBug, model.StatusDone, "私有备注：不要外泄 B", "", "", c+1, doneAt+1)
	releaseSeedTask(a, "f3", "优化顺延提示文案", model.ProjectKogyokuFolio, "v1.2.0", model.TypeOpt, model.StatusTodo, "私有备注：不要外泄 C", "这段未完成文案不应进入公告", model.StageDoing, c+2, 0)
	releaseSeedTask(a, "f4", "尚未完成的统计面板", model.ProjectKogyokuFolio, "v1.2.0", model.TypeFeat, model.StatusTodo, "", "", "", c+3, 0)
	releaseSeedTask(a, "f5", "上一版功能", model.ProjectKogyokuFolio, "v1.1.0", model.TypeFeat, model.StatusDone, "私有备注：旧版本", "上一版发布文案", "", c+4, doneAt+2)
	releaseSeedTask(a, "f6", "下个版本已有需求", model.ProjectKogyokuFolio, "v1.3.0", model.TypeFeat, model.StatusTodo, "", "", "", c+5, 0)
	releaseSeedTask(a, "u1", "未排期的登录修复", model.ProjectKogyokuFolio, "", model.TypeBug, model.StatusTodo, "私有备注：未排期", "", "", c+6, 0)
	releaseSeedTask(a, "u2", "未排期的旧需求", model.ProjectKogyokuFolio, "", model.TypeOpt, model.StatusDone, "私有备注：未排期完成", "", "", c+7, doneAt+3)
	releaseSeedTask(a, "m1", "杂项需求", model.ProjectMisc, "v9.0.0", model.TypeFeat, model.StatusTodo, "", "", "", c+8, 0)
	releaseSeedTask(a, "m2", "杂项未排期", model.ProjectMisc, "", model.TypeFeat, model.StatusTodo, "", "", "", c+9, 0)
	a.data.Releases = append(a.data.Releases,
		model.Release{ProjectID: model.ProjectKogyokuFolio, Version: "v1.1.0", PublishedAt: base.Add(-48 * time.Hour).UnixMilli()},
		model.Release{ProjectID: model.ProjectKogyokuFolio, Version: "v1.3.0", PublishedAt: 0},
	)
}

// openReleaseTester 创建测试器并调用约定的 openReleases 入口打开版本管理对话框。
func openReleaseTester(t *testing.T, a *App, w, h float32) *ui.Tester {
	t.Helper()
	if a.releaseProject == "" {
		a.releaseProject = model.ProjectKogyokuFolio
	}
	tt := ui.NewTesterWith(a.View, w, h, ui.TesterOptions{Now: testBase()})
	t.Cleanup(tt.Close)
	tt.Advance(60 * time.Millisecond)
	a.openReleases()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if !a.releasesOpen.Peek() {
		t.Fatal("openReleases 未打开版本管理对话框")
	}
	return tt
}

func releaseClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q 失败: %v\n当前文本: %v", label, err, tt.Texts())
	}
	tt.Advance(280 * time.Millisecond)
	tt.Frame()
}

func releaseReplaceText(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("聚焦输入框 %q 失败: %v\n当前文本: %v", label, err, tt.Texts())
	}
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyA)
	if text == "" {
		tt.Key(0, ui.KeyBackspace)
	} else {
		tt.Type(text)
	}
	tt.Frame()
}

func releaseCheckInWindow(t *testing.T, tt *ui.Tester, w, h float32, labels ...string) {
	t.Helper()
	for _, label := range labels {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("找不到元素 %q\n当前文本: %v", label, tt.Texts())
			continue
		}
		if r.W <= 0 || r.H <= 0 || r.X < -0.5 || r.Y < -0.5 || r.X+r.W > w+0.5 || r.Y+r.H > h+0.5 {
			t.Errorf("%q 超出 %vx%v 窗口: %+v", label, w, h, r)
		}
	}
}

func TestReleaseDialogOverviewAtMinimumWindow(t *testing.T) {
	a, _ := newTestApp(t)
	seedReleaseSuite(a)
	tt := openReleaseTester(t, a, 720, 480)

	// 对话框基本内容与可见元素都在 720x480 窗口内。
	for _, want := range []string{"版本管理", "待发布", "已发布", "未排期", "小玉云笈", "日常杂项", "未设置项目路径", "新建版本", "设置路径", "选择版本 v1.2.0", "选择版本 v1.3.0", "选择版本 v1.1.0", "公告仅使用发布文案或标题，不会导出私有备注"} {
		if !tt.HasText(want) {
			t.Errorf("缺少文本 %q\n当前文本: %v", want, tt.Texts())
		}
	}
	releaseCheckInWindow(t, tt, 720, 480, "版本管理", "关闭版本管理", "新建版本", "设置路径", "选择版本 v1.3.0", "选择版本 v1.2.0", "选择版本 v1.1.0", "复制 GitHub Markdown", "复制 QQ 简洁公告", "发布归档 v1.3.0")

	// 默认选中版本号最高的待发布版本 v1.3.0（0/1）。
	if !tt.HasText("已完成 0 / 1 · 0%") || !tt.HasText("下个版本已有需求") {
		t.Fatalf("默认选中 v1.3.0 的详情不完整: %v", tt.Texts())
	}

	// 切换到 v1.2.0：展示进度、公开文案与自定义标记，不展示任何私有备注。
	releaseClick(t, tt, "选择版本 v1.2.0")
	for _, want := range []string{"已完成 2 / 4 · 50%", "全新的版本管理面板", "自定义文案", "修复发布归档时的时间显示", "未完成 2 条 · 发布时顺延至 v1.3.0", "优化顺延提示文案", "尚未完成的统计面板", "进行中"} {
		if !tt.HasText(want) {
			t.Errorf("v1.2.0 详情缺少 %q\n当前文本: %v", want, tt.Texts())
		}
	}
	if tt.HasText("版本管理原始标题") {
		t.Error("使用 ReleaseNote 后不应显示原标题作为公告文案")
	}
	if tt.HasText("未完成 2 条 · 发布时顺延至 v1.3.0") == false {
		t.Error("应提示顺延到已有下个版本 v1.3.0")
	}
	for _, secret := range []string{"私有备注：", "不要外泄", "旧版本", "未排期完成", "这段未完成文案不应进入公告"} {
		if tt.HasText(secret) {
			t.Errorf("界面泄露了私有备注或未完成发布文案 %q", secret)
		}
	}
	if !tt.HasText("公告仅使用发布文案或标题，不会导出私有备注") {
		t.Error("缺少隐私说明")
	}

	// 已发布版本：展示归档时间与状态，不展示「发布归档」按钮。
	releaseClick(t, tt, "选择版本 v1.1.0")
	for _, want := range []string{"归档于", "已完成 1 / 1 · 100%", "上一版发布文案", "自定义文案", "该版本的全部需求均已归档"} {
		if !tt.HasText(want) {
			t.Errorf("已发布版本详情缺少 %q\n当前文本: %v", want, tt.Texts())
		}
	}
	if tt.HasText("发布归档") {
		t.Error("已发布版本不应再出现「发布归档」按钮")
	}
	if !tt.HasText("复制 GitHub Markdown") || !tt.HasText("复制 QQ 简洁公告") {
		t.Error("已发布版本仍应支持复制公告")
	}

	// 未排期分组：展示待办/已完成需求，不提供复制按钮。
	releaseClick(t, tt, "未排期")
	for _, want := range []string{"未排期需求", "已完成 1 / 2 · 50%", "未排期的登录修复", "未排期的旧需求", "不进入任何版本公告", "未排期需求不参与发布归档"} {
		if !tt.HasText(want) {
			t.Errorf("未排期详情缺少 %q\n当前文本: %v", want, tt.Texts())
		}
	}
	if tt.HasExactText("复制 GitHub Markdown") || tt.HasExactText("复制 QQ 简洁公告") || tt.HasExactText("发布归档") {
		t.Error("未排期不应提供复制公告或发布归档")
	}
	releaseCheckInWindow(t, tt, 720, 480, "未排期需求", "尚未指定版本", "未排期的登录修复")

	// 关闭后重新打开：默认选中恢复为默认版本。
	releaseClick(t, tt, "关闭版本管理")
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.releasesOpen.Peek() || tt.HasExactText("关闭版本管理") || tt.HasExactText("新建版本") {
		t.Fatal("关闭版本管理失败")
	}
	a.openReleases()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if !a.releasesOpen.Peek() || !tt.HasText("已完成 0 / 1 · 0%") {
		t.Fatalf("重新打开后应回到默认版本 v1.3.0: %v", tt.Texts())
	}
	// Esc 关闭。
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.releasesOpen.Peek() || tt.HasExactText("关闭版本管理") {
		t.Fatal("Esc 应关闭版本管理对话框")
	}
	// 遮罩关闭。
	a.openReleases()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 8, Y: 8})
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.releasesOpen.Peek() {
		t.Fatal("点击遮罩应关闭版本管理对话框")
	}
}

func TestReleaseDialogCreateVersionAndProjectPath(t *testing.T) {
	a, st := newTestApp(t)
	seedReleaseSuite(a)
	tt := openReleaseTester(t, a, 720, 480)

	// 新建版本：空版本号被拒绝，不写入数据。
	releaseClick(t, tt, "新建版本")
	releaseCheckInWindow(t, tt, 720, 480, "新建版本", "版本号", "新版本号", "创建版本", "取消新建")
	releaseReplaceText(t, tt, "新版本号", "")
	releaseClick(t, tt, "创建版本")
	if !tt.HasText("请输入版本号") {
		t.Fatalf("空版本号应提示错误: %v", tt.Texts())
	}
	if got := len(a.data.Releases); got != 2 {
		t.Fatalf("空版本号不应登记版本，Releases=%d", got)
	}

	// 带首尾空格创建 v1.4.0，保存为未发布版本并自动选中。
	releaseReplaceText(t, tt, "新版本号", "  v1.4.0  ")
	releaseClick(t, tt, "创建版本")
	if !tt.HasText("已创建版本 v1.4.0") || !tt.HasText("已完成 0 / 0 · 0%") || !tt.HasText("这个版本下还没有需求") {
		t.Fatalf("创建版本后界面未更新: %v", tt.Texts())
	}
	saved, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range saved.Releases {
		if r.ProjectID == model.ProjectKogyokuFolio && r.Version == "v1.4.0" {
			found = true
			if r.PublishedAt != 0 {
				t.Fatalf("新建版本应为未发布，实际 PublishedAt=%d", r.PublishedAt)
			}
		}
	}
	if !found {
		t.Fatalf("新版本未落盘: %+v", saved.Releases)
	}
	if len(saved.Tasks) != len(a.data.Tasks) {
		t.Fatal("新建版本不应增删需求")
	}

	// 重复版本（忽略大小写与空白）被拒绝，回车不会误创建。
	releaseClick(t, tt, "新建版本")
	releaseReplaceText(t, tt, "新版本号", " V1.4.0 ")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("已存在") {
		t.Fatalf("重复版本应提示已存在: %v", tt.Texts())
	}
	releaseClick(t, tt, "取消新建")
	if tt.HasText("创建版本") {
		t.Fatalf("取消新建后应回到版本详情: %v", tt.Texts())
	}

	// 通过回车创建 v1.5.0（自动建议值 v1.4.1 之外的输入）。
	releaseClick(t, tt, "新建版本")
	releaseReplaceText(t, tt, "新版本号", "v1.5.0")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("已创建版本 v1.5.0") {
		t.Fatalf("回车创建版本失败: %v", tt.Texts())
	}
	saved, _ = st.Load()
	versions := saved.VersionsFor(model.ProjectKogyokuFolio)
	if strings.Join(versions, ",") != "v1.5.0,v1.4.0,v1.3.0,v1.2.0,v1.1.0" {
		t.Fatalf("版本列表 = %v", versions)
	}

	// 项目路径：设置时去掉资源管理器附带的引号与多余分隔符。
	releaseClick(t, tt, "设置路径")
	releaseCheckInWindow(t, tt, 720, 480, "项目路径", "保存路径", "取消路径")
	releaseReplaceText(t, tt, "项目路径", `  "D:\Code\Folio\"  `)
	releaseClick(t, tt, "保存路径")
	saved, _ = st.Load()
	proj, _ := saved.ProjectByID(model.ProjectKogyokuFolio)
	if proj.Path != `D:\Code\Folio` {
		t.Fatalf("项目路径 = %q, want D:\\Code\\Folio", proj.Path)
	}
	if !tt.HasText(`D:\Code\Folio`) || !tt.HasText("修改路径") || !tt.HasText("复制路径") {
		t.Fatalf("保存路径后展示不完整: %v", tt.Texts())
	}
	releaseClick(t, tt, "复制路径")
	if tt.Clipboard() != `D:\Code\Folio` || !tt.HasText("已复制项目路径") {
		t.Fatalf("复制路径失败: clipboard=%q texts=%v", tt.Clipboard(), tt.Texts())
	}

	// 切换项目：路径展示、选中版本随项目切换；再切回后路径保留。
	releaseClick(t, tt, "项目：日常杂项")
	if a.releaseProject != model.ProjectMisc {
		t.Fatalf("releaseProject = %q, want %q", a.releaseProject, model.ProjectMisc)
	}
	for _, want := range []string{"v9.0.0", "杂项需求", "已完成 0 / 1 · 0%", "未设置项目路径"} {
		if !tt.HasText(want) {
			t.Errorf("切换项目后缺少 %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText(`D:\Code\Folio`) {
		t.Error("切换项目后不应继续显示上一个项目的路径")
	}
	releaseClick(t, tt, "项目：小玉云笈")
	if a.releaseProject != model.ProjectKogyokuFolio || !tt.HasText(`D:\Code\Folio`) {
		t.Fatalf("切回项目后路径未保留: project=%q texts=%v", a.releaseProject, tt.Texts())
	}

	// 修改路径并清空：空值等价于清除，取消编辑不改数据。
	releaseClick(t, tt, "修改路径")
	releaseReplaceText(t, tt, "项目路径", "")
	releaseClick(t, tt, "取消路径")
	saved, _ = st.Load()
	proj, _ = saved.ProjectByID(model.ProjectKogyokuFolio)
	if proj.Path != `D:\Code\Folio` {
		t.Fatalf("取消路径编辑不应改写数据: %q", proj.Path)
	}
	releaseClick(t, tt, "修改路径")
	releaseReplaceText(t, tt, "项目路径", "   ")
	releaseClick(t, tt, "保存路径")
	saved, _ = st.Load()
	proj, _ = saved.ProjectByID(model.ProjectKogyokuFolio)
	if proj.Path != "" || !tt.HasText("未设置项目路径") {
		t.Fatalf("清空路径失败: path=%q texts=%v", proj.Path, tt.Texts())
	}

	// Esc 关闭。
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.releasesOpen.Peek() {
		t.Fatal("Esc 应关闭版本管理")
	}
}

func TestReleaseDialogPublishCarryAndCopy(t *testing.T) {
	a, st := newTestApp(t)
	seedReleaseSuite(a)
	tt := openReleaseTester(t, a, 720, 480)

	const wantMD = "## 小玉云笈 v1.2.0\n\n### 新功能\n- 全新的版本管理面板\n\n### Bug 修复\n- 修复发布归档时的时间显示"
	const wantQQ = "【小玉云笈 v1.2.0 更新】\n新功能：全新的版本管理面板\nBug 修复：修复发布归档时的时间显示"
	if got := a.data.GitHubMarkdown(model.ProjectKogyokuFolio, "v1.2.0"); got != wantMD {
		t.Fatalf("模型 Markdown = %q", got)
	}

	// 选中 v1.2.0 并复制两种公告：仅包含已完成需求，绝不包含私有备注或未完成文案。
	releaseClick(t, tt, "选择版本 v1.2.0")
	releaseClick(t, tt, "复制 GitHub Markdown")
	if got := tt.Clipboard(); got != wantMD {
		t.Fatalf("GitHub Markdown 剪贴板:\n%s\nwant:\n%s", got, wantMD)
	}
	if !tt.HasText("已复制 GitHub Markdown 到剪贴板") {
		t.Fatalf("缺少复制成功反馈: %v", tt.Texts())
	}
	releaseClick(t, tt, "复制 QQ 简洁公告")
	if got := tt.Clipboard(); got != wantQQ {
		t.Fatalf("QQ 公告剪贴板:\n%s\nwant:\n%s", got, wantQQ)
	}
	if !tt.HasText("已复制 QQ 简洁公告到剪贴板") {
		t.Fatalf("缺少 QQ 复制成功反馈: %v", tt.Texts())
	}
	for _, out := range []string{wantMD, wantQQ} {
		for _, secret := range []string{"私有备注", "不要外泄", "旧版本", "未完成文案", "尚未完成", "优化顺延提示文案", "版本管理原始标题"} {
			if strings.Contains(out, secret) {
				t.Errorf("公告泄露了 %q:\n%s", secret, out)
			}
		}
	}

	// 打开发布归档表单：默认顺延到已有下个版本 v1.3.0。
	releaseClick(t, tt, "发布归档 v1.2.0")
	releaseCheckInWindow(t, tt, 720, 480, "确认发布归档", "返回版本详情", "顺延到版本", "顺延目标版本")
	for _, want := range []string{"发布归档 v1.2.0", "已完成并归档", "未完成顺延", "将把 2 条未完成需求顺延至已有版本 v1.3.0"} {
		if !tt.HasText(want) {
			t.Fatalf("发布表单缺少 %q: %v", want, tt.Texts())
		}
	}

	// 非法顺延目标：不高于当前版本 / 已发布版本，都不能提交。
	releaseReplaceText(t, tt, "顺延目标版本", "v1.2.0")
	releaseClick(t, tt, "确认发布归档")
	if !tt.HasText("顺延版本应高于当前版本 v1.2.0") {
		t.Fatalf("应提示顺延版本过低: %v", tt.Texts())
	}
	releaseReplaceText(t, tt, "顺延目标版本", "v1.1.0")
	releaseClick(t, tt, "确认发布归档")
	if !tt.HasText("顺延版本应高于当前版本 v1.2.0") {
		t.Fatalf("低于当前版本的已发布版本也不能作为顺延目标: %v", tt.Texts())
	}
	if len(a.data.Releases) != 2 {
		t.Fatalf("校验失败不应写入数据: %+v", a.data.Releases)
	}
	if rel, _ := a.data.ReleaseFor(model.ProjectKogyokuFolio, "v1.2.0"); rel.PublishedAt != 0 {
		t.Fatalf("校验失败不应发布版本: %+v", rel)
	}

	// 返回详情不产生改动，再次进入并使用默认目标发布。
	releaseClick(t, tt, "返回版本详情")
	if !tt.HasText("发布归档 v1.2.0") {
		t.Fatalf("返回详情失败: %v", tt.Texts())
	}
	releaseClick(t, tt, "发布归档 v1.2.0")
	releaseClick(t, tt, "确认发布归档")

	before, after := testBase(), tt.Now()
	saved, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	rel, ok := saved.ReleaseFor(model.ProjectKogyokuFolio, "v1.2.0")
	if !ok || rel.PublishedAt < before.Add(-time.Hour).UnixMilli() || rel.PublishedAt > after.Add(time.Minute).UnixMilli() {
		t.Fatalf("v1.2.0 未正确归档: %+v (window %d..%d)", rel, before.UnixMilli(), after.UnixMilli())
	}
	nextRel, ok := saved.ReleaseFor(model.ProjectKogyokuFolio, "v1.3.0")
	if !ok || nextRel.PublishedAt != 0 {
		t.Fatalf("v1.3.0 应保持未发布: %+v", nextRel)
	}
	for _, id := range []string{"f1", "f2"} {
		task, _ := saved.TaskByID(id)
		if task.Version != "v1.2.0" || !task.IsDone() {
			t.Errorf("已完成需求 %s 应留在 v1.2.0: %+v", id, task)
		}
	}
	f1, _ := saved.TaskByID("f1")
	if f1.ReleaseNote != "全新的版本管理面板" || f1.Note != "私有备注：不要外泄 A" {
		t.Errorf("发布不应改写发布文案或私有备注: %+v", f1)
	}
	for _, id := range []string{"f3", "f4"} {
		task, _ := saved.TaskByID(id)
		if task.Version != "v1.3.0" || task.IsDone() {
			t.Errorf("未完成需求 %s 应顺延到 v1.3.0: %+v", id, task)
		}
	}
	f3, _ := saved.TaskByID("f3")
	if f3.Note != "私有备注：不要外泄 C" || f3.Stage != model.StageDoing || f3.ReleaseNote == "" {
		t.Errorf("顺延不应改写备注、阶段或发布文案: %+v", f3)
	}
	if !tt.HasText("已发布 v1.2.0，2 条未完成需求已顺延至 v1.3.0") || !tt.HasText("已发布") || !tt.HasText("归档于") {
		t.Fatalf("发布后界面未更新: %v", tt.Texts())
	}
	if tt.HasText("确认发布归档") || tt.HasText("发布归档 v1.2.0") {
		t.Fatalf("发布后应退出发布表单: %v", tt.Texts())
	}
	// 发布后公告仍只含已完成需求，未完成任务已从 v1.2.0 移走。
	if got := a.data.GitHubMarkdown(model.ProjectKogyokuFolio, "v1.2.0"); got != wantMD {
		t.Fatalf("发布后公告 = %q", got)
	}
	releaseClick(t, tt, "复制 GitHub Markdown")
	if got := tt.Clipboard(); got != wantMD {
		t.Fatalf("发布后复制的公告 = %q", got)
	}

	// v1.3.0 现在有 3 条未完成需求（含被顺延的 2 条）。
	releaseClick(t, tt, "选择版本 v1.3.0")
	for _, want := range []string{"已完成 0 / 3 · 0%", "下个版本已有需求", "优化顺延提示文案", "尚未完成的统计面板", "未完成 3 条 · 发布时顺延至 v1.3.1"} {
		if !tt.HasText(want) {
			t.Errorf("v1.3.0 详情缺少 %q: %v", want, tt.Texts())
		}
	}

	// 没有更高的已知版本时自动递增建议 v1.3.1，并自动登记。
	releaseClick(t, tt, "发布归档 v1.3.0")
	if !tt.HasText("保存后会自动登记新版本 v1.3.1，并把 3 条未完成需求顺延过去") {
		t.Fatalf("缺少自动递增顺延提示: %v", tt.Texts())
	}
	releaseClick(t, tt, "确认发布归档")
	saved, _ = st.Load()
	if rel, ok := saved.ReleaseFor(model.ProjectKogyokuFolio, "v1.3.1"); !ok || rel.PublishedAt != 0 {
		t.Fatalf("应自动登记 v1.3.1: %+v", rel)
	}
	if rel, ok := saved.ReleaseFor(model.ProjectKogyokuFolio, "v1.3.0"); !ok || rel.PublishedAt <= 0 {
		t.Fatalf("v1.3.0 应已归档: %+v", rel)
	}
	for _, id := range []string{"f3", "f4", "f6"} {
		task, _ := saved.TaskByID(id)
		if task.Version != "v1.3.1" {
			t.Errorf("%s 应顺延至 v1.3.1，实际 %q", id, task.Version)
		}
	}
	if !tt.HasText("已发布 v1.3.0，3 条未完成需求已顺延至 v1.3.1") {
		t.Fatalf("缺少自动顺延反馈: %v", tt.Texts())
	}

	// v1.3.0 没有已完成需求：复制公告给出提醒且不覆盖剪贴板。
	beforeClip := tt.Clipboard()
	releaseClick(t, tt, "复制 GitHub Markdown")
	if got := tt.Clipboard(); got != beforeClip {
		t.Fatalf("空公告不应覆盖剪贴板: %q", got)
	}
	if !tt.HasText("该版本还没有已完成的需求，暂时没有可复制的公告") {
		t.Fatalf("缺少空公告提示: %v", tt.Texts())
	}

	// 已发布版本后来又被挂上未完成需求：提供「顺延未完成」，且不改归档时间。
	d := a.data.Clone()
	oldRel, _ := d.ReleaseFor(model.ProjectKogyokuFolio, "v1.2.0")
	releaseSeedTaskTo(d, "f7", "误挂到已发布版本的需求", model.ProjectKogyokuFolio, "v1.2.0")
	if !a.Commit(d) {
		t.Fatal("外部追加任务失败")
	}
	tt.Advance(280 * time.Millisecond)
	tt.Frame()
	releaseClick(t, tt, "选择版本 v1.2.0")
	if !tt.HasText("顺延未完成") || !tt.HasText("仍有 1 条未完成需求挂在该已发布版本，可顺延到新版本") {
		t.Fatalf("已发布版本带未完成需求时应提供顺延入口: %v", tt.Texts())
	}
	releaseClick(t, tt, "顺延未完成")
	if !tt.HasText("顺延未完成需求") || !tt.HasText("将把 1 条未完成需求顺延至已有版本 v1.3.1") {
		t.Fatalf("顺延未完成表单不完整: %v", tt.Texts())
	}
	releaseClick(t, tt, "确认顺延未完成")
	saved, _ = st.Load()
	f7, _ := saved.TaskByID("f7")
	if f7 == nil || f7.Version != "v1.3.1" {
		t.Fatalf("f7 应顺延至 v1.3.1: %+v", f7)
	}
	if rel, _ := saved.ReleaseFor(model.ProjectKogyokuFolio, "v1.2.0"); rel.PublishedAt != oldRel.PublishedAt {
		t.Fatalf("顺延未完成不应改动归档时间: %d → %d", oldRel.PublishedAt, rel.PublishedAt)
	}
	if !tt.HasText("已将 1 条未完成需求顺延至 v1.3.1") {
		t.Fatalf("缺少顺延反馈: %v", tt.Texts())
	}
	if tt.HasText("确认顺延未完成") {
		t.Fatalf("顺延后应回到详情: %v", tt.Texts())
	}

	// 最终所有版本与任务仍保持一致。
	versions := a.data.VersionsFor(model.ProjectKogyokuFolio)
	if strings.Join(versions, ",") != "v1.3.1,v1.3.0,v1.2.0,v1.1.0" {
		t.Fatalf("版本列表 = %v", versions)
	}
}

// releaseSeedTaskTo 在克隆数据上追加一条待办，供测试模拟外部修改。
func releaseSeedTaskTo(d *model.Data, id, title, projectID, version string) {
	d.Tasks = append(d.Tasks, model.Task{
		ID: id, Title: title, ProjectID: projectID, Type: model.TypeFeat, Status: model.StatusTodo,
		Version: version, CreatedAt: testBase().Add(-time.Hour).UnixMilli(),
	})
}

func TestReleaseDialogEmptyStateAndDarkTheme(t *testing.T) {
	a, _ := newTestApp(t)
	next := a.data.Clone()
	next.Settings.Theme = model.ThemeDark
	if !a.Commit(next) {
		t.Fatal("切换深色主题失败")
	}
	tt := openReleaseTester(t, a, 720, 480)
	if !a.dark || a.pal != paletteFor(true) {
		t.Fatal("深色主题未生效")
	}
	for _, want := range []string{"版本管理", "还没有版本", "未排期", "未排期需求", "已完成 0 / 0 · 0%", "暂无未排期需求", "未设置项目路径"} {
		if !tt.HasText(want) {
			t.Errorf("空状态缺少 %q: %v", want, tt.Texts())
		}
	}
	if tt.HasExactText("复制 GitHub Markdown") || tt.HasExactText("复制 QQ 简洁公告") || tt.HasExactText("发布归档") {
		t.Errorf("空项目未排期不应提供复制或发布: %v", tt.Texts())
	}
	releaseCheckInWindow(t, tt, 720, 480, "版本管理", "关闭版本管理", "新建版本", "设置路径", "选择未排期（0 条）", "暂无未排期需求")

	// 深色下新建版本表单与发布表单也保持在窗口内。
	releaseClick(t, tt, "新建版本")
	releaseCheckInWindow(t, tt, 720, 480, "新建版本", "版本号", "新版本号", "创建版本", "取消新建")
	releaseReplaceText(t, tt, "新版本号", "v0.1.0")
	releaseClick(t, tt, "创建版本")
	if !tt.HasText("已创建版本 v0.1.0") || !tt.HasText("待发布") {
		t.Fatalf("深色下创建版本失败: %v", tt.Texts())
	}
	releaseClick(t, tt, "发布归档 v0.1.0")
	releaseCheckInWindow(t, tt, 720, 480, "发布归档 v0.1.0", "确认发布归档", "返回版本详情")
	if !tt.HasText("该版本的需求均已完成，发布时无需顺延。") {
		t.Fatalf("空版本发布表单缺少提示: %v", tt.Texts())
	}
	releaseClick(t, tt, "确认发布归档")
	if !tt.HasText("已发布 v0.1.0 并完成归档") || !tt.HasText("这个版本下还没有需求") || !tt.HasText("归档于") {
		t.Fatalf("空版本发布结果异常: %v", tt.Texts())
	}
	releaseCheckInWindow(t, tt, 720, 480, "已发布", "选择版本 v0.1.0", "复制 GitHub Markdown", "复制 QQ 简洁公告", "关闭版本管理")
}

func TestReleasePublishRejectsPublishedCarryTarget(t *testing.T) {
	a, st := newTestApp(t)
	base := testBase()
	c := base.Add(-time.Hour).UnixMilli()
	releaseSeedTask(a, "p1", "待顺延需求一", model.ProjectKogyokuFolio, "v1.2.0", model.TypeFeat, model.StatusTodo, "", "", "", c, 0)
	releaseSeedTask(a, "p2", "已归档需求", model.ProjectKogyokuFolio, "v1.2.0", model.TypeBug, model.StatusDone, "", "", "", c+1, c+100)
	a.data.Releases = append(a.data.Releases, model.Release{
		ProjectID: model.ProjectKogyokuFolio, Version: "v1.3.0", PublishedAt: base.Add(-24 * time.Hour).UnixMilli(),
	})
	tt := openReleaseTester(t, a, 720, 480)

	// 默认选中唯一的待发布版本 v1.2.0；下个版本建议跳过已发布的 v1.3.0，自动递增为 v1.2.1。
	for _, want := range []string{"已完成 1 / 2 · 50%", "未完成 1 条 · 发布时顺延至 v1.2.1", "已发布"} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q: %v", want, tt.Texts())
		}
	}
	releaseClick(t, tt, "发布归档 v1.2.0")
	if !tt.HasText("保存后会自动登记新版本 v1.2.1，并把 1 条未完成需求顺延过去") {
		t.Fatalf("默认顺延目标应跳过已发布版本: %v", tt.Texts())
	}
	// 手动输入更高的已发布版本：提示不能顺延到已发布版本并阻止提交。
	releaseReplaceText(t, tt, "顺延目标版本", "v1.3.0")
	if !tt.HasText("不能顺延到已发布版本 v1.3.0") {
		t.Fatalf("缺少已发布版本校验提示: %v", tt.Texts())
	}
	releaseClick(t, tt, "确认发布归档")
	if !tt.HasText("不能顺延到已发布版本 v1.3.0") {
		t.Fatalf("提交后仍应显示校验错误: %v", tt.Texts())
	}
	if rel, _ := a.data.ReleaseFor(model.ProjectKogyokuFolio, "v1.2.0"); rel.PublishedAt != 0 {
		t.Fatalf("校验失败不应发布: %+v", rel)
	}
	if p1, ok := a.data.TaskByID("p1"); !ok || p1.Version != "v1.2.0" {
		t.Fatalf("校验失败不应移动需求: %+v", p1)
	}
	// 改为合法的自动递增目标后发布成功。
	releaseReplaceText(t, tt, "顺延目标版本", "v1.2.1")
	releaseClick(t, tt, "确认发布归档")
	saved, _ := st.Load()
	if rel, ok := saved.ReleaseFor(model.ProjectKogyokuFolio, "v1.2.1"); !ok || rel.PublishedAt != 0 {
		t.Fatalf("应登记 v1.2.1: %+v", rel)
	}
	if p1, _ := saved.TaskByID("p1"); p1.Version != "v1.2.1" {
		t.Fatalf("p1 应顺延至 v1.2.1: %+v", p1)
	}
}

func TestReleaseDialogLargerWindowAndReadOnly(t *testing.T) {
	// 880x610 下的大窗口布局：双栏舒展且全部在窗口内。
	a, _ := newTestApp(t)
	seedReleaseSuite(a)
	tt := openReleaseTester(t, a, 880, 610)
	releaseClick(t, tt, "选择版本 v1.2.0")
	releaseCheckInWindow(t, tt, 880, 610, "版本管理", "选择版本 v1.2.0", "全新的版本管理面板", "复制 GitHub Markdown", "复制 QQ 简洁公告", "发布归档 v1.2.0", "公告仅使用发布文案或标题，不会导出私有备注")
	tt.Close()

	// 只读临时模式：界面可打开并浏览，但创建版本与保存路径不落盘。
	path := filepath.Join(t.TempDir(), "readonly.json")
	backing := store.New(path)
	if err := backing.Save(releaseReadOnlySeed()); err != nil {
		t.Fatal(err)
	}
	st := store.New(path)
	data, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	ro := New(st, data, errors.New("模拟读取失败"))
	ro.releaseProject = model.ProjectKogyokuFolio
	rt := ui.NewTesterWith(ro.View, 720, 480, ui.TesterOptions{Now: testBase()})
	defer rt.Close()
	rt.Advance(60 * time.Millisecond)
	ro.openReleases()
	rt.Advance(320 * time.Millisecond)
	rt.Frame()
	if !rt.HasText("版本管理") || !rt.HasText("v1.2.0") {
		t.Fatalf("只读模式应能打开并浏览版本管理: %v", rt.Texts())
	}
	releaseClick(t, rt, "新建版本")
	releaseReplaceText(t, rt, "新版本号", "v9.9.9")
	releaseClick(t, rt, "创建版本")
	if !rt.HasText("保存失败，未创建版本") {
		t.Fatalf("只读模式应提示保存失败: %v", rt.Texts())
	}
	if _, ok := ro.data.ReleaseFor(model.ProjectKogyokuFolio, "v9.9.9"); ok {
		t.Fatal("只读模式不应把新版本写入内存数据")
	}
	releaseClick(t, rt, "取消新建")
	releaseClick(t, rt, "设置路径")
	releaseReplaceText(t, rt, "项目路径", `D:\RO`)
	releaseClick(t, rt, "保存路径")
	roProj, _ := ro.data.ProjectByID(model.ProjectKogyokuFolio)
	if !rt.HasText("项目路径保存失败") || roProj.Path == `D:\RO` {
		t.Fatalf("只读模式不应保存项目路径: %v %+v", rt.Texts(), ro.data.Projects)
	}
	releaseClick(t, rt, "取消路径")
	releaseClick(t, rt, "关闭版本管理")
	rt.Advance(300 * time.Millisecond)
	rt.Frame()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("只读模式不应删除原文件: %v", err)
	}
	saved, err := store.New(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Releases) != 0 {
		t.Fatalf("只读模式不应改写磁盘数据: %+v", saved.Releases)
	}
}

func TestReleaseFilterRoundTrip(t *testing.T) {
	a, _ := newTestApp(t)
	seedReleaseSuite(a)
	tt := openReleaseTester(t, a, 720, 480)
	releaseClick(t, tt, "选择版本 v1.2.0")
	releaseClick(t, tt, "查看版本待办")
	if a.releasesOpen.Peek() || a.listPage().total != 2 || a.versionFilter != "v1.2.0" {
		t.Fatal(tt.Texts())
	}
	a.draftSig.Set("补充测试")
	a.submitDraft()
	tt.Advance(400 * time.Millisecond)
	if a.listPage().total != 3 {
		t.Fatal(tt.Texts())
	}
	releaseClick(t, tt, "版本管理")
	if !tt.HasText("已完成 2 / 5") {
		t.Fatal(tt.Texts())
	}
	releaseClick(t, tt, "查看版本已完成")
	if a.viewKind != model.ViewDone || a.listPage().total != 2 || a.versionFilter != "v1.2.0" {
		t.Fatal(tt.Texts())
	}
}

func TestOpenReleasesProjectFallback(t *testing.T) {
	a, _ := newTestApp(t)
	// 未指定 releaseProject 时回退到速录所属项目（默认第一个项目）。
	a.openReleases()
	if !a.releasesOpen.Peek() || a.releaseProject != model.ProjectKogyokuBox {
		t.Fatalf("默认回退项目 = %q, open=%v", a.releaseProject, a.releasesOpen.Peek())
	}
	a.releasesOpen.Set(false)
	// 无效的 releaseProject 优先回退到当前项目卷宗视图。
	a.releaseProject = "missing"
	a.projectID = model.ProjectKogyokuFolio
	a.openReleases()
	if a.releaseProject != model.ProjectKogyokuFolio {
		t.Fatalf("项目视图回退 = %q", a.releaseProject)
	}
	a.releasesOpen.Set(false)
	// 版本筛选视图优先于速录项目。
	a.releaseProject = ""
	a.projectID = ""
	a.versionProject = model.ProjectMisc
	a.composerProject = model.ProjectKogyokuBox
	a.openReleases()
	if a.releaseProject != model.ProjectMisc {
		t.Fatalf("版本筛选项目回退 = %q", a.releaseProject)
	}
	a.releasesOpen.Set(false)
	// 当前不是项目视图、也没有版本筛选时回退到速录项目。
	a.releaseProject = ""
	a.versionProject = ""
	a.composerProject = model.ProjectMisc
	a.openReleases()
	if a.releaseProject != model.ProjectMisc {
		t.Fatalf("速录项目回退 = %q", a.releaseProject)
	}
	a.releasesOpen.Set(false)
	// 已指定的有效项目保持不变。
	a.releaseProject = model.ProjectKogyokuFolio
	a.openReleases()
	if a.releaseProject != model.ProjectKogyokuFolio {
		t.Fatalf("有效项目不应被覆盖: %q", a.releaseProject)
	}
}

func releaseReadOnlySeed() *model.Data {
	d := model.DefaultData()
	seedReleaseSuite(&App{data: d})
	// 上面的 seed 会追加 v1.1.0 / v1.3.0 两个登记版本；只读用例只关心能否浏览 v1.2.0。
	d.Releases = nil
	return d
}

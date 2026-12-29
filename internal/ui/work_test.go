package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"kogyokufolio/internal/model"
	"kogyokufolio/internal/store"
)

// testWorkPNG 生成一张纯色 PNG，用于隔离测试截图粘贴与拖入图片。
func testWorkPNG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newWorkTester(t *testing.T, a *App, w, h int) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(a.View, float32(w), float32(h), ui.TesterOptions{Now: testBase()})
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return tt
}

func workClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击 %q 失败: %v\ntexts=%v", label, err, tt.Texts())
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
}

func savedWorkTask(t *testing.T, st *store.Store) model.Task {
	t.Helper()
	saved, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Tasks) != 1 {
		t.Fatalf("期望 1 条任务，实际 %d", len(saved.Tasks))
	}
	return saved.Tasks[0]
}

// TestWorkSubtasksProgressAndPersistence 验证开发面板子任务的新增、勾选、撤回、移除、进度与落盘。
func TestWorkSubtasksProgressAndPersistence(t *testing.T) {
	a, st := newTestApp(t)
	seedTask(a, "target", "构建开发面板", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, testBase().UnixMilli(), nil, nil)
	d := a.data.Clone()
	d.Tasks[0].Note = "备注保持"
	d.Tasks[0].ReleaseNote = "旧说明"
	d.Tasks[0].Links = []string{"https://example.com/doc"}
	d.Tasks[0].Version = "1.2.0"
	d.Tasks[0].Stage = model.StageDoing
	d.Tasks[0].Pinned = true
	if !a.Commit(d) {
		t.Fatal("准备测试数据失败")
	}
	a.openWork("target")
	tt := newWorkTester(t, a, 880, 760)

	for _, want := range []string{"开发面板", "子任务", "已完成 0 / 0", "关联资料", "对外更新说明"} {
		if !tt.HasText(want) {
			t.Fatalf("面板缺少 %q: %v", want, tt.Texts())
		}
	}

	// 空内容不应创建子任务，并给出轻提示。
	workClick(t, tt, "添加子任务")
	if len(a.data.Tasks[0].Subtasks) != 0 || !tt.HasText("先输入子任务内容") {
		t.Fatalf("空子任务不应写入: %v %v", a.data.Tasks[0].Subtasks, tt.Texts())
	}

	if err := tt.Focus("新子任务"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("拆分步骤一")
	workClick(t, tt, "添加子任务")
	if got := savedWorkTask(t, st); len(got.Subtasks) != 1 || got.Subtasks[0].Title != "拆分步骤一" || got.Subtasks[0].Done {
		t.Fatalf("子任务未正确落盘: %+v", got.Subtasks)
	}
	if !tt.HasText("已完成 0 / 1") {
		t.Fatalf("进度未更新: %v", tt.Texts())
	}

	// 输入框成功后清空：直接继续输入应得到第二条独立子任务。
	if err := tt.Focus("新子任务"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("拆分步骤二")
	workClick(t, tt, "添加子任务")
	got := savedWorkTask(t, st)
	if len(got.Subtasks) != 2 || got.Subtasks[1].Title != "拆分步骤二" {
		t.Fatalf("连续添加子任务失败: %+v", got.Subtasks)
	}
	if !tt.HasText("已完成 0 / 2") {
		t.Fatalf("进度未更新: %v", tt.Texts())
	}

	workClick(t, tt, "标记子任务完成：拆分步骤一")
	got = savedWorkTask(t, st)
	if !got.Subtasks[0].Done || got.Subtasks[1].Done || !tt.HasText("已完成 1 / 2") {
		t.Fatalf("勾选子任务未生效: %+v %v", got.Subtasks, tt.Texts())
	}
	workClick(t, tt, "撤回子任务：拆分步骤一")
	if got = savedWorkTask(t, st); got.Subtasks[0].Done || !tt.HasText("已完成 0 / 2") {
		t.Fatalf("撤回子任务未生效: %+v %v", got.Subtasks, tt.Texts())
	}
	workClick(t, tt, "标记子任务完成：拆分步骤一")
	workClick(t, tt, "移除子任务：拆分步骤二")
	got = savedWorkTask(t, st)
	if len(got.Subtasks) != 1 || got.Subtasks[0].Title != "拆分步骤一" || !got.Subtasks[0].Done || !tt.HasText("已完成 1 / 1") {
		t.Fatalf("移除子任务未生效: %+v %v", got.Subtasks, tt.Texts())
	}

	// 子任务编辑不得覆盖其它字段。
	if got.Note != "备注保持" || got.ReleaseNote != "旧说明" || got.Version != "1.2.0" || got.Stage != model.StageDoing ||
		!got.Pinned || !slices.Equal(got.Links, []string{"https://example.com/doc"}) {
		t.Fatalf("子任务操作覆盖了其它字段: %+v", got)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if a.workOpen.Peek() || tt.HasText("关闭开发面板") {
		t.Fatalf("Esc 应关闭开发面板: %v", tt.Texts())
	}
}

// TestWorkLinksValidationActionsAndPersistence 验证关联路径 / http(s) 链接、复制、定位与拦截不安全协议。
func TestWorkLinksValidationActionsAndPersistence(t *testing.T) {
	var revealed []string
	workRevealHook = func(abs string) error {
		revealed = append(revealed, abs)
		return nil
	}
	t.Cleanup(func() { workRevealHook = nil })

	a, st := newTestApp(t)
	seedTask(a, "target", "整理关联资料", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, testBase().UnixMilli(), nil, nil)
	d := a.data.Clone()
	d.Tasks[0].ReleaseNote = "说明保持"
	d.Tasks[0].Subtasks = []model.Subtask{{Title: "保留", Done: true}}
	d.Tasks[0].Version = "2.0.0"
	if !a.Commit(d) {
		t.Fatal("准备测试数据失败")
	}
	a.openWork("target")
	tt := newWorkTester(t, a, 880, 760)

	// 非 http(s) 协议被拒绝。
	if err := tt.Focus("关联路径或链接"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type("javascript:alert(1)")
	workClick(t, tt, "关联")
	if len(a.data.Tasks[0].Links) != 0 || !tt.HasText("仅支持 http(s) 链接或本地路径") {
		t.Fatalf("不安全链接不应被接受: %v %v", a.data.Tasks[0].Links, tt.Texts())
	}
	if err := tt.Focus("关联路径或链接"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("file:///C:/Windows/System32/cmd.exe")
	workClick(t, tt, "关联")
	if len(a.data.Tasks[0].Links) != 0 {
		t.Fatalf("file 协议不应被接受: %v", a.data.Tasks[0].Links)
	}

	// 合法 http(s) 链接。
	if err := tt.Focus("关联路径或链接"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("https://example.com/doc")
	workClick(t, tt, "关联")
	got := savedWorkTask(t, st)
	if !slices.Equal(got.Links, []string{"https://example.com/doc"}) {
		t.Fatalf("http(s) 链接未保存: %+v", got.Links)
	}

	// 本地文件路径（含空格）。
	workFile := filepath.Join(t.TempDir(), "设计 稿.txt")
	if err := os.WriteFile(workFile, []byte("spec"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("关联路径或链接"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Type(workFile)
	workClick(t, tt, "关联")
	workFile = filepath.Clean(workFile)
	got = savedWorkTask(t, st)
	if !slices.Equal(got.Links, []string{"https://example.com/doc", workFile}) {
		t.Fatalf("本地路径未保存: %+v", got.Links)
	}

	// 打开链接只进入浏览器，定位文件只调用资源管理器钩子。
	workClick(t, tt, "打开链接：https://example.com/doc")
	if opened := tt.OpenedURLs(); len(opened) != 1 || opened[0] != "https://example.com/doc" {
		t.Fatalf("链接未交给默认浏览器: %v", opened)
	}
	workClick(t, tt, "复制链接：https://example.com/doc")
	if tt.Clipboard() != "https://example.com/doc" {
		t.Fatalf("复制链接失败: %q", tt.Clipboard())
	}
	workClick(t, tt, "定位："+workFile)
	if len(revealed) != 1 || revealed[0] != workFile {
		t.Fatalf("本地文件应只定位资源管理器: %v", revealed)
	}
	if opened := tt.OpenedURLs(); len(opened) != 1 {
		t.Fatalf("定位本地文件不应调用浏览器: %v", opened)
	}
	workClick(t, tt, "复制路径："+workFile)
	if tt.Clipboard() != workFile {
		t.Fatalf("复制路径失败: %q", tt.Clipboard())
	}
	workClick(t, tt, "移除关联："+workFile)
	got = savedWorkTask(t, st)
	if !slices.Equal(got.Links, []string{"https://example.com/doc"}) {
		t.Fatalf("移除关联失败: %+v", got.Links)
	}

	// 即使 data.json 中被写入恶意协议，也不得打开或复制为可执行入口。
	d = a.data.Clone()
	d.Tasks[0].Links = append(d.Tasks[0].Links, "javascript:alert(1)", "file:///C:/Windows/System32/cmd.exe")
	if !a.Commit(d) {
		t.Fatal("写入恶意链接测试数据失败")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	tt.SetClipboard("基线")
	workClick(t, tt, "定位：javascript:alert(1)")
	if !tt.HasText("仅支持打开 http(s) 链接，已阻止不安全链接") {
		t.Fatalf("未拦截 javascript 链接: %v", tt.Texts())
	}
	workClick(t, tt, "定位：file:///C:/Windows/System32/cmd.exe")
	if len(tt.OpenedURLs()) != 1 || len(revealed) != 1 {
		t.Fatalf("恶意链接不应打开或定位: opened=%v revealed=%v", tt.OpenedURLs(), revealed)
	}
	workClick(t, tt, "复制路径：javascript:alert(1)")
	if tt.Clipboard() != "基线" {
		t.Fatalf("恶意链接不应复制到剪贴板: %q", tt.Clipboard())
	}

	if got = savedWorkTask(t, st); got.ReleaseNote != "说明保持" || got.Version != "2.0.0" || len(got.Subtasks) != 1 {
		t.Fatalf("关联资料操作覆盖了其它字段: %+v", got)
	}
}

// TestWorkAttachDroppedAndPasteScreenshot 验证拖入文件接管、图片入独立子目录且持久化相对路径、复制与粘贴截图。
func TestWorkAttachDroppedAndPasteScreenshot(t *testing.T) {
	var revealed []string
	workRevealHook = func(abs string) error {
		revealed = append(revealed, abs)
		return nil
	}
	t.Cleanup(func() {
		workRevealHook = nil
		workFilePicker = nil
	})

	a, st := newTestApp(t)
	seedTask(a, "target", "附加资料与截图", model.ProjectKogyokuBox, model.TypeFeat, model.StatusTodo, testBase().UnixMilli(), nil, nil)
	srcDir := t.TempDir()
	shotPath := filepath.Join(srcDir, "shot.png")
	shotBytes := testWorkPNG(t, 2, 2, color.RGBA{R: 220, G: 40, B: 70, A: 255})
	if err := os.WriteFile(shotPath, shotBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(srcDir, "规格 说明.txt")
	if err := os.WriteFile(specPath, []byte("spec"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 面板未打开时不应消费拖入事件。
	if a.AttachDropped([]string{shotPath}) {
		t.Fatal("没有打开详情或开发面板时应返回 false")
	}
	if len(a.data.Tasks[0].Links) != 0 {
		t.Fatalf("未打开面板时不应改动数据: %v", a.data.Tasks[0].Links)
	}

	a.openWork("target")
	tt := newWorkTester(t, a, 880, 760)
	if !a.AttachDropped([]string{shotPath, specPath}) {
		t.Fatal("开发面板打开时应接管拖入事件")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	got := savedWorkTask(t, st)
	if len(got.Links) != 2 {
		t.Fatalf("拖入应附加图片与文件路径: %+v", got.Links)
	}
	rel, fileLink := got.Links[0], got.Links[1]
	if filepath.IsAbs(rel) || !strings.HasPrefix(rel, workAssetsDir+"/target/") || !strings.HasSuffix(rel, ".png") {
		t.Fatalf("附加图片应持久化相对路径: %q", rel)
	}
	dataDir := filepath.Dir(st.Path())
	absImage := filepath.Join(dataDir, filepath.FromSlash(rel))
	data, err := os.ReadFile(absImage)
	if err != nil || !bytes.Equal(data, shotBytes) {
		t.Fatalf("附加图片未写入 data.json 同目录独立子目录: err=%v path=%s", err, absImage)
	}
	if fileLink != filepath.Clean(specPath) {
		t.Fatalf("非图片文件应记录绝对路径: got=%q want=%q", fileLink, filepath.Clean(specPath))
	}
	if !tt.HasText("shot.png") || !tt.HasText("规格 说明.txt") {
		t.Fatalf("关联资料列表未显示: %v", tt.Texts())
	}

	// 重复拖入同一批文件不应产生重复记录或重复拷贝。
	if !a.AttachDropped([]string{shotPath, specPath}) {
		t.Fatal("重复拖入仍应消费事件")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if got = savedWorkTask(t, st); len(got.Links) != 2 {
		t.Fatalf("重复拖入不应追加记录: %+v", got.Links)
	}

	// 复制粘贴截图：
	shot2 := testWorkPNG(t, 3, 3, color.RGBA{R: 30, G: 130, B: 220, A: 255})
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, shot2))))
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyV)
	tt.Advance(350 * time.Millisecond)
	got = savedWorkTask(t, st)
	if len(got.Links) != 3 {
		t.Fatalf("截图粘贴未附加: %+v", got.Links)
	}
	shotRel := got.Links[2]
	if filepath.IsAbs(shotRel) || !strings.HasPrefix(shotRel, workAssetsDir+"/target/") || !strings.HasSuffix(shotRel, ".png") {
		t.Fatalf("截图应持久化相对路径: %q", shotRel)
	}
	absShot := filepath.Join(dataDir, filepath.FromSlash(shotRel))
	if data, err := os.ReadFile(absShot); err != nil || !bytes.Equal(data, shot2) {
		t.Fatalf("截图文件内容不符: err=%v path=%s", err, absShot)
	}

	// 相对路径复制得到绝对路径，定位也只走资源管理器。
	workClick(t, tt, "复制路径："+shotRel)
	if tt.Clipboard() != absShot {
		t.Fatalf("复制相对路径应得到绝对路径: got=%q want=%q", tt.Clipboard(), absShot)
	}
	workClick(t, tt, "定位："+shotRel)
	if len(revealed) != 1 || revealed[0] != absShot {
		t.Fatalf("附加图片定位路径错误: %v", revealed)
	}
	workClick(t, tt, "移除关联："+shotRel)
	if got = savedWorkTask(t, st); len(got.Links) != 2 || slices.Contains(got.Links, shotRel) {
		t.Fatalf("移除附加图片失败: %+v", got.Links)
	}

	// 剪贴板为空时给出提示且不写入。
	tt.SetClipboardData(transfer.Data{})
	tt.Frame()
	workClick(t, tt, "粘贴截图")
	if !tt.HasText("剪贴板里没有可粘贴的截图") {
		t.Fatalf("空剪贴板缺少提示: %v", tt.Texts())
	}
	if got = savedWorkTask(t, st); len(got.Links) != 2 {
		t.Fatalf("空剪贴板不应改动关联资料: %+v", got.Links)
	}

	// 文件选择器仅通过测试钩子返回路径，不触碰系统窗口。
	picked := filepath.Join(srcDir, "补充.md")
	if err := os.WriteFile(picked, []byte("# note"), 0o644); err != nil {
		t.Fatal(err)
	}
	workFilePicker = func(*App) ([]string, error) { return []string{picked}, nil }
	workClick(t, tt, "选择文件…")
	got = savedWorkTask(t, st)
	if !slices.Contains(got.Links, filepath.Clean(picked)) {
		t.Fatalf("选择文件未附加: %+v", got.Links)
	}
}

// TestWorkAttachDroppedWhenDetailOpen 验证详情打开时拖入也由开发面板接管，关闭后归还普通导入。
func TestWorkAttachDroppedWhenDetailOpen(t *testing.T) {
	a, st := newTestApp(t)
	tt, click := openTestDetail(t, a, "详情拖入文件")
	file := filepath.Join(t.TempDir(), "设计.md")
	if err := os.WriteFile(file, []byte("# design"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.AttachDropped([]string{file}) {
		t.Fatal("详情打开时应接管拖入事件")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if got := savedWorkTask(t, st); !slices.Equal(got.Links, []string{filepath.Clean(file)}) {
		t.Fatalf("详情拖入未附加路径: %+v", got.Links)
	}
	click("关闭详情")
	if a.AttachDropped([]string{file}) {
		t.Fatal("详情关闭后不应继续接管拖入事件")
	}
}

// TestWorkReleaseNoteSavesAndHandlesFailure 验证对外更新说明的防抖保存、关闭刷新、手动保存、失败回滚与字段隔离。
func TestWorkReleaseNoteSavesAndHandlesFailure(t *testing.T) {
	a, st := newTestApp(t)
	seedTask(a, "target", "编辑更新说明", model.ProjectKogyokuBox, model.TypeOpt, model.StatusTodo, testBase().UnixMilli(), int64p(testBase().Add(time.Hour).UnixMilli()), nil)
	d := a.data.Clone()
	d.Tasks[0].Note = "内部备注"
	d.Tasks[0].ReleaseNote = "旧说明"
	d.Tasks[0].Subtasks = []model.Subtask{{Title: "已有步骤", Done: true}}
	d.Tasks[0].Links = []string{"https://example.com/a"}
	d.Tasks[0].Version = "1.4.0"
	d.Tasks[0].Stage = model.StageVerify
	d.Tasks[0].Pinned = true
	if !a.Commit(d) {
		t.Fatal("准备测试数据失败")
	}
	a.openWork("target")
	tt := newWorkTester(t, a, 880, 760)

	if err := tt.Focus("编辑对外更新说明"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("新增开发面板\n支持子任务")
	if !tt.HasText("编辑中…") {
		t.Fatalf("编辑更新说明时状态应为编辑中: %v", tt.Texts())
	}
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	got := savedWorkTask(t, st)
	if got.ReleaseNote != "新增开发面板\n支持子任务" {
		t.Fatalf("防抖保存更新说明失败: %q", got.ReleaseNote)
	}
	if !tt.HasText("已保存") || !tt.Focused("编辑对外更新说明") {
		t.Fatalf("保存状态或焦点错误: %v", tt.Texts())
	}
	if got.Note != "内部备注" || got.Version != "1.4.0" || got.Stage != model.StageVerify || !got.Pinned ||
		len(got.Subtasks) != 1 || !got.Subtasks[0].Done || !slices.Equal(got.Links, []string{"https://example.com/a"}) ||
		got.DueAt == nil || got.Title != "编辑更新说明" || got.Type != model.TypeOpt {
		t.Fatalf("更新说明保存覆盖了其它字段: %+v", got)
	}

	// 关闭前未到防抖时间的草稿应在关闭时立即落盘。
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("关闭前立即保存")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if a.workOpen.Peek() {
		t.Fatal("Esc 应关闭开发面板")
	}
	if got = savedWorkTask(t, st); got.ReleaseNote != "关闭前立即保存" {
		t.Fatalf("关闭时未刷新更新说明: %q", got.ReleaseNote)
	}

	// 重新打开后模拟磁盘写入失败：内存与草稿均回滚，并显示保存失败。
	a.openWork("target")
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if err := os.Remove(st.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(st.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("编辑对外更新说明"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("失败的新说明")
	workClick(t, tt, "保存更新说明")
	if !tt.HasText("保存失败") {
		t.Fatalf("保存失败时应显示失败状态: %v", tt.Texts())
	}
	if a.data.Tasks[0].ReleaseNote != "关闭前立即保存" {
		t.Fatalf("保存失败后内存数据不应被覆盖: %q", a.data.Tasks[0].ReleaseNote)
	}
	// 再次点击保存（草稿已回滚为旧值）不应把失败提示覆盖成已保存。
	workClick(t, tt, "保存更新说明")
	if !tt.HasText("保存失败") {
		t.Fatalf("失败状态不应被无改动保存覆盖: %v", tt.Texts())
	}
}

// TestWorkPanelFitsSmallWindowBothThemes 验证小窗口与深浅主题下开发面板可滚动、可操作且不出界。
func TestWorkPanelFitsSmallWindowBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		t.Run(name, func(t *testing.T) {
			a, _ := newTestApp(t)
			if dark {
				a.setTheme(model.ThemeDark)
			}
			seedTask(a, "target", "小窗口开发面板", model.ProjectKogyokuBox, model.TypeBug, model.StatusTodo, testBase().UnixMilli(), nil, nil)
			d := a.data.Clone()
			d.Tasks[0].Subtasks = []model.Subtask{{Title: "步骤一"}, {Title: "步骤二", Done: true}, {Title: "步骤三"}}
			d.Tasks[0].Links = []string{"https://example.com/" + strings.Repeat("long-path", 8)}
			d.Tasks[0].ReleaseNote = "首行更新说明\n第二行更新说明"
			if !a.Commit(d) {
				t.Fatal("准备测试数据失败")
			}
			a.openWork("target")
			tt := newWorkTester(t, a, 720, 480)

			for _, label := range []string{"开发面板", "关闭开发面板"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 720 || r.Y+r.H > 480 {
					t.Fatalf("小窗口下 %q 越界或缺失: %+v ok=%v texts=%v", label, r, ok, tt.Texts())
				}
			}
			img := tt.Image()
			if paper := img.RGBAAt(360, 35); paper.A != 255 || (paper.R < 100) != dark {
				t.Fatalf("开发面板未跟随主题: pixel=%v dark=%v", paper, dark)
			}

			// 在小窗口内滚动到更新说明并完成保存操作。
			for i := 0; i < 6; i++ {
				tt.Scroll(ui.Point{X: 360, Y: 260}, 0, 260)
				tt.Frame()
			}
			r, ok := tt.Find("保存更新说明")
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 720 || r.Y+r.H > 480 {
				t.Fatalf("滚动后更新说明按钮不可达: %+v ok=%v texts=%v", r, ok, tt.Texts())
			}
			workClick(t, tt, "保存更新说明")

			// 顶部关闭按钮不随内容滚动，始终可点。
			workClick(t, tt, "关闭开发面板")
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
			if a.workOpen.Peek() || tt.HasText("关闭开发面板") {
				t.Fatalf("关闭开发面板失败: %v", tt.Texts())
			}
		})
	}
}

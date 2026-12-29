package desktop

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// dockCheckAdvance 按帧推进 Tester 的时钟，直到距 clickedAt 至少过去 d。
// Tester 的 Click 自带一帧（16ms），逐帧推进才能停在动画中途的检查点。
func dockCheckAdvance(tt *ui.Tester, clickedAt time.Time, d time.Duration) {
	for tt.Now().Sub(clickedAt) < d {
		tt.Frame()
	}
}

func dockCheckTextCount(tt *ui.Tester, want string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == want {
			n++
		}
	}
	return n
}

func TestDockCheckStrokeFadeAndReflow(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		c, tt := mountDockTester(t, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
		c.host.Snapshot().Tasks[4].Pinned = true
		c.refreshDrawer()
		tt.Advance(time.Second)
		circle, ok := tt.Find("完成 需求 4")
		next, _ := tt.Find("完成 需求 0")
		if !ok || circle.Y >= next.Y {
			t.Fatal(circle, next)
		}
		// 仅采样圆圈内部的红色笔画，避开外圈和浅红底色。
		ink := func() int {
			img, sum := tt.Image(), 0
			for y := int(circle.Y) + 4; y < int(circle.Y)+14; y++ {
				for x := int(circle.X) + 4; x < int(circle.X)+14; x++ {
					px := img.RGBAAt(x, y)
					sum += max(0, int(px.R)-int(px.G)-25)
				}
			}
			return sum
		}
		start := tt.Now()
		if err := tt.Click("完成 需求 4"); err != nil {
			t.Fatal(err)
		}
		dockCheckAdvance(tt, start, 80*time.Millisecond)
		early := ink()
		dockCheckAdvance(tt, start, 230*time.Millisecond)
		full := ink()
		if row, ok := tt.Find("需求 4"); !ok || row.Y > circle.Y+10 || c.host.Snapshot().Tasks[4].Pinned {
			t.Fatal("完成后取消置顶，但退场行应留在原位", row, circle)
		}
		dockCheckAdvance(tt, start, 440*time.Millisecond)
		fading := ink()
		if early == 0 || (early == full) != reduced || early > full || fading == 0 || fading >= full {
			t.Fatalf("减少动态效果=%t，笔画强度 %d → %d → %d", reduced, early, full, fading)
		}
		dockCheckAdvance(tt, start, 620*time.Millisecond)
		moving, _ := tt.Find("完成 需求 0")
		if !reduced && (moving.Y >= next.Y || moving.Y <= circle.Y) {
			t.Fatal("应平滑补位", next, moving, circle)
		}
		tt.Advance(time.Second)
		if final, ok := tt.Find("完成 需求 0"); !ok || final.Y != circle.Y || c.checkLoop.Running() || c.targetHeight() != drawerHeight(5, false) {
			t.Fatal("补位结束后应停止动画并移除翻页栏", final, circle, tt.Texts())
		}
	}
}

func TestDockCheckLastRowAndLastPage(t *testing.T) {
	for _, lastPage := range []bool{false, true} {
		c, tt := mountDockTester(t, ui.TesterOptions{})
		label := "完成 需求 0"
		if lastPage {
			c.changePage(2)
			label = "完成 需求 5"
		} else {
			d := c.host.Snapshot()
			d.Tasks = d.Tasks[:1]
			c.refreshDrawer()
		}
		tt.Advance(time.Second)
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(200 * time.Millisecond)
		if tt.HasExactText("辛苦啦") || lastPage && c.page != 2 {
			t.Fatal("动画结束前列表跳变", tt.Texts())
		}
		tt.Advance(time.Second)
		if c.page != 1 || tt.HasExactText("辛苦啦") == lastPage || tt.HasExactText("需求 0") != lastPage || !c.depth.Settled() || c.depth.Peek() != float32(c.targetHeight()) {
			t.Fatal(c.page, c.depth.Peek(), tt.Texts())
		}
	}
}

func TestDockCheckCompleteArchivesImmediatelyAndKeepsRowDuringExit(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host

	titleBefore, okTitle := tt.Find("需求 0")
	buttonBefore, okButton := tt.Find("完成 需求 0")
	if !okTitle || !okButton {
		t.Fatalf("初始列表缺少需求 0：%v", tt.Texts())
	}

	clickedAt := tt.Now()
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}

	// 点击当帧就应在数据中归档并刷新数量，而不是等退场动画结束。
	task, ok := c.host.Snapshot().TaskByID("0")
	if !ok || !task.IsDone() || task.CompletedAt == nil {
		t.Fatalf("点击完成后数据应立即归档：ok=%v task=%+v", ok, task)
	}
	if host.commits != 1 || host.attempted == nil {
		t.Fatalf("应通过宿主提交一次：commits=%d", host.commits)
	}
	if committed, _ := host.attempted.TaskByID("0"); committed == nil || !committed.IsDone() {
		t.Fatalf("提交的副本应已归档需求 0：%+v", committed)
	}
	counts := c.host.Snapshot().Counts(time.Now())
	if counts.Todo != 5 || counts.Done != 2 {
		t.Fatalf("归档后计数应为待办 5 / 已完成 2：%+v", counts)
	}
	if !tt.HasExactText("待办 5") || !tt.HasExactText("已完成 2") || tt.HasExactText("待办 6") || tt.HasExactText("已完成 1") {
		t.Fatalf("数量标签应立即刷新：%v", tt.Texts())
	}

	// 约 200ms：原位置仍有「需求 0」文字，但已没有可点击的「完成 需求 0」。
	dockCheckAdvance(tt, clickedAt, 190*time.Millisecond)
	titleMid, okMid := tt.Find("需求 0")
	if !okMid || !tt.HasExactText("需求 0") {
		t.Fatalf("退场动画中途原位置应仍有文字「需求 0」：%v", tt.Texts())
	}
	if math.Abs(float64(titleMid.Center().X-titleBefore.Center().X)) > 16 || math.Abs(float64(titleMid.Center().Y-titleBefore.Center().Y)) > 16 {
		t.Fatalf("需求 0 的文字应留在原位置附近：%+v → %+v", titleBefore, titleMid)
	}
	if err := tt.Click("完成 需求 0"); err == nil {
		t.Fatal("退场中的需求 0 不应还有可点击的完成按钮")
	}

	// 原完成按钮位置再次点击，不能误完成已经补位上来的下一条。
	tt.ClickAt(buttonBefore.Center())
	if next, ok := c.host.Snapshot().TaskByID("1"); !ok || next.IsDone() {
		t.Fatalf("原地再次点击误完成了下一条：ok=%v task=%+v", ok, next)
	}
	if host.commits != 1 {
		t.Fatalf("原地再次点击不应再次提交：commits=%d", host.commits)
	}
	if counts := c.host.Snapshot().Counts(time.Now()); counts.Todo != 5 || counts.Done != 2 {
		t.Fatalf("原地再次点击后计数不应变化：%+v", counts)
	}

	// 1 秒后只显示剩余待办，退场行与它的完成按钮都已消失。
	dockCheckAdvance(tt, clickedAt, time.Second)
	if tt.HasExactText("需求 0") || tt.HasExactText("完成 需求 0") {
		t.Fatalf("退场结束后不应再显示需求 0：%v", tt.Texts())
	}
	for _, title := range []string{"需求 1", "需求 2", "需求 3", "需求 4", "需求 5"} {
		if !tt.HasExactText(title) {
			t.Fatalf("退场结束后应显示剩余待办 %q：%v", title, tt.Texts())
		}
	}
	if tt.HasExactText("需求 6") || !tt.HasExactText("待办 5") || !tt.HasExactText("已完成 2") {
		t.Fatalf("1 秒后待办列表或数量异常：%v", tt.Texts())
	}
}

func TestDockCheckCompleteRapidTwoClicksBothPersistAndExit(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host

	clickedAt := tt.Now()
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	// 第一条退场尚未结束时就完成另一条。
	if err := tt.Click("完成 需求 1"); err != nil {
		t.Fatalf("第一条退场中应仍能点击另一条的完成按钮：%v", err)
	}

	for _, id := range []string{"0", "1"} {
		task, ok := c.host.Snapshot().TaskByID(id)
		if !ok || !task.IsDone() || task.CompletedAt == nil {
			t.Fatalf("需求 %s 应立即落盘归档：ok=%v task=%+v", id, ok, task)
		}
	}
	if host.commits != 2 || host.attempted == nil {
		t.Fatalf("两条完成应各提交一次：commits=%d", host.commits)
	}
	for _, id := range []string{"0", "1"} {
		if committed, _ := host.attempted.TaskByID(id); committed == nil || !committed.IsDone() {
			t.Fatalf("最后一次提交应同时包含两条归档：需求 %s = %+v", id, committed)
		}
	}
	counts := c.host.Snapshot().Counts(time.Now())
	if counts.Todo != 4 || counts.Done != 3 {
		t.Fatalf("计数应为待办 4 / 已完成 3：%+v", counts)
	}
	if !tt.HasExactText("待办 4") || !tt.HasExactText("已完成 3") {
		t.Fatalf("数量标签应立即刷新：%v", tt.Texts())
	}

	dockCheckAdvance(tt, clickedAt, time.Second)
	for _, gone := range []string{"需求 0", "需求 1", "完成 需求 0", "完成 需求 1"} {
		if tt.HasExactText(gone) {
			t.Fatalf("两条完成退场后不应显示 %q：%v", gone, tt.Texts())
		}
	}
	for _, title := range []string{"需求 2", "需求 3", "需求 4", "需求 5"} {
		if !tt.HasExactText(title) {
			t.Fatalf("应显示剩余待办 %q：%v", title, tt.Texts())
		}
	}
	if tt.HasExactText("需求 6") {
		t.Fatalf("待办视图不应显示已完成的需求 6：%v", tt.Texts())
	}
}

func TestDockCheckCompleteSwitchToDoneMidExitLeavesNoResidue(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host

	clickedAt := tt.Now()
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	dockCheckAdvance(tt, clickedAt, 48*time.Millisecond)
	if err := tt.Click("已完成 2"); err != nil {
		t.Fatalf("退场途中应能切到已完成视图：%v", err)
	}

	checkDone := func(stage string) {
		t.Helper()
		if !tt.HasExactText("已完成 2") || !tt.HasExactText("待办 5") {
			t.Fatalf("%s：数量标签异常：%v", stage, tt.Texts())
		}
		if n := dockCheckTextCount(tt, "需求 0"); n != 1 {
			t.Fatalf("%s：已完成视图应只显示一条需求 0，实际 %d 条：%v", stage, n, tt.Texts())
		}
		if n := dockCheckTextCount(tt, "需求 6"); n != 1 {
			t.Fatalf("%s：已完成视图应只显示一条需求 6，实际 %d 条：%v", stage, n, tt.Texts())
		}
		if !tt.HasExactText("撤回 需求 0") || !tt.HasExactText("撤回 需求 6") {
			t.Fatalf("%s：已完成视图缺少撤回按钮：%v", stage, tt.Texts())
		}
		if tt.HasExactText("完成 需求 0") || tt.HasExactText("完成 需求 6") {
			t.Fatalf("%s：已完成视图不应残留待办完成按钮：%v", stage, tt.Texts())
		}
	}
	dockCheckAdvance(tt, clickedAt, 190*time.Millisecond)
	checkDone("切换后约 200ms")
	dockCheckAdvance(tt, clickedAt, time.Second)
	checkDone("切换后 1 秒")

	if err := tt.Click("待办 5"); err != nil {
		t.Fatalf("应能切回待办视图：%v", err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasExactText("需求 0") || tt.HasExactText("撤回 需求 0") || tt.HasExactText("完成 需求 0") {
		t.Fatalf("切回待办后不应残留需求 0：%v", tt.Texts())
	}
	for _, title := range []string{"需求 1", "需求 2", "需求 3", "需求 4", "需求 5"} {
		if !tt.HasExactText(title) {
			t.Fatalf("切回待办后应显示剩余待办 %q：%v", title, tt.Texts())
		}
	}
}

func TestDockCheckCompleteCollapseReopenMidExitLeavesNoResidue(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, notify: true}
	c.host = host

	clickedAt := tt.Now()
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	dockCheckAdvance(tt, clickedAt, 48*time.Millisecond)
	// 退场动画尚未结束时收起抽屉，等它收到底后再重新展开。
	c.setOpen(false)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasExactText("需求 0") || tt.HasExactText("需求 1") {
		t.Fatalf("收起后不应显示抽屉内容：%v", tt.Texts())
	}

	c.setOpen(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasExactText("待办 5") || !tt.HasExactText("已完成 2") {
		t.Fatalf("重新展开后数量标签异常：%v", tt.Texts())
	}
	if tt.HasExactText("需求 0") || tt.HasExactText("完成 需求 0") || tt.HasExactText("撤回 需求 0") {
		t.Fatalf("重新展开后不应残留需求 0：%v", tt.Texts())
	}
	for _, title := range []string{"需求 1", "需求 2", "需求 3", "需求 4", "需求 5"} {
		if !tt.HasExactText(title) {
			t.Fatalf("重新展开后应显示剩余待办 %q：%v", title, tt.Texts())
		}
	}
	if tt.HasExactText("需求 6") {
		t.Fatalf("重新展开后待办视图不应显示需求 6：%v", tt.Texts())
	}
}

func TestDockCheckCompleteWriteFailureDoesNotPlaySuccessExit(t *testing.T) {
	c, tt := mountDockTester(t, ui.TesterOptions{})
	host := &deleteTestHost{testHost: c.host.(*testHost), c: c, fail: true, notify: true}
	c.host = host

	if _, ok := tt.Find("完成 需求 0"); !ok {
		t.Fatalf("初始列表缺少完成 需求 0：%v", tt.Texts())
	}
	clickedAt := tt.Now()
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if host.commits != 1 || host.attempted == nil {
		t.Fatalf("应尝试提交一次：commits=%d", host.commits)
	}
	data := c.host.Snapshot()
	if task, ok := data.TaskByID("0"); !ok || task.IsDone() || len(data.Tasks) != 7 {
		t.Fatalf("写入失败不应改动当前数据：ok=%v task=%+v tasks=%d", ok, task, len(data.Tasks))
	}
	if counts := data.Counts(time.Now()); counts.Todo != 6 || counts.Done != 1 {
		t.Fatalf("写入失败后计数不应变化：%+v", counts)
	}
	if !tt.HasExactText("待办 6") || !tt.HasExactText("已完成 1") || !tt.HasExactText("需求 0") || !tt.HasExactText("完成 需求 0") {
		t.Fatalf("写入失败后列表与数量应保持原样：%v", tt.Texts())
	}

	// 到成功动画应已进行到的时刻：原行仍在，完成按钮仍可点击（不是退场中的行）。
	dockCheckAdvance(tt, clickedAt, 190*time.Millisecond)
	if !tt.HasExactText("需求 0") || !tt.HasExactText("完成 需求 0") {
		t.Fatalf("写入失败不应播放成功退场：%v", tt.Texts())
	}
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatalf("写入失败后完成按钮应仍可点击：%v", err)
	}
	if host.commits != 2 {
		t.Fatalf("重试应再次提交：commits=%d", host.commits)
	}
	dockCheckAdvance(tt, clickedAt, time.Second)
	if !tt.HasExactText("需求 0") || !tt.HasExactText("完成 需求 0") {
		t.Fatalf("写入失败 1 秒后列表仍应保持原样：%v", tt.Texts())
	}
	if task, ok := c.host.Snapshot().TaskByID("0"); !ok || task.IsDone() {
		t.Fatalf("多次写入失败不应归档任务：ok=%v task=%+v", ok, task)
	}
	if counts := c.host.Snapshot().Counts(time.Now()); counts.Todo != 6 || counts.Done != 1 {
		t.Fatalf("多次写入失败后计数不应变化：%+v", counts)
	}

	// 恢复写入后重试成功，此时才归档并退场。
	host.fail = false
	if err := tt.Click("完成 需求 0"); err != nil {
		t.Fatalf("恢复写入后应能再次点击完成：%v", err)
	}
	if host.commits != 3 {
		t.Fatalf("恢复后应再次提交：commits=%d", host.commits)
	}
	if task, ok := c.host.Snapshot().TaskByID("0"); !ok || !task.IsDone() {
		t.Fatalf("恢复写入后应立即归档：ok=%v task=%+v", ok, task)
	}
	if !tt.HasExactText("待办 5") || !tt.HasExactText("已完成 2") {
		t.Fatalf("恢复写入后数量应更新：%v", tt.Texts())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasExactText("需求 0") || tt.HasExactText("完成 需求 0") {
		t.Fatalf("重试成功退场后不应再显示需求 0：%v", tt.Texts())
	}
	for _, title := range []string{"需求 1", "需求 2", "需求 3", "需求 4", "需求 5"} {
		if !tt.HasExactText(title) {
			t.Fatalf("重试成功退场后应显示剩余待办 %q：%v", title, tt.Texts())
		}
	}
}

package model

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// NormalizeVersion 归一化版本号：仅去除首尾空白，保留用户输入的原始写法（例如 v1.2.0 / 1.2.0）。
func NormalizeVersion(v string) string {
	return strings.TrimSpace(v)
}

// NormalizeProjectPath 归一化项目路径：去除首尾空白与资源管理器「复制为路径」带上的引号，
// 空字符串表示清除路径；非空时按当前平台整理分隔符与多余的 . / ..。
func NormalizeProjectPath(raw string) string {
	s := strings.TrimSpace(raw)
	for len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			s = strings.TrimSpace(s[1 : len(s)-1])
			continue
		}
		break
	}
	if s == "" {
		return ""
	}
	return filepath.Clean(s)
}

// VersionsFor 返回项目下出现过的全部版本号：包含任务上填写的版本与已登记的 Release，
// 自动去重并去除未排期（空版本）；顺序为版本号从新到旧（自然版本序）。
func (d *Data) VersionsFor(projectID string) []string {
	pid := strings.TrimSpace(projectID)
	if d == nil || pid == "" {
		return []string{}
	}
	seen := map[string]struct{}{}
	out := make([]string, 0)
	add := func(v string) {
		ver := NormalizeVersion(v)
		if ver == "" {
			return
		}
		if _, ok := seen[ver]; ok {
			return
		}
		seen[ver] = struct{}{}
		out = append(out, ver)
	}
	for _, r := range d.Releases {
		if strings.TrimSpace(r.ProjectID) == pid {
			add(r.Version)
		}
	}
	for i := range d.Tasks {
		if strings.TrimSpace(d.Tasks[i].ProjectID) == pid {
			add(d.Tasks[i].Version)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if c := CompareVersions(out[i], out[j]); c != 0 {
			return c > 0
		}
		return out[i] > out[j]
	})
	return out
}

// CompareVersions 按自然版本序比较两个版本号：返回 -1 / 0 / 1。
// 会忽略开头的 v/V 前缀与构建元数据（+...），数字段按数值比较（v1.10.0 > v1.9.0），
// 同一核心版本下带预发布后缀（-beta 等）的版本低于正式版本。
func CompareVersions(a, b string) int {
	ca, pa := splitVersion(a)
	cb, pb := splitVersion(b)
	if c := compareNatural(ca, cb); c != 0 {
		return c
	}
	switch {
	case pa == "" && pb == "":
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	default:
		return compareNatural(pa, pb)
	}
}

// splitVersion 拆分版本号为「核心版本」与「预发布后缀」，并去掉构建元数据与前导 v。
func splitVersion(v string) (core, pre string) {
	s := strings.TrimSpace(v)
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s, pre = s[:i], strings.TrimSpace(s[i+1:])
	}
	core = strings.TrimSpace(s)
	if len(core) >= 2 && (core[0] == 'v' || core[0] == 'V') && core[1] >= '0' && core[1] <= '9' {
		core = core[1:]
	}
	return core, pre
}

// compareNatural 逐段比较两个版本片段：数字段按数值，字母段不区分大小写，数字段低于字母段。
func compareNatural(a, b string) int {
	ta, tb := versionTokens(a), versionTokens(b)
	for i := 0; i < len(ta) && i < len(tb); i++ {
		x, y := ta[i], tb[i]
		xn, yn := isDigits(x), isDigits(y)
		switch {
		case xn && yn:
			if c := compareDigits(x, y); c != 0 {
				return c
			}
		case xn != yn:
			if xn {
				return -1
			}
			return 1
		default:
			if c := strings.Compare(strings.ToLower(x), strings.ToLower(y)); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(ta) < len(tb):
		return -1
	case len(ta) > len(tb):
		return 1
	default:
		return 0
	}
}

// versionTokens 把版本片段拆为数字段、字母段（其他符号作为分隔符忽略）。
func versionTokens(s string) []string {
	var out []string
	runes := []rune(s)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsDigit(r):
			j := i + 1
			for j < len(runes) && unicode.IsDigit(runes[j]) {
				j++
			}
			out = append(out, string(runes[i:j]))
			i = j
		case unicode.IsLetter(r):
			j := i + 1
			for j < len(runes) && unicode.IsLetter(runes[j]) {
				j++
			}
			out = append(out, string(runes[i:j]))
			i = j
		default:
			i++
		}
	}
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// compareDigits 比较两个只含 ASCII 数字的字符串，忽略前导零，避免超长数字溢出。
func compareDigits(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// BumpVersion 在版本号的最后一段数字上加一（v1.2.0 → v1.2.1，v1.2.9 → v1.2.10）；
// 没有任何数字时追加 .1；空版本号返回 v1.0.0。
func BumpVersion(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "v1.0.0"
	}
	end := -1
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] >= '0' && s[i] <= '9' {
			end = i
			break
		}
	}
	if end < 0 {
		return s + ".1"
	}
	start := end
	for start > 0 && s[start-1] >= '0' && s[start-1] <= '9' {
		start--
	}
	digits := []byte(s[start : end+1])
	for i := len(digits) - 1; i >= 0; i-- {
		if digits[i] < '9' {
			digits[i]++
			break
		}
		digits[i] = '0'
		if i == 0 {
			digits = append([]byte{'1'}, digits...)
		}
	}
	return s[:start] + string(digits) + s[end+1:]
}

// NextVersion 返回 versions 中高于 current 的最小版本；若没有更高的已知版本，则返回 current 递增后的版本。
func NextVersion(versions []string, current string) string {
	cur := NormalizeVersion(current)
	best := ""
	for _, raw := range versions {
		v := NormalizeVersion(raw)
		if v == "" || CompareVersions(v, cur) <= 0 {
			continue
		}
		if best == "" || CompareVersions(v, best) < 0 {
			best = v
		}
	}
	if best != "" {
		return best
	}
	return BumpVersion(cur)
}

// ResolveVersion 让手输的版本沿用本项目已有写法。保留历史数据中的精确匹配，
// 清空排期时直接返回空串，不将任务归入任何版本。
func (d *Data) ResolveVersion(projectID, raw string) string {
	v := NormalizeVersion(raw)
	if v == "" {
		return ""
	}
	match := ""
	for _, known := range d.VersionsFor(projectID) {
		if known == v {
			return known
		}
		if match == "" && CompareVersions(known, v) == 0 {
			match = known
		}
	}
	if match != "" {
		return match
	}
	return v
}

// NextVersionFor 返回项目下当前版本未完成需求应顺延到的「下个版本」：
// 优先选择高于 current 且尚未发布的最小已知版本；没有时自动递增 current，
// 并跳过已发布的版本号。current 为空时返回 v1.0.0。
func (d *Data) NextVersionFor(projectID, current string) string {
	cur := NormalizeVersion(current)
	if cur == "" {
		return "v1.0.0"
	}
	pid := strings.TrimSpace(projectID)
	if d != nil {
		best := ""
		for _, v := range d.VersionsFor(pid) {
			if CompareVersions(v, cur) <= 0 {
				continue
			}
			if r, ok := d.ReleaseFor(pid, v); ok && r.PublishedAt > 0 {
				continue
			}
			if best == "" || CompareVersions(v, best) < 0 {
				best = v
			}
		}
		if best != "" {
			return best
		}
	}
	candidate := BumpVersion(cur)
	for i := 0; i < 1000; i++ {
		if d == nil {
			break
		}
		if r, ok := d.ReleaseFor(pid, d.ResolveVersion(pid, candidate)); ok && r.PublishedAt > 0 {
			candidate = BumpVersion(candidate)
			continue
		}
		break
	}
	return candidate
}

// ReleaseFor 查找项目下指定版本的登记记录；若存在重复记录，优先返回已发布（PublishedAt 最大）的那条。
func (d *Data) ReleaseFor(projectID, version string) (Release, bool) {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	if d == nil || pid == "" || ver == "" {
		return Release{}, false
	}
	var best Release
	found := false
	for _, r := range d.Releases {
		if strings.TrimSpace(r.ProjectID) != pid || NormalizeVersion(r.Version) != ver {
			continue
		}
		if !found || r.PublishedAt > best.PublishedAt {
			best = r
			found = true
		}
	}
	return best, found
}

// RegisterVersion 为项目登记一个未发布版本（PublishedAt = 0）。版本为空、项目不存在或已存在时不做修改并返回 false。
func (d *Data) RegisterVersion(projectID, version string) bool {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	if d == nil || pid == "" || ver == "" {
		return false
	}
	if _, ok := d.ProjectByID(pid); !ok {
		return false
	}
	if _, ok := d.ReleaseFor(pid, ver); ok {
		return false
	}
	d.Releases = append(d.Releases, Release{ProjectID: pid, Version: ver, PublishedAt: 0})
	return true
}

// VersionTasks 返回项目下属于指定版本的任务副本；version 为空表示未排期（未填写版本的任务）。
func (d *Data) VersionTasks(projectID, version string) []Task {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	out := []Task{}
	if d == nil || pid == "" {
		return out
	}
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if strings.TrimSpace(t.ProjectID) != pid || NormalizeVersion(t.Version) != ver {
			continue
		}
		out = append(out, t.Clone())
	}
	return out
}

// VersionProgress 统计项目指定版本下已完成与全部任务数；version 为空表示未排期。
func (d *Data) VersionProgress(projectID, version string) (done, total int) {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	if d == nil || pid == "" {
		return 0, 0
	}
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if strings.TrimSpace(t.ProjectID) != pid || NormalizeVersion(t.Version) != ver {
			continue
		}
		total++
		if t.Status == StatusDone {
			done++
		}
	}
	return done, total
}

// PublishResult 描述一次版本发布归档的结果。
type PublishResult struct {
	Version        string // 被发布的版本
	PublishedAt    int64  // 归档发布时间（毫秒时间戳）
	Completed      int    // 该版本下已完成的归档需求数（进入发布公告）
	Carried        int    // 顺延到下一个版本的未完成需求数
	CarryTo        string // 顺延目标版本；没有未完成需求时为空
	CreatedCarryTo bool   // 是否因本次顺延自动登记了新的未发布版本
}

// PublishRelease 发布并归档版本：登记（或更新）版本发布时间；已完成的挂在版本下的需求保留并归档，
// 未完成需求必须顺延到高于当前版本且尚未发布的目标版本（目标版本不存在时自动登记为未发布）。
// 校验失败时不修改数据，便于在副本上安全调用。
func (d *Data) PublishRelease(projectID, version, carryTo string, at time.Time) (PublishResult, error) {
	var res PublishResult
	if d == nil {
		return res, errors.New("数据为空")
	}
	pid, ver, target := strings.TrimSpace(projectID), NormalizeVersion(version), NormalizeVersion(carryTo)
	if _, ok := d.ProjectByID(pid); !ok {
		return res, fmt.Errorf("项目不存在：%q", projectID)
	}
	if ver == "" {
		return res, errors.New("版本号不能为空")
	}
	if r, ok := d.ReleaseFor(pid, ver); ok && r.PublishedAt > 0 {
		return res, fmt.Errorf("版本 %s 已发布，无需重复归档", ver)
	}
	if at.UnixMilli() <= 0 {
		at = time.Now()
	}

	completed := 0
	unfinished := make([]int, 0)
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if strings.TrimSpace(t.ProjectID) != pid || NormalizeVersion(t.Version) != ver {
			continue
		}
		if t.Status == StatusDone {
			completed++
		} else {
			unfinished = append(unfinished, i)
		}
	}
	if len(unfinished) > 0 {
		target = d.ResolveVersion(pid, target)
		switch {
		case target == "":
			return res, fmt.Errorf("版本 %s 还有 %d 条未完成需求，请指定顺延版本", ver, len(unfinished))
		case target == ver || CompareVersions(target, ver) <= 0:
			return res, fmt.Errorf("顺延版本必须高于当前版本 %s", ver)
		}
		if r, ok := d.ReleaseFor(pid, target); ok && r.PublishedAt > 0 {
			return res, fmt.Errorf("不能将未完成需求顺延到已发布版本 %s", target)
		}
	}

	res = PublishResult{Version: ver, PublishedAt: at.UnixMilli(), Completed: completed}
	if len(unfinished) > 0 {
		res.CarryTo = target
		res.Carried = len(unfinished)
		res.CreatedCarryTo = d.RegisterVersion(pid, target)
		for _, idx := range unfinished {
			d.Tasks[idx].Version = target
		}
	}
	d.setRelease(pid, ver, at.UnixMilli())
	return res, nil
}

// CarryOverUnfinished 把指定版本下未完成的需求顺延到 target 并登记 target（若尚未登记），
// target 必须高于当前版本且未发布。返回被顺延的需求数；出错时不修改数据。
func (d *Data) CarryOverUnfinished(projectID, version, target string) (int, error) {
	if d == nil {
		return 0, errors.New("数据为空")
	}
	pid, ver, to := strings.TrimSpace(projectID), NormalizeVersion(version), d.ResolveVersion(projectID, target)
	if _, ok := d.ProjectByID(pid); !ok {
		return 0, fmt.Errorf("项目不存在：%q", projectID)
	}
	if ver == "" {
		return 0, errors.New("版本号不能为空")
	}
	if to == "" {
		return 0, errors.New("顺延目标版本不能为空")
	}
	if to == ver || CompareVersions(to, ver) <= 0 {
		return 0, fmt.Errorf("顺延版本必须高于当前版本 %s", ver)
	}
	if r, ok := d.ReleaseFor(pid, to); ok && r.PublishedAt > 0 {
		return 0, fmt.Errorf("不能将未完成需求顺延到已发布版本 %s", to)
	}
	pending := make([]int, 0)
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if strings.TrimSpace(t.ProjectID) == pid && NormalizeVersion(t.Version) == ver && t.Status != StatusDone {
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 {
		return 0, nil
	}
	d.RegisterVersion(pid, to)
	for _, idx := range pending {
		d.Tasks[idx].Version = to
	}
	return len(pending), nil
}

// setRelease 把项目版本写成唯一的发布记录（展开时也可去除历史重复记录）。
func (d *Data) setRelease(projectID, version string, publishedAt int64) {
	out := make([]Release, 0, len(d.Releases)+1)
	placed := false
	for _, r := range d.Releases {
		if strings.TrimSpace(r.ProjectID) == projectID && NormalizeVersion(r.Version) == version {
			if !placed {
				out = append(out, Release{ProjectID: projectID, Version: version, PublishedAt: publishedAt})
				placed = true
			}
			continue
		}
		out = append(out, r)
	}
	if !placed {
		out = append(out, Release{ProjectID: projectID, Version: version, PublishedAt: publishedAt})
	}
	d.Releases = out
}

// ReleaseEntry 是一条进入发布公告的需求：Text 为公开文案（ReleaseNote 优先，否则标题）。
type ReleaseEntry struct {
	TaskID string
	Title  string
	Text   string
	Type   TaskType
	Custom bool // 是否使用了 Task.ReleaseNote 自定义文案
}

// ReleaseSection 是按需求类型分组的公告小节。
type ReleaseSection struct {
	Type    TaskType
	Label   string
	Entries []ReleaseEntry
}

// releaseTypeOrder 固定公告中的类型分组顺序：新功能 → Bug 修复 → 体验优化。
var releaseTypeOrder = []TaskType{TypeFeat, TypeBug, TypeOpt}

// releaseTypeLabel 返回公告分组使用的完整类型名称。
func releaseTypeLabel(t TaskType) string {
	switch t {
	case TypeFeat:
		return "新功能"
	case TypeBug:
		return "Bug 修复"
	case TypeOpt:
		return "体验优化"
	default:
		if l := t.Label(); l != "" {
			return l
		}
		return "其他"
	}
}

// releaseText 返回单条需求可公开的发布文案：优先使用去除多余空白后的 ReleaseNote，否则回退到标题。
// 绝不读取 Note 等私有字段，避免发布公告时泄露内部备注。
func releaseText(t Task) (text string, custom bool) {
	if note := collapseSpaces(t.ReleaseNote); note != "" {
		return note, true
	}
	return collapseSpaces(t.Title), false
}

// collapseSpaces 把换行、制表符与连续空白压缩为单个空格。
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// ReleaseSections 返回指定版本中「已完成」需求的公告分组，仅包含已完成（status == done）的任务。
// 文本只取 ReleaseNote 或标题，不包含私有备注；没有已完成需求时返回空切片。
func (d *Data) ReleaseSections(projectID, version string) []ReleaseSection {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	out := []ReleaseSection{}
	if d == nil || pid == "" || ver == "" {
		return out
	}
	grouped := map[TaskType][]ReleaseEntry{}
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if strings.TrimSpace(t.ProjectID) != pid || NormalizeVersion(t.Version) != ver || t.Status != StatusDone {
			continue
		}
		text, custom := releaseText(*t)
		if text == "" {
			continue
		}
		grouped[t.Type] = append(grouped[t.Type], ReleaseEntry{
			TaskID: t.ID, Title: collapseSpaces(t.Title), Text: text, Type: t.Type, Custom: custom,
		})
	}
	emitted := map[TaskType]bool{}
	appendSection := func(typ TaskType) {
		entries := grouped[typ]
		if len(entries) == 0 {
			return
		}
		emitted[typ] = true
		out = append(out, ReleaseSection{Type: typ, Label: releaseTypeLabel(typ), Entries: entries})
	}
	for _, typ := range releaseTypeOrder {
		appendSection(typ)
	}
	// 数据校验只允许三种类型；若手工数据出现其他类型，按任务出现顺序附在末尾，保证不丢内容。
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if strings.TrimSpace(t.ProjectID) != pid || NormalizeVersion(t.Version) != ver || t.Status != StatusDone {
			continue
		}
		typ := t.Type
		if emitted[typ] {
			continue
		}
		for _, known := range releaseTypeOrder {
			if typ == known {
				emitted[typ] = true
			}
		}
		if !emitted[typ] {
			appendSection(typ)
		}
	}
	return out
}

// releaseProjectName 返回公告标题使用的项目名；项目不存在时回退到 ID。
func (d *Data) releaseProjectName(projectID string) string {
	if d == nil {
		return projectID
	}
	if name := strings.TrimSpace(d.ProjectName(projectID)); name != "" {
		return name
	}
	return projectID
}

// GitHubMarkdown 生成指定版本的 GitHub Markdown 发布说明（按类型分组，仅已完成需求）。
// 没有任何已完成需求时返回空字符串。
func (d *Data) GitHubMarkdown(projectID, version string) string {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	sections := d.ReleaseSections(pid, ver)
	if len(sections) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## ")
	if name := d.releaseProjectName(pid); name != "" {
		b.WriteString(name)
		b.WriteByte(' ')
	}
	b.WriteString(ver)
	for _, sec := range sections {
		b.WriteString("\n\n### ")
		b.WriteString(sec.Label)
		for _, e := range sec.Entries {
			b.WriteString("\n- ")
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

// QQAnnouncement 生成指定版本的 QQ 简洁公告（纯文本，按类型分组仅列出已完成需求）。
// 没有任何已完成需求时返回空字符串。
func (d *Data) QQAnnouncement(projectID, version string) string {
	pid, ver := strings.TrimSpace(projectID), NormalizeVersion(version)
	sections := d.ReleaseSections(pid, ver)
	if len(sections) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("【")
	if name := d.releaseProjectName(pid); name != "" {
		b.WriteString(name)
		b.WriteByte(' ')
	}
	b.WriteString(ver)
	b.WriteString(" 更新】")
	for _, sec := range sections {
		b.WriteString("\n")
		b.WriteString(sec.Label)
		b.WriteString("：")
		for i, e := range sec.Entries {
			if i > 0 {
				b.WriteString("、")
			}
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

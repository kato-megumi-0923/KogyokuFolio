package model

import (
	"fmt"
	"math"
)

// Theme 界面主题。
type Theme string

const (
	ThemeLight Theme = "light" // 浅色（默认）
	ThemeDark  Theme = "dark"  // 深色
)

// Valid 判断主题取值是否受支持。
func (t Theme) Valid() bool {
	return t == ThemeLight || t == ThemeDark
}

// AppIcon 应用图标方案。
type AppIcon string

const (
	IconFluent AppIcon = "04" // 流式图标
	IconMascot AppIcon = "05" // 吉祥物图标（默认）
)

// Valid 判断应用图标方案是否受设置支持；03 仅用于托盘，不允许写入设置。
func (i AppIcon) Valid() bool {
	return i == IconFluent || i == IconMascot
}

// 设置项默认值，其余布尔 / 数值默认值见 DefaultSettings。
const (
	DefaultTheme         = ThemeLight
	DefaultAppIcon       = IconMascot
	DefaultPageSize      = 10 // 与交互原型及 3.1 节“默认每页 10 条”一致
	DefaultDockXRatio    = 0.5
	DefaultHoverDelayMs  = 150
	DefaultSnoozeMinutes = 10
)

// AllowedPageSizes 返回主界面每页条数可选项。
func AllowedPageSizes() []int {
	return []int{10, 20, 50}
}

// AllowedHoverDelays 返回顶部抽屉悬停展开延迟可选项（毫秒）。
func AllowedHoverDelays() []int {
	return []int{100, 150, 250}
}

// AllowedSnoozeMinutes 返回贪睡推迟时长可选项（分钟）。
func AllowedSnoozeMinutes() []int {
	return []int{5, 10, 15, 30}
}

// Settings 应用设置，字段与 JSON tag 严格对应文档 schema。
type Settings struct {
	QuickKey           string  `json:"quick_key,omitempty"`
	QuickProject       string  `json:"quick_project,omitempty"`
	Motion             string  `json:"motion,omitempty"`
	Theme              Theme   `json:"theme"`
	PageSize           int     `json:"page_size"`
	DockVisible        bool    `json:"dock_visible"`
	DockOnClose        bool    `json:"dock_on_close"`
	DockXRatio         float64 `json:"dock_x_ratio"`
	HoverDelayMs       int     `json:"hover_delay_ms"`
	Muted              bool    `json:"muted"`
	SnoozeMinutes      int     `json:"snooze_minutes"`
	AutoStart          bool    `json:"auto_start"`
	FullscreenSuppress bool    `json:"fullscreen_suppress"`
	AppIcon            AppIcon `json:"app_icon"`
}

// DefaultSettings 返回首次启动使用的默认设置。
func DefaultSettings() Settings {
	return Settings{
		Theme:              DefaultTheme,
		AppIcon:            DefaultAppIcon,
		PageSize:           DefaultPageSize,
		DockVisible:        true,
		DockOnClose:        true,
		DockXRatio:         DefaultDockXRatio,
		HoverDelayMs:       DefaultHoverDelayMs,
		Muted:              false,
		SnoozeMinutes:      DefaultSnoozeMinutes,
		AutoStart:          false,
		FullscreenSuppress: true,
	}
}

// Validate 校验设置取值是否合法。
func (s Settings) Validate() error {
	switch s.QuickKey {
	case "", "off", "Ctrl+Alt+Space", "Alt+Space", "Ctrl+Shift+Space":
	default:
		return fmt.Errorf("不支持的速记快捷键：%q", s.QuickKey)
	}
	if s.Motion != "" && s.Motion != "reduced" && s.Motion != "off" {
		return fmt.Errorf("不支持的动效设置：%q", s.Motion)
	}
	if !s.Theme.Valid() {
		return fmt.Errorf("settings.theme 无效: %q（可选 light / dark）", s.Theme)
	}
	if !s.AppIcon.Valid() {
		return fmt.Errorf("settings.app_icon 无效: %q（可选 04 / 05）", s.AppIcon)
	}
	if !containsInt(AllowedPageSizes(), s.PageSize) {
		return fmt.Errorf("settings.page_size 无效: %d（可选 10 / 20 / 50）", s.PageSize)
	}
	if math.IsNaN(s.DockXRatio) || math.IsInf(s.DockXRatio, 0) || s.DockXRatio < 0 || s.DockXRatio > 1 {
		return fmt.Errorf("settings.dock_x_ratio 必须在 0 到 1 之间: %v", s.DockXRatio)
	}
	if !containsInt(AllowedHoverDelays(), s.HoverDelayMs) {
		return fmt.Errorf("settings.hover_delay_ms 无效: %d（可选 100 / 150 / 250）", s.HoverDelayMs)
	}
	if !containsInt(AllowedSnoozeMinutes(), s.SnoozeMinutes) {
		return fmt.Errorf("settings.snooze_minutes 无效: %d（可选 5 / 10 / 15 / 30）", s.SnoozeMinutes)
	}
	return nil
}

// ClampDockXRatio 将顶部细条水平位置比例限制在 [0, 1]；NaN 回退为默认居中值。
func ClampDockXRatio(v float64) float64 {
	if math.IsNaN(v) {
		return DefaultDockXRatio
	}
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// containsInt 判断整数是否在候选列表中。
func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

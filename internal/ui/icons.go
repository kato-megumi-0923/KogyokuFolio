package ui

import "github.com/ELY-Open-Source/CrychicUI/icon"

// 线性图标集：统一采用 CrychicUI 内置的 Lucide 图标（24 视窗、currentColor 继承），
// 原手绘 SVG 已替换为对应官方图标名，颜色与尺寸仍由调用方按小玉视觉规范设置。
var (
	// iconBook 是「小玉云笈」品牌书卷图标。
	iconBook = icon.Must("book-open")
	// iconTodo 对应「全部待办」。
	iconTodo = icon.Must("list-todo")
	// iconClock 对应「即将到期」与提醒时间标签。
	iconClock = icon.Must("clock")
	// iconDone 对应「已完成」。
	iconDone = icon.Must("circle-check-big")
	// iconGear 对应底部「设置」。
	iconGear = icon.Must("settings")
	// iconMoon 表示切换到深色主题。
	iconMoon = icon.Must("moon")
	// iconSun 表示切换到浅色主题。
	iconSun = icon.Must("sun")
	// iconPin 是顶栏窗口置顶开关（线性图钉）。
	iconPin = icon.Must("pin")
	// iconMin 是顶栏最小化。
	iconMin = icon.Must("minus")
	// iconClose 是顶栏关闭与清空搜索。
	iconClose = icon.Must("x")
	// iconSearch 是搜索框放大镜。
	iconSearch = icon.Must("search")
	// iconChevron 是下拉胶囊与备注展开指示。
	iconChevron = icon.Must("chevron-down")
	// iconCheck 是圆形勾选框内的对勾。
	iconCheck = icon.Must("check")
	// iconCopy 是「复制为更新日志」。
	iconCopy = icon.Must("copy")
	// iconFolder 是「打开数据目录」。
	iconFolder = icon.Must("folder-open")
	// iconSpark 是空状态里的淡玫红小点缀（克制的星芒）。
	iconSpark = icon.Must("sparkles")
)

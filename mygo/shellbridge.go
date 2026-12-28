// 发行版给页面的小桥（plan.md M2.9）：把 macOS 原生的「选目录」面板提供给 Pi 页面。
//
// 背景：新建项目等场景里选文件夹，上游是页面内自绘的目录浏览器——那是浏览器时代的妥协
// （网页拿不到系统面板）。壳里 WKWebView 是桌面应用的一等公民，原生 NSOpenPanel 才是用户
// 预期的交互（ZCode/任何 Mac 应用同款：有侧栏收藏、最近位置、搜索、新建文件夹）。
// mygo 的 Dialog.Open（Directory: true）封装了 NSOpenPanel，含主线程调度，并能以壳窗口
// 为 sheet 挂靠（Parent）。
//
// 暴露面刻意最小：mygo.Bind 的服务对壳窗口里的**每个页面**都可调（信任模型默认允许，
// 见 mygo ipc.go handleCall），所以这里只放一个无副作用、只读对话框的方法——不绑任何
// 壳控制（quit/stop 之类绝不进这个服务）。调用方是皮肤（phelow.skin）在页面里接「选择」
// 按钮时经 window.mygo.runtime.call 走的；浏览器里没有 window.mygo，皮肤回退上游的
// 页面内浏览器，行为不变。
//
//	PickFolder(start, title string) (string, error)
//	  弹原生选目录面板（sheet 挂在壳窗口上），返回选中的绝对路径；取消返回 ""。
//	  start 为空从用户上次的目录（系统记住的）开始；title 为空用默认文案。
package main

import (
	"strings"

	"github.com/egoist/mygo"
)

// Shell 是绑定给页面的小桥；方法面只增不改地保持「无副作用、只读选择」。
type Shell struct{}

// PickFolder 弹原生选目录面板。start 是起始目录（"" = 系统记忆的位置）；title 是
// 面板提示文案（"" = 系统默认）。取消返回 ""（没有 error）。
func (Shell) PickFolder(start, title string) (string, error) {
	opts := mygo.OpenDialogOptions{
		Directory:         true,
		CreateDirectories: true, // 面板自带「新建文件夹」
	}
	if start = strings.TrimSpace(start); start != "" {
		opts.DefaultPath = start
	}
	if title = strings.TrimSpace(title); title != "" {
		opts.Message = title
	}
	mu.Lock()
	parent := win
	mu.Unlock()
	// 不挂 sheet（实验 2026-12-28）：beginSheetModalForWindow 在隐藏标题栏的窗口（fullSizeContentView，
	// hiddenInset 与 hidden+TrafficLightPosition 两种样式都试了）上面板永远不出来、回调不返回——macOS 26
	// 加 mygo beta.17 的问题；应用级模态面板（Parent nil）完全正常。等 mygo 修了再挂回 sheet。
	_ = parent
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil // 取消
	}
	return paths[0], nil
}

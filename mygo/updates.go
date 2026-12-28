// 自动更新（docs/plan.md M4，D18–D21）：mygo 内建更新器——`mygo keygen` 的 Ed25519 公钥编进应用，
// feed 指向 HTTPS 目录（`updates.url`，构建时可被 PHELOW_FEED_URL 环境变量改写），`mygo build` 产出
// 签名的整包归档、delta 与 manifest。壳的 UX 走自绘：托盘「检查更新…」→ 有新版时菜单出现「下载并
// 安装 vX」、封面切到下载进度页 → Install → App.Relaunch。启动 30 秒后静默查一次，有新版只改菜单
// 与 tooltip，不打扰。
//
// 信任与安全：安装器校验 manifest 里 Ed25519（二期可加 ML-DSA 后量子公钥）的 signature2——签名绑定
// identifier/平台/目标版本，feed 换不了旧包或他包；更新装错启动不了会自动回滚上一版（mygo 内建）。
// 开发版（go run）Updater.Enabled() 恒 false，不参与。
//
// 上游（Pi Roam 核心）的更新不在运行时单独走：整包更新把新 payload 带进来。更新重启后壳探测到
// 服务沿用旧核心（进程还活着），服务下次重启才跑新核心——文案与文档写明。
package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// updateReady 是检查到的新版本（并发：检查在后台 goroutine，安装由托盘触发）。
var updateReady atomic.Pointer[mygo.Update]

// updateCheckCtx 是检查用的上下文：30 秒够 manifest 与握手；安装不用它（下载可能以分钟计）。
var updateCheckTimeout = 30 * time.Second

// e2e/本地测试钩：PHELOW_UPDATES_INSECURE=1 时对 feed 的 TLS 跳过校验（本地自签证书的
// 127.0.0.1 feed 专用）。生产/正式包不设这个环境变量，零行为。
func init() {
	if os.Getenv("PHELOW_UPDATES_INSECURE") == "1" {
		updater.SetHTTPClient(&http.Client{Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}})
	}
}

func updaterAvailable() bool {
	// Enabled：构建带 updates 且安装位置可写；开发版（go run）恒 false。
	return mygo.Updater.Enabled()
}

// checkForUpdates 检查更新。interactive=false 是启动后的静默检查：有新版只更新菜单与 tooltip；
// true 是托盘触发：结果（新版/已最新/失败）都以弹窗告知。
func checkForUpdates(interactive bool) {
	if !updaterAvailable() {
		if interactive {
			mygo.Dialog.Message(mygo.MessageOptions{
				Title:   "检查更新",
				Message: "当前是开发版，不支持自更新。",
			})
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	up, err := mygo.Updater.Check(ctx)
	if err != nil {
		log("update check: " + err.Error())
		if interactive {
			mygo.Dialog.Message(mygo.MessageOptions{
				Title:   "检查更新",
				Message: "检查更新失败。",
				Detail:  err.Error(),
			})
		}
		return
	}
	if up == nil {
		if interactive {
			mygo.Dialog.Message(mygo.MessageOptions{
				Title:   "检查更新",
				Message: "已是最新版本（v" + appVersion() + "）。",
			})
		}
		return
	}
	updateReady.Store(up)
	updateTray()
	log("update check: 有新版本 v" + up.Version)
	if interactive {
		offerUpdate(up)
	}
}

// offerUpdate 弹窗告知新版本，确认后进入下载。
func offerUpdate(up *mygo.Update) {
	res, _ := mygo.Dialog.Message(mygo.MessageOptions{
		Title:         "有可用更新",
		Message:       "Phelow " + up.Version + " 可以更新。",
		Detail:        up.Notes,
		Buttons:       []string{"下载并安装", "稍后"},
		DefaultButton: 0,
		CancelButton:  1,
	})
	if res.Button == 0 {
		go installUpdate()
	}
}

// installUpdate 下载并安装新版本（macOS：等应用退出后整包替换），然后重启。
// 下载进度推到封面页（update 状态的 pct）。
func installUpdate() {
	up := updateReady.Load()
	if up == nil {
		return
	}
	log("update install: 下载 v" + up.Version)
	showShell()
	setShellState("update", map[string]any{"pct": 0})
	err := up.Install(context.Background(), func(downloaded, total int64) {
		if total > 0 {
			pct := float64(downloaded) / float64(total)
			setShellState("update", map[string]any{"pct": pct})
		}
	})
	if err != nil {
		log("update install FAILED: " + err.Error())
		fail(0, "更新下载或校验失败："+err.Error())
		return
	}
	log("update install: 完成，重启进入 v" + up.Version)
	mygo.App.Relaunch()
}

// updateMenuItem 是托盘菜单里的更新行：有新版时是「下载并安装 vX」，平时是占位提示。
func updateMenuItem() *mygo.MenuItem {
	if up := updateReady.Load(); up != nil {
		return &mygo.MenuItem{Label: "下载并安装更新 v" + up.Version,
			Click: func(*mygo.MenuItem, *mygo.Window) { go installUpdate() }}
	}
	return &mygo.MenuItem{Label: "没有可用更新"}
}

// scheduleUpdateCheck 是启动后的静默检查（30 秒后，让 boot 先走完；失败静默）。
func scheduleUpdateCheck() {
	if !updaterAvailable() {
		return
	}
	go func() {
		time.Sleep(30 * time.Second)
		checkForUpdates(false)
	}()
}

// appVersion 是运行中的版本号（mygo.config.ts 的 version）。
func appVersion() string {
	v := mygo.App.Version()
	if v == "" {
		return "dev"
	}
	return v
}

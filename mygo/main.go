// Phelow 壳（mygo 版，2026-12-27 定案）：docs/plan.md §3.1、§3.4、§5、§6 M2.5 的 Go 移植，行为、文案、决策全部照
// 当时的 Electron 实现移植（该实现已归档，见仓库整理记录与 CHANGELOG 0.2.0–0.5.1）。
// 与 Electron 版的架构差异只有一处：Pi 页面和壳封面共用同一个窗口（mygo 没有可叠的
// WebContentsView），启动时窗口加载壳封面（embed 的本地前端），boot 成功后 LoadURL 到
// owner link；「页面 → 壳」的按钮动作走 phelow-action:// 自定义 scheme（OnWillNavigate 拦），
// 「壳 → 页面」走 Page().Eval(window.__phelowSetState…)。不用 Bind：远端 Pi 页面拿不到任何
// 壳能力（同一个 webview，桥面干脆为零）。
//
//   - 启动（D3：直接从 payload 位置跑，不复制）：运行位置不对（只读卷 / translocation 的只读路径）停在
//     「拖进应用程序」；服务已在跑就直航（每次都经新 owner link）；否则两步
//     （准备启动 → 连接服务）。每步失败进失败态（一句话原因 + [重试][打开日志]）。
//   - 托盘常驻（D5）：关窗只隐藏；托盘 16pt 模板图标 + 状态点（实心 = 在跑，空心 = 停了）；
//     左键显示窗口（服务没跑先走 boot），右键菜单六项；退出三选弹窗，答案记 App Support
//     下次默认；应用菜单 ⌘Q 同一条路。
//   - 状态探测（D13）：10 秒一次（已知端口 TCP 快探 + status 命令慢路），刷图标与 tooltip
//     （Phelow · 运行中 / 已停止，端口是内部细节不展示）；探测超时/失败不改状态，连续 3 次
//     失败才判「已停止」。
//   - 开机自启（D12）：托盘勾选 ↔ App.SetOpenAtLogin；自启（--hidden 或登录拉起）不开窗口，
//     只在托盘出现 + 拉服务。
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation" // mygo-automation 验收用（release 构建自动剔除）
)

//go:embed shell
var shellEmbed embed.FS

//go:embed icons/tray-running.png icons/tray-stopped.png
var trayIcons embed.FS

const (
	windowWidth      = 1100
	windowHeight     = 760
	quitBehaviorName = "mygo/quit-behavior.json"
)

var repoRoot = func() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(file))
}()

var bootT0 = time.Now() // 冷启动计时（实测清单第 7 条）：进程起步 → boot: done

const (
	probeIntervalDefaultMs = 10_000
	probeStatusDeadlineMs  = 8_000 // 探测慢路的 deadline：10 秒一跳，卡 8 秒内必须收场
)

// ── 壳的全局状态 ──────────────────────────────────────────────────────────────

var (
	win  *mygo.Window
	tray *mygo.Tray

	mu sync.Mutex // 守护下面全部可变状态

	gen          int
	bootBusy     bool
	shellStateK  string         // 壳封面此刻该显示的状态（probe/step/failed/stopped/moveneeded）
	shellStateP  map[string]any // 其 payload（step/reason/detail）
	shellActive  bool           // 当前页面是不是壳封面（Pi 页面上不 eval 壳状态）
	serviceSt    = &serviceState{Kind: stateProbing}
	knownPort    int
	probeBusy    bool
	quitting     bool // 退出流程放行 close（关窗只隐藏，D5）；App.Quit 时 mygo 自己也会给 Quitting
	winSuppresse bool // 自启静默（D12）：不开窗，托盘/激活点击解除
	cachedEnv    map[string]string
	payloadCache string
	probeStop    chan struct{}
	probeStarted bool
	lastTrayMenu *mygo.Menu // 最近一次给托盘建的菜单（tray-menu 自动化读它）
)

func envOn(key string) bool { return os.Getenv(key) == "1" }

func homeDir() string {
	if v := os.Getenv("HOME"); v != "" {
		return v
	}
	return "/tmp"
}

// ── 壳页面的状态驱动（__phelowSetState 经 Page().Eval；页面晚于状态时补发）──────

func setShellState(kind string, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	mu.Lock()
	shellStateK, shellStateP = kind, payload
	mu.Unlock()
	applyShellState()
}

func applyShellState() {
	mu.Lock()
	kind, payload, active := shellStateK, shellStateP, shellActive
	mu.Unlock()
	if win == nil || win.IsDestroyed() || !active {
		return
	}
	k, _ := json.Marshal(kind)
	p, _ := json.Marshal(payload)
	js := fmt.Sprintf("window.__phelowSetState(%s, %s);", k, p)
	_, _ = win.Page().Eval(js) // 页面没有这个函数（Pi 页）时 EvalError，吞掉
}

func setStep(step int, detail string) {
	payload := map[string]any{"step": step}
	if detail != "" {
		payload["detail"] = detail
	}
	setShellState("step", payload)
}

// ── 窗口 ──────────────────────────────────────────────────────────────────────

// signInPreload 是注入每个页面的 preload 脚本：命中上游的签入过渡页（/_pi-roam/sign-in/…，
// 消费 owner link 的那一跳）时，盖一层品牌化的居中遮罩（双竖笔 + 正在签入…），签入脚本照常
// 跑、跑完照常跳转。只动呈现：不删原内容（怕碰坏它的脚本），不注入 <style>（页面的 CSP 是
// style-src 'self'，会拦）；全部走 CSSOM 与 DOM 构建（CSP 不拦）。浏览器里打开同一页面时
// 这个脚本不存在，看到的仍是上游原样。
const signInPreload = `(function () {
  "use strict";
  function palette() {
    var dark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
    return dark
      ? { bg: "#1e1e20", fg: "#f2f2f4", dim: "#98989d", accent: "#96a4fb" }
      : { bg: "#ffffff", fg: "#1c1c1e", dim: "#6e6e73", accent: "#4f46e5" };
  }
  function go() {
    if (!/_pi-roam\/sign-in\//.test(location.pathname + location.search)) return;
    var d = document;
    if (d.documentElement.dataset.phelowSignIn === "1") return;
    d.documentElement.dataset.phelowSignIn = "1";
    var c = palette();
    var box = d.createElement("div");
    box.style.cssText = "text-align:center;color:" + c.fg + ";font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Helvetica Neue',sans-serif;";
    box.innerHTML =
      '<svg viewBox="8.774 33 60.344 57" width="52" height="49" aria-hidden="true"><g transform="translate(24 9) skewX(-16)" fill="' + c.accent + '"><rect x="8" y="24" width="18" height="57" rx="8"></rect><rect x="34" y="24" width="18" height="57" rx="8"></rect></g></svg>' +
      '<div style="font-size:22px;font-weight:600;margin:18px 0 10px;">Phelow</div>' +
      '<div style="font-size:14px;color:' + c.dim + ';">正在签入…</div>';
    var ov = d.createElement("div");
    ov.style.cssText = "position:fixed;inset:0;z-index:2147483647;display:flex;align-items:center;justify-content:center;background:" + c.bg + ";";
    ov.appendChild(box);
    var attach = function () {
      d.body.appendChild(ov);
      var kids = d.body.children;
      for (var i = kids.length - 1; i >= 0; i--) {
        if (kids[i] !== ov) kids[i].style.display = "none";
      }
    };
    if (d.body) attach();
    else d.addEventListener("DOMContentLoaded", attach, { once: true });
  }
  if (document.readyState === "loading") {
    document.addEventListener("readystatechange", function () {
      if (document.readyState !== "loading") go();
    });
  } else {
    go();
  }
})();`

func createWindow() {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     "Phelow",
		URL:       "/",
		Width:     windowWidth,
		Height:    windowHeight,
		MinWidth:  480,
		MinHeight: 360,
		Hidden:    winSuppresse, // 自启静默（D12）不开窗
		// 隐藏原生标题栏（0.8.0，用户 2026-12-28：「顶部标题栏使用 mac 自己原生的不是很精致」）：
		// 页面铺满窗口，红绿灯压在页面自己的顶行上（ZCode/Codex 同款）。hiddenInset 保持红绿灯的
		// macOS 标准内距，并挂一条空 NSToolbar 让顶条可拖。页面侧的让位与拖拽区：
		//   - Pi 页面：phelow.skin 用 --mygo-titlebar-* 变量让位、--app-region: drag 做拖拽区
		//     （mygo 只给壳窗口注入这些变量，浏览器里没有，皮肤 CSS 的回退值都是 0，不受影响）；
		//   - 壳封面：shell.css 同一套。
		TitleBarStyle: mygo.TitleBarHiddenInset,
		// 顶栏统一高度 40px（2026-12-29，用户：「红绿灯能移一下，往上移一点。因为现在的这个红绿灯在
		// coding 和在 home 下的展示并不统一。home 的顶栏我希望高度和 coding 的头部统一」）。mygo 的
		// TitleBarHeight 把红绿灯在这 40px 里纵向居中（顶边 (40 − 按钮高)/2，比 AppKit hiddenInset 的
		// 顶边高几 pt，中线和 32px 的按钮/标志同一条 y=20）；mygo 注入 --mygo-titlebar-height: 40px
		// （controls-bottom 随之约为 (40 + 按钮高)/2）。皮肤的 home 顶栏与 coding 侧栏头部都改读这个
		// 高度（--phelow-header-height），两边头部同高、内容共一条中线。
		TitleBarHeight: 40,
		// 生产构建里 loopback 的 Pi 页面默认是**不可信页面**（mygo 的信任判定只给开发版放行
		// localhost；window.go isTrusted），`window.mygo.call` 全被拒——0.10.0 的「选择」回退
		// 页面内浏览器即此因（开发版 go run 永远 trusted，所以本地验不出来）。绑定的服务面
		// 只有一个只读的选目录对话框，信任所有来源是安全的；壳窗口也只会加载封面与本地 Pi 页。
		Page: mygo.PageOptions{TrustedOrigins: []string{"*"}, PreloadScript: signInPreload},
		// 页面还没画出来时别闪白：封面底色同款（shell.css 的 --bg）。
		BackgroundColor: "light-dark(#ffffff, #1e1e20)",
	})
	win = w
	page := w.Page()
	// 右键菜单去掉浏览器自带的三项（2026-12-30，用户：「在空白地方右键会看到这样的菜单。你认为有用吗？」）：
	// 返回/前进/重新加载是 WebView 的网页遗产，单页聊天界面没有导航心智，误点「重新加载」整个渲染层重载。
	// 空白处（无可编辑、无选中文字、无链接/图）整份不弹；输入框与选中文字处保留原生编辑项（复制/粘贴/查询等），
	// 只摘掉那三项。mygo 在 macOS 是改 WKWebView 的菜单原位（willOpenMenu），查询/服务/拼写建议不受影响。
	page.OnContextMenu(func(e *mygo.ContextMenuEvent) {
		if e.Editable || e.SelectionText != "" || e.LinkURL != "" || e.ImageURL != "" || e.MediaURL != "" {
			e.Menu.Remove(mygo.ContextMenuBack, mygo.ContextMenuForward, mygo.ContextMenuReload, mygo.ContextMenuStop, mygo.ContextMenuInspect)
		} else {
			e.PreventDefault()
		}
	})
	page.OnDidFinishLoad(func() {
		url := page.URL()
		mu.Lock()
		active := shellActive
		mu.Unlock()
		log("page load finished: " + url)
		if active {
			applyShellState() // 页面晚于状态加载时（冷启动竞态）补上此刻该有的状态
		}
		// 更新状态补推（D22）：Pi 页（或封面）加载完成时补一次当前状态——封面页没有监听者，
		// Eval 无害；皮肤按 phelow:update 事件画更新 UI
		updateSvcOrDefault().pushCurrent("")
	})
	page.OnDidFailLoad(func(err *mygo.LoadError) {
		log(fmt.Sprintf("page load FAILED %d %s: %s", err.Code, err.Description, err.URL))
	})
	page.OnDidNavigate(func(url string) {
		if strings.HasPrefix(url, "mygo://") {
			return // 壳封面自己的导航不记（Electron 版只记 Pi 页面的 did-navigate）
		}
		log("navigate: " + url)
	})
	// 页面来的动作（壳封面三个按钮）：phelow-action:// 开头拦下执行，其余放行
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if strings.HasPrefix(e.URL, "phelow-action://") {
			e.PreventDefault()
			action := strings.TrimPrefix(e.URL, "phelow-action://")
			log("the shell page asked for an action: " + action)
			switch action {
			case "retry":
				spawnBoot()
			case "open_log":
				openShellLog()
			case "open_applications":
				openApplications()
			default:
				log("unknown shell action: " + action)
			}
		}
	})
	// 关窗只隐藏（D5）：红按钮 / ⌘W 都到不了 destroy；真正退壳只有退出流程（requestQuit）
	w.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting && !quitApproved() {
			e.PreventDefault()
			log("window close: hidden to the tray (D5)")
			w.Hide()
		}
	})
	if !winSuppresse {
		w.Show()
		w.Focus()
	}
}

func focusMain() {
	if win == nil || win.IsDestroyed() {
		return
	}
	mu.Lock()
	suppressed := winSuppresse
	mu.Unlock()
	if suppressed {
		return // 自启静默（D12）：boot 内部的聚焦不掀窗
	}
	win.Show()
	win.Restore()
	win.Focus()
}

// revealWindow 处理用户明确要窗口（托盘左键 / Dock 点击 / 二次启动）：解除自启静默再显示。
func revealWindow() {
	mu.Lock()
	winSuppresse = false
	mu.Unlock()
	focusMain()
}

// ── 启动状态机（D3：不复制，payload 就地跑；链 = 位置检查 → 探测 → 预热 → start）──────

// bootStale 报这一代 boot 是否已被更新的一代取代（重试时旧链路立即作废）。
func bootStale(g int) bool {
	mu.Lock()
	defer mu.Unlock()
	return g != gen
}

func spawnBoot() {
	mu.Lock()
	if bootBusy {
		mu.Unlock()
		log("boot ignored: one is already running")
		return
	}
	gen++
	g := gen
	bootBusy = true
	mu.Unlock()
	go func() {
		if err := boot(g); err != nil {
			log("boot crashed: " + err.Error())
		}
		mu.Lock()
		if gen == g {
			bootBusy = false
		}
		mu.Unlock()
	}()
}

func logRun(what string, out runOut) {
	var lines []string
	for _, l := range strings.Split(out.Merged, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	head := strings.Join(lines, " ⏎ ")
	code := "?"
	if out.Code != nil {
		code = fmt.Sprintf("%d", *out.Code)
	}
	log(fmt.Sprintf("%s: success %v code %s timed_out %v out: %s", what, out.Success, code, out.TimedOut, head))
}

// payloadOnce 只解析一次（D3：结果就是启动用的目录本身）。
func payloadOnce() (string, error) {
	mu.Lock()
	cached := payloadCache
	mu.Unlock()
	if cached != "" {
		return cached, nil
	}
	var resources string
	if mygo.App.IsPackaged() {
		if p, err := mygo.App.Path(mygo.PathResources); err == nil {
			resources = p
		}
	}
	for _, candidate := range payloadCandidates(repoRoot, resources) {
		if usablePayload(candidate) {
			mu.Lock()
			payloadCache = candidate
			mu.Unlock()
			log(fmt.Sprintf("payload: %s (manifest sha256 %s)", candidate, manifestSha256(candidate)))
			return candidate, nil
		}
	}
	return "", fmt.Errorf("没有找到可用的运行时包（payload）：.app 的 resources 里没有完整的 runtime/，仓库里也没有 payload/。")
}

// locationProblemFor 认运行位置检查（D3）：打包后查可执行文件是否落在 quarantine translocation 的
// 只读路径（D29 起不再查 .app 的 quarantine 属性本身——下载来的 app 都带着它，装对了也会被拦）；
// dev 只在 payload 不是仓库 payload/ 时查（PHELOW_PAYLOAD 指去只读位置仍要触发）。
func locationProblemFor(payload string) string {
	dev := !mygo.App.IsPackaged() && payload == filepath.Join(repoRoot, "payload")
	exe, _ := os.Executable()
	return runtimeLocationProblem(payload, dev, exe, nil)
}

// envOnce 认登录 shell 环境读一次存着（探测 10 秒一跳，不能每跳都 spawn 一次登录 shell）。
func envOnce() map[string]string {
	mu.Lock()
	defer mu.Unlock()
	if cachedEnv == nil {
		cachedEnv = loginEnv(homeDir())
	}
	return cachedEnv
}

func servicePaths() (node, roam string, err error) {
	payload, err := payloadOnce()
	if err != nil {
		return "", "", err
	}
	return roamPaths(payload)
}

func fail(g int, reason string) {
	log(fmt.Sprintf("FAILED (gen %d): %s", g, reason))
	if bootStale(g) {
		return
	}
	showShell()
	setShellState("failed", map[string]any{"reason": reason})
	focusMain()
}

// waitPortClosed 等端口不再应答（更新后停旧服务、起始前）；超时返回 false。
func waitPortClosed(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !portOpen(port) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// probeStatusAtBoot 认 boot 开头的探测（整 30 秒 deadline，与 10 秒一跳的 probeService 分开）。
func probeStatusAtBoot(node, roam, pi string) (int, bool, string) {
	env := envOnce()
	out := statusPi(node, roam, pi, env, statusDeadlineMs)
	logRun("status", out)
	if out.TimedOut {
		return 0, false, "status 超时"
	}
	if !out.Success {
		return 0, false, fmt.Sprintf("status 退出 %s", codeString(out.Code))
	}
	port, ok := parseStatusPort(out.Merged)
	return port, ok, ""
}

func startFailureReason(out runOut) string {
	line, ok := lastLine(out.Merged)
	if !ok {
		return fmt.Sprintf("start 退出 %s（没有输出）", codeString(out.Code))
	}
	if p, ok := seeLogPath(line); ok {
		return fmt.Sprintf("pi-roam 说：%s（它自己的日志：%s）", line, p)
	}
	return "pi-roam 说：" + line
}

func boot(g int) error {
	if win == nil || win.IsDestroyed() {
		log("boot: no main window")
		return nil
	}
	pi := piName()
	log(fmt.Sprintf("boot gen %d: begins (pi %s)", g, pi))
	showShell()

	// 0) payload 在哪、位置对不对（D3：不对就不跑，停在「拖进应用程序」）
	payload, err := payloadOnce()
	if err != nil {
		fail(g, err.Error())
		return nil
	}
	if problem := locationProblemFor(payload); problem != "" {
		log(fmt.Sprintf("FAILED (gen %d): 运行位置不对（%s）；请把 Phelow 拖进「应用程序」文件夹再打开", g, problem))
		if !bootStale(g) {
			showShell()
			setShellState("moveneeded", map[string]any{"reason": problem})
			focusMain()
		}
		return nil
	}
	node, roam, perr := servicePaths()
	if perr != nil {
		fail(g, perr.Error())
		return nil
	}

	// 0.5) 更新后的首次启动（D28，0.15.2）：上次装好更新时落了 mygo/update-restart——跑着的服务
	//    还跑在旧运行时上（旧核心 + 旧插件），先把它停掉，下面照常 start 会用新运行时拉起来，
	//    更新才真正生效。没服务在跑就什么都不用做（下面直接起新的）。
	if version, ok := consumeUpdateRestartMarkerAt(updateRestartMarkerPath()); ok {
		log("update restart: 上次装好 v" + version + "，本次启动把跑着的旧服务换成新核心")
		env := envOnce()
		before := statusPi(node, roam, pi, env, statusDeadlineMs)
		logRun("status (update restart)", before)
		port, portOK := parseStatusPort(before.Merged)
		if portOK && port > 0 {
			out := stopPi(node, roam, pi, env)
			logRun("stop (update restart)", out)
			if out.TimedOut || !out.Success {
				log("update restart: 旧服务没停成功，继续正常启动（会沿用旧核心）")
			} else if !waitPortClosed(port, 5*time.Second) {
				log(fmt.Sprintf("update restart: stop 说成了，但端口 %d 还在答", port))
			} else {
				log(fmt.Sprintf("update restart: 旧服务已停（端口 %d 不再答），下面用新运行时拉起", port))
			}
		} else {
			log("update restart: 没有在跑的服务，直接起（已是新运行时）")
		}
		if bootStale(g) {
			return nil
		}
	}

	// 1) 服务已在跑 → 直航（每次都经新 owner link：壳的 webview 可能还没签入过，直接进
	//    根地址会落在 Signed out；已签入时重签无害，过期会话顺带自愈）
	if !bootStale(g) {
		log("probe: " + payload)
		port, ok, perr := probeStatusAtBoot(node, roam, pi)
		if perr == "" && ok && port > 0 && !bootStale(g) {
			log(fmt.Sprintf("probe: the service already runs on port %d; fetching a fresh owner link", port))
			adoptRunning(port)
			var link string
			var linkOK bool
			env := envOnce()
			out := linkPi(node, roam, pi, env)
			logRun("login --link", out)
			if out.Success {
				link, linkOK = parseLink(out.Merged)
			}
			if bootStale(g) {
				return nil
			}
			target := fmt.Sprintf("http://127.0.0.1:%d/", port)
			if !linkOK {
				log("probe: no owner link from login --link; navigating to the port's page")
			} else {
				target = link
			}
			log("probe: navigating")
			if err := win.Page().LoadURL(target); err != nil {
				log("probe navigation failed: " + err.Error())
			} else {
				markPageAsPi()
				focusMain()
				log(fmt.Sprintf("boot: done (probe fast path) (%d ms since process start)", time.Since(bootT0).Milliseconds()))
				return nil
			}
		} else if !bootStale(g) {
			if perr != "" {
				log("probe: " + perr)
			}
			log("probe: the service is not running")
		}
	}
	if bootStale(g) {
		return nil
	}

	// 2) 准备启动（预热 payload 的解释器）
	setStep(1, "")
	focusMain()
	if err := warmNode(payload); err != nil {
		fail(g, "准备启动失败："+err.Error())
		return nil
	}
	if bootStale(g) {
		return nil
	}

	// 3) 连接服务（start，解析端口与 owner link）。start 之前先把发行版自带的插件锁开（D14）：
	//    往这个 Pi 自己的 pi.json 写 plugins.on；只记日志，锁不上也照常启动。
	setStep(2, "")
	env := envOnce()
	lockBuiltinPlugins(pi, env)
	if bootStale(g) {
		return nil
	}
	out := startPi(node, roam, pi, env)
	logRun("start", out)
	if bootStale(g) {
		return nil
	}
	if out.TimedOut {
		fail(g, "服务启动超时（120 秒没有完成）")
		return nil
	}
	if !out.Success {
		fail(g, startFailureReason(out))
		return nil
	}
	port, portOK := parsePort(out.Merged)
	link, linkOK := parseLink(out.Merged)
	if linkOK {
		log("navigating to the owner link")
		if err := win.Page().LoadURL(link); err != nil {
			fail(g, "导航失败（看日志）："+err.Error())
			return nil
		}
	} else if portOK {
		log("start gave a port but no owner link (no sign-in plugin); navigating to the port's page")
		if err := win.Page().LoadURL(fmt.Sprintf("http://127.0.0.1:%d/", port)); err != nil {
			fail(g, "导航失败（看日志）："+err.Error())
			return nil
		}
	} else {
		fail(g, "start 的输出里没有端口，也没有 owner link（原文在日志里）")
		return nil
	}
	if portOK {
		adoptRunning(port)
	}
	markPageAsPi()
	focusMain()
	log(fmt.Sprintf("boot: done (%d ms since process start)", time.Since(bootT0).Milliseconds()))
	return nil
}

// markPageAsPi 记当前页面已是 Pi（壳状态不再往里 eval）。
func markPageAsPi() {
	mu.Lock()
	shellActive = false
	mu.Unlock()
}

// showShell 让窗口回到壳封面：重新加载本地前端（Electron 版是掀开叠着的壳 webContents）。
func showShell() {
	if win == nil || win.IsDestroyed() {
		return
	}
	mu.Lock()
	shellActive = true
	mu.Unlock()
	_ = win.Page().LoadURL("/")
}

// ── 状态探测（D13）：10 秒一跳，托盘图标 + tooltip 跟随 ────────────────────────

func currentServiceState() *serviceState {
	mu.Lock()
	defer mu.Unlock()
	s := *serviceSt
	return &s
}

// adoptRunning 探测确认在跑：记端口、状态立即落为 running（托盘马上变实心）。
func adoptRunning(port int) {
	mu.Lock()
	knownPort = port
	*serviceSt = serviceState{Kind: stateRunning, Port: port, HasPort: true}
	mu.Unlock()
	updateTray()
}

// probeService 一跳探测：快路 TCP 探已知端口（2 秒）；慢路 status 命令（8 秒）。
func probeService() probeResult {
	mu.Lock()
	kp := knownPort
	mu.Unlock()
	if kp > 0 && portOpen(kp) {
		return probeResult{Kind: stateRunning, Port: kp, HasPort: true}
	}
	node, roam, err := servicePaths()
	if err != nil {
		return probeResult{Kind: "unknown"}
	}
	out := statusPi(node, roam, piName(), envOnce(), probeStatusDeadlineMs)
	if port, ok := parseStatusPort(out.Merged); ok {
		return probeResult{Kind: stateRunning, Port: port, HasPort: true}
	}
	if out.TimedOut {
		return probeResult{Kind: "unknown"} // 命令超时不改状态（D13）
	}
	return probeResult{Kind: stateStopped} // status 明确答了「没有端口」= 没在跑
}

func probeOnce() {
	mu.Lock()
	if quitting || probeBusy {
		mu.Unlock()
		return
	}
	probeBusy = true
	mu.Unlock()
	defer func() {
		mu.Lock()
		probeBusy = false
		mu.Unlock()
	}()
	result := probeService()
	before := currentServiceState()
	next := nextServiceState(before, result, probeFailLimit)
	if before.Kind != next.Kind || before.Port != next.Port {
		log(fmt.Sprintf("probe: state %s%s → %s%s (failStreak %d/%d)",
			before.Kind, portSuffix(before), next.Kind, portSuffix(&next), next.FailStreak, probeFailLimit))
		mu.Lock()
		*serviceSt = next
		mu.Unlock()
		updateTray()
	} else {
		mu.Lock()
		*serviceSt = next
		mu.Unlock()
	}
}

func portSuffix(s *serviceState) string {
	if s.HasPort {
		return fmt.Sprintf(":%d", s.Port)
	}
	return ""
}

func startProbing() {
	mu.Lock()
	if probeStarted {
		mu.Unlock()
		return
	}
	probeStarted = true
	probeStop = make(chan struct{})
	stop := probeStop
	mu.Unlock()
	go func() {
		interval := time.Duration(probeIntervalDefaultMs) * time.Millisecond
		if v := os.Getenv("PHELOW_PROBE_INTERVAL_MS"); v != "" {
			if n, ok := atoi(v); ok && n >= 2_000 {
				interval = time.Duration(n) * time.Millisecond
			}
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		probeOnce()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				probeOnce()
			}
		}
	}()
}

func stopProbing() {
	mu.Lock()
	defer mu.Unlock()
	if probeStop != nil {
		close(probeStop)
		probeStop = nil
	}
}

func atoi(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
		if n > 1<<30 {
			return 0, false
		}
	}
	return n, len(s) > 0
}

// ── 托盘（D5/D12/D13）────────────────────────────────────────────────────────

// trayBitmap 已由品牌模板图取代（M3 图标，2026-12-28）：icons/tray-running.png（双竖笔实 +
// 状态点实心）和 icons/tray-stopped.png（双笔 40%、点空心），@2x 32×32、黑 + alpha——模板图只吃
// alpha（菜单栏自动按深浅色反色），实心/空心的对比照旧是 §5 草图的 ●/○。源图由
// icons/make.sh 从 media-desk/assets/brand 的 phelow-mark 生成。
func trayIcon(running bool) []byte {
	name := "icons/tray-stopped.png"
	if running {
		name = "icons/tray-running.png"
	}
	data, err := trayIcons.ReadFile(name)
	if err != nil {
		log("tray icon: WARNING read " + name + ": " + err.Error())
		return nil
	}
	return data
}

func trayBitmap(size int, running bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	S := float64(size) / 16.0
	const SS = 4 // 每像素 4×4 超采样出抗锯齿
	cx, cy := 7.2*S, 6.6*S
	r := 4.4 * S // ◆ 的对角半径
	dx, dy := 12.0*S, 12.0*S
	rDot := 2.2 * S
	rHole := 1.0 * S
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			hit := 0
			for sy := 0; sy < SS; sy++ {
				for sx := 0; sx < SS; sx++ {
					px := float64(x) + (float64(sx)+0.5)/SS
					py := float64(y) + (float64(sy)+0.5)/SS
					inDiamond := abs(px-cx)+abs(py-cy) <= r
					d := hypot(px-dx, py-dy)
					inDot := d <= rDot && (running || d >= rHole)
					if inDiamond || inDot {
						hit++
					}
				}
			}
			a := uint8(255 * hit / (SS * SS))
			if a > 0 {
				i := (y*size + x) * 4
				img.Pix[i] = 0   // R，黑（模板图只看 alpha）
				img.Pix[i+1] = 0 // G
				img.Pix[i+2] = 0 // B
				img.Pix[i+3] = a // A
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func hypot(x, y float64) float64 {
	return sqrt(x*x + y*y)
}

func sqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	z := v
	for i := 0; i < 40; i++ {
		z = (z + v/z) / 2
	}
	return z
}

func createTray() {
	var err error
	tray, err = mygo.NewTray(mygo.TrayOptions{
		ID:             "phelow",
		Icon:           trayIcon(false),
		IconIsTemplate: true,
		ToolTip:        trayTooltip(nil),
	})
	if err != nil {
		log("tray: WARNING creation failed: " + err.Error())
		return
	}
	// 不给托盘常驻菜单（那样左键也弹菜单，左键「显示窗口」就没了）：
	// 左键 = 显示窗口，右键 = 现建菜单弹一次，收起后把菜单摘掉（见 trayRightClick）
	tray.OnClick(func() { trayShow() })
	tray.OnRightClick(func() { trayRightClick() })
	updateTray()
	log("tray: created (16pt template + status dot, @2x via SetIconSize)")
}

// trayRightClick 右键：现建菜单弹一次，收起后把菜单从状态栏项上摘掉。
//
// 摘这一步不能省（2026-12-27 验收时读 mygo 的 darwin 层 + 独立 AppKit 实验发现）：SetMenu(m)
// 会把 NSMenu 挂到状态栏项上；AppKit 对挂了菜单的状态栏项，左键也弹菜单、不再发点击
// （mygo SetMenu 的文档：「nil removes it so clicks reach OnClick」）。PopUpMenu 收起后只是把
// 弹出期间换上的那份还原成「之前那份」——而之前那份正是 SetMenu 挂上的。不摘的话，用户
// 右键过一次之后，左键就再也显示不了窗口。自动化的「托盘点击」是直接调处理函数、绕过原生
// 路径的，所以这个 bug 用它测不出来。
//
// 时序是安全的：mygo 的 fire 在主线程同步调处理器；PopUpMenu 里的 performClick 开嵌套事件
// 循环、菜单收起才返回（实验：挂了菜单时 performClick 不重发 action、阻塞到收起），所以
// 紧接着的 SetMenu(nil) 一定在菜单收起之后跑。
func trayRightClick() {
	if tray == nil {
		return
	}
	m := buildTrayMenu()
	mu.Lock()
	lastTrayMenu = m
	mu.Unlock()
	tray.SetMenu(m)
	tray.PopUpMenu()
	tray.SetMenu(nil)
	mu.Lock()
	lastTrayMenu = nil
	mu.Unlock()
}

// buildTrayMenu 认右键菜单六项（§5 草图）；勾选框状态读自系统，菜单每次弹出现建。
func buildTrayMenu() *mygo.Menu {
	running := currentServiceState().Kind == stateRunning
	stopStart := "启动服务"
	if running {
		stopStart = "停止服务"
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 Phelow", Click: func(*mygo.MenuItem, *mygo.Window) { trayShow() }},
		{Label: "重新登录", Click: func(*mygo.MenuItem, *mygo.Window) { go menuRelogin() }},
		{Label: stopStart, Click: func(*mygo.MenuItem, *mygo.Window) {
			if running {
				go menuStop(true)
			} else {
				spawnBoot()
			}
		}},
		{Label: "开机时启动", Type: mygo.MenuItemCheckbox, Checked: loginItemOn(),
			Click: func(item *mygo.MenuItem, _ *mygo.Window) { go setLoginItem(item.Checked) }},
		mygo.Separator(),
		buildUpdateMenuItem(),
		{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { go updateCheckFromTray() }},
		mygo.Separator(),
		{Label: "退出 Phelow…", Click: func(*mygo.MenuItem, *mygo.Window) { go requestQuit() }},
	})
}

func updateTray() {
	if tray == nil {
		return
	}
	running := currentServiceState().Kind == stateRunning
	if err := tray.SetIconSize(trayIcon(running), true, 16, 16); err != nil {
		log("tray update failed: " + err.Error())
	}
	tray.SetToolTip(fullTrayTooltip(currentServiceState()))
}

// trayShow 认托盘左键：显示窗口；服务停了先走 boot（它拉服务、进页面、掀窗）。
func trayShow() {
	log("tray: left click")
	if currentServiceState().Kind == stateStopped {
		spawnBoot()
		return
	}
	revealWindow()
}

// ── 开机自启（D12）───────────────────────────────────────────────────────────

func loginItemOn() bool {
	on := false
	func() {
		defer func() { recover() }() // App 没起来时不炸
		on = mygo.App.OpenAtLogin()
	}()
	return on
}

func setLoginItem(on bool) {
	log("login item: " + boolText(on))
	if err := mygo.App.SetOpenAtLogin(on); err != nil {
		log("login item set failed: " + err.Error())
	}
	log("login item: openAtLogin now " + boolText(mygo.App.OpenAtLogin()))
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// ── 退出三选（D5）：「停止并退出 / 只退出 / 取消」，答案记 App Support 下次做默认 ────────

func quitBehaviorFile() string {
	return filepath.Join(appSupportDir(homeDir()), quitBehaviorName)
}

func loadQuitBehavior() (stopOnQuit bool, ok bool) {
	data, err := os.ReadFile(quitBehaviorFile())
	if err != nil {
		return false, false
	}
	var value struct {
		StopOnQuit bool `json:"stopOnQuit"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return false, false
	}
	return value.StopOnQuit, true
}

func saveQuitBehavior(stopOnQuit bool) {
	file := quitBehaviorFile()
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	data, _ := json.Marshal(map[string]bool{"stopOnQuit": stopOnQuit})
	if err := os.WriteFile(file, data, 0o644); err != nil {
		log("quit behavior save failed: " + err.Error())
		return
	}
	log("quit behavior saved: " + string(data))
}

// quitApproved 报退出流程已放行（关窗只隐藏的唯一例外）。
func quitApproved() bool {
	mu.Lock()
	defer mu.Unlock()
	return quitting
}

// requestQuit 认退出壳：问一次「同时停止后台服务吗」；答案记下来，下次做默认按钮。
func requestQuit() {
	log("quit requested")
	var response int
	hook := os.Getenv("PHELOW_TEST_QUIT")
	switch hook {
	case "stop", "keep", "cancel":
		if hook == "stop" {
			response = 0
		} else if hook == "keep" {
			response = 1
		} else {
			response = 2
		}
		log("quit: test hook PHELOW_TEST_QUIT=" + hook + " (dialog skipped)")
	default:
		stopOnQuit, answered := loadQuitBehavior()
		defaultButton := 1 // 没答过默认「只退出」
		if answered && stopOnQuit {
			defaultButton = 0
		}
		parent := messageBoxParent()
		r, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        parent,
			Type:          mygo.MessageQuestion,
			Title:         "退出 Phelow",
			Message:       "同时停止后台服务吗？",
			Detail:        "「停止并退出」停掉 Phelow 服务再退壳；「只退出」服务继续在后台跑。",
			Buttons:       []string{"停止并退出", "只退出", "取消"},
			DefaultButton: defaultButton,
			CancelButton:  2,
		})
		response = r.Button
	}
	if response == 2 {
		log("quit: cancelled")
		return
	}
	saveQuitBehavior(response == 0)
	if response == 0 {
		log("quit: stop and exit")
	} else {
		log("quit: exit only")
	}
	mu.Lock()
	quitting = true
	mu.Unlock()
	stopProbing()
	if response == 0 {
		stopServiceBestEffort()
	}
	mygo.App.Quit()
}

// messageBoxParent 认弹窗挂谁：窗口可见才挂窗口（托盘触发时窗口多半藏着，挂隐藏窗口不可靠）。
func messageBoxParent() *mygo.Window {
	if win != nil && !win.IsDestroyed() && win.IsVisible() {
		return win
	}
	return nil
}

func alert(title, message string) {
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  messageBoxParent(),
		Type:    mygo.MessageWarning,
		Title:   title,
		Message: message,
		Buttons: []string{"知道了"},
	})
}

// stopServiceBestEffort 认退出时的服务停止：尽力一次（30 秒 deadline），结果只记日志，不再弹窗。
func stopServiceBestEffort() {
	pi := piName()
	env := envOnce()
	node, roam, err := servicePaths()
	if err != nil {
		log("quit: stop failed (exiting anyway): " + err.Error())
		return
	}
	before := statusPi(node, roam, pi, env, statusDeadlineMs)
	logRun("status (before quit stop)", before)
	port, portOK := parseStatusPort(before.Merged)
	out := stopPi(node, roam, pi, env)
	logRun("stop (quit)", out)
	if portOK && portOpen(port) {
		log(fmt.Sprintf("quit: the port %d still answers after stop", port))
	} else {
		log("quit: the service is stopped (or was not running)")
	}
}

// ── 菜单（「Phelow 服务」子菜单与托盘共用同一批处理函数）───────────────────────

func buildAppMenu() {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Phelow", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout, Label: "关于 Phelow"},
			mygo.Separator(),
			{Role: mygo.RoleHide, Label: "隐藏 Phelow"},
			{Role: mygo.RoleHideOthers, Label: "隐藏其他"},
			{Role: mygo.RoleUnhide, Label: "全部显示"},
			mygo.Separator(),
			{Label: "退出 Phelow…", Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) { go requestQuit() }},
		}},
		{Label: "Phelow 服务", Submenu: []*mygo.MenuItem{
			{Label: "停止 Phelow", Click: func(*mygo.MenuItem, *mygo.Window) { go menuStop(true) }},
			{Label: "打开 Phelow 数据目录", Click: func(*mygo.MenuItem, *mygo.Window) { menuOpenData() }},
			{Label: "重新登录", Click: func(*mygo.MenuItem, *mygo.Window) { go menuRelogin() }},
		}},
		{Label: "编辑", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			{Role: mygo.RolePaste},
			{Role: mygo.RoleSelectAll},
		}},
		{Label: "窗口", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
	}))
}

func reloginFail(reason string) {
	log("relogin FAILED: " + reason)
	showShell()
	setShellState("failed", map[string]any{"reason": reason})
	focusMain()
}

// menuStop 认停止服务（菜单/托盘）：确认一次 → stop（30 秒）→ 端口探测必须不再应答 →
// 壳窗口驻留在「已停止」页，托盘由探测转灰。
func menuStop(confirm bool) {
	pi := piName()
	sure := !confirm // 测试钩跳过确认
	if confirm {
		r, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        messageBoxParent(),
			Type:          mygo.MessageQuestion,
			Title:         "停止 Phelow",
			Message:       "确定停止 Phelow 服务吗？\n页面会失联，数据保留；重新打开 Phelow 随时可再启动。",
			Buttons:       []string{"取消", "停止"},
			DefaultButton: 1,
			CancelButton:  0,
		})
		sure = r.Button == 1
	}
	if !sure {
		log("menu stop: cancelled")
		return
	}
	node, roam, err := servicePaths()
	if err != nil {
		alert("停止 Phelow", err.Error())
		return
	}
	env := envOnce()
	before := statusPi(node, roam, pi, env, statusDeadlineMs)
	logRun("status (before stop)", before)
	port, portOK := parseStatusPort(before.Merged)

	out := stopPi(node, roam, pi, env)
	logRun("stop", out)
	if out.TimedOut {
		alert("停止 Phelow", "stop 30 秒没有完成（已在日志里）")
		return
	}
	if !out.Success {
		reason, _ := lastLine(out.Merged)
		if reason == "" {
			reason = "没有输出"
		}
		alert("停止 Phelow", "停止没有成功："+reason)
		return
	}
	if portOK {
		if portOpen(port) {
			alert("停止 Phelow", "后台服务没有停干净（看日志）")
			return
		}
		log(fmt.Sprintf("menu stop: port %d no longer answers", port))
	} else {
		log("menu stop: the status before the stop named no port, nothing to probe")
	}
	log(fmt.Sprintf("menu stop: the service of %s is stopped", pi))
	mu.Lock()
	knownPort = 0
	mu.Unlock()
	showShell()
	setShellState("stopped", map[string]any{})
	go probeOnce() // 托盘即刻转灰，不等下一个整跳
}

// menuRelogin 认重新登录：login --link 拿一条一次性 owner link 导航（plan §3.4 备用链路；
// 服务没跑它会顺带拉起）。
func menuRelogin() {
	pi := piName()
	node, roam, err := servicePaths()
	if err != nil {
		reloginFail(err.Error())
		return
	}
	env := envOnce()
	out := linkPi(node, roam, pi, env)
	logRun("login --link", out)
	mu.Lock()
	busy := bootBusy
	mu.Unlock()
	if busy {
		return // boot 在跑，让它接管导航
	}
	if out.Success {
		if link, ok := parseLink(out.Merged); ok {
			log("relogin: navigating to the fresh owner link")
			if win != nil && !win.IsDestroyed() {
				if err := win.Page().LoadURL(link); err == nil {
					markPageAsPi()
					focusMain()
					return
				}
			}
			reloginFail("导航 owner link 失败（看日志）")
			return
		}
	}
	reason, _ := lastLine(out.Merged)
	if reason == "" {
		reason = "login --link 没有给出链接"
	}
	reloginFail("重新登录失败：" + reason)
}

// menuOpenData 认打开 Phelow 数据目录：Finder 开 `~/Library/Application Support/Pi/pis/<名>`
// （不在就开上一层）。
func menuOpenData() {
	pi := piName()
	home := homeDir()
	pis := filepath.Join(home, "Library", "Application Support", "Pi", "pis")
	dir := filepath.Join(pis, pi)
	var target string
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		target = dir
	} else if st, err := os.Stat(pis); err == nil && st.IsDir() {
		log("menu open-data: " + dir + " is not there yet; opening its parent")
		target = pis
	} else {
		log("menu open-data: no Pi folder yet; opening Application Support/Pi")
		target = filepath.Join(home, "Library", "Application Support", "Pi")
	}
	log("menu open-data: opening " + target)
	if err := exec.Command("/usr/bin/open", target).Start(); err != nil {
		log("menu open-data failed: " + err.Error())
		alert("打开数据目录", "打开失败："+err.Error())
	}
}

// ── 页面来的动作（phelow-action:// 的两个出口）────────────────────────────────

func openShellLog() {
	file := logFile(homeDir())
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	if _, err := os.Stat(file); err != nil {
		f, err := os.Create(file)
		if err == nil {
			_ = f.Close()
		}
	}
	log("the shell page asked for the log; opening " + file)
	if err := exec.Command("/usr/bin/open", "-t", file).Start(); err != nil {
		log("open log failed: " + err.Error())
	}
}

func openApplications() {
	log("the shell page asked for the Applications folder; opening /Applications")
	if err := exec.Command("/usr/bin/open", "/Applications").Start(); err != nil {
		log("open applications failed: " + err.Error())
	}
}

// ── 测试控制通道（只设了 PHELOW_TEST_CTRL=1 才有行为；正常启动零行为）────────────
// 行协议，一条命令一行，回 `ok`/`err`/`ok {json}`。监听 127.0.0.1 随机端口，端口写到
// PHELOW_TEST_CTRL_FILE 供探针找（与 Electron 版控制通道同款）。

func startControlServer() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log("control server failed: " + err.Error())
		return
	}
	if file := os.Getenv("PHELOW_TEST_CTRL_FILE"); file != "" {
		addr := ln.Addr().(*net.TCPAddr)
		_ = os.WriteFile(file, []byte(fmt.Sprintf("%d", addr.Port)), 0o644)
		log(fmt.Sprintf("control server on 127.0.0.1:%d (file %s)", addr.Port, file))
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleControlConn(conn)
		}
	}()
}

func handleControlConn(conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 4096)
	acc := ""
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			acc += string(buf[:n])
			for {
				at := strings.Index(acc, "\n")
				if at == -1 {
					break
				}
				line := strings.TrimSpace(acc[:at])
				acc = acc[at+1:]
				if line != "" {
					reply := handleControl(line)
					_, _ = conn.Write([]byte(reply + "\n"))
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func handleControl(line string) string {
	log("control: " + line)
	// update-prefs <json>：带参数的更新偏好（其余更新命令在下面的 switch 里）
	if rest, ok := strings.CutPrefix(line, "update-prefs "); ok {
		var p UpdatePrefs
		if err := json.Unmarshal([]byte(rest), &p); err != nil {
			return "err " + err.Error()
		}
		st, err := updateSvcOrDefault().setPrefs(p)
		if err != nil {
			return "err " + err.Error()
		}
		info, _ := json.Marshal(st)
		return "ok " + string(info)
	}
	switch line {
	case "focus-pi":
		revealWindow()
		return "ok"
	case "probe-mode":
		if win != nil && !win.IsDestroyed() {
			win.SetAlwaysOnTop(true)
			revealWindow()
		}
		return "ok"
	case "blur-main":
		if win != nil && !win.IsDestroyed() {
			win.Blur()
		}
		return "ok"
	case "blur-pi":
		if win != nil && !win.IsDestroyed() {
			win.Blur()
		}
		return "ok"
	case "close-window":
		if win != nil && !win.IsDestroyed() {
			win.Close()
		}
		return "ok"
	case "tray-click":
		trayShow()
		return "ok"
	case "tray-open":
		// 模拟右键的「菜单挂着」那一刻：现建菜单装进托盘记录并挂到状态栏项上（mygo-automation 的
		// tray-menu / tray <label> 读它）。**会留着不摘**（真实右键收起后会摘，见 trayRightClick），
		// 这个状态下原生左键是弹菜单而不是显示窗口——自动化测左键请用 tray-click（直接调处理函数）
		// 或先 tray-close。
		if tray != nil {
			m := buildTrayMenu()
			mu.Lock()
			lastTrayMenu = m
			mu.Unlock()
			tray.SetMenu(m)
		}
		return "ok"
	case "tray-close":
		// 摘掉 tray-open 挂上的菜单，回到左键能到 OnClick 的状态
		if tray != nil {
			tray.SetMenu(nil)
		}
		mu.Lock()
		lastTrayMenu = nil
		mu.Unlock()
		return "ok"
	case "tray-right-click":
		// 走真实的右键处理器：会真的把菜单弹出来。PopUpMenu 阻塞到菜单收起，所以另起 goroutine，
		// 控制通道立刻回 ok
		if tray != nil {
			go trayRightClick()
		}
		return "ok"
	case "tray-info":
		st := currentServiceState()
		mu.Lock()
		hasMenu := lastTrayMenu != nil
		mu.Unlock()
		info, _ := json.Marshal(map[string]any{
			"trayExists": tray != nil,
			"tooltip":    fullTrayTooltip(st),
			"service":    st,
			"knownPort":  knownPort,
			"winVisible": win != nil && !win.IsDestroyed() && win.IsVisible(),
			"hasMenu":    hasMenu,
		})
		return "ok " + string(info)
	case "probe-now":
		probeOnce()
		st := currentServiceState()
		info, _ := json.Marshal(map[string]any{"service": st})
		return "ok " + string(info)
	case "login-item":
		return "ok " + boolText(loginItemOn())
	case "login-item-on":
		setLoginItem(true)
		return "ok " + boolText(loginItemOn())
	case "login-item-off":
		setLoginItem(false)
		return "ok " + boolText(loginItemOn())
	case "stop":
		menuStop(false)
		return "ok"
	case "relogin":
		menuRelogin()
		return "ok"
	case "open-data":
		menuOpenData()
		return "ok"
	case "quit":
		go requestQuit()
		return "ok"
	case "dom-text":
		if win == nil || win.IsDestroyed() {
			return "err no window"
		}
		v, err := win.Page().Eval("document.body.innerText")
		if err != nil {
			return "err " + err.Error()
		}
		s, _ := json.Marshal(v)
		return "ok " + string(s)
	case "update-status":
		info, _ := json.Marshal(updateSvcOrDefault().Status())
		return "ok " + string(info)
	case "update-check":
		// 发起一次用户主动的检查（结果经 phelow:update 事件与 update-status 送达）
		s, _ := updateSvcOrDefault().requestCheck()
		return "ok " + s
	case "update-install":
		// 只下载不重启（D22：安装与重启分离；重启走 update-relaunch）
		s, err := updateSvcOrDefault().requestDownload()
		if err != nil {
			return "err " + err.Error()
		}
		return "ok " + s
	case "update-relaunch":
		if err := updateSvcOrDefault().relaunch(); err != nil {
			return "err " + err.Error()
		}
		return "ok"
	case "update-skip":
		info, _ := json.Marshal(updateSvcOrDefault().skip())
		return "ok " + string(info)
	case "state":
		var piURL string
		if win != nil && !win.IsDestroyed() {
			piURL = win.Page().URL()
		}
		st := currentServiceState()
		mu.Lock()
		shell := shellStateK
		active := shellActive
		mu.Unlock()
		info, _ := json.Marshal(map[string]any{
			"piUrl": piURL, "shell": shell, "shellActive": active, "service": st,
		})
		return "ok " + string(info)
	default:
		return "err unknown command " + line
	}
}

// ── app 生命周期 ──────────────────────────────────────────────────────────────

func main() {
	setLogHome(homeDir())
	mygo.App.SetName("Phelow")
	// 前端（壳封面）进二进制：embed 的 shell/ 挂到 mygo://localhost/
	if sub, err := fs.Sub(shellEmbed, "shell"); err == nil {
		mygo.SetFrontend(sub)
	} else {
		println("phelow: embed frontend broken: " + err.Error())
		os.Exit(1)
	}
	// 单实例：二次打开只聚焦已有窗口
	if !mygo.App.RequestSingleInstanceLock() {
		log("a second launch: another instance holds the lock; exiting")
		os.Exit(0)
	}
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		log("a second launch: focusing the existing window")
		revealWindow()
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		mu.Lock()
		quitting = true
		mu.Unlock()
		stopProbing()
		log("quitting")
	})
	// 页面小桥（M2.9）：把原生的「选目录」面板给 Pi 页面用（皮肤在「选择」按钮处接）。
	// 服务面刻意最小（只有只读的选目录），因为 Bind 的方法对壳窗口里每个页面都可调。
	mygo.Bind(Shell{})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		// Dock 图标被点：用户明确要窗口（自启静默在这里解除）
		revealWindow()
	})

	mygo.App.WhenReady(func() {
		scheduleUpdateCheck()
		loginOn := false
		func() {
			defer func() { recover() }()
			loginOn = mygo.App.WasOpenedAtLogin()
		}()
		argvHidden := false
		for _, a := range os.Args[1:] {
			if a == "--hidden" {
				argvHidden = true
			}
		}
		mu.Lock()
		winSuppresse = argvHidden || loginOn
		suppressed := winSuppresse
		mu.Unlock()
		log(fmt.Sprintf("start: hidden=%v (argv --hidden %v, wasOpenedAtLogin %v)", suppressed, argvHidden, loginOn))
		buildAppMenu()
		createWindow()
		createTray()
		startProbing()

		if envOn("PHELOW_TEST_STOP") {
			go menuStop(false)
		}
		if envOn("PHELOW_TEST_RELOGIN") {
			go menuRelogin()
		}
		if envOn("PHELOW_TEST_OPEN_DATA") {
			menuOpenData()
		}
		if envOn("PHELOW_TEST_CTRL") {
			startControlServer()
		}

		spawnBoot()
	})
	if err := mygo.App.Run(); err != nil {
		println("run:", err.Error())
		os.Exit(1)
	}
}

// 自动更新（docs/plan.md M4，D18–D21 + D22 起）：mygo 内建更新器——`mygo keygen` 的 Ed25519 公钥编进应用，
// feed 指向 HTTPS 目录（`updates.url`，构建时可被 PHELOW_FEED_URL 环境变量改写），`mygo build` 产出
// 签名的整包归档、delta 与 manifest。
//
// 0.15.0 重写 UX（D22，产品原则：后台发现＝安静告知；下载和重启＝用户挑时机）：
//   - 更新路径上**绝不**出现 mygo.Dialog.Message（旧版的应用模态弹窗会把所有窗口点不了，长
//     CHANGELOG 塞 NSAlert 还会溢出）、**绝不** showShell() 切封面进度页——进度只经页面事件和
//     托盘 tooltip 体现，详情由皮肤在设置弹窗的「更新」节承载。
//   - 状态机（见 UpdateStatus 契约，皮肤按它画）：idle→latest/available→downloading→ready，
//     下载失败落 error（可用更新保留供重试）；检查本身失败不改 state，只记 lastCheckOk:false。
//   - 壳 ↔ 页面契约（另一个子代理照这份写页面，字段名不能改）：页面可调 Shell.UpdateStatus /
//     UpdateSetPrefs / UpdateCheck / UpdateDownload / UpdateSkip / UpdateRelaunch（Bind 服务），
//     壳每次状态变化推 window 的 `phelow:update` CustomEvent（detail = {status, action}），
//     action:"open" 只在托盘「检查更新…」时发（意为把设置弹窗开到「更新」节）。
//   - 定时（墙钟调度，Mac 睡眠时 Go 定时器不走，靠每 10 分钟看一次墙钟补）：autoCheck 开 =
//     启动 30 秒后首查，之后每次尝试后 +（成功 ? intervalHours : 1 小时）；手动检查同算一次尝试。
//     偏好与跳过版本、最近检查时间落盘 `mygo/updates.json`（与 quit-behavior.json 同目录同写法，
//     坏文件当默认；默认 autoCheck:true, intervalHours:24, autoDownload:true）。
//   - 安装与重启分离：下载装好只把状态置 ready（托盘出「重启以完成更新 vX」），**不**自动
//     Relaunch；只有 Shell.UpdateRelaunch（以 ready 为门——Bind 服务对每个页面可调，带「退出」
//     性质的方法必须设门槛）才重启。
//
// 假状态钩子（界面验收用，未设置时零行为）：环境变量 PHELOW_UPDATE_FAKE=<state>，
// state ∈ idle|latest|available|downloading|ready|error|dev|location（dev/location 是 !enabled 的
// 两种原因）。设置后 UpdateStatus() 返回该状态的假数据（运行版本 "0.14.1"、可用版本 "0.15.0"、
// notes 取仓库 CHANGELOG.md 的 `## [0.14.1]` 节原文、date "2026-12-29T08:00:00Z"、error 文案
// 「下载中断，请重试」、downloading 静态进度 42%）；UpdateCheck 一秒后把 state 变成 latest
// （假状态是 available/ready 时变 available）；UpdateDownload 三秒从 0 走到 1 再变 ready；
// UpdateSkip/UpdateSetPrefs 只改内存。假模式**不**写 updates.json、**不**调 mygo.Updater、
// 不跑后台定时（只响应页面/托盘的显式动作，保持验收可复现）。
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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

const (
	// updatePrefsName 是偏好文件的相对名（与 quitBehaviorName 同目录同写法）。
	updatePrefsName = "mygo/updates.json"

	// updateCheckTimeout 是一次检查的时限：30 秒够 manifest 与握手；安装不用它（下载以分钟计）。
	updateCheckTimeout = 30 * time.Second

	// updateCheckFailRetry 是检查失败后的重试间隔（成功走 prefs 的档位）。
	updateCheckFailRetry = time.Hour

	// updateFirstCheckDelay 是启动后的首查延迟（让 boot 先走完）。
	updateFirstCheckDelay = 30 * time.Second
)

// 更新状态机的五个业务状态（UpdateStatus.state；另有 latest）。
const (
	upStateIdle        = "idle"        // 本次启动还没完成过检查且没有持久化的结果
	upStateLatest      = "latest"      // 最近完成的检查没有更新的版本
	upStateAvailable   = "available"   // 有更新待下载（skipped 可为 true）
	upStateDownloading = "downloading" // 下载中
	upStateReady       = "ready"       // 已下载校验好、等重启（定时检查暂停）
	upStateError       = "error"       // 最近一次下载/校验失败（available 保留，供重试）
)

// updateIntervals 是自动检查间隔的三个档位（小时）；其它值在 UpdateSetPrefs 报错。
var updateIntervals = []int{4, 24, 168}

// UpdatePrefs 是用户偏好（Shell.UpdateSetPrefs 的入参、UpdateStatus.prefs、updates.json 的前三项）。
type UpdatePrefs struct {
	AutoCheck     bool `json:"autoCheck"`     // 定时静默检查
	IntervalHours int  `json:"intervalHours"` // 档位：4 / 24 / 168
	AutoDownload  bool `json:"autoDownload"`  // 发现未跳过的新版就自动下载
}

// UpdateStatus 是给页面（与测试通道）的状态快照——壳 ↔ 页面契约，字段名不能改。
type UpdateStatus struct {
	Enabled     bool        `json:"enabled"`     // mygo.Updater.Enabled()
	Reason      string      `json:"reason"`      // !enabled 时："dev" | "location"，否则 ""
	Version     string      `json:"version"`     // 运行中的版本
	State       string      `json:"state"`       // idle|latest|available|downloading|ready|error
	Checking    bool        `json:"checking"`    // 有一趟检查在跑
	Available   string      `json:"available"`   // 可用更新的版本号，否则 ""
	Skipped     bool        `json:"skipped"`     // 用户跳过了 available
	Date        string      `json:"date"`        // available 的发布日期 RFC3339 UTC，否则 ""
	Notes       string      `json:"notes"`       // available 的发布说明（Markdown 原文）
	Progress    float64     `json:"progress"`    // 下载中 0..1，否则 0
	Error       string      `json:"error"`       // state=="error" 时的人话中文，否则 ""
	LastCheckAt string      `json:"lastCheckAt"` // 最近一次检查尝试 RFC3339 UTC，否则 ""
	LastCheckOk *bool       `json:"lastCheckOk"` // 那次尝试：true 完成 / false 失败 / null 从未
	Prefs       UpdatePrefs `json:"prefs"`       // 当前偏好
}

// updateEventDetail 是 phelow:update 事件的 detail：{status, action}。action "open" 只在托盘
// 「检查更新…」时发（皮肤把设置弹窗开到「更新」节）。
type updateEventDetail struct {
	Status UpdateStatus `json:"status"`
	Action string       `json:"action"`
}

// updateSvc 是更新状态机。并发：一把互斥锁守全部字段；同一时间只跑一个检查、一个下载；
// 检查与下载都在后台 goroutine，页面方法（Shell 桥）拿锁取快照即回。
// checkFn / installFn / enabledFn / nowFn / relaunchFn / pushFn 可注入（单测不联网、不碰 mygo）。
type updateSvc struct {
	mu sync.Mutex

	prefs          UpdatePrefs // 当前偏好（启动时从 updates.json 载入）
	skippedVersion string      // 用户跳过的版本（持久化；出现不同版本号即失效）
	lastCheckAt    time.Time   // 最近一次检查尝试的时间（零值 = 从未）
	lastCheckOk    bool        // 那次尝试是否完成（lastCheckAt 非零时才有意义）

	avail    *mygo.Update // 当前可用更新（available/downloading/ready/error 都保留它）
	state    string       // upState* 之一
	errMsg   string       // state==error 时的人话原因
	progress float64      // 下载进度 0..1
	checking bool         // 有一趟检查在跑

	bootAt           time.Time     // 进程起步（首查 = boot + 30 秒）
	lastProgressPush time.Time     // 上次推进度事件的时间（节流用）
	wake             chan struct{} // 墙钟循环的踢醒信号（容量 1）
	prefsPath        string        // 偏好文件路径（零值 = 真路径；单测注入临时目录，别写用户 HOME）
	markerPath       string        // 更新重启服务标记路径（零值 = 真路径；单测注入临时目录）

	enabledOnce sync.Once // Updater.Enabled() 有安装位置探测（IO），进程内缓存
	enabled     bool

	fake string // PHELOW_UPDATE_FAKE 的值；"" = 真模式

	// 可注入（nil 时用真实现）
	checkFn    func(ctx context.Context) (*mygo.Update, error)
	installFn  func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error
	enabledFn  func() bool
	nowFn      func() time.Time
	relaunchFn func()
	pushFn     func(st UpdateStatus, action string)
}

// updateCore 是全局状态机（scheduleUpdateCheck 初始化；Shell 桥、托盘、测试通道都走它）。
var updateCore *updateSvc

// updateSvcOrDefault 取全局状态机（main 的 WhenReady 之前不会有人调；防御性兜底一份）。
func updateSvcOrDefault() *updateSvc {
	if updateCore == nil {
		updateCore = newUpdateService()
	}
	return updateCore
}

// ── e2e/本地测试钩：PHELOW_UPDATES_INSECURE=1 时对 feed 的 TLS 跳过校验（本地自签证书的
// 127.0.0.1 feed 专用）。生产/正式包不设这个环境变量，零行为。────────────────────────────
func init() {
	if os.Getenv("PHELOW_UPDATES_INSECURE") == "1" {
		updater.SetHTTPClient(&http.Client{Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}})
	}
}

// ── 纯函数（单测直收）────────────────────────────────────────────────────────

// validateUpdatePrefs 校验用户偏好：间隔只认 4 / 24 / 168。
func validateUpdatePrefs(p UpdatePrefs) error {
	for _, h := range updateIntervals {
		if p.IntervalHours == h {
			return nil
		}
	}
	return fmt.Errorf("检查间隔只支持 4、24、168 小时（收到 %d）", p.IntervalHours)
}

// nextCheckTime 从一次检查尝试算下一次静默检查：成功 = 尝试 + 档位；失败 = 尝试 + 1 小时；
// 从未尝试过 = 启动 + 30 秒（首查；boot 已过去很久就现在查）。持久化的最近一次成功检查距今
// 不到一小时时不需要特判「跳过首查」——最小档位 4 小时，公式天然把它推到档位点上。
func nextCheckTime(lastAttempt time.Time, lastOk bool, intervalHours int, bootAt, now time.Time) time.Time {
	if lastAttempt.IsZero() {
		t := bootAt.Add(updateFirstCheckDelay)
		if t.Before(now) {
			t = now
		}
		return t
	}
	step := time.Duration(intervalHours) * time.Hour
	if !lastOk {
		step = updateCheckFailRetry
	}
	return lastAttempt.Add(step)
}

// downloadErrorText 把安装/下载错误翻译成人话（state==error 的 error 字段）。
func downloadErrorText(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "下载中断，请重试"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "signature"), strings.Contains(msg, "verify"), strings.Contains(msg, "checksum"),
		strings.Contains(msg, "digest"), strings.Contains(msg, "key"):
		return "更新包校验没有通过（签名对不上），已放弃这次更新"
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "connection"), strings.Contains(msg, "tls"),
		strings.Contains(msg, "http"), strings.Contains(msg, "network"), strings.Contains(msg, "broken pipe"),
		strings.Contains(msg, "eof"), strings.Contains(msg, "dns"):
		return "网络问题，下载没有完成，请重试"
	case strings.Contains(msg, "no space"), strings.Contains(msg, "disk"):
		return "磁盘空间不够，请清理后重试"
	case strings.Contains(msg, "permission"):
		return "没有写入权限（安装位置不可写）"
	}
	return "下载或校验失败：" + err.Error()
}

// changelogSection 取 Keep a Changelog（## [版本] - 日期 标题）某一节的原文：从标题行到下一个
// 「\n## [」为止。找不到返回 ""。
func changelogSection(md, ver string) string {
	start := strings.Index(md, "## ["+ver+"]")
	if start < 0 {
		return ""
	}
	rest := md[start:]
	if at := strings.Index(rest[1:], "\n## ["); at >= 0 {
		rest = rest[:at+1]
	}
	return strings.TrimRight(rest, "\n\t ")
}

// ── 偏好落盘（updates.json，与 quit-behavior.json 同目录同写法；坏文件当默认）────────────

func updatePrefsPath() string {
	return filepath.Join(appSupportDir(homeDir()), updatePrefsName)
}

// updatePrefsFile 是 updates.json 的形状。
type updatePrefsFile struct {
	AutoCheck      bool   `json:"autoCheck"`
	IntervalHours  int    `json:"intervalHours"`
	AutoDownload   bool   `json:"autoDownload"`
	SkippedVersion string `json:"skippedVersion"`
	LastCheckAt    string `json:"lastCheckAt"`
	LastCheckOk    bool   `json:"lastCheckOk"`
}

// defaultUpdatePrefsFile 是没有文件（或文件坏）时的默认：每天自动查、自动下载。
func defaultUpdatePrefsFile() updatePrefsFile {
	return updatePrefsFile{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
}

// loadUpdatePrefsFrom 读一份偏好文件；解析失败或间隔不是合法档位时整体回默认。
func loadUpdatePrefsFrom(path string) updatePrefsFile {
	def := defaultUpdatePrefsFile()
	data, err := os.ReadFile(path)
	if err != nil {
		return def // 没有文件 = 第一次用，默认
	}
	var f updatePrefsFile
	if err := json.Unmarshal(data, &f); err != nil {
		log("update prefs: 坏文件当默认：" + err.Error())
		return def
	}
	if validateUpdatePrefs(UpdatePrefs{IntervalHours: f.IntervalHours}) != nil {
		log(fmt.Sprintf("update prefs: 间隔档位不认识（%d），回默认", f.IntervalHours))
		return def
	}
	return f
}

// saveUpdatePrefsTo 把偏好写盘（与 quit-behavior 同款：0700 目录、0644 文件、失败只记日志）。
func saveUpdatePrefsTo(path string, f updatePrefsFile) error {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// savePrefsPath 是本次落盘的目标（单测注入临时目录）。
func (c *updateSvc) savePrefsPath() string {
	if c.prefsPath != "" {
		return c.prefsPath
	}
	return updatePrefsPath()
}

// saveLocked 把当前偏好与检查记录落盘（假模式不落盘）。调用方持锁。
func (c *updateSvc) saveLocked() {
	if c.fake != "" {
		return
	}
	f := updatePrefsFile{
		AutoCheck:      c.prefs.AutoCheck,
		IntervalHours:  c.prefs.IntervalHours,
		AutoDownload:   c.prefs.AutoDownload,
		SkippedVersion: c.skippedVersion,
	}
	if !c.lastCheckAt.IsZero() {
		f.LastCheckAt = c.lastCheckAt.UTC().Format(time.RFC3339)
		f.LastCheckOk = c.lastCheckOk
	}
	if err := saveUpdatePrefsTo(c.savePrefsPath(), f); err != nil {
		log("update prefs save failed: " + err.Error())
	}
}

// ── 更新后重启服务的标记（D28，0.15.2）────────────────────────────────────────
//
// Install 成功（state 落 ready）时在 mygo/update-restart 落一行版本号：下次壳启动时看到它，就把还
// 在跑的旧服务停掉、用新运行时重新拉起——插件（皮肤、设置）与核心都是 Pi 启动时加载的，不换服务
// 新皮肤不会生效（0.15.1 用户实机踩到：更新后壳已经是新版，皮肤还是旧 Pi 里的旧版）。用户点「重启
// 以完成更新」或自己退出重开，两条路都是「下次启动」，所以标记在 Install 成功时就落，不等点重启。

const updateRestartMarkerName = "mygo/update-restart"

// updateRestartMarkerPath 是标记的真路径（与 updates.json 同目录）。
func updateRestartMarkerPath() string {
	return filepath.Join(appSupportDir(homeDir()), updateRestartMarkerName)
}

// restartMarkerPath 是本次落盘的目标（单测注入临时目录，别写用户 HOME）。
func (c *updateSvc) restartMarkerPath() string {
	if c.markerPath != "" {
		return c.markerPath
	}
	return updateRestartMarkerPath()
}

// writeUpdateRestartMarkerAt 落标记（内容是版本号，启动时写进日志）。
func writeUpdateRestartMarkerAt(path, version string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(version+"\n"), 0o644)
}

// consumeUpdateRestartMarkerAt 读并删掉标记：返回内容与是否在（空内容也算在）。
func consumeUpdateRestartMarkerAt(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	_ = os.Remove(path)
	return strings.TrimSpace(string(data)), true
}

// ── 初始化 ───────────────────────────────────────────────────────────────────

// newUpdateService 建状态机：真模式读偏好文件、启动墙钟调度；假模式（PHELOW_UPDATE_FAKE）
// 只造内存态。
func newUpdateService() *updateSvc {
	c := &updateSvc{
		bootAt: bootT0,
		nowFn:  time.Now,
		wake:   make(chan struct{}, 1),
	}
	c.enabledFn = c.probeEnabled
	c.checkFn = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.Check(ctx) }
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		return up.Install(ctx, progress)
	}
	c.relaunchFn = func() { mygo.App.Relaunch() }
	c.pushFn = pushUpdateEvent

	if fake := os.Getenv("PHELOW_UPDATE_FAKE"); isFakeState(fake) {
		return c.initFake(fake)
	}

	// 真模式：读偏好与检查记录（坏文件当默认）
	f := loadUpdatePrefsFrom(updatePrefsPath())
	c.prefs = UpdatePrefs{AutoCheck: f.AutoCheck, IntervalHours: f.IntervalHours, AutoDownload: f.AutoDownload}
	c.skippedVersion = f.SkippedVersion
	if t, err := time.Parse(time.RFC3339, f.LastCheckAt); err == nil {
		c.lastCheckAt = t
		c.lastCheckOk = f.LastCheckOk
	}
	c.state = upStateIdle
	if !c.lastCheckAt.IsZero() && c.lastCheckOk {
		c.state = upStateLatest // 有持久化的成功检查结果：最近完成的检查没有更新的版本
	}
	if c.enabledFn() {
		go c.runScheduler()
	}
	return c
}

// isFakeState 报 s 是不是合法的假状态值。
func isFakeState(s string) bool {
	switch s {
	case "idle", "latest", "available", "downloading", "ready", "error", "dev", "location":
		return true
	}
	return false
}

// probeEnabled 是真模式的 enabledFn：Updater.Enabled()（构建带 updates 且安装位置可写）进程内
// 只探一次——它有 MkdirTemp 探测的 IO，不该在每次状态快照里都跑。
func (c *updateSvc) probeEnabled() bool {
	c.enabledOnce.Do(func() { c.enabled = mygo.Updater.Enabled() })
	return c.enabled
}

// 假模式的固定数据（验收用）。
const (
	fakeRunningVersion   = "0.14.1"
	fakeAvailableVersion = "0.15.0"
	fakeChangelogVer     = "0.14.1" // notes 取仓库 CHANGELOG.md 的这一节
	fakeErrorText        = "下载中断，请重试"
)

var fakeUpdateDate = time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)

// fakeUpdateNotes 取仓库 CHANGELOG.md 的 0.14.1 节原文（假模式的 notes；读不到就一句话兜底）。
func fakeUpdateNotes() string {
	data, err := os.ReadFile(filepath.Join(repoRoot, "CHANGELOG.md"))
	if err == nil {
		if s := changelogSection(string(data), fakeChangelogVer); s != "" {
			return s
		}
	}
	return "## [" + fakeAvailableVersion + "]（假数据：读不到仓库的 CHANGELOG.md）"
}

// fakeUpdateOffer 是假模式的可用更新对象。
func fakeUpdateOffer() *mygo.Update {
	return &mygo.Update{Version: fakeAvailableVersion, Notes: fakeUpdateNotes(), Date: fakeUpdateDate}
}

// initFake 配置假模式：不落盘、不碰 mygo.Updater、不跑后台定时，只造内存态。
func (c *updateSvc) initFake(fake string) *updateSvc {
	c.fake = fake
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true} // 假偏好 = 默认（只改内存）
	c.enabledFn = func() bool { return fake != "dev" && fake != "location" }
	c.checkFn = func(ctx context.Context) (*mygo.Update, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		if fake == "available" || fake == "ready" {
			return fakeUpdateOffer(), nil
		}
		return nil, nil
	}
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		// 三秒从 0 走到 1（每 100ms 一格）
		for i := 1; i <= 30; i++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			progress(int64(i), 30)
		}
		return nil
	}
	switch fake {
	case "available":
		c.avail, c.state = fakeUpdateOffer(), upStateAvailable
	case "downloading":
		c.avail, c.state, c.progress = fakeUpdateOffer(), upStateDownloading, 0.42
	case "ready":
		c.avail, c.state, c.progress = fakeUpdateOffer(), upStateReady, 1
	case "error":
		c.avail, c.state, c.errMsg = fakeUpdateOffer(), upStateError, fakeErrorText
	default:
		c.state = upStateIdle // idle / latest / dev / location
	}
	if fake == "latest" {
		c.state = upStateLatest
	}
	if fake != "idle" && fake != "dev" && fake != "location" {
		c.lastCheckAt, c.lastCheckOk = c.nowFn().Add(-time.Hour), true
	}
	return c
}

// ── 状态快照 ─────────────────────────────────────────────────────────────────

// Status 返回当前状态快照（无副作用）。
func (c *updateSvc) Status() UpdateStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshotLocked()
}

// snapshotLocked 组一份 UpdateStatus。调用方持锁。
func (c *updateSvc) snapshotLocked() UpdateStatus {
	st := UpdateStatus{
		Version:  appVersion(),
		State:    c.state,
		Checking: c.checking,
		Progress: c.progress,
		Prefs: UpdatePrefs{
			AutoCheck:     c.prefs.AutoCheck,
			IntervalHours: c.prefs.IntervalHours,
			AutoDownload:  c.prefs.AutoDownload,
		},
	}
	if c.enabledFn() {
		st.Enabled = true
	} else if c.fake == "dev" {
		st.Reason = "dev" // 假模式：原因按假状态给（验收要看哪一种就给哪一种）
	} else if c.fake == "location" || appVersion() != "dev" {
		st.Reason = "location"
	} else {
		st.Reason = "dev"
	}
	if c.avail != nil {
		st.Available = c.avail.Version
		st.Skipped = c.skippedVersion == c.avail.Version
		if !c.avail.Date.IsZero() {
			st.Date = c.avail.Date.UTC().Format(time.RFC3339)
		}
		st.Notes = c.avail.Notes
	}
	if c.state == upStateError {
		if c.fake != "" {
			st.Error = fakeErrorText
		} else {
			st.Error = c.errMsg
		}
	}
	if !c.lastCheckAt.IsZero() {
		st.LastCheckAt = c.lastCheckAt.UTC().Format(time.RFC3339)
		ok := c.lastCheckOk
		st.LastCheckOk = &ok
	}
	if c.fake != "" {
		st.Version = fakeRunningVersion
	}
	return st
}

// ── 事件与托盘 ───────────────────────────────────────────────────────────────

// pushUpdateEvent 把更新状态推给页面：window 的 `phelow:update` CustomEvent
// （detail = {status, action}）。封面页没有监听者，Eval 失败吞掉——正常。
func pushUpdateEvent(st UpdateStatus, action string) {
	mu.Lock()
	w := win
	mu.Unlock()
	if w == nil || w.IsDestroyed() {
		return
	}
	payload, err := json.Marshal(updateEventDetail{Status: st, Action: action})
	if err != nil {
		return
	}
	_, _ = w.Page().Eval(`window.dispatchEvent(new CustomEvent("phelow:update",{detail:` + string(payload) + `}));`)
}

// emitSt 在锁外推一次事件并刷托盘（tooltip 追加更新后缀）。
func (c *updateSvc) emitSt(st UpdateStatus, action string) {
	if c.pushFn != nil {
		c.pushFn(st, action)
	}
	updateTray()
}

// pushCurrent 补推一次当前状态（Pi 页加载完成、托盘「检查更新…」用）。
func (c *updateSvc) pushCurrent(action string) {
	c.emitSt(c.Status(), action)
}

// updateTooltipSuffix 是托盘 tooltip 的更新追加文案（"" = 不追加；拼在现有 trayTooltip 之后）。
func updateTooltipSuffix() string {
	st := updateSvcOrDefault().Status()
	switch st.State {
	case upStateReady:
		return " · 更新已就绪，重启后生效"
	case upStateAvailable:
		if !st.Skipped {
			return " · 有可用更新 v" + st.Available
		}
	}
	return ""
}

// fullTrayTooltip = 服务状态文案 + 更新后缀（updateTray 与测试通道 tray-info 共用）。
func fullTrayTooltip(st *serviceState) string {
	return trayTooltip(st) + updateTooltipSuffix()
}

// ── 检查 ─────────────────────────────────────────────────────────────────────

// dueLocked 报现在是否该做一次静默检查（墙钟比较：睡眠时 Go 定时器不走，醒来靠这里补）。
// ready 暂停定时检查（更新已就绪，再查无意义）；下载中不打断。调用方持锁。
func (c *updateSvc) dueLocked() bool {
	if c.fake != "" || !c.prefs.AutoCheck || c.checking || !c.enabledFn() {
		return false
	}
	if c.state == upStateReady || c.state == upStateDownloading {
		return false
	}
	next := nextCheckTime(c.lastCheckAt, c.lastCheckOk, c.prefs.IntervalHours, c.bootAt, c.nowFn())
	return !c.nowFn().Before(next)
}

// tickDue 是墙钟循环的一跳：到点就静默检查（起 goroutine，tickDue 自己立刻回）。
func (c *updateSvc) tickDue() {
	c.mu.Lock()
	if !c.dueLocked() {
		c.mu.Unlock()
		return
	}
	c.beginCheckLocked()
	st := c.snapshotLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
	go c.runCheck()
}

// runScheduler 是墙钟调度循环：每 10 分钟（和重排踢醒时）看一次墙钟，到点静默检查。
// 首查（启动 30 秒后）靠一个一次性定时器踢醒——ticker 的第一跳在 10 分钟后，等不到首查。
func (c *updateSvc) runScheduler() {
	timer := time.AfterFunc(updateFirstCheckDelay+5*time.Second, c.wakeScheduler)
	defer timer.Stop()
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-c.wake:
		}
		c.tickDue()
	}
}

// wakeScheduler 踢一下墙钟循环（改偏好后立刻按新值判；不阻塞）。
func (c *updateSvc) wakeScheduler() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// beginCheckLocked 认一次检查的开始：记尝试时间、置 checking（调用方持锁，随后 go runCheck）。
func (c *updateSvc) beginCheckLocked() {
	c.checking = true
	c.lastCheckAt = c.nowFn()
}

// requestCheck 发起一次用户主动的检查（托盘/设置/测试通道）。返回 "checking" 或 "ready"。
// ready 时不动（安装等重启，再查无意义）；正在检查时不动；!enabled 时不动只补推一次状态
// （原因由设置节解释），让等待结果的 UI 复位。
func (c *updateSvc) requestCheck() (string, UpdateStatus) {
	c.mu.Lock()
	if c.state == upStateReady {
		st := c.snapshotLocked()
		c.mu.Unlock()
		return "ready", st
	}
	if c.checking || !c.enabledFn() {
		st := c.snapshotLocked()
		c.mu.Unlock()
		if !c.enabledFn() {
			c.emitSt(st, "")
		}
		return "checking", st
	}
	c.beginCheckLocked()
	go c.runCheck()
	st := c.snapshotLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
	return "checking", st
}

// runCheck 是检查的后台 goroutine：查 feed（30 秒时限），finishCheck 收尾。
func (c *updateSvc) runCheck() {
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	up, err := c.checkFn(ctx)
	c.finishCheck(up, err)
}

// finishCheck 认检查的收尾：失败只记 lastCheckOk:false（不改 state，下一趟 1 小时后）；
// 成功没新版落 latest；有新版刷新可用更新并按偏好决定是否立即下载。
func (c *updateSvc) finishCheck(up *mygo.Update, err error) {
	c.mu.Lock()
	c.checking = false
	c.lastCheckOk = err == nil
	if err != nil {
		// 检查失败不改 state（available/error 保留），只记日志与 lastCheckOk:false
		log("update check FAILED: " + err.Error())
		st := c.snapshotLocked()
		c.saveLocked()
		c.mu.Unlock()
		c.emitSt(st, "")
		return
	}
	if up != nil {
		log("update check: 有新版本 v" + up.Version)
		// 出现不同版本号时跳过记录失效（正常通知）；同版本保持现状（error 保留供重试）
		if c.skippedVersion != "" && up.Version != c.skippedVersion {
			c.skippedVersion = ""
		}
		sameVersion := c.avail != nil && c.avail.Version == up.Version
		c.avail = up
		if !sameVersion {
			c.state = upStateAvailable
			c.errMsg = ""
			c.progress = 0
		}
		// 未被跳过 + 偏好自动下载 → 立即开始（真模式；假模式保持手动，验收要确定性）
		if c.fake == "" && c.state == upStateAvailable && up.Version != c.skippedVersion && c.prefs.AutoDownload {
			c.beginDownloadLocked()
			c.saveLocked()
			st := c.snapshotLocked()
			go c.runDownload(up)
			c.mu.Unlock()
			c.emitSt(st, "")
			return
		}
	} else if c.state != upStateAvailable && c.state != upStateError {
		c.state = upStateLatest // 最近完成的检查没有更新的版本（available/error 保留不动）
	}
	st := c.snapshotLocked()
	c.saveLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
}

// ── 下载与安装 ───────────────────────────────────────────────────────────────

// beginDownloadLocked 把状态切到下载中（调用方持锁，随后 go runDownload）。
func (c *updateSvc) beginDownloadLocked() {
	c.state = upStateDownloading
	c.errMsg = ""
	c.progress = 0
	c.lastProgressPush = time.Time{}
}

// requestDownload 开始下载（手动）。已在下载或已 ready 时不动并返回当前 state 字符串；
// 没有可用更新或 !enabled 返回 error。
func (c *updateSvc) requestDownload() (string, error) {
	c.mu.Lock()
	if c.state == upStateDownloading || c.state == upStateReady {
		st := c.state
		c.mu.Unlock()
		return st, nil
	}
	if !c.enabledFn() {
		c.mu.Unlock()
		return "", errors.New("此构建不支持自动更新（原因见设置的「更新」节）")
	}
	if c.avail == nil {
		c.mu.Unlock()
		return "", errors.New("没有可用更新（先检查）")
	}
	up := c.avail
	// 手动下载一个被跳过的版本 = 用户改主意要它了（设置节「仍然更新」走的就是这里）：把跳过记录
	// 清掉，否则状态一直带着 skipped:true，皮肤不亮圆点、不弹提示、托盘菜单也不出现「重启以完成更新」
	// （2026-12-29 主对话看屏时抓到）。
	if c.skippedVersion == up.Version {
		c.skippedVersion = ""
	}
	c.beginDownloadLocked()
	c.saveLocked() // 跳过记录若清了要落盘
	go c.runDownload(up)
	st := c.snapshotLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
	return upStateDownloading, nil
}

// runDownload 是下载/安装的后台 goroutine：成功落 ready（等用户重启，不自动 Relaunch）；
// 失败落 error（人话原因；可用更新保留供重试），不 fail()、不接管窗口。
func (c *updateSvc) runDownload(up *mygo.Update) {
	err := c.installFn(context.Background(), up, c.downloadProgress)
	c.mu.Lock()
	if err != nil {
		log("update install FAILED: " + err.Error())
		c.state = upStateError
		c.errMsg = downloadErrorText(err)
		c.progress = 0
	} else {
		log("update install: 完成 v" + up.Version + "，等用户重启")
		c.state = upStateReady
		c.progress = 1
		// 下次启动把旧服务换成新核心（D28）；假模式不写盘
		if c.fake == "" {
			if err := writeUpdateRestartMarkerAt(c.restartMarkerPath(), up.Version); err != nil {
				log("update restart marker: " + err.Error())
			} else {
				log("update restart marker: 已落，下次启动先停旧服务再换新核心")
			}
		}
	}
	st := c.snapshotLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
}

// downloadProgress 是 Install 的进度回调：写状态并按节流推事件（进度变化 ≥2% 或 ≥500ms）。
func (c *updateSvc) downloadProgress(downloaded, total int64) {
	if total <= 0 {
		return
	}
	p := float64(downloaded) / float64(total)
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	c.mu.Lock()
	now := c.nowFn()
	shouldPush := p >= 1 || p-c.progress >= 0.02 || now.Sub(c.lastProgressPush) >= 500*time.Millisecond
	c.progress = p
	if !shouldPush {
		c.mu.Unlock()
		return
	}
	c.lastProgressPush = now
	st := c.snapshotLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
}

// ── 跳过 / 偏好 / 重启 ───────────────────────────────────────────────────────

// skip 把当前可用更新标成已跳过（skipped:true），返回新状态；没有可用更新、下载中或已
// ready 时不动。
func (c *updateSvc) skip() UpdateStatus {
	c.mu.Lock()
	if c.avail == nil || c.state == upStateDownloading || c.state == upStateReady {
		st := c.snapshotLocked()
		c.mu.Unlock()
		return st
	}
	c.skippedVersion = c.avail.Version
	c.saveLocked()
	log("update: 用户跳过 v" + c.avail.Version)
	st := c.snapshotLocked()
	c.mu.Unlock()
	c.emitSt(st, "")
	return st
}

// setPrefs 校验并保存偏好，重排定时；刚把自动下载打开而当前有未跳过的可用更新时立即开始
// 下载。返回新的状态。
func (c *updateSvc) setPrefs(p UpdatePrefs) (UpdateStatus, error) {
	if err := validateUpdatePrefs(p); err != nil {
		return c.Status(), err
	}
	c.mu.Lock()
	startDownload := c.fake == "" && !c.prefs.AutoDownload && p.AutoDownload &&
		c.avail != nil && c.avail.Version != c.skippedVersion &&
		(c.state == upStateAvailable || c.state == upStateError)
	c.prefs = p
	var up *mygo.Update
	if startDownload {
		up = c.avail
		c.beginDownloadLocked()
	}
	c.saveLocked()
	c.wakeScheduler() // 改了间隔/autoCheck 立刻重排
	log(fmt.Sprintf("update prefs: autoCheck %v interval %dh autoDownload %v",
		p.AutoCheck, p.IntervalHours, p.AutoDownload))
	st := c.snapshotLocked()
	c.mu.Unlock()
	if up != nil {
		go c.runDownload(up)
	}
	c.emitSt(st, "")
	return st, nil
}

// relaunch 是重启进入新版本：只有 state 为 ready 才重启（Bind 服务对每个页面可调，
// 「退出」性质的方法必须以 ready 为门）。
func (c *updateSvc) relaunch() error {
	c.mu.Lock()
	st := c.snapshotLocked()
	c.mu.Unlock()
	if st.State != upStateReady {
		return errors.New("没有已就绪的更新（先下载）")
	}
	log("update: 用户要求重启进入 v" + st.Available)
	if c.relaunchFn != nil {
		c.relaunchFn()
	}
	return nil
}

// ── Shell 桥（壳 ↔ 页面契约；页面侧 window.mygo.call("Shell.方法名", …)）────────────────
// 这组方法对壳窗口里每个页面都可调：只有 UpdateRelaunch 带「退出」性质，以 ready 为门；
// 其余都是读状态或用户显式触发的更新动作。

// UpdateStatus 返回当前更新状态（无副作用）。
func (Shell) UpdateStatus() UpdateStatus { return updateSvcOrDefault().Status() }

// UpdateSetPrefs 校验并保存偏好（intervalHours 只认 4/24/168），重排定时；刚打开自动下载且
// 有未跳过的可用更新时立即下载。返回新的 UpdateStatus。
func (Shell) UpdateSetPrefs(prefs UpdatePrefs) (UpdateStatus, error) {
	return updateSvcOrDefault().setPrefs(prefs)
}

// UpdateCheck 发起一次用户主动的检查（结果经 phelow:update 事件送达）。返回 "checking"；
// state 已是 ready 时不动、返回 "ready"；正在检查或 !enabled 时不动、仍返回 "checking"。
func (Shell) UpdateCheck() string {
	s, _ := updateSvcOrDefault().requestCheck()
	return s
}

// UpdateDownload 开始下载。已在下载或已 ready 时不动并返回当前 state 字符串；没有可用更新
// 或 !enabled 返回 error。
func (Shell) UpdateDownload() (string, error) { return updateSvcOrDefault().requestDownload() }

// UpdateSkip 把当前可用更新标成已跳过，返回新 UpdateStatus。
func (Shell) UpdateSkip() UpdateStatus { return updateSvcOrDefault().skip() }

// UpdateRelaunch 重启进入新版本；只有 state 为 ready 才执行，否则返回 error。
func (Shell) UpdateRelaunch() error { return updateSvcOrDefault().relaunch() }

// ── 托盘 ─────────────────────────────────────────────────────────────────────

// buildUpdateMenuItem 认托盘菜单里的更新行（D22）：
//
//	available 且未跳过 → 「下载更新 vX」（点了开始下载）；downloading → 「正在下载更新… N%」
//	（Disabled）；ready → 「重启以完成更新 vX」；其它保持「没有可用更新」。
func buildUpdateMenuItem() *mygo.MenuItem {
	st := updateSvcOrDefault().Status()
	switch {
	case st.State == upStateReady:
		return &mygo.MenuItem{Label: "重启以完成更新 v" + st.Available,
			Click: func(*mygo.MenuItem, *mygo.Window) { go func() { _ = updateSvcOrDefault().relaunch() }() }}
	case st.State == upStateDownloading:
		return &mygo.MenuItem{Label: fmt.Sprintf("正在下载更新… %d%%", int(st.Progress*100+0.5)), Disabled: true}
	case st.State == upStateAvailable && !st.Skipped:
		return &mygo.MenuItem{Label: "下载更新 v" + st.Available,
			Click: func(*mygo.MenuItem, *mygo.Window) { go func() { _, _ = updateSvcOrDefault().requestDownload() }() }}
	}
	return &mygo.MenuItem{Label: "没有可用更新"}
}

// updateCheckFromTray 认托盘「检查更新…」：揭示窗口、推 {action:"open"}（皮肤把设置弹窗开到
// 「更新」节）、发起一次用户主动的检查。!enabled 也走这条路（设置节解释原因），不弹对话框。
func updateCheckFromTray() {
	revealWindow()
	core := updateSvcOrDefault()
	core.pushCurrent("open")
	core.requestCheck()
}

// ── 墙钟调度入口（main 的 WhenReady 第一件事）────────────────────────────────

// scheduleUpdateCheck 初始化更新状态机：读偏好、起墙钟调度（autoCheck 开 = 启动 30 秒后首查，
// 之后每次尝试后按档位/失败 1 小时排下一次；每 10 分钟看一次墙钟补睡眠）。!enabled（开发版、
// 安装位置不可写）与假模式不起调度，零行为。
func scheduleUpdateCheck() {
	updateCore = newUpdateService()
}

// appVersion 是运行中的版本号（mygo.config.ts 的 version；go run 无版本时 "dev"）。
func appVersion() string {
	v := mygo.App.Version()
	if v == "" {
		return "dev"
	}
	return v
}

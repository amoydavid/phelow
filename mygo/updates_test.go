// 更新状态机的单测（0.15.0 重写，D22）：不联网——check/install/enabled/relaunch 全部注入假实现，
// 时钟用可走的假 nowFn。覆盖：下一次检查时间的计算（成功按档位、失败 1 小时、睡眠补偿、改间隔
// 重排）、prefs 校验与落盘/坏文件回默认、跳过版本与失效、autoDownload 触发、ready 暂停定时检查、
// UpdateRelaunch 的 ready 门、假状态钩子的状态映射。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestMain 把壳日志改到临时目录：updateSvc 的单测会调 log()，默认它会写进用户真实的
// ~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log（2026-12-29 实测踩到——主对话核对时
// 发现真实日志里混进了单测的「用户要求重启进入 v0.15.0」之类假记录）。目录得先建出来：
// runWithDeadline 在没给 Cwd 时拿 logHome() 当子进程的工作目录（runtime.go），不存在就生不出来。
func TestMain(m *testing.M) {
	home := filepath.Join(os.TempDir(), fmt.Sprintf("phelow-mygo-test-%d", os.Getpid()))
	_ = os.MkdirAll(home, 0o755)
	setLogHome(home)
	os.Exit(m.Run())
}

// newTestUpdateSvc 造一个全注入的假状态机（不碰 mygo.Updater、不落盘、不推事件）。
func newTestUpdateSvc(t *testing.T) *updateSvc {
	t.Helper()
	c := &updateSvc{
		bootAt: time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC),
		wake:   make(chan struct{}, 1),
		fake:   "", // 走真模式的逻辑分支（但依赖全被注入）
		state:  upStateIdle,
	}
	// 落盘一律走临时目录——fake=="" 的路径会真的写 updates.json，别碰用户 HOME
	c.prefsPath = filepath.Join(t.TempDir(), "mygo", "updates.json")
	c.markerPath = filepath.Join(t.TempDir(), "mygo", "update-restart")
	c.nowFn = func() time.Time { return c.bootAt }
	c.enabledFn = func() bool { return true }
	c.checkFn = func(ctx context.Context) (*mygo.Update, error) { return nil, nil }
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		return nil
	}
	c.relaunchFn = func() {}
	c.pushFn = nil
	return c
}

// ── 下一次检查时间 ───────────────────────────────────────────────────────────

func TestNextCheckTimeAfterSuccessFollowsInterval(t *testing.T) {
	boot := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	last := boot.Add(time.Hour) // 09:00 成功
	now := last.Add(3 * time.Hour)
	for _, hours := range []int{4, 24, 168} {
		want := last.Add(time.Duration(hours) * time.Hour)
		if got := nextCheckTime(last, true, hours, boot, now); !got.Equal(want) {
			t.Fatalf("interval %dh: got %v want %v", hours, got, want)
		}
	}
}

func TestNextCheckTimeAfterFailureIsOneHour(t *testing.T) {
	boot := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	last := boot.Add(time.Hour)
	if got := nextCheckTime(last, false, 24, boot, last.Add(30*time.Minute)); !got.Equal(last.Add(time.Hour)) {
		t.Fatalf("failure retry: got %v want %v", got, last.Add(time.Hour))
	}
}

func TestNextCheckTimeFirstCheckIsBootPlus30s(t *testing.T) {
	boot := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	want := boot.Add(30 * time.Second)
	// 从未检查：首查 = 启动 30 秒后
	if got := nextCheckTime(time.Time{}, false, 24, boot, boot); !got.Equal(want) {
		t.Fatalf("first: got %v want %v", got, want)
	}
	// boot 已过去很久（首查时间已过）：现在就查（autoCheck 中途打开的场景）
	now := boot.Add(2 * time.Hour)
	if got := nextCheckTime(time.Time{}, false, 24, boot, now); !got.Equal(now) {
		t.Fatalf("late first: got %v want %v", got, now)
	}
}

// 睡眠补偿：持久化的成功检查是 25 小时前、档位 24h → 墙钟一比就该查（不等 Go 定时器）。
func TestDueAfterSleepCompensatesByWallClock(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	c.lastCheckAt = c.bootAt.Add(-25 * time.Hour)
	c.lastCheckOk = true
	now := c.bootAt
	c.nowFn = func() time.Time { return now }
	if !c.dueLocked() {
		t.Fatal("25h after a 24h-interval success should be due (sleep compensation)")
	}
	// 刚查完不久：不到点
	c.lastCheckAt = now.Add(-2 * time.Hour)
	if c.dueLocked() {
		t.Fatal("2h after a 24h-interval success should not be due")
	}
}

// 失败 1 小时重试；改间隔立刻重排（下一次从上次尝试 + 新档位算）。
func TestDueReschedulesOnIntervalChange(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	now := c.bootAt
	c.nowFn = func() time.Time { return now }
	// 2 小时前成功：24h 档不到点
	c.lastCheckAt, c.lastCheckOk = now.Add(-2*time.Hour), true
	if c.dueLocked() {
		t.Fatal("2h in should not be due at 24h")
	}
	// 改成 4h 档：仍不到点（上次 + 4h = 再过 2h）
	c.prefs.IntervalHours = 4
	if c.dueLocked() {
		t.Fatal("2h in should not be due at 4h either")
	}
	// 时间走到上次 + 4h：到点
	now = c.lastCheckAt.Add(4 * time.Hour)
	if !c.dueLocked() {
		t.Fatal("4h after the last attempt should be due at the 4h tier")
	}
}

func TestDueGatesOnAutoCheckAndStates(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	now := c.bootAt
	c.nowFn = func() time.Time { return now }
	// autoCheck 关：不自动查
	c.prefs.AutoCheck = false
	if c.dueLocked() {
		t.Fatal("autoCheck off must not be due")
	}
	c.prefs.AutoCheck = true
	// 正在检查：不再起第二趟
	c.checking = true
	if c.dueLocked() {
		t.Fatal("checking must gate due")
	}
	c.checking = false
	// ready / downloading：暂停定时检查
	for _, st := range []string{upStateReady, upStateDownloading} {
		c.state = st
		if c.dueLocked() {
			t.Fatalf("state %s must pause scheduled checks", st)
		}
	}
	c.state = upStateIdle
	// 从未检查过且 boot+30s 未到：不到点
	if c.dueLocked() {
		t.Fatal("before boot+30s the first check must not be due")
	}
	// 过了 boot+30s：到点
	now = c.bootAt.Add(31 * time.Second)
	if !c.dueLocked() {
		t.Fatal("after boot+30s the first check should be due")
	}
}

// tickDue 到点真的发起检查（主对话核对时补：原实现只置 checking 不起 goroutine，定时检查卡死）。
func TestTickDueLaunchesTheCheck(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	now := c.bootAt.Add(31 * time.Second)
	c.nowFn = func() time.Time { return now }
	ran := make(chan struct{}, 4)
	c.checkFn = func(ctx context.Context) (*mygo.Update, error) {
		ran <- struct{}{}
		return nil, nil
	}
	c.tickDue()
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("tickDue did not launch the check")
	}
	// 收尾：checking 落下、state 落 latest
	deadline := time.Now().Add(2 * time.Second)
	for {
		st := c.Status()
		if !st.Checking && st.State == upStateLatest {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after tickDue the check did not finish: state=%s checking=%v", st.State, st.Checking)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 上一趟没收尾时的第二次跳不另起检查（checking 是门）
	c2 := newTestUpdateSvc(t)
	c2.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	c2.nowFn = c.nowFn
	calls := make(chan struct{}, 4)
	block := make(chan struct{})
	c2.checkFn = func(ctx context.Context) (*mygo.Update, error) {
		calls <- struct{}{}
		<-block
		return nil, nil
	}
	c2.tickDue()
	<-calls
	c2.tickDue() // checking 已置真：不另起
	select {
	case <-calls:
		t.Fatal("a second tickDue while checking must not start another check")
	case <-time.After(50 * time.Millisecond):
	}
	close(block)
}

// ── 更新后重启服务的标记（D28，0.15.2）────────────────────────────────────────

// Install 成功落 ready 时落标记（下次启动把旧服务换成新核心）。
func TestInstallSuccessWritesRestartMarker(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: false}
	c.avail = &mygo.Update{Version: "0.15.2"}
	c.state = upStateAvailable
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		progress(1, 1)
		return nil
	}
	if _, err := c.requestDownload(); err != nil {
		t.Fatalf("requestDownload: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.Status().State != upStateReady {
		if time.Now().After(deadline) {
			t.Fatalf("did not reach ready: %s", c.Status().State)
		}
		time.Sleep(5 * time.Millisecond)
	}
	data, err := os.ReadFile(c.markerPath)
	if err != nil {
		t.Fatalf("marker not written: %v", err)
	}
	if strings.TrimSpace(string(data)) != "0.15.2" {
		t.Fatalf("marker content %q", string(data))
	}
}

// 假模式（PHELOW_UPDATE_FAKE）不写标记：验收用的假下载不能碰真盘。
func TestFakeDownloadDoesNotWriteRestartMarker(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.fake = "available"
	c.avail = &mygo.Update{Version: "0.15.2"}
	c.state = upStateAvailable
	if _, err := c.requestDownload(); err != nil {
		t.Fatalf("requestDownload: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.Status().State != upStateReady {
		if time.Now().After(deadline) {
			t.Fatalf("did not reach ready: %s", c.Status().State)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := os.Stat(c.markerPath); !os.IsNotExist(err) {
		t.Fatalf("fake mode wrote the marker: %v", err)
	}
}

// 标记读一次就删掉；空内容也算在（启动时照常去停旧服务，版本号只进日志）。
func TestUpdateRestartMarkerConsumedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mygo", "update-restart")
	if err := writeUpdateRestartMarkerAt(path, "0.15.2"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if v, ok := consumeUpdateRestartMarkerAt(path); !ok || v != "0.15.2" {
		t.Fatalf("first consume: %q %v", v, ok)
	}
	if v, ok := consumeUpdateRestartMarkerAt(path); ok || v != "" {
		t.Fatalf("second consume should be absent: %q %v", v, ok)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("marker still on disk: %v", err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if v, ok := consumeUpdateRestartMarkerAt(path); !ok || v != "" {
		t.Fatalf("empty marker: %q %v", v, ok)
	}
}

// ── 偏好校验与落盘 ───────────────────────────────────────────────────────────

func TestValidateUpdatePrefs(t *testing.T) {
	for _, h := range []int{4, 24, 168} {
		if err := validateUpdatePrefs(UpdatePrefs{IntervalHours: h}); err != nil {
			t.Fatalf("%dh should be valid: %v", h, err)
		}
	}
	for _, h := range []int{0, 1, 12, 48, -4} {
		if err := validateUpdatePrefs(UpdatePrefs{IntervalHours: h}); err == nil {
			t.Fatalf("%dh should be rejected", h)
		}
	}
}

func TestUpdatePrefsRoundtripAndBadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mygo", "updates.json")

	// 没有文件 = 默认（autoCheck/interval/autoDownload 全开）
	def := loadUpdatePrefsFrom(path)
	if def != (updatePrefsFile{AutoCheck: true, IntervalHours: 24, AutoDownload: true}) {
		t.Fatalf("missing file should give defaults, got %+v", def)
	}
	// 落盘再读：原样回来
	f := updatePrefsFile{AutoCheck: false, IntervalHours: 4, AutoDownload: false,
		SkippedVersion: "0.15.0", LastCheckAt: "2026-12-29T08:00:00Z", LastCheckOk: true}
	if err := saveUpdatePrefsTo(path, f); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := loadUpdatePrefsFrom(path); got != f {
		t.Fatalf("roundtrip: got %+v want %+v", got, f)
	}
	// 坏 JSON → 默认
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadUpdatePrefsFrom(path); got != defaultUpdatePrefsFile() {
		t.Fatalf("bad json should give defaults, got %+v", got)
	}
	// 间隔档位不认识 → 默认
	if err := os.WriteFile(path, []byte(`{"autoCheck":false,"intervalHours":12}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadUpdatePrefsFrom(path); got != defaultUpdatePrefsFile() {
		t.Fatalf("bad interval should give defaults, got %+v", got)
	}
}

// setPrefs 校验失败不动状态；成功落盘并返回新状态。
func TestSetPrefsValidatesAndSaves(t *testing.T) {
	dir := t.TempDir()
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	// 非法档位：报错、状态不动
	_, err := c.setPrefs(UpdatePrefs{AutoCheck: true, IntervalHours: 7, AutoDownload: true})
	if err == nil {
		t.Fatal("interval 7 must be rejected")
	}
	if c.prefs.IntervalHours != 24 {
		t.Fatalf("prefs must be untouched on error, got %+v", c.prefs)
	}
	// 合法档位：换上（落盘已在 helper 里指向临时目录）
	st, err := c.setPrefs(UpdatePrefs{AutoCheck: false, IntervalHours: 168, AutoDownload: false})
	if err != nil {
		t.Fatalf("setPrefs: %v", err)
	}
	if c.prefs.AutoCheck || c.prefs.IntervalHours != 168 || c.prefs.AutoDownload {
		t.Fatalf("prefs not applied: %+v", c.prefs)
	}
	if st.Prefs.IntervalHours != 168 {
		t.Fatalf("returned status prefs: %+v", st.Prefs)
	}
	_ = dir
}

// ── 检查结果与 autoDownload ──────────────────────────────────────────────────

func TestFinishCheckFoundUpdateTriggersAutoDownload(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	installed := make(chan *mygo.Update, 1)
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		installed <- up
		return nil
	}
	up := &mygo.Update{Version: "0.15.0", Notes: "n"}
	c.finishCheck(up, nil)
	if c.state != upStateDownloading {
		t.Fatalf("autoDownload on should start downloading, state %s", c.state)
	}
	got := <-installed
	if got.Version != "0.15.0" {
		t.Fatalf("install got %v", got)
	}
}

func TestFinishCheckNoUpdateFallsToLatest(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	c.beginCheckLocked() // 真实路径：先记尝试时间，再收尾
	c.finishCheck(nil, nil)
	if c.state != upStateLatest {
		t.Fatalf("no update should give latest, got %s", c.state)
	}
	st := c.Status()
	if st.LastCheckOk == nil || !*st.LastCheckOk || st.LastCheckAt == "" {
		t.Fatalf("check bookkeeping: %+v", st)
	}
}

// 检查失败不改 state（available/error 保留），只记 lastCheckOk:false。
func TestFinishCheckFailureKeepsState(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: false}
	c.beginCheckLocked()
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateAvailable
	c.finishCheck(nil, errors.New("boom"))
	if c.state != upStateAvailable {
		t.Fatalf("failed check must keep available, got %s", c.state)
	}
	if c.lastCheckOk {
		t.Fatal("lastCheckOk must be false after a failed attempt")
	}
	st := c.Status()
	if st.LastCheckOk == nil || *st.LastCheckOk {
		t.Fatalf("status lastCheckOk: %+v", st.LastCheckOk)
	}
	if st.Available != "0.15.0" {
		t.Fatalf("available must survive a failed check: %+v", st)
	}
}

// 跳过的版本不再自动下载；出现不同版本号时跳过记录失效、恢复通知。
func TestSkippedVersionBlocksAutoDownloadUntilNewVersion(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: true}
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateAvailable
	st := c.skip()
	if !st.Skipped || c.skippedVersion != "0.15.0" {
		t.Fatalf("skip: %+v skippedVersion %q", st, c.skippedVersion)
	}
	// 同版本再查到：仍 skipped，不自动下载
	c.finishCheck(&mygo.Update{Version: "0.15.0"}, nil)
	if c.state != upStateAvailable || !c.Status().Skipped {
		t.Fatalf("same version should stay available+skipped: %+v", c.Status())
	}
	// 新版本号：跳过失效，恢复自动下载
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		return nil
	}
	c.finishCheck(&mygo.Update{Version: "0.16.0"}, nil)
	if c.skippedVersion != "" || c.state != upStateDownloading {
		t.Fatalf("new version should clear skip and download: skip %q state %s", c.skippedVersion, c.state)
	}
}

// 「仍然更新」：手动下载被跳过的版本要清掉跳过记录——否则状态一直 skipped:true，皮肤不亮圆点、
// 不弹提示、托盘不出「重启以完成更新」（2026-12-29 主对话看屏时抓到）。
func TestRequestDownloadOfSkippedVersionClearsSkip(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateAvailable
	c.skip()
	block := make(chan struct{})
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		<-block
		return nil
	}
	s, err := c.requestDownload()
	if err != nil || s != upStateDownloading {
		t.Fatalf("requestDownload: %q %v", s, err)
	}
	st := c.Status()
	if st.Skipped || c.skippedVersion != "" {
		t.Fatalf("downloading a skipped version must clear the skip: %+v (skippedVersion %q)", st, c.skippedVersion)
	}
	close(block)
}

// 同版本再查到时 error 保留（供重试）；新版本号把 error 清成 available。
func TestFinishCheckErrorRetention(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: false}
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateError
	c.errMsg = "x"
	c.finishCheck(&mygo.Update{Version: "0.15.0"}, nil)
	if c.state != upStateError {
		t.Fatalf("same version must keep error state, got %s", c.state)
	}
	c.finishCheck(&mygo.Update{Version: "0.16.0"}, nil)
	if c.state != upStateAvailable || c.errMsg != "" {
		t.Fatalf("new version must reset to available, got %s / %q", c.state, c.errMsg)
	}
}

// ── 下载收尾 ─────────────────────────────────────────────────────────────────

func TestRunDownloadReadyAndError(t *testing.T) {
	c := newTestUpdateSvc(t)
	up := &mygo.Update{Version: "0.15.0"}
	c.avail = up
	// 成功 → ready + progress 1（不自动重启）
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		progress(1, 2)
		return nil
	}
	c.runDownload(up)
	if c.state != upStateReady || c.progress != 1 {
		t.Fatalf("success should be ready/1, got %s/%v", c.state, c.progress)
	}
	// 失败 → error + 人话原因，可用更新保留
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		return errors.New("connection reset")
	}
	c.runDownload(up)
	st := c.Status()
	if st.State != upStateError || st.Error == "" || st.Available != "0.15.0" {
		t.Fatalf("failure should give error with available kept: %+v", st)
	}
}

func TestDownloadErrorTextIsHuman(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "下载中断，请重试"},
		{errors.New("bad signature in archive"), "更新包校验没有通过（签名对不上），已放弃这次更新"},
		{errors.New("Get \"https://x\": connection refused"), "网络问题，下载没有完成，请重试"},
	}
	for _, tc := range cases {
		if got := downloadErrorText(tc.err); got != tc.want {
			t.Fatalf("%v: got %q want %q", tc.err, got, tc.want)
		}
	}
}

// 进度节流：变化 ≥2% 才推；终值 1 必推。
func TestDownloadProgressThrottles(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.state = upStateDownloading
	pushed := 0
	c.pushFn = func(st UpdateStatus, action string) { pushed++ }
	c.downloadProgress(1, 100) // 第一次：lastProgressPush 为零 → 推
	first := pushed
	if first != 1 {
		t.Fatalf("first callback should push, pushed %d", pushed)
	}
	c.downloadProgress(2, 100) // +1%：不推
	if pushed != first {
		t.Fatal("+1% must be throttled")
	}
	c.downloadProgress(5, 100) // +3%：推
	if pushed != first+1 {
		t.Fatal("+3% must push")
	}
	c.downloadProgress(6, 100) // +1%：不推
	if pushed != first+1 {
		t.Fatal("+1% must be throttled")
	}
	c.downloadProgress(100, 100) // 终值：必推
	if pushed != first+2 {
		t.Fatal("final 1.0 must push")
	}
}

// ── requestDownload / requestCheck 的门 ──────────────────────────────────────

func TestRequestDownloadGates(t *testing.T) {
	c := newTestUpdateSvc(t)
	// 没有可用更新 → error
	if _, err := c.requestDownload(); err == nil {
		t.Fatal("no available update must error")
	}
	// !enabled → error
	c.enabledFn = func() bool { return false }
	c.avail = &mygo.Update{Version: "0.15.0"}
	if _, err := c.requestDownload(); err == nil {
		t.Fatal("!enabled must error")
	}
	c.enabledFn = func() bool { return true }
	// 已 ready → 不动，返回 ready
	c.state = upStateReady
	c.progress = 1
	s, err := c.requestDownload()
	if err != nil || s != upStateReady || c.state != upStateReady {
		t.Fatalf("ready download should no-op, got %q %v state %s", s, err, c.state)
	}
	// downloading → 不动
	c.state = upStateDownloading
	s, err = c.requestDownload()
	if err != nil || s != upStateDownloading {
		t.Fatalf("downloading download should no-op, got %q %v", s, err)
	}
}

func TestRequestCheckReadyReturnsReady(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateReady
	checked := false
	c.checkFn = func(ctx context.Context) (*mygo.Update, error) { checked = true; return nil, nil }
	s, _ := c.requestCheck()
	if s != "ready" || checked {
		t.Fatalf("ready check must not run: %q checked=%v", s, checked)
	}
}

// 刚把自动下载打开而当前有未跳过的可用更新 → 立即开始下载（error 状态同样算「有可用更新」）。
func TestSetPrefsAutoDownloadStartsDownload(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: false}
	started := make(chan string, 1)
	c.installFn = func(ctx context.Context, up *mygo.Update, progress func(downloaded, total int64)) error {
		started <- up.Version
		return nil
	}
	// available 且未跳过：下载立刻开始
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateAvailable
	if _, err := c.setPrefs(UpdatePrefs{AutoCheck: true, IntervalHours: 4, AutoDownload: true}); err != nil {
		t.Fatalf("setPrefs: %v", err)
	}
	if v := <-started; v != "0.15.0" {
		t.Fatalf("download should start with 0.15.0, got %s", v)
	}
	// 已跳过的更新：不开
	c2 := newTestUpdateSvc(t)
	c2.prefs = UpdatePrefs{AutoCheck: true, IntervalHours: 24, AutoDownload: false}
	c2.avail = &mygo.Update{Version: "0.15.0"}
	c2.state = upStateAvailable
	c2.skippedVersion = "0.15.0"
	if _, err := c2.setPrefs(UpdatePrefs{AutoCheck: true, IntervalHours: 4, AutoDownload: true}); err != nil {
		t.Fatalf("setPrefs: %v", err)
	}
	if c2.state != upStateAvailable {
		t.Fatalf("skipped update must not auto-download, state %s", c2.state)
	}
}

// ── UpdateRelaunch 的 ready 门 ───────────────────────────────────────────────

func TestRelaunchGatesOnReady(t *testing.T) {
	c := newTestUpdateSvc(t)
	relaunched := false
	c.relaunchFn = func() { relaunched = true }
	// 非 ready：报错、不重启
	if err := c.relaunch(); err == nil || relaunched {
		t.Fatalf("relaunch without ready must refuse (err %v, relaunched %v)", err, relaunched)
	}
	// ready：重启
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateReady
	if err := c.relaunch(); err != nil || !relaunched {
		t.Fatalf("ready relaunch must run (err %v, relaunched %v)", err, relaunched)
	}
}

// ── skip 的边界 ──────────────────────────────────────────────────────────────

func TestSkipBoundaries(t *testing.T) {
	c := newTestUpdateSvc(t)
	// 没有可用更新：不动
	st := c.skip()
	if st.Skipped || c.skippedVersion != "" {
		t.Fatal("skip without available must no-op")
	}
	// 下载中/ready：不动
	c.avail = &mygo.Update{Version: "0.15.0"}
	c.state = upStateDownloading
	if st := c.skip(); st.Skipped {
		t.Fatal("skip while downloading must no-op")
	}
	c.state = upStateReady
	if st := c.skip(); st.Skipped {
		t.Fatal("skip while ready must no-op")
	}
	// available：跳过
	c.state = upStateAvailable
	if st := c.skip(); !st.Skipped || c.skippedVersion != "0.15.0" {
		t.Fatalf("skip on available: %+v %q", st, c.skippedVersion)
	}
}

// ── 状态快照的契约字段 ───────────────────────────────────────────────────────

func TestStatusSnapshotContract(t *testing.T) {
	c := newTestUpdateSvc(t)
	c.enabledFn = func() bool { return false } // 开发壳（go run）恒 false
	c.prefs = UpdatePrefs{AutoCheck: false, IntervalHours: 4, AutoDownload: false}
	c.avail = &mygo.Update{Version: "0.15.0", Notes: "notes", Date: fakeUpdateDate}
	c.state = upStateAvailable
	c.skippedVersion = "0.15.0"
	c.lastCheckAt = c.bootAt.Add(time.Hour)
	c.lastCheckOk = false
	st := c.Status()
	if st.Enabled || st.Reason != "dev" {
		t.Fatalf("dev build: enabled %v reason %q", st.Enabled, st.Reason)
	}
	if st.State != "available" || !st.Skipped || st.Available != "0.15.0" {
		t.Fatalf("available fields: %+v", st)
	}
	if st.Date != "2026-12-29T08:00:00Z" || st.Notes != "notes" {
		t.Fatalf("date/notes: %q %q", st.Date, st.Notes)
	}
	if st.LastCheckAt != "2026-12-29T09:00:00Z" || st.LastCheckOk == nil || *st.LastCheckOk {
		t.Fatalf("lastCheck fields: %q %+v", st.LastCheckAt, st.LastCheckOk)
	}
	if st.Progress != 0 || st.Error != "" {
		t.Fatalf("progress/error: %v %q", st.Progress, st.Error)
	}
	// JSON 字段名是契约（皮肤按它画）
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"enabled", "reason", "version", "state", "checking", "available",
		"skipped", "date", "notes", "progress", "error", "lastCheckAt", "lastCheckOk", "prefs"} {
		if _, ok := keys[k]; !ok {
			t.Fatalf("contract key %q missing in %s", k, b)
		}
	}
	var prefs struct {
		AutoCheck     bool `json:"autoCheck"`
		IntervalHours int  `json:"intervalHours"`
		AutoDownload  bool `json:"autoDownload"`
	}
	if err := json.Unmarshal(keys["prefs"], &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs.IntervalHours != 4 {
		t.Fatalf("prefs json: %s", keys["prefs"])
	}
}

// 从未检查：lastCheckOk 为 null、lastCheckAt 为空串、state idle。
func TestStatusIdleNeverChecked(t *testing.T) {
	c := newTestUpdateSvc(t)
	st := c.Status()
	if st.State != upStateIdle || st.LastCheckAt != "" || st.LastCheckOk != nil {
		t.Fatalf("idle: %+v", st)
	}
}

// ── 假状态钩子 ───────────────────────────────────────────────────────────────

func TestFakeStates(t *testing.T) {
	c := newTestUpdateSvc(t).initFake("available")
	st := c.Status()
	if st.Version != fakeRunningVersion || st.Available != fakeAvailableVersion || !st.Enabled {
		t.Fatalf("fake available: %+v", st)
	}
	if st.Notes == "" || !contains(st.Notes, "## [0.14.1]") {
		t.Fatalf("fake notes should carry the 0.14.1 section, got %.80q", st.Notes)
	}
	if st.Date != "2026-12-29T08:00:00Z" {
		t.Fatalf("fake date: %q", st.Date)
	}
	// 假检查：1 秒后 available 保持 available（假模式不自动下载）
	s, _ := c.requestCheck()
	if s != "checking" || !c.Status().Checking {
		t.Fatalf("fake check should set checking: %q %+v", s, c.Status())
	}
	time.Sleep(1200 * time.Millisecond)
	if st := c.Status(); st.State != upStateAvailable || st.Checking {
		t.Fatalf("fake check on available should land available, got %+v", st)
	}
	// 假 skip：内存（available 时跳；ready 时 no-op，所以放在下载前）
	if st := c.skip(); !st.Skipped {
		t.Fatalf("fake skip: %+v", st)
	}
	// 假下载：3 秒后 ready（跳过的更新也允许手动下载——用户改了主意）
	if s, err := c.requestDownload(); err != nil || s != upStateDownloading {
		t.Fatalf("fake download: %q %v", s, err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for c.Status().State != upStateReady && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if st := c.Status(); st.State != upStateReady || st.Progress != 1 {
		t.Fatalf("fake download should end ready/1, got %+v", st)
	}
}

func TestFakeDisabledReasons(t *testing.T) {
	for _, tc := range []struct{ fake, reason string }{{"dev", "dev"}, {"location", "location"}} {
		c := newTestUpdateSvc(t).initFake(tc.fake)
		st := c.Status()
		if st.Enabled || st.Reason != tc.reason || st.State != upStateIdle {
			t.Fatalf("fake %s: %+v", tc.fake, st)
		}
		// !enabled：下载报错
		if _, err := c.requestDownload(); err == nil {
			t.Fatalf("fake %s download must error", tc.fake)
		}
	}
}

func TestChangelogSection(t *testing.T) {
	md := "head\n\n## [0.14.1] - 2026-12-29\n\nbody a\n- item\n\n## [0.14.0] - 2026-12-28\n\nold\n"
	got := changelogSection(md, "0.14.1")
	want := "## [0.14.1] - 2026-12-29\n\nbody a\n- item"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if changelogSection(md, "9.9.9") != "" {
		t.Fatal("missing version must be empty")
	}
	// 最后一节到文件尾
	tail := changelogSection("## [1.0.0] - x\n\nonly\n", "1.0.0")
	if tail != "## [1.0.0] - x\n\nonly" {
		t.Fatalf("tail: %q", tail)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// 运行时的定位与 pi-roam 的启动契约（docs/plan.md §3.3、§3.4，附录 C；从 electron/runtime.js
// 移植而来；D3 后不再复制——壳直接从 payload 所在位置跑：打包是 .app 的
// Contents/Resources/runtime/，dev 是仓库 payload/）：
//   - payload 候选按序找第一个完整的（manifest + build.json + 解释器齐）；manifest 的 sha256
//     写进日志，标明这次跑的是哪个 build（D9 作废后仅此用途）。
//   - 运行位置检查（D3）：payload 所在位置不可写、或 .app 带 quarantine 属性 → 返回问题名，
//     壳页停在「拖进应用程序」失败态；dev（仓库 payload/）不做检查。
//   - 预热：node `--version` 一次（30 秒），须与 build.json 钉的版本一致。
//   - start/stop/status/login --link：cwd=家目录、登录 shell 环境、各带 deadline；子进程独立
//     进程组（Setpgid，pi-roam 自己 fork supervisor），壳退出服务不亡（D5）。
//
// 解释器一律用 payload 内的绝对路径——代码里没有裸 `node` 调用。
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	startDeadlineMs    = 120_000
	warmDeadlineMs     = 30_000
	stopDeadlineMs     = 30_000
	statusDeadlineMs   = 30_000
	linkDeadlineMs     = 30_000
	loginEnvDeadlineMs = 8_000
	portProbeTimeout   = 2_000 * time.Millisecond
	xattrTimeoutMs     = 3_000
	roamRel            = "pi-roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js"
	maxMergedBytes     = 8 * 1024 * 1024
	mergedKeepBytes    = 4 * 1024 * 1024
	drainGrace         = 1500 * time.Millisecond // 进程退出后等管道 EOF 的最长时间（数据通常早已在缓冲里，立刻读完）
)

// ── 目录 ──────────────────────────────────────────────────────────────────────

// appSupportDir 认 `$HOME/Library/Application Support/Phelow`（与 M1 脚本同一处）。
func appSupportDir(home string) string {
	return filepath.Join(home, "Library", "Application Support", "Phelow")
}

func logFile(home string) string {
	return filepath.Join(appSupportDir(home), "logs", "phelow-shell-mygo.log")
}

var (
	logMu      sync.Mutex
	homeForLog = os.Getenv("HOME")
)

// setLogHome 换日志的家（测试钩子用临时 HOME 时）。
func setLogHome(home string) {
	logMu.Lock()
	homeForLog = home
	logMu.Unlock()
}

// log 写壳自己的日志（「打开日志」开的就是它）。一行一条，多调用方并发 append。日志失败不碍事。
func log(message string) {
	logMu.Lock()
	defer logMu.Unlock()
	file := logFile(homeForLog)
	line := fmt.Sprintf("%s %s\n", time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		strings.ReplaceAll(message, "\n", " ⏎ "))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// piName 认这个壳启动哪个 Pi：`phelow`，`PI_NAME` 可覆盖（测试钩，与 phelow.sh 同名同义）。
func piName() string {
	if v := os.Getenv("PI_NAME"); v != "" {
		return v
	}
	return "phelow"
}

// ── payload 与运行位置（D3：不复制，就地跑）────────────────────────────────────

// payloadCandidates 认 payload 的来源，按序：PHELOW_PAYLOAD 覆盖（测试钩）→ bundle 的
// `Contents/Resources/runtime/`（打包）→ 仓库 payload/（dev 模式）。
func payloadCandidates(repoRoot, resourcesPath string) []string {
	var out []string
	if v := os.Getenv("PHELOW_PAYLOAD"); v != "" {
		out = append(out, v)
	}
	if resourcesPath != "" {
		out = append(out, filepath.Join(resourcesPath, "runtime"))
	}
	out = append(out, filepath.Join(repoRoot, "payload"))
	return out
}

// usablePayload 报 payload 候选是否可用：manifest、build.json、解释器三者齐。
func usablePayload(dir string) bool {
	if !isFile(filepath.Join(dir, "manifest.json")) || !isFile(filepath.Join(dir, "build.json")) {
		return false
	}
	return isExecutable(filepath.Join(dir, "node", "bin", "node"))
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// manifestSha256 认 manifest.json 的 sha256（十六进制小写）：写进壳日志标明这次跑的是哪个
// build（D9 作废后 manifest 校验值仅剩这一个用途）。
func manifestSha256(payload string) string {
	data, err := os.ReadFile(filepath.Join(payload, "manifest.json"))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// locationDeps 是 runtimeLocationProblem 的注入点，只给单测用；正常调用传 nil。
type locationDeps struct {
	// Access 模拟 fs.accessSync(W_OK)：出错即不可写。
	Access func(path string) error
	// Xattr 模拟 `xattr -p com.apple.quarantine`：属性不在时返回 ""。
	Xattr func(appBundle string) string
}

// runtimeLocationProblem 认运行位置检查（D3）：payload 直接从所在位置跑，位置不对就不该跑。
// 返回 ""（没问题）或问题名："readonly"（payload 所在位置不可写——只读卷 / 磁盘镜像）、
// "quarantine"（.app 带隔离属性，还没有从「应用程序」被放行过）。dev（仓库 payload/）不做检查。
func runtimeLocationProblem(payloadDir string, dev bool, appBundle string, deps *locationDeps) string {
	if dev {
		return ""
	}
	access := func(p string) error { return syscall.Access(p, 0x2) } // 0x2 = W_OK（darwin 的 syscall 不导出该常量）；fs.accessSync(W_OK) 同款：查可写性，不是存在
	xattr := defaultRunXattr
	if deps != nil {
		if deps.Access != nil {
			access = deps.Access
		}
		if deps.Xattr != nil {
			xattr = deps.Xattr
		}
	}
	if err := access(payloadDir); err != nil {
		return "readonly"
	}
	if appBundle != "" {
		if out := xattr(appBundle); strings.TrimSpace(out) != "" {
			// 形如 `0083;<时间>;<来源>;|com.apple.quarantine`：首段是 hex 旗标，`00` 开头不算数
			first := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), ";", 2)[0])
			if first != "00" {
				return "quarantine"
			}
		}
	}
	return ""
}

// defaultRunXattr 跑 `xattr -p com.apple.quarantine <.app>`：属性在就打印一行，不在则退出
// 非 0（按没有算，返回 ""）。
func defaultRunXattr(appBundle string) string {
	ctx, cancel := context.WithTimeout(context.Background(), xattrTimeoutMs*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/xattr", "-p", "com.apple.quarantine", appBundle)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return ""
	}
	return out.String()
}

func isExecutable(file string) bool {
	st, err := os.Stat(file)
	if err != nil {
		return false
	}
	return st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0
}

// ── 预热 ──────────────────────────────────────────────────────────────────────

// warmNode 跑 payload 的 node `--version` 一次（30 秒 deadline），须与 build.json 钉的版本一致
// （首次运行的 Gatekeeper 检查 + pi-roam 的最低版本闸一次过）。
func warmNode(copy string) error {
	node := filepath.Join(copy, "node", "bin", "node")
	pinned, err := pinnedNodeVersion(copy)
	if err != nil {
		return err
	}
	out := runWithDeadline(node, []string{"--version"}, runOptions{}, warmDeadlineMs)
	if out.TimedOut {
		return fmt.Errorf("预热超时：%s --version 30 秒没答话", node)
	}
	if !out.Success {
		tail := ""
		if l, ok := lastLine(out.Merged); ok {
			tail = l
		}
		log("warm: " + out.Diagnose())
		return fmt.Errorf("预热失败：node --version 退出 %s；%s", codeString(out.Code), tail)
	}
	reported := strings.TrimSpace(out.Merged)
	if reported != pinned {
		log("warm: " + out.Diagnose())
		return fmt.Errorf("解释器报 %s，build.json 钉的是 %s", reported, pinned)
	}
	log(fmt.Sprintf("warmed: %s reports %s (%d ms)", node, reported, out.Dur.Milliseconds()))
	return nil
}

// errText 是 error 的原文，nil 为空串。
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// pinnedNodeVersion 读 build.json 的 `node` 版本（`v26.15.1`）。
func pinnedNodeVersion(copy string) (string, error) {
	data, err := os.ReadFile(filepath.Join(copy, "build.json"))
	if err != nil {
		return "", fmt.Errorf("读不了 build.json：%w", err)
	}
	var value struct {
		Node string `json:"node"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return "", fmt.Errorf("build.json 不是 JSON：%w", err)
	}
	if value.Node == "" {
		return "", fmt.Errorf("build.json 里没有 node 版本")
	}
	return value.Node, nil
}

func codeString(code *int) string {
	if code == nil {
		return "?"
	}
	return strconv.Itoa(*code)
}

// ── 登录 shell 环境 ───────────────────────────────────────────────────────────

// loginEnv 认登录 shell 环境，读一次（附录 C 的 LoginEnvironment 同款）：`$SHELL -lc` 在两个
// 标记间打 `/usr/bin/env`，8 秒 deadline；SHELL 没设或不可执行退 /bin/zsh；解析跳过
// SHLVL/PWD/OLDPWD/_；没有 PATH 时退本环境并前置常规工具目录（phelow.sh 同款，env -i 下实测
// 可用）。HOME 总是覆盖。
func loginEnv(home string) map[string]string {
	const begin = "__PHELOW_ENV_BEGIN__"
	const end = "__PHELOW_ENV_END__"
	shell := os.Getenv("SHELL")
	if shell == "" || !isExecutable(shell) {
		shell = "/bin/zsh"
	}
	script := fmt.Sprintf("printf \"%s\\n\"; /usr/bin/env; printf \"%s\\n\"", begin, end)
	out := runWithDeadline(shell, []string{"-lc", script}, runOptions{}, loginEnvDeadlineMs)

	env := map[string]string{}
	hasPath := false
	if out.Success && !out.TimedOut {
		inBlock := false
		for _, raw := range strings.Split(out.Merged, "\n") {
			line := strings.TrimSuffix(raw, "\r")
			if line == end {
				inBlock = false
				continue
			}
			if line == begin {
				inBlock = true
				continue
			}
			if !inBlock {
				continue
			}
			eq := strings.Index(line, "=")
			if eq <= 0 {
				continue
			}
			key := line[:eq]
			if !envNameOk(key) || key == "SHLVL" || key == "PWD" || key == "OLDPWD" || key == "_" {
				continue
			}
			if key == "PATH" {
				hasPath = true
			}
			env[key] = line[eq+1:]
		}
	} else {
		log(fmt.Sprintf("login env: the login shell did not answer in 8 s (exit %s, timed out %v); falling back",
			codeString(out.Code), out.TimedOut))
	}
	if !hasPath {
		log("login env: no usable PATH from the login shell; the shell's own environment with the usual tool folders first")
		for key, value := range environMap(os.Environ()) {
			if envNameOk(key) && key != "SHLVL" && key != "PWD" && key != "OLDPWD" && key != "_" && key != "PATH" {
				env[key] = value
			}
		}
		toolDirs := "/opt/homebrew/bin:/usr/local/bin:" + home + "/.local/bin"
		base := toolDirs + ":/usr/bin:/bin:/usr/sbin:/sbin"
		if p := os.Getenv("PATH"); p != "" {
			base += ":" + p
		}
		env["PATH"] = base
	}
	delete(env, "HOME")
	env["HOME"] = home
	return env
}

func envNameOk(key string) bool {
	if key == "" {
		return false
	}
	c := key[0]
	if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_') {
		return false
	}
	for i := 1; i < len(key); i++ {
		c := key[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// ── 带 deadline 的进程运行 ────────────────────────────────────────────────────

// runOut 是一条命令的结果（electron 版 runWithDeadline 的 resolve 值同构）。
type runOut struct {
	Success  bool
	Code     *int
	TimedOut bool
	Merged   string
	Dur      time.Duration // 从 Start 到收场（诊断用：分辨「慢」和「丢输出」）
	State    string        // ProcessState 的原文（exit status 0 / signal: killed …）；Wait 没拿到状态时为空
	WaitErr  string        // cmd.Wait 的错误原文（一般为空）
}

type runOptions struct {
	Cwd string
	Env map[string]string
}

// Diagnose 是这次运行的诊断一行（「慢」还是「丢输出」要分得开）。
func (o runOut) Diagnose() string {
	state := o.State
	if state == "" {
		state = "(no process state)"
	}
	return fmt.Sprintf("code=%s timed_out=%v state=%s dur=%d ms merged_bytes=%d merged=%q wait_err=%q",
		codeString(o.Code), o.TimedOut, state, o.Dur.Milliseconds(), len(o.Merged), o.Merged, o.WaitErr)
}

// runWithDeadline 跑一条命令：stdout、stderr 收进一个合并字符串，超时 kill 本进程
// （phelow.sh 的 run_deadline 同款语义——只杀命令本身，不动它 fork 的 supervisor）。
// 子进程独立进程组（Setpgid）：壳退出服务不亡（D5）。
//
// 管道自己建，不用 cmd.StdoutPipe：os/exec 的 StdoutPipe 会在 Wait 里被关掉，它的文档写明「必须读完
// 再 Wait」。原实现是边读边 Wait，进程一退 Wait 就关读端，读协程若还没被调度到，管道里的输出就丢了
// （2026-12-27 实测：系统一慢，预热 `node --version` 间歇拿到「退出 0、输出为空」；start 的最后一行、
// status 的输出同样会丢）。自己建的管道 Wait 不认识、不会关：进程退了也照常读到 EOF 为止。
//
// 时序：进程退出（或到 deadline 被 kill）后，再给管道至多 drainGrace 等 EOF——正常情况下数据早已在
// 管道缓冲里，立刻读完；只有继承了写口的子孙进程还在时才会等满，这时带着已读到的输出返回。
func runWithDeadline(command string, args []string, opts runOptions, deadlineMs int) runOut {
	t0 := time.Now()
	cwd := opts.Cwd
	if cwd == "" {
		cwd = logHome()
	}
	cmd := exec.Command(command, args...)
	cmd.Dir = cwd
	if opts.Env != nil {
		cmd.Env = envSlice(opts.Env)
	} else {
		cmd.Env = os.Environ()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r, w, err := os.Pipe()
	if err != nil {
		return runOut{Merged: "pipe 失败：" + err.Error(), Dur: time.Since(t0)}
	}
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return runOut{Merged: "spawn 失败：" + err.Error(), Dur: time.Since(t0)}
	}
	w.Close() // 父进程这一端的写口：之后读端的 EOF 只取决于子进程（和继承了写口的子孙）何时全关

	var mu sync.Mutex
	merged := ""
	appendOut := func(chunk []byte) {
		mu.Lock()
		merged += string(chunk)
		// 防失控输出吃内存
		if len(merged) > maxMergedBytes {
			merged = merged[len(merged)-mergedKeepBytes:]
		}
		mu.Unlock()
	}
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 64*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				appendOut(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait() // 只等进程本身；不碰我们的管道
		close(exited)
	}()
	timedOut := false
	select {
	case <-exited:
	case <-time.After(time.Duration(deadlineMs) * time.Millisecond):
		timedOut = true
		_ = cmd.Process.Kill() // 只杀命令本身；supervisor 在另一个进程组
		<-exited
	}
	select {
	case <-readerDone:
	case <-time.After(drainGrace):
	}
	_ = r.Close() // 读协程若还阻塞在 Read，会因此出错返回
	mu.Lock()
	text := merged
	mu.Unlock()
	code := 0
	state := ""
	if ps := cmd.ProcessState; ps != nil {
		code = ps.ExitCode()
		state = ps.String()
	}
	if timedOut {
		return runOut{Success: false, Code: nil, TimedOut: true, Merged: text, Dur: time.Since(t0), State: state, WaitErr: errText(waitErr)}
	}
	return runOut{Success: code == 0, Code: &code, TimedOut: false, Merged: text, Dur: time.Since(t0), State: state, WaitErr: errText(waitErr)}
}

// ── pi-roam 命令（start / stop / status / login --link）───────────────────────

// roamPaths 认 payload 里解释器与核心的绝对路径，并核实它们在。
func roamPaths(copy string) (node, roam string, err error) {
	node = filepath.Join(copy, "node", "bin", "node")
	roam = filepath.Join(copy, roamRel)
	if !isExecutable(node) {
		return "", "", fmt.Errorf("运行时里没有可执行的解释器：%s", node)
	}
	if !isFile(roam) {
		return "", "", fmt.Errorf("运行时里没有核心：%s", roam)
	}
	return node, roam, nil
}

func roamCommand(node, roam, pi, command string, extraArgs []string) (string, []string) {
	args := []string{roam, "--pi", pi, command}
	args = append(args, extraArgs...)
	return node, args
}

func startPi(node, roam, pi string, env map[string]string) runOut {
	command, args := roamCommand(node, roam, pi, "start", nil)
	return runWithDeadline(command, args, runOptions{Env: env}, startDeadlineMs)
}

func stopPi(node, roam, pi string, env map[string]string) runOut {
	command, args := roamCommand(node, roam, pi, "stop", nil)
	return runWithDeadline(command, args, runOptions{Env: env}, stopDeadlineMs)
}

func statusPi(node, roam, pi string, env map[string]string, deadlineMs int) runOut {
	command, args := roamCommand(node, roam, pi, "status", nil)
	return runWithDeadline(command, args, runOptions{Env: env}, deadlineMs)
}

func linkPi(node, roam, pi string, env map[string]string) runOut {
	command, args := roamCommand(node, roam, pi, "login", []string{"--link"})
	return runWithDeadline(command, args, runOptions{Env: env}, linkDeadlineMs)
}

// portOpen 报端口此刻是否有人应答（探测的快路；连接被拒 = 没有应答）。
func portOpen(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), portProbeTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// ── 小工具 ────────────────────────────────────────────────────────────────────

// logHome 是日志的家（runWithDeadline 的默认 cwd；electron 版用它指的 HOME）。
func logHome() string {
	logMu.Lock()
	defer logMu.Unlock()
	if homeForLog != "" {
		return homeForLog
	}
	return "/tmp"
}

func environMap(environ []string) map[string]string {
	out := map[string]string{}
	for _, kv := range environ {
		if eq := strings.Index(kv, "="); eq > 0 {
			out[kv[:eq]] = kv[eq+1:]
		}
	}
	return out
}

func envSlice(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

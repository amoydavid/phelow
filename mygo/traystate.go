// 托盘状态的纯逻辑（docs/plan.md §6 M2.5，D13）：与托盘实现解耦，go test 直接收。
//   - tooltip 文案三态：运行中 / 已停止 / 探测中（含探测失败但还没连续 3 次）。端口是内部细节，
//     不给用户看。
//   - 一次探测结果 → 下一个状态：running/stopped 是确定答案，立刻采用；unknown（命令超时/
//     失败）不改状态，只记连续失败数，连续 3 次才判「已停止」（D13）。
package main

const probeFailLimit = 3

// serviceStateKind 是服务状态的三态（Electron 版 kind 同名）。
type serviceStateKind string

const (
	stateRunning serviceStateKind = "running"
	stateStopped serviceStateKind = "stopped"
	stateProbing serviceStateKind = "probing"
)

// serviceState 是托盘眼里的服务状态（Electron 版 serviceState 的同构体）。
type serviceState struct {
	Kind       serviceStateKind
	Port       int
	HasPort    bool
	FailStreak int
}

// probeResult 是一跳探测的结果：running（带端口）/ stopped / unknown（命令超时或失败）。
type probeResult struct {
	Kind    serviceStateKind
	Port    int
	HasPort bool
}

// trayTooltip 认托盘 tooltip：state = running|stopped|probing。nil（没有过确定态）落「探测中」。
func trayTooltip(state *serviceState) string {
	var kind serviceStateKind
	if state != nil {
		kind = state.Kind
	}
	switch kind {
	case stateRunning:
		return "Phelow · 运行中"
	case stateStopped:
		return "Phelow · 已停止"
	default:
		return "Phelow · 状态探测中…"
	}
}

// nextServiceState 算一次探测结果 → 下一个状态。unknown 不改 kind，只把 failStreak 加一；
// 到上限（默认 3）判「已停止」。prev 可为 nil（第一跳）。
func nextServiceState(prev *serviceState, result probeResult, failLimit int) serviceState {
	switch result.Kind {
	case stateRunning:
		return serviceState{Kind: stateRunning, Port: result.Port, HasPort: result.HasPort, FailStreak: 0}
	case stateStopped:
		return serviceState{Kind: stateStopped, Port: 0, HasPort: false, FailStreak: 0}
	}
	failStreak := 0
	if prev != nil {
		failStreak = prev.FailStreak
	}
	failStreak++
	if failStreak >= failLimit {
		return serviceState{Kind: stateStopped, Port: 0, HasPort: false, FailStreak: failStreak}
	}
	// 没到上限：保持上一个确定态；从未有过确定态就停在「探测中」
	if prev != nil && (prev.Kind == stateRunning || prev.Kind == stateStopped) {
		return serviceState{Kind: prev.Kind, Port: prev.Port, HasPort: prev.HasPort, FailStreak: failStreak}
	}
	return serviceState{Kind: stateProbing, Port: 0, HasPort: false, FailStreak: failStreak}
}

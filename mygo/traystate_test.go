// electron/test/tray-state.test.js 的 6 个用例原样搬成 Go 表驱动测试（M2.5 托盘状态纯逻辑，
// D13：tooltip 三态文案 + 探测结果→状态的转移，连续失败 3 次判停）。
package main

import "testing"

func TestTooltipRunningNamesThePort(t *testing.T) {
	// 端口不给用户看
	if got := trayTooltip(&serviceState{Kind: stateRunning, Port: 63217, HasPort: true}); got != "Phelow · 运行中" {
		t.Fatalf("63217: got %q", got)
	}
	if got := trayTooltip(&serviceState{Kind: stateRunning, Port: 53422, HasPort: true}); got != "Phelow · 运行中" {
		t.Fatalf("53422: got %q", got)
	}
}

func TestTooltipStoppedAndProbing(t *testing.T) {
	if got := trayTooltip(&serviceState{Kind: stateStopped}); got != "Phelow · 已停止" {
		t.Fatalf("stopped: got %q", got)
	}
	// 探测失败但没到 3 次：不是确定态，tooltip 保持「探测中」
	if got := trayTooltip(&serviceState{Kind: stateProbing}); got != "Phelow · 状态探测中…" {
		t.Fatalf("probing: got %q", got)
	}
	if got := trayTooltip(nil); got != "Phelow · 状态探测中…" {
		t.Fatalf("nil: got %q", got)
	}
	if got := trayTooltip(&serviceState{}); got != "Phelow · 状态探测中…" {
		t.Fatalf("empty: got %q", got)
	}
}

func TestProbeRunningAndStoppedAreDefinitive(t *testing.T) {
	fromProbing := &serviceState{Kind: stateProbing, FailStreak: 2}
	got := nextServiceState(fromProbing, probeResult{Kind: stateRunning, Port: 63217, HasPort: true}, probeFailLimit)
	if got.Kind != stateRunning || got.Port != 63217 || !got.HasPort || got.FailStreak != 0 {
		t.Fatalf("running: got %+v", got)
	}
	got = nextServiceState(fromProbing, probeResult{Kind: stateStopped}, probeFailLimit)
	if got.Kind != stateStopped || got.HasPort || got.FailStreak != 0 {
		t.Fatalf("stopped: got %+v", got)
	}
}

func TestProbeUnknownKeepsTheStateUntilThreeFailures(t *testing.T) {
	// 从「运行中」开始：unknown 一两跳不改状态（D13：超时/失败不动）
	state := &serviceState{Kind: stateRunning, Port: 63217, HasPort: true}
	got := nextServiceState(state, probeResult{Kind: "unknown"}, probeFailLimit)
	if got.Kind != stateRunning || got.Port != 63217 || !got.HasPort || got.FailStreak != 1 {
		t.Fatalf("1st unknown: got %+v", got)
	}
	state = &got
	got = nextServiceState(state, probeResult{Kind: "unknown"}, probeFailLimit)
	if got.Kind != stateRunning || got.FailStreak != 2 {
		t.Fatalf("2nd unknown: got %+v", got)
	}
	// 第三跳：判「已停止」
	state = &got
	got = nextServiceState(state, probeResult{Kind: "unknown"}, probeFailLimit)
	if got.Kind != stateStopped || got.FailStreak != probeFailLimit {
		t.Fatalf("3rd unknown: got %+v", got)
	}
}

func TestProbeUnknownFromAFreshStartStaysProbingThenStops(t *testing.T) {
	var state *serviceState = &serviceState{Kind: stateProbing}
	got := nextServiceState(state, probeResult{Kind: "unknown"}, probeFailLimit)
	if got.Kind != stateProbing || got.FailStreak != 1 {
		t.Fatalf("1st unknown: got %+v", got)
	}
	state = &got
	got = nextServiceState(state, probeResult{Kind: "unknown"}, probeFailLimit)
	if got.Kind != stateProbing || got.FailStreak != 2 {
		t.Fatalf("2nd unknown: got %+v", got)
	}
	state = &got
	got = nextServiceState(state, probeResult{Kind: "unknown"}, probeFailLimit)
	if got.Kind != stateStopped || got.FailStreak != 3 {
		t.Fatalf("3rd unknown: got %+v", got)
	}
}

func TestASuccessfulProbeResetsTheFailureStreak(t *testing.T) {
	state := &serviceState{Kind: stateRunning, Port: 63217, HasPort: true, FailStreak: 2}
	got := nextServiceState(state, probeResult{Kind: stateRunning, Port: 63217, HasPort: true}, probeFailLimit)
	if got.FailStreak != 0 {
		t.Fatalf("got %+v, want failStreak 0", got)
	}
}

// runWithDeadline 的契约测试（2026-12-27 修「边读边 Wait 丢输出」时加）：快退出的子进程输出要完整、
// 退出码要对、超时要 kill、继承了写口的子孙进程不能把返回拖到 deadline。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunWithDeadlineKeepsTheOutputOfAFastExitingChild(t *testing.T) {
	// `echo` 写完立刻退——正是原来「Wait 关读端早于读协程调度」会丢输出的形态；连跑 200 次
	for i := 0; i < 200; i++ {
		out := runWithDeadline("/bin/echo", []string{"v26.15.1"}, runOptions{}, 30_000)
		if !out.Success || strings.TrimSpace(out.Merged) != "v26.15.1" {
			t.Fatalf("#%d: got %s", i, out.Diagnose())
		}
	}
}

func TestRunWithDeadlineReportsExitCodeAndMergesStderr(t *testing.T) {
	script := filepath.Join(t.TempDir(), "both.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho out\necho err >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := runWithDeadline("/bin/sh", []string{script}, runOptions{}, 30_000)
	if out.Success || out.Code == nil || *out.Code != 3 {
		t.Fatalf("want exit 3 and Success false, got %s", out.Diagnose())
	}
	for _, want := range []string{"out", "err"} {
		if !strings.Contains(out.Merged, want) {
			t.Fatalf("merged output lacks %q: %s", want, out.Diagnose())
		}
	}
	if out.TimedOut || out.State == "" {
		t.Fatalf("not timed out and a process state expected: %s", out.Diagnose())
	}
}

func TestRunWithDeadlineKillsAtTheDeadline(t *testing.T) {
	t0 := time.Now()
	out := runWithDeadline("/bin/sleep", []string{"5"}, runOptions{}, 300)
	if !out.TimedOut || out.Success {
		t.Fatalf("want a timeout, got %s", out.Diagnose())
	}
	if elapsed := time.Since(t0); elapsed > 3*time.Second {
		t.Fatalf("a timed-out sleep must return soon after the deadline, took %v", elapsed)
	}
}

func TestRunWithDeadlineDoesNotWaitForAGrandchildHoldingThePipe(t *testing.T) {
	// `echo hi` 之后把写口留给一个后台子孙（sleep 5），父进程立刻退：返回不能等到 5 秒
	script := filepath.Join(t.TempDir(), "hold.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho hi\nsleep 5 &\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	out := runWithDeadline("/bin/sh", []string{script}, runOptions{}, 30_000)
	elapsed := time.Since(t0)
	if !out.Success || out.TimedOut || strings.TrimSpace(out.Merged) != "hi" {
		t.Fatalf("got %s", out.Diagnose())
	}
	if elapsed >= 4*time.Second {
		t.Fatalf("waited %v for a grandchild that holds the pipe; want about drainGrace", elapsed)
	}
	// 后台的 sleep 被留在了自己的进程组里，测试收尾把它清掉，别让它挂 5 秒
}

func TestRunWithDeadlineSpawnFailureIsAnErrorNotAPanic(t *testing.T) {
	out := runWithDeadline("/nonexistent/command", nil, runOptions{}, 1000)
	if out.Success || !strings.Contains(out.Merged, "spawn 失败") {
		t.Fatalf("got %s", out.Diagnose())
	}
}

// electron/test/runtime-location.test.js 的 5 个用例原样搬成 Go 表驱动测试（M2.5 运行位置检查
// 的判定函数单测：只读卷 / quarantine / 正常三态，deps 注入 mock）。
package main

import (
	"errors"
	"testing"
)

var wOKThrows = func(string) error { return errors.New("EACCES: permission denied") }
var wOKOk = func(string) error { return nil }

// xattr -p com.apple.quarantine 的真实输出形态（2026-12 的 macOS 打印：`旗标;时间;来源 app;|com.apple.quarantine`）
const xattrHit = "0083;6813abcd;Google Chrome;|com.apple.quarantine\n"

func TestReadonlyPayloadLocationReportsReadonly(t *testing.T) {
	problem := runtimeLocationProblem("/Volumes/PhelowRO/payload", false, "", &locationDeps{
		Access: wOKThrows,
		Xattr:  func(string) string { return "" },
	})
	if problem != "readonly" {
		t.Fatalf("got %q, want readonly", problem)
	}
}

func TestQuarantinedAppBundleReportsQuarantine(t *testing.T) {
	cases := []struct {
		name      string
		xattr     string
		appBundle string
		want      string
	}{
		// 位置可写、xattr 有输出且首段不是 00 → quarantine
		{"hit", xattrHit, "/Applications/Phelow.app", "quarantine"},
		// 首段恰为 00 的旗标不算数
		{"flag 00", "00;6813abcd;some;|com.apple.quarantine", "/Applications/Phelow.app", ""},
		// xattr 没有属性（退出非 0 → ""）或有属性但输出空白 → 不算
		{"no attr", "", "/Applications/Phelow.app", ""},
		{"blank", "   \n", "/Applications/Phelow.app", ""},
		// 没有 .app 路径（unpackaged）就不查 quarantine
		{"no bundle", xattrHit, "", ""},
	}
	for _, c := range cases {
		problem := runtimeLocationProblem("/Applications/Phelow.app-ish/payload", false, c.appBundle, &locationDeps{
			Access: wOKOk,
			Xattr:  func(string) string { return c.xattr },
		})
		if problem != c.want {
			t.Fatalf("%s: got %q, want %q", c.name, problem, c.want)
		}
	}
}

func TestNormalLocationReportsNoProblem(t *testing.T) {
	problem := runtimeLocationProblem("/Applications/Phelow.app/payload", false, "/Applications/Phelow.app", &locationDeps{
		Access: wOKOk,
		Xattr:  func(string) string { return "" },
	})
	if problem != "" {
		t.Fatalf("got %q, want none", problem)
	}
}

func TestDevModeSkipsBothChecks(t *testing.T) {
	// dev（仓库 payload/）即使位置不可读也放行——两个检查都不触发
	problem := runtimeLocationProblem("/repo/payload", true, "/Applications/Phelow.app", &locationDeps{
		Access: wOKThrows,
		Xattr:  func(string) string { return xattrHit },
	})
	if problem != "" {
		t.Fatalf("got %q, want none", problem)
	}
}

func TestReadonlyWinsWhenBothProblemsPresent(t *testing.T) {
	problem := runtimeLocationProblem("/Volumes/PhelowRO/payload", false, "/Applications/Phelow.app", &locationDeps{
		Access: wOKThrows,
		Xattr:  func(string) string { return xattrHit },
	})
	if problem != "readonly" {
		t.Fatalf("got %q, want readonly", problem)
	}
}

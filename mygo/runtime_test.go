// 运行位置检查（M2.5 / D3，D29 修订）的判定函数单测：只读卷 / translocation 路径 / 正常三态，
// deps 注入 mock；另有一条对真实文件系统的用例——带着 quarantine 属性的 app 不再算问题（D29）。
package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var wOKThrows = func(string) error { return errors.New("EACCES: permission denied") }
var wOKOk = func(string) error { return nil }

// 系统 quarantine translocation 的真实路径形态：/private/var/folders/<xx>/<yyyyyyyyy>/AppTranslocation/<UUID>/d/<App>.app/…
const translocatedExe = "/private/var/folders/ab/cdefghijklmnop/AppTranslocation/00000000-1111-2222-3333-444444444444/d/Phelow.app/Contents/MacOS/phelow"
const normalExe = "/Applications/Phelow.app/Contents/MacOS/phelow"

func TestReadonlyPayloadLocationReportsReadonly(t *testing.T) {
	problem := runtimeLocationProblem("/Volumes/PhelowRO/payload", false, normalExe, &locationDeps{Access: wOKThrows})
	if problem != "readonly" {
		t.Fatalf("got %q, want readonly", problem)
	}
}

func TestTranslocatedPathReportsReadonly(t *testing.T) {
	// 位置可写（mock 放行）但可执行文件落在 translocation 路径下 → readonly
	problem := runtimeLocationProblem("/Applications/Phelow.app/Resources/runtime", false, translocatedExe, &locationDeps{Access: wOKOk})
	if problem != "readonly" {
		t.Fatalf("exe translocated: got %q, want readonly", problem)
	}
	// 可执行文件看着正常、但 payload 本身在 translocation 路径下（PathResources 报的是它）→ readonly
	problem = runtimeLocationProblem("/private/var/folders/ab/cdefghijklmnop/AppTranslocation/00000000-1111-2222-3333-444444444444/d/Phelow.app/Contents/Resources/runtime", false, normalExe, &locationDeps{Access: wOKOk})
	if problem != "readonly" {
		t.Fatalf("payload translocated: got %q, want readonly", problem)
	}
	// 路径里只是碰巧有 AppTranslocation 字样、但不是那一段目录名 → 不算（只认 /AppTranslocation/ 这一段）
	problem = runtimeLocationProblem("/Users/me/Apps/AppTranslocation-notes/Phelow.app/Resources/runtime", false, "/Users/me/Apps/MyAppTranslocation.app/Contents/MacOS/x", &locationDeps{Access: wOKOk})
	if problem != "" {
		t.Fatalf("lookalike path: got %q, want none", problem)
	}
}

func TestNormalLocationReportsNoProblem(t *testing.T) {
	problem := runtimeLocationProblem("/Applications/Phelow.app/Resources/runtime", false, normalExe, &locationDeps{Access: wOKOk})
	if problem != "" {
		t.Fatalf("got %q, want none", problem)
	}
}

func TestDevModeSkipsChecks(t *testing.T) {
	// dev（仓库 payload/）即使位置不可写、路径像 translocation 也放行——两个检查都不触发
	problem := runtimeLocationProblem("/repo/payload", true, translocatedExe, &locationDeps{Access: wOKThrows})
	if problem != "" {
		t.Fatalf("got %q, want none", problem)
	}
}

// D29：.app 带着 quarantine 属性（网上下载的 app 拖进「应用程序」后就是这样）不再是问题——
// 真实文件系统、真实 xattr，不走 mock。
func TestQuarantinedAppIsNotAProblem(t *testing.T) {
	xattr, err := exec.LookPath("xattr")
	if err != nil {
		t.Skip("没有 xattr 命令")
	}
	root := t.TempDir()
	app := filepath.Join(root, "Applications", "Phelow.app")
	payload := filepath.Join(app, "Contents", "Resources", "runtime")
	if err := os.MkdirAll(payload, 0o755); err != nil {
		t.Fatal(err)
	}
	// `0083;<时间>;<来源>;` 是浏览器下载后的真实形态（0.15.7 真机上拷出来的 app 就带着它）
	if out, err := exec.Command(xattr, "-w", "com.apple.quarantine", "0083;6946c3a0;Safari;00000000-0000-0000-0000-000000000000", app).CombinedOutput(); err != nil {
		t.Skipf("写不了 quarantine 属性（%v: %s）", err, out)
	}
	got, err := exec.Command(xattr, "-p", "com.apple.quarantine", app).Output()
	if err != nil || len(got) == 0 {
		t.Fatalf("前置：quarantine 属性没写上（err=%v, out=%q）", err, got)
	}
	problem := runtimeLocationProblem(payload, false, filepath.Join(app, "Contents", "MacOS", "phelow"), nil)
	if problem != "" {
		t.Fatalf("带 quarantine 属性的正常安装被拦了：got %q, want none", problem)
	}
}

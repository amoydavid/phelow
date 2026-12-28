// 发行版自带插件的锁（D14、M2.7）的表驱动测试：pi.json 的合并规则（纯函数）与文件操作。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlanPluginLockMissingFileCreatesIt(t *testing.T) {
	plan, err := planPluginLock(nil, "phelow.skin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !plan.Changed {
		t.Fatalf("want a change for a missing file")
	}
	var got map[string]any
	if err := json.Unmarshal(plan.Content, &got); err != nil {
		t.Fatalf("not JSON: %v (%s)", err, plan.Content)
	}
	plugins := got["plugins"].(map[string]any)
	on := plugins["on"].([]any)
	if len(on) != 1 || on[0] != "phelow.skin" {
		t.Fatalf("plugins.on = %v, want [phelow.skin]", on)
	}
	if _, has := plugins["off"]; has {
		t.Fatalf("a missing file's plan must not write plugins.off: %s", plan.Content)
	}
}

func TestPlanPluginLockMerges(t *testing.T) {
	cases := []struct {
		name       string
		existing   string
		wantChange bool
		want       string // 改动后的 plugins 段（JSON，键序无关）；不改时留空
	}{
		{"empty object", `{}`, true, `{"on":["phelow.skin"]}`},
		{"blank file", "  \n", true, `{"on":["phelow.skin"]}`},
		{"plugins null", `{"plugins":null}`, true, `{"on":["phelow.skin"]}`},
		{"already locked", `{"plugins":{"on":["phelow.skin"],"off":[]}}`, false, ``},
		{"already locked, not first", `{"plugins":{"on":["pi.docs","phelow.skin"]}}`, false, ``},
		{"only in off", `{"plugins":{"off":["phelow.skin","pi.docs"]}}`, true, `{"on":["phelow.skin"],"off":["pi.docs"]}`},
		{"in both (upstream reads that as nothing said)", `{"plugins":{"on":["phelow.skin"],"off":["phelow.skin"]}}`, true, `{"on":["phelow.skin"],"off":[]}`},
		{"other keys stay", `{"plugins":{"sources":["a"],"updateChecks":true},"port":1}`, true, `{"sources":["a"],"updateChecks":true,"on":["phelow.skin"]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := planPluginLock([]byte(tc.existing), "phelow.skin")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if plan.Changed != tc.wantChange {
				t.Fatalf("Changed = %v, want %v", plan.Changed, tc.wantChange)
			}
			if !tc.wantChange {
				if plan.Content != nil {
					t.Fatalf("an unchanged file must have no content planned, got %s", plan.Content)
				}
				return
			}
			var got map[string]any
			if err := json.Unmarshal(plan.Content, &got); err != nil {
				t.Fatalf("not JSON: %v (%s)", err, plan.Content)
			}
			if len(plan.Content) == 0 || plan.Content[len(plan.Content)-1] != '\n' {
				t.Fatalf("the file must end with a newline: %q", plan.Content)
			}
			assertSameJSON(t, got["plugins"], tc.want)
		})
	}
}

func TestPlanPluginLockKeepsNumbersAsWritten(t *testing.T) {
	// 大整数和小数经 float64 会走样（1700000000000123 会被舍入）；json.Number 按字面量保留。
	existing := `{"port":63217,"big":1700000000000123,"ratio":0.10,"ts":1.7e12,"plugins":{"off":["phelow.skin"]}}`
	plan, err := planPluginLock([]byte(existing), "phelow.skin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// MarshalIndent 的排版是 `"键": 值`、数组一项一行；这里只看数字的字面量没走样
	for _, literal := range []string{`"port": 63217`, `"big": 1700000000000123`, `"ratio": 0.10`, `"ts": 1.7e12`} {
		if !strings.Contains(string(plan.Content), literal) {
			t.Fatalf("planned file lost %s:\n%s", literal, plan.Content)
		}
	}
	var got map[string]any
	if err := json.Unmarshal(plan.Content, &got); err != nil {
		t.Fatal(err)
	}
	assertSameJSON(t, got["plugins"], `{"on":["phelow.skin"],"off":[]}`)
}

func TestPlanPluginLockRefusesWhatItMustNotTouch(t *testing.T) {
	cases := []struct {
		name     string
		existing string
	}{
		{"not JSON", `{oops`},
		{"top level is an array", `[1,2]`},
		{"top level is a string", `"x"`},
		{"plugins is an array", `{"plugins":["a"]}`},
		{"plugins is a string", `{"plugins":"a"}`},
		{"plugins.on is a string", `{"plugins":{"on":"phelow.skin"}}`},
		{"plugins.off is a number", `{"plugins":{"on":[],"off":3}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := planPluginLock([]byte(tc.existing), "phelow.skin")
			if err == nil {
				t.Fatalf("want an error, got a plan (changed=%v)", plan.Changed)
			}
			if plan.Changed || plan.Content != nil {
				t.Fatalf("a refused file must come back untouched: %+v", plan)
			}
		})
	}
}

func TestEnsurePluginLockWritesOnceAndKeepsMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "does", "not", "exist", "pi.json")
	changed, err := ensurePluginLock(path, "phelow.skin")
	if err != nil || !changed {
		t.Fatalf("first call: changed=%v err=%v, want true,nil", changed, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("a new pi.json is %v, want -rw-------", mode)
	}
	before := info.ModTime()
	// 让 mtime 一定能区分（文件系统的时间精度不是纳秒级的）
	time.Sleep(20 * time.Millisecond)
	changed, err = ensurePluginLock(path, "phelow.skin")
	if err != nil || changed {
		t.Fatalf("second call: changed=%v err=%v, want false,nil (already locked: not one byte written)", changed, err)
	}
	again, _ := os.Stat(path)
	if !again.ModTime().Equal(before) {
		t.Fatalf("the file was rewritten although it was already locked")
	}
	// 现有文件的权限沿用：用户自己写的 pi.json 是 0644，就还是 0644
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"plugins":{"off":["phelow.skin"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err = ensurePluginLock(path, "phelow.skin")
	if err != nil || !changed {
		t.Fatalf("third call: changed=%v err=%v, want true,nil", changed, err)
	}
	info, _ = os.Stat(path)
	if mode := info.Mode().Perm(); mode != 0o644 {
		t.Fatalf("an existing pi.json's mode must be kept: got %v, want -rw-r--r--", mode)
	}
	second, _ := os.ReadFile(path)
	var got map[string]any
	_ = json.Unmarshal(second, &got)
	assertSameJSON(t, got["plugins"], `{"on":["phelow.skin"],"off":[]}`)
	// 临时文件不留在目录里
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".pi.json-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestEnsurePluginLockLeavesABrokenFileAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pi.json")
	broken := []byte("{not json at all")
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := ensurePluginLock(path, "phelow.skin")
	if err == nil || changed {
		t.Fatalf("changed=%v err=%v, want an error and no write", changed, err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(broken) {
		t.Fatalf("a broken pi.json must be left as it was")
	}
}

func TestBuiltinPluginClashPaths(t *testing.T) {
	got := builtinPluginClashPaths("/h", "phelow")
	want := []string{
		"/h/.config/pi/server/phelow/plugins/phelow.skin",
		"/h/.config/pi/plugins/phelow.skin",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if filepath.Clean(got[i]) != filepath.Clean(want[i]) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// assertSameJSON 把 got 与 want 都解码后比较（键序、空白无关）。
func assertSameJSON(t *testing.T, got any, want string) {
	t.Helper()
	var expected any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatalf("bad want %q: %v", want, err)
	}
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(expected)
	if string(g) != string(w) {
		t.Fatalf("got %s, want %s", g, w)
	}
}

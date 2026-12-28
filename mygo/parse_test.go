// electron/test/parse.test.js 的 8 个用例原样搬成 Go 表驱动测试（fixture 文本逐字照抄；
// JS 的 null 落成 ok=false）。
package main

import (
	"strings"
	"testing"
)

// ── fixture 1（2026-12-27 实录：payload 1.11.0，--host 0.0.0.0，临时 HOME 的 test-m2-fx0000）──
// 端口后带 ` on every IPv4 interface (0.0.0.0)` 后缀；链接照常在行尾。
const fxHost0000 = "starting: opening the store\n" +
	"starting: building and reading the plugins\n" +
	"starting: loading the plugins\n" +
	"Pi Roam on /private/tmp/phelow-m2-fixtures/home-0000/Library/Application Support/Pi/pis/test-m2-fx0000, " +
	"port 53422 on every IPv4 interface (0.0.0.0). " +
	"Open http://127.0.0.1:53422/_pi-roam/sign-in/owner/#YFu6cxtCGZ-ud3FOaYE-s3S2itd5FhWomwDaXaOypW0\n"

// ── fixture 2（合成的「无 sign-in 插件无 URL」形态）：实测录不出来——pi.sign-in 是上游
// BASE_REQUIRED（required-plugins.ts），pi.json 的 plugins.off 关不掉（M2 实证两次）；此形态按
// 上游打印处 bin.ts:707 的代码形态（link 为空串，行止于句点）合成，解析器防御性地认它。──
const fxNoURL = "starting: building and reading the plugins\n" +
	"starting: loading the plugins\n" +
	"Pi Roam on /Users/someone/Library/Application Support/Pi/pis/nosignin, port 53467.\n"

// ── fixture 3（2026-12-27 实录：插件根挂了一个故意写坏的插件 test.broken）──
const fxFailing = "starting: building and reading the plugins\n" +
	"starting: loading the plugins\n" +
	"Pi Roam on /private/tmp/phelow-m2-fixtures/home-failing/Library/Application Support/Pi/pis/test-m2-fxfail, " +
	"port 54293. " +
	"Open http://127.0.0.1:54293/_pi-roam/sign-in/owner/#zIfA7TjA6qKwn0axotBfnlDYGil-7Fsn5pUQjyt2ygs\n" +
	"failing: test.broken (the Plugins page, or /tmp/phelow-m2-fixtures/home-failing/Library/Logs/Pi/pis/test-m2-fxfail/logs/server.log)\n"

// ── fixture 4（M1 实录的幂等 start，.logs/start-20261227-122553-81578.log）──
const fxIdempotent = "Pi Roam on /Users/mac/Library/Application Support/Pi/pis/phelow, port 63217. " +
	"Open http://127.0.0.1:63217/_pi-roam/sign-in/owner/#SSMssgDDxowAkR8pt3f4BSfqdHVDxuKLgBce8YCtKFk\n"

// ── fixture 5（status 实录，.logs/status-20261227-123029-82692.log）──
const fxStatus = "running\n" +
	"  data directory  /Users/mac/Library/Application Support/Pi/pis/phelow\n" +
	"  port            63217\n" +
	"  listens on      127.0.0.1\n" +
	"  pid             81495\n" +
	"  supervisor      81493\n" +
	"  workers         none\n" +
	"  version         1.11.0\n" +
	"  started         2026-12-27T04:25:35.823Z\n"

func eqPort(t *testing.T, name string, got int, gotOK bool, want int) {
	t.Helper()
	if !gotOK || got != want {
		t.Fatalf("%s: got (%d,%v), want %d", name, got, gotOK, want)
	}
}

func noPort(t *testing.T, name string, got int, gotOK bool) {
	t.Helper()
	if gotOK {
		t.Fatalf("%s: got %d, want none", name, got)
	}
}

func eqLink(t *testing.T, name string, got string, gotOK bool, want string) {
	t.Helper()
	if !gotOK || got != want {
		t.Fatalf("%s: got (%q,%v), want %q", name, got, gotOK, want)
	}
}

func noLink(t *testing.T, name string, got string, gotOK bool) {
	t.Helper()
	if gotOK {
		t.Fatalf("%s: got %q, want none", name, got)
	}
}

func TestPortFromRealHost0000Output(t *testing.T) {
	port, ok := parsePort(fxHost0000)
	eqPort(t, "parsePort", port, ok, 53422)
	link, ok := parseLink(fxHost0000)
	wantLink := "http://127.0.0.1:53422/_pi-roam/sign-in/owner/#YFu6cxtCGZ-ud3FOaYE-s3S2itd5FhWomwDaXaOypW0"
	eqLink(t, "parseLink", link, ok, wantLink)
}

func TestNoURLOutputHasPortButNoLink(t *testing.T) {
	port, ok := parsePort(fxNoURL)
	eqPort(t, "parsePort", port, ok, 53467)
	link, ok := parseLink(fxNoURL)
	noLink(t, "parseLink", link, ok)
}

func TestFailingLineDoesNotConfuseTheParsers(t *testing.T) {
	port, ok := parsePort(fxFailing)
	eqPort(t, "parsePort", port, ok, 54293)
	link, ok := parseLink(fxFailing)
	wantLink := "http://127.0.0.1:54293/_pi-roam/sign-in/owner/#zIfA7TjA6qKwn0axotBfnlDYGil-7Fsn5pUQjyt2ygs"
	eqLink(t, "parseLink", link, ok, wantLink)
	last, ok := lastLine(fxFailing)
	if !ok || !strings.HasPrefix(last, "failing: test.broken") {
		t.Fatalf("lastLine: got (%q,%v), want a failing: line", last, ok)
	}
	// `failing:` 行是括注指针（`, or <log>`），不是 `; see ` 形态——后者只在报错行上，见下个测试。
	if p, ok := seeLogPath(last); ok {
		t.Fatalf("seeLogPath: got %q, want none", p)
	}
}

func TestIdempotentStartLineParses(t *testing.T) {
	port, ok := parsePort(fxIdempotent)
	eqPort(t, "parsePort", port, ok, 63217)
	link, ok := parseLink(fxIdempotent)
	if !ok || !strings.Contains(link, "/_pi-roam/sign-in/owner/#") {
		t.Fatalf("parseLink: got (%q,%v), want an owner link", link, ok)
	}
}

func TestStatusPortParsesAndStartPortRegexDoesNotEatTheStatusLayout(t *testing.T) {
	port, ok := parseStatusPort(fxStatus)
	eqPort(t, "parseStatusPort", port, ok, 63217)
	// status 的端口行是 `port` 后一串空格：` port ([0-9]+)` 不该在这里命中。
	port, ok = parsePort(fxStatus)
	noPort(t, "parsePort", port, ok)
}

func TestPortNeedsASpacePrefix(t *testing.T) {
	// 数据目录路径里的 portshape 不许误报：没有 ` port ` 就没有端口。
	port, ok := parsePort("Pi Roam on /tmp/port123, listening")
	noPort(t, "path without ' port '", port, ok)
	port, ok = parsePort("port 1234")
	noPort(t, "line-start 'port 1234'", port, ok) // 行首没有空格，不合形态
	port, ok = parsePort("... port 1234.")
	eqPort(t, "'... port 1234.'", port, ok, 1234)
	port, ok = parsePort("")
	noPort(t, "empty", port, ok)
}

func TestLinkTakesTheFirstTokenOnly(t *testing.T) {
	out := "Open http://127.0.0.1:1/a#b\nIt works once, for 10 minutes.\n"
	link, ok := parseLink(out)
	eqLink(t, "first token", link, ok, "http://127.0.0.1:1/a#b")
	link, ok = parseLink("no link here")
	noLink(t, "no link here", link, ok)
}

func TestFailureLineAndSeePath(t *testing.T) {
	out := "pi-roam: the store is broken\n  cause: it will not open; see /tmp/x/server.log\n"
	line, ok := lastLine(out)
	if !ok {
		t.Fatal("lastLine: want a line")
	}
	p, ok := seeLogPath(line)
	eqLink(t, "seeLogPath", p, ok, "/tmp/x/server.log")
	p, ok = seeLogPath("no pointer here")
	if ok {
		t.Fatalf("seeLogPath: got %q, want none", p)
	}
	last, ok := lastLine("\n\n  \n")
	if ok {
		t.Fatalf("lastLine(blank): got %q, want none", last)
	}
}

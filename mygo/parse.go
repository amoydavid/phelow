// pi-roam 启动输出的解析（docs/plan.md §3.4 实测定死的那套，与 M1 `scripts/phelow.sh`
// 同源；从当日的 Electron 实现逐函数移植，行为一致、fixture 同一套）：
// 端口 = 首个 ` port ([0-9]+)`；owner link = 首个 `https?://\S+`；status 的端口 = 首个
// 行首为 `port`、其余是数字的行；失败原因 = 最后一个非空行，`; see <路径>` 指向 pi-roam
// 自己的日志。只认形态不认品牌词。JS 的 null 落成 Go 的 ok=false。
package main

import (
	"strconv"
	"strings"
)

// parsePort 认 start/status 输出里的端口：首个 ` port ` 后紧跟的数字串（正则
// ` port ([0-9]+)`，遇不合形态的 ` port ` 就跳过继续找）。
func parsePort(output string) (int, bool) {
	const needle = " port "
	from := 0
	for from <= len(output) {
		found := strings.Index(output[from:], needle)
		if found == -1 {
			return 0, false
		}
		abs := from + found + len(needle)
		rest := output[abs:]
		digits := 0
		for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
			digits++
		}
		if digits > 0 {
			n, err := strconv.Atoi(rest[:digits])
			if err != nil {
				return 0, false
			}
			return n, true
		}
		from = abs
	}
	return 0, false
}

// parseLink 认输出里的第一个链接（正则 `https?://\S+`）：一次性 owner link；没有
// （无 sign-in 插件）就是没有。
func parseLink(output string) (string, bool) {
	best := -1
	for _, pattern := range []string{"http://", "https://"} {
		if at := strings.Index(output, pattern); at != -1 && (best == -1 || at < best) {
			best = at
		}
	}
	if best == -1 {
		return "", false
	}
	token := output[best:]
	if at := strings.IndexAny(token, " \t\r\n"); at != -1 {
		token = token[:at]
	}
	if !strings.Contains(token, "/") {
		return "", false
	}
	return token, true
}

// parseStatusPort 认 `status` 输出里的端口：形如 `  port            63217`
// （行首空白 + `port` + 空白 + 数字 + 行尾）。
func parseStatusPort(output string) (int, bool) {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "port") {
			continue
		}
		rest := strings.TrimSpace(trimmed[4:])
		if rest != "" && isAllDigits(rest) {
			n, err := strconv.Atoi(rest)
			if err != nil {
				return 0, false
			}
			return n, true
		}
	}
	return 0, false
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// lastLine 认输出的最后一个非空行（失败原因一句话的原料）。
func lastLine(output string) (string, bool) {
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t != "" {
			return t, true
		}
	}
	return "", false
}

// seeLogPath 认失败行里 `; see <路径>` 指向的 pi-roam 日志路径（壳的「打开日志」开自己的
// 日志，不跟这个）。
func seeLogPath(line string) (string, bool) {
	at := strings.Index(line, "; see ")
	if at == -1 {
		return "", false
	}
	p := strings.TrimSpace(line[at+len("; see "):])
	if p == "" {
		return "", false
	}
	return p, true
}

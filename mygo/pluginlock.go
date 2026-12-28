// 发行版自带插件的锁（docs/plan.md D14、M2.7）。壳在每次 start 前把这个 Pi 自己的 pi.json 里
// `plugins.on` 加上 phelow.skin：这是上游定义的「文件锁」（plugin-switches.ts 的 lockOf / switchOf）——
// 锁上的插件在插件页上开关变灰，`pi-roam plugin off` 和 agents 的开关工具都被拒。「不可卸载」不需要
// 壳做什么：上游的卸载只对「插件源」存在，内置插件不属于任何源。
//
// 规则：
//   - 文件不在：建目录（0700）并写 {"plugins":{"on":["phelow.skin"]}}
//   - 文件在：plugins.on 没有这个名字就加；plugins.off 有就去掉（两边都有 = 上游视为没说）
//   - 别的键、嵌套对象、数字字面量原样保留（json.Number），只是对象键会按字母序重排
//   - 已经锁着：一个字节都不写（mtime 不动）
//   - 读不了 / 不是 JSON / 顶层不是对象 / plugins 不是对象 / on、off 不是数组：不碰，把原因交给调用方
//     （调用方记 warning 照常启动——皮肤是内置且默认开，只是少了锁；D14：不因锁不上就不启动）
//
// 写是同目录临时文件 + rename。纯函数与文件操作分开，node:test 风格的表驱动测试在 pluginlock_test.go。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// builtinPluginName 是发行版自带、要锁开的那一个（清单只有它一张，D14）。
const builtinPluginName = "phelow.skin"

// piConfigPath 是这个 Pi 自己的 pi.json（上游 files.ts：`~/.config/pi/server/<名>/pi.json`，macOS 不看 XDG）。
func piConfigPath(home, pi string) string {
	return filepath.Join(home, ".config", "pi", "server", pi, "pi.json")
}

// builtinPluginClashPaths 是用户插件目录里可能与内置那份同名的位置（上游 files.ts：Pi 自己的，然后
// 全机共享的 ~/.config/pi/plugins）。各有一份时内置的赢、用户的那份被丢（见 lockBuiltinPlugins）。
func builtinPluginClashPaths(home, pi string) []string {
	return []string{
		filepath.Join(home, ".config", "pi", "server", pi, "plugins", builtinPluginName),
		filepath.Join(home, ".config", "pi", "plugins", builtinPluginName),
	}
}

// pluginLockPlan 是对一份 pi.json 文本算出来的改动：要不要写、写成什么。
type pluginLockPlan struct {
	Content []byte // 要写的整份文件（Changed 为 false 时为 nil）
	Changed bool
}

// planPluginLock 纯函数：把 name 锁进 pi.json 的文本里。existing 为 nil 表示文件不在。
func planPluginLock(existing []byte, name string) (pluginLockPlan, error) {
	if existing == nil {
		return pluginLockPlan{
			Changed: true,
			Content: []byte(fmt.Sprintf("{\n  \"plugins\": {\n    \"on\": [\n      %q\n    ]\n  }\n}\n", name)),
		}, nil
	}
	root := map[string]any{}
	if trimmed := bytes.TrimSpace(existing); len(trimmed) > 0 {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber() // 数字按字面量保留：端口、时间戳不该被改成别的写法
		var value any
		if err := dec.Decode(&value); err != nil {
			return pluginLockPlan{}, errors.New("不是 JSON")
		}
		object, ok := value.(map[string]any)
		if !ok {
			return pluginLockPlan{}, errors.New("顶层不是对象")
		}
		root = object
	}
	plugins := map[string]any{}
	if held, has := root["plugins"]; has && held != nil {
		object, ok := held.(map[string]any)
		if !ok {
			return pluginLockPlan{}, errors.New("plugins 不是对象")
		}
		plugins = object
	}
	changed := false
	// 先只看有没有：已经锁着（on 里有、off 里没有）就一个字节不动，连 on 里的顺序都不碰。
	onHas, err := listHas(plugins["on"], name)
	if err != nil {
		return pluginLockPlan{}, fmt.Errorf("plugins.on %w", err)
	}
	offHas, err := listHas(plugins["off"], name)
	if err != nil {
		return pluginLockPlan{}, fmt.Errorf("plugins.off %w", err)
	}
	if onHas && !offHas {
		return pluginLockPlan{}, nil
	}
	changed = true
	on := listWith(plugins["on"], name, true)
	plugins["on"] = on
	if offHas {
		off := listWith(plugins["off"], name, false)
		plugins["off"] = off
	}
	root["plugins"] = plugins
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return pluginLockPlan{}, err
	}
	return pluginLockPlan{Changed: changed, Content: append(encoded, '\n')}, nil
}

// listHas 报解码后的 list 里有没有字符串 name；nil（键不在）当没有。list 不是数组（也不是 nil）是错。
func listHas(list any, name string) (bool, error) {
	switch typed := list.(type) {
	case nil:
		return false, nil
	case []any:
		for _, item := range typed {
			if text, isText := item.(string); isText && text == name {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, errors.New("不是数组")
	}
}

// listWith 是 list 去掉 name 之后、要的话再追加在末尾的样子；nil 的 list 当空表。类型已由 listHas 核过。
func listWith(list any, name string, want bool) []any {
	var out []any
	if typed, ok := list.([]any); ok {
		out = make([]any, 0, len(typed)+1)
		for _, item := range typed {
			if text, isText := item.(string); isText && text == name {
				continue
			}
			out = append(out, item)
		}
	} else {
		out = []any{}
	}
	if want {
		out = append(out, name)
	}
	return out
}

// writePiConfig 原子写：同目录临时文件 + rename。mode 在文件已存在时沿用它原来的。
func writePiConfig(path string, content []byte) error {
	dir := filepath.Dir(path)
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".pi.json-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // rename 成功后这是一次空操作
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// ensurePluginLock 把 name 锁进 path 这份 pi.json：changed 说是否写了文件。
func ensurePluginLock(path, name string) (changed bool, err error) {
	existing, readErr := os.ReadFile(path)
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return false, fmt.Errorf("读不了：%w", readErr)
	}
	if readErr != nil {
		existing = nil
	}
	plan, err := planPluginLock(existing, name)
	if err != nil {
		return false, err
	}
	if !plan.Changed {
		return false, nil
	}
	if err := writePiConfig(path, plan.Content); err != nil {
		return false, fmt.Errorf("写不了：%w", err)
	}
	return true, nil
}

// lockBuiltinPlugins 在 start 前调：查同名副本、锁开内置插件，结果只进日志，不拦启动。
func lockBuiltinPlugins(pi string, env map[string]string) {
	home := homeDir()
	if h := env["HOME"]; h != "" {
		home = h
	}
	// 实测（2026-12-27，1.11.0）：同名时上游让排在前面的内置那份留下，用户目录里那份被丢掉（Chord 发现层
	// 「a name an earlier root has already」），内置的照常加载。所以这只是提醒，不是故障。
	for _, clash := range builtinPluginClashPaths(home, pi) {
		if _, err := os.Lstat(clash); err == nil {
			log("plugin clash: 用户插件目录里有一份同名的 " + builtinPluginName + "（" + clash +
				"）；内置的那份优先，这份不会被加载——用不着就删掉")
		}
	}
	path := piConfigPath(home, pi)
	changed, err := ensurePluginLock(path, builtinPluginName)
	switch {
	case err != nil:
		log("plugin lock: WARNING " + path + " " + err.Error() + "；" + builtinPluginName + " 仍是内置且默认开，只是没有锁")
	case changed:
		log("plugin lock: " + builtinPluginName + " 已锁开（" + path + "）")
	default:
		log("plugin lock: " + builtinPluginName + " 本来就锁着（" + path + "）")
	}
}

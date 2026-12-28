#!/bin/bash
# 把 phelow.home 的工作区同步进 payload/ 的内置插件目录（2026-12-28，首页 fork 的开发环：随 payload 走，
# 与 sync-skin.sh 同款逻辑）。拷贝规则与装配时同一份（scripts/lib/builtin-plugins.sh）。同步完在 Pi 里
# Apply / 重启生效（上游在每次 discovery 现场编译插件）。
#
#   scripts/sync-home.sh            # 来源 ${PHELOW_HOME}，目标 ${PHELOW_PAYLOAD}（默认都是仓库里的）
set -euo pipefail
unset CDPATH
fail() {
	echo "sync-home: $*" >&2
	exit 1
}
REPO="$(cd "$(dirname "$0")/.." && pwd -P)"
# shellcheck source=lib/builtin-plugins.sh
. "$REPO/scripts/lib/builtin-plugins.sh"
HOME_PLUGIN="${PHELOW_HOME:-/Users/mac/code/projects/pi-roam-plugins/phelow.home}"
PAYLOAD="${PHELOW_PAYLOAD:-$REPO/payload}"
DST="$PAYLOAD/pi-roam/node_modules/@earendil-works/pi-roam/plugins/phelow.home"
[ -d "$HOME_PLUGIN" ] || fail "没有 phelow.home 仓库：${HOME_PLUGIN}（可用 PHELOW_HOME 指定）"
[ -d "$DST" ] || fail "$DST 不在：payload 里还没有内置的 phelow.home，先跑 scripts/assemble-payload.sh"
builtin_plugin_copy "$HOME_PLUGIN" "$DST"
builtin_plugin_assert "$DST" "phelow.home" "$HOME_PLUGIN"
echo "sync-home: phelow.home $(builtin_plugin_version "$HOME_PLUGIN") → $DST"
echo "sync-home: 在 Pi 里 Apply（或重启）生效"

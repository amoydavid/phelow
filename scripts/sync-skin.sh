#!/bin/bash
# 把 phelow.skin 的工作区同步进 payload/ 的内置插件目录（D14 之后的皮肤开发环：皮肤随 payload 走，
# 不再能靠 symlink 热挂到用户插件目录——那样会和内置的那份撞名，上游两份都拒）。
# 拷贝规则与装配时同一份（scripts/lib/builtin-plugins.sh）。同步完在 Pi 里 Apply / 重启生效
# （上游在每次 discovery 现场编译插件）。
#
#   scripts/sync-skin.sh            # 皮肤来源 ${PHELOW_SKIN}，目标 ${PHELOW_PAYLOAD}（默认都是仓库里的）
set -euo pipefail
unset CDPATH
fail() {
	echo "sync-skin: $*" >&2
	exit 1
}
REPO="$(cd "$(dirname "$0")/.." && pwd -P)"
# shellcheck source=lib/builtin-plugins.sh
. "$REPO/scripts/lib/builtin-plugins.sh"
SKIN="${PHELOW_SKIN:-/Users/mac/code/projects/pi-roam-plugins/phelow.skin}"
PAYLOAD="${PHELOW_PAYLOAD:-$REPO/payload}"
DST="$PAYLOAD/pi-roam/node_modules/@earendil-works/pi-roam/plugins/phelow.skin"
[ -d "$SKIN" ] || fail "没有 phelow.skin 仓库：${SKIN}（可用 PHELOW_SKIN 指定）"
[ -d "$DST" ] || fail "$DST 不在：payload 里还没有内置的 phelow.skin，先跑 scripts/assemble-payload.sh"
builtin_plugin_copy "$SKIN" "$DST"
builtin_plugin_assert "$DST" "phelow.skin"
echo "sync-skin: phelow.skin $(builtin_plugin_version "$SKIN") → $DST"
echo "sync-skin: 在 Pi 里 Apply（或重启）生效"

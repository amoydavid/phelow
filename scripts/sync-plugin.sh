#!/bin/bash
# 把一个发行版自带插件的工作区同步进 payload/ 的内置插件目录（开发环：插件随 payload 走，不能靠
# symlink 热挂到用户插件目录——那样会和内置的那份撞名）。拷贝规则与装配同一份
# （scripts/lib/builtin-plugins.sh），插件清单也在那里（BUILTIN_PLUGINS）。
#
#   scripts/sync-plugin.sh phelow.skin     # 同步皮肤（= 旧的 sync-skin.sh）
#   scripts/sync-plugin.sh phelow.home     # 同步首页 fork（= 旧的 sync-home.sh）
#   scripts/sync-plugin.sh --all           # 清单里的全部
#
# 源目录：清单里该插件的环境变量（PHELOW_SKIN / PHELOW_HOME …），默认 ~/code/projects/pi-roam-plugins/<名字>；
# 目标：${PHELOW_PAYLOAD:-仓库 payload}。同步完在 Pi 里 Apply / 重启生效（上游每次 discovery 现场编译）。
set -euo pipefail
unset CDPATH
fail() {
	echo "sync-plugin: $*" >&2
	exit 1
}
REPO="$(cd "$(dirname "$0")/.." && pwd -P)"
# shellcheck source=lib/builtin-plugins.sh
. "$REPO/scripts/lib/builtin-plugins.sh"
PAYLOAD="${PHELOW_PAYLOAD:-$REPO/payload}"

sync_one() {
	local name="$1" src="$2" version="$3" folder="$4" manifest="$5" allow_reserved=""
	local dst="$PAYLOAD/pi-roam/node_modules/@earendil-works/pi-roam/plugins/$folder"
	[ -d "$dst" ] || fail "${dst} 不在：payload 里还没有内置的 ${name}（目标目录 ${folder}），先跑 scripts/assemble-payload.sh"
	[ "$manifest" = "$name" ] || allow_reserved=yes
	builtin_plugin_copy "$src" "$dst"
	builtin_plugin_assert "$dst" "$manifest" "$src" "$allow_reserved"
	echo "sync-plugin: ${name} ${version} → ${dst}（manifest ${manifest}）"
}

sync_match() {
	[ "$1" = "$WANT" ] || return 0
	sync_one "$@"
	MATCHED=1
}

[ $# -ge 1 ] || fail "用法：sync-plugin.sh <插件名> | --all"
if [ "$1" = "--all" ]; then
	builtin_each sync_one
else
	WANT="$1" MATCHED=0
	builtin_each sync_match
	[ "$MATCHED" = 1 ] || fail "清单里没有 ${WANT}（清单在 scripts/lib/builtin-plugins.sh 的 BUILTIN_PLUGINS）"
fi
# build.json 的 plugins 版本跟着更新：它只在装配时写一次，sync 之后记录会停在装配时的版本
# （2026-12-29 出 0.15.0 时抓到：包里的 build.json 还记着 0.6.1 / 0.4.1）。
if [ -f "$PAYLOAD/build.json" ] && command -v jq >/dev/null 2>&1; then
	PLUGINS_JSON="$(builtin_plugins_json)"
	jq --argjson p "$PLUGINS_JSON" '.plugins = $p' "$PAYLOAD/build.json" > "$PAYLOAD/build.json.tmp" && mv "$PAYLOAD/build.json.tmp" "$PAYLOAD/build.json"
fi

echo "sync-plugin: 在 Pi 里 Apply（或重启）生效"

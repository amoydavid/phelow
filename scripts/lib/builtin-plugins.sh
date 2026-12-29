#!/bin/bash
# 发行版自带插件（docs/plan.md D14、M2.7）：拷进 payload 的内置插件目录。
# 被 assemble-payload.sh（装配）和 sync-skin.sh（开发时同步工作区）source，拷贝规则只此一份。
#
#   builtin_plugin_version <源目录>            源里 plugin.json 的 version
#   builtin_plugin_copy <源目录> <目标插件目录>  只拷运行时用得到的：plugin.json、*.ts、*.tsx、*.css、
#                                              catalogs/（有才拷）、README.md；不拷 .git、DESIGN.*、
#                                              CHANGELOG.md、scripts/ 和别的任何东西。目标先清空
#                                              （同步语义）。拷贝里的 plugin.json 去掉 version：上游
#                                              规定内置插件的版本就是 Pi Roam 的，写了会报 warning
#                                              （plugin-manifest.ts versionOf：a shipped plugin's
#                                              version is Pi Roam's）。
#   builtin_plugin_assert <目标> <名字> [源目录] [allow-reserved]  断言：名字对、不占上游保留的
#                                              pi./earendil. 前缀（第四参数非空时放行：顶替上游内置插件
#                                              的那一个）、version 已去掉、plugin.ts 在、facet 文件
#                                              （server.ts / web.tsx / worker.ts）按源里有的逐个要求——
#                                              源目录给了以源为准，没给就看目标；至少一个 facet
#                                              （phelow.settings 是纯页面插件，没有 server.ts）、目录里没有
#                                              符号链接
#
# 需要 jq 和 rsync。出错直接 exit 1（装配脚本本就 set -e，这里给明白的错因）。
builtin_fail() {
	echo "builtin-plugins: $*" >&2
	exit 1
}

# ── 发行版自带插件清单（单一事实源，2026-12-28 泛化）─────────────────────────────────────────
# 每项 `仓库名=环境变量名`：源目录默认 ~/code/projects/pi-roam-plugins/<仓库名>，环境变量可改。
# 顶替上游内置插件的一项在后面加 `:目标目录:清单名`（目标目录是 payload 的 plugins/ 下的文件夹，
# 清单名是它的 plugin.json 的 name）：phelow.home 顶替上游 pi.home（2026-12-29 方法 A，第三方插件
# 依赖 pi.home 的身份与契约，所以沿用上游插件名与目录，见 phelow.home/plan.md）。
# 加一个内置插件 = 这里加一行；assemble-payload.sh（装配）、sync-plugin.sh（开发时同步）、
# build.json（版本记录）都按这张清单走，不用再改它们。
#   phelow.skin     皮肤（D14，M2.7）
#   phelow.home     首页 fork（2026-12-28；顶替上游 home，manifest 名用上游的 pi.home）
#   phelow.settings Phelow 设置弹窗（phelow.settings/plan.md，0.4.0 起进包）
BUILTIN_PLUGINS=(
	"phelow.skin=PHELOW_SKIN"
	"phelow.home=PHELOW_HOME:home:pi.home"
	"phelow.settings=PHELOW_SETTINGS"
)

# 清单里每一项依次回调：$1=仓库名 $2=源目录（存在已校验）$3=版本 $4=payload 目标目录 $5=manifest 名字
# （普通插件 $4、$5 都等于仓库名；顶替上游内置插件的一项不同）
builtin_each() {
	local entry name spec envvar src folder manifest
	for entry in "${BUILTIN_PLUGINS[@]}"; do
		name="${entry%%=*}"
		spec="${entry#*=}"
		envvar="${spec%%:*}"
		if [ "$spec" = "$envvar" ]; then
			folder="$name"
			manifest="$name"
		else
			folder="${spec#*:}"
			folder="${folder%%:*}"
			manifest="${spec##*:}"
		fi
		src="${!envvar:-/Users/mac/code/projects/pi-roam-plugins/$name}"
		[ -d "$src" ] || builtin_fail "no $name repository at $src (set $envvar)"
		"$1" "$name" "$src" "$(builtin_plugin_version "$src")" "$folder" "$manifest"
	done
}

# build.json 的 plugins 对象（JSON 片段），按清单生成：{"phelow.skin":"0.5.1","phelow.home":"0.2.0"}
builtin_plugins_json() {
	local entry name spec envvar src out="" first=1
	for entry in "${BUILTIN_PLUGINS[@]}"; do
		name="${entry%%=*}"
		spec="${entry#*=}"
		envvar="${spec%%:*}"
		src="${!envvar:-/Users/mac/code/projects/pi-roam-plugins/$name}"
		[ -d "$src" ] || builtin_fail "no $name repository at $src (set $envvar)"
		[ $first -eq 1 ] || out+=", "
		first=0
		out+="\"$name\": \"$(builtin_plugin_version "$src")\""
	done
	printf '{ %s }' "$out"
}

# rsync 在哪：PATH 里的，或 Homebrew 的，或系统自带的（装配可能在很干净的 PATH 下跑，与 jq 同款处理）
: "${BUILTIN_RSYNC:=$(command -v rsync 2>/dev/null || true)}"
[ -n "$BUILTIN_RSYNC" ] && [ -x "$BUILTIN_RSYNC" ] || BUILTIN_RSYNC=/opt/homebrew/bin/rsync
[ -x "$BUILTIN_RSYNC" ] || BUILTIN_RSYNC=/usr/bin/rsync
[ -x "$BUILTIN_RSYNC" ] || builtin_fail "找不到 rsync"

builtin_plugin_version() {
	local v
	v="$(jq -r '.version // empty' "$1/plugin.json" 2>/dev/null)" || builtin_fail "读不了 $1/plugin.json"
	[ -n "$v" ] || builtin_fail "$1/plugin.json 没有 version"
	echo "$v"
}

builtin_plugin_copy() {
	local src="$1" dst="$2" tmp
	[ -f "$src/plugin.json" ] || builtin_fail "源里没有 plugin.json：$src"
	mkdir -p "$dst"
	# rsync 的规则按顺序匹配：先列要的，最后一个 exclude 把其余全挡掉；前导 / 锚在拷贝根上
	"$BUILTIN_RSYNC" -a --delete \
		--include='/plugin.json' \
		--include='/*.ts' --include='/*.tsx' --include='/*.css' --include='/README.md' \
		--include='/catalogs/' --include='/catalogs/**' \
		--exclude='*' \
		"$src/" "$dst/" || builtin_fail "rsync 失败：$src → $dst"
	tmp="$(mktemp "$dst/.plugin.json.XXXXXX")"
	jq --tab 'del(.version)' "$dst/plugin.json" >"$tmp" || { rm -f "$tmp"; builtin_fail "plugin.json 不是 JSON：$dst/plugin.json"; }
	chmod 644 "$tmp" # mktemp 建的是 0600；包里的文件要和别的一样谁都能读（别的用户账号跑这个 app 时也读得到）
	mv "$tmp" "$dst/plugin.json"
}

builtin_plugin_assert() {
	local dst="$1" name="$2" got links allow_reserved="${4:-}"
	got="$(jq -r '.name // empty' "$dst/plugin.json" 2>/dev/null)" || builtin_fail "$dst/plugin.json 读不了"
	[ "$got" = "$name" ] || builtin_fail "插件名字是 '$got'，应为 '$name'（$dst/plugin.json）"
	if [ -z "$allow_reserved" ]; then
		case "$name" in
		pi.* | earendil.*) builtin_fail "名字 '$name' 占了上游给内置插件保留的前缀（顶替上游插件的那一项须显式放行）" ;;
		esac
	fi
	jq -e 'has("version") | not' "$dst/plugin.json" >/dev/null 2>&1 || builtin_fail "$dst/plugin.json 还带着 version（内置插件的版本算 Pi Roam 的）"
	jq -e '.title | type == "string" and length > 0' "$dst/plugin.json" >/dev/null 2>&1 || builtin_fail "$dst/plugin.json 没有 title"
	jq -e '.description | type == "string" and length > 0' "$dst/plugin.json" >/dev/null 2>&1 || builtin_fail "$dst/plugin.json 没有 description"
	# plugin.ts 必有；facet 文件（server.ts / web.tsx / worker.ts）按源里有的要求——上游不声明 facet，
	# 哪个文件在就是哪个面（phelow.settings 是纯页面插件，没有 server.ts）。源目录给了就以源为准，
	# 没给就看目标：至少得有一个 facet 文件。
	[ -f "$dst/plugin.ts" ] || builtin_fail "$dst 里没有 plugin.ts"
	local have=0 src="${3:-}" must
	for must in server.ts web.tsx worker.ts; do
		if [ -n "$src" ]; then
			[ -f "$src/$must" ] || continue      # 源里没有这个面，不要求
		else
			[ -f "$dst/$must" ] || continue      # 没给源：目标里有就算
		fi
		[ -f "$dst/$must" ] || builtin_fail "${dst} 里没有 ${must}（源里声明了 ${must}）"
		have=1
	done
	[ "$have" = 1 ] || builtin_fail "${src:-$dst} 里一个 facet 文件都没有（server.ts / web.tsx / worker.ts）"
	links="$(cd "$dst" && find . -type l)"
	[ -z "$links" ] || builtin_fail "$dst 里有符号链接（上游拒收链接出仓的插件）：
$links"
}

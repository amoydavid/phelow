#!/bin/bash
# Assembles the payload from the pieces (plan.md §6 M1 step 2, 附录 B, after the upstream
# apps/roam-mac/scripts/payload.sh): a folder the shell carries and copies before it runs anything
# out of it (D3). The payload of this script:
#
#   manifest.json    the pieces channel's manifest, verbatim: the copy key is its sha256 (D9) and
#                    the payload says which pieces it came from
#   build.json       which build this is: the manifest's commit, the build's time (UTC) and the
#                    interpreter's version
#   node/bin/node, node/LICENSE    the darwin-arm64 piece's official archive, the binary checked
#                                  against pins.env's NODE_BINARY_SHA256 again (附录 B step 3)
#   pi-roam/node_modules           the pi-roam piece's, its links made what they name:
#                                  @earendil-works/pi-env/bin a folder of every system's daemon
#                                  piece (bin/pi-env-<system>/), @esbuild/<platform>/bin/esbuild
#                                  the Node piece's binary, the other platforms' @esbuild left out
#                                  (D10)
#
# Every piece is checked against the manifest (its size and sha256) before it is unpacked; the
# manifest's commit is checked against the upstream checkout's HEAD (-dirty means the checkout had
# changes: the suffix is stripped for the compare, a warning stays). Needs jq. A failed run leaves
# the older payload in place: nothing of the old one goes until the new one is whole, and it moves
# in at the end, from a staging folder on the same volume (附录 B step 8, amended M2.7: this folder
# may be a running Pi's runtime — the user's own — so there is never a moment without one).
#
# The distribution's own plugins (D14) are copied in after the trim: phelow.skin and phelow.home (the
# home page's fork, 2026-12-28; since 2026-12-29 it keeps upstream's pi.home identity and takes over
# plugins/home, so third-party plugins depending on pi.home keep working) from their repositories
# ($PHELOW_SKIN / $PHELOW_HOME, second build inputs) into the built-in plugins folder, where upstream
# treats every subfolder as a built-in plugin. The trim also removes the upstream home and onboarding
# plugin sources (keep their dist/ contracts: translations imports them). The rules of the copy are
# scripts/lib/builtin-plugins.sh.
#
#   scripts/assemble-payload.sh <pieces-dir> [--platform <platform>]     (platform: darwin-arm64)
set -euo pipefail
unset CDPATH
fail() {
	echo "assemble-payload: $*" >&2
	exit 1
}
warn() {
	echo "assemble-payload: warning: $*" >&2
}

REPO="$(cd "$(dirname "$0")/.." && pwd -P)"
UPSTREAM="${PHELOW_UPSTREAM:-/Users/mac/code/projects/pi-roam}"
PLATFORM="darwin-arm64"

case $# in
1 | 3) ;;
0) fail "usage: assemble-payload.sh <pieces-dir> [--platform <platform>]" ;;
*) fail "usage: assemble-payload.sh <pieces-dir> [--platform <platform>]" ;;
esac
[ -n "${1:-}" ] || fail "usage: assemble-payload.sh <pieces-dir> [--platform <platform>]"
if [ $# = 3 ]; then
	[ "$2" = "--platform" ] || fail "unknown argument $2"
	PLATFORM="$3"
fi
case "$PLATFORM" in
darwin-arm64 | darwin-x64 | linux-x64 | linux-arm64) ;;
*) fail "platform $PLATFORM is not assembled here (v1 is darwin-arm64 only, D7; POSIX platforms have an esbuild folder of their own, Windows' layout differs)" ;;
esac

JQ="$(command -v jq || true)"
[ -n "$JQ" ] || JQ=/opt/homebrew/bin/jq
[ -x "$JQ" ] || fail "jq is missing (needed to read the manifest)"

PIECES="$(cd "$1" 2>/dev/null && pwd -P)" || fail "no pieces folder $1"
MANIFEST="$PIECES/manifest.json"
[ -f "$MANIFEST" ] || fail "no manifest.json in $PIECES"
[ -d "$PIECES/files" ] || fail "no files/ in $PIECES"
[ -d "$UPSTREAM" ] || fail "no upstream checkout at $UPSTREAM (set PHELOW_UPSTREAM)"
PINS="$UPSTREAM/apps/roam-mac/scripts/pins/pins.env"
[ -f "$PINS" ] || fail "no pins file at $PINS"

# 附录 B step 1: the pieces are of the checkout the manifest names.
FORMAT="$("$JQ" -r '.format' "$MANIFEST")"
[ "$FORMAT" = "2" ] || fail "the manifest's format is $FORMAT, this assembly reads format 2"
SHA="$("$JQ" -r '.sha' "$MANIFEST")"
COMMIT="${SHA%-dirty}"
if [ "$COMMIT" != "$SHA" ]; then
	warn "the pieces were built from a checkout with changes (commit $SHA)"
fi
HEAD="$(git -C "$UPSTREAM" rev-parse HEAD 2>/dev/null || true)"
if [ -n "$HEAD" ]; then
	[ "$COMMIT" = "$HEAD" ] || fail "the pieces are of commit $COMMIT, the checkout is at $HEAD"
elif [ -n "${PHELOW_EXPECT_COMMIT:-}" ]; then
	[ "$COMMIT" = "$PHELOW_EXPECT_COMMIT" ] || fail "the pieces are of commit $COMMIT, expected $PHELOW_EXPECT_COMMIT"
else
	# No HEAD to compare against (a checkout without git metadata, as the 2026-12-27 source snapshot was):
	# the pieces' own hashes stay the check.
	warn "the checkout at $UPSTREAM has no git metadata: the commit $COMMIT is not checked against a HEAD (set PHELOW_EXPECT_COMMIT to pin it)"
fi
NODE_VERSION="$("$JQ" -r '.node' "$MANIFEST")"

# 附录 B step 2: the piece at the manifest's path $1 ($system there being $2), checked against the
# manifest before it is unpacked anywhere.
checked() {
	local file sha256 size
	read -r file sha256 size < <("$JQ" -r --arg system "${2:-}" "$1 | \"\(.file) \(.sha256) \(.size)\"" "$MANIFEST")
	[ -n "$file" ] && [ "$file" != "null" ] || fail "the manifest has no piece at $1"
	[[ "$file" =~ ^[A-Za-z0-9._-]+\.tar\.gz$ ]] || fail "the manifest names a piece $file"
	[ -f "$PIECES/files/$file" ] || fail "the piece file $file is missing"
	[ "$(wc -c <"$PIECES/files/$file" | tr -d ' ')" = "$size" ] || fail "$file is not $size bytes"
	[ "$(shasum -a 256 "$PIECES/files/$file" | cut -c1-64)" = "$sha256" ] || fail "$file's sha256 is not $sha256"
	echo "$PIECES/files/$file"
}

TARGET="$REPO/payload"
# A failed run leaves the older payload in place: the new one is built in a staging folder and only
# swaps in at the end (see the swap after step 8).
umask 022
STAGE="$(mktemp -d "$REPO/.payload-stage-XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT
OUT="$STAGE/payload"
mkdir -p "$OUT/node/bin" "$OUT/pi-roam" "$STAGE/t-node" "$STAGE/t-roam"

# 附录 B step 3: the interpreter piece, its binary checked against pins.env once more.
NODE_PIECE="$(checked ".pieces.node[\"$PLATFORM\"]")"
tar -xzf "$NODE_PIECE" -C "$STAGE/t-node"
[ -f "$STAGE/t-node/bin/node" ] || fail "the $PLATFORM piece holds no bin/node"
[ -f "$STAGE/t-node/LICENSE" ] || fail "the $PLATFORM piece holds no LICENSE"
[ -f "$STAGE/t-node/bin/esbuild" ] || fail "the $PLATFORM piece holds no bin/esbuild"
PIN_SHA="$(grep '^NODE_BINARY_SHA256=' "$PINS" | head -1 | cut -d= -f2- | tr -d '\r')"
[ -n "$PIN_SHA" ] || fail "pins.env has no NODE_BINARY_SHA256"
ACTUAL_SHA="$(shasum -a 256 "$STAGE/t-node/bin/node" | cut -c1-64)"
[ "$ACTUAL_SHA" = "$PIN_SHA" ] || fail "bin/node's sha256 is $ACTUAL_SHA, pins.env wants $PIN_SHA"
mv "$STAGE/t-node/bin/node" "$OUT/node/bin/node"
mv "$STAGE/t-node/LICENSE" "$OUT/node/LICENSE"

# 附录 B step 4: the core piece.
ROAM_PIECE="$(checked '.pieces["pi-roam"]')"
tar -xzf "$ROAM_PIECE" -C "$STAGE/t-roam"
[ -f "$STAGE/t-roam/node_modules/@earendil-works/pi-roam/dist/pi-roam.js" ] || fail "the pi-roam piece holds no @earendil-works/pi-roam/dist/pi-roam.js"
mv "$STAGE/t-roam/node_modules" "$OUT/pi-roam/node_modules"
MODULES="$OUT/pi-roam/node_modules"

# 附录 B step 5: the piece's pi-env link becomes a real folder of every system's daemon piece.
[ -L "$MODULES/@earendil-works/pi-env/bin" ] || fail "@earendil-works/pi-env/bin is not a link in the piece"
rm "$MODULES/@earendil-works/pi-env/bin"
mkdir -p "$MODULES/@earendil-works/pi-env/bin"
SYSTEM_COUNT=0
for system in $("$JQ" -r '.pieces.piEnv | keys[]' "$MANIFEST"); do
	# shellcheck disable=SC2016 # jq's $system, bound by checked
	PIENV_PIECE="$(checked '.pieces.piEnv[$system]' "$system")"
	tar -xzf "$PIENV_PIECE" -C "$MODULES/@earendil-works/pi-env/bin"
	SYSTEM_COUNT=$((SYSTEM_COUNT + 1))
	DAEMON="$MODULES/@earendil-works/pi-env/bin/pi-env-$system/pi-env"
	[ -f "$DAEMON" ] || [ -f "$DAEMON.exe" ] || fail "the $system piece unpacked no pi-env-$system/pi-env"
done
[ "$SYSTEM_COUNT" -ge 1 ] || fail "the manifest names no pi-env pieces"
[ "$("$JQ" -r '.pieces.piEnv | length' "$MANIFEST")" = "$SYSTEM_COUNT" ] || fail "a pi-env piece unpacked twice or not at all"

# 附录 B step 6: esbuild of the interpreter piece replaces the piece's own; the other platforms'
# @esbuild packages are left out.
for dir in "$MODULES"/@esbuild/*; do
	[ -e "$dir" ] || fail "the pi-roam piece holds no @esbuild packages"
	[ "${dir##*/}" = "$PLATFORM" ] || rm -rf "$dir"
done
[ -d "$MODULES/@esbuild/$PLATFORM" ] || fail "the pi-roam piece holds no @esbuild/$PLATFORM"
[ -f "$MODULES/@esbuild/$PLATFORM/package.json" ] || fail "@esbuild/$PLATFORM holds no package.json"
rm "$MODULES/@esbuild/$PLATFORM/bin/esbuild"
mv "$STAGE/t-node/bin/esbuild" "$MODULES/@esbuild/$PLATFORM/bin/esbuild"

# The distribution's own plugins (D14): the list is BUILTIN_PLUGINS in scripts/lib/builtin-plugins.sh
# (phelow.skin since M2.7, phelow.home the home fork since 2026-12-28). Their repositories are second build
# inputs, read before build.json so the build says which versions it carries; copied in after the trim.
# shellcheck source=lib/builtin-plugins.sh
. "$REPO/scripts/lib/builtin-plugins.sh"
PLUGINS_JSON="$(builtin_plugins_json)"

# 附录 B step 7: which build this is. The build's time is the manifest's (when the pieces channel was
# written, UTC) — the commit's own time is in the upstream's history, not the manifest's.
COMMITTED_AT="$(TZ=UTC stat -f %Sm -t %Y-%m-%dT%H:%M:%SZ "$MANIFEST")"
printf '{ "commit": "%s", "committedAt": "%s", "node": "%s", "plugins": %s }\n' \
	"$SHA" "$COMMITTED_AT" "$NODE_VERSION" "$PLUGINS_JSON" >"$OUT/build.json"

# The copy's manifest: the pieces channel's, verbatim. The copy key is its sha256 (D9).
cp "$MANIFEST" "$OUT/manifest.json"

# ── 瘦身（2026-12-27，用户要 DMG 小）：上游 npm pack 把整个包目录原样塞进来，运行时用不到的占了大半。
# 每条都核实过（见 plan.md「M2.5 瘦身」）：不碰任何 src/（pi-roam/src/web/public 是运行时读的网页资源，
# 砍了启动就炸——第一次就踩了）、pi-roam/plugins/（内置插件源码，现场编译）、node/（解释器自己）。
BEFORE="$(du -sk "$OUT" | cut -f1)"
log_trim() { echo "assemble-payload: trim $1"; }

# 1) daemon 只留本机的（pi-env 的 localDaemon() 按 process.arch 取；deployDaemon 给 SSH 远程机器用——
#    砍了别的系统，SSH 连非 $PLATFORM 机器时部署会失败，这是有意的取舍）
for dir in "$MODULES/@earendil-works/pi-env/bin"/pi-env-*; do
	[ "${dir##*/}" = "pi-env-$PLATFORM" ] || rm -rf "$dir"
done
[ -f "$MODULES/@earendil-works/pi-env/bin/pi-env-$PLATFORM/pi-env" ] || fail "trim dropped the $PLATFORM daemon"
log_trim "pi-env: kept pi-env-$PLATFORM only"

# 2) 类型声明和 source map：编译期/调试用，运行时不加载
find "$OUT/pi-roam" \( -name '*.d.ts' -o -name '*.d.ts.map' -o -name '*.map' \) -type f -delete
log_trim "*.d.ts / *.map"

# 3) docs / test / examples / *.md。**不碰任何 src/**——第一次砍了 pi-roam/src，启动就炸：
#    上游把网页静态资源放在 src/web/public/（运行时 readFile 读 manifest），"src = 源码"这个假设不成立。
#    所有包的 src/ 合计才 14MB，不值得为它冒险。pi-roam/plugins/ 下也一个不碰（内置插件源码，现场编译；
#    唯一例外见 3c 的显式剔除）。**pi-roam/docs/ 也不碰**（2026-12-29，找回 M2.5 砍漏的两样运行时读者）：
#    shipped-docs 按包根 docs/<topic>.md 供 docs 插件的 `pi:<topic>` 官方指南（pi:pi-roam、
#    pi:writing-plugins 等 14 篇），scaffold（pi plugin new）按 docs/recipes/rc-counter/ 读模板。
#    整目录约 3MB，不逐篇挑。
while IFS= read -r -d '' dir; do
	case "$dir" in
	*@earendil-works/pi-roam/plugins/*) continue ;;
	*@earendil-works/pi-roam/docs | *@earendil-works/pi-roam/docs/*) continue ;;
	esac
	rm -rf "$dir"
done < <(find "$OUT/pi-roam/node_modules" -type d \( -name docs -o -name test -o -name tests -o -name examples -o -name example -o -name benchmark -o -name bench \) -print0)
find "$OUT/pi-roam/node_modules" -type f \( -iname '*.md' -o -name 'CHANGELOG*' \) -not -path "*/pi-roam/plugins/*" -not -path "*/pi-roam/docs/*" -delete
log_trim "docs/ test/ *.md (src/, pi-roam/plugins/, pi-roam/docs/ untouched)"

# 3c) 剔除上游 home 与 onboarding 的插件源码（2026-12-28，phelow.home 接管首页；决策见
#     pi-roam-plugins/phelow.home/plan.md D4/D6）。**只删 plugins/ 下的源码，dist/ 的编译契约必须留**：
#     translations 静态 import /v1/home 与 /v1/onboarding 的 messages（plugins/translations/sources.ts:26,77，
#     走 exports 的 import 条件 → dist/plugins/*/contract.js），删了 dist 它构建失败、整个被排除 →
#     界面回退英文。onboarding 硬依赖 pi.home（其 manifest requires），随 home 一起离场；「带我看看」
#     磁贴与 composer 下的导游 chip 随之消失，这是有意的（用户自写 onboarding 另立项）。
rm -rf "$MODULES/@earendil-works/pi-roam/plugins/home" "$MODULES/@earendil-works/pi-roam/plugins/onboarding"
log_trim "upstream home/onboarding sources out (dist/ contracts kept)"
if [ -d "$MODULES/@earendil-works/pi-roam/plugins/home" ] || [ -d "$MODULES/@earendil-works/pi-roam/plugins/onboarding" ]; then
	fail "upstream home/onboarding sources must be gone (phelow.home takes over the home page)"
fi
for must in \
	"$MODULES/@earendil-works/pi-roam/dist/plugins/home/contract.js" \
	"$MODULES/@earendil-works/pi-roam/dist/plugins/home/contract.web.js" \
	"$MODULES/@earendil-works/pi-roam/dist/plugins/onboarding/contract.js" \
	"$MODULES/@earendil-works/pi-roam/dist/plugins/onboarding/contract.web.js"; do
	[ -f "$must" ] || fail "dist contract missing: $must (translations imports it)"
done

# 3b) 断言保护对象还在：内置插件源码、pi-roam 的 src/（含网页静态资源）、dist/src 的编译输出、
#     pi-roam 的 docs/（`pi:<topic>` 官方文档与 scaffold 模板，运行时读）
[ -d "$MODULES/@earendil-works/pi-roam/plugins" ] || fail "trim dropped pi-roam/plugins"
PLUGIN_TS_COUNT="$(find "$MODULES/@earendil-works/pi-roam/plugins" -name '*.ts' -not -name '*.d.ts' | wc -l | tr -d ' ')"
[ "$PLUGIN_TS_COUNT" -gt 100 ] || fail "pi-roam/plugins lost its .ts sources ($PLUGIN_TS_COUNT left)"
for must in docs/pi-roam.md docs/writing-plugins.md docs/target-api.md docs/recipes/rc-counter/plugin.ts; do
	[ -f "$MODULES/@earendil-works/pi-roam/$must" ] || fail "trim dropped pi-roam/$must (the pi:<topic> shipped docs and the scaffold recipe live in pi-roam/docs/)"
done
[ -d "$MODULES/@earendil-works/pi-roam/src/web/public" ] || fail "trim dropped pi-roam/src/web/public (web assets read at runtime)"
[ -f "$MODULES/@earendil-works/pi-roam/dist/src/api/v1/index.js" ] || fail "trim dropped dist/src (compiled output)"

# 4) 断言：运行时入口还在
for must in "$MODULES/@earendil-works/pi-roam/dist/pi-roam.js" "$MODULES/@earendil-works/pi-roam/dist/supervisor.js" \
	"$MODULES/@earendil-works/pi-roam/dist/worker.js" "$MODULES/@esbuild/$PLATFORM/bin/esbuild" "$OUT/node/bin/node"; do
	[ -f "$must" ] || fail "trim dropped $must"
done
AFTER="$(du -sk "$OUT" | cut -f1)"
log_trim "$((BEFORE / 1024)) MB -> $((AFTER / 1024)) MB"

# ── 发行版自带插件（D14，M2.7）：按清单从各自仓库拷进内置插件目录。放在瘦身之后：瘦身本来
# 就不碰 pi-roam/plugins/ 下的东西，拷进来的原样进包（规则见 scripts/lib/builtin-plugins.sh）。
# phelow.home 那一项：上游 home/onboarding 的源码已在 3c 剔除，首页由它接管——它沿上游的身份与目录
# （plugins/home，manifest 名 pi.home；清单项带 :home:pi.home），所以第三方插件依赖的 pi.home 名与契约都对得上。
BUILTIN_SUMMARY=""
builtin_copy_one() {
	local name="$1" src="$2" version="$3" folder="$4" manifest="$5" allow_reserved=""
	local dst="$MODULES/@earendil-works/pi-roam/plugins/$folder"
	# 目标目录和仓库名不同，就是顶替上游内置插件的那一项：允许 manifest 用上游保留的 pi.* 名字。
	[ "$manifest" = "$name" ] || allow_reserved=yes
	builtin_plugin_copy "$src" "$dst"
	builtin_plugin_assert "$dst" "$manifest" "$src" "$allow_reserved"
	BUILTIN_SUMMARY+="$name $version, "
	echo "assemble-payload: built-in plugin $name $version → plugins/$folder (manifest $manifest) from $src ($(du -sk "$dst" | cut -f1) KB)"
}
builtin_each builtin_copy_one
BUILTIN_SUMMARY="${BUILTIN_SUMMARY%, }"

# 附录 B step 8: no link ships.
LINKS="$(cd "$OUT" && find . -type l)"
[ -z "$LINKS" ] || fail "links are not shipped:
$LINKS"

# 最后换入（M2.7）：旧 payload 一直在，到这时才让位。两步 rename 之间没有可被撞上的「没有 payload」的
# 时刻；已经从旧目录跑着的进程（可能是用户在用的 Pi）手里的文件照常，按路径新加载的模块落到新目录里
# ——上游的文件两版一致，只是多了自带插件。
if [ -d "$TARGET" ]; then
	rm -rf "${TARGET}.old"
	mv "$TARGET" "${TARGET}.old"
fi
mv "$OUT" "$TARGET"
rm -rf "${TARGET}.old"
echo "assemble-payload: $TARGET (commit $SHA, $NODE_VERSION, $SYSTEM_COUNT pi-env systems, built-in $BUILTIN_SUMMARY)"

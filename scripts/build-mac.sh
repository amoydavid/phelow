#!/bin/bash
# 一条命令出 Phelow.app + DMG（mygo 版，plan.md §6 M3 第 2 条）：
#   1) payload/ 不在（或 --rebuild-payload）就先装配：scripts/assemble-payload.sh <pieces/ 里最新一天>
#   2) payload 克隆到 mygo/resources/runtime/（APFS clone；先删旧的）
#   3) mygo build -platform darwin/arm64（壳 ad-hoc 签名，DMG lzma）
#   4) DMG 拷到输出目录，命名 Phelow-<版本>.dmg
# 版本的唯一来源是 mygo/mygo.config.ts 的 version（接产品线：0.5.1 Electron → 0.6.0 mygo）。
#
# 用法：scripts/build-mac.sh [--out ~/Desktop] [--rebuild-payload] [--scratch]
#   不签名、不公证（ad-hoc 而已）：分发前的 Developer ID 签名是 M3 另一项，还没做。
#
# --scratch（2026-12-29）：不在 mygo/ 里构建，在它的临时克隆里（APFS clone，秒级、不多占空间）：
#   产物在 .build-scratch/darwin-arm64/，feed 暂存和 DMG 照常。mygo/build/ 里的 Phelow.app 有进程在跑时
#   **必须**用它——那是用户从构建目录启动的 Pi（2026-12-29 就是这样），原地重建会把它脚下的文件换掉，
#   新起的 worker 读不到文件就坏。脚本自己会查：有进程从那里跑、又没给 --scratch，就拒绝。
set -euo pipefail
unset CDPATH

REPO="$(cd "$(dirname "$0")/.." && pwd)"
OUTDIR="$HOME/Desktop"
REBUILD=0
SCRATCH=0
while [ $# -gt 0 ]; do
	case "$1" in
	--out) OUTDIR="$2"; shift 2 ;;
	--rebuild-payload) REBUILD=1; shift ;;
	--scratch) SCRATCH=1; shift ;;
	*) echo "usage: $0 [--out dir] [--rebuild-payload] [--scratch]" >&2; exit 2 ;;
	esac
done

fail() { echo "build-mac: $*" >&2; exit 1; }

# 运行中的 Pi 的保护（见文件头的 --scratch）：有进程从 mygo/build 的 Phelow.app 里跑，就不动那个目录。
LIVE_APP="$REPO/mygo/build/darwin-arm64/Phelow.app"
if [ "$SCRATCH" != 1 ] && pgrep -f "$LIVE_APP/" >/dev/null 2>&1; then
	fail "有进程正从 ${LIVE_APP} 运行（用户的 Pi？）——原地重建会换掉它脚下的文件。
  退出那个 app 再跑，或加 --scratch 在克隆里构建（产物在 .build-scratch/，发布脚本自己认）"
fi

MYGO="$(command -v mygo || true)"
[ -n "$MYGO" ] && [ -x "$MYGO" ] || MYGO="$HOME/go/bin/mygo"
[ -x "$MYGO" ] || fail "mygo CLI 不在 PATH 也不在 ~/go/bin（go install github.com/egoist/mygo/cmd/mygo@<go.mod 里的版本>）"
command -v go >/dev/null 2>&1 || fail "go 不在 PATH"

VERSION="$(sed -n 's/^[[:space:]]*version:[[:space:]]*"\([^"]*\)".*$/\1/p' "$REPO/mygo/mygo.config.ts" | head -1)"
[ -n "$VERSION" ] || fail "mygo/mygo.config.ts 里读不到 version"

if [ "$REBUILD" = 1 ] || [ ! -f "$REPO/payload/manifest.json" ]; then
	PIECES="$(ls -d "$REPO"/pieces/*/ 2>/dev/null | sort | tail -1)"
	[ -n "$PIECES" ] || fail "pieces/ 里没有可用的 pieces（先跑 scripts/build-pieces.sh）"
	"$REPO/scripts/assemble-payload.sh" "${PIECES%/}"
fi

echo "build-mac: Phelow $VERSION"
rm -rf "$REPO/mygo/resources/runtime"
mkdir -p "$REPO/mygo/resources"
cp -cR "$REPO/payload" "$REPO/mygo/resources/runtime"

if [ "$SCRATCH" = 1 ]; then
	# 仓库的克隆根，布局和仓库一样：mygo.config.ts 的 updates.changelog 是相对 mygo/ 的 ../CHANGELOG.md，
	# 所以 CHANGELOG.md 也得在克隆里、放在 mygo/ 的上一级（第一次就漏了它，mygo 读 release notes 时失败）。
	# cp -c 是 APFS clone：同一卷上秒级、不占双份空间。mygo/build 不拷——那里面可能是运行中的 app。
	SRC="$REPO/.build-scratch/src"
	rm -rf "$REPO/.build-scratch"
	mkdir -p "$SRC/mygo"
	cp -c "$REPO/CHANGELOG.md" "$SRC/CHANGELOG.md"
	for entry in "$REPO"/mygo/* "$REPO"/mygo/.[!.]*; do
		[ -e "$entry" ] || continue
		case "$entry" in */build) continue ;; esac
		cp -cR "$entry" "$SRC/mygo/"
	done
	echo "build-mac: --scratch：在 $SRC/mygo 里构建"
	( cd "$SRC/mygo" && "$MYGO" build -platform darwin/arm64 )
	BUILD="$SRC/mygo/build/darwin-arm64"
else
	( cd "$REPO/mygo" && "$MYGO" build -platform darwin/arm64 )
	BUILD="$REPO/mygo/build/darwin-arm64"
fi
APP="$BUILD/Phelow.app"
[ -d "$APP" ] || fail "mygo build 没有产出 $APP"
GOT="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$APP/Contents/Info.plist" 2>/dev/null || true)"
[ "$GOT" = "$VERSION" ] || fail "打出来的 .app 版本是 '${GOT}'，配置写的是 '${VERSION}'"

# 本地化（0.12.0 起）：infoPlist（CFBundleLocalizations）+ resources/zh-Hans.lproj 由 mygo 原生打包，
# 不再后处理（后处理会弄坏更新归档的签名）。确认两处都在：
[ -d "$APP/Contents/Resources/zh-Hans.lproj" ] || fail "包里缺 zh-Hans.lproj（本地化没进包）"
/usr/libexec/PlistBuddy -c 'Print :CFBundleLocalizations:0' "$APP/Contents/Info.plist" >/dev/null 2>&1 \
	|| fail "Info.plist 缺 CFBundleLocalizations"

# 自动更新的归档与 manifest（mygo build 签名产出）拷到 feed/ 暂存：发布 = 把这个目录推到 updates.url
# 的 HTTPS 目录（rclone/scp 都行；manifest 最后传，应用永远看不到缺文件的 manifest）。
FEED="$REPO/feed"
mkdir -p "$FEED"
for f in "$BUILD"/phelow-"$VERSION"-darwin-arm64.tar.gz "$BUILD"/update-darwin-arm64.json \
	"$BUILD"/phelow-*"-to-"*.delta "$BUILD"/SHA256SUMS; do
	[ -e "$f" ] && cp -c "$f" "$FEED/" || true
done
ls "$FEED" | grep -q "update-darwin-arm64.json" \
	&& echo "build-mac: feed 文件已暂存 ${FEED}（发布时 manifest 最后上传）" \
	|| echo "build-mac: （无更新归档——未配 updates.privateKey 或 MYGO_UPDATER_PRIVATE_KEY）"

# DMG：mygo 自己产（lzma，60M 级，已含本地化与更新签名），拷到输出目录即可。
DMG="$(ls -t "$BUILD"/phelow-*-arm64.dmg 2>/dev/null | head -1)"
[ -n "$DMG" ] && [ -f "$DMG" ] || fail "mygo build 没有产出 DMG"
mkdir -p "$OUTDIR"
OUT="$OUTDIR/Phelow-$VERSION.dmg"
rm -f "$OUT"
cp "$DMG" "$OUT"
echo "build-mac: $OUT ($(du -h "$OUT" | cut -f1))；.app $(du -sh "$APP" | cut -f1)（${APP}）"

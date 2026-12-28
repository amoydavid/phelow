#!/bin/bash
# 发布 GitHub Release（一次性 gh 登录后可用；后续版本重复此脚本即可）：
#   gh auth login                       # 一次（浏览器授权）
#   scripts/publish-release.sh          # 把当前版本的归档 + manifest 传到 release 并发布
#
# 应用检查的是 releases/latest/download/update-darwin-arm64.json，
# 所以 release 必须：tag = v<版本>、非 draft、标记为 latest。
set -euo pipefail
REPO="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(sed -n 's/^[[:space:]]*version:[[:space:]]*"\([^"]*\)".*$/\1/p' "$REPO/mygo/mygo.config.ts" | head -1)"
# 产物目录：默认 mygo/build/darwin-arm64；build-mac.sh --scratch 出的包在 .build-scratch/ 下，用
# PHELOW_BUILD_DIR 指过来（同一份产物的三个文件要在一起：归档、manifest、DMG）。
BUILD="${PHELOW_BUILD_DIR:-$REPO/mygo/build/darwin-arm64}"
[ -f "$BUILD/phelow-$VERSION-darwin-arm64.tar.gz" ] || { echo "publish-release: $BUILD 里没有 phelow-$VERSION-darwin-arm64.tar.gz（先出包，或设 PHELOW_BUILD_DIR）" >&2; exit 1; }
TAG="v$VERSION"
NOTES="$(mktemp)"; trap 'rm -f "$NOTES"' EXIT
awk -v pat="^## \\[$VERSION\\]" 'index($0, "## [") && $0 ~ pat {on=1; next} /^## \[/ && on {exit} on {print}' \
	"$REPO/CHANGELOG.md" > "$NOTES"
# 增量包：mygo 产出的更新清单把「从 0.12.0/0.13.0/0.14.0 升上来」的 delta 指向本 release 的下载地址，资产名
# 要和清单一致。0.12.0–0.14.0 的 release 都没传它们，更新器只能退回整包（2026-12-29 补上）。
DELTAS=()
for f in "$BUILD"/phelow-*"-to-"*.delta; do
	[ -e "$f" ] && DELTAS+=("$f")
done
gh release create "$TAG" --draft --title "Phelow $VERSION" --notes-file "$NOTES" \
	"$BUILD/phelow-$VERSION-darwin-arm64.tar.gz" \
	"$BUILD/update-darwin-arm64.json" \
	"$BUILD/phelow-$VERSION-arm64.dmg" \
	${DELTAS[@]+"${DELTAS[@]}"}
gh release edit "$TAG" --draft=false --latest
echo "publish-release: $TAG 已发布（应用将自动看到本次更新）"

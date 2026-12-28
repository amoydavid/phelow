#!/bin/bash
# 发布 GitHub Release（一次性 gh 登录后可用；后续版本重复此脚本即可）：
#   gh auth login                       # 一次（浏览器授权）
#   scripts/publish-release.sh          # 把当前版本的归档 + manifest 传到 release 并发布
#
# 应用检查的是 releases/latest/download/update-darwin-arm64.json，
# 所以 release 必须：tag = v<版本>、非 draft、标记为 latest。
set -euo pipefail
VERSION="$(sed -n 's/^[[:space:]]*version:[[:space:]]*"\([^"]*\)".*$/\1/p' "$(dirname "$0")/../mygo/mygo.config.ts" | head -1)"
BUILD="$(dirname "$0")/../mygo/build/darwin-arm64"
TAG="v$VERSION"
NOTES="$(mktemp)"; trap 'rm -f "$NOTES"' EXIT
awk -v pat="^## \\[$VERSION\\]" 'index($0, "## [") && $0 ~ pat {on=1; next} /^## \[/ && on {exit} on {print}' \
	"$(dirname "$0")/../CHANGELOG.md" > "$NOTES"
gh release create "$TAG" --draft --title "Phelow $VERSION" --notes-file "$NOTES" \
	"$BUILD/phelow-$VERSION-darwin-arm64.tar.gz" \
	"$BUILD/update-darwin-arm64.json" \
	"$BUILD/phelow-$VERSION-arm64.dmg"
gh release edit "$TAG" --draft=false --latest
echo "publish-release: $TAG 已发布（应用将自动看到本次更新）"

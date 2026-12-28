#!/bin/bash
# 从品牌几何再生成壳的图标（M3 #1）。品牌源：media-desk/assets/brand 的 phelow-mark.svg
# （双竖笔 18×57 r8，skewX(-16)）；渲染由 Go 生成器 icons/gen 做——不用 ImageMagick：
# 它的 SVG 渲染器在组合变换里会静默丢 skewX（2026-12-28 实测，图标被画成直的）。
# 产物（全部提交进仓库，品牌几何变了才跑）：
#   icons/Phelow.icns           应用图标：深绿渐变圆角方 + 居中的绿色双竖笔
#   icons/tray-running.png      托盘模板 @2x 32×32：双笔实 + 状态点实心（黑+alpha）
#   icons/tray-stopped.png      同上，已停止：双笔 40%、状态点空心
# 依赖：go（渲染 + iconset）、iconutil（系统自带，.icns 封装）。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
PROJ="$(dirname "$HERE")"
TMP="$(mktemp -d /tmp/phelow-icons.XXXXXX)"
trap 'rm -rf "$TMP"' EXIT

( cd "$PROJ" && go run ./icons/gen -out "$TMP" )

mkdir -p "$TMP/AppIcon.iconset"
for s in 16 32 64 128 256; do
	magick "$TMP/app-icon-1024.png" -resize ${s}x${s} "$TMP/AppIcon.iconset/icon_${s}x${s}.png" 2>/dev/null ||
		sips -s format png --resampleWidth "$s" "$TMP/app-icon-1024.png" --out "$TMP/AppIcon.iconset/icon_${s}x${s}.png" >/dev/null
	magick "$TMP/app-icon-1024.png" -resize $((s * 2))x$((s * 2)) "$TMP/AppIcon.iconset/icon_${s}x${s}@2x.png" 2>/dev/null ||
		sips -s format png --resampleWidth $((s * 2)) "$TMP/app-icon-1024.png" --out "$TMP/AppIcon.iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$TMP/AppIcon.iconset" -o "$HERE/Phelow.icns"
cp "$TMP/tray-running.png" "$TMP/tray-stopped.png" "$HERE/"
echo "icons: $HERE/Phelow.icns tray-running.png tray-stopped.png"

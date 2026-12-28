// icons 的生成器（M3 #1）：不依赖任何 SVG 渲染器，圆角矩形 + 斜切自己算，像素级可控。
// 背景：ImageMagick 的 MSVG 在组合变换里会静默丢掉 skewX（2026-12-28 实测：应用图标的竖笔被画成直的），
// 所以渲染这一步用 Go 自己做；icns 的封装仍交给 iconutil（icons/make.sh）。
//
// 几何来自品牌的 phelow-mark.svg（media-desk/assets/brand）：两根圆角竖条（18×57，r=8，x=8/34），
// 经 translate(24,9) skewX(-16)——tan16°≈0.2867。配色 = 设计语言主色（DESIGN.md §4.3/D1）：
// 靛蓝 #4f46e5，标志渐变 #4f46e5 → #9333ea（只留在标志上）；界面强调色是平的靛蓝。
// mark 的内容包围盒（变换后）是 (8.774,33)-(69.118,90)，代码里以它的中心做定位。
//
// 用法（在 mygo/ 下）：go run ./icons/gen -out icons
package main

import (
	"bufio"
	"flag"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const tan16 = 0.286745 // tan(16°)，skewX(-16) 的每单位下移的左偏量

// markLocal 把目标画布上的点 (px,py) 映射回 mark 的本地坐标（竖条的原始矩形系）。
// 变换链（正向）：local → translate(24,9) → skewX(-16) → mark bbox → translate(-8.774,-33)
// → scale(k) → translate(ox,oy) → 画布。这里从画布往回走。
func markLocal(px, py, ox, oy, k float64) (float64, float64) {
	vx := (px-ox)/k + 8.774 // mark viewBox 坐标
	vy := (py-oy)/k + 33
	y := vy - 9            // 逆 translate(24,9)
	x := vx - 24 + y*tan16 // 逆 skewX(-16)：x = x' - y*tan(-16)
	return x, y
}

// barSDF 是圆角矩形（中心 cx，宽 w 高 h，圆角 r）的有符号距离；≤0 在形内。
func barSDF(px, py, cx, cy, hw, hh, r float64) float64 {
	dx := math.Abs(px-cx) - (hw - r)
	dy := math.Abs(py-cy) - (hh - r)
	ax, ay := math.Max(dx, 0), math.Max(dy, 0)
	return math.Hypot(ax, ay) + math.Min(math.Max(dx, dy), 0) - r
}

// inBars 报本地点是否落在某根竖条里（18×57，r=8，两根中心 x=17/43，y 中心 52.5）。
func inBars(x, y float64) bool {
	return barSDF(x, y, 17, 52.5, 9, 28.5, 8) <= 0 || barSDF(x, y, 43, 52.5, 9, 28.5, 8) <= 0
}

// coverageBars 是画布点 (px,py) 处竖笔的覆盖率（SS×SS 超采样）。
func coverageBars(px, py, ox, oy, k float64, ss int) float64 {
	hit := 0
	for sy := 0; sy < ss; sy++ {
		for sx := 0; sx < ss; sx++ {
			x, y := markLocal(px+(float64(sx)+0.5)/float64(ss), py+(float64(sy)+0.5)/float64(ss), ox, oy, k)
			if inBars(x, y) {
				hit++
			}
		}
	}
	return float64(hit) / float64(ss*ss)
}

// plateCoverage 是应用图标底板的覆盖率（1024 圆角方，rx 228）。
func plateCoverage(px, py, size, rx float64, ss int) float64 {
	hw, hh := size/2, size/2
	hit := 0
	for sy := 0; sy < ss; sy++ {
		for sx := 0; sx < ss; sx++ {
			x := px + (float64(sx)+0.5)/float64(ss) - hw
			y := py + (float64(sy)+0.5)/float64(ss) - hh
			if barSDF(x, y, 0, 0, hw, hh, rx) <= 0 {
				hit++
			}
		}
	}
	return float64(hit) / float64(ss*ss)
}

// mix 是 a 上叠 b（两者都是 0..1 覆盖率）。
func mix(a, b float64) float64 { return a + b - a*b }

func writePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	if err := png.Encode(w, img); err != nil {
		return err
	}
	return w.Flush()
}

func main() {
	out := flag.String("out", "icons", "输出目录")
	flag.Parse()

	// ── 应用图标：1024，深绿渐变圆角方（rx 228 ≈ Apple 惯用 22.3%），绿双竖笔居中偏上 ──
	const S = 1024
	const K = 8.8          // 竖笔高 57*K ≈ 502px
	ox := 512 - 8.8*30.172 // 30.172 = bbox 中心 x 38.946 - 8.774
	oy := 500 - 8.8*28.5   // 28.5 = bbox 中心 y 61.5 - 33
	img := image.NewNRGBA(image.Rect(0, 0, S, S))
	const ss = 4
	for y := 0; y < S; y++ {
		for x := 0; x < S; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			plate := plateCoverage(px, py, S, 228, ss)
			if plate == 0 {
				continue
			}
			bars := coverageBars(px, py, ox, oy, K, ss)
			// 底板渐变 #4F46E5（左上）→ #9333EA（右下，135°）；竖笔白（D17：配色统一到设计语言靛紫）
			t := (px/S + py/S) / 2
			br := lerp(0x4F, 0x93, t)
			bg := lerp(0x46, 0x33, t)
			bb := lerp(0xE5, 0xEA, t)
			i := (y*S + x) * 4
			img.Pix[i+0] = uint8(lerp(br, 0xFF, bars) + 0.5)
			img.Pix[i+1] = uint8(lerp(bg, 0xFF, bars) + 0.5)
			img.Pix[i+2] = uint8(lerp(bb, 0xFF, bars) + 0.5)
			img.Pix[i+3] = uint8(plate*255 + 0.5)
		}
	}
	if err := writePNG(filepath.Join(*out, "app-icon-1024.png"), img); err != nil {
		fail(err)
	}

	// ── 托盘模板：32×32（=16pt @2x），黑 + alpha；运行实心+实点，停止 40%+空心点 ──
	writeTray(filepath.Join(*out, "tray-running.png"), 1.0, true)
	writeTray(filepath.Join(*out, "tray-stopped.png"), 0.40, false)
}

func writeTray(path string, barsAlpha float64, dotFull bool) {
	const S, K = 32.0, 0.28 // 竖笔高 ≈16px
	ox := 10.5 - K*30.172
	oy := 10.5 - K*28.5
	const dotX, dotY, dotR, dotInner = 26.6, 26.6, 4.3, 2.6
	img := image.NewNRGBA(image.Rect(0, 0, int(S), int(S)))
	const ss = 8
	for y := 0; y < int(S); y++ {
		for x := 0; x < int(S); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			bars := coverageBars(px, py, ox, oy, K, ss) * barsAlpha
			dot := 0.0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					dx := px + (float64(sx)+0.5)/ss - dotX
					dy := py + (float64(sy)+0.5)/ss - dotY
					d := math.Hypot(dx, dy)
					if dotFull && d <= dotR {
						dot++
					}
					if !dotFull && d <= dotR && d >= dotInner {
						dot++
					}
				}
			}
			dot /= ss * ss
			a := math.Min(mix(bars, dot), 1.0)
			if a <= 0 {
				continue
			}
			i := (y*int(S) + x) * 4
			img.Pix[i+3] = uint8(a*255 + 0.5) // 黑（模板图只看 alpha）
		}
	}
	if err := writePNG(path, img); err != nil {
		fail(err)
	}
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func fail(err error) {
	println("gen:", err.Error())
	os.Exit(1)
}

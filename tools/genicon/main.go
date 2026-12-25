package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
)

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

type rgb struct{ r, g, b float64 }

func lerpRGB(a, b rgb, t float64) rgb {
	t = clamp01(t)
	return rgb{lerp(a.r, b.r, t), lerp(a.g, b.g, t), lerp(a.b, b.b, t)}
}

func blendOver(dst color.NRGBA, sr, sg, sb, sa float64) color.NRGBA {
	if sa <= 0 {
		return dst
	}
	dr := float64(dst.R) / 255
	dg := float64(dst.G) / 255
	db := float64(dst.B) / 255
	da := float64(dst.A) / 255

	oa := sa + da*(1-sa)
	if oa <= 0 {
		return color.NRGBA{}
	}
	or := (sr*sa + dr*da*(1-sa)) / oa
	og := (sg*sa + dg*da*(1-sa)) / oa
	ob := (sb*sa + db*da*(1-sa)) / oa
	return color.NRGBA{
		R: uint8(clamp01(or)*255 + 0.5),
		G: uint8(clamp01(og)*255 + 0.5),
		B: uint8(clamp01(ob)*255 + 0.5),
		A: uint8(clamp01(oa)*255 + 0.5),
	}
}

// distToSegment returns distance from point (px,py) to line segment (ax,ay)-(bx,by).
func distToSegment(px, py, ax, ay, bx, by float64) float64 {
	abx, aby := bx-ax, by-ay
	l2 := abx*abx + aby*aby
	if l2 == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := clamp01(((px-ax)*abx + (py-ay)*aby) / l2)
	return math.Hypot(px-(ax+t*abx), py-(ay+t*aby))
}

// squircleSDF returns signed distance (negative inside) for a rounded superellipse badge.
func squircleSDF(px, py, cx, cy, half, n float64) float64 {
	dx := math.Abs(px-cx) / half
	dy := math.Abs(py-cy) / half
	return (math.Pow(math.Pow(dx, n)+math.Pow(dy, n), 1.0/n) - 1.0) * half
}

func renderMaster(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	crimson := rgb{0xFF / 255.0, 0x63 / 255.0, 0x63 / 255.0}
	indigo := rgb{0x63 / 255.0, 0x66 / 255.0, 0xF1 / 255.0}
	emerald := rgb{0x3E / 255.0, 0xCF / 255.0, 0x8E / 255.0}
	bgTop := rgb{0x15 / 255.0, 0x18 / 255.0, 0x24 / 255.0}
	bgBot := rgb{0x07 / 255.0, 0x08 / 255.0, 0x0C / 255.0}

	// Normalized 0..1 coordinates for the Warp-Link "W" monogram.
	// Five crisp vertices forming two interlocking warp V-arcs with a raised center peak.
	type pt struct{ x, y float64 }
	wPts := []pt{
		{0.20, 0.30},
		{0.34, 0.71},
		{0.50, 0.44},
		{0.66, 0.71},
		{0.80, 0.30},
	}
	strokeR := 0.062

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// 2x2 sub-pixel supersampling per pixel (called on 512px = crisp 1024px effective)
			var sr, sg, sb, sa float64
			for sy := 0; sy < 2; sy++ {
				for sx := 0; sx < 2; sx++ {
					u := (float64(x) + (float64(sx)+0.5)*0.5) / float64(size)
					v := (float64(y) + (float64(sy)+0.5)*0.5) / float64(size)

					sd := squircleSDF(u, v, 0.5, 0.5, 0.46, 4.2)
					if sd > 0.012 {
						continue
					}
					// Anti-aliased badge alpha
					badgeA := clamp01(0.5 - sd/0.006)
					bg := lerpRGB(bgTop, bgBot, clamp01(v*1.15-0.05))
					c := blendOver(color.NRGBA{}, bg.r, bg.g, bg.b, badgeA)

					// Subtle inner aurora wash
					g1 := math.Exp(-math.Pow(math.Hypot(u-0.25, v-0.28)/0.38, 2))
					c = blendOver(c, crimson.r, crimson.g, crimson.b, g1*0.24*badgeA)
					g2 := math.Exp(-math.Pow(math.Hypot(u-0.76, v-0.72)/0.40, 2))
					c = blendOver(c, emerald.r, emerald.g, emerald.b, g2*0.22*badgeA)

					// Subtle orbital warp ring
					ringD := math.Abs(math.Hypot(u-0.5, v-0.5) - 0.345)
					ringA := clamp01(1.0-ringD/0.012) * 0.14 * badgeA
					c = blendOver(c, 1, 1, 1, ringA)

					// Glass edge highlight
					edgeD := math.Abs(sd + 0.008)
					edgeA := clamp01(1.0-edgeD/0.010) * (0.28 + 0.16*(1.0-v)) * badgeA
					c = blendOver(c, 1, 1, 1, edgeA)

					// Top specular glass sheen
					sheen := math.Exp(-math.Pow((v-0.14)/0.14, 2)) * (1.0 - math.Abs(u-0.5)*1.4)
					if sheen > 0 {
						c = blendOver(c, 1, 1, 1, sheen*0.09*badgeA)
					}

					// Distance to W monogram polyline
					minD := 9.0
					for i := 0; i < len(wPts)-1; i++ {
						d := distToSegment(u, v, wPts[i].x, wPts[i].y, wPts[i+1].x, wPts[i+1].y)
						if d < minD {
							minD = d
						}
					}

					// Signature Crimson -> Indigo -> Emerald horizontal gradient
					gradT := clamp01((u - 0.18) / 0.64)
					var wCol rgb
					if gradT < 0.5 {
						wCol = lerpRGB(crimson, indigo, gradT*2)
					} else {
						wCol = lerpRGB(indigo, emerald, (gradT-0.5)*2)
					}

					// Outer glow around the W stroke
					glow := math.Exp(-math.Pow(math.Max(0, minD-strokeR*0.6)/0.075, 2))
					c = blendOver(c, wCol.r, wCol.g, wCol.b, glow*0.42*badgeA)

					// Solid anti-aliased W stroke
					strokeA := clamp01((strokeR-minD)/0.007 + 0.5)
					if strokeA > 0 {
						// Inner subtle white highlight on upper bevel
						hi := clamp01(1.0 - minD/(strokeR*0.55))
						cr := lerp(wCol.r, 1.0, hi*0.18)
						cg := lerp(wCol.g, 1.0, hi*0.18)
						cb := lerp(wCol.b, 1.0, hi*0.18)
						c = blendOver(c, cr, cg, cb, strokeA*badgeA)
					}

					// Central link spark node at peak (0.50, 0.44)
					sparkD := math.Hypot(u-0.50, v-0.30)
					sparkGlow := math.Exp(-math.Pow(sparkD/0.065, 2))
					c = blendOver(c, 1, 1, 1, sparkGlow*0.45*badgeA)
					sparkCore := clamp01((0.030-sparkD)/0.005 + 0.5)
					c = blendOver(c, 1, 1, 1, sparkCore*badgeA)

					a := float64(c.A) / 255
					sr += (float64(c.R) / 255) * a
					sg += (float64(c.G) / 255) * a
					sb += (float64(c.B) / 255) * a
					sa += a
				}
			}
			sa *= 0.25
			if sa > 0 {
				img.SetNRGBA(x, y, color.NRGBA{
					R: uint8(clamp01((sr*0.25)/sa)*255 + 0.5),
					G: uint8(clamp01((sg*0.25)/sa)*255 + 0.5),
					B: uint8(clamp01((sb*0.25)/sa)*255 + 0.5),
					A: uint8(clamp01(sa)*255 + 0.5),
				})
			}
		}
	}
	return img
}

// downsampleBox averages src into a dstSize x dstSize NRGBA image with premultiplied alpha.
func downsampleBox(src *image.NRGBA, dstSize int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	scaleX := float64(sw) / float64(dstSize)
	scaleY := float64(sh) / float64(dstSize)
	for dy := 0; dy < dstSize; dy++ {
		y0 := int(math.Floor(float64(dy) * scaleY))
		y1 := int(math.Ceil(float64(dy+1) * scaleY))
		if y1 > sh {
			y1 = sh
		}
		for dx := 0; dx < dstSize; dx++ {
			x0 := int(math.Floor(float64(dx) * scaleX))
			x1 := int(math.Ceil(float64(dx+1) * scaleX))
			if x1 > sw {
				x1 = sw
			}
			var r, g, b, a, cnt float64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					p := src.NRGBAAt(sx, sy)
					pa := float64(p.A) / 255
					r += (float64(p.R) / 255) * pa
					g += (float64(p.G) / 255) * pa
					b += (float64(p.B) / 255) * pa
					a += pa
					cnt++
				}
			}
			if cnt > 0 && a > 0 {
				oa := a / cnt
				dst.SetNRGBA(dx, dy, color.NRGBA{
					R: uint8(clamp01((r/cnt)/oa)*255 + 0.5),
					G: uint8(clamp01((g/cnt)/oa)*255 + 0.5),
					B: uint8(clamp01((b/cnt)/oa)*255 + 0.5),
					A: uint8(clamp01(oa)*255 + 0.5),
				})
			}
		}
	}
	return dst
}

func main() {
	outDir := filepath.Join("..", "..", "cmd", "warplink-desktop")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}

	master := renderMaster(512)

	// Save crisp 64x64 PNG for Wails window & system tray.
	icon64 := downsampleBox(master, 64)
	pngPath := filepath.Join(outDir, "icon_64.png")
	pf, err := os.Create(pngPath)
	if err != nil {
		panic(err)
	}
	if err := png.Encode(pf, icon64); err != nil {
		pf.Close()
		panic(err)
	}
	_ = pf.Close()

	// Build multi-resolution Windows icon (256, 64, 48, 32, 16) + PerMonitorV2 DPI manifest.
	sizes := []int{256, 64, 48, 32, 16}
	imgs := make([]image.Image, len(sizes))
	for i, s := range sizes {
		imgs[i] = downsampleBox(master, s)
	}
	icon, err := winres.NewIconFromImages(imgs)
	if err != nil {
		panic(err)
	}

	rs := winres.ResourceSet{}
	if err := rs.SetIcon(winres.Name("APPICON"), icon); err != nil {
		panic(err)
	}
	rs.SetManifest(winres.AppManifest{
		DPIAwareness: winres.DPIPerMonitorV2,
	})

	sysoPath := filepath.Join(outDir, "rsrc_windows_amd64.syso")
	sf, err := os.Create(sysoPath)
	if err != nil {
		panic(err)
	}
	if err := rs.WriteObject(sf, winres.ArchAMD64); err != nil {
		sf.Close()
		panic(err)
	}
	_ = sf.Close()

	fmt.Printf("Generated %s and %s\n", pngPath, sysoPath)
}

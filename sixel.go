package golang

import (
	"fmt"
	"image"
	"strings"
)

// Sixel graphics output: a terminal that speaks Sixel (foot, mlterm,
// WezTerm, kitty with graphics passthrough off, ...) can display a
// real raster image instead of the half-block approximation. The
// encoder below quantizes to the xterm 256-color palette (the 6x6x6
// color cube, indices 16..231, plus 24 grays, 232..255; the theme
// dependent system colors 0..15 are never used) and emits one pass
// per palette color per 6-row band, which is the standard Sixel
// layout: within a band pass, bit r of a character lights row r of
// the band in the currently selected palette color.
//
// Lines are split so each band is its own string: the first line
// starts with the DCS introducer (ESC P q) followed by all palette
// definitions, later lines start with '-' (new band), and the last
// line ends with ST (ESC \). Callers print the lines joined with
// newlines, which terminals accept inside the DCS string. ok is
// false for a missing/empty image or a non-positive width.

const maxSixelHeight = 600 // pixels; bounds worst-case output size

var sixelCubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// sixelPaletteRGB returns the 0..255 RGB components of an xterm
// 256-color palette index >= 16.
func sixelPaletteRGB(idx int) (int, int, int) {
	if idx < 232 {
		n := idx - 16
		return sixelCubeLevels[n/36], sixelCubeLevels[(n/6)%6], sixelCubeLevels[n%6]
	}
	g := 8 + 10*(idx-232)
	return g, g, g
}

// sixelPercent converts a 0..255 component to the 0..100 scale that
// Sixel palette definitions use.
func sixelPercent(v int) int {
	return (v*100 + 127) / 255
}

func sixelAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sixelDist2(r, g, b, pr, pg, pb int) int {
	dr, dg, db := r-pr, g-pg, b-pb
	return dr*dr + dg*dg + db*db
}

// nearestXterm256 returns the palette index (16..255) nearest to the
// given 0..255 RGB color. The cube candidate is exact because the
// squared error separates per channel, so the nearest level per
// channel gives the nearest cube color; the 24 grays are scanned
// directly.
func nearestXterm256(r, g, b int) int {
	nearestLevel := func(v int) int {
		best, bestD := 0, sixelAbs(v-sixelCubeLevels[0])
		for i := 1; i < len(sixelCubeLevels); i++ {
			if d := sixelAbs(v - sixelCubeLevels[i]); d < bestD {
				best, bestD = i, d
			}
		}
		return best
	}
	ri, gi, bi := nearestLevel(r), nearestLevel(g), nearestLevel(b)
	best := 16 + 36*ri + 6*gi + bi
	bestD := sixelDist2(r, g, b, sixelCubeLevels[ri], sixelCubeLevels[gi], sixelCubeLevels[bi])
	for i := 0; i < 24; i++ {
		gv := 8 + 10*i
		if d := sixelDist2(r, g, b, gv, gv, gv); d < bestD {
			best, bestD = 232+i, d
		}
	}
	return best
}

// sixelLines encodes img as Sixel data lines at most width pixels
// wide. The image is scaled down (never up) preserving aspect ratio,
// with the height capped at maxSixelHeight pixels. Pixels that are
// less than half opaque are transparent (no band bits set).
func sixelLines(img image.Image, width int) ([]string, bool) {
	if img == nil || width <= 0 {
		return nil, false
	}
	b := img.Bounds()
	imgW, imgH := b.Dx(), b.Dy()
	if imgW <= 0 || imgH <= 0 {
		return nil, false
	}
	outW := width
	if imgW < outW {
		outW = imgW
	}
	outH := imgH * outW / imgW
	if outH < 1 {
		outH = 1
	}
	if outH > maxSixelHeight {
		outH = maxSixelHeight
		outW = imgW * outH / imgH
		if outW < 1 {
			outW = 1
		}
		if outW > width {
			outW = width
		}
	}

	// Quantize the scaled image to palette indices (-1 = transparent),
	// remembering palette order by first appearance.
	pix := make([]int32, outW*outH)
	var order []int
	var seen [256]bool
	for y := 0; y < outH; y++ {
		sy := b.Min.Y + y*imgH/outH
		if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		for x := 0; x < outW; x++ {
			sx := b.Min.X + x*imgW/outW
			if sx >= b.Max.X {
				sx = b.Max.X - 1
			}
			// RGBA() returns premultiplied 16-bit components.
			r, g, bl, a := img.At(sx, sy).RGBA()
			if a < 0x8000 {
				pix[y*outW+x] = -1
				continue
			}
			if a < 0xffff {
				r = uint32(uint64(r) * 0xffff / uint64(a))
				g = uint32(uint64(g) * 0xffff / uint64(a))
				bl = uint32(uint64(bl) * 0xffff / uint64(a))
			}
			idx := nearestXterm256(int(r>>8), int(g>>8), int(bl>>8))
			pix[y*outW+x] = int32(idx)
			if !seen[idx] {
				seen[idx] = true
				order = append(order, idx)
			}
		}
	}
	if len(order) == 0 {
		// Fully transparent image: keep the DCS well-formed with one
		// all-clear pass per band (black is never drawn).
		order = append(order, 16)
		seen[16] = true
	}

	var defs strings.Builder
	for _, idx := range order {
		pr, pg, pb := sixelPaletteRGB(idx)
		fmt.Fprintf(&defs, "#%d;2;%d;%d;%d", idx, sixelPercent(pr), sixelPercent(pg), sixelPercent(pb))
	}

	bands := (outH + 5) / 6
	lines := make([]string, 0, bands)
	for band := 0; band < bands; band++ {
		var sb strings.Builder
		if band == 0 {
			sb.WriteString("\x1bPq")
			sb.WriteString(defs.String())
		} else {
			sb.WriteByte('-')
		}
		// Colors present in this band, in first-appearance order.
		var bandOrder []int
		var inBand [256]bool
		for row := 0; row < 6; row++ {
			y := band*6 + row
			if y >= outH {
				break
			}
			for x := 0; x < outW; x++ {
				if c := pix[y*outW+x]; c >= 0 && !inBand[c] {
					inBand[c] = true
					bandOrder = append(bandOrder, int(c))
				}
			}
		}
		if len(bandOrder) == 0 {
			bandOrder = []int{16}
		}
		for _, c := range bandOrder {
			fmt.Fprintf(&sb, "#%d", c)
			runChar := byte(0)
			runLen := 0
			flushRun := func() {
				if runLen >= 4 {
					fmt.Fprintf(&sb, "!%d%c", runLen, runChar)
				} else {
					for ; runLen > 0; runLen-- {
						sb.WriteByte(runChar)
					}
				}
			}
			for x := 0; x < outW; x++ {
				bits := 0
				for row := 0; row < 6; row++ {
					y := band*6 + row
					if y < outH && pix[y*outW+x] == int32(c) {
						bits |= 1 << uint(row)
					}
				}
				ch := byte(bits + 0x3F)
				if ch == runChar && runLen > 0 {
					runLen++
				} else {
					flushRun()
					runChar = ch
					runLen = 1
				}
			}
			flushRun()
		}
		if band == bands-1 {
			sb.WriteString("\x1b\\")
		}
		lines = append(lines, sb.String())
	}
	if len(lines) == 0 {
		return nil, false
	}
	// One unbroken DCS string: splitting bands across terminal
	// lines would shear the image (each newline re-homes the
	// Sixel cursor outside the data stream).
	return []string{"\x1b[?7l" + strings.Join(lines, "") + "\x1b[?7h"}, true
}

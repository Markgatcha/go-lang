package golang

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
)

// Kitty graphics protocol output: a terminal that speaks the Kitty
// graphics protocol (kitty, Ghostty, WezTerm, ...) can display a real
// raster image instead of the half-block approximation. The encoder
// below downscales the image (never up), PNG-encodes it with the
// standard library, base64-encodes the PNG bytes, and emits the
// payload as APC sequences: ESC _ G <control>;<chunk> ESC \ per
// chunk. The first chunk carries the full control data
// (f=100 = PNG format, t=d = transmit and display, a=T = display
// only); continuation chunks carry only the m flag (m=1 = more
// chunks follow, m=0 = final chunk), per the Kitty graphics
// protocol. The whole transmission is returned as one string: the
// caller prints lines joined with newlines, and a newline inside
// an APC transmission would corrupt it.
//
// ok is false for a missing/empty image or a non-positive width, so
// callers can fall back to Sixel or half-blocks.

const (
	kittyCellPx    = 10  // assumed pixels per terminal cell column
	maxKittyHeight = 600 // pixels; bounds worst-case output size
	kittyChunkSize = 4096
)

// kittyLines encodes img as a Kitty graphics transmission at most
// width cells (width*kittyCellPx pixels) wide. The image is scaled
// down (never up) preserving aspect ratio, with the height capped
// at maxKittyHeight pixels.
func kittyLines(img image.Image, width int) ([]string, bool) {
	if img == nil || width <= 0 {
		return nil, false
	}
	b := img.Bounds()
	imgW, imgH := b.Dx(), b.Dy()
	if imgW <= 0 || imgH <= 0 {
		return nil, false
	}
	maxW := int64(width) * kittyCellPx
	outW := imgW
	if int64(outW) > maxW {
		outW = int(maxW)
	}
	outH := int(int64(imgH) * int64(outW) / int64(imgW))
	if outH < 1 {
		outH = 1
	}
	if outH > maxKittyHeight {
		outH = maxKittyHeight
		outW = int(int64(imgW) * int64(outH) / int64(imgH))
		if outW < 1 {
			outW = 1
		}
		if int64(outW) > maxW {
			outW = int(maxW)
		}
	}

	// Nearest-neighbour downscale, mirroring sixelLines/imageBlockLines.
	// RGBA.Set converts through color.RGBAModel, which unpremultiplies
	// alpha correctly for the PNG encoder.
	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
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
			dst.Set(x, y, img.At(sx, sy))
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, false
	}
	payload := base64.StdEncoding.EncodeToString(buf.Bytes())

	var sb strings.Builder
	sb.Grow(len(payload) + (len(payload)/kittyChunkSize+1)*24)
	for i := 0; i < len(payload); i += kittyChunkSize {
		end := i + kittyChunkSize
		if end > len(payload) {
			end = len(payload)
		}
		m := 1
		if end == len(payload) {
			m = 0
		}
		sb.WriteString("\x1b_G")
		if i == 0 {
			fmt.Fprintf(&sb, "f=100,t=d,a=T,m=%d;", m)
		} else {
			fmt.Fprintf(&sb, "m=%d;", m)
		}
		sb.WriteString(payload[i:end])
		sb.WriteString("\x1b\\")
	}
	if sb.Len() == 0 {
		return nil, false
	}
	return []string{sb.String()}, true
}

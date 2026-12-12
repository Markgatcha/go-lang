package golang

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Truecolor terminal images: an Image component whose src is a
// decodable local file (or http(s) URL) renders as upper-half-block
// cells with 24-bit foreground/background colors - the terminal
// analogue of lang-core's channel renderers drawing real pixels.
// Decoding uses only the standard library (png/jpeg/gif). Anything
// undecodable, missing, or rendered without color falls back to the
// alt/src text line, so programs stay readable everywhere.

const maxImageBytes = 8 << 20
const maxImageRows = 28 // character rows

func loadImageBytes(src string) ([]byte, error) {
	var data []byte
	var err error
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		client := &http.Client{Timeout: 5 * time.Second}
		resp, gerr := client.Get(src)
		if gerr != nil {
			return nil, gerr
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return nil, fmt.Errorf("image fetch: %s", resp.Status)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
	} else {
		path := strings.TrimPrefix(src, "file://")
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	return data, err
}

func loadImage(src string) (image.Image, error) {
	data, err := loadImageBytes(src)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// imageBlockLines renders img as half-block truecolor lines at most
// width cells wide. ok is false when the image has no drawable area.
func imageBlockLines(img image.Image, width int) ([]string, bool) {
	b := img.Bounds()
	imgW, imgH := b.Dx(), b.Dy()
	if imgW <= 0 || imgH <= 0 || width <= 0 {
		return nil, false
	}
	cols := width
	sampleRows := cols * imgH / imgW
	if sampleRows < 2 {
		sampleRows = 2
	}
	// One character row holds two sample rows, so the cap must
	// compare against the ceiling: 57 sample rows would
	// otherwise render 29 character rows, over maxImageRows.
	if (sampleRows+1)/2 > maxImageRows {
		sampleRows = maxImageRows * 2
		cols = sampleRows * imgW / imgH
		if cols < 1 {
			cols = 1
		}
		if cols > width {
			cols = width
		}
	}
	sample := func(x, y int) (r, g, bl uint8) {
		sx := b.Min.X + x*imgW/cols
		sy := b.Min.Y + y*imgH/sampleRows
		if sx >= b.Max.X {
			sx = b.Max.X - 1
		}
		if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		rr, gg, bb, aa := img.At(sx, sy).RGBA()
		// Half-blocks have no alpha: sub-half-opaque pixels render
		// black, and the rest use premultiplied components, i.e.
		// composited over black (matching gifanim disposal).
		if aa < 0x8000 {
			return 0, 0, 0
		}
		return uint8(rr >> 8), uint8(gg >> 8), uint8(bb >> 8)
	}
	var lines []string
	var line strings.Builder
	lastFG, lastBG := -1, -1
	flush := func() {
		line.WriteString("\x1b[0m")
		lines = append(lines, line.String())
		line.Reset()
		lastFG, lastBG = -1, -1
	}
	for row := 0; row*2 < sampleRows; row++ {
		for x := 0; x < cols; x++ {
			tr, tg, tb := sample(x, row*2)
			br, bgc, bb := sample(x, row*2+1)
			fg := int(tr)<<16 | int(tg)<<8 | int(tb)
			bgcKey := int(br)<<16 | int(bgc)<<8 | int(bb)
			if fg != lastFG {
				line.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm", tr, tg, tb))
				lastFG = fg
			}
			if bgcKey != lastBG {
				line.WriteString(fmt.Sprintf("\x1b[48;2;%d;%d;%dm", br, bgc, bb))
				lastBG = bgcKey
			}
			line.WriteRune('▀')
		}
		flush()
	}
	return lines, len(lines) > 0
}

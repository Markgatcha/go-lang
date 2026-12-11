package golang

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

// NOTE: this file is package golang (internal), not golang_test,
// because kittyLines is unexported and an external test package
// cannot call it. It follows sixel_test.go in this repo. (The task
// brief asked for package golang_test; that cannot reference the
// unexported kittyLines signature it specifies.)

func kittyTestGradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8(0)
			g := uint8(0)
			if w > 1 {
				r = uint8(x * 255 / (w - 1))
			}
			if h > 1 {
				g = uint8(y * 255 / (h - 1))
			}
			b := uint8((x + y) % 256)
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 0xff})
		}
	}
	return img
}

type kittyTestChunk struct {
	control string
	payload string
}

// kittyTestChunks splits a kittyLines transmission into its APC
// chunks, failing the test on any malformed framing.
func kittyTestChunks(t *testing.T, s string) []kittyTestChunk {
	t.Helper()
	if !strings.HasPrefix(s, "\x1b_G") {
		t.Fatalf("output does not start with ESC _ G: %q", s[:min(8, len(s))])
	}
	if !strings.HasSuffix(s, "\x1b\\") {
		tail := s
		if len(tail) > 8 {
			tail = tail[len(tail)-8:]
		}
		t.Fatalf("output does not end with ESC \\: %q", tail)
	}
	var chunks []kittyTestChunk
	for rest := s; len(rest) > 0; {
		if !strings.HasPrefix(rest, "\x1b_G") {
			t.Fatalf("chunk does not start with ESC _ G at %q", rest[:min(16, len(rest))])
		}
		rest = rest[len("\x1b_G"):]
		end := strings.Index(rest, "\x1b\\")
		if end < 0 {
			t.Fatalf("unterminated APC chunk")
		}
		body := rest[:end]
		rest = rest[end+len("\x1b\\"):]
		semi := strings.IndexByte(body, ';')
		if semi < 0 {
			t.Fatalf("chunk missing control/payload separator: %q", body[:min(32, len(body))])
		}
		chunks = append(chunks, kittyTestChunk{control: body[:semi], payload: body[semi+1:]})
	}
	if len(chunks) == 0 {
		t.Fatalf("no chunks decoded")
	}
	return chunks
}

// kittyTestDecode reassembles the base64 payload, verifies the PNG
// signature, and decodes the PNG, returning the decoded image.
func kittyTestDecode(t *testing.T, lines []string) image.Image {
	t.Helper()
	if len(lines) != 1 {
		t.Fatalf("want exactly 1 line, got %d", len(lines))
	}
	chunks := kittyTestChunks(t, lines[0])
	var joined strings.Builder
	for _, c := range chunks {
		if len(c.payload) > 4096 {
			t.Fatalf("chunk payload %d chars exceeds 4096", len(c.payload))
		}
		joined.WriteString(c.payload)
	}
	raw, err := base64.StdEncoding.DecodeString(joined.String())
	if err != nil {
		t.Fatalf("reassembled payload is not valid base64: %v", err)
	}
	sig := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	if !bytes.HasPrefix(raw, sig) {
		t.Fatalf("decoded payload lacks PNG signature: % x", raw[:min(8, len(raw))])
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decoded payload is not a PNG: %v", err)
	}
	return img
}

func kittyTestDims(img image.Image) (int, int) {
	b := img.Bounds()
	return b.Dx(), b.Dy()
}

func TestKittyLinesGradient(t *testing.T) {
	lines, ok := kittyLines(kittyTestGradient(64, 32), 8)
	if !ok {
		t.Fatalf("kittyLines returned ok=false for a valid image")
	}
	if len(lines) != 1 {
		t.Fatalf("want 1 line, got %d", len(lines))
	}
	s := lines[0]
	if !strings.HasPrefix(s, "\x1b_G") {
		t.Errorf("output does not start with ESC _ G")
	}
	if !strings.Contains(s, "f=100") {
		t.Errorf("output missing f=100: %q", s[:min(40, len(s))])
	}
	if !strings.Contains(s, "t=d") || !strings.Contains(s, "a=T") {
		t.Errorf("output missing t=d/a=T: %q", s[:min(40, len(s))])
	}
	if !strings.HasSuffix(s, "\x1b\\") {
		t.Errorf("output does not end with ESC \\")
	}
	// 64px wide is under the 8*10=80px cap and under the height cap,
	// so the decoded PNG must keep the original dimensions.
	img := kittyTestDecode(t, lines)
	if w, h := kittyTestDims(img); w != 64 || h != 32 {
		t.Errorf("decoded dims = %dx%d, want 64x32", w, h)
	}
}

func TestKittyLinesMultiChunk(t *testing.T) {
	// Deterministic noise (LCG) compresses poorly, forcing several chunks.
	state := uint32(1)
	next := func() uint8 {
		state = state*1664525 + 1013904223
		return uint8(state >> 24)
	}
	img := image.NewRGBA(image.Rect(0, 0, 160, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 160; x++ {
			img.Set(x, y, color.RGBA{R: next(), G: next(), B: next(), A: 0xff})
		}
	}
	lines, ok := kittyLines(img, 20)
	if !ok {
		t.Fatalf("kittyLines returned ok=false")
	}
	chunks := kittyTestChunks(t, lines[0])
	if len(chunks) < 2 {
		t.Fatalf("want multiple chunks for noisy image, got %d", len(chunks))
	}
	for i, c := range chunks {
		wantM := "m=1"
		if i == len(chunks)-1 {
			wantM = "m=0"
		}
		if !strings.Contains(c.control, wantM) {
			t.Errorf("chunk %d control %q missing %s", i, c.control, wantM)
		}
		if i == 0 && !strings.Contains(c.control, "f=100") {
			t.Errorf("first chunk control %q missing f=100", c.control)
		}
		if i > 0 && i < len(chunks)-1 && len(c.payload) != 4096 {
			t.Errorf("middle chunk %d payload = %d chars, want 4096", i, len(c.payload))
		}
	}
	decoded := kittyTestDecode(t, lines)
	if w, h := kittyTestDims(decoded); w != 160 || h != 120 {
		t.Errorf("decoded dims = %dx%d, want 160x120", w, h)
	}
}

func TestKittyLinesTinyAndTransparent(t *testing.T) {
	one := image.NewRGBA(image.Rect(0, 0, 1, 1))
	one.Set(0, 0, color.RGBA{R: 0xff, A: 0xff})
	if lines, ok := kittyLines(one, 10); !ok || len(lines) != 1 {
		t.Fatalf("1x1 opaque: ok=%v lines=%d", ok, len(lines))
	} else if w, h := kittyTestDims(kittyTestDecode(t, lines)); w != 1 || h != 1 {
		t.Errorf("1x1 decoded dims = %dx%d", w, h)
	}

	clear := image.NewNRGBA(image.Rect(0, 0, 1, 1)) // alpha 0 everywhere
	if lines, ok := kittyLines(clear, 10); !ok || len(lines) != 1 {
		t.Fatalf("1x1 transparent: ok=%v lines=%d", ok, len(lines))
	} else {
		_ = kittyTestDecode(t, lines)
	}

	blank := image.NewRGBA(image.Rect(0, 0, 8, 8)) // fully transparent
	if _, ok := kittyLines(blank, 10); !ok {
		t.Fatalf("fully transparent image: ok=false, want true")
	}
}

func TestKittyLinesInvalid(t *testing.T) {
	if _, ok := kittyLines(nil, 10); ok {
		t.Errorf("nil image: ok=true, want false")
	}
	img := kittyTestGradient(4, 4)
	if _, ok := kittyLines(img, 0); ok {
		t.Errorf("width 0: ok=true, want false")
	}
	if _, ok := kittyLines(img, -3); ok {
		t.Errorf("negative width: ok=true, want false")
	}
	empty := image.NewRGBA(image.Rect(0, 0, 0, 0))
	if _, ok := kittyLines(empty, 10); ok {
		t.Errorf("empty image: ok=true, want false")
	}
}

func TestKittyLinesScaling(t *testing.T) {
	// Width cap: 400px image at width 4 cells -> at most 40px, aspect kept.
	if lines, ok := kittyLines(kittyTestGradient(400, 100), 4); !ok {
		t.Fatalf("wide image: ok=false")
	} else if w, h := kittyTestDims(kittyTestDecode(t, lines)); w != 40 || h != 10 {
		t.Errorf("wide image decoded %dx%d, want 40x10", w, h)
	}
	// Never upscale.
	if lines, ok := kittyLines(kittyTestGradient(4, 3), 100); !ok {
		t.Fatalf("small image: ok=false")
	} else if w, h := kittyTestDims(kittyTestDecode(t, lines)); w != 4 || h != 3 {
		t.Errorf("small image decoded %dx%d, want 4x3 (no upscale)", w, h)
	}
	// Height cap 600px.
	if lines, ok := kittyLines(kittyTestGradient(10, 4000), 10); !ok {
		t.Fatalf("tall image: ok=false")
	} else if w, h := kittyTestDims(kittyTestDecode(t, lines)); w != 1 || h != 600 {
		t.Errorf("tall image decoded %dx%d, want 1x600", w, h)
	}
}

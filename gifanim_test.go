package golang_test

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	golang "github.com/Markgatcha/go-lang"
)

var gifTestPalette = []color.Color{
	color.RGBA{0, 0, 0, 0},     // transparent
	color.RGBA{255, 0, 0, 255}, // red
	color.RGBA{0, 0, 255, 255}, // blue
	color.RGBA{0, 255, 0, 255}, // green
}

func solidGIF(t *testing.T, x0, y0, x1, y1 int, idx uint8) *image.Paletted {
	t.Helper()
	img := image.NewPaletted(image.Rect(x0, y0, x1, y1), gifTestPalette)
	for i := range img.Pix {
		img.Pix[i] = idx
	}
	return img
}

func encodeGIF(t *testing.T, g *gif.GIF) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatalf("gif.EncodeAll: %v", err)
	}
	return buf.Bytes()
}

// pixel8 returns the 8-bit RGBA of img at (x, y).
func pixel8(img image.Image, x, y int) (uint8, uint8, uint8, uint8) {
	r, g, b, a := img.At(x, y).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)
}

func TestDecodeGIFTwoFramesAndFrameAt(t *testing.T) {
	red := solidGIF(t, 0, 0, 4, 4, 1)
	blue := solidGIF(t, 0, 0, 4, 4, 2)
	// 50 hundredths = 500ms per frame.
	data := encodeGIF(t, &gif.GIF{
		Image:     []*image.Paletted{red, blue},
		Delay:     []int{50, 50},
		LoopCount: 0,
		Disposal:  []byte{gif.DisposalNone, gif.DisposalNone},
		Config:    image.Config{Width: 4, Height: 4},
	})

	frames, ok := golang.DecodeGIF(data)
	if !ok {
		t.Fatal("DecodeGIF: ok = false for a valid 2-frame GIF")
	}
	if len(frames) != 2 {
		t.Fatalf("DecodeGIF: len(frames) = %d, want 2", len(frames))
	}

	// t=0 and just before the first delay elapses: red frame.
	for _, at := range []time.Duration{0, 100 * time.Millisecond, 499 * time.Millisecond} {
		img := golang.GifFrameAt(frames, at)
		if img == nil {
			t.Fatalf("GifFrameAt(%v) = nil", at)
		}
		if r, g, b, a := pixel8(img, 2, 2); r != 255 || g != 0 || b != 0 || a != 255 {
			t.Errorf("GifFrameAt(%v) pixel = (%d,%d,%d,%d), want red (255,0,0,255)", at, r, g, b, a)
		}
	}
	// Past the first delay: blue frame.
	for _, at := range []time.Duration{500 * time.Millisecond, 600 * time.Millisecond, 999 * time.Millisecond} {
		img := golang.GifFrameAt(frames, at)
		if img == nil {
			t.Fatalf("GifFrameAt(%v) = nil", at)
		}
		if r, g, b, a := pixel8(img, 2, 2); r != 0 || g != 0 || b != 255 || a != 255 {
			t.Errorf("GifFrameAt(%v) pixel = (%d,%d,%d,%d), want blue (0,0,255,255)", at, r, g, b, a)
		}
	}
	// Loops: total is 1s, so 1s looks like 0 (red) and 1.6s like 0.6s (blue).
	if r, g, b, _ := pixel8(golang.GifFrameAt(frames, time.Second), 2, 2); r != 255 || g != 0 || b != 0 {
		t.Errorf("GifFrameAt(1s) pixel = (%d,%d,%d), want red after loop", r, g, b)
	}
	if r, g, b, _ := pixel8(golang.GifFrameAt(frames, 1600*time.Millisecond), 2, 2); r != 0 || g != 0 || b != 255 {
		t.Errorf("GifFrameAt(1.6s) pixel = (%d,%d,%d), want blue in second loop", r, g, b)
	}
	// Negative time clamps to the first frame.
	if r, _, _, _ := pixel8(golang.GifFrameAt(frames, -time.Second), 2, 2); r != 255 {
		t.Errorf("GifFrameAt(-1s) red channel = %d, want 255 (clamped to frame 0)", r)
	}
}

func TestDecodeGIFSingleFrameAndRejects(t *testing.T) {
	data := encodeGIF(t, &gif.GIF{
		Image:  []*image.Paletted{solidGIF(t, 0, 0, 2, 2, 3)},
		Delay:  []int{0}, // zero -> default delay, still one frame
		Config: image.Config{Width: 2, Height: 2},
	})
	frames, ok := golang.DecodeGIF(data)
	if !ok || len(frames) != 1 {
		t.Fatalf("single-frame GIF: ok=%v len=%d, want true/1", ok, len(frames))
	}
	if _, g, _, a := pixel8(golang.GifFrameAt(frames, 5*time.Second), 0, 0); g != 255 || a != 255 {
		t.Errorf("single frame at 5s pixel green/alpha = (%d,%d), want (255,255)", g, a)
	}
	if _, ok := golang.DecodeGIF(nil); ok {
		t.Error("DecodeGIF(nil): ok = true, want false")
	}
	if _, ok := golang.DecodeGIF([]byte("not a gif")); ok {
		t.Error("DecodeGIF(non-GIF): ok = true, want false")
	}
	if img := golang.GifFrameAt(nil, 0); img != nil {
		t.Error("GifFrameAt(nil, 0) != nil")
	}
}

func TestDecodeGIFDisposalBackgroundAndNone(t *testing.T) {
	// Frame 1: full 4x4 red. Frame 2: 2x2 blue sub-rect at (1,1).
	build := func(firstDisposal byte) []byte {
		return encodeGIF(t, &gif.GIF{
			Image: []*image.Paletted{
				solidGIF(t, 0, 0, 4, 4, 1),
				solidGIF(t, 1, 1, 3, 3, 2),
			},
			Delay:    []int{50, 50},
			Disposal: []byte{firstDisposal, gif.DisposalNone},
			Config:   image.Config{Width: 4, Height: 4},
		})
	}

	// None: frame 2 composite keeps frame 1's red outside the sub-rect.
	frames, ok := golang.DecodeGIF(build(gif.DisposalNone))
	if !ok || len(frames) != 2 {
		t.Fatalf("None: ok=%v len=%d, want true/2", ok, len(frames))
	}
	img2 := golang.GifFrameAt(frames, 600*time.Millisecond)
	if r, g, b, a := pixel8(img2, 0, 0); r != 255 || g != 0 || b != 0 || a != 255 {
		t.Errorf("None frame2 (0,0) = (%d,%d,%d,%d), want red kept", r, g, b, a)
	}
	if r, g, b, a := pixel8(img2, 2, 2); r != 0 || g != 0 || b != 255 || a != 255 {
		t.Errorf("None frame2 (2,2) = (%d,%d,%d,%d), want blue sub-rect", r, g, b, a)
	}

	// Background: frame 1's rect is cleared to transparent before
	// frame 2, so only the blue sub-rect is opaque in frame 2.
	frames, ok = golang.DecodeGIF(build(gif.DisposalBackground))
	if !ok || len(frames) != 2 {
		t.Fatalf("Background: ok=%v len=%d, want true/2", ok, len(frames))
	}
	img2 = golang.GifFrameAt(frames, 600*time.Millisecond)
	if _, _, _, a := pixel8(img2, 0, 0); a != 0 {
		t.Errorf("Background frame2 (0,0) alpha = %d, want 0 (cleared)", a)
	}
	if r, g, b, a := pixel8(img2, 2, 2); r != 0 || g != 0 || b != 255 || a != 255 {
		t.Errorf("Background frame2 (2,2) = (%d,%d,%d,%d), want blue sub-rect", r, g, b, a)
	}
	// Frame 1 itself still shows full red.
	img1 := golang.GifFrameAt(frames, 0)
	if r, _, _, _ := pixel8(img1, 0, 0); r != 255 {
		t.Errorf("Background frame1 (0,0) red = %d, want 255", r)
	}
}

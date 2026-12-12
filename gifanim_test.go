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

func TestGifDelayClamping(t *testing.T) {
	cases := []struct {
		name     string
		first    int // hundredths of a second, as stored in the GIF
		boundary time.Duration
	}{
		{"zero hundredths clamps to 100ms", 0, 100 * time.Millisecond},
		{"1 hundredth (10ms) clamps to 100ms", 1, 100 * time.Millisecond},
		{"2 hundredths (20ms) honored", 2, 20 * time.Millisecond},
		{"5 hundredths (50ms) honored", 5, 50 * time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := encodeGIF(t, &gif.GIF{
				Image: []*image.Paletted{
					solidGIF(t, 0, 0, 2, 2, 1),
					solidGIF(t, 0, 0, 2, 2, 2),
				},
				Delay:     []int{tc.first, 50},
				LoopCount: 0,
				Disposal:  []byte{gif.DisposalNone, gif.DisposalNone},
				Config:    image.Config{Width: 2, Height: 2},
			})
			frames, ok := golang.DecodeGIF(data)
			if !ok || len(frames) != 2 {
				t.Fatalf("DecodeGIF: ok=%v len=%d, want true/2", ok, len(frames))
			}
			before := golang.GifFrameAt(frames, tc.boundary-time.Millisecond)
			if r, g, b, _ := pixel8(before, 0, 0); r != 255 || g != 0 || b != 0 {
				t.Errorf("just before %v: pixel = (%d,%d,%d), want red frame 0", tc.boundary, r, g, b)
			}
			at := golang.GifFrameAt(frames, tc.boundary)
			if r, g, b, _ := pixel8(at, 0, 0); r != 0 || g != 0 || b != 255 {
				t.Errorf("at %v: pixel = (%d,%d,%d), want blue frame 1", tc.boundary, r, g, b)
			}
		})
	}
}

func TestGifLoopCountHandling(t *testing.T) {
	build := func(loopCount int) []golang.GifFrame {
		data := encodeGIF(t, &gif.GIF{
			Image: []*image.Paletted{
				solidGIF(t, 0, 0, 2, 2, 1),
				solidGIF(t, 0, 0, 2, 2, 2),
			},
			Delay:     []int{50, 50},
			LoopCount: loopCount,
			Disposal:  []byte{gif.DisposalNone, gif.DisposalNone},
			Config:    image.Config{Width: 2, Height: 2},
		})
		frames, ok := golang.DecodeGIF(data)
		if !ok || len(frames) != 2 {
			t.Fatalf("loopCount %d: ok=%v len=%d, want true/2", loopCount, ok, len(frames))
		}
		return frames
	}
	check := func(name string, frames []golang.GifFrame, at time.Duration, wr, wg, wb uint8) {
		img := golang.GifFrameAt(frames, at)
		if img == nil {
			t.Fatalf("%s: GifFrameAt(%v) = nil", name, at)
		}
		if r, g, b, _ := pixel8(img, 0, 0); r != wr || g != wg || b != wb {
			t.Errorf("%s: at %v pixel = (%d,%d,%d), want (%d,%d,%d)", name, at, r, g, b, wr, wg, wb)
		}
	}
	// Play-once (LoopCount -1, e.g. no NETSCAPE2.0 extension):
	// one 1s pass, then frozen on the last (blue) frame forever
	// instead of looping back to red.
	once := build(-1)
	check("once", once, 0, 255, 0, 0)
	check("once", once, 499*time.Millisecond, 255, 0, 0)
	check("once", once, 500*time.Millisecond, 0, 0, 255)
	check("once", once, 999*time.Millisecond, 0, 0, 255)
	check("once", once, time.Second, 0, 0, 255)
	check("once", once, 5*time.Second, 0, 0, 255)
	// Loop forever (LoopCount 0).
	forever := build(0)
	check("forever", forever, time.Second, 255, 0, 0)
	check("forever", forever, 1500*time.Millisecond, 0, 0, 255)
	check("forever", forever, 2*time.Second, 255, 0, 0)
	// LoopCount 1: initial play plus one restart = 2s total,
	// then frozen on blue.
	loop1 := build(1)
	check("loop1", loop1, time.Second, 255, 0, 0)
	check("loop1", loop1, 1500*time.Millisecond, 0, 0, 255)
	check("loop1", loop1, 1999*time.Millisecond, 0, 0, 255)
	check("loop1", loop1, 2*time.Second, 0, 0, 255)
	check("loop1", loop1, 5*time.Second, 0, 0, 255)
	// LoopCount 2: 3 plays = 3s total, then frozen on blue.
	loop2 := build(2)
	check("loop2", loop2, 2*time.Second, 255, 0, 0)
	check("loop2", loop2, 2500*time.Millisecond, 0, 0, 255)
	check("loop2", loop2, 3*time.Second, 0, 0, 255)
}

func TestGifDisposalPrevious(t *testing.T) {
	check := func(frames []golang.GifFrame, at time.Duration, x, y int, wr, wg, wb, wa uint8) {
		img := golang.GifFrameAt(frames, at)
		if img == nil {
			t.Fatalf("GifFrameAt(%v) = nil", at)
		}
		if r, g, b, a := pixel8(img, x, y); r != wr || g != wg || b != wb || a != wa {
			t.Errorf("at %v pixel (%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d)", at, x, y, r, g, b, a, wr, wg, wb, wa)
		}
	}
	// Frame 1 full red (None); frame 2 blue sub-rect (Previous);
	// frame 3 green sub-rect at the opposite corner (None). In
	// frame 3 the blue area must be restored to the pre-frame-2
	// composite (red), not left blue and not cleared.
	data := encodeGIF(t, &gif.GIF{
		Image: []*image.Paletted{
			solidGIF(t, 0, 0, 4, 4, 1),
			solidGIF(t, 1, 1, 3, 3, 2),
			solidGIF(t, 0, 0, 2, 2, 3),
		},
		Delay:    []int{50, 50, 50},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalNone},
		Config:   image.Config{Width: 4, Height: 4},
	})
	frames, ok := golang.DecodeGIF(data)
	if !ok || len(frames) != 3 {
		t.Fatalf("Previous: ok=%v len=%d, want true/3", ok, len(frames))
	}
	check(frames, 0, 0, 0, 255, 0, 0, 255)
	check(frames, 500*time.Millisecond, 0, 0, 255, 0, 0, 255)
	check(frames, 500*time.Millisecond, 2, 2, 0, 0, 255, 255)
	check(frames, time.Second, 0, 0, 0, 255, 0, 255)
	check(frames, time.Second, 1, 1, 0, 255, 0, 255)
	check(frames, time.Second, 2, 2, 255, 0, 0, 255)
	check(frames, time.Second, 3, 3, 255, 0, 0, 255)
	// Previous on the first frame restores the blank canvas:
	// frame 2 shows only its own pixel, everything else
	// transparent again (no global palette in this GIF).
	data = encodeGIF(t, &gif.GIF{
		Image: []*image.Paletted{
			solidGIF(t, 0, 0, 4, 4, 1),
			solidGIF(t, 2, 2, 3, 3, 2),
		},
		Delay:    []int{50, 50},
		Disposal: []byte{gif.DisposalPrevious, gif.DisposalNone},
		Config:   image.Config{Width: 4, Height: 4},
	})
	frames, ok = golang.DecodeGIF(data)
	if !ok || len(frames) != 2 {
		t.Fatalf("Previous-first: ok=%v len=%d, want true/2", ok, len(frames))
	}
	check(frames, 0, 0, 0, 255, 0, 0, 255)
	check(frames, 500*time.Millisecond, 2, 2, 0, 0, 255, 255)
	check(frames, 500*time.Millisecond, 0, 0, 0, 0, 0, 0)
	check(frames, 500*time.Millisecond, 3, 3, 0, 0, 0, 0)
}

func TestGifDisposalBackgroundPartialRect(t *testing.T) {
	// Frame 1 full red (None); frame 2 blue sub-rect (1,1)-(3,3)
	// with Background disposal; frame 3 a single green pixel at
	// (0,0). Background disposal must clear only frame 2's rect
	// (to transparent here: no global palette/background color),
	// leaving red intact outside that rect.
	data := encodeGIF(t, &gif.GIF{
		Image: []*image.Paletted{
			solidGIF(t, 0, 0, 4, 4, 1),
			solidGIF(t, 1, 1, 3, 3, 2),
			solidGIF(t, 0, 0, 1, 1, 3),
		},
		Delay:    []int{50, 50, 50},
		Disposal: []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalNone},
		Config:   image.Config{Width: 4, Height: 4},
	})
	frames, ok := golang.DecodeGIF(data)
	if !ok || len(frames) != 3 {
		t.Fatalf("Background-partial: ok=%v len=%d, want true/3", ok, len(frames))
	}
	frame2 := golang.GifFrameAt(frames, 500*time.Millisecond)
	if r, g, b, a := pixel8(frame2, 2, 2); r != 0 || g != 0 || b != 255 || a != 255 {
		t.Errorf("frame2 (2,2) = (%d,%d,%d,%d), want blue sub-rect", r, g, b, a)
	}
	if r, g, bl, a := pixel8(frame2, 0, 0); r != 255 || g != 0 || bl != 0 || a != 255 {
		t.Errorf("frame2 (0,0) = (%d,%d,%d,%d), want red kept outside sub-rect", r, g, bl, a)
	}
	frame3 := golang.GifFrameAt(frames, time.Second)
	check := func(x, y int, wr, wg, wb, wa uint8) {
		if r, g, b, a := pixel8(frame3, x, y); r != wr || g != wg || b != wb || a != wa {
			t.Errorf("frame3 (%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d)", x, y, r, g, b, a, wr, wg, wb, wa)
		}
	}
	check(0, 0, 0, 255, 0, 255)
	check(1, 1, 0, 0, 0, 0)
	check(2, 2, 0, 0, 0, 0)
	check(3, 3, 255, 0, 0, 255)
	check(0, 3, 255, 0, 0, 255)
	check(3, 0, 255, 0, 0, 255)
}

func TestGifDisposalBackgroundColor(t *testing.T) {
	// With a global palette, GIF89a disposal-to-background
	// restores frame rects to the logical screen background
	// color (here palette index 2, blue), and the canvas starts
	// filled with it. Without a global palette the existing
	// transparent fallback is covered by the tests above.
	config := image.Config{Width: 4, Height: 4, ColorModel: color.Palette(gifTestPalette)}
	data := encodeGIF(t, &gif.GIF{
		Image: []*image.Paletted{
			solidGIF(t, 0, 0, 4, 4, 1),
			solidGIF(t, 0, 0, 1, 1, 3),
		},
		Delay:           []int{50, 50},
		Disposal:        []byte{gif.DisposalBackground, gif.DisposalNone},
		Config:          config,
		BackgroundIndex: 2,
	})
	frames, ok := golang.DecodeGIF(data)
	if !ok || len(frames) != 2 {
		t.Fatalf("Background-color: ok=%v len=%d, want true/2", ok, len(frames))
	}
	frame2 := golang.GifFrameAt(frames, 500*time.Millisecond)
	if r, g, b, a := pixel8(frame2, 0, 0); r != 0 || g != 255 || b != 0 || a != 255 {
		t.Errorf("frame2 (0,0) = (%d,%d,%d,%d), want green pixel", r, g, b, a)
	}
	for _, pt := range [][2]int{{1, 1}, {3, 3}, {3, 0}} {
		if r, g, b, a := pixel8(frame2, pt[0], pt[1]); r != 0 || g != 0 || b != 255 || a != 255 {
			t.Errorf("frame2 (%d,%d) = (%d,%d,%d,%d), want opaque blue background color", pt[0], pt[1], r, g, b, a)
		}
	}
	// Initial canvas: a partial first frame composites over the
	// background color, not transparent black.
	data = encodeGIF(t, &gif.GIF{
		Image: []*image.Paletted{
			solidGIF(t, 0, 0, 1, 1, 1),
			solidGIF(t, 3, 3, 4, 4, 3),
		},
		Delay:           []int{50, 50},
		Disposal:        []byte{gif.DisposalNone, gif.DisposalNone},
		Config:          config,
		BackgroundIndex: 2,
	})
	frames, ok = golang.DecodeGIF(data)
	if !ok || len(frames) != 2 {
		t.Fatalf("initial-background: ok=%v len=%d, want true/2", ok, len(frames))
	}
	frame1 := golang.GifFrameAt(frames, 0)
	if r, g, b, a := pixel8(frame1, 3, 3); r != 0 || g != 0 || b != 255 || a != 255 {
		t.Errorf("frame1 (3,3) = (%d,%d,%d,%d), want opaque blue background color", r, g, b, a)
	}
	if r, g, b, a := pixel8(frame1, 0, 0); r != 255 || g != 0 || b != 0 || a != 255 {
		t.Errorf("frame1 (0,0) = (%d,%d,%d,%d), want red pixel", r, g, b, a)
	}
}

func TestGifPartialFrameTransparency(t *testing.T) {
	// A partial frame's transparent pixels (GIF transparent
	// index) leave the underlying composite untouched; opaque
	// pixels inside the dirty rect paint over it. Frame 1 carries
	// the unspecified disposal byte 0, which must behave like
	// DisposalNone (canvas left as-is for frame 2).
	blue := solidGIF(t, 1, 1, 3, 3, 2)
	blue.Pix[0] = 0 // pixel (1,1): transparent index
	data := encodeGIF(t, &gif.GIF{
		Image: []*image.Paletted{
			solidGIF(t, 0, 0, 4, 4, 1),
			blue,
		},
		Delay:    []int{50, 50},
		Disposal: []byte{0, gif.DisposalNone},
		Config:   image.Config{Width: 4, Height: 4},
	})
	frames, ok := golang.DecodeGIF(data)
	if !ok || len(frames) != 2 {
		t.Fatalf("transparency: ok=%v len=%d, want true/2", ok, len(frames))
	}
	frame2 := golang.GifFrameAt(frames, 500*time.Millisecond)
	check := func(x, y int, wr, wg, wb, wa uint8) {
		if r, g, b, a := pixel8(frame2, x, y); r != wr || g != wg || b != wb || a != wa {
			t.Errorf("frame2 (%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d)", x, y, r, g, b, a, wr, wg, wb, wa)
		}
	}
	check(0, 0, 255, 0, 0, 255)
	check(3, 3, 255, 0, 0, 255)
	check(1, 1, 255, 0, 0, 255)
	check(2, 1, 0, 0, 255, 255)
	check(1, 2, 0, 0, 255, 255)
	check(2, 2, 0, 0, 255, 255)
}

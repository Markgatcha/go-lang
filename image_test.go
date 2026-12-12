package golang_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if y < h/2 {
				img.Set(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageTruecolorBlockRender(t *testing.T) {
	lib := golang.TerminalLibrary()
	path := filepath.Join(t.TempDir(), "pic.png")
	if err := os.WriteFile(path, testPNG(t, 8, 4), 0644); err != nil {
		t.Fatal(err)
	}
	src := "root = Image(\"" + path + "\", \"a picture\")\n"
	res := golang.Parse(src, lib)
	out := golang.NewRenderer(8, true).Render(res)
	if !strings.Contains(out, "38;2;255;0;0") || !strings.Contains(out, "48;2;0;0;255") {
		t.Errorf("truecolor block missing:\n%q", out)
	}
	// Without color the alt/src text fallback stays.
	plain := golang.NewRenderer(80, false).Render(res)
	if !strings.Contains(plain, "a picture") {
		t.Errorf("plain fallback missing alt:\n%s", plain)
	}
	// Missing file also falls back to alt text.
	missing := golang.Parse("root = Image(\"/nonexistent/pic.png\", \"gone\")\n", lib)
	if out := golang.NewRenderer(80, true).Render(missing); !strings.Contains(out, "gone") {
		t.Errorf("missing image fallback missing alt:\n%s", out)
	}
	// HTTP-served image renders the same way.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(testPNG(t, 6, 6))
	}))
	defer srv.Close()
	remote := golang.Parse("root = Image(\""+srv.URL+"/pic.png\", \"remote\")\n", lib)
	out = golang.NewRenderer(6, true).Render(remote)
	if !strings.Contains(out, "38;2;") {
		t.Errorf("http image missing truecolor:\n%q", out)
	}
	// Non-image bytes fall back cleanly.
	bad := filepath.Join(t.TempDir(), "bad.png")
	_ = os.WriteFile(bad, []byte("not an image"), 0644)
	badRes := golang.Parse("root = Image(\""+bad+"\", \"broken\")\n", lib)
	if out := golang.NewRenderer(80, true).Render(badRes); !strings.Contains(out, "broken") {
		t.Errorf("undecodable fallback missing alt:\n%s", out)
	}
}

// --- Half-block aspect, caps, tiny-image and alpha tests (w12) ---
// Render widths stay below 16 so the Sixel/Kitty fast paths (gated
// at width >= 16 in render.go) never engage: these tests pin the
// half-block path. Sixel stays opt-in via GO_LANG_SIXEL=1 elsewhere.
// Widths stay >= 8 because NewRenderer clamps smaller widths to 8.

func w12WritePNG(t *testing.T, img image.Image) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "w12.png")
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func w12SolidImage(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func w12RenderImage(t *testing.T, path string, width int) string {
	t.Helper()
	res := golang.Parse("root = Image(\""+path+"\", \"w12\")\n", golang.TerminalLibrary())
	return golang.NewRenderer(width, true).Render(res)
}

func w12ImageLines(t *testing.T, out string) ([]string, []int) {
	t.Helper()
	var lines []string
	var counts []int
	for _, ln := range strings.Split(out, "\n") {
		if n := strings.Count(ln, "▀"); n > 0 {
			lines = append(lines, ln)
			counts = append(counts, n)
		}
	}
	if len(lines) == 0 {
		t.Fatalf("no half-block lines in output:\n%q", out)
	}
	return lines, counts
}

func TestImageHalfBlockAspectAndCaps(t *testing.T) {
	t.Setenv("GO_LANG_SIXEL", "0")
	// Terminal cells are ~1:2 (width:height) and one cell row holds
	// two sample rows, so preserving aspect needs
	// sampleRows = cols*imgH/imgW. Deviating visibly stretches.
	cases := []struct {
		name       string
		imgW, imgH int
		width      int
		wantCols   int
		wantRows   int
	}{
		{"wide 4:1 fits width in one row", 16, 4, 8, 8, 1},
		{"square 1:1 at width 8", 8, 8, 8, 8, 4},
		{"tall 1:4 uncapped", 4, 16, 8, 8, 16},
		{"wide image downscaled to width", 32, 16, 8, 8, 2},
		{"tall image height-capped shrinks cols", 4, 64, 8, 3, 28},
		{"odd sampleRows must not exceed row cap", 8, 57, 8, 7, 28},
		{"1x1 upscaled square", 1, 1, 8, 8, 4},
		{"1xN strip", 1, 4, 8, 8, 16},
		{"Nx1 strip", 4, 1, 8, 8, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := w12WritePNG(t, w12SolidImage(tc.imgW, tc.imgH, color.RGBA{12, 34, 56, 255}))
			out := w12RenderImage(t, path, tc.width)
			lines, counts := w12ImageLines(t, out)
			if len(lines) != tc.wantRows {
				t.Errorf("rows = %d, want %d\n%q", len(lines), tc.wantRows, out)
			}
			if len(lines) > 28 {
				t.Errorf("rows %d exceed the 28-row cap\n%q", len(lines), out)
			}
			for i, n := range counts {
				if n != tc.wantCols {
					t.Errorf("line %d cols = %d, want %d\n%q", i, n, tc.wantCols, out)
				}
				if n > tc.width {
					t.Errorf("line %d cols %d exceed render width %d", i, n, tc.width)
				}
			}
		})
	}
}

func TestImageHalfBlockTinySolidColors(t *testing.T) {
	t.Setenv("GO_LANG_SIXEL", "0")

	// 1x1: every sample is the single source pixel, so the whole
	// upscaled square is that color in both cell halves.
	path := w12WritePNG(t, w12SolidImage(1, 1, color.RGBA{10, 20, 30, 255}))
	out := w12RenderImage(t, path, 8)
	lines, _ := w12ImageLines(t, out)
	if len(lines) != 4 {
		t.Fatalf("1x1 rows = %d, want 4\n%q", len(lines), out)
	}
	for i, ln := range lines {
		if !strings.Contains(ln, "38;2;10;20;30") || !strings.Contains(ln, "48;2;10;20;30") {
			t.Errorf("1x1 line %d not solid 10;20;30:\n%q", i, ln)
		}
		if strings.Count(ln, "38;2;") != strings.Count(ln, "38;2;10;20;30") {
			t.Errorf("1x1 line %d carries another fg color:\n%q", i, ln)
		}
	}

	// 1x4 vertical strip, red over blue: the single column keeps
	// its top-to-bottom order under left/top-edge sampling.
	strip := image.NewRGBA(image.Rect(0, 0, 1, 4))
	for y := 0; y < 4; y++ {
		c := color.RGBA{255, 0, 0, 255}
		if y >= 2 {
			c = color.RGBA{0, 0, 255, 255}
		}
		strip.Set(0, y, c)
	}
	out = w12RenderImage(t, w12WritePNG(t, strip), 8)
	lines, counts := w12ImageLines(t, out)
	if len(lines) != 16 {
		t.Fatalf("1x4 rows = %d, want 16\n%q", len(lines), out)
	}
	for i, n := range counts {
		if n != 8 {
			t.Errorf("1x4 line %d cols = %d, want 8", i, n)
		}
	}
	if !strings.Contains(lines[0], "48;2;255;0;0") {
		t.Errorf("1x4 first line should have red bottom half:\n%q", lines[0])
	}
	if !strings.Contains(lines[len(lines)-1], "48;2;0;0;255") {
		t.Errorf("1x4 last line should have blue bottom half:\n%q", lines[len(lines)-1])
	}

	// 4x1 horizontal strip: sampleRows clamps to 2, so top==bottom
	// and every block is a solid half-block in left-to-right order.
	row := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for x := 0; x < 4; x++ {
		c := color.RGBA{255, 0, 0, 255}
		if x >= 2 {
			c = color.RGBA{0, 0, 255, 255}
		}
		row.Set(x, 0, c)
	}
	out = w12RenderImage(t, w12WritePNG(t, row), 8)
	lines, counts = w12ImageLines(t, out)
	if len(lines) != 1 {
		t.Fatalf("4x1 rows = %d, want 1\n%q", len(lines), out)
	}
	if counts[0] != 8 {
		t.Errorf("4x1 cols = %d, want 8\n%q", counts[0], out)
	}
	ln := lines[0]
	for _, code := range []string{"38;2;255;0;0", "38;2;0;0;255", "48;2;255;0;0", "48;2;0;0;255"} {
		if !strings.Contains(ln, code) {
			t.Errorf("4x1 missing %s:\n%q", code, ln)
		}
	}
	if strings.Index(ln, "38;2;255;0;0") > strings.Index(ln, "38;2;0;0;255") {
		t.Errorf("4x1 left-to-right order flipped:\n%q", ln)
	}
}

func TestImageHalfBlockOddSampleRowsClamp(t *testing.T) {
	t.Setenv("GO_LANG_SIXEL", "0")
	// 8x3 at width 8 yields sampleRows=3 (odd): the last cell row's
	// bottom sample index (3) lands past the image and must clamp
	// to the final source row.
	img := image.NewRGBA(image.Rect(0, 0, 8, 3))
	rowColors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}
	for y := 0; y < 3; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, rowColors[y])
		}
	}
	out := w12RenderImage(t, w12WritePNG(t, img), 8)
	lines, _ := w12ImageLines(t, out)
	if len(lines) != 2 {
		t.Fatalf("8x3 rows = %d, want 2\n%q", len(lines), out)
	}
	if !strings.Contains(lines[0], "38;2;255;0;0") || !strings.Contains(lines[0], "48;2;0;255;0") {
		t.Errorf("8x3 first row want fg red / bg green:\n%q", lines[0])
	}
	if !strings.Contains(lines[1], "38;2;0;0;255") || !strings.Contains(lines[1], "48;2;0;0;255") {
		t.Errorf("8x3 second row want fg blue / bg blue (clamped):\n%q", lines[1])
	}
}

func TestImageHalfBlockTransparentHandling(t *testing.T) {
	t.Setenv("GO_LANG_SIXEL", "0")
	nrgba := func(c color.NRGBA) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		for y := 0; y < 2; y++ {
			for x := 0; x < 2; x++ {
				img.Set(x, y, c)
			}
		}
		return img
	}

	// Fully transparent red must not leak its RGB: half-blocks have
	// no alpha, so it renders black (the convention gifanim.go
	// documents for disposed GIF frames).
	out := w12RenderImage(t, w12WritePNG(t, nrgba(color.NRGBA{255, 0, 0, 0})), 8)
	if !strings.Contains(out, "38;2;0;0;0") || !strings.Contains(out, "48;2;0;0;0") {
		t.Errorf("transparent pixel not rendered black:\n%q", out)
	}
	if strings.Contains(out, "255;0;0") {
		t.Errorf("transparent pixel RGB leaked:\n%q", out)
	}

	// Half-opaque red composites over black via premultiplied
	// RGBA() components: alpha 128 yields 128;0;0, never raw 255.
	out = w12RenderImage(t, w12WritePNG(t, nrgba(color.NRGBA{255, 0, 0, 128})), 8)
	if !strings.Contains(out, "38;2;128;0;0") {
		t.Errorf("half-alpha red want premultiplied 128;0;0:\n%q", out)
	}

	// Just below the 0x8000 threshold (127*0x101 < 0x8000) counts as
	// transparent and renders black.
	out = w12RenderImage(t, w12WritePNG(t, nrgba(color.NRGBA{255, 0, 0, 127})), 8)
	if !strings.Contains(out, "38;2;0;0;0") || strings.Contains(out, "127;0;0") {
		t.Errorf("sub-threshold alpha want black, no 127;0;0:\n%q", out)
	}
}

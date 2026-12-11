package golang

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

// NOTE: this file is package golang (internal), not golang_test,
// because sixelLines is unexported and an external test package
// cannot call it. It follows interactive_internal_test.go and
// live_internal_test.go in this repo.

func sixelTestXtermRGB(idx int) (int, int, int) {
	levels := [6]int{0, 95, 135, 175, 215, 255}
	if idx < 232 {
		n := idx - 16
		return levels[n/36], levels[(n/6)%6], levels[n%6]
	}
	g := 8 + 10*(idx-232)
	return g, g, g
}

type sixelTestPass struct {
	color int
	chars []byte
}

// sixelTestDecode parses encoder output back into a pixel grid of
// palette indices (-1 = transparent). It fails the test on any
// malformed byte, on passes of differing widths within the output,
// or on two passes claiming the same pixel.
func sixelTestDecode(t *testing.T, lines []string) ([][]int, map[int][3]int) {
	t.Helper()
	joined := strings.Join(lines, "")
	if !strings.Contains(joined, "\x1bPq") {
		t.Fatalf("output does not start with ESC P q: %q", joined[:min(8, len(joined))])
	}
	if !strings.HasSuffix(joined, "\x1b[?7h") {
		t.Fatalf("output does not end with ESC \\: %q", joined[max(0, len(joined)-8):])
	}
	si := strings.Index(joined, "\x1bPq")
	s := joined[si+len("\x1bPq") : len(joined)-len("\x1b\\")-len("\x1b[?7h")]
	defs := map[int][3]int{}
	bands := [][]sixelTestPass{{}}
	num := func(i *int) int {
		v := 0
		for *i < len(s) && s[*i] >= '0' && s[*i] <= '9' {
			v = v*10 + int(s[*i]-'0')
			*i++
		}
		return v
	}
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '\n':
			i++
		case c == '-':
			bands = append(bands, nil)
			i++
		case c == '#':
			i++
			idx := num(&i)
			if i < len(s) && s[i] == ';' {
				// Palette definition #idx;2;r;g;b (percent scale).
				var f [4]int
				for k := 0; k < 4; k++ {
					if i >= len(s) || s[i] != ';' {
						t.Fatalf("malformed palette definition for #%d at byte %d", idx, i)
					}
					i++
					f[k] = num(&i)
				}
				if f[0] != 2 {
					t.Fatalf("palette definition #%d not RGB colorspace: %v", idx, f)
				}
				defs[idx] = [3]int{f[1], f[2], f[3]}
			} else {
				bi := len(bands) - 1
				bands[bi] = append(bands[bi], sixelTestPass{color: idx})
			}
		case c == '!':
			i++
			n := num(&i)
			if i >= len(s) {
				t.Fatalf("RLE count without char")
			}
			bi := len(bands) - 1
			if len(bands[bi]) == 0 {
				t.Fatalf("RLE before any palette select")
			}
			p := &bands[bi][len(bands[bi])-1]
			for k := 0; k < n; k++ {
				p.chars = append(p.chars, s[i])
			}
			i++
		case c >= '?' && c <= '~':
			bi := len(bands) - 1
			if len(bands[bi]) == 0 {
				t.Fatalf("data character %q before any palette select", c)
			}
			p := &bands[bi][len(bands[bi])-1]
			p.chars = append(p.chars, c)
			i++
		default:
			t.Fatalf("unexpected byte %q at offset %d", c, i)
		}
	}
	width := -1
	for bi, band := range bands {
		if len(band) == 0 {
			t.Fatalf("band %d has no palette pass", bi)
		}
		for _, p := range band {
			if width == -1 {
				width = len(p.chars)
			} else if len(p.chars) != width {
				t.Fatalf("band %d pass #%d has %d data chars, want %d (scaled width)", bi, p.color, len(p.chars), width)
			}
		}
	}
	grid := make([][]int, len(bands)*6)
	for y := range grid {
		grid[y] = make([]int, width)
		for x := range grid[y] {
			grid[y][x] = -1
		}
	}
	for bi, band := range bands {
		for _, p := range band {
			for x, ch := range p.chars {
				bits := int(ch - 0x3F)
				for row := 0; row < 6; row++ {
					if bits&(1<<uint(row)) == 0 {
						continue
					}
					y := bi*6 + row
					if grid[y][x] != -1 && grid[y][x] != p.color {
						t.Fatalf("pixel (%d,%d) claimed by both #%d and #%d", x, y, grid[y][x], p.color)
					}
					grid[y][x] = p.color
				}
			}
		}
	}
	return grid, defs
}

func sixelTestGradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := x * 255 / (w - 1)
			img.Set(x, y, color.RGBA{uint8(r), 0, uint8(255 - r), 255})
		}
	}
	return img
}

func TestNearestXterm256(t *testing.T) {
	cases := []struct {
		r, g, b int
		want    int
	}{
		{0, 0, 0, 16},
		{255, 0, 0, 196},
		{0, 255, 0, 46},
		{0, 0, 255, 21},
		{255, 255, 255, 231},
		{95, 95, 95, 59},     // exact cube entry beats nearest gray (98)
		{128, 128, 128, 244}, // exact gray 8+12*10 beats cube gray 135
		{238, 238, 238, 255},
	}
	for _, tc := range cases {
		if got := nearestXterm256(tc.r, tc.g, tc.b); got != tc.want {
			t.Errorf("nearestXterm256(%d,%d,%d) = %d, want %d", tc.r, tc.g, tc.b, got, tc.want)
		}
	}
}

func TestSixelLinesGradient(t *testing.T) {
	lines, ok := sixelLines(sixelTestGradient(32, 12), 32)
	if !ok {
		t.Fatal("sixelLines returned ok=false for a valid image")
	}
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1 joined DCS line (2 bands)", len(lines))
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "#196;2;100;0;0") {
		t.Errorf("missing red palette definition #196;2;100;0;0 in %q", joined[:80])
	}
	if !strings.Contains(joined, "#21;2;0;0;100") {
		t.Errorf("missing blue palette definition #21;2;0;0;100")
	}
	if !strings.Contains(lines[0], "-#") {
		t.Errorf("joined DCS missing band separator: %q", lines[0][:20])
	}
	grid, defs := sixelTestDecode(t, lines)
	if len(grid) != 12 || len(grid[0]) != 32 {
		t.Fatalf("decoded %dx%d, want 32x12", len(grid[0]), len(grid))
	}
	if defs[196] != [3]int{100, 0, 0} {
		t.Errorf("palette def for 196 = %v, want [100 0 0]", defs[196])
	}
	for y := 0; y < 12; y++ {
		if grid[y][0] != 21 {
			t.Errorf("pixel (0,%d) = #%d, want 21 (pure blue)", y, grid[y][0])
		}
		if grid[y][31] != 196 {
			t.Errorf("pixel (31,%d) = #%d, want 196 (pure red)", y, grid[y][31])
		}
		for x := 0; x < 32; x++ {
			idx := grid[y][x]
			if idx < 0 {
				t.Fatalf("pixel (%d,%d) unexpectedly transparent", x, y)
			}
			sr := x * 255 / 31
			dr, dg, db := sixelTestXtermRGB(idx)
			if d := sr - dr; d < -48 || d > 48 {
				t.Errorf("pixel (%d,%d) red decoded %d, source %d", x, y, dr, sr)
			}
			if dg != 0 {
				t.Errorf("pixel (%d,%d) green decoded %d, source 0", x, y, dg)
			}
			if d := (255 - sr) - db; d < -48 || d > 48 {
				t.Errorf("pixel (%d,%d) blue decoded %d, source %d", x, y, db, 255-sr)
			}
		}
	}
}

func TestSixelLinesDownscale(t *testing.T) {
	lines, ok := sixelLines(sixelTestGradient(64, 24), 32)
	if !ok {
		t.Fatal("sixelLines returned ok=false")
	}
	grid, _ := sixelTestDecode(t, lines)
	// 64x24 scaled to width 32 -> 32x12 (decoder pads bands to 12 rows).
	if len(grid[0]) != 32 {
		t.Fatalf("decoded width %d, want scaled width 32", len(grid[0]))
	}
	if len(grid) != 12 {
		t.Fatalf("decoded height %d, want 12", len(grid))
	}
	for y := 0; y < 12; y++ {
		for x := 0; x < 32; x++ {
			sx := x * 64 / 32 // nearest-neighbor source column
			sr := sx * 255 / 63
			dr, _, db := sixelTestXtermRGB(grid[y][x])
			if d := sr - dr; d < -48 || d > 48 {
				t.Errorf("pixel (%d,%d) red decoded %d, sampled source %d", x, y, dr, sr)
			}
			if d := (255 - sr) - db; d < -48 || d > 48 {
				t.Errorf("pixel (%d,%d) blue decoded %d, sampled source %d", x, y, db, 255-sr)
			}
		}
	}
}

func TestSixelLinesSingleAndTransparent(t *testing.T) {
	red := image.NewRGBA(image.Rect(0, 0, 1, 1))
	red.Set(0, 0, color.RGBA{255, 0, 0, 255})
	lines, ok := sixelLines(red, 16)
	if !ok || len(lines) != 1 {
		t.Fatalf("1x1 opaque: ok=%v lines=%d, want ok and 1 line", ok, len(lines))
	}
	grid, _ := sixelTestDecode(t, lines)
	if len(grid[0]) != 1 || grid[0][0] != 196 {
		t.Fatalf("1x1 opaque decoded width/pixel = %d/%d, want 1/196", len(grid[0]), grid[0][0])
	}
	for y := 1; y < 6; y++ {
		if grid[y][0] != -1 {
			t.Errorf("row %d beyond 1px image should be transparent, got #%d", y, grid[y][0])
		}
	}

	clear := image.NewRGBA(image.Rect(0, 0, 1, 1))
	clear.Set(0, 0, color.RGBA{255, 0, 0, 0})
	lines, ok = sixelLines(clear, 16)
	if !ok {
		t.Fatal("1x1 fully transparent must not fail or panic")
	}
	grid, _ = sixelTestDecode(t, lines)
	for y := 0; y < 6; y++ {
		if grid[y][0] != -1 {
			t.Errorf("transparent pixel row %d decoded #%d, want -1", y, grid[y][0])
		}
	}

	mixed := image.NewRGBA(image.Rect(0, 0, 2, 1))
	mixed.Set(0, 0, color.RGBA{0, 0, 0, 0})
	mixed.Set(1, 0, color.RGBA{0, 255, 0, 255})
	lines, ok = sixelLines(mixed, 2)
	if !ok {
		t.Fatal("mixed transparent/opaque image failed")
	}
	grid, _ = sixelTestDecode(t, lines)
	if grid[0][0] != -1 || grid[0][1] != 46 {
		t.Fatalf("mixed decoded row0 = [%d %d], want [-1 46]", grid[0][0], grid[0][1])
	}
}

func TestSixelLinesCapsHeight(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 1000))
	for y := 0; y < 1000; y++ {
		for x := 0; x < 10; x++ {
			img.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	lines, ok := sixelLines(img, 10)
	if !ok {
		t.Fatal("tall image: ok=false")
	}
	if len(lines) != 1 {
		t.Fatalf("tall image: %d lines, want 1 joined DCS line (100 bands)", len(lines))
	}
	grid, _ := sixelTestDecode(t, lines)
	if len(grid) != 600 || len(grid[0]) != 6 {
		t.Fatalf("decoded %dx%d, want 6x600 after height cap", len(grid[0]), len(grid))
	}
	if grid[0][0] != 196 || grid[599][5] != 196 {
		t.Fatalf("corners = #%d/#%d, want 196 (red)", grid[0][0], grid[599][5])
	}
}

func TestSixelLinesRejectsEmpty(t *testing.T) {
	img := sixelTestGradient(4, 4)
	if _, ok := sixelLines(nil, 10); ok {
		t.Error("nil image: ok=true, want false")
	}
	if _, ok := sixelLines(img, 0); ok {
		t.Error("width 0: ok=true, want false")
	}
	if _, ok := sixelLines(img, -3); ok {
		t.Error("negative width: ok=true, want false")
	}
	if _, ok := sixelLines(image.NewRGBA(image.Rect(0, 0, 0, 0)), 10); ok {
		t.Error("empty bounds: ok=true, want false")
	}
}

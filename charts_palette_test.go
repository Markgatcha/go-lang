package golang

import (
	"strings"
	"testing"
)

// cpStripANSI removes ESC[...m sequences so colored output can be
// compared line-by-line with the plain (Color=false) rendering.
func cpStripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && !((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z')) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func cpSeries(name string, vals ...float64) *Element {
	a := make([]any, len(vals))
	for i, v := range vals {
		a[i] = v
	}
	return cxTestSeries(name, a)
}

func cpBarElement(series ...*Element) *Element {
	raw := make([]any, len(series))
	for i, s := range series {
		raw[i] = s
	}
	return cxTestEl("BarChart",
		cxTestProp{"labels", []any{"a", "b"}},
		cxTestProp{"series", raw},
	)
}

func TestChartPaletteTrueColorSeries0Bar(t *testing.T) {
	r := NewRenderer(40, true, WithColorProfile(ProfileTrueColor))
	e := cpBarElement(cpSeries("S0", 10, 20))
	joined := strings.Join(r.barLines(e, 40), "\n")
	// Series 0 is accent #7AA2F7 = rgb(122,162,247).
	if !strings.Contains(joined, "\x1b[38;2;122;162;247m") {
		t.Errorf("truecolor series 0 bar missing accent SGR 38;2;122;162;247:\n%q", joined)
	}
}

func TestChartPaletteANSI256Series0Bar(t *testing.T) {
	r := NewRenderer(40, true, WithColorProfile(ProfileANSI256))
	e := cpBarElement(cpSeries("S0", 10, 20))
	joined := strings.Join(r.barLines(e, 40), "\n")
	// Accent #7AA2F7 downsamples to xterm-256 color 111.
	if !strings.Contains(joined, "38;5;111") {
		t.Errorf("ANSI256 series 0 bar missing 38;5;111:\n%q", joined)
	}
}

func TestChartPaletteOrderAcrossThreeSeries(t *testing.T) {
	r := NewRenderer(40, true, WithColorProfile(ProfileTrueColor))
	e := cpBarElement(
		cpSeries("S0", 10),
		cpSeries("S1", 20),
		cpSeries("S2", 30),
	)
	joined := strings.Join(r.barLines(e, 40), "\n")
	// Palette order: accent, success (#9ECE6A), warning (#E0AF68).
	wants := []string{
		"38;2;122;162;247",
		"38;2;158;206;106",
		"38;2;224;175;104",
	}
	prev := -1
	for i, want := range wants {
		at := strings.Index(joined, want)
		if at < 0 {
			t.Errorf("series %d color %s missing:\n%q", i, want, joined)
			continue
		}
		if at <= prev {
			t.Errorf("series %d color %s out of palette order (at %d after %d)", i, want, at, prev)
		}
		prev = at
		if got := r.chartCode(i); got != want {
			t.Errorf("chartCode(%d) = %q, want %q", i, got, want)
		}
	}
	// Series codes are distinct, and indexing wraps at the palette length (6).
	if r.chartCode(0) == r.chartCode(1) || r.chartCode(1) == r.chartCode(2) {
		t.Errorf("series codes not distinct: %q %q %q", r.chartCode(0), r.chartCode(1), r.chartCode(2))
	}
	if r.chartCode(6) != r.chartCode(0) {
		t.Errorf("chartCode(6) = %q, want wrap to chartCode(0) = %q", r.chartCode(6), r.chartCode(0))
	}
}

func TestChartPaletteColorOffNoANSI(t *testing.T) {
	r := NewRenderer(40, false, WithColorProfile(ProfileTrueColor))
	if got := r.chartCode(0); got != "" {
		t.Errorf("chartCode with Color=false = %q, want \"\"", got)
	}
	e := cpBarElement(cpSeries("S0", 10, 20), cpSeries("S1", 5, 15))
	joined := strings.Join(r.barLines(e, 40), "\n")
	if strings.Contains(joined, "\x1b[") {
		t.Errorf("Color=false chart lines contain ANSI:\n%q", joined)
	}
}

func TestChartPaletteSingleSeriesShapeUnchanged(t *testing.T) {
	e := cpBarElement(cpSeries("S0", 10, 20))
	plain := NewRenderer(40, false).barLines(e, 40)
	colored := NewRenderer(40, true, WithColorProfile(ProfileTrueColor)).barLines(e, 40)
	if len(colored) != len(plain) {
		t.Fatalf("colored lines %d != plain lines %d", len(colored), len(plain))
	}
	for i := range plain {
		if got := cpStripANSI(colored[i]); got != plain[i] {
			t.Errorf("line %d shape changed:\n colored-stripped: %q\n plain:          %q", i, got, plain[i])
		}
	}
}

func TestChartCodeNilRenderer(t *testing.T) {
	var nr *Renderer
	if got := nr.chartCode(2); got != "" {
		t.Errorf("nil renderer chartCode(2) = %q, want \"\"", got)
	}
}

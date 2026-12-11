package golang

import (
	"strings"
	"testing"
)

type cxTestProp struct {
	k string
	v any
}

func cxTestEl(typ string, props ...cxTestProp) *Element {
	o := NewObject()
	for _, p := range props {
		o.Set(p.k, p.v)
	}
	return &Element{Type: typ, Props: o}
}

func cxTestObj(props ...cxTestProp) *Object {
	o := NewObject()
	for _, p := range props {
		o.Set(p.k, p.v)
	}
	return o
}

func cxTestSeries(name string, vals []any) *Element {
	return cxTestEl("Series", cxTestProp{"name", name}, cxTestProp{"data", vals})
}

func cxTestPoint(x, y float64) *Element {
	return cxTestEl("Point", cxTestProp{"x", x}, cxTestProp{"y", y})
}

func cxTestScatterSeries(name string, pts []any) *Element {
	return cxTestEl("ScatterSeries", cxTestProp{"name", name}, cxTestProp{"points", pts})
}

func cxAssertWithinWidth(t *testing.T, name string, lines []string, width int) {
	t.Helper()
	if len(lines) == 0 {
		t.Errorf("%s: no lines", name)
		return
	}
	for i, l := range lines {
		if width > 0 && visLen(l) > width {
			t.Errorf("%s: line %d visLen %d > width %d: %q", name, i, visLen(l), width, l)
		}
	}
}

func cxAssertContainsAll(t *testing.T, name, joined string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(joined, want) {
			t.Errorf("%s: output missing %q:\n%s", name, want, joined)
		}
	}
}

func cxAssertHasBraille(t *testing.T, name, joined string) {
	t.Helper()
	for _, r := range joined {
		if r >= 0x2800 && r <= 0x28ff && r != 0x2800 {
			return
		}
	}
	t.Errorf("%s: output has no braille plot dots:\n%s", name, joined)
}

func cxJoin(lines []string) string { return strings.Join(lines, "\n") }

func TestRadarChartLinesBasic(t *testing.T) {
	r := NewRenderer(40, false)
	e := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"Speed", "Power", "Range", "Cost"}},
		cxTestProp{"series", []any{
			cxTestSeries("Alpha", []any{float64(80), float64(60), float64(90), float64(40)}),
			cxTestSeries("Beta", []any{float64(50), float64(70), float64(30), float64(60)}),
		}},
	)
	lines := r.radarChartLines(e, 40)
	cxAssertWithinWidth(t, "radar", lines, 40)
	joined := cxJoin(lines)
	cxAssertContainsAll(t, "radar", joined, "Speed", "Power", "Range", "Cost", "Alpha", "Beta", "80")
	cxAssertHasBraille(t, "radar", joined)
}

func TestRadarChartLinesUpstreamSeriesShape(t *testing.T) {
	// Upstream Series is Series(category, values), not {name, data}.
	r := NewRenderer(40, false)
	s := cxTestEl("Series",
		cxTestProp{"category", "Alpha"},
		cxTestProp{"values", []any{float64(10), float64(20), float64(30)}},
	)
	e := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"Speed", "Power", "Range"}},
		cxTestProp{"series", []any{s}},
	)
	lines := r.radarChartLines(e, 40)
	cxAssertWithinWidth(t, "radar-upstream-series", lines, 40)
	joined := cxJoin(lines)
	cxAssertContainsAll(t, "radar-upstream-series", joined, "Speed", "Alpha", "30")
	cxAssertHasBraille(t, "radar-upstream-series", joined)
}

func TestRadialChartLinesBasic(t *testing.T) {
	r := NewRenderer(40, false)
	e := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"North", "East", "South"}},
		cxTestProp{"values", []any{float64(80), float64(40), float64(20)}},
	)
	lines := r.radialChartLines(e, 40)
	cxAssertWithinWidth(t, "radial", lines, 40)
	joined := cxJoin(lines)
	// 80 / (80+40+20) = 57.1% -> "(57%)"
	cxAssertContainsAll(t, "radial", joined, "North", "East", "South", "80", "(57%)", "█")
	cxAssertHasBraille(t, "radial", joined)
}

func TestScatterChartLinesBasic(t *testing.T) {
	r := NewRenderer(40, false)
	e := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{
			cxTestScatterSeries("Alpha", []any{cxTestPoint(1, 2), cxTestPoint(2, 5), cxTestPoint(3, 3)}),
			cxTestScatterSeries("Beta", []any{cxTestPoint(5, 8), cxTestPoint(6, 4)}),
		}},
		cxTestProp{"xLabel", "Weight"},
		cxTestProp{"yLabel", "Score"},
	)
	lines := r.scatterChartLines(e, 40)
	cxAssertWithinWidth(t, "scatter", lines, 40)
	joined := cxJoin(lines)
	cxAssertContainsAll(t, "scatter", joined, "Alpha", "Beta", "Weight", "Score", "┤")
	cxAssertHasBraille(t, "scatter", joined)
}

func TestScatterChartLinesObjectPoints(t *testing.T) {
	// Datasets/points as plain objects {name, points:[{x,y,z}]}.
	r := NewRenderer(40, false)
	ds := cxTestObj(
		cxTestProp{"name", "Gamma"},
		cxTestProp{"points", []any{
			cxTestObj(cxTestProp{"x", float64(1)}, cxTestProp{"y", float64(1)}, cxTestProp{"z", float64(9)}),
			cxTestObj(cxTestProp{"x", float64(4)}, cxTestProp{"y", float64(6)}),
		}},
	)
	e := cxTestEl("ScatterChart", cxTestProp{"datasets", []any{ds}})
	lines := r.scatterChartLines(e, 40)
	cxAssertWithinWidth(t, "scatter-objects", lines, 40)
	joined := cxJoin(lines)
	cxAssertContainsAll(t, "scatter-objects", joined, "Gamma")
	cxAssertHasBraille(t, "scatter-objects", joined)
}

func TestChartsExtraEmptyNegativeAndNil(t *testing.T) {
	r := NewRenderer(40, false)

	empty := r.radarChartLines(cxTestEl("RadarChart"), 40)
	cxAssertWithinWidth(t, "radar-empty", empty, 40)
	cxAssertContainsAll(t, "radar-empty", cxJoin(empty), "(empty chart)")

	negRadar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"Speed", "Power", "Range"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(-5), float64(0), float64(10)})}},
	)
	lines := r.radarChartLines(negRadar, 40)
	cxAssertWithinWidth(t, "radar-negative", lines, 40)
	cxAssertContainsAll(t, "radar-negative", cxJoin(lines), "Speed", "-5")
	cxAssertHasBraille(t, "radar-negative", cxJoin(lines))

	negRadial := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"North", "East"}},
		cxTestProp{"values", []any{float64(-10), float64(0)}},
	)
	lines = r.radialChartLines(negRadial, 40)
	cxAssertWithinWidth(t, "radial-negative", lines, 40)
	cxAssertContainsAll(t, "radial-negative", cxJoin(lines), "North", "East")

	emptyRadial := r.radialChartLines(cxTestEl("RadialChart"), 40)
	cxAssertContainsAll(t, "radial-empty", cxJoin(emptyRadial), "(empty chart)")

	emptyScatter := r.scatterChartLines(cxTestEl("ScatterChart"), 40)
	cxAssertContainsAll(t, "scatter-empty", cxJoin(emptyScatter), "(empty chart)")

	single := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Only", []any{cxTestPoint(5, 5)})}},
	)
	lines = r.scatterChartLines(single, 40)
	cxAssertWithinWidth(t, "scatter-single", lines, 40)
	cxAssertHasBraille(t, "scatter-single", cxJoin(lines))

	negScatter := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Neg", []any{cxTestPoint(-2, -3), cxTestPoint(3, 4)})}},
	)
	lines = r.scatterChartLines(negScatter, 40)
	cxAssertWithinWidth(t, "scatter-negative", lines, 40)
	cxAssertHasBraille(t, "scatter-negative", cxJoin(lines))

	// Nil elements and zero width must not panic.
	_ = r.radarChartLines(nil, 40)
	_ = r.radialChartLines(nil, 40)
	_ = r.scatterChartLines(nil, 40)
	_ = r.radarChartLines(negRadar, 0)
	_ = r.radialChartLines(negRadial, 0)
	_ = r.scatterChartLines(negScatter, 0)
}

func TestChartsExtraWidths(t *testing.T) {
	r := NewRenderer(80, true)
	radar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"Speed", "Power", "Range", "Cost"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(80), float64(60), float64(90), float64(40)})}},
	)
	radial := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"North", "East", "South"}},
		cxTestProp{"values", []any{float64(80), float64(40), float64(20)}},
	)
	scatter := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Alpha", []any{cxTestPoint(1, 2), cxTestPoint(9, 7)})}},
		cxTestProp{"xLabel", "Weight"},
		cxTestProp{"yLabel", "Score"},
	)
	for _, w := range []int{8, 12, 20, 40, 80} {
		cxAssertWithinWidth(t, "radar", r.radarChartLines(radar, w), w)
		cxAssertWithinWidth(t, "radial", r.radialChartLines(radial, w), w)
		cxAssertWithinWidth(t, "scatter", r.scatterChartLines(scatter, w), w)
	}
}

package golang

import (
	"math"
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

func cxCountDotted(joined string) int {
	n := 0
	for _, r := range joined {
		if r > 0x2800 && r <= 0x28ff {
			n++
		}
	}
	return n
}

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

// Edge cases probed for w16-charts: single-point / flat / all-negative /
// huge & tiny ranges / NaN+Inf / degenerate width & height. None of
// these may panic or divide by zero; degenerate data renders the flat
// "(empty chart)" placeholder or a flat ring, matching existing style.

func TestChartsExtraSinglePointAndFlat(t *testing.T) {
	r := NewRenderer(40, false)

	// Radar with a single axis.
	oneAxis := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"Only"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(42)})}},
	)
	lines := r.radarChartLines(oneAxis, 40)
	cxAssertWithinWidth(t, "radar-one-axis", lines, 40)
	cxAssertContainsAll(t, "radar-one-axis", cxJoin(lines), "Only", "42")

	// Radar with all-equal values: full polygon at the ring.
	allEqual := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"A", "B", "C"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(7), float64(7), float64(7)})}},
	)
	lines = r.radarChartLines(allEqual, 40)
	cxAssertWithinWidth(t, "radar-all-equal", lines, 40)
	cxAssertContainsAll(t, "radar-all-equal", cxJoin(lines), "A", "B", "C", "7")
	cxAssertHasBraille(t, "radar-all-equal", cxJoin(lines))

	// Radial with a single value is 100%.
	oneVal := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A"}},
		cxTestProp{"values", []any{float64(10)}},
	)
	lines = r.radialChartLines(oneVal, 40)
	cxAssertWithinWidth(t, "radial-one-value", lines, 40)
	cxAssertContainsAll(t, "radial-one-value", cxJoin(lines), "A", "10", "(100%)")

	// Radial with all-equal values splits evenly.
	eq := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A", "B"}},
		cxTestProp{"values", []any{float64(5), float64(5)}},
	)
	lines = r.radialChartLines(eq, 40)
	cxAssertContainsAll(t, "radial-all-equal", cxJoin(lines), "(50%)")

	// Radial with all-zero values: flat placeholder ring + labels, no panic.
	zeros := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A", "B"}},
		cxTestProp{"values", []any{float64(0), float64(0)}},
	)
	lines = r.radialChartLines(zeros, 40)
	cxAssertWithinWidth(t, "radial-zeros", lines, 40)
	cxAssertContainsAll(t, "radial-zeros", cxJoin(lines), "A", "B")

	// Scatter with three identical points (min == max on both axes).
	samePts := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Same", []any{
			cxTestPoint(5, 5), cxTestPoint(5, 5), cxTestPoint(5, 5),
		})}},
	)
	lines = r.scatterChartLines(samePts, 40)
	cxAssertWithinWidth(t, "scatter-identical", lines, 40)
	cxAssertHasBraille(t, "scatter-identical", cxJoin(lines))

	// Scatter with a tiny (but non-zero) range.
	tiny := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Tiny", []any{
			cxTestPoint(1e-9, 1e-9), cxTestPoint(2e-9, 2e-9),
		})}},
	)
	lines = r.scatterChartLines(tiny, 40)
	cxAssertWithinWidth(t, "scatter-tiny-range", lines, 40)
	cxAssertHasBraille(t, "scatter-tiny-range", cxJoin(lines))
	if n := cxCountDotted(cxJoin(lines)); n < 2 {
		t.Errorf("scatter-tiny-range: only %d dotted cells, want >= 2:\n%s", n, cxJoin(lines))
	}
}

func TestChartsExtraHugeRanges(t *testing.T) {
	r := NewRenderer(40, false)

	// A single scatter point at a huge value: min == max and min-1/max+1
	// are no-ops at this magnitude, so normalization must not divide by
	// zero and lose the point.
	hugeSingle := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Huge", []any{cxTestPoint(1e20, 1e20)})}},
	)
	lines := r.scatterChartLines(hugeSingle, 40)
	cxAssertWithinWidth(t, "scatter-huge-single", lines, 40)
	cxAssertHasBraille(t, "scatter-huge-single", cxJoin(lines))

	// The extreme case: a single point at MaxFloat64. Its axis labels
	// are ~309 digits, so at width 40 the plot itself truncates away
	// (within-width contract only); at width 400 the point is visible.
	maxSingle := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Max", []any{cxTestPoint(math.MaxFloat64, math.MaxFloat64)})}},
	)
	cxAssertWithinWidth(t, "scatter-max-single-40", r.scatterChartLines(maxSingle, 40), 40)
	lines = r.scatterChartLines(maxSingle, 400)
	cxAssertWithinWidth(t, "scatter-max-single", lines, 400)
	cxAssertHasBraille(t, "scatter-max-single", cxJoin(lines))

	// Range overflow: max-min overflows to +Inf for -1e308..1e308, which
	// must not lose the max point or clump the center point to the edge.
	hugeRange := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Range", []any{
			cxTestPoint(-1e308, -1e308), cxTestPoint(0, 0), cxTestPoint(1e308, 1e308),
		})}},
	)
	cxAssertWithinWidth(t, "scatter-huge-range-40", r.scatterChartLines(hugeRange, 40), 40)
	lines = r.scatterChartLines(hugeRange, 400)
	cxAssertWithinWidth(t, "scatter-huge-range", lines, 400)
	cxAssertHasBraille(t, "scatter-huge-range", cxJoin(lines))
	if n := cxCountDotted(cxJoin(lines)); n < 2 {
		t.Errorf("scatter-huge-range: only %d dotted cells, want >= 2 (points lost/clumped):\n%s", n, cxJoin(lines))
	}

	// Radial percentages must not overflow to +Inf total: two MaxFloat64
	// values are 50% each, not 0%.
	maxRadial := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A", "B"}},
		cxTestProp{"values", []any{math.MaxFloat64, math.MaxFloat64}},
	)
	cxAssertWithinWidth(t, "radial-max-values-40", r.radialChartLines(maxRadial, 40), 40)
	lines = r.radialChartLines(maxRadial, 400)
	cxAssertWithinWidth(t, "radial-max-values", lines, 400)
	cxAssertContainsAll(t, "radial-max-values", cxJoin(lines), "(50%)")

	// Radar with huge values still normalizes against the max.
	hugeRadar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"A", "B", "C"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{math.MaxFloat64, math.MaxFloat64 / 2, 0})}},
	)
	lines = r.radarChartLines(hugeRadar, 40)
	cxAssertWithinWidth(t, "radar-huge-values", lines, 40)
	cxAssertHasBraille(t, "radar-huge-values", cxJoin(lines))
}

func TestChartsExtraAllNegative(t *testing.T) {
	r := NewRenderer(40, false)

	negRadar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"A", "B", "C"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(-10), float64(-5), float64(-1)})}},
	)
	lines := r.radarChartLines(negRadar, 40)
	cxAssertWithinWidth(t, "radar-all-negative", lines, 40)
	cxAssertContainsAll(t, "radar-all-negative", cxJoin(lines), "A", "-10", "-1")

	negRadial := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A", "B"}},
		cxTestProp{"values", []any{float64(-10), float64(-2)}},
	)
	lines = r.radialChartLines(negRadial, 40)
	cxAssertWithinWidth(t, "radial-all-negative", lines, 40)
	cxAssertContainsAll(t, "radial-all-negative", cxJoin(lines), "A", "B", "-10")

	// Both points in the negative quadrant.
	negScatter := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Neg", []any{
			cxTestPoint(-5, -5), cxTestPoint(-1, -2),
		})}},
	)
	lines = r.scatterChartLines(negScatter, 40)
	cxAssertWithinWidth(t, "scatter-all-negative", lines, 40)
	cxAssertHasBraille(t, "scatter-all-negative", cxJoin(lines))
}

func TestChartsExtraNaNInfInputs(t *testing.T) {
	r := NewRenderer(40, false)

	// NaN/Inf entries in a radar series (via []any) render as 0/flat;
	// the valid entry still shows.
	nanRadar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"A", "B", "C", "D"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{math.NaN(), math.Inf(1), math.Inf(-1), float64(5)})}},
	)
	lines := r.radarChartLines(nanRadar, 40)
	cxAssertWithinWidth(t, "radar-nan-inf", lines, 40)
	cxAssertContainsAll(t, "radar-nan-inf", cxJoin(lines), "A", "5")

	// String forms parse to NaN/Inf and are rejected the same way.
	strRadar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"A", "B", "C"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{"NaN", "+Inf", "3"})}},
	)
	lines = r.radarChartLines(strRadar, 40)
	cxAssertWithinWidth(t, "radar-nan-inf-strings", lines, 40)
	cxAssertContainsAll(t, "radar-nan-inf-strings", cxJoin(lines), "3")

	nanRadial := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A", "B", "C"}},
		cxTestProp{"values", []any{math.NaN(), math.Inf(1), float64(50)}},
	)
	lines = r.radialChartLines(nanRadial, 40)
	cxAssertWithinWidth(t, "radial-nan-inf", lines, 40)
	cxAssertContainsAll(t, "radial-nan-inf", cxJoin(lines), "C", "50", "(100%)")

	// A scatter point with a NaN coordinate is dropped; valid points render.
	nanScatter := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Pts", []any{
			cxTestPoint(math.NaN(), 1), cxTestPoint(1, math.Inf(1)), cxTestPoint(2, 3), cxTestPoint(4, 1),
		})}},
	)
	lines = r.scatterChartLines(nanScatter, 40)
	cxAssertWithinWidth(t, "scatter-nan-inf-points", lines, 40)
	cxAssertHasBraille(t, "scatter-nan-inf-points", cxJoin(lines))

	// All points invalid -> empty placeholder, not a blank plot.
	allNan := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Pts", []any{cxTestPoint(math.NaN(), math.NaN())})}},
	)
	lines = r.scatterChartLines(allNan, 40)
	cxAssertContainsAll(t, "scatter-all-nan", cxJoin(lines), "(empty chart)")

	// Pair-shaped points with NaN/Inf coordinates are dropped too.
	pairScatter := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{[]any{
			[]any{math.NaN(), float64(1)},
			[]any{float64(2), float64(3)},
			[]any{float64(4), float64(1)},
		}}},
	)
	lines = r.scatterChartLines(pairScatter, 40)
	cxAssertWithinWidth(t, "scatter-nan-pair", lines, 40)
	cxAssertHasBraille(t, "scatter-nan-pair", cxJoin(lines))
}

func TestChartsExtraDegenerateWidthsHeights(t *testing.T) {
	r := NewRenderer(40, false)
	radar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"Speed", "Power", "Range"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(80), float64(60), float64(90)})}},
	)
	radial := cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"North", "East"}},
		cxTestProp{"values", []any{float64(80), float64(40)}},
	)
	scatter := cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Alpha", []any{cxTestPoint(1, 2), cxTestPoint(9, 7)})}},
	)

	// Width 1 truncates to one visible cell per line.
	for _, w := range []int{1, 2} {
		cxAssertWithinWidth(t, "radar-tiny-width", r.radarChartLines(radar, w), w)
		cxAssertWithinWidth(t, "radial-tiny-width", r.radialChartLines(radial, w), w)
		cxAssertWithinWidth(t, "scatter-tiny-width", r.scatterChartLines(scatter, w), w)
	}
	// Width 0 / negative: no truncation constraint, but must not panic
	// and must still produce lines.
	for _, w := range []int{0, -1, -40} {
		if lines := r.radarChartLines(radar, w); len(lines) == 0 {
			t.Errorf("radar width %d: no lines", w)
		}
		if lines := r.radialChartLines(radial, w); len(lines) == 0 {
			t.Errorf("radial width %d: no lines", w)
		}
		if lines := r.scatterChartLines(scatter, w); len(lines) == 0 {
			t.Errorf("scatter width %d: no lines", w)
		}
	}

	// Weird height props (0, 1, negative, huge, NaN, non-numeric) clamp
	// or fall back to the default instead of panicking.
	for _, h := range []any{float64(0), float64(1), float64(-3), float64(1000), math.NaN(), "abc", "3"} {
		re := cxTestEl("RadarChart",
			cxTestProp{"labels", []any{"A", "B", "C"}},
			cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(1), float64(2), float64(3)})}},
			cxTestProp{"height", h},
		)
		cxAssertWithinWidth(t, "radar-height", r.radarChartLines(re, 40), 40)
		se := cxTestEl("ScatterChart",
			cxTestProp{"datasets", []any{cxTestScatterSeries("Alpha", []any{cxTestPoint(1, 2), cxTestPoint(9, 7)})}},
			cxTestProp{"height", h},
		)
		cxAssertWithinWidth(t, "scatter-height", r.scatterChartLines(se, 40), 40)
	}
}

func TestChartsExtraZeroValueAndNilRenderer(t *testing.T) {
	r := NewRenderer(40, false)

	// Elements with nil Props (hand-built zero values) render empty.
	for _, tc := range []struct {
		name  string
		lines []string
	}{
		{"radar-zero", r.radarChartLines(&Element{Type: "RadarChart"}, 40)},
		{"radial-zero", r.radialChartLines(&Element{Type: "RadialChart"}, 40)},
		{"scatter-zero", r.scatterChartLines(&Element{Type: "ScatterChart"}, 40)},
	} {
		cxAssertContainsAll(t, tc.name, cxJoin(tc.lines), "(empty chart)")
	}

	// A nil *Renderer receiver is tolerated (guarded at entry).
	var nr *Renderer
	radar := cxTestEl("RadarChart",
		cxTestProp{"labels", []any{"A", "B"}},
		cxTestProp{"series", []any{cxTestSeries("Alpha", []any{float64(1), float64(2)})}},
	)
	_ = nr.radarChartLines(radar, 40)
	_ = nr.radialChartLines(radialElForNilTest(), 40)
	_ = nr.scatterChartLines(scatterElForNilTest(), 40)
	_ = nr.radarChartLines(nil, 40)
}

func radialElForNilTest() *Element {
	return cxTestEl("RadialChart",
		cxTestProp{"labels", []any{"A", "B"}},
		cxTestProp{"values", []any{float64(1), float64(2)}},
	)
}

func scatterElForNilTest() *Element {
	return cxTestEl("ScatterChart",
		cxTestProp{"datasets", []any{cxTestScatterSeries("Alpha", []any{cxTestPoint(1, 2), cxTestPoint(3, 4)})}},
	)
}

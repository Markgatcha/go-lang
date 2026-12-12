package golang

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Terminal renderers for the upstream OpenUI RadarChart, RadialChart and
// ScatterChart components (plus their ScatterSeries/Point data shapes).
// These are additive helpers: the library specs and render dispatch live
// elsewhere. All three reuse the braille plotting pattern from
// lineChartLines (charts.go) and never emit a line wider than the
// requested width (see cxFinishLines).

// --- shared helpers ---

func cxPlotWidth(width int) int {
	if width < 8 {
		return 8
	}
	return width
}

// cxFinishLines truncates every line to width when width > 0. Geometry is
// computed against a clamped plot width, so tiny widths crop rather than
// overflow.
func cxFinishLines(lines []string, width int) []string {
	if width <= 0 {
		return lines
	}
	for i := range lines {
		lines[i] = truncVis(lines[i], width)
	}
	return lines
}

func cxNumber(v any) (float64, bool) {
	f, ok := anyFloat(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func cxNumberOr0(v any) float64 {
	f, _ := cxNumber(v)
	return f
}

func cxFmtNum(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func cxClamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// cxListOf is anyList extended for the slice types hand-built callers may
// use ([]*Element, []*Object, []string, []float64). Parsed OpenUI values
// are []any, which passes through unchanged.
func cxListOf(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	case []*Element:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = e
		}
		return out
	case []*Object:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = e
		}
		return out
	case []string:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = e
		}
		return out
	case []float64:
		return []any{t}
	default:
		return []any{v}
	}
}

func cxStringList(r *Renderer, v any) []string {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []string:
		if len(t) == 0 {
			return nil
		}
		out := make([]string, len(t))
		copy(out, t)
		return out
	case []float64:
		out := make([]string, len(t))
		for i, e := range t {
			out[i] = cxFmtNum(e)
		}
		return out
	}
	list := anyList(v)
	if len(list) == 0 {
		return nil
	}
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = r.anyText(e)
	}
	return out
}

// cxNumericList preserves positions: nil/non-numeric entries become 0
// rather than being dropped, so axis alignment survives missing values.
func cxNumericList(v any) []float64 {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		out := make([]float64, len(t))
		for i, e := range t {
			out[i] = cxNumberOr0(e)
		}
		return out
	case []float64:
		out := make([]float64, len(t))
		for i, e := range t {
			out[i] = cxNumberOr0(e)
		}
		return out
	case []int:
		out := make([]float64, len(t))
		for i, e := range t {
			out[i] = float64(e)
		}
		return out
	case []int64:
		out := make([]float64, len(t))
		for i, e := range t {
			out[i] = float64(e)
		}
		return out
	case []string:
		out := make([]float64, len(t))
		for i, e := range t {
			out[i] = cxNumberOr0(e)
		}
		return out
	default:
		if f, ok := cxNumber(v); ok {
			return []float64{f}
		}
		return nil
	}
}

// cxExtractSeriesAlt reads a series in either the local Series shape
// {name, data} or the upstream shape {category, values} (also {label,
// values} objects), from an *Element, *Object or plain slice.
func cxExtractSeriesAlt(r *Renderer, elem any) (string, []float64) {
	var name string
	var vals []float64
	switch t := elem.(type) {
	case *Element:
		if t == nil {
			return "", nil
		}
		for _, k := range []string{"name", "category", "label", "title"} {
			if v := t.Get(k); v != nil {
				if s := r.anyText(v); s != "" {
					name = s
					break
				}
			}
		}
		for _, k := range []string{"data", "values", "series"} {
			if v := t.Get(k); v != nil {
				vals = cxNumericList(v)
				break
			}
		}
	case *Object:
		if t == nil {
			return "", nil
		}
		for _, k := range []string{"name", "category", "label", "title"} {
			if v, ok := t.Get(k); ok {
				if s := r.anyText(v); s != "" {
					name = s
					break
				}
			}
		}
		for _, k := range []string{"data", "values", "series"} {
			if v, ok := t.Get(k); ok {
				vals = cxNumericList(v)
				break
			}
		}
	default:
		vals = cxNumericList(elem)
	}
	return name, vals
}

// cxParseChartSeries is parseChartAny plus a patch pass for shapes it
// does not read: Series{category, values} elements/objects and plain
// []float64 series. Labels are re-read with cxStringList so []string
// hand-built props work too.
func cxParseChartSeries(r *Renderer, labelsAny, seriesAny any) ([]string, []chartSeries) {
	labels := cxStringList(r, labelsAny)
	parsedLabels, series := parseChartAny(r, labelsAny, seriesAny)
	if len(labels) == 0 {
		labels = parsedLabels
	}
	raw := cxListOf(seriesAny)
	if len(raw) > 0 {
		allNumbers := true
		for _, e := range raw {
			if _, ok := anyFloat(e); !ok {
				allNumbers = false
				break
			}
		}
		if allNumbers {
			return labels, series
		}
	}
	if len(series) == 0 {
		for _, elem := range raw {
			if elem == nil {
				continue
			}
			name, vals := cxExtractSeriesAlt(r, elem)
			series = append(series, chartSeries{name: name, vals: vals})
		}
		return labels, series
	}
	for i, elem := range raw {
		if i >= len(series) {
			break
		}
		if elem == nil {
			continue
		}
		name, vals := cxExtractSeriesAlt(r, elem)
		if series[i].name == "" && name != "" {
			series[i].name = name
		}
		// Prefer the position-preserving extraction when it is longer
		// (parseChartAny drops nils, which would shift radar axes).
		if len(vals) > len(series[i].vals) {
			series[i].vals = vals
		}
	}
	return labels, series
}

func cxPropText(r *Renderer, e *Element, name string) string {
	if e == nil {
		return ""
	}
	if v := e.Get(name); v != nil {
		return r.anyText(v)
	}
	return ""
}

// --- braille polar helpers (RadarChart / RadialChart) ---

func cxNewBoolGrid(rows, cols int) [][]bool {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	grid := make([][]bool, rows)
	for i := range grid {
		grid[i] = make([]bool, cols)
	}
	return grid
}

func cxMarkDot(grid [][]bool, x, y float64) {
	if len(grid) == 0 {
		return
	}
	ix := int(math.Round(x))
	iy := int(math.Round(y))
	if iy < 0 || iy >= len(grid) {
		return
	}
	if ix < 0 || ix >= len(grid[iy]) {
		return
	}
	grid[iy][ix] = true
}

func cxMarkSegment(grid [][]bool, x0, y0, x1, y1 float64) {
	steps := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))*2) + 1
	if steps < 1 {
		steps = 1
	}
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		cxMarkDot(grid, x0+(x1-x0)*t, y0+(y1-y0)*t)
	}
}

func cxPolarXY(cx, cy, rx, ry, angle, frac float64) (float64, float64) {
	return cx + math.Cos(angle)*rx*frac, cy + math.Sin(angle)*ry*frac
}

func cxMarkRing(grid [][]bool, cx, cy, rx, ry, frac float64) {
	steps := int(math.Max(rx, ry)*2*math.Pi*frac) + 16
	var px, py float64
	hasPrev := false
	for s := 0; s <= steps; s++ {
		ang := -math.Pi/2 + float64(s)/float64(steps)*2*math.Pi
		x, y := cxPolarXY(cx, cy, rx, ry, ang, frac)
		cxMarkDot(grid, x, y)
		if hasPrev {
			cxMarkSegment(grid, px, py, x, y)
		}
		px, py = x, y
		hasPrev = true
	}
}

// cxPolarDotRows sizes the polar plot: an explicit height prop wins
// (clamped like lineChartLines), otherwise roughly the width in dots
// (capped), clamped to [12, 40].
func cxPolarDotRows(e *Element, w int) int {
	if e != nil {
		if v := e.Get("height"); v != nil {
			if d := int(anyNum(v, 0)); d > 0 {
				if d < 8 {
					return 8
				}
				if d > 40 {
					return 40
				}
				return d
			}
		}
	}
	d := w
	if d < 12 {
		d = 12
	}
	if d > 40 {
		d = 40
	}
	return d
}

func cxBrailleLines(grid [][]bool, plotCells int) []string {
	if plotCells < 1 {
		plotCells = 1
	}
	cellRows := (len(grid) + 3) / 4
	lines := make([]string, 0, cellRows)
	for cr := 0; cr < cellRows; cr++ {
		var row strings.Builder
		row.Grow(plotCells)
		for cx := 0; cx < plotCells; cx++ {
			row.WriteRune(brailleCell(grid, cr, cx))
		}
		lines = append(lines, row.String())
	}
	return lines
}

func cxNorm(v, maxV float64) float64 {
	if maxV <= 0 {
		return 0
	}
	return cxClamp(v/maxV, 0, 1)
}

// cxFrac normalizes v into [0,1] over [lo,hi] for scatter axes. Unlike
// the naive ratio it stays finite where that ratio does not: a zero
// range (identical huge values, where lo-1/hi+1 are no-ops) centers
// the point instead of dividing by zero, and a range that overflows
// to +Inf (lo=-1e308, hi=+1e308) is halved first so the extremes and
// center do not collapse onto one edge or vanish.
func cxFrac(v, lo, hi float64) float64 {
	if hi <= lo {
		return 0.5
	}
	f := (v - lo) / (hi - lo)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		f = (v*0.5 - lo*0.5) / (hi*0.5 - lo*0.5)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0.5
	}
	return cxClamp(f, 0, 1)
}

// --- RadarChart ---

// radarChartLines renders RadarChart(labels, series) as a labeled spoke
// plot: a braille polar grid with one spoke per axis label, an outer
// guide ring, and each series drawn as the polygon joining its
// normalized values on adjacent axes. A legend (when series are named)
// sits above the plot and one row per axis below it lists the label and
// every series value, so the braille plot never has to carry text.
func (r *Renderer) radarChartLines(e *Element, width int) []string {
	if r == nil {
		r = &Renderer{}
	}
	if e == nil {
		return cxFinishLines([]string{r.styled("(empty chart)", "2")}, width)
	}
	w := cxPlotWidth(width)
	labels, series := cxParseChartSeries(r, e.Get("labels"), e.Get("series"))
	if len(series) == 0 {
		if ds := e.Get("datasets"); ds != nil {
			_, series = cxParseChartSeries(r, e.Get("labels"), ds)
		}
	}
	total := 0
	maxV := 0.0
	axes := len(labels)
	for _, s := range series {
		total += len(s.vals)
		if len(s.vals) > axes {
			axes = len(s.vals)
		}
		for _, v := range s.vals {
			if f, ok := cxNumber(v); ok && f > maxV {
				maxV = f
			}
		}
	}
	if total == 0 || axes == 0 {
		return cxFinishLines([]string{r.styled("(empty chart)", "2")}, width)
	}
	labelFor := func(i int) string {
		if i < len(labels) && labels[i] != "" {
			return labels[i]
		}
		return fmt.Sprintf("#%d", i+1)
	}

	var lines []string
	for si, s := range series {
		name := s.name
		if name == "" && len(series) > 1 {
			name = fmt.Sprintf("Series %d", si+1)
		}
		if name != "" {
			lines = append(lines, r.styled("█", chartCodes[si%len(chartCodes)])+" "+name)
		}
	}

	plotCells := w
	dotCols := plotCells * 2
	dotRows := cxPolarDotRows(e, w)
	grid := cxNewBoolGrid(dotRows, dotCols)
	cxDot := float64(dotCols-1) / 2
	cyDot := float64(dotRows-1) / 2
	rx, ry := cxDot, cyDot
	if rx < 2 {
		rx = 2
	}
	if ry < 2 {
		ry = 2
	}
	angleFor := func(i int) float64 {
		if axes <= 0 {
			return -math.Pi / 2
		}
		return -math.Pi/2 + float64(i)*2*math.Pi/float64(axes)
	}
	for i := 0; i < axes; i++ {
		ex, ey := cxPolarXY(cxDot, cyDot, rx, ry, angleFor(i), 1)
		cxMarkSegment(grid, cxDot, cyDot, ex, ey)
	}
	cxMarkRing(grid, cxDot, cyDot, rx, ry, 1)
	for _, s := range series {
		if axes == 1 {
			v := 0.0
			if len(s.vals) > 0 {
				v = s.vals[0]
			}
			ex, ey := cxPolarXY(cxDot, cyDot, rx, ry, angleFor(0), cxNorm(v, maxV))
			cxMarkSegment(grid, cxDot, cyDot, ex, ey)
			continue
		}
		pts := make([][2]float64, axes)
		for i := 0; i < axes; i++ {
			v := 0.0
			if i < len(s.vals) {
				v = s.vals[i]
			}
			pts[i][0], pts[i][1] = cxPolarXY(cxDot, cyDot, rx, ry, angleFor(i), cxNorm(v, maxV))
		}
		for i := 0; i < axes; i++ {
			n := (i + 1) % axes
			cxMarkSegment(grid, pts[i][0], pts[i][1], pts[n][0], pts[n][1])
		}
	}
	lines = append(lines, cxBrailleLines(grid, plotCells)...)

	labelW := 0
	for i := 0; i < axes; i++ {
		if n := visLen(labelFor(i)); n > labelW {
			labelW = n
		}
	}
	for i := 0; i < axes; i++ {
		var b strings.Builder
		b.WriteString(padVis(labelFor(i), labelW))
		b.WriteString(" ")
		for si, s := range series {
			if si > 0 {
				b.WriteString(" ")
			}
			b.WriteString(r.styled("█", chartCodes[si%len(chartCodes)]))
			if i < len(s.vals) {
				b.WriteString(cxFmtNum(s.vals[i]))
			} else {
				b.WriteString("-")
			}
		}
		lines = append(lines, b.String())
	}
	return cxFinishLines(lines, width)
}

// --- RadialChart ---

func cxRadialValues(r *Renderer, e *Element) []float64 {
	for _, k := range []string{"values", "data"} {
		if v := e.Get(k); v != nil {
			if vals := cxNumericList(v); len(vals) > 0 {
				return vals
			}
		}
	}
	_, series := cxParseChartSeries(r, e.Get("labels"), e.Get("series"))
	for _, s := range series {
		if len(s.vals) > 0 {
			return s.vals
		}
	}
	return nil
}

// radialChartLines renders RadialChart(labels, values) as radial bars:
// a braille polar plot where each label is a spoke from the center whose
// length is the value scaled to the maximum, capped by the outer guide
// ring, followed by one labeled proportional bar row per value with its
// value and percentage of the total.
func (r *Renderer) radialChartLines(e *Element, width int) []string {
	if r == nil {
		r = &Renderer{}
	}
	if e == nil {
		return cxFinishLines([]string{r.styled("(empty chart)", "2")}, width)
	}
	w := cxPlotWidth(width)
	labels := cxStringList(r, e.Get("labels"))
	values := cxRadialValues(r, e)
	if len(values) == 0 {
		return cxFinishLines([]string{r.styled("(empty chart)", "2")}, width)
	}
	axes := len(labels)
	if len(values) > axes {
		axes = len(values)
	}
	maxV := 0.0
	for _, v := range values {
		if f, ok := cxNumber(v); ok && f > maxV {
			maxV = f
		}
	}
	// Sum positives scaled by maxV: an unscaled sum of two huge values
	// overflows to +Inf and would report every percentage as 0%.
	totalPos := 0.0
	if maxV > 0 {
		for _, v := range values {
			if f, ok := cxNumber(v); ok && f > 0 {
				totalPos += f / maxV
			}
		}
	}
	labelFor := func(i int) string {
		if i < len(labels) && labels[i] != "" {
			return labels[i]
		}
		return fmt.Sprintf("#%d", i+1)
	}

	plotCells := w
	dotCols := plotCells * 2
	dotRows := cxPolarDotRows(e, w)
	grid := cxNewBoolGrid(dotRows, dotCols)
	cxDot := float64(dotCols-1) / 2
	cyDot := float64(dotRows-1) / 2
	rx, ry := cxDot, cyDot
	if rx < 2 {
		rx = 2
	}
	if ry < 2 {
		ry = 2
	}
	cxMarkRing(grid, cxDot, cyDot, rx, ry, 1)
	for i := 0; i < axes; i++ {
		ang := -math.Pi / 2
		if axes > 0 {
			ang = -math.Pi/2 + float64(i)*2*math.Pi/float64(axes)
		}
		v := 0.0
		if i < len(values) {
			v = values[i]
		}
		ex, ey := cxPolarXY(cxDot, cyDot, rx, ry, ang, cxNorm(v, maxV))
		cxMarkSegment(grid, cxDot, cyDot, ex, ey)
		cxMarkDot(grid, ex, ey)
		cxMarkDot(grid, ex+1, ey)
		cxMarkDot(grid, ex-1, ey)
		cxMarkDot(grid, ex, ey+1)
		cxMarkDot(grid, ex, ey-1)
	}
	lines := cxBrailleLines(grid, plotCells)

	labelW := 0
	for i := 0; i < axes; i++ {
		if n := visLen(labelFor(i)); n > labelW {
			labelW = n
		}
	}
	for i := 0; i < axes; i++ {
		v := 0.0
		if i < len(values) {
			v = values[i]
		}
		num := cxFmtNum(v)
		pct := ""
		if totalPos > 0 {
			p := int(math.Round(100 * (cxClamp(v, 0, math.MaxFloat64) / maxV) / totalPos))
			pct = fmt.Sprintf(" (%d%%)", p)
		}
		barArea := w - labelW - 1 - 1 - len(num) - len(pct)
		if barArea < 5 {
			barArea = 5
		}
		barLen := 0
		if maxV > 0 {
			barLen = int(math.Round(cxNorm(v, maxV) * float64(barArea)))
		}
		bar := r.styled(strings.Repeat("█", barLen), chartCodes[i%len(chartCodes)])
		lines = append(lines, padVis(labelFor(i), labelW)+" "+bar+" "+num+pct)
	}
	return cxFinishLines(lines, width)
}

// --- ScatterChart ---

type cxScatterPoint struct {
	x, y, z float64
	hasZ    bool
}

type cxScatterDataset struct {
	name   string
	points []cxScatterPoint
}

func cxGetNumber(get func(string) (any, bool), keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := get(k); ok {
			if f, ok2 := cxNumber(v); ok2 {
				return f, true
			}
		}
	}
	return 0, false
}

func cxPointFrom(v any) (cxScatterPoint, bool) {
	switch t := v.(type) {
	case *Element:
		if t == nil {
			return cxScatterPoint{}, false
		}
		get := func(k string) (any, bool) {
			val := t.Get(k)
			return val, val != nil
		}
		x, xok := cxGetNumber(get, "x", "X")
		y, yok := cxGetNumber(get, "y", "Y")
		if !xok || !yok {
			return cxScatterPoint{}, false
		}
		pt := cxScatterPoint{x: x, y: y}
		if z, zok := cxGetNumber(get, "z", "Z"); zok {
			pt.z = z
			pt.hasZ = true
		}
		return pt, true
	case *Object:
		if t == nil {
			return cxScatterPoint{}, false
		}
		x, xok := cxGetNumber(t.Get, "x", "X")
		y, yok := cxGetNumber(t.Get, "y", "Y")
		if !xok || !yok {
			return cxScatterPoint{}, false
		}
		pt := cxScatterPoint{x: x, y: y}
		if z, zok := cxGetNumber(t.Get, "z", "Z"); zok {
			pt.z = z
			pt.hasZ = true
		}
		return pt, true
	case []any:
		if len(t) < 2 {
			return cxScatterPoint{}, false
		}
		x, xok := cxNumber(t[0])
		y, yok := cxNumber(t[1])
		if !xok || !yok {
			return cxScatterPoint{}, false
		}
		pt := cxScatterPoint{x: x, y: y}
		if len(t) >= 3 {
			if z, zok := cxNumber(t[2]); zok {
				pt.z = z
				pt.hasZ = true
			}
		}
		return pt, true
	case []float64:
		if len(t) < 2 {
			return cxScatterPoint{}, false
		}
		pt := cxScatterPoint{x: t[0], y: t[1]}
		if math.IsNaN(pt.x) || math.IsInf(pt.x, 0) || math.IsNaN(pt.y) || math.IsInf(pt.y, 0) {
			return cxScatterPoint{}, false
		}
		if len(t) >= 3 {
			if z, ok := cxNumber(t[2]); ok {
				pt.z = z
				pt.hasZ = true
			}
		}
		return pt, true
	case []int:
		if len(t) < 2 {
			return cxScatterPoint{}, false
		}
		pt := cxScatterPoint{x: float64(t[0]), y: float64(t[1])}
		if len(t) >= 3 {
			pt.z = float64(t[2])
			pt.hasZ = true
		}
		return pt, true
	}
	return cxScatterPoint{}, false
}

func cxPointsFromList(v any) []cxScatterPoint {
	var pts []cxScatterPoint
	for _, elem := range cxListOf(v) {
		if elem == nil {
			continue
		}
		if pt, ok := cxPointFrom(elem); ok {
			pts = append(pts, pt)
		}
	}
	return pts
}

func cxNameFromElement(r *Renderer, el *Element) string {
	for _, k := range []string{"name", "label", "category", "title"} {
		if v := el.Get(k); v != nil {
			if s := r.anyText(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func cxDatasetFrom(r *Renderer, v any) (cxScatterDataset, bool) {
	switch t := v.(type) {
	case *Element:
		if t == nil {
			return cxScatterDataset{}, false
		}
		for _, k := range []string{"points", "data", "values", "series"} {
			if raw := t.Get(k); raw != nil {
				return cxScatterDataset{name: cxNameFromElement(r, t), points: cxPointsFromList(raw)}, true
			}
		}
		return cxScatterDataset{}, false
	case *Object:
		if t == nil {
			return cxScatterDataset{}, false
		}
		name := ""
		for _, k := range []string{"name", "label", "category", "title"} {
			if val, ok := t.Get(k); ok {
				if s := r.anyText(val); s != "" {
					name = s
					break
				}
			}
		}
		for _, k := range []string{"points", "data", "values", "series"} {
			if raw, ok := t.Get(k); ok && raw != nil {
				return cxScatterDataset{name: name, points: cxPointsFromList(raw)}, true
			}
		}
		return cxScatterDataset{}, false
	}
	return cxScatterDataset{}, false
}

// cxParseScatterDatasets reads ScatterChart(datasets, xLabel?, yLabel?):
// ScatterSeries(name, points) elements/objects, plain point lists, a
// bare list of points (one unnamed dataset), or a "series"/"data"
// fallback. Point z is parsed but not encoded in braille.
func cxParseScatterDatasets(r *Renderer, e *Element) []cxScatterDataset {
	var rawAny any
	found := false
	for _, k := range []string{"datasets", "series", "data"} {
		if v := e.Get(k); v != nil {
			rawAny = v
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	raw := cxListOf(rawAny)
	var out []cxScatterDataset
	implicitIdx := -1
	for _, elem := range raw {
		if elem == nil {
			continue
		}
		if pt, ok := cxPointFrom(elem); ok {
			if implicitIdx < 0 {
				out = append(out, cxScatterDataset{})
				implicitIdx = len(out) - 1
			}
			out[implicitIdx].points = append(out[implicitIdx].points, pt)
			continue
		}
		if ds, ok := cxDatasetFrom(r, elem); ok {
			out = append(out, ds)
			continue
		}
		if pts := cxPointsFromList(elem); len(pts) > 0 {
			out = append(out, cxScatterDataset{points: pts})
		}
	}
	return out
}

func cxCellHas(grid [][]bool, cr, cx int) bool {
	for dy := 0; dy < 4; dy++ {
		row := cr*4 + dy
		if row >= len(grid) {
			break
		}
		for dx := 0; dx < 2; dx++ {
			col := cx*2 + dx
			if col < len(grid[row]) && grid[row][col] {
				return true
			}
		}
	}
	return false
}

// scatterChartLines renders ScatterChart(datasets, xLabel?, yLabel?) on
// one shared braille grid (points are plotted, never connected), with
// y-axis min/max labels on the left like lineChartLines, x-axis min/max
// labels below, optional axis titles, and a legend when datasets are
// named (in color, cells are grouped by owning dataset).
func (r *Renderer) scatterChartLines(e *Element, width int) []string {
	if r == nil {
		r = &Renderer{}
	}
	if e == nil {
		return cxFinishLines([]string{r.styled("(empty chart)", "2")}, width)
	}
	w := cxPlotWidth(width)
	datasets := cxParseScatterDatasets(r, e)
	total := 0
	var minX, maxX, minY, maxY float64
	first := true
	for _, ds := range datasets {
		for _, pt := range ds.points {
			total++
			if first || pt.x < minX {
				minX = pt.x
			}
			if first || pt.x > maxX {
				maxX = pt.x
			}
			if first || pt.y < minY {
				minY = pt.y
			}
			if first || pt.y > maxY {
				maxY = pt.y
			}
			first = false
		}
	}
	if total == 0 {
		return cxFinishLines([]string{r.styled("(empty chart)", "2")}, width)
	}
	if maxX == minX {
		maxX++
		minX--
	}
	if maxY == minY {
		maxY++
		minY--
	}

	dotRows := int(anyNum(e.Get("height"), 16))
	if dotRows < 4 {
		dotRows = 4
	}
	if dotRows > 40 {
		dotRows = 40
	}
	maxYLabel := cxFmtNum(maxY)
	minYLabel := cxFmtNum(minY)
	axisW := len(maxYLabel)
	if len(minYLabel) > axisW {
		axisW = len(minYLabel)
	}
	plotCells := w - axisW - 2
	if plotCells < 10 {
		plotCells = 10
	}
	dotCols := plotCells * 2
	grids := make([][][]bool, len(datasets))
	for i := range datasets {
		grids[i] = cxNewBoolGrid(dotRows, dotCols)
	}
	for si, ds := range datasets {
		for _, pt := range ds.points {
			dx := int(math.Round(cxFrac(pt.x, minX, maxX) * float64(dotCols-1)))
			dy := dotRows - 1 - int(math.Round(cxFrac(pt.y, minY, maxY)*float64(dotRows-1)))
			cxMarkDot(grids[si], float64(dx), float64(dy))
		}
	}

	var lines []string
	if yLabel := cxPropText(r, e, "yLabel"); yLabel != "" {
		lines = append(lines, r.styled(yLabel, "2"))
	}
	cellRows := (dotRows + 3) / 4
	for cr := 0; cr < cellRows; cr++ {
		var row strings.Builder
		var seg strings.Builder
		curOwner := -999
		flush := func() {
			if seg.Len() == 0 {
				return
			}
			if curOwner >= 0 {
				row.WriteString(r.styled(seg.String(), chartCodes[curOwner%len(chartCodes)]))
			} else {
				row.WriteString(seg.String())
			}
			seg.Reset()
		}
		for cx := 0; cx < plotCells; cx++ {
			owner := -1
			for si := range grids {
				if cxCellHas(grids[si], cr, cx) {
					owner = si
					break
				}
			}
			if owner != curOwner {
				flush()
				curOwner = owner
			}
			cellGrid := grids[0]
			if owner >= 0 {
				cellGrid = grids[owner]
			}
			seg.WriteRune(brailleCell(cellGrid, cr, cx))
		}
		flush()
		lab := ""
		if cr == 0 {
			lab = maxYLabel
		} else if cr == cellRows-1 {
			lab = minYLabel
		}
		lines = append(lines, padLeftVis(lab, axisW)+" ┤"+row.String())
	}

	minXLabel := cxFmtNum(minX)
	maxXLabel := cxFmtNum(maxX)
	cells := make([]rune, plotCells)
	for i := range cells {
		cells[i] = ' '
	}
	put := func(start int, s string) {
		for i, ch := range []rune(s) {
			if start+i >= 0 && start+i < plotCells {
				cells[start+i] = ch
			}
		}
	}
	put(0, minXLabel)
	maxStart := plotCells - len([]rune(maxXLabel))
	if maxStart < len([]rune(minXLabel)) {
		maxStart = len([]rune(minXLabel))
	}
	put(maxStart, maxXLabel)
	lines = append(lines, strings.Repeat(" ", axisW+2)+r.styled(string(cells), "2"))

	if xLabel := cxPropText(r, e, "xLabel"); xLabel != "" {
		lines = append(lines, strings.Repeat(" ", axisW+2)+r.styled(xLabel, "2"))
	}

	needLegend := len(datasets) > 1
	if !needLegend {
		for _, ds := range datasets {
			if ds.name != "" {
				needLegend = true
				break
			}
		}
	}
	if needLegend {
		for si, ds := range datasets {
			name := ds.name
			if name == "" {
				name = fmt.Sprintf("Series %d", si+1)
			}
			lines = append(lines, r.styled("█", chartCodes[si%len(chartCodes)])+" "+name)
		}
	}
	return cxFinishLines(lines, width)
}

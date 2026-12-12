package golang

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type chartSeries struct {
	name string
	vals []float64
}

// parseChartAny extracts labels and series from evaluated chart props:
// plain number arrays, per-series arrays, Series elements, or objects
// with {label, data}.
func parseChartAny(r *Renderer, labelsAny, seriesAny any) ([]string, []chartSeries) {
	var labels []string
	for _, l := range anyList(labelsAny) {
		labels = append(labels, r.anyText(l))
	}
	raw := anyList(seriesAny)
	if len(raw) == 0 {
		return labels, nil
	}
	allNumbers := true
	for _, e := range raw {
		if _, ok := anyFloat(e); !ok {
			allNumbers = false
		}
	}
	if allNumbers {
		return labels, []chartSeries{{vals: anyFloats(raw)}}
	}
	var series []chartSeries
	for _, e := range raw {
		switch t := e.(type) {
		case []any:
			series = append(series, chartSeries{vals: anyFloats(t)})
		case *Element:
			series = append(series, chartSeries{name: t.String("name"), vals: anyFloats(anyList(t.Get("data")))})
		case *Object:
			name := ""
			for _, k := range []string{"label", "name", "title"} {
				if v, ok := t.Get(k); ok {
					name = r.anyText(v)
					break
				}
			}
			var data any
			for _, k := range []string{"data", "values", "series"} {
				if v, ok := t.Get(k); ok {
					data = v
					break
				}
			}
			series = append(series, chartSeries{name: name, vals: anyFloats(anyList(data))})
		default:
			series = append(series, chartSeries{vals: anyFloats(anyList(e))})
		}
	}
	return labels, series
}

func anyFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func anyFloats(list []any) []float64 {
	var out []float64
	for _, e := range list {
		if n, ok := anyFloat(e); ok {
			out = append(out, n)
		}
	}
	return out
}

// chartCode returns the SGR foreground parameters for chart series si
// (0-based), wrapping around the semantic chart palette
// (ChartPaletteHex: accent, success, warning, purple, cyan, danger).
// The series hex is resolved through the renderer's effective color
// profile, so the same series renders natively in truecolor, ANSI-256,
// and ANSI-16 terminals. With color off, effectiveProfile yields
// ProfileNone and FG returns "", which styled() already treats as
// unstyled. A nil receiver yields "".
func (r *Renderer) chartCode(si int) string {
	if r == nil {
		return ""
	}
	pal := ChartPaletteHex()
	if len(pal) == 0 {
		return ""
	}
	si %= len(pal)
	if si < 0 {
		si += len(pal)
	}
	return r.effectiveProfile().FG(pal[si])
}

func (r *Renderer) barLines(e *Element, width int) []string {
	labels, series := parseChartAny(r, e.Get("labels"), e.Get("series"))
	if len(series) == 0 {
		return []string{r.styled("(empty chart)", "2")}
	}
	maxV := 0.0
	labelW := 0
	valueW := 0
	for _, l := range labels {
		if visLen(l) > labelW {
			labelW = visLen(l)
		}
	}
	for _, s := range series {
		for _, val := range s.vals {
			if val > maxV {
				maxV = val
			}
			if n := len(strconv.FormatFloat(val, 'f', -1, 64)); n > valueW {
				valueW = n
			}
		}
	}
	if labelW == 0 {
		labelW = 1
	}
	barArea := width - labelW - 3 - valueW - 1
	if barArea < 5 {
		barArea = 5
	}
	var lines []string
	for si, s := range series {
		if s.name != "" {
			lines = append(lines, r.styled(truncVis(s.name, width), "2"))
		}
		for i, val := range s.vals {
			label := ""
			if i < len(labels) {
				label = labels[i]
			} else {
				label = fmt.Sprintf("#%d", i+1)
			}
			barLen := 0
			if maxV > 0 {
				barLen = int(math.Round(val / maxV * float64(barArea)))
				if barLen < 0 {
					barLen = 0
				}
			}
			bar := r.styled(strings.Repeat("█", barLen), r.chartCode(si))
			num := strconv.FormatFloat(val, 'f', -1, 64)
			lines = append(lines, truncVis(padVis(label, labelW)+" │"+bar+" "+num, width))
		}
	}
	return lines
}

func (r *Renderer) seriesLines(e *Element, width int) []string {
	labels, series := parseChartAny(r, nil, []any{e})
	_ = labels
	if len(series) == 0 {
		return []string{r.styled("(empty series)", "2")}
	}
	s := series[0]
	if s.name != "" {
		lines := []string{r.styled(truncVis(s.name, width), "2")}
		for i, val := range s.vals {
			n := int(val)
			if n < 0 {
				n = 0
			}
			lines = append(lines, truncVis(fmt.Sprintf("#%d ", i+1)+strings.Repeat("█", n), width))
		}
		return lines
	}
	return r.barLines(e, width)
}

func (r *Renderer) lineChartLines(e *Element, width int) []string {
	return r.lineChartLinesMode(e, width, false)
}

func (r *Renderer) lineChartLinesMode(e *Element, width int, fill bool) []string {
	labels, series := parseChartAny(r, e.Get("labels"), e.Get("series"))
	points := 0
	for _, s := range series {
		points += len(s.vals)
	}
	if points == 0 {
		return []string{r.styled("(empty chart)", "2")}
	}
	dotRows := int(anyNum(e.Get("height"), 12))
	if dotRows < 4 {
		dotRows = 4
	}
	if dotRows > 40 {
		dotRows = 40
	}
	cellRows := (dotRows + 3) / 4
	var lines []string
	for si, s := range series {
		if s.name != "" {
			lines = append(lines, r.styled(truncVis(s.name, width), "2"))
		}
		if len(s.vals) == 0 {
			continue
		}
		minV, maxV := s.vals[0], s.vals[0]
		for _, v := range s.vals {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		if maxV == minV {
			maxV++
			minV--
		}
		maxLabel := strconv.FormatFloat(maxV, 'f', -1, 64)
		minLabel := strconv.FormatFloat(minV, 'f', -1, 64)
		axisW := len(maxLabel)
		if len(minLabel) > axisW {
			axisW = len(minLabel)
		}
		plotCells := width - axisW - 2
		if plotCells < 10 {
			plotCells = 10
		}
		dotCols := plotCells * 2
		grid := make([][]bool, dotRows)
		for i := range grid {
			grid[i] = make([]bool, dotCols)
		}
		n := len(s.vals)
		for dx := 0; dx < dotCols; dx++ {
			var val float64
			if n == 1 {
				val = s.vals[0]
			} else {
				pos := float64(dx) / float64(dotCols-1) * float64(n-1)
				i := int(pos)
				frac := pos - float64(i)
				if i >= n-1 {
					val = s.vals[n-1]
				} else {
					val = s.vals[i] + (s.vals[i+1]-s.vals[i])*frac
				}
			}
			dy := dotRows - 1 - int(math.Round((val-minV)/(maxV-minV)*float64(dotRows-1)))
			if dy < 0 {
				dy = 0
			}
			if dy >= dotRows {
				dy = dotRows - 1
			}
			grid[dy][dx] = true
			if fill {
				for fy := dy + 1; fy < dotRows; fy++ {
					grid[fy][dx] = true
				}
			}
			_ = si
		}
		for cr := 0; cr < cellRows; cr++ {
			var row strings.Builder
			for cx := 0; cx < plotCells; cx++ {
				row.WriteRune(brailleCell(grid, cr, cx))
			}
			lab := ""
			if cr == 0 {
				lab = maxLabel
			} else if cr == cellRows-1 {
				lab = minLabel
			}
			lines = append(lines, truncVis(padLeftVis(lab, axisW)+" ┤"+row.String(), width))
		}
		if len(labels) > 0 {
			cells := make([]rune, plotCells)
			for j := range cells {
				cells[j] = ' '
			}
			for i, lab := range labels {
				x := 0
				if len(labels) > 1 {
					x = i * (plotCells - 1) / (len(labels) - 1)
				}
				for k, ch := range []rune(lab) {
					if x+k < plotCells {
						cells[x+k] = ch
					}
				}
			}
			lines = append(lines, truncVis(strings.Repeat(" ", axisW+2)+r.styled(string(cells), "2"), width))
		}
	}
	return lines
}

// brailleCell packs a 2x4 dot block (cell row cr, column cx) into one
// Unicode braille pattern rune (U+2800 block).
func brailleCell(grid [][]bool, cr, cx int) rune {
	bits := [4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	mask := 0
	for dy := 0; dy < 4; dy++ {
		row := cr*4 + dy
		if row >= len(grid) {
			break
		}
		for dx := 0; dx < 2; dx++ {
			if grid[row][cx*2+dx] {
				mask |= bits[dy][dx]
			}
		}
	}
	return rune(0x2800 + mask)
}

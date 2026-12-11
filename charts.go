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

var chartCodes = []string{"38;5;214", "38;5;81", "38;5;42", "38;5;227", "38;5;31", "38;5;202", "38;5;211"}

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
			}
			bar := r.styled(strings.Repeat("█", barLen), chartCodes[si%len(chartCodes)])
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
			lines = append(lines, truncVis(fmt.Sprintf("#%d ", i+1)+strings.Repeat("█", int(val)), width))
		}
		return lines
	}
	return r.barLines(e, width)
}

func (r *Renderer) lineChartLines(e *Element, width int) []string {
	labels, series := parseChartAny(r, e.Get("labels"), e.Get("series"))
	points := 0
	for _, s := range series {
		points += len(s.vals)
	}
	if points == 0 {
		return []string{r.styled("(empty chart)", "2")}
	}
	rows := 6
	if hv := anyNum(e.Get("height"), 6); hv != 6 {
		rows = int(hv)
	}
	if rows < 3 {
		rows = 3
	}
	if rows > 10 {
		rows = 10
	}
	minV := math.Inf(1)
	maxV := math.Inf(-1)
	for _, s := range series {
		for _, val := range s.vals {
			if val < minV {
				minV = val
			}
			if val > maxV {
				maxV = val
			}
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
	plotW := width - axisW - 2
	if plotW < 10 {
		plotW = 10
	}
	grid := make([][]rune, rows)
	for i := range grid {
		grid[i] = make([]rune, plotW)
		for j := range grid[i] {
			grid[i][j] = ' '
		}
	}
	markers := []rune{'*', '+', 'o', 'x', '#', '@'}
	for si, s := range series {
		n := len(s.vals)
		if n == 0 {
			continue
		}
		for x := 0; x < plotW; x++ {
			var val float64
			if n == 1 {
				val = s.vals[0]
			} else {
				pos := float64(x) / float64(plotW-1) * float64(n-1)
				i := int(pos)
				frac := pos - float64(i)
				if i >= n-1 {
					val = s.vals[n-1]
				} else {
					val = s.vals[i] + (s.vals[i+1]-s.vals[i])*frac
				}
			}
			row := rows - 1 - int(math.Round((val-minV)/(maxV-minV)*float64(rows-1)))
			if row < 0 {
				row = 0
			}
			if row >= rows {
				row = rows - 1
			}
			grid[row][x] = markers[si%len(markers)]
		}
	}
	var lines []string
	for ri := 0; ri < rows; ri++ {
		lab := ""
		if ri == 0 {
			lab = maxLabel
		} else if ri == rows-1 {
			lab = minLabel
		}
		lines = append(lines, truncVis(padLeftVis(lab, axisW)+" ┤"+string(grid[ri]), width))
	}
	if len(labels) > 0 {
		cells := make([]rune, plotW)
		for j := range cells {
			cells[j] = ' '
		}
		for i, lab := range labels {
			x := 0
			if len(labels) > 1 {
				x = i * (plotW - 1) / (len(labels) - 1)
			}
			for k, ch := range []rune(lab) {
				if x+k < plotW {
					cells[x+k] = ch
				}
			}
		}
		lines = append(lines, truncVis(strings.Repeat(" ", axisW+2)+r.styled(string(cells), "2"), width))
	}
	var legends []string
	for si, s := range series {
		if s.name != "" {
			legends = append(legends, string(markers[si%len(markers)])+" "+s.name)
		}
	}
	if len(legends) > 0 {
		lines = append(lines, truncVis(strings.Join(legends, "  "), width))
	}
	return lines
}

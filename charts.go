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

func objField(v *Value, keys ...string) *Value {
	if v == nil || v.Kind != KindObject {
		return nil
	}
	for _, k := range keys {
		if e, ok := v.Obj[k]; ok {
			return e
		}
	}
	return nil
}

func seriesVals(v *Value) []float64 {
	var out []float64
	for _, e := range arrItems(v) {
		if e != nil && e.Kind == KindNumber {
			out = append(out, e.Num)
		} else if e != nil {
			if n, err := strconv.ParseFloat(strings.TrimSpace(e.Text()), 64); err == nil {
				out = append(out, n)
			} else {
				out = append(out, 0)
			}
		}
	}
	return out
}

func parseChart(v *Value) ([]string, []chartSeries) {
	var labels []string
	for _, l := range arrItems(v.Arg(0)) {
		labels = append(labels, l.Text())
	}
	raw := arrItems(v.Arg(1))
	if len(raw) == 0 {
		return labels, nil
	}
	allNumbers := true
	for _, e := range raw {
		if e.Kind != KindNumber {
			allNumbers = false
		}
	}
	var series []chartSeries
	if allNumbers {
		series = append(series, chartSeries{name: "", vals: seriesVals(v.Arg(1))})
	} else {
		for _, e := range raw {
			switch e.Kind {
			case KindArray:
				series = append(series, chartSeries{vals: seriesVals(e)})
			case KindObject:
				name := ""
				if nv := objField(e, "label", "name", "title"); nv != nil {
					name = nv.Text()
				}
				data := objField(e, "data", "values", "series")
				series = append(series, chartSeries{name: name, vals: seriesVals(data)})
			case KindCall:
				name := e.Arg(0).Text()
				series = append(series, chartSeries{name: name, vals: seriesVals(e.Arg(1))})
			default:
				series = append(series, chartSeries{vals: seriesVals(e)})
			}
		}
	}
	return labels, series
}

func (r *Renderer) barLines(v *Value, width int) []string {
	labels, series := parseChart(v)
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
	// Okabe-Ito palette hues (bright terminal variants), colorblind-safe.
	codes := []string{"38;5;214", "38;5;81", "38;5;42", "38;5;227", "38;5;31", "38;5;202", "38;5;211"}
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
			bar := r.styled(strings.Repeat("█", barLen), codes[si%len(codes)])
			num := strconv.FormatFloat(val, 'f', -1, 64)
			lines = append(lines, truncVis(padVis(label, labelW)+" │"+bar+" "+num, width))
		}
	}
	return lines
}

func (r *Renderer) lineChartLines(v *Value, width int) []string {
	labels, series := parseChart(v)
	points := 0
	for _, s := range series {
		points += len(s.vals)
	}
	if points == 0 {
		return []string{r.styled("(empty chart)", "2")}
	}
	rows := 6
	if h := v.Arg(5); h != nil && h.Kind == KindNumber {
		rows = int(h.Num)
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
	markers := []rune{'●', '▲', '■', '◆', '⬟', '⬢'}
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

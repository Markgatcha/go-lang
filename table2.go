package golang

import "strings"

// tableLines2 is a drop-in replacement for tableLines (render.go) that
// wraps cell text onto multiple physical lines instead of truncating
// it. It mirrors tableLines in every other respect: bold header row,
// natural-width column sizing with the same shrink-the-widest-column
// loop, " | " column separators, a dim separator row, and
// right-aligned numeric columns.
//
// Differences from tableLines:
//
//   - A cell wider than its (possibly shrunk) column is wrapped with
//     wrapText, which also honours explicit \n in the cell text. A
//     logical row is rendered as height physical lines, where height
//     is the largest wrapped-cell line count in that row; cells with
//     fewer lines are blank-padded on the following lines. The header
//     row wraps the same way.
//   - Natural column widths use the longest \n-separated segment of a
//     label or cell rather than visLen of the whole string (which
//     would count the newline itself).
//   - The shrink loop may narrow a column to 1 (tableLines stops at
//     6), and as a final guarantee every physical line is passed
//     through truncVis(line, width): when the separators alone exceed
//     the width (many columns in a very narrow render) the remaining
//     overflow is cut, so no returned line ever exceeds width in
//     visible columns.
//
// No input can panic it: a nil element or an element without columns
// renders "(empty table)", missing/short column data renders as blank
// cells, and a nil column element contributes an empty column.
func (r *Renderer) tableLines2(e *Element, width int) []string {
	if width < 1 {
		width = 1
	}
	cols := e.Elements("columns")
	if len(cols) == 0 {
		return []string{r.styled(truncVis("(empty table)", width), "2")}
	}
	type colDef struct {
		label string
		cells []string
		typ   string
	}
	defs := make([]colDef, 0, len(cols))
	nrows := 0
	for _, c := range cols {
		cd := colDef{}
		if c != nil {
			cd = colDef{label: c.String("label"), typ: c.String("type")}
			data := anyList(c.Get("data"))
			cd.cells = make([]string, 0, len(data))
			for _, cell := range data {
				cd.cells = append(cd.cells, r.cellText(cell))
			}
		}
		if len(cd.cells) > nrows {
			nrows = len(cd.cells)
		}
		defs = append(defs, cd)
	}
	n := len(defs)
	// segmentWidth is the visible width of the longest line in s when
	// split on explicit newlines.
	segmentWidth := func(s string) int {
		w := 0
		for seg := range strings.SplitSeq(s, "\n") {
			if n := visLen(strings.TrimSuffix(seg, "\r")); n > w {
				w = n
			}
		}
		return w
	}
	widths := make([]int, n)
	for i, cd := range defs {
		w := segmentWidth(cd.label)
		for _, c := range cd.cells {
			if cw := segmentWidth(c); cw > w {
				w = cw
			}
		}
		if w < 3 {
			w = 3
		}
		widths[i] = min(w, width)
	}
	for {
		total := 0
		for _, w := range widths {
			total += w
		}
		total += 3 * (n - 1)
		if total <= width {
			break
		}
		maxI, maxW := -1, 0
		for i, w := range widths {
			if w > maxW {
				maxI, maxW = i, w
			}
		}
		if maxI < 0 || widths[maxI] <= 1 {
			break
		}
		widths[maxI]--
	}
	// wrapCell wraps one cell (label or value) to its column width:
	// explicit newlines become line breaks, long words are hard-broken
	// (wrapText), and the truncVis pass is a belt-and-braces guard so a
	// segment can never be wider than the column, even if it carries
	// ANSI sequences wrapText counts as runes.
	wrapCell := func(s string, w int) []string {
		if w < 1 {
			w = 1
		}
		lines := wrapText(s, w)
		for i := range lines {
			lines[i] = truncVis(lines[i], w)
		}
		return lines
	}
	// formatWrappedRow joins one wrapped logical row (one []string of
	// physical lines per column) into physical lines: the row height
	// is the tallest cell, shorter cells are blank-padded, and each
	// physical line is width-truncated as a last resort.
	formatWrappedRow := func(wrapped [][]string, header bool) []string {
		height := 1
		for _, cellLines := range wrapped {
			if len(cellLines) > height {
				height = len(cellLines)
			}
		}
		lines := make([]string, 0, height)
		for li := 0; li < height; li++ {
			parts := make([]string, 0, n)
			for i := 0; i < n; i++ {
				cell := ""
				if li < len(wrapped[i]) {
					cell = wrapped[i][li]
				}
				if !header && strings.Contains(defs[i].typ, "number") {
					parts = append(parts, padLeftVis(cell, widths[i]))
				} else {
					parts = append(parts, padVis(cell, widths[i]))
				}
			}
			lines = append(lines, truncVis(strings.Join(parts, " | "), width))
		}
		return lines
	}
	header := make([][]string, 0, n)
	for i, cd := range defs {
		header = append(header, wrapCell(cd.label, widths[i]))
	}
	lines := make([]string, 0, nrows+2)
	for _, l := range formatWrappedRow(header, true) {
		lines = append(lines, r.styled(l, "1"))
	}
	seps := make([]string, 0, n)
	for _, w := range widths {
		seps = append(seps, strings.Repeat("─", w))
	}
	lines = append(lines, r.styled(truncVis(strings.Join(seps, "─┼─"), width), "90"))
	for ri := 0; ri < nrows; ri++ {
		wrapped := make([][]string, 0, n)
		for i, cd := range defs {
			cell := ""
			if ri < len(cd.cells) {
				cell = cd.cells[ri]
			}
			wrapped = append(wrapped, wrapCell(cell, widths[i]))
		}
		lines = append(lines, formatWrappedRow(wrapped, false)...)
	}
	return lines
}

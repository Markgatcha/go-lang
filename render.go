package golang

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Renderer draws a resolved OpenUI Lang tree as terminal UI.
type Renderer struct {
	Width       int
	Color       bool
	buttonCount int
}

// NewRenderer returns a Renderer for the given terminal width (<=0 means 72).
func NewRenderer(width int, color bool) *Renderer {
	if width <= 0 {
		width = 72
	}
	if width < 8 {
		width = 8
	}
	return &Renderer{Width: width, Color: color}
}

// RenderString renders a resolved tree to a string (no trailing newline).
func (r *Renderer) RenderString(root *Value) string {
	r.buttonCount = 0
	if root == nil {
		return "(waiting for OpenUI Lang...)"
	}
	return strings.Join(r.render(root, r.Width), "\n")
}

// RenderParser renders the parser's current root.
func (r *Renderer) RenderParser(p *Parser) string {
	return r.RenderString(p.Root())
}

func (r *Renderer) styled(s, code string) string {
	if !r.Color || code == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// visLen counts visible runes, ignoring ANSI escape sequences.
// It scans bytes and counts only UTF-8 leading bytes, avoiding rune
// decoding on the render hot path.
func visLen(s string) int {
	n := 0
	inEsc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inEsc {
			if c >= 0x40 && c <= 0x7e {
				inEsc = false
			}
			continue
		}
		if c == 0x1b {
			inEsc = true
			continue
		}
		if c&0xc0 != 0x80 {
			n++
		}
	}
	return n
}

func padVis(s string, width int) string {
	if d := width - visLen(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func padLeftVis(s string, width int) string {
	if d := width - visLen(s); d > 0 {
		return strings.Repeat(" ", d) + s
	}
	return s
}

func truncVis(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if visLen(s) <= width {
		return s
	}
	var b strings.Builder
	vis := 0
	inEsc := false
	for _, c := range s {
		if inEsc {
			b.WriteRune(c)
			if c >= '@' && c <= '~' {
				inEsc = false
			}
			continue
		}
		if c == 0x1b {
			inEsc = true
			b.WriteRune(c)
			continue
		}
		if vis >= width-1 {
			break
		}
		b.WriteRune(c)
		vis++
	}
	b.WriteString("...")
	return b.String()
}

func wrapText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		lineRunes := 0
		for _, w := range words {
			wr := []rune(w)
			for len(wr) > width {
				if line != "" {
					out = append(out, line)
					line = ""
					lineRunes = 0
				}
				out = append(out, string(wr[:width]))
				wr = wr[width:]
			}
			if line == "" {
				line = string(wr)
				lineRunes = len(wr)
			} else if lineRunes+1+len(wr) <= width {
				line += " " + string(wr)
				lineRunes += 1 + len(wr)
			} else {
				out = append(out, line)
				line = string(wr)
				lineRunes = len(wr)
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func numArg(v *Value, def float64) float64 {
	if v != nil && v.Kind == KindNumber {
		return v.Num
	}
	return def
}

func gapArg(v *Value, def int) int {
	g := int(numArg(v, float64(def)))
	if g < 0 {
		g = 0
	}
	if g > 3 {
		g = 3
	}
	return g
}

func (r *Renderer) render(v *Value, width int) []string {
	if width < 8 {
		width = 8
	}
	if v == nil {
		return nil
	}
	switch v.Kind {
	case KindString, KindNumber, KindBool, KindNull:
		return wrapText(v.Text(), width)
	case KindRef:
		return []string{truncVis(v.Str, width)}
	case KindArray:
		var lines []string
		for _, e := range v.Arr {
			lines = append(lines, r.render(e, width)...)
		}
		return lines
	case KindObject:
		var lines []string
		for _, k := range v.ObjKeys {
			child := r.render(v.Obj[k], width-2)
			lines = append(lines, truncVis(k+": "+firstLine(child), width))
			for _, cl := range child[1:] {
				lines = append(lines, truncVis("  "+cl, width))
			}
		}
		return lines
	case KindCall:
		return r.renderCall(v, width)
	}
	return nil
}

func firstLine(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func (r *Renderer) renderCall(v *Value, width int) []string {
	switch v.Str {
	case "__missing__":
		return []string{r.styled(truncVis("(waiting for "+v.Arg(0).Text()+")", width), "2")}
	case "Stack":
		dir := v.Arg(1).Text()
		if dir == "" {
			dir = "column"
		}
		return r.stackLines(arrItems(v.Arg(0)), width, dir, gapArg(v.Arg(2), stackGapDefault(dir)))
	case "Card":
		dir := v.Arg(2).Text()
		if dir == "" {
			dir = "column"
		}
		return r.cardLines(v, width, dir, gapArg(v.Arg(3), 1))
	case "TextContent":
		size := v.Arg(1).Text()
		code := ""
		if strings.Contains(size, "heavy") {
			code = "1;4"
		} else if strings.Contains(size, "large") {
			code = "1"
		} else if size == "small" {
			code = "2"
		}
		lines := wrapText(v.Arg(0).Text(), width)
		for i := range lines {
			lines[i] = r.styled(lines[i], code)
		}
		return lines
	case "Form":
		return r.formLines(v, width)
	case "FormControl":
		var lines []string
		label := v.Arg(0).Text()
		if label != "" {
			lines = append(lines, r.styled(truncVis(label, width), "1"))
		}
		lines = append(lines, r.render(v.Arg(1), width)...)
		if hint := v.Arg(2).Text(); hint != "" {
			for _, hl := range wrapText(hint, width) {
				lines = append(lines, r.styled(hl, "2"))
			}
		}
		return lines
	case "Input":
		return []string{r.inputLine(v, width)}
	case "Select":
		return r.selectLines(v, width)
	case "Button":
		return []string{r.buttonLine(v, width)}
	case "Buttons":
		return r.buttonsLines(v, width)
	case "Tabs":
		return r.tabsLines(v, width)
	case "Table":
		return r.tableLines(v, width)
	case "BarChart":
		return r.barLines(v, width)
	case "Divider":
		return []string{r.styled(strings.Repeat("─", width), "90")}
	case "Spacer":
		n := int(numArg(v.Arg(0), 1))
		if n < 0 {
			n = 0
		}
		if n > 5 {
			n = 5
		}
		return make([]string, n)
	default:
		if strings.HasPrefix(v.Str, "@") {
			label := strings.TrimPrefix(v.Str, "@") + ": " + v.Arg(0).Text()
			return []string{r.styled(truncVis("[ "+label+" ]", width), "35")}
		}
		return r.genericLines(v, width)
	}
}

func stackGapDefault(dir string) int {
	if dir == "row" {
		return 1
	}
	return 0
}

func (r *Renderer) stackLines(children []*Value, width int, dir string, gap int) []string {
	if dir == "row" {
		return r.rowLines(children, width, gap)
	}
	var lines []string
	for i, ch := range children {
		bl := r.render(ch, width)
		if i > 0 {
			for g := 0; g < gap; g++ {
				lines = append(lines, "")
			}
		}
		lines = append(lines, bl...)
	}
	return lines
}

func (r *Renderer) rowLines(children []*Value, width int, gap int) []string {
	n := len(children)
	if n == 0 {
		return nil
	}
	if n == 1 {
		return r.render(children[0], width)
	}
	sep := 2
	colW := (width - sep*(n-1)) / n
	if colW < 8 {
		colW = 8
	}
	blocks := make([][]string, n)
	height := 0
	for i, ch := range children {
		blocks[i] = r.render(ch, colW)
		if len(blocks[i]) > height {
			height = len(blocks[i])
		}
	}
	var lines []string
	for row := range height {
		var parts []string
		for i := 0; i < n; i++ {
			cell := ""
			if row < len(blocks[i]) {
				cell = blocks[i][row]
			}
			parts = append(parts, padVis(truncVis(cell, colW), colW))
		}
		lines = append(lines, strings.TrimRight(strings.Join(parts, strings.Repeat(" ", sep)), " "))
	}
	return lines
}

func borderCode(variant string) string {
	switch variant {
	case "info":
		return "36"
	case "success":
		return "32"
	case "warning":
		return "33"
	case "error":
		return "31"
	case "elevated":
		return "1"
	default:
		return "90"
	}
}

func (r *Renderer) cardLines(v *Value, width int, dir string, gap int) []string {
	code := borderCode(v.Arg(1).Text())
	innerW := width - 4 // borders plus one space of padding on each side
	if innerW < 6 {
		return r.stackLines(arrItems(v.Arg(0)), width, dir, gap)
	}
	inner := r.stackLines(arrItems(v.Arg(0)), innerW, dir, gap)
	lines := []string{r.styled("┌"+strings.Repeat("─", innerW+2)+"┐", code)}
	for _, cl := range inner {
		lines = append(lines, r.styled("│", code)+" "+padVis(truncVis(cl, innerW), innerW)+" "+r.styled("│", code))
	}
	lines = append(lines, r.styled("└"+strings.Repeat("─", innerW+2)+"┘", code))
	return lines
}

func (r *Renderer) formLines(v *Value, width int) []string {
	var lines []string
	for i, f := range arrItems(v.Arg(2)) {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, r.render(f, width)...)
	}
	buttons := v.Arg(1)
	if buttons != nil {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		if buttons.Kind == KindArray {
			synth := &Value{Kind: KindCall, Str: "Buttons", Arr: []*Value{buttons, strVal("row")}}
			lines = append(lines, r.render(synth, width)...)
		} else {
			lines = append(lines, r.render(buttons, width)...)
		}
	}
	return lines
}

func (r *Renderer) fieldLine(display string, width int, placeholder bool) string {
	innerW := width - 4
	if innerW < 8 {
		innerW = 8
	}
	line := "[ " + padVis(truncVis(display, innerW), innerW) + " ]"
	if placeholder {
		return r.styled(line, "2")
	}
	return line
}

func (r *Renderer) inputLine(v *Value, width int) string {
	typ := v.Arg(2).Text()
	val := v.Arg(4)
	display := ""
	placeholder := false
	if val != nil && val.Kind == KindString && val.Str != "" {
		display = val.Str
		if typ == "password" {
			display = strings.Repeat("•", len([]rune(display)))
		}
	} else if ph := v.Arg(1).Text(); ph != "" {
		display = ph
		placeholder = true
	} else if typ != "" {
		display = typ
		placeholder = true
	} else {
		display = "input"
		placeholder = true
	}
	return r.fieldLine(display, width, placeholder)
}

func (r *Renderer) selectLines(v *Value, width int) []string {
	items := arrItems(v.Arg(1))
	selected := ""
	if sv := v.Arg(4); sv != nil && sv.Kind == KindString {
		selected = sv.Str
	}
	display := selected
	placeholder := display == ""
	if placeholder {
		display = v.Arg(2).Text()
	}
	if display == "" && len(items) > 0 {
		display = items[0].Text()
		placeholder = true
	}
	if display == "" {
		display = "Select"
		placeholder = true
	}
	lines := []string{r.fieldLine(display+" ▾", width, placeholder)}
	for i, it := range items {
		if i >= 5 {
			lines = append(lines, r.styled(truncVis("  ...", width), "2"))
			break
		}
		label := it.Text()
		marker := "◦"
		code := "2"
		if label == selected {
			marker = "▸"
			code = "1"
		}
		lines = append(lines, r.styled(truncVis("  "+marker+" "+label, width), code))
	}
	return lines
}

func (r *Renderer) buttonLine(v *Value, width int) string {
	focused := r.buttonCount == 0
	r.buttonCount++
	label := v.Arg(0).Text()
	variant := v.Arg(2).Text()
	if label == "" {
		label = "Button"
	}
	prefix := "  "
	if focused {
		prefix = "▶ "
	}
	text := prefix + "[ " + label + " ]"
	if variant == "primary" {
		if focused {
			text = r.styled(text, "1;7")
		} else {
			text = r.styled(text, "7")
		}
	} else if focused {
		text = r.styled(text, "1")
	} else {
		text = r.styled(text, "2")
	}
	return truncVis(text, width)
}

func (r *Renderer) buttonsLines(v *Value, width int) []string {
	buttons := arrItems(v.Arg(0))
	dir := v.Arg(1).Text()
	if dir == "column" {
		var lines []string
		for _, b := range buttons {
			lines = append(lines, r.render(b, width)...)
		}
		return lines
	}
	var parts []string
	for _, b := range buttons {
		parts = append(parts, r.buttonLine(b, width))
	}
	line := strings.Join(parts, " ")
	return []string{truncVis(line, width)}
}

func (r *Renderer) tabsLines(v *Value, width int) []string {
	items := arrItems(v.Arg(0))
	if len(items) == 0 {
		return []string{r.styled("(no tabs)", "2")}
	}
	var segs []string
	for i, it := range items {
		trig := it.Text()
		if it.Kind == KindCall && it.Arg(1) != nil {
			trig = it.Arg(1).Text()
		}
		seg := " " + trig + " "
		if i == 0 {
			segs = append(segs, r.styled(seg, "1;4"))
		} else {
			segs = append(segs, r.styled(seg, "2"))
		}
	}
	header := truncVis(strings.Join(segs, "│"), width)
	lines := []string{header, r.styled(strings.Repeat("─", width), "90")}
	first := items[0]
	if first.Kind == KindCall {
		lines = append(lines, r.render(first.Arg(2), width)...)
	} else {
		lines = append(lines, r.render(first, width)...)
	}
	return lines
}

type colDef struct {
	label string
	cells []string
	typ   string
}

func (r *Renderer) tableLines(v *Value, width int) []string {
	raw := arrItems(v.Arg(0))
	if len(raw) == 0 {
		return []string{r.styled("(empty table)", "2")}
	}
	var cols []colDef
	var rows [][]string
	if raw[0].Kind == KindArray {
		// Rows mode: first array is the header row.
		for _, h := range raw[0].Arr {
			cols = append(cols, colDef{label: h.Text()})
		}
		for _, row := range raw[1:] {
			var cells []string
			for _, c := range arrItems(row) {
				cells = append(cells, c.Text())
			}
			rows = append(rows, cells)
		}
		for ci := range cols {
			for _, row := range rows {
				if ci < len(row) {
					cols[ci].cells = append(cols[ci].cells, row[ci])
				}
			}
		}
	} else {
		// Column mode: Col(label, data, type?) per column.
		for i, c := range raw {
			cd := colDef{label: fmt.Sprintf("Column %d", i+1)}
			if c.Kind == KindCall {
				if c.Arg(0).Text() != "" {
					cd.label = c.Arg(0).Text()
				}
				cd.typ = c.Arg(2).Text()
				for _, cell := range arrItems(c.Arg(1)) {
					cd.cells = append(cd.cells, cell.Text())
				}
			} else {
				cd.label = c.Text()
			}
			cols = append(cols, cd)
		}
		nrows := 0
		for _, cd := range cols {
			if len(cd.cells) > nrows {
				nrows = len(cd.cells)
			}
		}
		for ri := 0; ri < nrows; ri++ {
			var row []string
			for _, cd := range cols {
				cell := ""
				if ri < len(cd.cells) {
					cell = cd.cells[ri]
				}
				row = append(row, cell)
			}
			rows = append(rows, row)
		}
	}
	n := len(cols)
	widths := make([]int, n)
	for i, cd := range cols {
		w := visLen(cd.label)
		for _, c := range cd.cells {
			if visLen(c) > w {
				w = visLen(c)
			}
		}
		if w < 3 {
			w = 3
		}
		widths[i] = w
	}
	// Shrink the widest columns until the table fits.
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
		if maxI < 0 || widths[maxI] <= 6 {
			break
		}
		widths[maxI]--
	}
	formatRow := func(cells []string, header bool) string {
		var parts []string
		for i := 0; i < n; i++ {
			cell := ""
			if i < len(cells) {
				cell = cells[i]
			}
			cell = truncVis(cell, widths[i])
			if !header && strings.Contains(cols[i].typ, "number") {
				parts = append(parts, padLeftVis(cell, widths[i]))
			} else {
				parts = append(parts, padVis(cell, widths[i]))
			}
		}
		return strings.Join(parts, " │ ")
	}
	var header []string
	for _, cd := range cols {
		header = append(header, cd.label)
	}
	lines := []string{r.styled(formatRow(header, true), "1")}
	var seps []string
	for _, w := range widths {
		seps = append(seps, strings.Repeat("─", w))
	}
	lines = append(lines, r.styled(strings.Join(seps, "─┼─"), "90"))
	for _, row := range rows {
		lines = append(lines, formatRow(row, false))
	}
	return lines
}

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

func (r *Renderer) barLines(v *Value, width int) []string {
	var labels []string
	for _, l := range arrItems(v.Arg(0)) {
		labels = append(labels, l.Text())
	}
	raw := arrItems(v.Arg(1))
	var series []chartSeries
	allNumbers := len(raw) > 0
	for _, e := range raw {
		if e.Kind != KindNumber {
			allNumbers = false
		}
	}
	if len(raw) == 0 {
		return []string{r.styled("(empty chart)", "2")}
	}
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
	codes := []string{"36", "34", "35", "33", "32", "31"}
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

func (r *Renderer) genericLines(v *Value, width int) []string {
	lines := []string{r.styled(truncVis("<"+v.Str+">", width), "1")}
	for _, a := range v.Arr {
		if a == nil {
			continue
		}
		switch a.Kind {
		case KindString, KindNumber, KindBool, KindNull:
			for _, wl := range wrapText(a.Text(), width-2) {
				lines = append(lines, "  "+wl)
			}
		default:
			for _, cl := range r.render(a, width-2) {
				lines = append(lines, truncVis("  "+cl, width))
			}
		}
	}
	return lines
}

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
	case "Divider", "Separator":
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
	case "CardHeader":
		return r.cardHeaderLines(v, width)
	case "Metric":
		return r.metricLines(v, width)
	case "Callout":
		return r.calloutLines(v, width)
	case "Tag":
		return []string{r.tagLine(v, width)}
	case "Modal":
		return r.modalLines(v, width)
	case "LineChart":
		return r.lineChartLines(v, width)
	case "Slider":
		return r.sliderLines(v, width)
	case "CheckBoxGroup":
		return r.groupLines(v, width, "checkbox")
	case "RadioGroup":
		return r.groupLines(v, width, "radio")
	case "SwitchGroup":
		return r.groupLines(v, width, "switch")
	case "CheckBoxItem":
		return []string{truncVis(r.groupItemLine(v, map[string]bool{}, "checkbox"), width)}
	case "RadioItem":
		return []string{truncVis(r.groupItemLine(v, map[string]bool{}, "radio"), width)}
	case "SwitchItem":
		return []string{truncVis(r.groupItemLine(v, map[string]bool{}, "switch"), width)}
	case "Image":
		return r.imageLines(v, width)
	case "CodeBlock":
		return r.codeBlockLines(v, width)
	case "ListBlock":
		return r.listLines(v, width, false)
	case "ListItem":
		return r.listLines(&Value{Kind: KindCall, Str: "ListBlock", Arr: []*Value{{Kind: KindArray, Arr: []*Value{v.Arg(0)}}}}, width, false)
	case "Steps":
		return r.listLines(v, width, true)
	case "Skeleton":
		return r.skeletonLines(v, width)
	case "Label":
		return r.labelLines(v, width)
	case "IconText":
		return r.iconTextLines(v, width)
	case "InlineHeader":
		return r.render(&Value{Kind: KindCall, Str: "TextContent", Arr: []*Value{v.Arg(0), strVal("large")}}, width)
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
	// ANSI 256-color palette (lipgloss-style profiles): richer accents
	// than the basic 16 colors, still portable across modern terminals.
	switch variant {
	case "info":
		return "38;5;81"
	case "success":
		return "38;5;84"
	case "warning":
		return "38;5;214"
	case "error", "danger":
		return "38;5;203"
	case "elevated":
		return "1;38;5;255"
	default:
		return "38;5;244"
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
		display = itemLabel(items[0])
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
		label := itemLabel(it)
		marker := "◦"
		code := "2"
		if itemValue(it) == selected || label == selected {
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
				cells = append(cells, cellText(c))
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
					cd.cells = append(cd.cells, cellText(cell))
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
	codes := []string{"38;5;81", "38;5;141", "38;5;204", "38;5;214", "38;5;82", "38;5;255"}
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

// ---- additional library components ----

// itemLabel returns the display label for select/group items, handling
// SelectItem(value, label) calls, {label, value} objects, and scalars.
func itemLabel(v *Value) string {
	if v == nil {
		return ""
	}
	if v.Kind == KindCall {
		switch v.Str {
		case "SelectItem", "CheckBoxItem", "RadioItem", "SwitchItem":
			if l := v.Arg(1).Text(); l != "" {
				return l
			}
			return v.Arg(0).Text()
		}
	}
	if v.Kind == KindObject {
		if l := objField(v, "label", "title", "name"); l != nil {
			return l.Text()
		}
		if e := objField(v, "value"); e != nil {
			return e.Text()
		}
		return ""
	}
	return v.Text()
}

// itemValue returns the comparable value for select/group items.
func itemValue(v *Value) string {
	if v == nil {
		return ""
	}
	if v.Kind == KindCall {
		switch v.Str {
		case "SelectItem", "CheckBoxItem", "RadioItem", "SwitchItem":
			return v.Arg(0).Text()
		}
	}
	if v.Kind == KindObject {
		if e := objField(v, "value"); e != nil {
			return e.Text()
		}
		return itemLabel(v)
	}
	return v.Text()
}

func (r *Renderer) cardHeaderLines(v *Value, width int) []string {
	var lines []string
	for _, l := range wrapText(v.Arg(0).Text(), width) {
		lines = append(lines, r.styled(l, "1"))
	}
	if sub := v.Arg(1); sub != nil && sub.Kind == KindString && sub.Str != "" {
		for _, l := range wrapText(sub.Str, width) {
			lines = append(lines, r.styled(l, "2"))
		}
	}
	return lines
}

func (r *Renderer) metricLines(v *Value, width int) []string {
	value := v.Arg(1).Text()
	head := r.styled(value, "1")
	if trend := v.Arg(2).Text(); trend != "" {
		code := "2"
		if strings.HasPrefix(trend, "+") || strings.HasPrefix(trend, "▲") {
			code = "38;5;84"
		} else if strings.HasPrefix(trend, "-") || strings.HasPrefix(trend, "▼") {
			code = "38;5;203"
		}
		head += r.styled(" "+trend, code)
	}
	lines := []string{truncVis(head, width)}
	if label := v.Arg(0).Text(); label != "" {
		lines = append(lines, r.styled(truncVis(label, width), "2"))
	}
	return lines
}

func (r *Renderer) calloutLines(v *Value, width int) []string {
	variant := v.Arg(0).Text()
	if variant == "" {
		variant = "info"
	}
	code := borderCode(variant)
	icon := "•"
	switch variant {
	case "info":
		icon = "ℹ"
	case "success":
		icon = "✓"
	case "warning":
		icon = "⚠"
	case "error", "danger":
		icon = "✕"
	}
	var lines []string
	if title := v.Arg(1).Text(); title != "" {
		lines = append(lines, truncVis(r.styled("▎", code)+" "+r.styled(icon+" "+title, "1"), width))
	}
	for _, bl := range r.render(v.Arg(2), width-2) {
		lines = append(lines, truncVis(r.styled("▎", code)+" "+bl, width))
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("▎", code))
	}
	return lines
}

func (r *Renderer) tagLine(v *Value, width int) string {
	label := v.Arg(0).Text()
	if label == "" {
		label = "Tag"
	}
	variant := "neutral"
	for _, a := range v.Arr[1:] {
		switch a.Text() {
		case "danger", "success", "warning", "info", "neutral", "primary":
			variant = a.Text()
		}
	}
	code := "38;5;244"
	switch variant {
	case "danger":
		code = "38;5;203"
	case "success":
		code = "38;5;84"
	case "warning":
		code = "38;5;214"
	case "info":
		code = "38;5;81"
	case "primary":
		code = "1;7"
	}
	return truncVis(r.styled("[ "+label+" ]", code), width)
}

func (r *Renderer) modalLines(v *Value, width int) []string {
	if !truthy(v.Arg(1)) {
		return nil
	}
	titleV := &Value{Kind: KindCall, Str: "TextContent", Arr: []*Value{v.Arg(0), strVal("large-heavy")}}
	kids := []*Value{titleV}
	kids = append(kids, arrItems(v.Arg(2))...)
	card := &Value{Kind: KindCall, Str: "Card", Arr: []*Value{
		{Kind: KindArray, Arr: kids}, strVal("elevated"), strVal("column"), numVal(1),
	}}
	return r.render(card, width)
}

func (r *Renderer) sliderLines(v *Value, width int) []string {
	label := ""
	var nums []float64
	for _, a := range v.Arr {
		if a == nil {
			continue
		}
		if a.Kind == KindString && label == "" {
			label = a.Str
		} else if a.Kind == KindNumber {
			nums = append(nums, a.Num)
		}
	}
	value, min, max := 0.0, 0.0, 100.0
	if len(nums) >= 1 {
		value = nums[0]
	}
	if len(nums) >= 2 {
		min = nums[1]
	}
	if len(nums) >= 3 {
		max = nums[2]
	}
	if max <= min {
		max = min + 1
	}
	pct := (value - min) / (max - min)
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	prefix := ""
	if label != "" {
		prefix = label + " "
	}
	suffix := " " + strconv.Itoa(int(math.Round(pct*100))) + "%"
	trackW := width - visLen(prefix) - visLen(suffix)
	if trackW < 10 {
		trackW = 10
	}
	filled := int(math.Round(pct * float64(trackW-1)))
	var b strings.Builder
	for i := 0; i < trackW; i++ {
		switch {
		case i < filled:
			b.WriteRune('━')
		case i == filled:
			b.WriteRune('●')
		default:
			b.WriteRune('─')
		}
	}
	return []string{truncVis(prefix+b.String()+suffix, width)}
}

func findArrayArg(v *Value) *Value {
	for _, a := range v.Arr {
		if a != nil && a.Kind == KindArray {
			return a
		}
	}
	return nil
}

func selectedValues(v *Value) map[string]bool {
	out := map[string]bool{}
	var arrs []*Value
	for _, a := range v.Arr {
		if a != nil && a.Kind == KindArray {
			arrs = append(arrs, a)
		}
	}
	if len(arrs) > 1 {
		for _, e := range arrs[len(arrs)-1].Arr {
			out[e.Text()] = true
		}
		return out
	}
	if len(v.Arr) > 1 {
		if last := v.Arr[len(v.Arr)-1]; last != nil && last.Kind == KindString {
			out[last.Str] = true
		}
	}
	return out
}

func itemChecked(it *Value, selected map[string]bool) bool {
	if it != nil && it.Kind == KindCall {
		if b := it.Arg(2); b != nil && b.Kind == KindBool {
			return b.Bool
		}
	}
	return selected[itemValue(it)]
}

func (r *Renderer) groupItemLine(it *Value, selected map[string]bool, kind string) string {
	label := itemLabel(it)
	checked := itemChecked(it, selected)
	switch kind {
	case "radio":
		if checked {
			return "◉ " + label
		}
		return "○ " + label
	case "switch":
		if checked {
			return r.styled("●", "38;5;84") + " " + label + r.styled(" (on)", "2")
		}
		return "○ " + label + r.styled(" (off)", "2")
	default:
		if checked {
			return "☑ " + label
		}
		return "☐ " + label
	}
}

func (r *Renderer) groupLines(v *Value, width int, kind string) []string {
	items := arrItems(findArrayArg(v))
	sel := selectedValues(v)
	var lines []string
	for _, it := range items {
		lines = append(lines, truncVis(r.groupItemLine(it, sel, kind), width))
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("(no options)", "2"))
	}
	return lines
}

func (r *Renderer) imageLines(v *Value, width int) []string {
	url := v.Arg(0).Text()
	alt := v.Arg(1).Text()
	if alt == "" {
		alt = "image"
	}
	line := "▣ " + alt
	if url != "" {
		line += " — " + url
	}
	return []string{r.styled(truncVis(line, width), "90")}
}

func (r *Renderer) codeBlockLines(v *Value, width int) []string {
	var lines []string
	for _, cl := range strings.Split(v.Arg(0).Text(), "\n") {
		lines = append(lines, truncVis(r.styled("│", "38;5;81")+" "+cl, width))
	}
	return lines
}

func (r *Renderer) listLines(v *Value, width int, numbered bool) []string {
	var items []*Value
	if arr := findArrayArg(v); arr != nil {
		items = arr.Arr
	} else {
		items = v.Arr
	}
	var lines []string
	for i, it := range items {
		marker := "• "
		if numbered {
			marker = fmt.Sprintf("%d. ", i+1)
		}
		bl := r.render(it, width-visLen(marker))
		if len(bl) == 0 {
			lines = append(lines, truncVis(marker, width))
			continue
		}
		for j, cl := range bl {
			prefix := marker
			if j > 0 {
				prefix = strings.Repeat(" ", visLen(marker))
			}
			lines = append(lines, truncVis(prefix+cl, width))
		}
	}
	return lines
}

func (r *Renderer) skeletonLines(v *Value, width int) []string {
	n := int(numArg(v.Arg(0), 3))
	if n < 1 {
		n = 1
	}
	if n > 10 {
		n = 10
	}
	fracs := []float64{1, 0.7, 0.45, 0.85, 0.6}
	var lines []string
	for i := 0; i < n; i++ {
		w := int(float64(width) * fracs[i%len(fracs)])
		lines = append(lines, r.styled(strings.Repeat("▒", w), "90"))
	}
	return lines
}

func (r *Renderer) labelLines(v *Value, width int) []string {
	var lines []string
	for _, l := range wrapText(v.Arg(0).Text(), width) {
		lines = append(lines, r.styled(l, "1"))
	}
	return lines
}

func (r *Renderer) iconTextLines(v *Value, width int) []string {
	text := strings.TrimSpace(v.Arg(0).Text() + " " + v.Arg(1).Text())
	var lines []string
	for _, l := range wrapText(text, width) {
		lines = append(lines, l)
	}
	return lines
}

// cellText renders a table cell, showing Tag values as pills.
func cellText(v *Value) string {
	if v != nil && v.Kind == KindCall && v.Str == "Tag" {
		return "[ " + v.Arg(0).Text() + " ]"
	}
	return v.Text()
}

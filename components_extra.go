package golang

import (
	"fmt"
	"strings"
)

// Dedicated terminal rendering for the additional standard-library
// components (see library_terminal.go). Each renders from the same
// props the upstream signatures declare; anything missing degrades
// to the generic fallback rather than disappearing.

// textLineLines renders Text/BoldText: value line plus optional
// subtext, with metric subtexts colored by sign.
func (r *Renderer) textLineLines(e *Element, width int, bold bool) []string {
	code := ""
	if bold {
		code = "1"
	} else if e.String("size") == "small" {
		code = "2"
	}
	var lines []string
	for _, l := range wrapText(r.anyText(e.Get("value")), width) {
		lines = append(lines, r.styled(l, code))
	}
	if sub := e.String("subtext"); sub != "" {
		subCode := "2"
		if e.String("subtextVariant") == "metric" {
			if strings.HasPrefix(sub, "+") {
				subCode = "38;5;42"
			} else if strings.HasPrefix(sub, "-") {
				subCode = "38;5;203"
			}
		}
		for _, l := range wrapText(sub, width) {
			lines = append(lines, r.styled(l, subCode))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

func (r *Renderer) textCalloutLines(e *Element, width int) []string {
	variant := e.String("variant")
	if variant == "" {
		variant = "neutral"
	}
	code := borderCode(variant)
	icon := "-"
	switch variant {
	case "info":
		icon = "i"
	case "success":
		icon = "+"
	case "warning":
		icon = "!"
	case "error", "danger":
		icon = "x"
	}
	var lines []string
	if title := e.String("title"); title != "" {
		lines = append(lines, truncVis(r.styled("|", code)+" "+r.styled(icon+" "+title, "1"), width))
	}
	desc := e.String("description")
	if desc == "" {
		desc = e.String("body")
	}
	for _, l := range wrapText(desc, width-2) {
		lines = append(lines, truncVis(r.styled("|", code)+" "+l, width))
	}
	if len(lines) == 0 {
		lines = append(lines, truncVis(r.styled("| "+icon, code), width))
	}
	return lines
}

func (r *Renderer) tagBlockLines(e *Element, width int) []string {
	var parts []string
	for _, t := range anyList(e.Get("tags")) {
		parts = append(parts, "["+r.anyText(t)+"]")
	}
	joined := strings.Join(parts, " ")
	var lines []string
	for _, l := range wrapText(joined, width) {
		lines = append(lines, truncVis(l, width))
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

func chipText(r *Renderer, it any, selected bool) string {
	label := itemLabelAny(r, it)
	mark := "[ ]"
	if selected {
		mark = "[x]"
	}
	return mark + " " + label
}

func (r *Renderer) chipsLines(e *Element, width int, focused bool) []string {
	items := anyList(e.Get("items"))
	selected := selectedSet(r, e)
	var lines []string
	for _, it := range items {
		prefix := "  "
		if focused {
			prefix = "> "
		}
		lines = append(lines, truncVis(prefix+chipText(r, it, selected[itemValueAny(r, it)]), width))
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("(no options)", "2"))
	}
	return lines
}

func (r *Renderer) chipLine(e *Element, selected, focused bool) string {
	label := e.String("label")
	if label == "" {
		label = e.String("value")
	}
	mark := "[ ]"
	if selected {
		mark = "[x]"
	}
	prefix := "  "
	if focused {
		prefix = "> "
	}
	code := ""
	if truthy(e.Get("disabled")) {
		code = "2"
	}
	return r.styled(prefix+mark+" "+label, code)
}

func (r *Renderer) iconButtonLine(e *Element, width int, focused bool) string {
	icon := r.anyText(e.Get("icon"))
	if el, ok := e.Get("icon").(*Element); ok && el != nil {
		if n := el.String("name"); n != "" {
			icon = n
		}
	}
	if icon == "" {
		icon = e.String("name")
	}
	text := "[ " + icon + " ]"
	if e.String("shape") == "circle" {
		text = "(" + icon + ")"
	}
	prefix := "  "
	if focused {
		prefix = "> "
	}
	line := prefix + text
	if e.String("variant") == "primary" {
		line = r.styled(line, "7")
		if focused {
			line = r.styled(prefix+text, "7")
		}
	}
	return truncVis(line, width)
}

func (r *Renderer) accordionItemLines(e *Element, width int, open bool) []string {
	marker := "+"
	if open {
		marker = "-"
	}
	lines := []string{truncVis(marker+" "+r.styled(e.String("trigger"), "1"), width)}
	if open {
		for _, l := range r.renderAny(e.Get("content"), width-2) {
			lines = append(lines, truncVis("  "+l, width))
		}
	}
	return lines
}

func (r *Renderer) accordionLines(e *Element, width int) []string {
	items := e.Elements("items")
	if len(items) == 0 {
		for _, it := range anyList(e.Get("items")) {
			if el, ok := it.(*Element); ok {
				items = append(items, el)
			}
		}
	}
	var lines []string
	for i, item := range items {
		lines = append(lines, r.accordionItemLines(item, width, i == 0)...)
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("(empty accordion)", "2"))
	}
	return lines
}

// metricTrendText formats a trend prop: an object
// {direction, value}, a plain string, or a number.
func metricTrendText(r *Renderer, v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case *Object:
		dir, _ := t.Get("direction")
		val, _ := t.Get("value")
		arrow := "^"
		if jsString(dir) == "down" {
			arrow = "v"
		}
		return arrow + r.anyText(val)
	case *Element:
		return ""
	default:
		return r.anyText(v)
	}
}

func (r *Renderer) metricIndicatorLine(e *Element) string {
	parts := []string{r.styled(r.anyText(e.Get("value")), "1")}
	if tr := metricTrendText(r, e.Get("trend")); tr != "" {
		code := "38;5;42"
		if strings.HasPrefix(tr, "v") || strings.HasPrefix(tr, "-") {
			code = "38;5;203"
		}
		parts = append(parts, r.styled("("+tr+")", code))
	}
	if sub := e.String("subtext"); sub != "" {
		parts = append(parts, r.styled(sub, "2"))
	}
	return strings.Join(parts, " ")
}

func (r *Renderer) metricIndicatorLines(e *Element, width int) []string {
	value := r.styled(r.anyText(e.Get("value")), "1")
	head := value
	if prev := e.String("previousValue"); prev != "" {
		head += " " + r.styled("(was "+prev+")", "9")
	}
	if tr := metricTrendText(r, e.Get("trend")); tr != "" {
		code := "38;5;42"
		if strings.HasPrefix(tr, "v") || strings.HasPrefix(tr, "-") {
			code = "38;5;203"
		}
		head += " " + r.styled("("+tr+")", code)
	}
	lines := []string{truncVis(head, width)}
	if sub := e.String("subtext"); sub != "" {
		lines = append(lines, truncVis(r.styled(sub, "2"), width))
	}
	return lines
}

// pieLines renders PieChart/SingleStackedBarChart: one proportional
// segmented bar plus a legend with percentages.
func (r *Renderer) pieLines(e *Element, width int) []string {
	labels := anyList(e.Get("labels"))
	values := anyList(e.Get("values"))
	if len(values) == 0 {
		if s := anyList(e.Get("series")); len(s) > 0 {
			if el, ok := s[0].(*Element); ok {
				values = anyList(el.Get("data"))
			}
		}
	}
	total := 0.0
	nums := make([]float64, len(values))
	for i, v := range values {
		nums[i] = anyNum(v, 0)
		if nums[i] > 0 {
			total += nums[i]
		}
	}
	if total <= 0 {
		return []string{r.styled("(empty chart)", "2")}
	}
	barW := width
	if barW < 10 {
		barW = 10
	}
	var bar strings.Builder
	for i, n := range nums {
		if n <= 0 {
			continue
		}
		count := int(float64(barW)*n/total + 0.5)
		if count < 1 {
			count = 1
		}
		bar.WriteString(r.styled(strings.Repeat("█", count), chartCodes[i%len(chartCodes)]))
	}
	lines := []string{truncVis(bar.String(), width)}
	for i, n := range nums {
		label := ""
		if i < len(labels) {
			label = r.anyText(labels[i])
		}
		if label == "" {
			label = fmt.Sprintf("#%d", i+1)
		}
		pct := int(float64(100)*n/total + 0.5)
		lines = append(lines, truncVis(r.styled("█", chartCodes[i%len(chartCodes)])+" "+label+" "+r.anyText(values[i])+" ("+fmt.Sprint(pct)+"%)", width))
	}
	return lines
}

func (r *Renderer) imageBlockLines(e *Element, width int) []string {
	lines := r.imageLines(e, width)
	if r.Color && e.String("alt") != "" && len(lines) > 0 && strings.Contains(lines[0], "\x1b[38;2;") {
		lines = append(lines, truncVis(r.styled(e.String("alt"), "2"), width))
	}
	return lines
}

func imageElementFrom(v any) *Element {
	switch t := v.(type) {
	case *Element:
		return t
	case *Object:
		return &Element{Type: "Image", Props: t}
	default:
		o := NewObject()
		o.Set("src", v)
		return &Element{Type: "Image", Props: o}
	}
}

func (r *Renderer) imageGalleryLines(e *Element, width int) []string {
	items := anyList(e.Get("images"))
	if len(items) == 0 {
		return []string{r.styled("(empty gallery)", "2")}
	}
	var lines []string
	for i, it := range items {
		el := imageElementFrom(it)
		lines = append(lines, r.imageLines(el, width)...)
		caption := el.String("details")
		if caption == "" {
			caption = el.String("alt")
		}
		if caption != "" {
			lines = append(lines, truncVis(r.styled(fmt.Sprintf("%d. %s", i+1, caption), "2"), width))
		}
	}
	return lines
}

// zipBlocks joins two line blocks side by side with a gap.
func zipBlocks(a, b []string, gap int) []string {
	wa := 0
	for _, l := range a {
		if n := visLen(l); n > wa {
			wa = n
		}
	}
	rows := len(a)
	if len(b) > rows {
		rows = len(b)
	}
	out := make([]string, rows)
	for i := 0; i < rows; i++ {
		la, lb := "", ""
		if i < len(a) {
			la = a[i]
		}
		if i < len(b) {
			lb = b[i]
		}
		out[i] = padVis(la, wa) + strings.Repeat(" ", gap) + lb
	}
	return out
}

func (r *Renderer) imageTextLines(e *Element, width int, large bool) []string {
	imgW := width
	if !large {
		if n := int(anyNum(e.Get("imageSize"), 0)); n > 0 && n < width {
			imgW = n
		}
	}
	title := e.String("title")
	sub := e.String("subtitle")
	if !large && e.String("layout") == "horizontal" {
		if imgW == width {
			imgW = width / 3
			if imgW < 8 {
				imgW = 8
			}
		}
		imgLines := r.imageLines(e, imgW)
		textW := width - imgW - 2
		if textW < 8 {
			textW = 8
		}
		var textLines []string
		code := ""
		if truthy(e.Get("bold")) {
			code = "1"
		}
		for _, l := range wrapText(title, textW) {
			textLines = append(textLines, r.styled(l, code))
		}
		for _, l := range wrapText(sub, textW) {
			textLines = append(textLines, r.styled(l, "2"))
		}
		var lines []string
		for _, l := range zipBlocks(imgLines, textLines, 2) {
			lines = append(lines, truncVis(l, width))
		}
		return lines
	}
	lines := r.imageLines(e, imgW)
	code := ""
	if large || truthy(e.Get("bold")) {
		code = "1"
	}
	for _, l := range wrapText(title, width) {
		lines = append(lines, r.styled(l, code))
	}
	for _, l := range wrapText(sub, width) {
		lines = append(lines, r.styled(l, "2"))
	}
	return lines
}

func (r *Renderer) optionCardLine(e *Element, selected bool) string {
	mark := "[ ]"
	if selected {
		mark = "[x]"
	}
	line := mark + " " + e.String("title")
	if sub := e.String("subtitle"); sub != "" {
		line += " - " + sub
	}
	if truthy(e.Get("disabled")) {
		line += " (disabled)"
		return r.styled(line, "2")
	}
	return line
}

func (r *Renderer) optionCardsLines(e *Element, width int, focused bool) []string {
	selected := r.anyText(e.Get("defaultValue"))
	var lines []string
	for _, it := range anyList(e.Get("items")) {
		el, ok := it.(*Element)
		if !ok {
			continue
		}
		prefix := "  "
		if focused {
			prefix = "> "
		}
		lines = append(lines, truncVis(prefix+r.optionCardLine(el, el.String("value") == selected), width))
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("(no options)", "2"))
	}
	return lines
}

func (r *Renderer) carouselLines(e *Element, width int) []string {
	children := anyList(e.Get("children"))
	if len(children) == 0 {
		return []string{r.styled("(empty carousel)", "2")}
	}
	lines := r.renderAny(children[0], width)
	dots := "o"
	for i := 1; i < len(children); i++ {
		dots += " ."
	}
	lines = append(lines, truncVis(r.styled(dots, "2"), width))
	return lines
}

// markdownLines renders a small, forgiving subset of Markdown:
// headings, bullets, quotes, fenced code (dimmed), and inline
// emphasis/link markers stripped to their text.
func (r *Renderer) markdownLines(e *Element, width int) []string {
	text := r.anyText(e.Get("textMarkdown"))
	if text == "" {
		text = e.String("text")
	}
	var lines []string
	inCode := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inCode = !inCode
			continue
		}
		code := ""
		switch {
		case inCode:
			code = "2"
		case strings.HasPrefix(line, "# "):
			line = strings.TrimSpace(line[2:])
			code = "1;4"
		case strings.HasPrefix(line, "## "):
			line = strings.TrimSpace(line[3:])
			code = "1"
		case strings.HasPrefix(line, "### "):
			line = strings.TrimSpace(line[4:])
			code = "1"
		case strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* "):
			line = "• " + strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "> "):
			line = "| " + strings.TrimSpace(line[2:])
			code = "2"
		}
		line = stripMarkdownInline(line)
		for _, l := range wrapText(line, width) {
			lines = append(lines, truncVis(r.styled(l, code), width))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

func stripMarkdownInline(s string) string {
	for {
		i := strings.Index(s, "[")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "](")
		if j < 0 {
			break
		}
		k := strings.Index(s[i+j:], ")")
		if k < 0 {
			break
		}
		s = s[:i] + s[i+1:i+j] + s[i+j+k+1:]
	}
	for _, marker := range []string{"**", "__", "`"} {
		s = strings.ReplaceAll(s, marker, "")
	}
	return s
}

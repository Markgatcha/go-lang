package golang

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Renderer draws an evaluated OpenUI Lang element tree as terminal UI.
// It is the terminal surface for a Library built with TerminalLibrary
// (or any compatible LibrarySpec): components are dispatched by their
// library type name and props are read by name.
type Renderer struct {
	Width int
	Color bool
	// Profile is the color profile used for palette-based styling
	// (see borderCodeFor). The zero value, ProfileNone, means the
	// deterministic default: ProfileANSI256 when Color is on.
	Profile    ColorProfile
	MaxLines   int // when > 0, output is truncated to this many lines
	FocusIndex int // -1 (default) = legacy first-button focus; >=0 focuses that focusable
	focusCount int
	legacySeen bool
	state      map[string]any
	typed      map[string]any // host-typed field values by input name (interactive hosts)

	// A non-nil targets slice enables hit testing. Record dimensions
	// at the actual layout width, before parents add borders and padding.
	targets []hitSpan

	// gifCache memoizes decoded animated-GIF frames per src;
	// animStart anchors frame selection to first render.
	gifCache  map[string][]gifFrame
	animStart time.Time
}

// RendererOption configures a Renderer. See NewRenderer.
type RendererOption func(*Renderer)

// WithMaxLines truncates rendered output to n lines (plus a summary
// line), which is handy for terminal panes of fixed height.
func WithMaxLines(n int) RendererOption {
	return func(r *Renderer) { r.MaxLines = n }
}

// WithFocusIndex focuses the i-th focusable element (see Focusables)
// during rendering, for example for accessibility tours.
func WithFocusIndex(i int) RendererOption {
	return func(r *Renderer) { r.FocusIndex = i }
}

// WithColorProfile sets the color profile used for palette-based
// styling. ProfileNone keeps the deterministic default (ANSI256
// when color is on); see effectiveProfile.
func WithColorProfile(p ColorProfile) RendererOption {
	return func(r *Renderer) { r.Profile = p }
}

// NewRenderer returns a Renderer for the given terminal width (<=0 means
// 72). Widths below 8 are clamped to 8.
func NewRenderer(width int, color bool, opts ...RendererOption) *Renderer {
	if width <= 0 {
		width = 72
	}
	if width < 8 {
		width = 8
	}
	r := &Renderer{Width: width, Color: color, FocusIndex: -1}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Render renders a parse Result: its root element, with $variable values
// from the result available to bindings.
func (r *Renderer) Render(result *Result) string {
	return strings.Join(r.renderLines(result), "\n")
}

// RenderString renders an element tree without result state (bindings
// resolve to their defaults or empty text).
func (r *Renderer) RenderString(root *Element) string {
	r.state = nil
	lines := r.renderRoot(root)
	return strings.Join(r.applyMaxLines(lines), "\n")
}

// RenderTo writes the rendered frame for result to w, one line at a
// time, without building the joined string.
func (r *Renderer) RenderTo(w io.Writer, result *Result) error {
	for i, l := range r.renderLines(result) {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, l); err != nil {
			return err
		}
	}
	return nil
}

func (r *Renderer) renderLines(result *Result) []string {
	r.state = nil
	var root *Element
	if result != nil {
		root = result.Root
		r.state = result.StateMap()
	}
	return r.applyMaxLines(r.renderRoot(root))
}

func (r *Renderer) renderRoot(root *Element) []string {
	r.focusCount = 0
	r.legacySeen = false
	r.targets = r.targets[:0]
	if root == nil {
		return []string{truncVis("(waiting for OpenUI Lang...)", r.Width)}
	}
	return r.renderElement(root, r.Width)
}

func (r *Renderer) applyMaxLines(lines []string) []string {
	if r.MaxLines > 0 && len(lines) > r.MaxLines {
		more := len(lines) - r.MaxLines
		lines = append(lines[:r.MaxLines], fmt.Sprintf("... (%d more lines)", more))
	}
	return lines
}

func (r *Renderer) styled(s, code string) string {
	if !r.Color || code == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// --- value helpers ---

func (r *Renderer) resolve(v any) any {
	if b, ok := v.(*Binding); ok {
		if r.state != nil {
			if val, ok := r.state[b.Name]; ok {
				return val
			}
		}
		return ""
	}
	return v
}

func anyNum(v any, def float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
			return f
		}
	case bool:
		if n {
			return 1
		}
		return 0
	}
	return def
}

func numProp(e *Element, name string, def float64) float64 {
	if e == nil {
		return def
	}
	return anyNum(e.Get(name), def)
}

func anyList(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	default:
		return []any{t}
	}
}

func (r *Renderer) anyText(v any) string {
	v = r.resolve(v)
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return jsString(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case *Element:
		return elementText(t)
	case *Object:
		for _, k := range []string{"label", "title", "name", "value"} {
			if val, ok := t.Get(k); ok {
				return r.anyText(val)
			}
		}
		if keys := t.Keys(); len(keys) > 0 {
			val, _ := t.Get(keys[0])
			return r.anyText(val)
		}
		return ""
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, r.anyText(item))
		}
		return strings.Join(parts, ", ")
	case *Plan:
		return "[action]"
	}
	return fmt.Sprint(v)
}

// elementText is the short text form of an element in scalar contexts.
func elementText(e *Element) string {
	if e == nil {
		return ""
	}
	for _, name := range []string{"label", "text", "title", "value"} {
		if s := e.String(name); s != "" {
			return s
		}
	}
	return e.Type
}

func itemLabelAny(r *Renderer, v any) string {
	v = r.resolve(v)
	switch t := v.(type) {
	case *Element:
		if s := t.String("label"); s != "" {
			return s
		}
		if s := t.String("value"); s != "" {
			return s
		}
		return elementText(t)
	case *Object:
		for _, k := range []string{"label", "title", "name", "value"} {
			if val, ok := t.Get(k); ok {
				return r.anyText(val)
			}
		}
		return ""
	}
	return r.anyText(v)
}

func itemValueAny(r *Renderer, v any) string {
	v = r.resolve(v)
	switch t := v.(type) {
	case *Element:
		if s := t.String("value"); s != "" {
			return s
		}
		return itemLabelAny(r, t)
	case *Object:
		if val, ok := t.Get("value"); ok {
			return r.anyText(val)
		}
		return itemLabelAny(r, t)
	}
	return r.anyText(v)
}

func (r *Renderer) cellText(v any) string {
	v = r.resolve(v)
	if el, ok := v.(*Element); ok && el.Type == "Tag" {
		return "[ " + el.String("label") + " ]"
	}
	return r.anyText(v)
}

// --- generic value rendering ---

func (r *Renderer) renderAny(v any, width int) []string {
	if width < 8 {
		width = 8
	}
	v = r.resolve(v)
	switch t := v.(type) {
	case nil:
		return nil
	case *Element:
		return r.renderElement(t, width)
	case []any:
		var lines []string
		for _, item := range t {
			lines = append(lines, r.renderAny(item, width)...)
		}
		return lines
	case *Object:
		var lines []string
		for _, k := range t.Keys() {
			val, _ := t.Get(k)
			child := r.renderAny(val, width-2)
			first := ""
			if len(child) > 0 {
				first = child[0]
				child = child[1:]
			}
			lines = append(lines, truncVis(k+": "+first, width))
			for _, cl := range child {
				lines = append(lines, truncVis("  "+cl, width))
			}
		}
		return lines
	case *Plan:
		return []string{r.styled(truncVis("[action: "+planNames(t)+"]", width), "35")}
	case *Binding:
		return wrapText(r.anyText(t), width)
	default:
		return wrapText(r.anyText(v), width)
	}
}

func planNames(p *Plan) string {
	names := make([]string, 0, len(p.Steps))
	for _, s := range p.Steps {
		names = append(names, s.Name)
	}
	return strings.Join(names, ", ")
}

// --- component rendering ---

func (r *Renderer) renderElement(e *Element, width int) []string {
	idx := r.focusCount
	lines := r.renderElementBody(e, width)
	if r.targets != nil && e != nil && isFocusableType(e.Type) {
		// Private CSI markers survive zero-width layout operations and
		// cannot be mistaken for 256-color foreground sequences.
		marker := fmt.Sprintf("\x1b[?%dz", len(r.targets))
		if len(lines) == 0 {
			lines = []string{""}
		}
		span := hitSpan{elem: e, idx: idx, row1: len(lines)}
		for _, line := range lines {
			span.col1 = max(span.col1, visLen(line))
		}
		r.targets = append(r.targets, span)
		lines[0] = marker + lines[0]
	}
	return lines
}

func (r *Renderer) renderElementBody(e *Element, width int) []string {
	if width < 8 {
		width = 8
	}
	if e == nil {
		return nil
	}
	if e.Unknown {
		return r.genericLines(e, width)
	}
	focused := false
	if isFocusableType(e.Type) {
		idx := r.focusCount
		r.focusCount++
		if r.FocusIndex >= 0 {
			focused = idx == r.FocusIndex
		} else if e.Type == "Button" && !r.legacySeen {
			r.legacySeen = true
			focused = true
		}
	}
	switch e.Type {
	case "Stack":
		dir := e.String("direction")
		if dir == "" {
			dir = "column"
		}
		return r.stackLines(e.Elements("children"), width, dir, gapArg(numProp(e, "gap", float64(stackGapDefault(dir)))))
	case "Card":
		dir := e.String("direction")
		if dir == "" {
			dir = "column"
		}
		return r.cardLines(e, width, dir, gapArg(numProp(e, "gap", 1)))
	case "CardHeader", "Header":
		var lines []string
		for _, l := range wrapText(e.String("title"), width) {
			lines = append(lines, r.styled(l, "1"))
		}
		if sub := e.String("subtitle"); sub != "" {
			for _, l := range wrapText(sub, width) {
				lines = append(lines, r.styled(l, "2"))
			}
		}
		return lines
	case "TextContent":
		size := e.String("size")
		code := ""
		if strings.Contains(size, "heavy") {
			code = "1;4"
		} else if strings.Contains(size, "large") {
			code = "1"
		} else if size == "small" {
			code = "2"
		}
		lines := wrapText(r.anyText(e.Get("text")), width)
		for i := range lines {
			lines[i] = r.styled(lines[i], code)
		}
		return lines
	case "Form":
		return r.formLines(e, width)
	case "FormControl":
		var lines []string
		if label := e.String("label"); label != "" {
			lines = append(lines, r.styled(truncVis(label, width), "1"))
		}
		lines = append(lines, r.renderAny(e.Get("input"), width)...)
		if hint := e.String("hint"); hint != "" {
			for _, hl := range wrapText(hint, width) {
				lines = append(lines, r.styled(hl, "2"))
			}
		}
		return lines
	case "Input":
		return []string{r.inputLine(e, width, focused)}
	case "TextArea":
		return r.textAreaLines(e, width, focused)
	case "Select":
		return r.selectLines(e, width, focused)
	case "DatePicker":
		return r.datePickerLines(e, width)
	case "Button":
		return []string{r.buttonLine(e, width, focused)}
	case "Buttons":
		return r.buttonsLines(e, width)
	case "Tabs":
		return r.tabsLines(e, width)
	case "Table":
		return r.tableLines2(e, width)
	case "EditableTable":
		return r.editableTableLines(e, width)
	case "BarChart":
		return r.barLines(e, width)
	case "LineChart":
		return r.lineChartLines(e, width)
	case "Series":
		return r.seriesLines(e, width)
	case "Metric":
		return r.metricLines(e, width)
	case "Callout":
		return r.calloutLines(e, width)
	case "Tag":
		return []string{r.tagLine(e, width)}
	case "Modal":
		return r.modalLines(e, width)
	case "Slider":
		return r.sliderLines(e, width, focused)
	case "CheckBoxGroup":
		return r.groupLines(e, width, "checkbox", focused)
	case "RadioGroup":
		return r.groupLines(e, width, "radio", focused)
	case "SwitchGroup":
		return r.groupLines(e, width, "switch", focused)
	case "CheckBoxItem":
		return []string{truncVis(r.groupItemLine(e, map[string]bool{}, "checkbox", focused), width)}
	case "RadioItem":
		return []string{truncVis(r.groupItemLine(e, map[string]bool{}, "radio", focused), width)}
	case "SwitchItem":
		return []string{truncVis(r.groupItemLine(e, map[string]bool{}, "switch", focused), width)}
	case "Image":
		return r.imageLines(e, width)
	case "CodeBlock":
		return r.codeBlockLines(e, width)
	case "ListBlock":
		return r.listLines(e, width, false)
	case "ListItem":
		return r.listItemLines(e, width)
	case "Steps":
		return r.listLines(e, width, true)
	case "Text":
		return r.textLineLines(e, width, false)
	case "BoldText":
		return r.textLineLines(e, width, true)
	case "TextCallout":
		return r.textCalloutLines(e, width)
	case "TagBlock":
		return r.tagBlockLines(e, width)
	case "Chips":
		return r.chipsLines(e, width, focused)
	case "ChipItem":
		return []string{truncVis(r.chipLine(e, false, focused), width)}
	case "IconButton":
		return []string{r.iconButtonLine(e, width, focused)}
	case "Accordion":
		return r.accordionLines(e, width)
	case "AccordionItem":
		return r.accordionItemLines(e, width, true)
	case "MetricIndicatorInline":
		return []string{truncVis(r.metricIndicatorLine(e), width)}
	case "MetricIndicatorWithStrikethrough":
		return r.metricIndicatorLines(e, width)
	case "HorizontalBarChart":
		return r.barLines(e, width)
	case "PieChart":
		return r.pieLines(e, width)
	case "SingleStackedBarChart":
		return r.pieLines(e, width)
	case "AreaChart":
		return r.lineChartLinesMode(e, width, true)
	case "RadarChart":
		return r.radarChartLines(e, width)
	case "RadialChart":
		return r.radialChartLines(e, width)
	case "ScatterChart":
		return r.scatterChartLines(e, width)
	case "ImageBlock":
		return r.imageBlockLines(e, width)
	case "ImageGallery":
		return r.imageGalleryLines(e, width)
	case "ImageText":
		return r.imageTextLines(e, width, false)
	case "ImageTextLarge":
		return r.imageTextLines(e, width, true)
	case "StepsItem":
		return []string{truncVis("- "+e.String("title")+" - "+e.String("details"), width)}
	case "OptionCard":
		return []string{truncVis(r.optionCardLine(e, false), width)}
	case "OptionCards":
		return r.optionCardsLines(e, width, focused)
	case "Carousel":
		return r.carouselLines(e, width)
	case "MarkDownRenderer":
		return r.markdownLines(e, width)
	case "EntityList":
		return r.entityListLines(e, width)
	case "SnippetCardBlock":
		return r.cardBlockLines(e, width, "SnippetCardItem")
	case "SnippetCardItem":
		return r.snippetItemLines(e, width)
	case "OverviewCardBlock":
		return r.cardBlockLines(e, width, "OverviewCardItem")
	case "OverviewCardItem":
		return r.overviewItemLines(e, width)
	case "ContextCardBlock":
		return r.cardBlockLines(e, width, "ContextCardItem")
	case "ContextCardItem":
		return r.contextItemLines(e, width)
	case "CompositeCardBlock":
		return r.cardBlockLines(e, width, "CompositeCardItem")
	case "CompositeCardItem":
		return r.compositeItemLines(e, width)
	case "VisualCardBlock":
		return r.cardBlockLines(e, width, "VisualCardItem")
	case "VisualCardItem":
		return r.visualItemLines(e, width)
	case "Slice":
		return r.sliceLines(e, width)
	case "Point":
		return r.pointLines(e, width)
	case "Skeleton":
		return r.skeletonLines(e, width)
	case "Label":
		var lines []string
		for _, l := range wrapText(e.String("text"), width) {
			lines = append(lines, r.styled(l, "1"))
		}
		return lines
	case "IconText":
		return r.iconTextLines(e, width)
	case "InlineHeader":
		var lines []string
		for _, l := range wrapText(e.String("title"), width) {
			lines = append(lines, r.styled(l, "1"))
		}
		if sub := e.String("subtitle"); sub != "" {
			for _, l := range wrapText(sub, width) {
				lines = append(lines, r.styled(l, "2"))
			}
		}
		return lines
	case "Divider", "Separator":
		return []string{r.styled(strings.Repeat("─", width), "90")}
	case "Spacer":
		n := int(numProp(e, "count", 1))
		if n < 0 {
			n = 0
		}
		if n > 5 {
			n = 5
		}
		return make([]string, n)
	case "Icon":
		return wrapText("["+e.String("name")+"]", width)
	default:
		return r.genericLines(e, width)
	}
}

func stackGapDefault(dir string) int {
	if dir == "row" {
		return 1
	}
	return 0
}

func gapArg(g float64) int {
	n := int(g)
	if n < 0 {
		n = 0
	}
	if n > 3 {
		n = 3
	}
	return n
}

func (r *Renderer) stackLines(children []*Element, width int, dir string, gap int) []string {
	if dir == "row" {
		return r.rowLines(children, width, gap)
	}
	var lines []string
	for i, ch := range children {
		bl := r.renderElement(ch, width)
		if i > 0 {
			for g := 0; g < gap; g++ {
				lines = append(lines, "")
			}
		}
		lines = append(lines, bl...)
	}
	return lines
}

func (r *Renderer) rowLines(children []*Element, width int, gap int) []string {
	n := len(children)
	if n == 0 {
		return nil
	}
	if n == 1 {
		return r.renderElement(children[0], width)
	}
	sep := 2
	colW := (width - sep*(n-1)) / n
	if colW < 8 {
		colW = 8
	}
	blocks := make([][]string, n)
	height := 0
	for i, ch := range children {
		blocks[i] = r.renderElement(ch, colW)
		if len(blocks[i]) > height {
			height = len(blocks[i])
		}
	}
	var lines []string
	for row := range height {
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			cell := ""
			if row < len(blocks[i]) {
				cell = blocks[i][row]
			}
			parts = append(parts, fitVis(cell, colW))
		}
		lines = append(lines, strings.TrimRight(strings.Join(parts, strings.Repeat(" ", sep)), " "))
	}
	return lines
}

func borderCode(variant string) string {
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

// effectiveProfile resolves the profile palette styling should use:
// no color at all when Color is off, the deterministic ANSI256
// default when no profile was requested, and the requested profile
// otherwise.
func (r *Renderer) effectiveProfile() ColorProfile {
	if !r.Color {
		return ProfileNone
	}
	if r.Profile == ProfileNone {
		return ProfileANSI256
	}
	return r.Profile
}

// borderCodeFor returns the SGR code for a variant's palette color
// under the renderer's effective profile. It is the profile-aware
// counterpart of borderCode, which stays unchanged for the legacy
// (no border prop) card path.
func (r *Renderer) borderCodeFor(variant string) string {
	key := "muted"
	switch variant {
	case "info":
		key = "info"
	case "success":
		key = "success"
	case "warning":
		key = "warning"
	case "error", "danger":
		key = "danger"
	}
	return r.effectiveProfile().FG(Palette[key])
}

func (r *Renderer) cardLines(e *Element, width int, dir string, gap int) []string {
	variant := e.String("variant")
	borderStyle := e.String("border")
	padding := int(numProp(e, "padding", 0))
	if padding < 0 {
		padding = 0
	}
	if borderStyle == "" && padding == 0 {
		// Legacy path: byte-identical to the historical rendering,
		// normal corners colored with borderCode.
		code := borderCode(variant)
		innerW := width - 4
		if innerW < 6 {
			return r.stackLines(e.Elements("children"), width, dir, gap)
		}
		inner := r.stackLines(e.Elements("children"), innerW, dir, gap)
		lines := []string{r.styled("┌"+strings.Repeat("─", innerW+2)+"┐", code)}
		for _, cl := range inner {
			lines = append(lines, r.styled("│", code)+" "+fitVis(cl, innerW)+" "+r.styled("│", code))
		}
		lines = append(lines, r.styled("└"+strings.Repeat("─", innerW+2)+"┘", code))
		return lines
	}
	// Opt-in bordered path: border="rounded"|"normal"|"double"
	// selects the corner and edge glyphs and colors them with
	// borderCodeFor; padding adds extra inner horizontal padding
	// on both sides. Padding without a border prop keeps the
	// legacy corners and color.
	tl, tr, bl, br := "┌", "┐", "└", "┘"
	horiz, vert := "─", "│"
	code := borderCode(variant)
	switch borderStyle {
	case "rounded":
		tl, tr, bl, br = "╭", "╮", "╰", "╯"
		code = r.borderCodeFor(variant)
	case "double":
		tl, tr, bl, br = "╔", "╗", "╚", "╝"
		horiz, vert = "═", "║"
		code = r.borderCodeFor(variant)
	case "normal":
		code = r.borderCodeFor(variant)
	}
	innerW := width - 4
	if innerW < 6 {
		return r.stackLines(e.Elements("children"), width, dir, gap)
	}
	if maxPad := (innerW - 1) / 2; padding > maxPad {
		padding = maxPad
	}
	contentW := innerW - 2*padding
	inner := r.stackLines(e.Elements("children"), contentW, dir, gap)
	pad := strings.Repeat(" ", padding)
	lines := []string{r.styled(tl+strings.Repeat(horiz, innerW+2)+tr, code)}
	for _, cl := range inner {
		lines = append(lines, r.styled(vert, code)+" "+pad+fitVis(cl, contentW)+pad+" "+r.styled(vert, code))
	}
	lines = append(lines, r.styled(bl+strings.Repeat(horiz, innerW+2)+br, code))
	return lines
}

func (r *Renderer) formLines(e *Element, width int) []string {
	var lines []string
	for i, f := range e.Elements("fields") {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, r.renderElement(f, width)...)
	}
	buttons := e.Elements("buttons")
	if len(buttons) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		for _, b := range buttons {
			lines = append(lines, r.renderElement(b, width)...)
		}
	}
	return lines
}

func (r *Renderer) fieldLine(display string, width int, placeholder bool, focused bool) string {
	innerW := width - 4
	if innerW < 8 {
		innerW = 8
	}
	left, right := "[ ", " ]"
	if focused {
		left, right = "> ", " <"
	}
	line := left + fitVis(display, innerW) + right
	if placeholder {
		return r.styled(line, "2")
	}
	return line
}

func (r *Renderer) inputDisplay(e *Element) (string, bool) {
	typ := e.String("type")
	val := r.resolve(e.Get("value"))
	if r.typed != nil && e.String("name") != "" {
		if tv, ok := r.typed[e.String("name")]; ok {
			val = tv
		}
	}
	if s, ok := val.(string); ok && s != "" {
		if typ == "password" {
			return strings.Repeat("•", len([]rune(s))), false
		}
		return s, false
	}
	if val != nil {
		if txt := r.anyText(val); txt != "" {
			return txt, false
		}
	}
	if ph := e.String("placeholder"); ph != "" {
		return ph, true
	}
	if typ != "" {
		return typ, true
	}
	return "input", true
}

func (r *Renderer) inputLine(e *Element, width int, focused bool) string {
	display, placeholder := r.inputDisplay(e)
	return r.fieldLine(display, width, placeholder, focused)
}

func (r *Renderer) textAreaLines(e *Element, width int, focused bool) []string {
	rows := int(numProp(e, "rows", 3))
	if rows < 1 {
		rows = 1
	}
	if rows > 8 {
		rows = 8
	}
	display, placeholder := r.inputDisplay(e)
	lines := []string{r.fieldLine(display, width, placeholder, focused)}
	for i := 1; i < rows; i++ {
		lines = append(lines, r.fieldLine("", width, false, false))
	}
	return lines
}

// A label can equal another option's value. Use labels only as a
// fallback for programs initialized with a display string.
func (r *Renderer) selectedIndex(items []any, selected string) int {
	labelMatch := -1
	for i, item := range items {
		if itemValueAny(r, item) == selected {
			return i
		}
		if labelMatch < 0 && itemLabelAny(r, item) == selected {
			labelMatch = i
		}
	}
	return labelMatch
}

func (r *Renderer) selectLines(e *Element, width int, focused bool) []string {
	items := anyList(e.Get("items"))
	selected := r.anyText(e.Get("value"))
	if r.typed != nil {
		if tv, ok := r.typed[e.String("name")]; ok {
			selected = r.anyText(tv)
		}
	}
	display := selected
	placeholder := display == ""
	if placeholder {
		display = e.String("placeholder")
	}
	if display == "" && len(items) > 0 {
		display = itemLabelAny(r, items[0])
		placeholder = true
	}
	if display == "" {
		display = "Select"
		placeholder = true
	}
	lines := []string{r.fieldLine(display+" v", width, placeholder, focused)}
	selectedIndex := r.selectedIndex(items, selected)
	for i, it := range items {
		if i >= 5 {
			lines = append(lines, r.styled(truncVis("  ...", width), "2"))
			break
		}
		label := itemLabelAny(r, it)
		marker := "-"
		code := "2"
		if i == selectedIndex {
			marker = ">"
			code = "1"
		}
		lines = append(lines, r.styled(truncVis("  "+marker+" "+label, width), code))
	}
	return lines
}

func (r *Renderer) buttonLine(e *Element, width int, focused bool) string {
	label := e.String("label")
	variant := e.String("variant")
	if label == "" {
		label = "Button"
	}
	prefix := "  "
	if focused {
		prefix = "> "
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

func (r *Renderer) buttonsLines(e *Element, width int) []string {
	buttons := e.Elements("buttons")
	dir := e.String("direction")
	if dir == "column" {
		var lines []string
		for _, b := range buttons {
			lines = append(lines, r.renderElement(b, width)...)
		}
		return lines
	}
	parts := make([]string, 0, len(buttons))
	for _, b := range buttons {
		bl := r.renderElement(b, width)
		if len(bl) > 0 {
			parts = append(parts, bl[0])
		}
	}
	return []string{truncVis(strings.Join(parts, " "), width)}
}

func (r *Renderer) tabsLines(e *Element, width int) []string {
	items := e.Elements("items")
	if len(items) == 0 {
		return []string{r.styled("(no tabs)", "2")}
	}
	segs := make([]string, 0, len(items))
	for i, it := range items {
		seg := " " + it.String("trigger") + " "
		if i == 0 {
			segs = append(segs, r.styled(seg, "1;4"))
		} else {
			segs = append(segs, r.styled(seg, "2"))
		}
	}
	header := truncVis(strings.Join(segs, "|"), width)
	lines := []string{header, r.styled(strings.Repeat("─", width), "90")}
	lines = append(lines, r.renderAny(items[0].Get("content"), width)...)
	return lines
}

func (r *Renderer) metricLines(e *Element, width int) []string {
	value := r.anyText(e.Get("value"))
	head := r.styled(value, "1")
	if trend := e.String("trend"); trend != "" {
		code := "2"
		if strings.HasPrefix(trend, "+") {
			code = "38;5;84"
		} else if strings.HasPrefix(trend, "-") {
			code = "38;5;203"
		}
		head += r.styled(" "+trend, code)
	}
	lines := []string{truncVis(head, width)}
	if label := e.String("label"); label != "" {
		lines = append(lines, r.styled(truncVis(label, width), "2"))
	}
	return lines
}

func (r *Renderer) calloutLines(e *Element, width int) []string {
	variant := e.String("variant")
	if variant == "" {
		variant = "info"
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
	for _, bl := range r.renderAny(e.Get("body"), width-2) {
		lines = append(lines, truncVis(r.styled("|", code)+" "+bl, width))
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("|", code))
	}
	return lines
}

func (r *Renderer) tagLine(e *Element, width int) string {
	label := e.String("label")
	if label == "" {
		label = "Tag"
	}
	variant := e.String("variant")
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

func (r *Renderer) modalLines(e *Element, width int) []string {
	if !truthy(r.resolve(e.Get("open"))) {
		return nil
	}
	titleV := &Element{Type: "TextContent", Props: NewObject()}
	titleV.Props.Set("text", e.String("title"))
	titleV.Props.Set("size", "large-heavy")
	kids := []*Element{titleV}
	kids = append(kids, e.Elements("children")...)
	card := &Element{Type: "Card", Props: NewObject()}
	card.Props.Set("children", anyElements(kids))
	card.Props.Set("variant", "elevated")
	card.Props.Set("direction", "column")
	card.Props.Set("gap", float64(1))
	return r.renderElement(card, width)
}

func anyElements(elems []*Element) []any {
	out := make([]any, len(elems))
	for i, e := range elems {
		out[i] = e
	}
	return out
}

func (r *Renderer) sliderLines(e *Element, width int, focused bool) []string {
	label := e.String("label")
	value := anyNum(r.resolve(e.Get("value")), 0)
	if r.typed != nil {
		if tv, ok := r.typed[e.ID]; ok && e.ID != "" {
			value = anyNum(tv, value)
		} else if tv, ok := r.typed[e.String("name")]; ok {
			value = anyNum(tv, value)
		}
	}
	min := numProp(e, "min", 0)
	max := numProp(e, "max", 100)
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
	thumb := 'O'
	if focused {
		thumb = '*'
	}
	var b strings.Builder
	for i := 0; i < trackW; i++ {
		switch {
		case i < filled:
			b.WriteRune('━')
		case i == filled:
			b.WriteRune(thumb)
		default:
			b.WriteRune('─')
		}
	}
	return []string{truncVis(prefix+b.String()+suffix, width)}
}

func selectedSet(r *Renderer, e *Element) map[string]bool {
	out := map[string]bool{}
	v := r.resolve(e.Get("value"))
	for _, item := range anyList(v) {
		out[r.anyText(item)] = true
	}
	return out
}

func itemChecked(r *Renderer, it any, selected map[string]bool) bool {
	if el, ok := it.(*Element); ok {
		if cv, present := el.Props.Get("checked"); present && cv != nil {
			return truthy(r.resolve(cv))
		}
	}
	return selected[itemValueAny(r, it)]
}

func (r *Renderer) groupItemLine(it any, selected map[string]bool, kind string, focused bool) string {
	label := itemLabelAny(r, it)
	checked := itemChecked(r, it, selected)
	var line string
	switch kind {
	case "radio":
		if checked {
			line = "(*) " + label
		} else {
			line = "( ) " + label
		}
	case "switch":
		if checked {
			line = r.styled("O", "38;5;84") + " " + label + r.styled(" (on)", "2")
		} else {
			line = "- " + label + r.styled(" (off)", "2")
		}
	default:
		if checked {
			line = "[x] " + label
		} else {
			line = "[ ] " + label
		}
	}
	if focused {
		return "> " + line
	}
	return "  " + line
}

func (r *Renderer) groupLines(e *Element, width int, kind string, focused bool) []string {
	items := anyList(e.Get("items"))
	sel := selectedSet(r, e)
	var lines []string
	for _, it := range items {
		lines = append(lines, truncVis(r.groupItemLine(it, sel, kind, focused), width))
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("(no options)", "2"))
	}
	return lines
}

func (r *Renderer) imageLines(e *Element, width int) []string {
	src := e.String("src")
	if r.Color && src != "" {
		if img, err := loadImage(src); err == nil {
			if frames := r.gifFramesFor(src); frames != nil {
				if r.animStart.IsZero() {
					r.animStart = time.Now()
				}
				img = gifFrameAt(frames, time.Since(r.animStart))
			}
			// Sixel where the terminal supports it (Windows
			// Terminal via WT_SESSION, WezTerm/foot, or an explicit
			// GO_LANG_SIXEL=1); half-blocks elsewhere. GO_LANG_SIXEL=0
			// always forces half-blocks.
			if os.Getenv("GO_LANG_SIXEL") != "0" && kittyEligible() && width >= 16 {
				if lines, ok := kittyLines(img, width); ok {
					return lines
				}
			}
			if sixelEligible() && width >= 16 {
				if lines, ok := sixelLines(img, width*8); ok {
					return lines
				}
			}
			if lines, ok := imageBlockLines(img, width); ok {
				return lines
			}
		}
	}
	alt := e.String("alt")
	if alt == "" {
		alt = "image"
	}
	line := alt
	if src != "" {
		line += " - " + src
	}
	return []string{r.styled(truncVis(line, width), "90")}
}

func (r *Renderer) codeBlockLines(e *Element, width int) []string {
	code := e.String("code")
	if code == "" {
		code = r.anyText(e.Get("code"))
	}
	return r.highlightedCodeLines(code, e.String("language"), width)
}

func (r *Renderer) listLines(e *Element, width int, numbered bool) []string {
	items := anyList(e.Get("items"))
	var lines []string
	for i, it := range items {
		marker := "- "
		if numbered {
			marker = fmt.Sprintf("%d. ", i+1)
		}
		bl := r.renderAny(it, width-visLen(marker))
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

func (r *Renderer) listItemLines(e *Element, width int) []string {
	if txt := e.String("text"); txt != "" {
		return wrapText("- "+txt, width)
	}
	bl := r.renderAny(e.Get("text"), width)
	if len(bl) == 0 {
		bl = r.renderAny(e.Get("children"), width)
	}
	var lines []string
	for j, cl := range bl {
		prefix := "- "
		if j > 0 {
			prefix = "  "
		}
		lines = append(lines, truncVis(prefix+cl, width))
	}
	return lines
}

func (r *Renderer) skeletonLines(e *Element, width int) []string {
	n := int(numProp(e, "lines", 3))
	if n < 1 {
		n = 1
	}
	if n > 10 {
		n = 10
	}
	fracs := []float64{1, 0.7, 0.45, 0.85, 0.6}
	lines := make([]string, 0, n)
	for i := 0; i < n; i++ {
		w := int(float64(width) * fracs[i%len(fracs)])
		lines = append(lines, r.styled(strings.Repeat("▒", w), "90"))
	}
	return lines
}

func (r *Renderer) iconTextLines(e *Element, width int) []string {
	if title := e.String("title"); title != "" {
		text := title
		if sub := e.String("subtitle"); sub != "" {
			text += " - " + sub
		}
		return wrapText(text, width)
	}
	parts := []string{}
	for _, name := range []string{"icon", "tone"} {
		if s := e.String(name); s != "" {
			parts = append(parts, s)
		}
	}
	return wrapText(strings.Join(parts, " "), width)
}

func (r *Renderer) genericLines(e *Element, width int) []string {
	head := "<" + e.Type + ">"
	if e.Unknown {
		head += " (unknown)"
	}
	lines := []string{r.styled(truncVis(head, width), "1")}
	if e.Props != nil {
		for k, v := range e.Props.All() {
			child := r.renderAny(v, width-2)
			first := ""
			if len(child) > 0 {
				first = child[0]
				child = child[1:]
			}
			lines = append(lines, truncVis("  "+k+": "+first, width))
			for _, cl := range child {
				lines = append(lines, truncVis("    "+cl, width))
			}
		}
	}
	return lines
}

// --- table ---

func visLen(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0x1b && i+1 < len(s) && s[i+1] == 'P' {
			// DCS (Sixel): zero width when complete (terminated by ST).
			j := i + 2
			for j+1 < len(s) && !(s[j] == 0x1b && s[j+1] == 0x5c) {
				j++
			}
			if j+1 < len(s) {
				i = j + 1 // for-post i++ moves past the ST
				continue
			}
			// Unterminated DCS: the ESC counts as a visible rune.
		} else if c == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			if j < len(s) {
				i = j // complete CSI: zero width
				continue
			}
			// Unterminated CSI: the ESC counts as a visible rune.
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

func fitVis(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if n := visLen(s); n <= width {
		return s + strings.Repeat(" ", width-n)
	}
	return truncVis(s, width)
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
	for i := 0; i < len(s); {
		c := s[i]
		if c == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			if j < len(s) {
				// Complete CSI: zero width, copy untouched.
				j++
				b.WriteString(s[i:j])
				i = j
				continue
			}
			// Unterminated CSI: ESC is an ordinary char below.
		}
		if c == 0x1b && i+1 < len(s) && s[i+1] == 'P' {
			// DCS (Sixel): copy through untouched, zero width when
			// terminated by ST; unterminated falls through.
			j := i + 2
			for j+1 < len(s) && !(s[j] == 0x1b && s[j+1] == 0x5c) {
				j++
			}
			if j+1 < len(s) {
				j += 2
				b.WriteString(s[i:j])
				i = j
				continue
			}
		}
		size := 1
		switch {
		case c >= 0xf0:
			size = 4
		case c >= 0xe0:
			size = 3
		case c >= 0xc0:
			size = 2
		}
		if i+size > len(s) {
			size = len(s) - i
		}
		limit := width - 3
		if limit < 0 {
			limit = width
		}
		if vis >= limit {
			break
		}
		b.WriteString(s[i : i+size])
		i += size
		vis++
	}
	if width >= 3 {
		b.WriteString("...")
	}
	return b.String()
}

// wrapText word-wraps text to width visible columns. Escape
// sequences (CSI/DCS) are zero-width atoms: never split, glued to
// the adjacent word. An unterminated sequence counts its ESC as an
// ordinary visible char (see visLen).
func wrapText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := ansiWords(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		lineVis := 0
		for _, w := range words {
			wv := visLen(w)
			for wv > width {
				if line != "" {
					out = append(out, line)
					line = ""
					lineVis = 0
				}
				head, tail := splitVis(w, width)
				out = append(out, head)
				w, wv = tail, visLen(tail)
			}
			if line == "" {
				line, lineVis = w, wv
			} else if lineVis+1+wv <= width {
				line += " " + w
				lineVis += 1 + wv
			} else {
				out = append(out, line)
				line, lineVis = w, wv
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

// ansiWords splits s on spaces/tabs outside escape sequences;
// zero-width sequences glue to the adjacent word.
func ansiWords(s string) []string {
	var words []string
	cur := ""
	flush := func() {
		if cur != "" {
			words = append(words, cur)
			cur = ""
		}
	}
	for i := 0; i < len(s); {
		if n := ansiSeqLen(s, i); n > 0 {
			cur += s[i : i+n]
			i += n
			continue
		}
		c := s[i]
		if c == ' ' || c == '\t' {
			flush()
			i++
			continue
		}
		size := 1
		switch {
		case c >= 0xf0:
			size = 4
		case c >= 0xe0:
			size = 3
		case c >= 0xc0:
			size = 2
		}
		if i+size > len(s) {
			size = len(s) - i
		}
		cur += s[i : i+size]
		i += size
	}
	flush()
	return words
}

// splitVis splits s after width visible columns; escape sequences
// are never cut. Zero-width sequences just past the cut stay with
// the head.
func splitVis(s string, width int) (string, string) {
	vis := 0
	for i := 0; i < len(s); {
		if n := ansiSeqLen(s, i); n > 0 {
			i += n
			continue
		}
		if vis == width {
			return s[:i], s[i:]
		}
		size := 1
		switch c := s[i]; {
		case c >= 0xf0:
			size = 4
		case c >= 0xe0:
			size = 3
		case c >= 0xc0:
			size = 2
		}
		if i+size > len(s) {
			size = len(s) - i
		}
		i += size
		vis++
	}
	return s, ""
}

// ansiSeqLen returns the byte length of the complete escape
// sequence at s[i] (CSI or DCS), or 0 if there is none, including
// an unterminated sequence.
func ansiSeqLen(s string, i int) int {
	if s[i] != 0x1b || i+1 >= len(s) {
		return 0
	}
	switch s[i+1] {
	case '[':
		j := i + 2
		for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
			j++
		}
		if j < len(s) {
			return j + 1 - i
		}
	case 'P':
		j := i + 2
		for j+1 < len(s) && !(s[j] == 0x1b && s[j+1] == 0x5c) {
			j++
		}
		if j+1 < len(s) {
			return j + 2 - i
		}
	}
	return 0
}

// FocusInfo describes one focusable element for keyboard/tour hosts.
type FocusInfo struct {
	Type  string
	ID    string
	Label string
}

func isFocusableType(t string) bool {
	switch t {
	case "Input", "TextArea", "Select", "Button", "IconButton", "Slider",
		"CheckBoxGroup", "RadioGroup", "SwitchGroup",
		"CheckBoxItem", "RadioItem", "SwitchItem":
		return true
	}
	return false
}

func isGroupType(t string) bool {
	switch t {
	case "CheckBoxGroup", "RadioGroup", "SwitchGroup", "Chips", "OptionCards":
		return true
	}
	return false
}

func focusLabel(e *Element) string {
	if e.Type == "Button" || strings.HasSuffix(e.Type, "Item") {
		if l := e.String("label"); l != "" {
			return l
		}
	}
	if n := e.String("name"); n != "" {
		return n
	}
	if l := e.String("label"); l != "" {
		return l
	}
	if e.ID != "" {
		return e.ID
	}
	return e.Type
}

// Focusables walks the tree in render order and lists focusable widgets
// (inputs, selects, buttons, sliders, option groups/items).
func Focusables(root *Element) []FocusInfo {
	var out []FocusInfo
	walkFocusables(root, func(e *Element) {
		out = append(out, FocusInfo{Type: e.Type, ID: e.ID, Label: focusLabel(e)})
	})
	return out
}

// CountFocusables returns how many focusable widgets the tree contains.
func CountFocusables(root *Element) int {
	return len(Focusables(root))
}

func walkFocusables(e *Element, visit func(*Element)) {
	if e == nil {
		return
	}
	if isFocusableType(e.Type) {
		visit(e)
	}
	if isGroupType(e.Type) {
		return
	}
	switch e.Type {
	case "Form":
		for _, f := range e.Elements("fields") {
			walkFocusables(f, visit)
		}
		for _, b := range e.Elements("buttons") {
			walkFocusables(b, visit)
		}
	case "Tabs":
		items := e.Elements("items")
		if len(items) > 0 {
			walkAnyFocus(items[0].Get("content"), visit)
		}
	case "Accordion":
		items := e.Elements("items")
		if len(items) > 0 {
			walkAnyFocus(items[0].Get("content"), visit)
		}
	case "Carousel":
		children := anyList(e.Get("children"))
		if len(children) > 0 {
			walkAnyFocus(children[0], visit)
		}
	case "Modal":
		if truthy(e.Get("open")) && e.Props != nil {
			for _, k := range e.Props.Keys() {
				for _, c := range e.Elements(k) {
					walkFocusables(c, visit)
				}
			}
		}
	case "Table":
		// Columns and cells are not focusable widgets.
	default:
		if e.Props != nil {
			for _, k := range e.Props.Keys() {
				for _, c := range e.Elements(k) {
					walkFocusables(c, visit)
				}
			}
		}
	}
}

func walkAnyFocus(v any, visit func(*Element)) {
	switch t := v.(type) {
	case *Element:
		walkFocusables(t, visit)
	case []any:
		for _, item := range t {
			walkAnyFocus(item, visit)
		}
	}
}

// kittyEligible reports whether this terminal environment likely
// understands the Kitty graphics protocol.
func kittyEligible() bool {
	switch os.Getenv("GO_LANG_KITTY") {
	case "1":
		return true
	case "0":
		return false
	}
	tp := os.Getenv("TERM_PROGRAM")
	return tp == "ghostty" || tp == "kitty" || tp == "wezterm" || tp == "WezTerm"
}

// sixelEligible reports whether this terminal environment likely
// understands Sixel graphics.
func sixelEligible() bool {
	switch os.Getenv("GO_LANG_SIXEL") {
	case "1":
		return true
	case "0":
		return false
	}
	// NOTE: Windows Terminal also advertises via WT_SESSION, but
	// it shears long DCS streams (it wraps them mid-sequence), so
	// Sixel there is opt-in only via GO_LANG_SIXEL=1 above.
	tp := os.Getenv("TERM_PROGRAM")
	return tp == "WezTerm" || tp == "foot"
}

package golang

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Markgatcha/go-lang/internal/console"
)

// Interactive terminal driving: a full-screen loop over a Session,
// the terminal analogue of lang-core's runtime hosts. It renders
// with a persistent focus highlight, cycles focus with Tab and the
// arrow keys, edits bound inputs as you type, activates buttons
// with Enter (or a mouse click), and hits-tests SGR mouse presses
// against the rendered focusable spans. PageUp/PageDown, Ctrl+U/
// Ctrl+D and the mouse wheel scroll a viewport window over tall
// content (j/k stay rune input for fields). Terminals without raw mode
// still work line-buffered; raw mode is enabled where the platform
// supports it (see setupRaw in the platform files).

// RunInteractive drives the session full-screen until q, Esc,
// Ctrl-C or end of input. width/color configure the renderer.
func (s *Session) RunInteractive(out io.Writer, in io.Reader, width int, color bool) error {
	if width < 8 {
		width = 8
	}
	restore, _ := setupRaw(in)
	defer restore()
	restoreOutput := console.EnableOutput(out)
	defer restoreOutput()
	_, _ = io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h")
	defer func() {
		_, _ = io.WriteString(out, "\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l")
	}()

	type chunk struct {
		b   []byte
		err error
	}
	ch := make(chan chunk, 8)
	go func() {
		buf := make([]byte, 128)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				cp := append([]byte(nil), buf[:n]...)
				ch <- chunk{b: cp}
			}
			if err != nil {
				ch <- chunk{err: err}
				return
			}
		}
	}()

	focus := 0
	buffers := map[string]string{}
	selIdx := map[string]int{}
	var pend []byte
	cn := &interactiveCore{
		s: s, out: out, width: width, color: color,
		buffers: buffers, selIdx: selIdx, height: terminalHeight(),
	}
	spans := cn.render(&focus)
	var tickC <-chan time.Time
	if cn.hasAnimatedGIF() {
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		tickC = ticker.C
	}
	for {
		var timeout <-chan time.Time
		if len(pend) > 0 {
			timeout = time.After(80 * time.Millisecond)
		}
		select {
		case c := <-ch:
			if c.err != nil {
				return nil
			}
			pend = append(pend, c.b...)
			for len(pend) > 0 {
				ev, n := parseInputEvent(pend)
				if n == 0 {
					break
				}
				pend = pend[n:]
				if ev.kind == evQuit {
					return nil
				}
				if ev.kind == evRune && ev.ch == 'q' {
					if el := cn.currentElem(focus); el == nil || (el.Type != "Input" && el.Type != "TextArea") {
						return nil
					}
				}
				if ev.kind != evNone {
					cn.apply(ev, &focus, spans)
					spans = cn.render(&focus)
				}
			}
		case <-tickC:
			spans = cn.render(&focus)
		case <-timeout:
			if len(pend) == 1 && pend[0] == 0x1b {
				return nil // lone Esc
			}
			pend = nil
		}
	}
}

type interactiveCore struct {
	s       *Session
	out     io.Writer
	width   int
	color   bool
	buffers map[string]string
	selIdx  map[string]int
	// height is the terminal height in rows (including the footer
	// line); 0 derives it from terminalHeight() lazily.
	height int
	// scrollOffset is the first content line shown in the window.
	scrollOffset int
	lastFocus    int // last focused index the viewport followed
	// contentLines is the total line count from the last render,
	// used to clamp scrollOffset between renders.
	contentLines int
}

// terminalHeight returns the viewport height in rows: the LINES
// environment variable when set and positive, otherwise 40.
func terminalHeight() int {
	if v := strings.TrimSpace(os.Getenv("LINES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 40
}

// maxVisibleLines is the content window height: terminal height
// minus the one-line footer, at least 1.
func (cn *interactiveCore) maxVisibleLines() int {
	h := cn.height
	if h <= 0 {
		h = terminalHeight()
	}
	if h <= 1 {
		return 1
	}
	return h - 1
}

// clampScrollOffset keeps scrollOffset within
// [0, max(0, total-maxVis)].
func (cn *interactiveCore) clampScrollOffset(total, maxVis int) {
	if maxVis < 1 {
		maxVis = 1
	}
	if cn.scrollOffset < 0 {
		cn.scrollOffset = 0
	}
	maxOff := total - maxVis
	if maxOff < 0 {
		maxOff = 0
	}
	if cn.scrollOffset > maxOff {
		cn.scrollOffset = maxOff
	}
}

// scrollBy moves the viewport by delta lines (positive = down),
// clamped to the last rendered content when known. render also
// re-clamps against fresh content on every frame.
func (cn *interactiveCore) scrollBy(delta int) {
	cn.scrollOffset += delta
	if cn.scrollOffset < 0 {
		cn.scrollOffset = 0
	}
	if cn.contentLines > 0 {
		cn.clampScrollOffset(cn.contentLines, cn.maxVisibleLines())
	}
}

func (cn *interactiveCore) currentElem(focus int) *Element {
	fs := cn.focusables()
	if focus < 0 || focus >= len(fs) {
		return nil
	}
	return fs[focus]
}

func (cn *interactiveCore) focusables() []*Element {
	var out []*Element
	walkFocusables(cn.s.Result().Root, func(e *Element) { out = append(out, e) })
	return out
}

func (cn *interactiveCore) render(focus *int) []hitSpan {
	if w, h, ok := terminalSize(); ok {
		if w >= 8 {
			cn.width = w
		}
		cn.height = h
	}
	focusables := cn.focusables()
	if len(focusables) == 0 {
		*focus = 0
	} else {
		if *focus >= len(focusables) {
			*focus = len(focusables) - 1
		}
		if *focus < 0 {
			*focus = 0
		}
	}
	lines, spans := computeHitMapTyped(cn.s.Result(), cn.width, cn.color, *focus, cn.typedValues())
	total := len(lines)
	cn.contentLines = total
	maxVis := cn.maxVisibleLines()
	if *focus != cn.lastFocus {
		// Viewport follows focus changes only, so manual
		// scrolling (PgUp/PgDn/wheel) is never fought.
		cn.lastFocus = *focus
		for _, sp := range spans {
			if sp.idx == *focus {
				if sp.row0 < cn.scrollOffset {
					cn.scrollOffset = sp.row0
				} else if sp.row0 >= cn.scrollOffset+maxVis {
					cn.scrollOffset = sp.row0 - maxVis + 1
				}
				break
			}
		}
	}
	cn.clampScrollOffset(total, maxVis)
	start := cn.scrollOffset
	end := start + maxVis
	if end > total {
		end = total
	}
	if start > end {
		start = end
	}
	visible := lines[start:end]
	spans = windowSpans(spans, start, maxVis)
	footer := " interactive UI · Tab focus · q quit "
	if len(focusables) > 0 {
		el := focusables[*focus]
		hint := "Tab focus · q quit"
		switch el.Type {
		case "Input", "TextArea":
			hint = "type to edit · Tab focus · Esc/Ctrl-C quit"
		case "Button", "IconButton":
			hint = "Enter/click to run · Tab focus · q quit"
		case "Select":
			hint = "Up/Down choose · Tab focus · q quit"
		case "Slider":
			hint = "Left/Right adjust · Tab focus · q quit"
		}
		footer = fmt.Sprintf(" [%s: %s] %s ", el.Type, focusLabel(el), hint)
	}
	if cn.scrollOffset > 0 {
		// Put the indicator first so width truncation cannot cut it.
		footer = fmt.Sprintf(" scroll %d/%d ·%s", cn.scrollOffset, total, footer)
	}
	var b strings.Builder
	b.WriteString("\x1b[H")
	for i, l := range visible {
		b.WriteString("\x1b[2K" + l)
		if i < len(visible)-1 {
			b.WriteString("\r\n")
		}
	}
	if len(visible) > 0 {
		b.WriteString("\r\n")
	}
	b.WriteString("\x1b[2K" + truncVis(footer, cn.width) + "\x1b[J")
	_, _ = io.WriteString(cn.out, b.String())
	return spans
}

// windowSpans shifts hit spans from content rows to visible
// screen rows for a window starting at offset, clipping spans
// that straddle an edge and dropping spans outside the window.
// With offset 0 the spans are returned unchanged.
func windowSpans(spans []hitSpan, offset, maxVis int) []hitSpan {
	if offset <= 0 {
		return spans
	}
	if maxVis < 1 {
		maxVis = 1
	}
	out := make([]hitSpan, 0, len(spans))
	for _, sp := range spans {
		row0 := sp.row0 - offset
		row1 := sp.row1 - offset
		if row1 <= 0 || row0 >= maxVis {
			continue
		}
		if row0 < 0 {
			row0 = 0
		}
		if row1 > maxVis {
			row1 = maxVis
		}
		sp.row0, sp.row1 = row0, row1
		out = append(out, sp)
	}
	return out
}

func elemKey(el *Element) string {
	if el.ID != "" {
		return el.ID
	}
	return el.String("name")
}

// typedValues converts Session typed field values to the flat
// map the Renderer consults (by input name, plus statement id aliases).
func (cn *interactiveCore) typedValues() map[string]any {
	if len(cn.s.typed) == 0 {
		return nil
	}
	out := make(map[string]any, len(cn.s.typed)*2)
	for k, f := range cn.s.typed {
		out[k] = f.value
	}
	for _, el := range cn.focusables() {
		if el.ID != "" && el.String("name") != "" {
			if v, ok := out[el.String("name")]; ok {
				out[el.ID] = v
			}
		}
	}
	return out
}

func (cn *interactiveCore) bufferFor(el *Element) string {
	key := elemKey(el)
	if v, ok := cn.buffers[key]; ok {
		return v
	}
	v := ""
	if b, isB := el.Get("value").(*Binding); isB && b != nil {
		if sv, present := cn.s.State()[b.Name]; present {
			v = jsString(sv)
		} else {
			v = anyTextOf(el.Get("value"))
		}
	} else if name := el.String("name"); name != "" {
		if f, present := cn.s.typed[name]; present {
			v = jsString(f.value)
		} else {
			v = anyTextOf(el.Get("value"))
		}
	}
	cn.buffers[key] = v
	return v
}

func (cn *interactiveCore) applyEdit(el *Element, value string) {
	cn.buffers[elemKey(el)] = value
	cn.s.Type(elemKey(el), value)
}

func (cn *interactiveCore) activate(el *Element) *Result {
	if el.ID != "" {
		cn.s.Click(el.ID)
		return cn.s.Result()
	}
	ev := cn.s.seededEvaluator()
	found := ""
	ev.prog.each(func(st *statement) {
		if found != "" {
			return
		}
		if e2, ok := ev.ref(st.name).(*Element); ok && e2 != nil && shallowKey(e2) == shallowKey(el) {
			found = st.name
		}
	})
	if found != "" {
		cn.s.Click(found)
	}
	return cn.s.Result()
}

func (cn *interactiveCore) cycleSelect(el *Element, dir int) {
	items := anyList(el.Get("items"))
	if len(items) == 0 {
		return
	}
	key := elemKey(el)
	if _, seeded := cn.selIdx[key]; !seeded {
		// Seed from the current value so the first Up/Down moves
		// relative to what is shown, not from index 0.
		cur := ""
		if f, ok := cn.s.typed[el.String("name")]; ok {
			cur = anyTextOf(f.value)
		}
		if cur == "" {
			if b, isB := el.Get("value").(*Binding); isB && b != nil {
				if sv, present := cn.s.State()[b.Name]; present {
					cur = anyTextOf(sv)
				}
			}
		}
		if cur == "" {
			cur = anyTextOf(el.Get("value"))
		}
		base := -1
		rdr0 := &Renderer{}
		for i, it := range items {
			if itemValueAny(rdr0, it) == cur || itemLabelAny(rdr0, it) == cur {
				base = i
				break
			}
		}
		cn.selIdx[key] = base
	}
	idx := cn.selIdx[key] + dir
	idx = ((idx % len(items)) + len(items)) % len(items)
	cn.selIdx[key] = idx
	rdr := &Renderer{}
	cn.applyEdit(el, itemValueAny(rdr, items[idx]))
}

// adjustSlider moves a Slider's value by dir steps (Left/Right),
// clamped to [min,max], recording it as typed field state.
func (cn *interactiveCore) adjustSlider(el *Element, dir int) {
	minV := anyNum(el.Get("min"), 0)
	maxV := anyNum(el.Get("max"), 100)
	if maxV <= minV {
		maxV = minV + 1
	}
	cur := anyNum(el.Get("value"), minV)
	if f, ok := cn.s.typed[elemKey(el)]; ok {
		cur = anyNum(f.value, cur)
	}
	step := (maxV - minV) / 20
	if step <= 0 {
		step = 1
	}
	nv := cur + float64(dir)*step
	if nv < minV {
		nv = minV
	}
	if nv > maxV {
		nv = maxV
	}
	cn.applyEdit(el, strconv.FormatFloat(nv, 'f', -1, 64))
}

func (cn *interactiveCore) apply(ev inputEvent, focus *int, spans []hitSpan) {
	focusables := cn.focusables()
	current := func() *Element {
		if len(focusables) == 0 || *focus >= len(focusables) {
			return nil
		}
		return focusables[*focus]
	}
	move := func(d int) {
		if len(focusables) == 0 {
			return
		}
		*focus = ((*focus+d)%len(focusables) + len(focusables)) % len(focusables)
	}
	switch ev.kind {
	case evTab:
		move(1)
	case evShiftTab:
		move(-1)
	case evDown:
		if el := current(); el != nil && el.Type == "Select" {
			cn.cycleSelect(el, 1)
		} else {
			move(1)
		}
	case evUp:
		if el := current(); el != nil && el.Type == "Select" {
			cn.cycleSelect(el, -1)
		} else {
			move(-1)
		}
	case evLeft:
		if el := current(); el != nil && el.Type == "Select" {
			cn.cycleSelect(el, -1)
		} else if el := current(); el != nil && el.Type == "Slider" {
			cn.adjustSlider(el, -1)
		}
	case evRight:
		if el := current(); el != nil && el.Type == "Select" {
			cn.cycleSelect(el, 1)
		} else if el := current(); el != nil && el.Type == "Slider" {
			cn.adjustSlider(el, 1)
		}
	case evPageUp:
		cn.scrollBy(-cn.maxVisibleLines())
	case evPageDown:
		cn.scrollBy(cn.maxVisibleLines())
	case evRune:
		el := current()
		if el == nil {
			return
		}
		if el.Type == "Input" || el.Type == "TextArea" {
			cn.applyEdit(el, cn.bufferFor(el)+string(ev.ch))
		}
	case evBackspace:
		el := current()
		if el == nil || (el.Type != "Input" && el.Type != "TextArea") {
			return
		}
		buf := []rune(cn.bufferFor(el))
		if len(buf) > 0 {
			cn.applyEdit(el, string(buf[:len(buf)-1]))
		}
	case evEnter:
		if el := current(); el != nil && (el.Type == "Button" || el.Type == "IconButton" || strings.HasSuffix(el.Type, "Item")) {
			cn.activate(el)
		}
	case evMouse:
		if ev.wheel != 0 {
			// SGR wheel: button 64 = up (-1), 65 = down (+1);
			// each notch scrolls 3 lines and is never a click.
			cn.scrollBy(ev.wheel * 3)
			return
		}
		if !ev.press {
			return
		}
		row, col := ev.my-1, ev.mx-1
		for _, sp := range spans {
			if row >= sp.row0 && row < sp.row1 && col >= sp.col0 && col < sp.col1 {
				*focus = sp.idx
				if sp.elem.Type == "Button" || sp.elem.Type == "IconButton" {
					cn.activate(sp.elem)
				}
				return
			}
		}
		for _, sp := range spans {
			if row >= sp.row0 && row < sp.row1 {
				// Column miss: focus only, never guess-activate.
				*focus = sp.idx
				return
			}
		}
	}
}

// --- input event parsing (pure, unit-tested) ---

type inputKind int

const (
	evNone inputKind = iota
	evRune
	evEnter
	evBackspace
	evTab
	evShiftTab
	evUp
	evDown
	evLeft
	evRight
	evQuit
	evMouse
	// evPageUp/evPageDown: PageUp/PageDown keys (CSI 5~/6~) and
	// Ctrl+U/Ctrl+D, which scroll instead of clashing with typing
	// (j/k stay free for input fields and focus movement).
	evPageUp
	evPageDown
)

type inputEvent struct {
	kind   inputKind
	ch     rune
	mx, my int
	press  bool
	// wheel is the scroll direction for SGR mouse-wheel events
	// (evMouse only): -1 for button 64 (wheel up), +1 for button
	// 65 (wheel down), 0 for ordinary buttons. Wheel events are
	// never clicks, so press is false for them.
	wheel int
}

// parseInputEvent decodes one terminal input event from the front
// of b, reporting bytes consumed. An incomplete sequence returns
// evNone with 0 consumed (more bytes are needed); a lone ESC also
// returns 0 so the caller can time it out as a quit.
func parseInputEvent(b []byte) (inputEvent, int) {
	if len(b) == 0 {
		return inputEvent{kind: evNone}, 0
	}
	c := b[0]
	switch {
	case c == 0x1b:
		if len(b) == 1 {
			return inputEvent{kind: evNone}, 0
		}
		if b[1] == 'O' { // SS3 arrows
			if len(b) < 3 {
				return inputEvent{kind: evNone}, 0
			}
			switch b[2] {
			case 'A':
				return inputEvent{kind: evUp}, 3
			case 'B':
				return inputEvent{kind: evDown}, 3
			case 'C':
				return inputEvent{kind: evRight}, 3
			case 'D':
				return inputEvent{kind: evLeft}, 3
			}
			return inputEvent{kind: evNone}, 3
		}
		if b[1] != '[' {
			return inputEvent{kind: evNone}, 1
		}
		i := 2
		for i < len(b) && !(b[i] >= 0x40 && b[i] <= 0x7e) {
			i++
		}
		if i >= len(b) {
			return inputEvent{kind: evNone}, 0
		}
		params := string(b[2:i])
		final := b[i]
		consumed := i + 1
		switch final {
		case 'A':
			return inputEvent{kind: evUp}, consumed
		case 'B':
			return inputEvent{kind: evDown}, consumed
		case 'C':
			return inputEvent{kind: evRight}, consumed
		case 'D':
			return inputEvent{kind: evLeft}, consumed
		case 'Z':
			return inputEvent{kind: evShiftTab}, consumed
		case '~':
			// PageUp = CSI 5~, PageDown = CSI 6~ (modifiers ignored).
			code := params
			if j := strings.IndexByte(code, ';'); j >= 0 {
				code = code[:j]
			}
			switch code {
			case "5":
				return inputEvent{kind: evPageUp}, consumed
			case "6":
				return inputEvent{kind: evPageDown}, consumed
			}
			return inputEvent{kind: evNone}, consumed
		case 'M', 'm':
			if strings.HasPrefix(params, "<") {
				parts := strings.Split(params[1:], ";")
				if len(parts) == 3 {
					btn, _ := strconv.Atoi(parts[0])
					x, _ := strconv.Atoi(parts[1])
					y, _ := strconv.Atoi(parts[2])
					// SGR wheel buttons 64/65 keep kind evMouse
					// (compatibility) but carry wheel direction
					// and are never a click press.
					wheel := 0
					switch btn {
					case 64:
						wheel = -1
					case 65:
						wheel = 1
					}
					press := final == 'M' && wheel == 0 && btn&3 == 0
					return inputEvent{kind: evMouse, mx: x, my: y, press: press, wheel: wheel}, consumed
				}
			}
			return inputEvent{kind: evNone}, consumed
		}
		return inputEvent{kind: evNone}, consumed
	case c == '\t':
		return inputEvent{kind: evTab}, 1
	case c == '\r' || c == '\n':
		return inputEvent{kind: evEnter}, 1
	case c == 0x7f || c == 0x08:
		return inputEvent{kind: evBackspace}, 1
	case c == 0x03:
		return inputEvent{kind: evQuit}, 1
	case c == 0x15: // Ctrl+U: scroll a page up
		return inputEvent{kind: evPageUp}, 1
	case c == 0x04: // Ctrl+D: scroll a page down
		return inputEvent{kind: evPageDown}, 1
	case c < 0x20:
		return inputEvent{kind: evNone}, 1
	default:
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			if !utf8.FullRune(b) {
				return inputEvent{kind: evNone}, 0
			}
			return inputEvent{kind: evNone}, 1
		}
		return inputEvent{kind: evRune, ch: r}, size
	}
}

// --- hit testing ---

type hitSpan struct {
	elem       *Element
	idx        int
	row0, row1 int
	col0, col1 int
}

var spanMarkerRe = regexp.MustCompile("\x1b\\[38;5;(\\d+)m")

// computeHitMap renders result with span markers and maps screen
// rows/columns to focusable elements. Returned lines have markers
// stripped.
func computeHitMap(result *Result, width int, color bool, focus int) ([]string, []hitSpan) {
	return computeHitMapTyped(result, width, color, focus, nil)
}

// computeHitMapTyped is computeHitMap with host-typed field values
// (from Session.typed) fed to the renderer so unbound inputs and
// selects show what the user typed, not just their literals.
func computeHitMapTyped(result *Result, width int, color bool, focus int, typed map[string]any) ([]string, []hitSpan) {
	r := NewRenderer(width, color, WithFocusIndex(focus))
	r.spanMarker = true
	r.typed = typed
	raw := r.renderLines(result)
	var focusables []*Element
	if result != nil {
		walkFocusables(result.Root, func(e *Element) { focusables = append(focusables, e) })
	}
	heights := make([]int, len(focusables))
	widths := make([]int, len(focusables))
	for i, el := range focusables {
		sr := NewRenderer(width, false)
		sl := sr.RenderString(el)
		if sl == "" {
			heights[i] = 1
			continue
		}
		lines := strings.Split(sl, "\n")
		heights[i] = len(lines)
		for _, l := range lines {
			if n := len([]rune(l)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	var spans []hitSpan
	clean := make([]string, len(raw))
	for li, line := range raw {
		// One span per marker on the line: row layouts place
		// several focusables on a single physical line.
		matches := spanMarkerRe.FindAllStringSubmatchIndex(line, -1)
		for mi, m := range matches {
			idx, _ := strconv.Atoi(line[m[2]:m[3]])
			if idx < 0 || idx >= len(focusables) {
				continue
			}
			col0 := len([]rune(stripANSI(line[:m[0]])))
			h := 1
			if idx < len(heights) && heights[idx] > 0 {
				h = heights[idx]
			}
			row1 := li + h
			if row1 > len(raw) {
				row1 = len(raw)
			}
			col1 := col0 + width
			if idx < len(widths) && widths[idx] > 0 {
				col1 = col0 + widths[idx]
			}
			if mi+1 < len(matches) {
				if nc := len([]rune(stripANSI(line[:matches[mi+1][0]]))); nc > col0 {
					col1 = nc
				}
			}
			spans = append(spans, hitSpan{elem: focusables[idx], idx: idx, row0: li, row1: row1, col0: col0, col1: col1})
		}
	}
	for li, line := range raw {
		for i := range focusables {
			line = strings.ReplaceAll(line, spanMarkerFor(i), "")
		}
		clean[li] = line
	}
	return clean, spans
}
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == 'P' {
			// DCS (Sixel): drop the whole sequence.
			j := i + 2
			for j+1 < len(s) && !(s[j] == 0x1b && s[j+1] == '\\') {
				j++
			}
			if j+1 < len(s) {
				j += 2
			} else {
				j = len(s)
			}
			i = j
			continue
		}
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// hasAnimatedGIF reports whether the current tree contains an
// Image-like element pointing at a .gif source (drives the
// interactive playback ticker).
func (cn *interactiveCore) hasAnimatedGIF() bool {
	found := false
	walkTree(cn.s.Result().Root, "", func(e *Element, _ string) {
		if found {
			return
		}
		src := e.String("src")
		if strings.HasSuffix(strings.ToLower(src), ".gif") {
			found = true
		}
	})
	return found
}

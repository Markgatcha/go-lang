package golang

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Interactive terminal driving: a full-screen loop over a Session,
// the terminal analogue of lang-core's runtime hosts. It renders
// with a persistent focus highlight, cycles focus with Tab and the
// arrow keys, edits bound inputs as you type, activates buttons
// with Enter (or a mouse click), and hits-tests SGR mouse presses
// against the rendered focusable spans. Terminals without raw mode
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
	cn := &interactiveCore{s: s, out: out, width: width, color: color, buffers: buffers, selIdx: selIdx}
	spans := cn.render(&focus)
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
	lines, spans := computeHitMap(cn.s.Result(), cn.width, cn.color, *focus)
	footer := " interactive UI · Tab/Up/Down focus · type to edit · Enter run · q quit "
	if len(focusables) > 0 {
		el := focusables[*focus]
		footer = fmt.Sprintf(" [%s: %s] Tab/Up/Down focus · type to edit · Enter run · q quit ", el.Type, focusLabel(el))
	}
	var b strings.Builder
	b.WriteString("\x1b[H")
	for i, l := range lines {
		b.WriteString("\x1b[2K" + l)
		if i < len(lines)-1 {
			b.WriteString("\r\n")
		}
	}
	if len(lines) > 0 {
		b.WriteString("\r\n")
	}
	b.WriteString("\x1b[2K" + truncVis(footer, cn.width) + "\x1b[J")
	_, _ = io.WriteString(cn.out, b.String())
	return spans
}

func elemKey(el *Element) string {
	if el.ID != "" {
		return el.ID
	}
	return el.String("name")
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
	idx := cn.selIdx[key] + dir
	idx = ((idx % len(items)) + len(items)) % len(items)
	cn.selIdx[key] = idx
	rdr := &Renderer{}
	cn.applyEdit(el, itemValueAny(rdr, items[idx]))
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
		}
	case evRight:
		if el := current(); el != nil && el.Type == "Select" {
			cn.cycleSelect(el, 1)
		}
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
		if el := current(); el != nil && (el.Type == "Button" || strings.HasSuffix(el.Type, "Item")) {
			cn.activate(el)
		}
	case evMouse:
		if !ev.press {
			return
		}
		row, col := ev.my-1, ev.mx-1
		for _, sp := range spans {
			if row >= sp.row0 && row < sp.row1 && col >= sp.col0 && col < sp.col1 {
				*focus = sp.idx
				if sp.elem.Type == "Button" {
					cn.activate(sp.elem)
				}
				return
			}
		}
		for _, sp := range spans {
			if row >= sp.row0 && row < sp.row1 {
				*focus = sp.idx
				if sp.elem.Type == "Button" {
					cn.activate(sp.elem)
				}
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
)

type inputEvent struct {
	kind   inputKind
	ch     rune
	mx, my int
	press  bool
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
		case 'M', 'm':
			if strings.HasPrefix(params, "<") {
				parts := strings.Split(params[1:], ";")
				if len(parts) == 3 {
					btn, _ := strconv.Atoi(parts[0])
					x, _ := strconv.Atoi(parts[1])
					y, _ := strconv.Atoi(parts[2])
					return inputEvent{kind: evMouse, mx: x, my: y, press: final == 'M' && btn&3 == 0}, consumed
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
	r := NewRenderer(width, color, WithFocusIndex(focus))
	r.spanMarker = true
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
		m := spanMarkerRe.FindStringSubmatchIndex(line)
		if m != nil {
			idx, _ := strconv.Atoi(line[m[2]:m[3]])
			if idx >= 0 && idx < len(focusables) {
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
				spans = append(spans, hitSpan{elem: focusables[idx], idx: idx, row0: li, row1: row1, col0: col0, col1: col1})
			}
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

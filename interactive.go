package golang

import (
	"fmt"
	"io"
	"os"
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
	var pend []byte
	cn := &interactiveCore{
		s: s, out: out, width: width, color: color,
		height: terminalHeight(), cursor: -1, lastFocus: -1,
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
	controls   []*Element
	cursor     int
	lastCursor int
	s          *Session
	out        io.Writer
	width      int
	color      bool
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
	fs := cn.controls
	if focus < 0 || focus >= len(fs) {
		return nil
	}
	return fs[focus]
}

func (cn *interactiveCore) render(focus *int) []hitSpan {
	if w, h, ok := terminalSize(); ok {
		if w >= 8 {
			cn.width = w
		}
		cn.height = h
	}
	// Record controls while rendering so hidden tabs and closed modals
	// never take keyboard focus or shift mouse indices.
	r := NewRenderer(cn.width, cn.color, WithFocusIndex(*focus))
	r.cursor = cn.cursor
	r.controls = []*Element{}
	lines, spans := r.hitMap(cn.s.Result())
	// A panel change can move the button that triggered it. Follow its
	// statement ID instead of handing the next Enter to a different action.
	previous := cn.currentElem(*focus)
	if previous != nil && previous.ID != "" && (*focus >= len(r.controls) || r.controls[*focus].ID != previous.ID) {
		*focus = 0
		for i, control := range r.controls {
			if control.ID == previous.ID {
				*focus = i
				break
			}
		}
	} else if *focus >= len(r.controls) {
		*focus = 0
	}
	if *focus != r.FocusIndex {
		cn.cursor, r.cursor, r.FocusIndex = -1, -1, *focus
		lines, spans = r.hitMap(cn.s.Result())
	}
	cn.controls = r.controls
	cn.cursor = r.cursor
	total := len(lines)
	cn.contentLines = total
	maxVis := cn.maxVisibleLines()
	if *focus != cn.lastFocus || cn.cursor != cn.lastCursor {
		// Viewport follows focus changes only, so manual
		// scrolling (PgUp/PgDn/wheel) is never fought.
		cn.lastFocus = *focus
		cn.lastCursor = cn.cursor
		for _, sp := range spans {
			if sp.idx == *focus {
				if (isGroupType(sp.elem.Type) || sp.elem.Type == "Tabs") && cn.cursor >= 0 && sp.item != cn.cursor {
					continue
				}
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
	footer := cn.footer(cn.currentElem(*focus), total)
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

// Reserve space for navigation and quit before adding the focus label.
func (cn *interactiveCore) footer(el *Element, total int) string {
	position, shortPosition := "", ""
	if cn.scrollOffset > 0 {
		shortPosition = fmt.Sprintf("%d/%d ", cn.scrollOffset, total)
		position = "scroll " + shortPosition + "· "
	}
	label, action, compact, quit := "interactive UI · ", "", "", "q quit"
	if el != nil {
		label = fmt.Sprintf("[%s: %s] ", el.Type, focusLabel(el))
		switch el.Type {
		case "Input", "TextArea":
			action, quit = "type to edit · ", "Esc quit"
		case "Button", "IconButton":
			action, compact = "Enter/click to run · ", "Enter · "
		case "Select":
			action, compact = "Up/Down choose · ", "↑↓ · "
		case "Slider":
			action, compact = "Left/Right adjust · ", "←→ · "
		case "Tabs":
			action, compact = "Left/Right panel · ", "←→ · "
		case "RadioGroup", "CheckBoxGroup", "SwitchGroup", "Chips", "OptionCards":
			action, compact = "Arrows move · Space select · ", "↕ Space · "
		}
	}
	keys := "Tab focus · " + quit
	for _, hint := range []string{
		" " + position + label + action + keys,
		" " + position + action + keys,
		shortPosition + compact + keys,
		compact + "Tab · " + quit,
		keys,
	} {
		// Leave the last cell free. At the right margin the erase
		// sequence after the footer can clear the last glyph.
		if visLen(hint) < cn.width {
			return hint
		}
	}
	return quit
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

// Read from the live session on each edit. A button may have reset
// the field, or replaced the list of choices since the last keystroke.
func (cn *interactiveCore) fieldValue(el *Element) any {
	if b, ok := fieldProp(el).(*Binding); ok && b != nil {
		return cn.s.State()[b.Name]
	}
	if passwordInput(el) {
		if edit := cn.s.typed[cn.s.keyOf(el)]; edit.password && edit.binding == "" {
			return edit.value
		}
	}
	return fieldProp(el)
}

func (cn *interactiveCore) applyEdit(el *Element, value any) {
	cn.s.editField(el, value)
}

func (cn *interactiveCore) activate(el *Element) {
	// Run the displayed plan directly. Inline buttons have no statement
	// ID and unrelated buttons can have the same label.
	plan, _ := el.Get("action").(*Plan)
	cn.s.runPlan(plan, el)
}

func (cn *interactiveCore) cycleSelect(el *Element, dir int) {
	items := anyList(el.Get("items"))
	if len(items) == 0 {
		return
	}
	cur := anyTextOf(cn.fieldValue(el))
	rdr := &Renderer{}
	base := rdr.selectedIndex(items, cur)
	if base < 0 && dir < 0 {
		base = 0
	}
	idx := (base + dir + len(items)) % len(items)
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
	cur := anyNum(cn.fieldValue(el), minV)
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
	cn.applyEdit(el, nv)
}

func (cn *interactiveCore) apply(ev inputEvent, focus *int, spans []hitSpan) {
	focusables := cn.controls
	el := cn.currentElem(*focus)
	move := func(d int) {
		if len(focusables) == 0 {
			return
		}
		*focus = ((*focus+d)%len(focusables) + len(focusables)) % len(focusables)
		cn.cursor = -1
	}
	switch ev.kind {
	case evTab:
		move(1)
	case evShiftTab:
		move(-1)
	case evUp, evDown, evLeft, evRight:
		if el == nil {
			return
		}
		dir := 1
		if ev.kind == evUp || ev.kind == evLeft {
			dir = -1
		}
		horizontal := ev.kind == evLeft || ev.kind == evRight
		switch {
		case el.Type == "Select":
			cn.cycleSelect(el, dir)
		case isGroupType(el.Type):
			cn.moveChoice(el, dir)
		case horizontal && el.Type == "Slider":
			cn.adjustSlider(el, dir)
		case horizontal && el.Type == "Tabs":
			cn.switchTab(el, dir, 0)
		case !horizontal:
			move(dir)
		}
	case evPageUp:
		cn.scrollBy(-cn.maxVisibleLines())
	case evPageDown:
		cn.scrollBy(cn.maxVisibleLines())
	case evRune:
		if el == nil {
			return
		}
		if el.Type == "Input" || el.Type == "TextArea" {
			cn.applyEdit(el, anyTextOf(cn.fieldValue(el))+string(ev.ch))
		} else if ev.ch == ' ' && isGroupType(el.Type) {
			cn.choose(el, cn.cursor)
		}
	case evBackspace:
		if el == nil || (el.Type != "Input" && el.Type != "TextArea") {
			return
		}
		buf := []rune(anyTextOf(cn.fieldValue(el)))
		if len(buf) > 0 {
			cn.applyEdit(el, string(buf[:len(buf)-1]))
		}
	case evEnter:
		if el == nil {
			return
		}
		switch {
		case isGroupType(el.Type):
			cn.choose(el, cn.cursor)
		case el.Type == "Tabs":
			cn.switchTab(el, 1, 0)
		case el.Type == "Button" || el.Type == "IconButton" || strings.HasSuffix(el.Type, "Item"):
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
				cn.cursor = -1
				switch {
				case isGroupType(sp.elem.Type):
					cn.choose(sp.elem, sp.item)
				case sp.elem.Type == "Tabs":
					cn.switchTab(sp.elem, 0, sp.item)
				case sp.elem.Type == "Button" || sp.elem.Type == "IconButton":
					cn.activate(sp.elem)
				}
				return
			}
		}
		for _, sp := range spans {
			if row >= sp.row0 && row < sp.row1 {
				// Column miss: focus only, never guess-activate.
				*focus = sp.idx
				cn.cursor = -1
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
	item       int
	row0, row1 int
	col0, col1 int
}

const markerPrefix = "\x1b[?"

// computeHitMap renders result with span markers and maps screen
// rows/columns to focusable elements. Returned lines have markers
// stripped.
func computeHitMap(result *Result, width int, color bool, focus int) ([]string, []hitSpan) {
	return NewRenderer(width, color, WithFocusIndex(focus)).hitMap(result)
}

func (r *Renderer) hitMap(result *Result) ([]string, []hitSpan) {
	r.targets = []hitSpan{}
	lines := r.renderLines(result)
	spans := make([]hitSpan, 0, len(r.targets))
	for row, line := range lines {
		var clean strings.Builder
		start, col := 0, 0
		for pos := 0; pos < len(line); {
			offset := strings.Index(line[pos:], markerPrefix)
			if offset < 0 {
				break
			}
			pos += offset
			digits := pos + len(markerPrefix)
			end := digits
			for end < len(line) && line[end] >= '0' && line[end] <= '9' {
				end++
			}
			if end == digits || end == len(line) || line[end] != 'z' {
				pos = end
				continue
			}
			prefix := line[start:pos]
			clean.WriteString(prefix)
			col += visLen(prefix)
			pos = end + 1
			start = pos
			idx, err := strconv.Atoi(line[digits:end])
			if err != nil || idx >= len(r.targets) {
				continue
			}
			target := r.targets[idx]
			target.row0, target.row1 = row, min(row+target.row1, len(lines))
			target.col0, target.col1 = col, min(col+target.col1, r.Width)
			spans = append(spans, target)
		}
		if start > 0 {
			if clean.Len() == 0 {
				lines[row] = line[start:]
			} else {
				clean.WriteString(line[start:])
				lines[row] = clean.String()
			}
		}
	}
	return lines, spans
}

// hasAnimatedGIF reports whether the current tree contains an
// Image-like element pointing at a .gif source (drives the
// interactive playback ticker).
func (cn *interactiveCore) hasAnimatedGIF() bool {
	found := false
	walkTree(cn.s.Result().Root, nil, func(e *Element, _ fieldKey, _ bool) {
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

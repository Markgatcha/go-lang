package golang

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// tallSource builds a program whose stack has an Input on top
// followed by n one-line TextContent elements, so the rendered
// content is much taller than a small terminal viewport.
func tallSource(n int) string {
	var b strings.Builder
	b.WriteString("$name = \"Mark\"\nroot = Stack([inp")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, ", t%d", i)
	}
	b.WriteString("])\ninp = Input(\"name\", \"Your name\", \"text\", null, $name)\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "t%d = TextContent(\"line%02d\")\n", i, i)
	}
	return b.String()
}

func TestParseInputEventScrollKeys(t *testing.T) {
	cases := []struct {
		in       string
		kind     inputKind
		wheel    int
		mx, my   int
		press    bool
		consumed int
	}{
		// PageUp/PageDown keys: CSI 5~ / CSI 6~
		{"\x1b[5~", evPageUp, 0, 0, 0, false, 4},
		{"\x1b[6~", evPageDown, 0, 0, 0, false, 4},
		{"\x1b[5;5~", evPageUp, 0, 0, 0, false, 6},
		{"\x1b[6;5~", evPageDown, 0, 0, 0, false, 6},
		{"\x1b[3~", evNone, 0, 0, 0, false, 4}, // Delete: consumed, no scroll
		// Ctrl+U / Ctrl+D scroll by a page.
		{"\x15", evPageUp, 0, 0, 0, false, 1},
		{"\x04", evPageDown, 0, 0, 0, false, 1},
		// SGR mouse wheel: button 64 up, 65 down. Kind stays
		// evMouse for compatibility; wheel carries direction
		// and a wheel event is never a click press.
		{"\x1b[<64;10;5M", evMouse, -1, 10, 5, false, 11},
		{"\x1b[<65;10;5M", evMouse, 1, 10, 5, false, 11},
		{"\x1b[<65;3;2M", evMouse, 1, 3, 2, false, 10}, // existing case, extended
		{"\x1b[<64;10;5m", evMouse, -1, 10, 5, false, 11},
		// Ordinary click is unchanged: no wheel, press on M.
		{"\x1b[<0;10;5M", evMouse, 0, 10, 5, true, 10},
	}
	for _, tc := range cases {
		ev, n := parseInputEvent([]byte(tc.in))
		if ev.kind != tc.kind || ev.wheel != tc.wheel || ev.mx != tc.mx || ev.my != tc.my || ev.press != tc.press || n != tc.consumed {
			t.Errorf("parse %q = %+v consumed %d, want kind=%v wheel=%d mx=%d my=%d press=%v consumed=%d", tc.in, ev, n, tc.kind, tc.wheel, tc.mx, tc.my, tc.press, tc.consumed)
		}
	}
}

func TestTerminalHeightAndMaxVisible(t *testing.T) {
	t.Setenv("LINES", "10")
	if got := terminalHeight(); got != 10 {
		t.Errorf("terminalHeight with LINES=10 = %d, want 10", got)
	}
	cn := &interactiveCore{} // height 0: derived lazily
	if got := cn.maxVisibleLines(); got != 9 {
		t.Errorf("maxVisibleLines (LINES=10) = %d, want 9 (height-1)", got)
	}
	cn.height = 20
	if got := cn.maxVisibleLines(); got != 19 {
		t.Errorf("maxVisibleLines (height=20) = %d, want 19", got)
	}
	t.Setenv("LINES", "bogus")
	if got := terminalHeight(); got != 40 {
		t.Errorf("terminalHeight with bogus LINES = %d, want 40 default", got)
	}
}

func TestScrollByClamps(t *testing.T) {
	cn := &interactiveCore{height: 10, contentLines: 60} // maxVisible 9, max offset 51
	cn.scrollBy(9)
	if cn.scrollOffset != 9 {
		t.Errorf("after +9 offset = %d, want 9", cn.scrollOffset)
	}
	cn.scrollBy(1000)
	if cn.scrollOffset != 51 {
		t.Errorf("after huge + offset = %d, want clamped 51", cn.scrollOffset)
	}
	cn.scrollBy(-1000)
	if cn.scrollOffset != 0 {
		t.Errorf("after huge - offset = %d, want clamped 0", cn.scrollOffset)
	}
	// Content shorter than the viewport: offset always 0.
	cn2 := &interactiveCore{height: 10, contentLines: 5}
	cn2.scrollBy(9)
	if cn2.scrollOffset != 0 {
		t.Errorf("short content offset = %d, want 0", cn2.scrollOffset)
	}
}

func TestWindowSpansShiftsAndClips(t *testing.T) {
	spans := []hitSpan{
		{idx: 0, row0: 0, row1: 2, col0: 0, col1: 5},
		{idx: 1, row0: 5, row1: 8, col0: 0, col1: 5},
		{idx: 2, row0: 20, row1: 22, col0: 0, col1: 5},
	}
	got := windowSpans(spans, 6, 9)
	// idx0 rows 0..2 -> -6..-4, fully above the window: dropped.
	// idx1 rows 5..8 -> -1..2 clipped to 0..2.
	// idx2 rows 20..22 -> 14..16, beyond the 9-line window: dropped.
	if len(got) != 1 || got[0].idx != 1 || got[0].row0 != 0 || got[0].row1 != 2 {
		t.Errorf("windowSpans = %+v, want only idx1 clipped to rows 0..2", got)
	}
	if same := windowSpans(spans, 0, 9); len(same) != 3 || same[2].row0 != 20 {
		t.Errorf("windowSpans offset 0 changed spans: %+v", same)
	}
}

func TestNarrowFooter(t *testing.T) {
	for _, width := range []int{24, 38, 72} {
		for _, offset := range []int{0, 12} {
			cn := interactiveCore{width: width, scrollOffset: offset}
			for typ, key := range map[string]string{"CheckBoxGroup": "Space", "Button": "Enter", "Tabs": "Tab", "Input": "Esc"} {
				hint := cn.footer(&Element{Type: typ, Props: NewObject()}, 60)
				quit := "q quit"
				if typ == "Input" {
					quit = "Esc quit"
				}
				if visLen(hint) >= width || !strings.Contains(hint, key) || !strings.Contains(hint, "Tab") || !strings.Contains(hint, quit) {
					t.Errorf("%s at %d columns: %q", typ, width, hint)
				}
			}
		}
	}
}

func TestInteractiveScrollRendersWindow(t *testing.T) {
	lib := TerminalLibrary()
	s := NewSession(lib, tallSource(60), nil)
	var out bytes.Buffer
	cn := &interactiveCore{s: s, out: &out, width: 72, color: false,
		height: 10}
	focus := 0
	cn.render(&focus)
	first := out.String()
	out.Reset()
	if strings.Contains(first, "scroll ") {
		t.Errorf("unscrolled footer should have no scroll indicator:\n%s", first)
	}
	if !strings.Contains(first, "line00") {
		t.Errorf("first window should show the top lines:\n%s", first)
	}

	cn.scrollBy(cn.maxVisibleLines()) // one page: 9 with height 10
	cn.render(&focus)
	scrolled := out.String()
	if !strings.Contains(scrolled, "scroll 9/") {
		t.Errorf("scrolled footer should contain 'scroll 9/':\n%s", scrolled)
	}
	if strings.Contains(scrolled, "line00") {
		t.Errorf("scrolled window should not show the first content line:\n%s", scrolled)
	}
}

// driveTall runs a scripted interactive session over a 60-line
// stack in a 10-row terminal (9 visible lines), then quits with
// Ctrl+C, and checks the final $name and footer indicator.
func driveTall(t *testing.T, input, wantScroll string) {
	t.Helper()
	t.Setenv("LINES", "10")
	lib := TerminalLibrary()
	s := NewSession(lib, tallSource(60), nil)
	var out bytes.Buffer
	if err := s.RunInteractive(&out, strings.NewReader(input), 72, false); err != nil {
		t.Fatal(err)
	}
	if got := s.State()["$name"]; got != "Mark!" {
		t.Errorf("$name = %v, want Mark! (typing must work after scrolling)", got)
	}
	if wantScroll != "" && !strings.Contains(out.String(), wantScroll) {
		t.Errorf("output missing %q (footer scroll indicator):\n%s", wantScroll, out.String())
	}
}

func TestInteractiveCtrlDScrollsAndTypingWorks(t *testing.T) {
	// Ctrl+D scrolls one page (LINES=10 -> 9 lines), then "!"
	// still edits the focused Input, then Ctrl+C quits.
	driveTall(t, "\x04!\x03", "scroll 9/")
}

func TestInteractivePageKeysScrollAndTypingWorks(t *testing.T) {
	// PageDown, PageDown, PageUp nets one page down (offset 9);
	// typing still works, Ctrl+C quits.
	driveTall(t, "\x1b[6~\x1b[6~\x1b[5~!\x03", "scroll 9/")
}

func TestInteractiveWheelScrollsAndTypingWorks(t *testing.T) {
	// Two wheel-down notches = 2*3 = 6 lines; typing still
	// works, Ctrl+C quits. A wheel-up notch at the top clamps
	// at 0, so it is sent first to prove no negative offset.
	driveTall(t, "\x1b[<64;1;1M\x1b[<65;1;1M\x1b[<65;1;1M!\x03", "scroll 6/")
}

func TestInteractiveCtrlUScrollsBackUp(t *testing.T) {
	// Ctrl+D then Ctrl+U returns to the top: no offset in the
	// final frame, but the scrolled intermediate frame did
	// show the indicator. Typing works throughout.
	t.Setenv("LINES", "10")
	lib := TerminalLibrary()
	s := NewSession(lib, tallSource(60), nil)
	var out bytes.Buffer
	if err := s.RunInteractive(&out, strings.NewReader("\x04\x15!\x03"), 72, false); err != nil {
		t.Fatal(err)
	}
	if got := s.State()["$name"]; got != "Mark!" {
		t.Errorf("$name = %v, want Mark!", got)
	}
	if !strings.Contains(out.String(), "scroll 9/") {
		t.Errorf("output missing intermediate 'scroll 9/':\n%s", out.String())
	}
}

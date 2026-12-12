package golang

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestParseInputEvent(t *testing.T) {
	cases := []struct {
		in       string
		kind     inputKind
		ch       rune
		mx, my   int
		press    bool
		consumed int
	}{
		{"a", evRune, 'a', 0, 0, false, 1},
		{"\t", evTab, 0, 0, 0, false, 1},
		{"\x1b[Z", evShiftTab, 0, 0, 0, false, 3},
		{"\r", evEnter, 0, 0, 0, false, 1},
		{"\n", evEnter, 0, 0, 0, false, 1},
		{"\x7f", evBackspace, 0, 0, 0, false, 1},
		{"\x08", evBackspace, 0, 0, 0, false, 1},
		{"\x1b[A", evUp, 0, 0, 0, false, 3},
		{"\x1b[B", evDown, 0, 0, 0, false, 3},
		{"\x1b[C", evRight, 0, 0, 0, false, 3},
		{"\x1b[D", evLeft, 0, 0, 0, false, 3},
		{"\x1bOA", evUp, 0, 0, 0, false, 3},
		{"\x03", evQuit, 0, 0, 0, false, 1},
		{"\x1b[<0;10;5M", evMouse, 0, 10, 5, true, 10},
		{"\x1b[<0;10;5m", evMouse, 0, 10, 5, false, 10},
		{"\x1b[<65;3;2M", evMouse, 0, 3, 2, false, 10},
		{"\x1b", evNone, 0, 0, 0, false, 0},
		{"\x1b[", evNone, 0, 0, 0, false, 0},
		{"é", evRune, 'é', 0, 0, false, 2},
	}
	for _, tc := range cases {
		ev, n := parseInputEvent([]byte(tc.in))
		if ev.kind != tc.kind || ev.ch != tc.ch || ev.mx != tc.mx || ev.my != tc.my || ev.press != tc.press || n != tc.consumed {
			t.Errorf("parse %q = %+v consumed %d, want kind=%v ch=%q mx=%d my=%d press=%v consumed=%d", tc.in, ev, n, tc.kind, tc.ch, tc.mx, tc.my, tc.press, tc.consumed)
		}
	}
}

const interactiveTestSrc = "$name = \"Mark\"\nroot = Stack([inp, go, TextContent(\"hi \" + $name)])\ninp = Input(\"name\", \"Your name\", \"text\", null, $name)\ngo = Button(\"Go\", @ToAssistant(\"sent\"))\n"

func TestComputeHitMapSpans(t *testing.T) {
	lib := TerminalLibrary()
	s := NewSession(lib, interactiveTestSrc, nil)
	lines, spans := computeHitMap(s.Result(), 72, false, 0)
	if len(spans) != 2 {
		t.Fatalf("spans = %d, want 2 (input + button): %+v", len(spans), spans)
	}
	foundButton := false
	for _, sp := range spans {
		if sp.elem.Type == "Button" {
			foundButton = true
			if sp.row0 < 0 || sp.row0 >= len(lines) || !strings.Contains(lines[sp.row0], "Go") {
				t.Errorf("button span row %d does not contain label: %q", sp.row0, lines[sp.row0])
			}
		}
		if strings.Contains(lines[sp.row0], "\x1b[38;5;") {
			t.Errorf("marker leaked into display line %q", lines[sp.row0])
		}
	}
	if !foundButton {
		t.Error("no button span")
	}
}

func TestInteractiveScriptedDrive(t *testing.T) {
	lib := TerminalLibrary()
	s := NewSession(lib, interactiveTestSrc, nil)
	var out bytes.Buffer
	// Type "!" then backspace then "?": buffer Mark -> Mark! -> Mark -> Mark?
	// Tab to the button, Enter activates, q quits.
	input := "!\x7f?\t\rq"
	if err := s.RunInteractive(&out, strings.NewReader(input), 72, false); err != nil {
		t.Fatal(err)
	}
	if got := s.State()["$name"]; got != "Mark?" {
		t.Errorf("$name = %v, want Mark?", got)
	}
	events := s.Events()
	if len(events) != 1 || events[0].Type != "continue_conversation" || events[0].Message != "sent" {
		t.Errorf("events = %+v, want one continue_conversation sent", events)
	}
	if !strings.Contains(out.String(), "\x1b[?1049h") || !strings.Contains(out.String(), "\x1b[?1049l") {
		t.Error("alt-screen enter/exit sequences missing")
	}
	if !strings.Contains(out.String(), "Mark?") {
		t.Error("final frame does not show edited value")
	}
}

func TestInteractiveMouseClickActivatesButton(t *testing.T) {
	lib := TerminalLibrary()
	s := NewSession(lib, interactiveTestSrc, nil)
	_, spans := computeHitMap(s.Result(), 72, false, 0)
	var btn hitSpan
	found := false
	for _, sp := range spans {
		if sp.elem.Type == "Button" {
			btn = sp
			found = true
		}
	}
	if !found {
		t.Fatal("no button span")
	}
	var out bytes.Buffer
	input := fmt.Sprintf("\x1b[<0;%d;%dMq", btn.col0+1, btn.row0+1)
	if err := s.RunInteractive(&out, strings.NewReader(input), 72, false); err != nil {
		t.Fatal(err)
	}
	events := s.Events()
	if len(events) != 1 || events[0].Message != "sent" {
		t.Errorf("mouse-click events = %+v, want sent", events)
	}
}

func TestResetControlsBeforeNextEdit(t *testing.T) {
	s := NewSession(nil, `$name = "Go"
$line = "A"
$gain = 10
root = Stack([name, line, gain, reset])
name = Input("title", "Title", "text", null, $name)
line = Select("route", [SelectItem("A"), SelectItem("B"), SelectItem("C")], null, null, $line)
gain = Slider("Gain", $gain, 0, 20)
reset = Button("Reset", @Reset($name, $line, $gain))
`, nil)
	var out bytes.Buffer
	// Edit each field, reset, then edit again from the defaults.
	keys := "x\t\x1b[B\t\x1b[C\t\r\ty\t\x1b[B\t\x1b[Cq"
	if err := s.RunInteractive(&out, strings.NewReader(keys), 72, false); err != nil {
		t.Fatal(err)
	}
	state := s.State()
	if state["$name"] != "Goy" || state["$line"] != "B" || state["$gain"] != float64(11) {
		t.Fatalf("stale values after reset: %+v", state)
	}
	if !strings.Contains(out.String(), "55%") {
		t.Error("slider did not render numeric state")
	}
}

func TestSelectPrefersValueOverEarlierLabel(t *testing.T) {
	src := "$choice = \"b\"\nroot = Select(\"route\", [SelectItem(\"a\", \"b\"), SelectItem(\"b\", \"Bay\"), SelectItem(\"c\", \"Park\")], null, null, $choice)\n"
	s := NewSession(nil, src, nil)
	screen := NewRenderer(52, false).Render(s.Result())
	if strings.Contains(screen, "> b") || !strings.Contains(screen, "> Bay") {
		t.Errorf("expected only the option with value b to be marked:\n%s", screen)
	}
	if err := s.RunInteractive(&bytes.Buffer{}, strings.NewReader("\x1b[Bq"), 52, false); err != nil {
		t.Fatal(err)
	}
	if got := s.State()["$choice"]; got != "c" {
		t.Fatalf("Down selected %v, want c", got)
	}
}

func TestInteractiveSelectAndQuitKeys(t *testing.T) {
	lib := TerminalLibrary()
	src := "$choice = \"a\"\nroot = Stack([sel, TextContent($choice)])\nsel = Select(\"sel\", [SelectItem(\"a\", \"A\"), SelectItem(\"b\", \"B\")], null, null, $choice)\n"
	s := NewSession(lib, src, nil)
	var out bytes.Buffer
	// Down on a focused Select cycles to "b"; Esc quits.
	if err := s.RunInteractive(&out, strings.NewReader("\x1b[B\x1b"), 72, false); err != nil {
		t.Fatal(err)
	}
	if got := s.State()["$choice"]; got != "b" {
		t.Errorf("$choice = %v, want b after Down cycle", got)
	}
}

package golang

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func renderSource(t *testing.T, path string, width int) string {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	p.Feed(string(src))
	p.Finish()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	return NewRenderer(width, false).RenderParser(p)
}

func TestSignupRender(t *testing.T) {
	out := renderSource(t, "examples/signup.lang", 72)
	for _, line := range strings.Split(out, "\n") {
		if visLen(line) > 72 {
			t.Errorf("line exceeds width 72 (%d): %q", visLen(line), line)
		}
	}
	for _, want := range []string{"Create your account", "you@example.com", "Submit", "Cancel", "Pro", "Mark"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q\n---\n%s", want, out)
		}
	}
	submit := strings.Index(out, "[ Submit ]")
	cancel := strings.Index(out, "[ Cancel ]")
	if submit < 0 || cancel < 0 || submit > cancel {
		t.Errorf("expected Submit before Cancel in row; submit=%d cancel=%d\n%s", submit, cancel, out)
	}
	if !strings.Contains(out, ">") {
		t.Errorf("expected focused button marker\n%s", out)
	}
}

func TestDashboardRenderTableAndChart(t *testing.T) {
	out := renderSource(t, "examples/dashboard.lang", 72)
	for _, want := range []string{"Launch week dashboard", "This week", "Starter", "342", "$3,934", "Daily signups"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q\n---\n%s", want, out)
		}
	}
	var monBar, thuBar int
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Mon │") {
			monBar = strings.Count(line, "█")
		}
		if strings.Contains(line, "Thu │") {
			thuBar = strings.Count(line, "█")
		}
	}
	if thuBar <= monBar {
		t.Errorf("chart scaling wrong: Thu(%d) should exceed Mon(%d)\n%s", thuBar, monBar, out)
	}
}

func TestMissingRefInArrayOmitted(t *testing.T) {
	p := parseAll(t, "root = Stack([nope])\n")
	out := NewRenderer(40, false).RenderParser(p)
	if strings.Contains(out, "nope") {
		t.Errorf("unresolved array ref should be omitted while streaming:\n%s", out)
	}
	p2 := parseAll(t, "root = TextContent(nope)\n")
	out2 := NewRenderer(40, false).RenderParser(p2)
	if strings.Contains(out2, "nope") {
		t.Errorf("unresolved direct ref should render empty, not its name:\n%s", out2)
	}
}

func TestCardAndWrap(t *testing.T) {
	p := parseAll(t, "root = Card([t], \"info\")\nt = TextContent(\"one two three four five six seven eight nine ten\", \"body\")\n")
	out := NewRenderer(24, false).RenderParser(p)
	lines := strings.Split(out, "\n")
	if len(lines) < 4 {
		t.Fatalf("card render too short:\n%s", out)
	}
	for _, line := range lines {
		if visLen(line) > 24 {
			t.Errorf("card line exceeds width: %q", line)
		}
	}
	if !strings.HasPrefix(lines[0], "┌") || !strings.HasPrefix(lines[len(lines)-1], "└") {
		t.Errorf("card border missing:\n%s", out)
	}
}

func TestDividerAndSpacer(t *testing.T) {
	p := parseAll(t, "root = Stack([a, d, s, b])\na = TextContent(\"A\")\nd = Divider()\ns = Spacer(2)\nb = TextContent(\"B\")\n")
	out := NewRenderer(20, false).RenderParser(p)
	lines := strings.Split(out, "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 lines (A, divider, 2 blanks, B), got %d:\n%q", len(lines), out)
	}
	if !strings.Contains(lines[1], "─") {
		t.Errorf("divider line missing rule: %q", lines[1])
	}
	if lines[2] != "" || lines[3] != "" || lines[4] != "B" {
		t.Errorf("spacer lines wrong: %q", lines)
	}
}

func TestVisLenSkipsANSISequences(t *testing.T) {
	for input, want := range map[string]int{
		"plain":                   5,
		"\x1b[1mhi\x1b[0m":        2,
		"\x1b[38;5;214m│\x1b[0m":  1,
		"\x1b[1;4mTitle\x1b[0m  ": 7,
		"a\x1b[38;5;81mb\x1b[0mc": 3,
	} {
		if got := visLen(input); got != want {
			t.Errorf("visLen(%q) = %d, want %d", input, got, want)
		}
	}
}

var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestColorRenderRightBorderAligns(t *testing.T) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	p.Feed(string(src))
	p.Finish()
	out := NewRenderer(72, true).RenderParser(p)
	lines := strings.Split(out, "\n")
	// First 15 lines are the card; every one must be exactly 72 visible
	// columns so the right border lines up regardless of styling.
	for i := 0; i < 15 && i < len(lines); i++ {
		stripped := ansiPattern.ReplaceAllString(lines[i], "")
		if n := len([]rune(stripped)); n != 72 {
			t.Errorf("card line %d visible width = %d, want 72: %q", i, n, stripped)
		}
	}
}

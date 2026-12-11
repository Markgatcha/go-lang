package golang_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

func renderExample(t *testing.T, name string, width int, color bool) string {
	t.Helper()
	data, err := os.ReadFile("examples/" + name + ".lang")
	if err != nil {
		t.Fatal(err)
	}
	result := golang.Parse(string(data), golang.TerminalLibrary())
	if len(result.Errors) > 0 {
		t.Fatalf("%s parse errors: %+v", name, result.Errors)
	}
	return golang.NewRenderer(width, color).Render(result)
}

func TestSignupRenderAligned(t *testing.T) {
	out := renderExample(t, "signup", 72, true)
	lines := strings.Split(out, "\n")
	// The card is the first 15 lines; every line must be exactly 72
	// visible columns so the right border lines up regardless of styling.
	for i := 0; i < 15 && i < len(lines); i++ {
		stripped := ansiPattern.ReplaceAllString(lines[i], "")
		if n := len([]rune(stripped)); n != 72 {
			t.Errorf("card line %d visible width = %d, want 72: %q", i, n, stripped)
		}
	}
	for _, want := range []string{"Create your account", "you@example.com", "Submit", "Cancel", "Pro", "Mark"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q:\n%s", want, out)
		}
	}
}

func TestDashboardAndReposRender(t *testing.T) {
	out := renderExample(t, "dashboard", 72, false)
	for _, want := range []string{"Launch week dashboard", "Active users", "1284", "Top plans", "Starter", "342", "$3,934", "Daily signups", "Range"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard missing %q:\n%s", want, out)
		}
	}
	out = renderExample(t, "repos", 100, false)
	for _, want := range []string{"Repositories", "Stars", "go-lang", "9500"} {
		if !strings.Contains(out, want) {
			t.Errorf("repos missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "go-lang") > strings.Index(out, "openui") {
		t.Errorf("repos rows should be sorted by stars desc:\n%s", out)
	}
	if strings.Contains(out, "$") {
		t.Errorf("repos render leaked a raw $variable:\n%s", out)
	}
}

func TestUnknownComponentDiagnostic(t *testing.T) {
	result := golang.Parse("root = Stack([Bogus()])\n", golang.TerminalLibrary())
	if len(result.Errors) == 0 || result.Errors[0].Code != "unknown-component" || result.Errors[0].Component != "Bogus" {
		t.Fatalf("errors = %+v, want unknown-component for Bogus", result.Errors)
	}
	// The unknown child is dropped from the value tree; rendering the
	// remaining stack must not panic and renders empty.
	out := golang.NewRenderer(48, false).Render(result)
	if strings.Contains(out, "Bogus") {
		t.Errorf("dropped unknown component should not render:\n%s", out)
	}
}

func TestModalVisibilityAndBindingValue(t *testing.T) {
	src := "$show = false\nroot = Modal(\"Edit\", $show, [TextContent(\"Form body\")])\n"
	out := golang.NewRenderer(48, false).Render(golang.Parse(src, golang.TerminalLibrary()))
	if strings.Contains(out, "Form body") {
		t.Errorf("modal should be hidden by default:\n%s", out)
	}
	p := golang.NewParser(golang.TerminalLibrary(), golang.WithState(map[string]any{"$show": true}))
	out = golang.NewRenderer(48, false).Render(p.Feed(src))
	if !strings.Contains(out, "Form body") {
		t.Errorf("modal should show with WithState:\n%s", out)
	}
	src2 := "$name = \"a\"\nroot = Input(\"n\", \"Your name\", \"text\", null, $name)\n"
	p2 := golang.NewParser(golang.TerminalLibrary(), golang.WithState(map[string]any{"$name": "bound-value"}))
	out2 := golang.NewRenderer(48, false).Render(p2.Feed(src2))
	if !strings.Contains(out2, "bound-value") {
		t.Errorf("bound input should show WithState value:\n%s", out2)
	}
}

func TestTagPillInTableViaEach(t *testing.T) {
	src := "rows = Query(\"tickets\", {}, {rows: [{priority: \"high\"}, {priority: \"low\"}]})\n" +
		"tbl = Table([Col(\"Priority\", @Each(rows.rows, \"t\", Tag(t.priority, null, \"sm\", t.priority == \"high\" ? \"danger\" : \"neutral\")))])\n" +
		"root = tbl\n"
	result := golang.Parse(src, golang.TerminalLibrary())
	out := golang.NewRenderer(48, false).Render(result)
	if !strings.Contains(out, "[ high ]") || !strings.Contains(out, "[ low ]") {
		t.Errorf("tag pills:\n%s", out)
	}
}

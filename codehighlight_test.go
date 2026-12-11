package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// codeBlockEl builds a CodeBlock element through the public API,
// exactly as the integration swap renders it.
func codeBlockEl(code, language string) *golang.Element {
	props := golang.NewObject()
	props.Set("code", code)
	props.Set("language", language)
	return &golang.Element{Type: "CodeBlock", Props: props}
}

func TestHighlightedCodeLinesColorAndWrap(t *testing.T) {
	// Local strip helper: drop CSI sequences, count what remains.
	strip := func(s string) string {
		var b strings.Builder
		for i := 0; i < len(s); {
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
	renderCode := func(code, language string, width int, color bool) string {
		return golang.NewRenderer(width, color).RenderString(codeBlockEl(code, language))
	}

	// Colored Go snippet: keyword, string, number and comment spans.
	code := "package main\nfunc main() { x := 42; s := \"hi\" } // done"
	colored := renderCode(code, "go", 72, true)
	for _, want := range []string{
		"\x1b[38;5;81mfunc\x1b[0m",    // keyword
		"\x1b[38;5;150m\"hi\"\x1b[0m", // string
		"\x1b[38;5;214m42\x1b[0m",     // number
		"\x1b[2m// done\x1b[0m",       // comment
		"\x1b[38;5;81m|\x1b[0m ",      // original gutter framing
	} {
		if !strings.Contains(colored, want) {
			t.Errorf("colored output missing %q:\n%q", want, colored)
		}
	}
	// Stripped, the colored output is the plain framing verbatim.
	plainLines := []string{"| package main", "| func main() { x := 42; s := \"hi\" } // done"}
	gotLines := strings.Split(colored, "\n")
	if len(gotLines) != len(plainLines) {
		t.Fatalf("colored lines = %d, want %d:\n%q", len(gotLines), len(plainLines), colored)
	}
	for i, want := range plainLines {
		if got := strip(gotLines[i]); got != want {
			t.Errorf("stripped line %d = %q, want %q", i, got, want)
		}
	}

	// No-color output is byte-identical plain text (indentation kept).
	indented := "if x {\n    return \"yes\"\n}"
	plain := renderCode(indented, "go", 72, false)
	wantPlain := "| if x {\n|     return \"yes\"\n| }"
	if plain != wantPlain {
		t.Errorf("no-color output = %q, want %q", plain, wantPlain)
	}
	if strings.ContainsRune(plain, '\x1b') {
		t.Errorf("no-color output contains ESC: %q", plain)
	}

	// Python hash comments and the C-like fallback (block comment).
	py := renderCode("x = 'a' # note", "python", 72, true)
	for _, want := range []string{"\x1b[38;5;150m'a'\x1b[0m", "\x1b[2m# note\x1b[0m"} {
		if !strings.Contains(py, want) {
			t.Errorf("python output missing %q:\n%q", want, py)
		}
	}
	cLike := renderCode("int x; /* c */", "", 72, true)
	for _, want := range []string{"\x1b[38;5;81mint\x1b[0m", "\x1b[2m/* c */\x1b[0m"} {
		if !strings.Contains(cLike, want) {
			t.Errorf("c-like output missing %q:\n%q", want, cLike)
		}
	}

	// Width invariant: a long line wraps (plain-first, then
	// highlighted) and every rendered line fits the width.
	const width = 20
	long := "func veryLongFunctionName(argumentOne, argumentTwo) { return 12345 }"
	for _, color := range []bool{true, false} {
		out := renderCode(long, "go", width, color)
		lines := strings.Split(out, "\n")
		if len(lines) < 2 {
			t.Errorf("color=%v: long line did not wrap:\n%q", color, out)
		}
		for i, line := range lines {
			vis := strip(line)
			if n := len([]rune(vis)); n > width {
				t.Errorf("color=%v line %d visible width %d > %d: %q", color, i, n, width, vis)
			}
			if !strings.HasPrefix(vis, "| ") {
				t.Errorf("color=%v line %d missing gutter: %q", color, i, vis)
			}
		}
	}
}

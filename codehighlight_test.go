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

func TestHighlightLexerEdges(t *testing.T) {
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
	render := func(code, language string) string {
		return golang.NewRenderer(220, true).RenderString(codeBlockEl(code, language))
	}
	kw := func(s string) string { return "\x1b[38;5;81m" + s + "\x1b[0m" }
	str := func(s string) string { return "\x1b[38;5;150m" + s + "\x1b[0m" }
	num := func(s string) string { return "\x1b[38;5;214m" + s + "\x1b[0m" }
	cmt := func(s string) string { return "\x1b[2m" + s + "\x1b[0m" }

	cases := []struct {
		name     string
		code     string
		language string
		want     []string
		notWant  []string
	}{
		{
			"unterminated string", `x := "abc return 42`, "go",
			[]string{str(`"abc return 42`)},
			[]string{kw("return"), num("42")},
		},
		{
			"unterminated block comment", `func x() {} /* open return 42`, "go",
			[]string{kw("func"), cmt(`/* open return 42`)},
			[]string{kw("return"), num("42")},
		},
		{
			"block comment then code", `/* return */ return 42`, "go",
			[]string{cmt(`/* return */`), kw("return"), num("42")},
			nil,
		},
		{
			"empty block comment then code", `/**/ return 1`, "go",
			[]string{cmt(`/**/`), kw("return"), num("1")},
			nil,
		},
		{
			"escaped quotes in string", `s := "a \"return\" b"; return 1`, "go",
			[]string{str(`"a \"return\" b"`), kw("return"), num("1")},
			nil,
		},
		{
			"escaped backslash before closing quote", `s := "a\\"; return 1`, "go",
			[]string{str(`"a\\"`), kw("return")},
			nil,
		},
		{
			"trailing backslash unterminated string", `s := "abc\`, "go",
			[]string{str(`"abc\`)},
			nil,
		},
		{
			"keywords inside string", `s := "func return"`, "go",
			[]string{str(`"func return"`)},
			[]string{kw("func"), kw("return")},
		},
		{
			"keywords inside line comment", `x := 1 // func return`, "go",
			[]string{num("1"), cmt(`// func return`)},
			[]string{kw("func"), kw("return")},
		},
		{
			"keywords inside block comment", `/* func return */ x := 1`, "go",
			[]string{cmt(`/* func return */`), num("1")},
			[]string{kw("func"), kw("return")},
		},
		{
			"comment markers inside string", `s := "// func /*"; return 2`, "go",
			[]string{str(`"// func /*"`), kw("return"), num("2")},
			nil,
		},
		{
			"quote inside line comment", `// "func" return`, "go",
			[]string{cmt(`// "func" return`)},
			[]string{kw("func"), str(`"func"`)},
		},
		{
			"apostrophe inside line comment", `// don't return`, "go",
			[]string{cmt(`// don't return`)},
			[]string{kw("return"), str(`'t return`)},
		},
		{
			"number suffixes and forms", `a:=42u; b:=0xFF; c:=1_000; d:=3.14f64; e:=10L; f:=0b101; g:=1e-10; h:=.5; i:=2.5e+3; j:=0x1p-2; k:=1.`, "go",
			[]string{num("42u"), num("0xFF"), num("1_000"), num("3.14f64"), num("10L"), num("0b101"), num("1e-10"), num(".5"), num("2.5e+3"), num("0x1p-2"), num("1.")},
			nil,
		},
		{
			"range dots stay outside number", `for i in 1..10 {}`, "rust",
			[]string{kw("for"), kw("in"), num("1") + ".." + num("10")},
			[]string{num("1..10"), num("..10"), num(".10")},
		},
		{
			"inclusive range dots stay outside number", `for i in 1..=10 {}`, "rust",
			[]string{num("1") + "..=" + num("10")},
			[]string{num("1..=10")},
		},
		{
			"member dot stays outside number", `s = 1.toString()`, "javascript",
			[]string{num("1") + ".toString()"},
			[]string{num("1.toString"), num("1.")},
		},
		{
			"decimal point before exponent", `x:=1.e10; y:=1.e-10`, "go",
			[]string{num("1.e10"), num("1.e-10")},
			nil,
		},
		{
			"rust lifetimes are not strings", `fn f<'a>(x: &'a str) -> &'a str { x }`, "rust",
			[]string{kw("fn")},
			[]string{str(`'a>(x: &'`), str(`'a str { x }`)},
		},
		{
			"rust char literals stay strings", `let c = 'a'; let d = '\''; let e = '\n';`, "rust",
			[]string{str(`'a'`), str(`'\''`), str(`'\n'`)},
			nil,
		},
		{
			"go rune escaped quote", `c := '\''; return 1`, "go",
			[]string{str(`'\''`), kw("return"), num("1")},
			nil,
		},
		{
			"python triple quoted with inner quote", `x = """say "hi" return"""`, "python",
			[]string{str(`"""say "hi" return"""`)},
			[]string{kw("return")},
		},
		{
			"python triple single quoted", `x = '''return None'''`, "python",
			[]string{str(`'''return None'''`)},
			[]string{kw("return"), kw("None")},
		},
		{
			"python triple unterminated", `x = """return None`, "python",
			[]string{str(`"""return None`)},
			[]string{kw("return"), kw("None")},
		},
		{
			"hash inside python string", `s = "# return" # return`, "python",
			[]string{str(`"# return"`), cmt(`# return`)},
			[]string{kw("return")},
		},
		{
			"identifiers containing keywords", `format important returnValue ifx := 1`, "go",
			[]string{num("1")},
			[]string{kw("for"), kw("import"), kw("return"), kw("if")},
		},
		{
			"raw string backslash is literal", "s := `a\\\"b`; return 1", "go",
			[]string{str("`a\\\"b`"), kw("return")},
			nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := render(tc.code, tc.language)
			if got, want := strip(out), "| "+tc.code; got != want {
				t.Errorf("stripped output = %q, want %q", got, want)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%q", want, out)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(out, notWant) {
					t.Errorf("output unexpectedly contains %q:\n%q", notWant, out)
				}
			}
		})
	}
}

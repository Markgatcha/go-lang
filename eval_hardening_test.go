package golang_test

import (
	"os"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func parseClean(t *testing.T, src string) *golang.Result {
	t.Helper()
	res := golang.Parse(src, golang.TerminalLibrary())
	if len(res.Errors) > 0 {
		t.Fatalf("parse errors: %+v\nsrc:\n%s", res.Errors, src)
	}
	return res
}

func renderClean(t *testing.T, src string) string {
	t.Helper()
	return golang.NewRenderer(72, false).Render(parseClean(t, src))
}

func hasCode(res *golang.Result, code string) bool {
	for _, e := range res.Errors {
		if e.Code == code {
			return true
		}
	}
	return false
}

func TestEvalOperatorsAndPrecedence(t *testing.T) {
	cases := map[string]string{
		"1 + 2 * 3":                "7",
		"10 - 4 - 3":               "3",
		"2 * 3 + 4":                "10",
		"1 + 2 == 3":               "true",
		"true || false && false":   "true",
		"!true":                    "false",
		"-5 + 3":                   "-2",
		"\"x\" + 1 + 2":            "x12",
		"1 + 2 + \"x\"":            "3x",
		"10 % 3":                   "1",
		"7 / 2":                    "3.5",
		"false ? 1 : true ? 2 : 3": "2",
		"1e3":                      "1000",
	}
	for expr, want := range cases {
		src := "root = TextContent(" + expr + ")\n"
		got := strings.TrimSpace(renderClean(t, src))
		if got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
}

func TestEvalBuiltins(t *testing.T) {
	rows := "data = Query(\"x\", {}, {rows: [{n: \"a\", v: 1}, {n: \"b\", v: 5}, {n: \"C\", v: 9}]})\n"
	cases := map[string]string{
		"@Count(data.rows)":   "3",
		"@Sum(data.rows.v)":   "15",
		"@Avg(data.rows.v)":   "5",
		"@Min(data.rows.v)":   "1",
		"@Max(data.rows.v)":   "9",
		"@First(data.rows).n": "a",
		"@Last(data.rows).n":  "C",
		"@Round(3.14159, 2)":  "3.14",
		"@Abs(-5)":            "5",
		"@Floor(2.7)":         "2",
		"@Ceil(2.1)":          "3",
		"@Count(@Filter(data.rows, \"v\", \">\", 3))":            "2",
		"@Count(@Filter(data.rows, \"n\", \"==\", \"b\"))":       "1",
		"@Count(@Filter(data.rows, \"n\", \"contains\", \"b\"))": "1",
		"@Count(@Filter(data.rows, \"n\", \"contains\", \"B\"))": "0",
		"@Count(@Filter(data.rows, \"v\", \"!=\", 5))":           "2",
		"@Sort(data.rows, \"v\", \"asc\")[0].n":                  "a",
		"@Sort(data.rows, \"v\", \"desc\")[0].n":                 "C",
	}
	for expr, want := range cases {
		src := rows + "root = TextContent(" + expr + ")\n"
		got := strings.TrimSpace(renderClean(t, src))
		if got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
	src := rows + "root = TextContent(data.rows[1].n)\n"
	if got := strings.TrimSpace(renderClean(t, src)); got != "b" {
		t.Errorf("data.rows[1].n = %q, want b", got)
	}
	src = rows + "root = TextContent(@Count(data.rows.n))\n"
	if got := strings.TrimSpace(renderClean(t, src)); got != "3" {
		t.Errorf("pluck count = %q, want 3", got)
	}
}

func TestEvalStreamingPartials(t *testing.T) {
	p := golang.NewParser(golang.TerminalLibrary())
	res := p.Feed("root = Card([header, kpis])\nheader = Head")
	if res.Root == nil || res.Root.Type != "Card" {
		t.Fatalf("partial root = %+v, want Card", res.Root)
	}
	res = p.Feed("er(\"Tickets\", \"Today\")\nkpis = Stack([open")
	if !res.Incomplete {
		t.Error("program ending inside a bracket should be Incomplete")
	}
	var types []string
	for _, c := range res.Root.Elements("children") {
		types = append(types, c.Type)
	}
	if len(types) != 2 || types[0] != "Header" || types[1] != "Stack" {
		t.Errorf("partial children types = %v, want [Header Stack]", types)
	}
}

func TestEvalByteByByteMatchesWhole(t *testing.T) {
	data, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := golang.NewParser(golang.TerminalLibrary())
	src := string(data)
	for i := 0; i < len(src); i++ {
		p.Feed(src[i : i+1])
	}
	res := p.Finish()
	if len(res.Errors) > 0 {
		t.Fatalf("byte-by-byte errors: %+v", res.Errors)
	}
	out := golang.NewRenderer(72, false).Render(res)
	if !strings.Contains(out, "Create your account") {
		t.Errorf("byte-by-byte render:\n%s", out)
	}
	whole := renderClean(t, src)
	if out != whole {
		t.Errorf("byte-by-byte render differs from whole parse:\nbyte:\n%s\nwhole:\n%s", out, whole)
	}
}

func TestEvalFencesAndComments(t *testing.T) {
	fence := string([]byte{96, 96, 96})
	src := "Here is the UI:\n\n" + fence + "openui\nroot = TextContent(\"fenced\")\n" + fence + "\n\n" + fence + "openui-js\nroot = TextContent(\"nope\")\n" + fence + "\n"
	out := renderClean(t, src)
	if !strings.Contains(out, "fenced") || strings.Contains(out, "nope") {
		t.Errorf("fenced render:\n%s", out)
	}
	src2 := "// a comment\nroot = TextContent(\"x\") // trailing\n"
	if out := renderClean(t, src2); !strings.Contains(out, "x") {
		t.Errorf("comment render:\n%s", out)
	}
}

func TestEvalValidationErrors(t *testing.T) {
	lib := golang.TerminalLibrary()
	res := golang.Parse("root = TextContent()\n", lib)
	if !hasCode(res, "missing-required") {
		t.Errorf("missing-required not reported: %+v", res.Errors)
	}
	res = golang.Parse("root = TextContent(\"a\", \"b\", \"c\")\n", lib)
	if !hasCode(res, "excess-args") {
		t.Errorf("excess-args not reported: %+v", res.Errors)
	}
	res = golang.Parse("root = TextContent(@Bogus(1))\n", lib)
	if !hasCode(res, "unknown-function") {
		t.Errorf("unknown-function not reported: %+v", res.Errors)
	}
}

func TestEvalQueryCycle(t *testing.T) {
	src := "a = Query(\"ta\", {x: @Count(b.rows)}, {rows: [1]})\n" +
		"b = Query(\"tb\", {y: @Count(a.rows)}, {rows: [2]})\n" +
		"root = TextContent(\"ok\")\n"
	res := golang.Parse(src, golang.TerminalLibrary())
	if !hasCode(res, "query-cycle") {
		t.Errorf("query-cycle not reported: %+v", res.Errors)
	}
}

func TestEvalDuplicateAndUndeclared(t *testing.T) {
	src := "x = TextContent(\"first\")\nx = TextContent(\"second\")\nroot = x\n"
	res := parseClean(t, src)
	if res.Statements != 3 {
		t.Errorf("statements = %d, want 3 (repeat counted)", res.Statements)
	}
	if out := golang.NewRenderer(72, false).Render(res); !strings.Contains(out, "second") || strings.Contains(out, "first") {
		t.Errorf("duplicate render:\n%s", out)
	}
	src2 := "root = TextContent($missing)\n"
	res2 := golang.Parse(src2, golang.TerminalLibrary())
	if !hasCode(res2, "null-required") {
		t.Errorf("null-required not reported: %+v", res2.Errors)
	}
	if _, ok := res2.StateMap()["$missing"]; !ok {
		t.Errorf("undeclared $missing should be declared null in state: %v", res2.StateMap())
	}
}

func TestEvalStringEscapes(t *testing.T) {
	src := "root = TextContent(\"a\\\"b\\\\c\\nd\")\n"
	out := renderClean(t, src)
	if !strings.Contains(out, "a\"b\\c") || !strings.Contains(out, "\nd") {
		t.Errorf("escape render:\n%s", out)
	}
}

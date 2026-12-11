package golang_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestWithTrace(t *testing.T) {
	lib := golang.TerminalLibrary()
	var buf bytes.Buffer
	p := golang.NewParser(lib, golang.WithTrace(&buf))
	p.Feed("x = TextContent(123)\n")
	p.Feed("root = Stack([x, Missing(\"a\")])\n")
	p.Finish()
	out := buf.String()
	for _, want := range []string{"[trace] feed", "[trace] finish", "error code=", "hint="} {
		if !strings.Contains(out, want) {
			t.Errorf("trace missing %q:\n%s", want, out)
		}
	}
	// Without WithTrace, nothing is written anywhere and behavior is
	// unchanged (covered by the whole suite).
}

func TestErrorHintsGuidance(t *testing.T) {
	lib := golang.TerminalLibrary()
	cases := []struct {
		src     string
		code    string
		hintSub string
	}{
		{"x = TextContent(\"y\")\n", "no-root", "root statement"},
		{"root = TextContent(\"a\", \"b\", \"c\")\n", "excess-args", "extra positional"},
		{"root = TextContent(@Nope(\"a\"))\n", "unknown-function", "WithFunctions"},
	}
	for _, tc := range cases {
		res := golang.Parse(tc.src, lib)
		found := false
		for _, e := range res.Errors {
			if e.Code == tc.code {
				found = true
				if !strings.Contains(e.Hint, tc.hintSub) {
					t.Errorf("%s hint = %q, want substring %q", tc.code, e.Hint, tc.hintSub)
				}
			}
		}
		if !found {
			t.Errorf("src %q: no %s error in %+v", tc.src, tc.code, res.Errors)
		}
	}
	// Enum type-mismatch under the upstream fixture library.
	{
		data, err := os.ReadFile("testdata/conformance/1.0/library.json")
		if err != nil {
			t.Fatal(err)
		}
		flib, err := golang.LoadLibrary(data)
		if err != nil {
			t.Fatal(err)
		}
		res := golang.Parse("root = Stack([t])\nt = Tag(\"x\", \"purple\")\n", flib)
		found := false
		for _, e := range res.Errors {
			if e.Code == "type-mismatch" {
				found = true
				if !strings.Contains(e.Hint, "value type") {
					t.Errorf("type-mismatch hint = %q, want value-type guidance", e.Hint)
				}
			}
		}
		if !found {
			t.Fatalf("fixture Tag errors = %+v, want type-mismatch", res.Errors)
		}
	}
	// Runtime tool failure hint points at registration.
	p := golang.NewParser(lib, golang.WithTools(map[string]golang.ToolFunc{
		"t1": func(name string, args *golang.Object) any { panic("boom") },
	}))
	res := p.Feed("data = Query(\"t1\", {}, {rows: []})\nroot = TextContent(@Count(data.rows))\n")
	found := false
	for _, e := range res.Errors {
		if e.Code == "runtime-error" {
			found = true
			if !strings.Contains(e.Hint, "WithTools") {
				t.Errorf("runtime hint = %q, want WithTools guidance", e.Hint)
			}
		}
	}
	if !found {
		t.Fatalf("no runtime-error in %+v", res.Errors)
	}
}

package golang

import (
	"os"
	"strings"
	"testing"
)

// The defined error codes of errors.go (language.md, section 8.3), in
// declaration order. The literals are pinned here because docs and tests
// depend on the code strings: renumbering or renaming a code is a breaking
// change, not a refactor.
var errorHintDefinedCodes = []struct {
	code string
	name string
}{
	{errUnknownComponent, "unknown-component"},
	{errTypeMismatch, "type-mismatch"},
	{errMissingRequired, "missing-required"},
	{errNullRequired, "null-required"},
	{errExcessArgs, "excess-args"},
	{errUnknownFunction, "unknown-function"},
	{errInlineReserved, "inline-reserved"},
	{errQueryCycle, "query-cycle"},
	{errNoRoot, "no-root"},
	{errRuntime, "runtime-error"},
}

// TestErrorHintForCodeCoversEveryDefinedCode guards the invariant that
// every defined code has a default actionable hint in hintForCode, and
// that no defined code string has drifted.
func TestErrorHintForCodeCoversEveryDefinedCode(t *testing.T) {
	if len(errorHintDefinedCodes) != 10 {
		t.Fatalf("defined codes = %d, want 10 (update this audit when a code is added)", len(errorHintDefinedCodes))
	}
	for _, dc := range errorHintDefinedCodes {
		if dc.code != dc.name {
			t.Errorf("code drifted: constant = %q, pinned literal = %q", dc.code, dc.name)
		}
		if hint := hintForCode(issue{code: dc.code, component: "Widget"}); hint == "" {
			t.Errorf("code %s: hintForCode returned no hint", dc.code)
		}
	}
}

// TestErrorBuildEveryCodeHasHint builds one issue per code (including the
// no-params and no-catalog variants) and asserts the rendered error — its
// message plus its hint - carries an actionable hint substring telling
// the author what to fix.
func TestErrorBuildEveryCodeHasHint(t *testing.T) {
	params := []Prop{{Name: "label", Required: true}, {Name: "value", Required: true}}
	cases := []struct {
		name    string
		issue   issue
		hintSub string
		msgSub  string
	}{
		{"type-mismatch", issue{code: errTypeMismatch, component: "TextContent", path: "/text", expected: "string", actual: "number"}, "value type", "expects string"},
		{"missing-required with signature", issue{code: errMissingRequired, component: "Metric", path: "/label", params: params}, "Signature: Metric(label*, value*)", "missing required field"},
		{"missing-required without params", issue{code: errMissingRequired, component: "Widget", path: "/data"}, "Provide a non-null value", "missing required field"},
		{"null-required with signature", issue{code: errNullRequired, component: "Metric", path: "/label", params: params}, "Signature: Metric(label*, value*)", "cannot be null"},
		{"null-required without params", issue{code: errNullRequired, component: "Widget", path: "/data"}, "Provide a non-null value", "cannot be null"},
		{"unknown-component with catalog", issue{code: errUnknownComponent, component: "Bogus", available: []string{"Stack", "TextContent"}}, "Available components: Stack, TextContent", "not found in catalog"},
		{"unknown-component without catalog", issue{code: errUnknownComponent, component: "Bogus"}, "Check the component name", "not found in catalog"},
		{"excess-args", issue{code: errExcessArgs, component: "TextContent", declared: 1, got: 3}, "extra positional", "takes 1 arg(s), got 3"},
		{"unknown-function", issue{code: errUnknownFunction, component: "Nope"}, "WithFunctions", "Unknown function"},
		{"inline-reserved", issue{code: errInlineReserved, component: "Query"}, "top-level statement", "must be declared as a top-level statement"},
		{"query-cycle", issue{code: errQueryCycle, component: "Query", cycle: []string{"a", "b"}}, "Break the cycle", "read each other's results"},
		{"no-root missing", issue{code: errNoRoot, component: "Stack", reason: "missing"}, "root statement", "No root statement"},
		{"no-root not-component", issue{code: errNoRoot, component: "Stack", reason: "not-component"}, "root statement", "root does not evaluate to a component"},
		{"no-root fallback", issue{code: errNoRoot, component: "Stack", reason: "fallback"}, "root statement", "Rendering the first statement"},
		{"runtime-error tool", issue{code: errRuntime, component: "t1"}, "WithTools", "failed at run time"},
		{"runtime-error unnamed", issue{code: errRuntime}, "WithTools", "failed at run time"},
	}
	ev := &evaluator{}
	for _, tc := range cases {
		err := ev.build(tc.issue)
		if err.Code != tc.issue.code {
			t.Errorf("%s: code = %q, want %q (codes must stay stable)", tc.name, err.Code, tc.issue.code)
		}
		if err.Message == "" {
			t.Errorf("%s: message is empty, want a rendered message", tc.name)
		}
		if tc.msgSub != "" && !strings.Contains(err.Message, tc.msgSub) {
			t.Errorf("%s: message = %q, want substring %q", tc.name, err.Message, tc.msgSub)
		}
		if !strings.Contains(err.Hint, tc.hintSub) {
			t.Errorf("%s: hint = %q, want substring %q", tc.name, err.Hint, tc.hintSub)
		}
		rendered := err.Message + " | hint: " + err.Hint
		if !strings.Contains(rendered, tc.hintSub) {
			t.Errorf("%s: rendered error %q does not contain hint substring %q", tc.name, rendered, tc.hintSub)
		}
	}
}

// TestErrorThrownHasHint covers the host-function panic path: thrown
// builds a runtime-error directly, bypassing build(), so it must attach
// the runtime hint itself.
func TestErrorThrownHasHint(t *testing.T) {
	ev := &evaluator{current: "root"}
	ev.thrown("Upper", "boom")
	if len(ev.errs) != 1 {
		t.Fatalf("thrown recorded %d errors, want 1", len(ev.errs))
	}
	werr := ev.errs[0]
	if werr.Code != errRuntime {
		t.Fatalf("code = %q, want %q", werr.Code, errRuntime)
	}
	if !strings.Contains(werr.Message, "@Upper threw: boom") {
		t.Errorf("message = %q, want the thrown detail", werr.Message)
	}
	if !strings.Contains(werr.Hint, "WithTools") {
		t.Errorf("hint = %q, want registration guidance (WithTools)", werr.Hint)
	}
}

// findHintError returns the first error with the given code, or nil.
func findHintError(errs []Error, code string) *Error {
	for i := range errs {
		if errs[i].Code == code {
			return &errs[i]
		}
	}
	return nil
}

// TestErrorRenderedHintsPublicTriggers drives each code through the
// public Parse API and asserts the rendered result (fields and JSON)
// contains the code's hint substring and a non-empty message.
func TestErrorRenderedHintsPublicTriggers(t *testing.T) {
	lib := TerminalLibrary()
	cases := []struct {
		code    string
		src     string
		hintSub string
	}{
		{"unknown-component", "root = Stack([Bogus()])\n", "Available components:"},

		{"missing-required", "root = TextContent()\n", "Signature:"},
		{"null-required", "root = TextContent($missing)\n", "Signature:"},
		{"excess-args", "root = TextContent(\"a\", \"b\", \"c\")\n", "extra positional"},
		{"unknown-function", "root = TextContent(@Bogus(1))\n", "WithFunctions"},
		{"inline-reserved", "root = TextContent(Query(\"t1\", {}, {}))\n", "top-level statement"},
		{"query-cycle", "a = Query(\"ta\", {x: @Count(b.rows)}, {rows: [1]})\n" +
			"b = Query(\"tb\", {y: @Count(a.rows)}, {rows: [2]})\n" +
			"root = TextContent(\"ok\")\n", "Break the cycle"},
		{"no-root", "x = TextContent(\"y\")\n", "root statement"},
	}
	for _, tc := range cases {
		res := Parse(tc.src, lib)
		herr := findHintError(res.Errors, tc.code)
		if herr == nil {
			t.Errorf("%s: no %s error in %+v (src %q)", tc.code, tc.code, res.Errors, tc.src)
			continue
		}
		if herr.Message == "" {
			t.Errorf("%s: rendered message is empty", tc.code)
		}
		if !strings.Contains(herr.Hint, tc.hintSub) {
			t.Errorf("%s: hint = %q, want substring %q", tc.code, herr.Hint, tc.hintSub)
		}
		raw, jerr := res.JSON()
		if jerr != nil {
			t.Fatalf("%s: JSON(): %v", tc.code, jerr)
		}
		if !strings.Contains(string(raw), tc.hintSub) {
			t.Errorf("%s: JSON rendering %s does not contain hint substring %q", tc.code, raw, tc.hintSub)
		}
	}

	// Type-mismatch needs a schema that rejects the value: TextContent
	// coerces numbers, so use the fixture library's Tag enum instead
	// (the same recipe as TestErrorHintsGuidance in debug_test.go).
	data, rerr := os.ReadFile("testdata/conformance/1.0/library.json")
	if rerr != nil {
		t.Fatal(rerr)
	}
	flib, lerr := LoadLibrary(data)
	if lerr != nil {
		t.Fatal(lerr)
	}
	res := Parse("root = Stack([t])\nt = Tag(\"x\", \"purple\")\n", flib)
	herr := findHintError(res.Errors, "type-mismatch")
	if herr == nil {
		t.Fatalf("type-mismatch: no type-mismatch error in %+v", res.Errors)
	}
	if herr.Message == "" {
		t.Errorf("type-mismatch: rendered message is empty")
	}
	if !strings.Contains(herr.Hint, "value type") {
		t.Errorf("type-mismatch: hint = %q, want substring %q", herr.Hint, "value type")
	}
	if raw, jerr := res.JSON(); jerr != nil || !strings.Contains(string(raw), "value type") {
		t.Errorf("type-mismatch: JSON rendering does not contain hint substring (err=%v): %s", jerr, raw)
	}

	// Runtime tool failure: a panicking tool reports errRuntime through
	// build(), which must render both a message and the hint.
	p := NewParser(lib, WithTools(map[string]ToolFunc{
		"t1": func(name string, args *Object) any { panic("boom") },
	}))
	res = p.Feed("data = Query(\"t1\", {}, {rows: []})\nroot = TextContent(@Count(data.rows))\n")
	herr = findHintError(res.Errors, "runtime-error")
	if herr == nil {
		t.Fatalf("runtime tool failure: no runtime-error in %+v", res.Errors)
	}
	if !strings.Contains(herr.Message, "failed at run time") {
		t.Errorf("runtime-error message = %q, want a rendered failure message", herr.Message)
	}
	if !strings.Contains(herr.Hint, "WithTools") {
		t.Errorf("runtime-error hint = %q, want WithTools guidance", herr.Hint)
	}

	// Runtime host-function panic: thrown() must render a hint too.
	res = Parse("root = Text(@Upper(\"a\"))\n", flib, WithFunctions(map[string]Function{
		"Upper": func(args *Object) any { panic("boom") },
	}))
	herr = findHintError(res.Errors, "runtime-error")
	if herr == nil {
		t.Fatalf("runtime function panic: no runtime-error in %+v", res.Errors)
	}
	if !strings.Contains(herr.Message, "threw") {
		t.Errorf("runtime-error message = %q, want the thrown detail", herr.Message)
	}
	if !strings.Contains(herr.Hint, "WithTools") {
		t.Errorf("runtime-error hint = %q, want WithTools guidance", herr.Hint)
	}
}

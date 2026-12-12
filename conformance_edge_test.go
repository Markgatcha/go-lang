package golang_test

import (
	"os"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// Extra conformance-style cases (level-1 flavour) exercised only
// through the public API: LoadLibrary, Parse, Parser, Session and
// Renderer. Where a case pins behaviour the vendored 1.0 fixtures
// also pin (unknown-component, excess-args, ...), the expected error
// codes match testdata/conformance/1.0/errors. A case that pins
// CORRECT behaviour the implementation currently violates is marked
// "BUG:" inline and reported in the handoff instead of being weakened.

func ceConformanceLibrary(t *testing.T) *golang.Library {
	t.Helper()
	data, err := os.ReadFile("testdata/conformance/1.0/library.json")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := golang.LoadLibrary(data)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func ceErrorWithCode(res *golang.Result, code string) *golang.Error {
	for i := range res.Errors {
		if res.Errors[i].Code == code {
			return &res.Errors[i]
		}
	}
	return nil
}

func ceParse(t *testing.T, src string, lib *golang.Library, opts ...golang.Option) (res *golang.Result) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Parse panicked on %q: %v", src, r)
			res = nil
		}
	}()
	res = golang.Parse(src, lib, opts...)
	if res == nil {
		t.Fatalf("Parse(%q) returned nil result", src)
	}
	return res
}

func ceFind(root *golang.Element, typ string) *golang.Element {
	if root == nil || root.Props == nil {
		return nil
	}
	if root.Type == typ {
		return root
	}
	for _, k := range root.Props.Keys() {
		for _, c := range root.Elements(k) {
			if found := ceFind(c, typ); found != nil {
				return found
			}
		}
	}
	return nil
}

func TestConformanceEdgeUnknownComponentAndFunction(t *testing.T) {
	lib := ceConformanceLibrary(t)
	cases := []struct {
		name  string
		src   string
		check func(t *testing.T, res *golang.Result)
	}{
		{
			name: "unknown component child is dropped",
			src:  "root = Stack([Text(\"a\"), chart])\nchart = BogusPanel(1)\n",
			check: func(t *testing.T, res *golang.Result) {
				if res.Root == nil || res.Root.Type != "Stack" {
					t.Fatalf("root = %+v, want Stack", res.Root)
				}
				kids := res.Root.Elements("children")
				if len(kids) != 1 || kids[0].String("text") != "a" {
					t.Fatalf("children = %d, want only the Text child", len(kids))
				}
				err := ceErrorWithCode(res, "unknown-component")
				if err == nil {
					t.Fatalf("errors = %+v, want unknown-component", res.Errors)
				}
				if err.Component != "BogusPanel" || err.Statement != "chart" {
					t.Errorf("unknown-component error = %+v, want component BogusPanel statement chart", *err)
				}
				if len(res.Unresolved) != 0 {
					t.Errorf("unresolved = %v, want none", res.Unresolved)
				}
			},
		},
		{
			name: "unknown function evaluates to null",
			src:  "root = Stack([t])\nt = Text(@Nope(1) == null ? \"was null\" : \"not null\")\n",
			check: func(t *testing.T, res *golang.Result) {
				el := ceFind(res.Root, "Text")
				if el == nil || el.String("text") != "was null" {
					t.Fatalf("Text = %+v, want \"was null\"", el)
				}
				err := ceErrorWithCode(res, "unknown-function")
				if err == nil {
					t.Fatalf("errors = %+v, want unknown-function", res.Errors)
				}
				if err.Statement != "t" {
					t.Errorf("unknown-function statement = %q, want t", err.Statement)
				}
			},
		},
		{
			name: "unknown root component renders nothing",
			src:  "root = BogusPanel(1)\n",
			check: func(t *testing.T, res *golang.Result) {
				if res.Root != nil {
					t.Fatalf("root = %+v, want nil for an unknown root component", res.Root)
				}
				if err := ceErrorWithCode(res, "unknown-component"); err == nil {
					t.Fatalf("errors = %+v, want unknown-component", res.Errors)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, ceParse(t, tc.src, lib))
		})
	}
}

func TestConformanceEdgeMalformedSpecsSurfaceErrors(t *testing.T) {
	lib := ceConformanceLibrary(t)
	cases := []struct {
		name           string
		src            string
		wantCode       string
		wantIncomplete bool
		wantRootNil    bool
		check          func(t *testing.T, res *golang.Result)
	}{
		{
			name:     "missing required prop drops the component",
			src:      "root = Stack([Text(\"a\"), chart])\nchart = Metric(\"Profit\")\n",
			wantCode: "missing-required",
			check: func(t *testing.T, res *golang.Result) {
				if n := len(res.Root.Elements("children")); n != 1 {
					t.Fatalf("children = %d, want 1 (Metric dropped)", n)
				}
				err := ceErrorWithCode(res, "missing-required")
				if err.Component != "Metric" || err.Path != "/value" || err.Statement != "chart" {
					t.Errorf("missing-required error = %+v, want Metric at /value in chart", *err)
				}
			},
		},
		{
			name:     "null required prop drops the component",
			src:      "root = Stack([Text(\"a\"), chart])\nchart = Metric(\"Profit\", null)\n",
			wantCode: "null-required",
			check: func(t *testing.T, res *golang.Result) {
				if n := len(res.Root.Elements("children")); n != 1 {
					t.Fatalf("children = %d, want 1 (Metric dropped)", n)
				}
			},
		},
		{
			name:     "excess args are dropped, declared props kept",
			src:      "root = Stack([t])\nt = Text(\"a\", \"body\", \"extra\")\n",
			wantCode: "excess-args",
			check: func(t *testing.T, res *golang.Result) {
				el := ceFind(res.Root, "Text")
				if el == nil || el.String("text") != "a" || el.String("variant") != "body" {
					t.Fatalf("Text = %+v, want text a variant body", el)
				}
			},
		},
		{
			name:     "enum type mismatch drops the bad prop only",
			src:      "root = Stack([t])\nt = Tag(\"x\", \"purple\")\n",
			wantCode: "type-mismatch",
			check: func(t *testing.T, res *golang.Result) {
				el := ceFind(res.Root, "Tag")
				if el == nil || el.String("text") != "x" {
					t.Fatalf("Tag = %+v, want Tag kept with text x", el)
				}
			},
		},
		{
			name:        "unresolved root is no-root with the name listed",
			src:         "root = main\nother = Stack([Text(\"x\")])\n",
			wantCode:    "no-root",
			wantRootNil: true,
			check: func(t *testing.T, res *golang.Result) {
				foundMain, foundOther := false, false
				for _, u := range res.Unresolved {
					foundMain = foundMain || u == "main"
				}
				for _, o := range res.Orphans {
					foundOther = foundOther || o == "other"
				}
				if !foundMain {
					t.Errorf("unresolved = %v, want main listed", res.Unresolved)
				}
				if !foundOther {
					t.Errorf("orphans = %v, want other listed", res.Orphans)
				}
			},
		},
		{
			name:        "garbage only renders nothing",
			src:         "this is not a statement !!!\n",
			wantRootNil: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := ceParse(t, tc.src, lib)
			if tc.wantCode != "" && ceErrorWithCode(res, tc.wantCode) == nil {
				t.Errorf("errors = %+v, want a %q error", res.Errors, tc.wantCode)
			}
			if res.Incomplete != tc.wantIncomplete {
				t.Errorf("incomplete = %v, want %v", res.Incomplete, tc.wantIncomplete)
			}
			if tc.wantRootNil && res.Root != nil {
				t.Errorf("root = %+v, want nil", res.Root)
			}
			if tc.check != nil {
				tc.check(t, res)
			}
		})
	}

	t.Run("unterminated string streams as incomplete, no panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panicked on unterminated string: %v", r)
			}
		}()
		p := golang.NewParser(lib)
		res := p.Feed("root = Text(\"abc")
		if res == nil || !res.Incomplete {
			t.Fatalf("feed result = %+v, want incomplete", res)
		}
		if fin := p.Finish(); fin == nil {
			t.Fatal("Finish returned nil")
		}
	})

	t.Run("malformed library JSON is an error, not a panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("LoadLibrary panicked on malformed JSON: %v", r)
			}
		}()
		if _, err := golang.LoadLibrary([]byte("{not json")); err == nil {
			t.Error("LoadLibrary({not json) succeeded, want error")
		}
	})
}

func TestConformanceEdgeStateOverlay(t *testing.T) {
	lib := golang.TerminalLibrary()
	p := golang.NewParser(lib)
	src := "$days = \"7\"\n$label = \"week\"\n" +
		"title = TextContent(\"Showing \" + $days + \" days (\" + $label + \")\")\n" +
		"root = title\n"
	text := func(res *golang.Result) string {
		if res == nil || res.Root == nil {
			return "<nil>"
		}
		return res.Root.String("text")
	}
	res := p.Feed(src)
	if got := text(res); got != "Showing 7 days (week)" {
		t.Fatalf("initial text = %q", got)
	}

	res = p.SetState("days", "30")
	if got := text(res); got != "Showing 30 days (week)" {
		t.Fatalf("after SetState(days) text = %q, want label preserved", got)
	}
	if got := res.StateMap()["$days"]; got != "30" {
		t.Errorf("StateMap[$days] = %v, want 30 (overlay wins over default)", got)
	}
	if got := res.StateMap()["$label"]; got != "week" {
		t.Errorf("StateMap[$label] = %v, want week", got)
	}

	res = p.SetState("$label", "month")
	if got := text(res); got != "Showing 30 days (month)" {
		t.Fatalf("after SetState($label) text = %q", got)
	}

	res = p.SetState("undeclared", "x")
	if got := text(res); got != "Showing 30 days (month)" {
		t.Fatalf("after SetState(undeclared) text = %q, want unchanged", got)
	}
	if len(res.Errors) != 0 {
		t.Errorf("after SetState(undeclared) errors = %+v, want none", res.Errors)
	}

	_ = p.Finish()
	res = p.SetState("days", "99")
	if got := text(res); got != "Showing 30 days (month)" {
		t.Fatalf("SetState after Finish = %q, want no-op", got)
	}
}

func TestConformanceEdgeQueryToolResultViaSession(t *testing.T) {
	lib := golang.TerminalLibrary()
	src := "$term = \"\"\n" +
		"data = Query(\"search_docs\", {q: $term}, {title: \"default-title\"})\n" +
		"box = Input(\"box\", \"Search\", \"text\", null, $term)\n" +
		"root = Stack([box, TextContent(data.title)])\n"
	titleOf := func(s *golang.Session) string {
		if s.Result() == nil {
			return "<nil result>"
		}
		el := ceFind(s.Result().Root, "TextContent")
		if el == nil {
			return "<missing>"
		}
		return el.String("text")
	}

	t.Run("BUG: declared defaults render while the tool result is pending", func(t *testing.T) {
		// BUG (w08-conformance handoff): a recording-only tool with
		// nothing queued returns nil, and the query evaluator treats
		// that nil as the tool's result instead of falling back to the
		// declared defaults. data.title is then null, the required
		// TextContent text prop fails null-required, and the title
		// disappears until the first ProvideToolResult rerun. Correct
		// behaviour: a pending query renders its defaults, matching
		// Parse with no tools registered.
		s := golang.NewSession(lib, src, map[string]golang.ToolFunc{"search_docs": nil})
		if got := titleOf(s); got != "default-title" {
			t.Fatalf("before tool result title = %q, want default-title (errors %+v)", got, s.Result().Errors)
		}
	})

	s := golang.NewSession(lib, src, map[string]golang.ToolFunc{"search_docs": nil})
	s.ProvideToolResult("search_docs", map[string]any{"title": "tool-title"})
	res := s.Type("box", "alpha")
	if res == nil {
		t.Fatal("Type returned nil result")
	}
	if got := titleOf(s); got != "tool-title" {
		t.Fatalf("after tool result title = %q, want tool-title", got)
	}
	if got := s.State()["$term"]; got != "alpha" {
		t.Errorf("state $term = %v, want alpha", got)
	}

	sawAlphaCall := false
	for _, c := range s.ToolCalls() {
		if c.Tool != "search_docs" {
			continue
		}
		if q, ok := c.Args.Get("q"); ok && q == "alpha" {
			sawAlphaCall = true
		}
	}
	if !sawAlphaCall {
		t.Errorf("tool calls = %+v, want a search_docs call with q=alpha", s.ToolCalls())
	}

	out := golang.NewRenderer(72, false).Render(s.Result())
	if !strings.Contains(out, "tool-title") {
		t.Errorf("rendered session missing tool-title:\n%s", out)
	}
}

func TestConformanceEdgeDatePickerAndEditableTableSmoke(t *testing.T) {
	lib := golang.TerminalLibrary()
	cases := []struct {
		name     string
		src      string
		wantRoot string
		want     []string
		notWant  []string
	}{
		{
			name:     "datepicker valid date",
			src:      "root = DatePicker(\"dob\", \"single\", null, \"2026-12-11\")\n",
			wantRoot: "DatePicker",
			want:     []string{"December 2026", "[11]"},
		},
		{
			name:     "datepicker invalid value falls back",
			src:      "root = DatePicker(\"dob\", null, null, \"not-a-date\")\n",
			wantRoot: "DatePicker",
			want:     []string{"[ YYYY-MM-DD ]"},
			notWant:  []string{"December"},
		},
		{
			name:     "editable table rows",
			src:      "root = EditableTable(\"people\", [{header: \"Name\", key: \"name\", type: \"text\", width: 12}, {header: \"Age\", key: \"age\", type: \"number\"}], [{id: \"r1\", values: [\"Ada\", 36]}, {id: \"r2\", values: [\"Grace\", 85]}])\n",
			wantRoot: "EditableTable",
			want:     []string{"Name", "Age", "[ Ada ]", "[ 36 ]", "[ Grace ]"},
		},
		{
			name:     "editable table empty data",
			src:      "root = EditableTable(\"people\", [{header: \"Name\", key: \"name\", type: \"text\"}], [])\n",
			wantRoot: "EditableTable",
			want:     []string{"(empty table)"},
			notWant:  []string{"Ada"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := ceParse(t, tc.src, lib)
			if len(res.Errors) > 0 {
				t.Errorf("errors: %+v", res.Errors)
			}
			if res.Root == nil || res.Root.Type != tc.wantRoot {
				t.Fatalf("root = %+v, want %s", res.Root, tc.wantRoot)
			}
			out := golang.NewRenderer(72, false).Render(res)
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("render missing %q:\n%s", w, out)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(out, w) {
					t.Errorf("render should not contain %q:\n%s", w, out)
				}
			}
		})
	}

	t.Run("datepicker bound to state follows SetState", func(t *testing.T) {
		p := golang.NewParser(lib)
		res := p.Feed("$dob = \"2026-12-11\"\nroot = DatePicker(\"dob\", null, null, $dob)\n")
		res = p.SetState("dob", "2027-01-05")
		out := golang.NewRenderer(72, false).Render(res)
		for _, w := range []string{"January 2027", "[5]"} {
			if !strings.Contains(out, w) {
				t.Errorf("render missing %q:\n%s", w, out)
			}
		}
	})
}

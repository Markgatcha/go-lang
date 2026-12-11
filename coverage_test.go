package golang_test

import (
	"os"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func renderContains(t *testing.T, src string, lib *golang.Library, want string) {
	t.Helper()
	res := golang.Parse(src, lib)
	out := golang.NewRenderer(100, false).Render(res)
	if !strings.Contains(out, want) {
		t.Errorf("src %q render missing %q:\n%s (errors %+v)", src, want, out, res.Errors)
	}
}

func TestCoverageFencesCommentsParserSurface(t *testing.T) {
	lib := golang.TerminalLibrary()
	fence := strings.Repeat(string(rune(96)), 3)
	msg := golang.ParseMessage("before\n" + fence + "oui\nroot = TextContent(\"fenced\")\n" + fence + "\nafter\n")
	if !strings.Contains(msg.Program, "fenced") {
		t.Fatalf("fenced program = %q, want fenced content", msg.Program)
	}
	if s := msg.String(); !strings.Contains(s, "fenced") {
		t.Errorf("Message.String() = %q, want it to contain the program", s)
	}
	renderContains(t, "// leading comment\nroot = TextContent(\"x\") // trailing\n# hash comment\n", lib, "x")
	p := golang.NewParser(lib)
	p.FeedBytes([]byte("$abc = 1\nroot = TextContent($ab"))
	if !strings.Contains(p.Text(), "$abc") {
		t.Errorf("Parser.Text() = %q, want received text", p.Text())
	}
	p.Feed("c)\n")
	res := p.Close()
	if got := strings.TrimSpace(golang.NewRenderer(72, false).Render(res)); got != "1" {
		t.Errorf("Close render = %q, want 1", got)
	}
	if p.Result() != res {
		t.Error("Result() after Close should return the final result")
	}
}

func TestCoverageRendererSurfaces(t *testing.T) {
	lib := golang.TerminalLibrary()
	res := golang.Parse("root = Stack([Tag(\"new\"), ListBlock([ListItem(\"one\"), ListItem(\"two\")]), Divider(), Steps([ListItem(\"s1\")])])\n", lib)
	r := golang.NewRenderer(72, false)
	if s := r.RenderString(res.Root); !strings.Contains(s, "new") {
		t.Errorf("RenderString missing tag text:\n%s", s)
	}
	var b strings.Builder
	if err := r.RenderTo(&b, res); err != nil {
		t.Fatalf("RenderTo: %v", err)
	}
	if !strings.Contains(b.String(), "one") {
		t.Errorf("RenderTo missing list item:\n%s", b.String())
	}
	limited := golang.NewRenderer(72, false, golang.WithMaxLines(2)).Render(res)
	if n := len(strings.Split(limited, "\n")); n != 3 {
		t.Errorf("WithMaxLines(2) lines = %d, want 3 (2 + overflow note):\n%s", n, limited)
	}
	if got := golang.CountFocusables(res.Root); got != 0 {
		t.Errorf("CountFocusables = %d, want 0 (no focusable widgets)", got)
	}
	renderContains(t, "w = TextContent(\"hi\")\nroot = TextContent(w)\n", lib, "hi")
	renderContains(t, "root = TextContent(@ToAssistant(\"x\"))\n", lib, "[action]")
	planHTML := golang.RenderHTML(golang.Parse("root = TextContent(@ToAssistant(\"x\"))\n", lib))
	if !strings.Contains(planHTML, "ToAssistant") {
		t.Errorf("plan HTML missing step name:\n%s", planHTML)
	}
	ext := lib.Extend(&golang.Library{
		Root:       "Stack",
		Components: []*golang.Component{golang.DefineComponent("Widget", []golang.Prop{{Name: "title", Required: true}})},
		Functions:  map[string]*golang.Signature{},
		Actions:    map[string]*golang.Signature{},
	})
	wres := golang.Parse("root = Widget(\"custom\")\n", ext)
	if out := golang.NewRenderer(72, false).Render(wres); !strings.Contains(out, "Widget") {
		t.Errorf("generic render missing Widget:\n%s", out)
	}
	if html := golang.RenderHTML(wres); !strings.Contains(html, "Widget") {
		t.Errorf("generic HTML missing Widget:\n%s", html)
	}
}

func TestCoverageHTMLSurfaces(t *testing.T) {
	lib := golang.TerminalLibrary()
	src := "$s = \"bound\"\nroot = Stack([ListBlock([ListItem(\"one\")]), LineChart([\"a\", \"b\"], [Series(\"s\", [1, 3])]), TextContent($s)])\n"
	html := golang.RenderHTML(golang.Parse(src, lib))
	for _, want := range []string{"<ul>", "<li>one</li>", "<svg", "bound"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q:\n%s", want, html)
		}
	}
	ext := lib.Extend(&golang.Library{
		Root:       "Stack",
		Components: []*golang.Component{golang.DefineComponent("Widget", []golang.Prop{{Name: "data"}})},
		Functions:  map[string]*golang.Signature{},
		Actions:    map[string]*golang.Signature{},
	})
	html = golang.RenderHTML(golang.Parse("root = Widget({k: \"v\"})\n", ext))
	if !strings.Contains(html, "Widget") {
		t.Errorf("object HTML missing Widget:\n%s", html)
	}
}

func TestCoverageCoerceEqualityAndStrings(t *testing.T) {
	lib := golang.TerminalLibrary()
	cases := map[string]string{
		"root = TextContent(true == 1 ? \"eq\" : \"ne\")\n":        "eq",
		"root = TextContent(false == 0 ? \"eq\" : \"ne\")\n":       "eq",
		"root = TextContent(1 == \"1\" ? \"eq\" : \"ne\")\n":       "eq",
		"root = TextContent(\"1\" == true ? \"eq\" : \"ne\")\n":    "eq",
		"root = TextContent({a: 1} == {a: 1} ? \"eq\" : \"ne\")\n": "ne",
		"root = TextContent({a: 1} == {a: 2} ? \"eq\" : \"ne\")\n": "ne",
		"root = TextContent([1, 2] == [1, 2] ? \"eq\" : \"ne\")\n": "ne",
		"root = TextContent(\"abc\"[1])\n":                         "b",
	}
	for src, want := range cases {
		renderContains(t, src, lib, want)
	}
}

func TestCoverageLibraryAPIWithFunctions(t *testing.T) {
	lib := golang.TerminalLibrary()
	custom := &golang.Library{
		Root:       "Stack",
		Components: []*golang.Component{},
		Functions: map[string]*golang.Signature{
			"Shout": golang.DefineFunction("Shout", []golang.Prop{{Name: "text", Required: true}}, nil),
		},
		Actions: map[string]*golang.Signature{
			"Ping": golang.DefineAction("Ping", []golang.Prop{{Name: "text", Required: true}}, nil),
		},
	}
	ext := lib.Extend(custom)
	if got := golang.DefineAction("Ping", []golang.Prop{{Name: "text", Required: true}}, nil).Signature; !strings.Contains(got, "Ping(text*") {
		t.Errorf("DefineAction signature = %q", got)
	}
	prompt := ext.Prompt()
	if !strings.Contains(prompt, "Shout") || !strings.Contains(prompt, "Ping") {
		t.Errorf("Prompt missing custom signatures: %.400s", prompt)
	}
	spec, err := ext.ToSpec()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(spec), "Shout") {
		t.Errorf("ToSpec missing Shout: %.200s", spec)
	}
	schema, err := ext.ToJSONSchema()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), "Shout") {
		t.Errorf("ToJSONSchema missing Shout: %.200s", schema)
	}
	dup := golang.TerminalLibrary()
	dup.Groups = append(dup.Groups, golang.ComponentGroup{
		Name:       "Dup",
		Components: []string{"Stack", "Stack"},
		Notes:      []string{"note", "note"},
	})
	_ = dup.Prompt()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("MustLoadLibrary(invalid) should panic")
			}
		}()
		_ = golang.MustLoadLibrary([]byte("{not json"))
	}()
	o := golang.NewObject()
	o.Set("a", float64(1))
	o.Delete("a")
	if _, ok := o.Get("a"); ok {
		t.Error("Delete did not remove key a")
	}
	res := golang.Parse("root = Modal(\"T\", true, [TextContent(\"x\")])\n", lib)
	if res.Root == nil {
		t.Fatal("modal root nil")
	}
	_ = res.Root.Bool("open")
}

func TestCoverageSessionExtras(t *testing.T) {
	lib := golang.TerminalLibrary()
	src := "t = Mutation(\"mk\", {})\nc = Button(\"C\", Action([@Run(t)]))\nroot = Stack([c])\n"
	s := golang.NewSession(lib, src, map[string]golang.ToolFunc{"mk": nil})
	if s.Result() == nil {
		t.Fatal("Session.Result() nil")
	}
	s.ProvideToolResult("mk", map[string]any{"id": float64(9)})
	s.Click("c")
	v, ok := s.MutationResult("t")
	if !ok {
		t.Fatal("MutationResult missing after @Run")
	}
	if _, isObj := v.(*golang.Object); !isObj {
		t.Errorf("mutation result type %T, want *Object", v)
	}
	qsrc := "data = Query(\"t1\", {}, {rows: []})\nc = Button(\"C\", @Run(data))\nroot = Stack([c])\n"
	s2 := golang.NewSession(lib, qsrc, map[string]golang.ToolFunc{"t1": nil})
	if calls := len(s2.ToolCalls()); calls != 0 {
		t.Fatalf("initial calls = %d, want 0 (data not referenced by root)", calls)
	}
	s2.Click("c")
	if calls := s2.ToolCalls(); len(calls) != 1 || calls[0].Tool != "t1" {
		t.Fatalf("after @Run(query) calls = %+v, want one t1", calls)
	}
}

func TestCoverageCustomFunctionPaths(t *testing.T) {
	data, err := os.ReadFile("testdata/conformance/1.0/library.json")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := golang.LoadLibrary(data)
	if err != nil {
		t.Fatal(err)
	}
	upper := func(args *golang.Object) any {
		v, _ := args.Get("text")
		s, _ := v.(string)
		return strings.ToUpper(s)
	}
	opts := []golang.Option{golang.WithFunctions(map[string]golang.Function{"Upper": upper})}
	res := golang.Parse("$x = @Upper(\"a\")\nroot = Text($x)\n", lib, opts...)
	_ = res
	res2 := golang.Parse("root = Text(@Upper(42))\n", lib, opts...)
	found := false
	for _, e := range res2.Errors {
		if e.Code == "type-mismatch" {
			found = true
		}
	}
	if !found {
		t.Errorf("custom fn arg errors = %+v, want type-mismatch (parse-time validation)", res2.Errors)
	}
	opts[0] = golang.WithFunctions(map[string]golang.Function{"Upper": func(args *golang.Object) any { panic("boom") }})
	res3 := golang.Parse("root = Text(@Upper(\"a\"))\n", lib, opts...)
	found = false
	for _, e := range res3.Errors {
		if e.Code == "runtime-error" {
			found = true
		}
	}
	if !found {
		t.Errorf("panicking fn errors = %+v, want runtime-error", res3.Errors)
	}
}

func TestCoverageRound2(t *testing.T) {
	lib := golang.TerminalLibrary()
	renderContains(t, "root = TextContent(\"abcd\".length)\n", lib, "4")
	ext2 := lib.Extend(&golang.Library{Root: "Stack", Components: []*golang.Component{golang.DefineComponent("Widget", []golang.Prop{{Name: "data"}})}, Functions: map[string]*golang.Signature{}, Actions: map[string]*golang.Signature{}})
	renderContains(t, "root = Widget(@ToAssistant(\"x\"))\n", ext2, "[action: ToAssistant]")
	// Extend merging same-named groups dedupes components and notes.
	a := golang.TerminalLibrary()
	a.Groups = append(a.Groups, golang.ComponentGroup{Name: "G", Components: []string{"Stack", "Card"}, Notes: []string{"n1"}})
	b := &golang.Library{
		Root:       "Stack",
		Components: []*golang.Component{},
		Functions:  map[string]*golang.Signature{},
		Actions:    map[string]*golang.Signature{},
		Groups: []golang.ComponentGroup{
			{Name: "G", Components: []string{"Card", "Tag"}, Notes: []string{"n1", "n2"}},
		},
	}
	merged := a.Extend(b)
	found := false
	for _, g := range merged.Groups {
		if g.Name != "G" {
			continue
		}
		found = true
		joined := strings.Join(g.Components, ",")
		if joined != "Stack,Card,Tag" {
			t.Errorf("merged group components = %q, want deduped Stack,Card,Tag", joined)
		}
		if strings.Join(g.Notes, ",") != "n1,n2" {
			t.Errorf("merged group notes = %v, want [n1 n2]", g.Notes)
		}
	}
	if !found {
		t.Fatal("merged group G not found")
	}
}

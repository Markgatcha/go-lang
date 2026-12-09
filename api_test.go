package golang

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestInitialStateOverridesDeclaration(t *testing.T) {
	src := "$days = \"7\"\ntitle = TextContent(\"Showing \" + $days + \" days\")\nroot = title\n"
	p := NewParser(WithInitialState(map[string]string{"days": "30"}))
	p.Feed(src)
	p.Finish()
	if got := p.Root().Arg(0).Text(); got != "Showing 30 days" {
		t.Fatalf("initial state title = %q, want hydration over default", got)
	}
	p.SetVariable("days", "90")
	if got := p.Root().Arg(0).Text(); got != "Showing 90 days" {
		t.Fatalf("after SetVariable = %q", got)
	}
}

func TestToolProviderQueryAndFallback(t *testing.T) {
	src := "data = Query(\"get_rows\", {}, {rows: []})\nroot = TextContent(data.rows[0].name)\n"
	p := NewParser(WithTool("get_rows", func(name string, args *Value) *Value {
		row := &Value{Kind: KindObject, Obj: map[string]*Value{}, ObjKeys: []string{"name"}}
		row.Obj["name"] = strVal("from-tool")
		rows := &Value{Kind: KindArray, Arr: []*Value{row}}
		out := &Value{Kind: KindObject, Obj: map[string]*Value{}, ObjKeys: []string{"rows"}}
		out.Obj["rows"] = rows
		return out
	}))
	p.Feed(src)
	p.Finish()
	if got := p.Root().Arg(0).Text(); got != "from-tool" {
		t.Fatalf("tool query result = %q, want from-tool", got)
	}
	p2 := parseAll(t, src)
	if got := p2.Root().Arg(0).Text(); got != "" {
		t.Fatalf("fallback query result = %q, want empty", got)
	}
}

func TestResultStreamingSnapshot(t *testing.T) {
	p := NewParser()
	p.Feed("root = Stack([title])\n")
	if !p.Streaming() {
		t.Fatal("parser should be streaming before Finish")
	}
	res := p.Result()
	if res.Root == nil || res.Root.Str != "Stack" || !res.Streaming || res.Statements != 1 {
		t.Fatalf("result = %+v", res)
	}
	p.Finish()
	if p.Result().Streaming {
		t.Fatal("parser should not be streaming after Finish")
	}
}

func TestActionsCollected(t *testing.T) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := parseAll(t, string(src))
	events := Actions(p.Root())
	found := false
	for _, ev := range events {
		if ev.Name == "@ToAssistant" && ev.Label == "Sign me up" {
			found = true
		}
	}
	if !found {
		t.Fatalf("actions = %+v", events)
	}
}

func TestMergeStatementsByName(t *testing.T) {
	original := "root = Stack([header, tbl])\nheader = CardHeader(\"Tickets\")\ntbl = Table([Col(\"Name\", [\"a\"])])\n"
	patch := "root = Stack([header, chart, tbl])\nchart = PieChart([\"x\"], [1])\n"
	merged := MergeStatements(original, patch)
	p := parseAll(t, merged)
	root := p.Root()
	if len(arrItems(root.Arg(0))) != 3 {
		t.Fatalf("merged root children = %d, want 3 (tbl kept, chart added)", len(arrItems(root.Arg(0))))
	}
	if _, ok := p.Assignments()["chart"]; !ok {
		t.Fatal("merged program missing chart statement")
	}
	if _, ok := p.Assignments()["tbl"]; !ok {
		t.Fatal("merged program lost kept tbl statement")
	}
}

func TestParseMessageProtocol(t *testing.T) {
	text := "]]>openui:content?library=support%401.2.0\n" +
		"root = Card([title, saveBtn])\n" +
		"title = TextContent(\"Order 42\")\n" +
		"saveBtn = Button(\"Save\", @ToAssistant(\"Save order\", {orderId: 42}))\n" +
		"]]>openui:context {\"formState\":{\"note\":\"rush\"}}\n" +
		"]]>openui:end\n"
	msg := ParseMessage(text)
	if !msg.Finished || msg.FormState["note"] != "rush" {
		t.Fatalf("message = %+v", msg)
	}
	if !strings.Contains(msg.Program, "root = Card") {
		t.Fatalf("program = %q", msg.Program)
	}
	out := NewRenderer(48, false).RenderParser(NewParserFromMessage(text))
	if !strings.Contains(out, "Order 42") {
		t.Errorf("rendered message:\n%s", out)
	}
}

func TestValueStringRoundTrip(t *testing.T) {
	src, err := os.ReadFile("examples/repos.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := parseAll(t, string(src))
	var b strings.Builder
	for name, val := range p.Assignments() {
		b.WriteString(name + " = " + val.String() + "\n")
	}
	p2 := parseAll(t, b.String())
	if len(p2.Assignments()) != len(p.Assignments()) {
		t.Fatalf("round trip statements %d vs %d", len(p2.Assignments()), len(p.Assignments()))
	}
	out := NewRenderer(72, false).RenderParser(p2)
	if !strings.Contains(out, "go-lang") {
		t.Errorf("round-tripped render:\n%s", out)
	}
}

func TestUnicodeEscape(t *testing.T) {
	p := parseAll(t, "root = TextContent(\"caf\\u00e9\")\n")
	if got := p.Root().Arg(0).Text(); got != "café" {
		t.Fatalf("unicode escape = %q, want café", got)
	}
}

func TestOnChangeKeyedCommitsAndClose(t *testing.T) {
	var results []ParseResult
	p := NewParser(WithOnChange(func(r ParseResult) { results = append(results, r) }))
	p.Feed("$days = \"7\"\nroot = TextContent($days)\n")
	if len(results) == 0 {
		t.Fatal("expected change callback after completed statements")
	}
	before := len(results)
	p.Feed("partial = Stack([") // completes nothing: keyed commit must not fire
	if len(results) != before {
		t.Fatalf("callback fired for empty commit: %d -> %d", before, len(results))
	}
	p.SetVariable("days", "30")
	if len(results) != before+1 || results[len(results)-1].State["$days"] != "30" {
		t.Fatalf("state change callback = %+v", results)
	}
	p.Close()
	if !p.Closed() {
		t.Fatal("Closed() = false after Close")
	}
	if got := p.Feed("extra = TextContent(\"x\")\n"); len(got) != 0 {
		t.Fatalf("Feed after Close returned %v", got)
	}
	if len(results) != before+1 {
		t.Fatal("callback fired after Close")
	}
}

func TestAssignmentsIterator(t *testing.T) {
	p := parseAll(t, "root = Stack([a])\na = TextContent(\"A\")\n")
	var names []string
	for name := range p.All() {
		names = append(names, name)
		if len(names) == 1 {
			break
		}
	}
	if len(names) != 1 || names[0] != "root" {
		t.Fatalf("early-break iteration = %v", names)
	}
	count := 0
	for range p.All() {
		count++
	}
	if count != 2 {
		t.Fatalf("iterator count = %d, want 2", count)
	}
}

func TestParseOneShotAndPrompt(t *testing.T) {
	p := Parse("root = Stack([a])\na = TextContent(\"A\")\n")
	if p.Root() == nil || p.Root().Str != "Stack" || p.Streaming() {
		t.Fatalf("one-shot parse = %+v streaming=%v", p.Root(), p.Streaming())
	}
	got := SupportedComponents()
	if !slices.IsSorted(got) {
		t.Fatalf("SupportedComponents not sorted: %v", got)
	}
	for _, want := range []string{"Stack", "Metric", "LineChart", "Table"} {
		found := false
		for _, name := range got {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Errorf("SupportedComponents missing %q", want)
		}
	}
	prompt := SystemPrompt()
	for _, want := range []string{"root = Stack", "@Filter", "Metric"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
}

func TestFeedBytesAndRenderTo(t *testing.T) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	p.FeedBytes(src)
	p.Finish()
	if p.Root() == nil || p.Root().Str != "Stack" {
		t.Fatalf("FeedBytes root = %+v", p.Root())
	}
	r := NewRenderer(72, false)
	var buf bytes.Buffer
	if err := r.RenderTo(&buf, p.Root()); err != nil {
		t.Fatal(err)
	}
	if buf.String() != r.RenderString(p.Root()) {
		t.Fatal("RenderTo output differs from RenderString")
	}
	limited := NewRenderer(72, false, WithMaxLines(3))
	out := limited.RenderString(p.Root())
	if n := len(strings.Split(out, "\n")); n != 4 {
		t.Fatalf("MaxLines render lines = %d, want 4 (3 + summary):\n%s", n, out)
	}
	if !strings.Contains(out, "more lines") {
		t.Errorf("missing truncation summary:\n%s", out)
	}
}

func TestComponentGroupsMatchSupported(t *testing.T) {
	supported := map[string]bool{}
	for _, name := range SupportedComponents() {
		supported[name] = true
	}
	grouped := map[string]bool{}
	for _, g := range componentGroups {
		for _, name := range g.Components {
			if grouped[name] {
				t.Errorf("component %q in two groups", name)
			}
			grouped[name] = true
		}
	}
	if len(grouped) != len(supported) {
		t.Fatalf("groups cover %d components, SupportedComponents lists %d", len(grouped), len(supported))
	}
	for name := range supported {
		if !grouped[name] {
			t.Errorf("supported component %q missing from groups", name)
		}
	}
	if prompt := SystemPrompt(); !strings.Contains(prompt, "- Forms:") || !strings.Contains(prompt, "Select") {
		t.Errorf("grouped prompt missing Forms section:\n%s", prompt)
	}
}

func TestFeedReader(t *testing.T) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	if err := p.FeedReader(strings.NewReader(string(src))); err != nil {
		t.Fatal(err)
	}
	if p.Root() == nil || p.Root().Str != "Stack" || p.Streaming() {
		t.Fatalf("FeedReader root=%+v streaming=%v", p.Root(), p.Streaming())
	}
}

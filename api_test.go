package golang_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestStreamFirstFencedFrame(t *testing.T) {
	frame := "```openui\nroot = TextContent(\"Dashboard\")\n```\n" +
		"```openui-js\nroot = TextContent(\"Other language\")\n```\n"
	p := golang.NewParser(golang.TerminalLibrary())
	for _, result := range []*golang.Result{p.Feed(frame), p.Finish(), p.Set(frame, true)} {
		if result.Root.String("text") != "Dashboard" || result.Statements != 1 {
			t.Fatalf("unexpected fenced result: %+v", result)
		}
	}
}

func TestObjectIndexKeepsOrder(t *testing.T) {
	obj := golang.NewObject()
	keys := strings.Fields("a b c d e f g h i j k l")
	for i, key := range keys {
		obj.Set(key, i)
	}
	obj.Delete("b")
	obj.Set("h", 99)
	obj.Set("b", nil)
	if !slices.Equal(obj.Keys(), strings.Fields("a c d e f g h i j k l b")) {
		t.Fatalf("key order changed: %v", obj.Keys())
	}
	for key, value := range obj.All() {
		got, ok := obj.Get(key)
		if !ok || got != value {
			t.Fatalf("Get(%q) = %v, %t, want %v", key, got, ok, value)
		}
	}
}

func TestStreamSplitStateName(t *testing.T) {
	p := golang.NewParser(golang.TerminalLibrary())
	r := p.Feed("title = \"Next train\"\nroot = TextContent($depart")
	if _, ok := r.StateMap()["$depart"]; ok {
		t.Fatal("declared an unfinished state name")
	}
	p.Feed("ure_1)")
	state := p.Finish().StateMap()
	if _, ok := state["$departure_1"]; !ok || len(state) != 1 {
		t.Fatalf("unexpected state after split name: %+v", state)
	}
}

func TestParseExamplesClean(t *testing.T) {
	lib := golang.TerminalLibrary()
	for _, name := range []string{"signup", "dashboard", "repos", "capacity", "transit", "incident", "lander", "nightline"} {
		data, err := os.ReadFile("examples/" + name + ".lang")
		if err != nil {
			t.Fatal(err)
		}
		res := golang.Parse(string(data), lib)
		if len(res.Errors) > 0 {
			t.Errorf("%s errors: %+v", name, res.Errors)
		}
		if res.Root == nil {
			t.Errorf("%s: nil root", name)
		}
		if len(res.Unresolved) > 0 {
			t.Errorf("%s unresolved: %v", name, res.Unresolved)
		}
	}
}

func TestReposSortedByStars(t *testing.T) {
	data, err := os.ReadFile("examples/repos.lang")
	if err != nil {
		t.Fatal(err)
	}
	res := golang.Parse(string(data), golang.TerminalLibrary())
	if len(res.Queries) != 1 || res.Queries[0].Tool != "get_repos" {
		t.Fatalf("queries = %+v, want one get_repos", res.Queries)
	}
	var table *golang.Element
	var find func(e *golang.Element)
	find = func(e *golang.Element) {
		if e == nil {
			return
		}
		if e.Type == "Table" {
			table = e
			return
		}
		for _, k := range e.Props.Keys() {
			for _, c := range e.Elements(k) {
				find(c)
			}
		}
	}
	find(res.Root)
	if table == nil {
		t.Fatal("no Table element (ternary should pick it over empty state)")
	}
	cols := table.Elements("columns")
	if len(cols) == 0 {
		t.Fatal("table has no columns")
	}
	names, _ := cols[0].Get("data").([]any)
	if len(names) == 0 || names[0] != "go-lang" {
		t.Fatalf("first sorted row = %v, want go-lang", names)
	}
}

func TestSetStateReactivity(t *testing.T) {
	src := "$days = \"7\"\ntitle = TextContent(\"Showing \" + $days + \" days\")\nroot = title\n"
	p := golang.NewParser(golang.TerminalLibrary())
	res := p.Feed(src)
	if got := res.Root.String("text"); got != "Showing 7 days" {
		t.Fatalf("before SetState text = %q", got)
	}
	res = p.SetState("days", "30")
	if got := res.Root.String("text"); got != "Showing 30 days" {
		t.Fatalf("after SetState text = %q, want re-evaluated", got)
	}
}

func TestMergeStatementsByName(t *testing.T) {
	original := "root = Stack([header, tbl])\nheader = CardHeader(\"Tickets\")\ntbl = Table([Col(\"Name\", [\"a\"])])\n"
	patch := "root = Stack([header, chart, tbl])\nchart = BarChart([\"x\"], [[1]])\n"
	merged := golang.MergeStatements(original, patch)
	res := golang.Parse(merged, golang.TerminalLibrary())
	if len(res.Errors) > 0 {
		t.Fatalf("merged errors: %+v (merged:\n%s)", res.Errors, merged)
	}
	kids := res.Root.Elements("children")
	if len(kids) != 3 {
		t.Fatalf("merged root children = %d, want 3 (tbl kept, chart added)", len(kids))
	}
	if !strings.Contains(merged, "BarChart") || !strings.Contains(merged, "Table") {
		t.Errorf("merged text:\n%s", merged)
	}
}

func TestParseMessageProtocol(t *testing.T) {
	text := "]]>openui:content?library=support%401.2.0\n" +
		"root = Card([title, saveBtn])\n" +
		"title = TextContent(\"Order 42\")\n" +
		"saveBtn = Button(\"Save\", @ToAssistant(\"Save order\", {orderId: 42}))\n" +
		"]]>openui:context {\"formState\":{\"note\":\"rush\"}}\n" +
		"]]>openui:end\n"
	msg := golang.ParseMessage(text)
	if !msg.Finished || msg.FormState["note"] != "rush" {
		t.Fatalf("message = %+v", msg)
	}
	p := golang.NewParserFromMessage(text, golang.TerminalLibrary())
	out := golang.NewRenderer(48, false).Render(p.Finish())
	if !strings.Contains(out, "Order 42") {
		t.Errorf("rendered message:\n%s", out)
	}
}

func TestSupportedAndPrompt(t *testing.T) {
	got := golang.SupportedComponents()
	if !slices.IsSorted(got) {
		t.Fatalf("SupportedComponents not sorted: %v", got)
	}
	for _, want := range []string{"Stack", "Select", "Metric", "LineChart", "Table"} {
		if !slices.Contains(got, want) {
			t.Errorf("SupportedComponents missing %q", want)
		}
	}
	prompt := golang.SystemPrompt()
	for _, want := range []string{"root = Stack", "@Filter", "- Forms:", "TextArea("} {
		if !strings.Contains(prompt, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
}

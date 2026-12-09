package golang

import (
	"os"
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

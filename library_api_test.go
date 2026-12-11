package golang_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestToSpecRoundTrip(t *testing.T) {
	lib := golang.TerminalLibrary()
	spec, err := lib.ToSpec()
	if err != nil {
		t.Fatal(err)
	}
	lib2, err := golang.LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary(ToSpec): %v", err)
	}
	if !slices.Equal(lib.Names(), lib2.Names()) {
		t.Fatalf("names differ:\n%v\n%v", lib.Names(), lib2.Names())
	}
	input := lib2.Component("Input")
	if input == nil {
		t.Fatal("Input missing after round trip")
	}
	if p := input.Prop("value"); p == nil || !p.Bindable {
		t.Errorf("Input.value bindable lost: %+v", p)
	}
	if p := input.Prop("name"); p == nil || !p.Required {
		t.Errorf("Input.name required lost: %+v", p)
	}
	stack := lib2.Component("Stack")
	if stack == nil || len(stack.Props) == 0 || stack.Props[0].Name != "children" {
		t.Errorf("Stack props order lost: %+v", stack)
	}
}

func TestToJSONSchemaAndExtend(t *testing.T) {
	lib := golang.TerminalLibrary()
	schema, err := lib.ToJSONSchema()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), "\"$defs\"") || !strings.Contains(string(schema), "\"Stack\"") {
		t.Errorf("schema missing defs: %.200s", schema)
	}
	over := &golang.Library{
		Root: "Stack",
		Components: []*golang.Component{
			golang.DefineComponent("TextContent", []golang.Prop{
				{Name: "text", Required: true},
				{Name: "size"},
				{Name: "extra"},
			}),
		},
		Functions: map[string]*golang.Signature{},
		Actions:   map[string]*golang.Signature{},
	}
	ext := lib.Extend(over)
	if ext.Component("TextContent").Prop("extra") == nil {
		t.Error("extended library missing override prop")
	}
	if ext.Component("Stack") == nil {
		t.Error("extended library lost base Stack")
	}
	if lib.Component("TextContent").Prop("extra") != nil {
		t.Error("base library mutated by Extend")
	}
	res := golang.Parse("root = TextContent(\"hi\", \"large\", \"x\")\n", ext)
	if len(res.Errors) > 0 {
		t.Errorf("extended parse errors: %+v", res.Errors)
	}
}

func TestDefineHelpersAndPrompt(t *testing.T) {
	fn := golang.DefineFunction("Shout", []golang.Prop{{Name: "text", Required: true}}, nil)
	if !strings.Contains(fn.Signature, "Shout(text*)") {
		t.Errorf("signature = %q", fn.Signature)
	}
	prompt := golang.TerminalLibrary().Prompt()
	for _, want := range []string{"root = Stack", "- Forms:", "TextContent(text*"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	gen := golang.GenerateSystemPrompt(golang.TerminalLibrary(), golang.PromptOptions{
		ToolCalls:  true,
		Bindings:   true,
		EditMode:   true,
		InlineMode: true,
		Tools:      []golang.ToolSpec{{Name: "get_rows", Description: "rows", InputSchema: json.RawMessage("{\"type\":\"object\"}")}},
		Examples:   []string{"root = Stack([])"},
		Rules:      []string{"Be brief."},
	})
	for _, want := range []string{"get_rows", "Bindings:", "Edits:", "Inline mode:", "Example:", "Be brief."} {
		if !strings.Contains(gen, want) {
			t.Errorf("generated prompt missing %q", want)
		}
	}
}

func TestQueryToolsCacheAndFallback(t *testing.T) {
	lib := golang.TerminalLibrary()
	calls := 0
	tool := golang.ToolFunc(func(name string, args *golang.Object) any {
		calls++
		row := golang.NewObject()
		row.Set("n", "tool-row")
		out := golang.NewObject()
		out.Set("rows", []any{row, row})
		return out
	})
	src := "data = Query(\"get_rows\", {status: \"open\"}, {rows: []})\nroot = TextContent(@Count(data.rows))\n"
	p := golang.NewParser(lib, golang.WithTools(map[string]golang.ToolFunc{"get_rows": tool}))
	res := p.Feed(src)
	if got := golang.NewRenderer(72, false).Render(res); strings.TrimSpace(got) != "2" {
		t.Fatalf("tool result render = %q, want 2", got)
	}
	res = p.Feed("") // re-evaluate: cache must serve the tool result
	if calls != 1 {
		t.Fatalf("tool calls = %d, want 1 (cached)", calls)
	}
	_ = res
	// No tool registered: declared fallback rows (empty) -> count 0.
	res2 := golang.Parse(src, lib)
	if got := golang.NewRenderer(72, false).Render(res2); strings.TrimSpace(got) != "0" {
		t.Fatalf("fallback render = %q, want 0", got)
	}
	// Panicking tool: runtime error reported, fallback used.
	p3 := golang.NewParser(lib, golang.WithTools(map[string]golang.ToolFunc{
		"get_rows": func(name string, args *golang.Object) any { panic("boom") },
	}))
	res3 := p3.Feed("data = Query(\"get_rows\", {}, {rows: [1]})\nroot = TextContent(@Count(data.rows))\n")
	found := false
	for _, e := range res3.Errors {
		if e.Code == "runtime-error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("panic tool errors = %+v, want runtime-error", res3.Errors)
	}
	if got := golang.NewRenderer(72, false).Render(res3); strings.TrimSpace(got) != "1" {
		t.Fatalf("panic fallback render = %q, want 1", got)
	}
}

func TestOnChangeKeyedAndSetResult(t *testing.T) {
	lib := golang.TerminalLibrary()
	var roots []string
	p := golang.NewParser(lib)
	p.SetOnChange(func(r *golang.Result) {
		if r.Root != nil {
			roots = append(roots, r.Root.Type)
		}
	})
	p.Feed("root = Stack([t])\n")
	if len(roots) != 1 {
		t.Fatalf("after root chunk callbacks = %v, want 1", roots)
	}
	p.Feed("") // nothing new: keyed commit must not fire
	if len(roots) != 1 {
		t.Fatalf("empty chunk fired callback: %v", roots)
	}
	p.Feed("t = TextContent(\"x\")\n")
	if len(roots) != 2 {
		t.Fatalf("after t chunk callbacks = %v, want 2", roots)
	}
	res := p.Set("root = TextContent(\"b\")\n", true)
	if got := golang.NewRenderer(72, false).Render(res); strings.TrimSpace(got) != "b" {
		t.Fatalf("Set render = %q, want b", got)
	}
	if p.Result() != res {
		t.Error("Result() after Finish should return the final result")
	}
}

func TestBuildMessageRoundTripAndResultJSON(t *testing.T) {
	text := golang.BuildMessage("root = TextContent(\"hi\")\n", map[string]string{"note": "rush"}, true)
	msg := golang.ParseMessage(text)
	if !msg.Finished || msg.FormState["note"] != "rush" || !strings.Contains(msg.Program, "TextContent") {
		t.Fatalf("round trip msg = %+v", msg)
	}
	data, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	res := golang.Parse(string(data), golang.TerminalLibrary())
	jb, err := res.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jb, &decoded); err != nil {
		t.Fatal(err)
	}
	root, _ := decoded["root"].(map[string]any)
	if root["type"] != "Stack" {
		t.Errorf("JSON root type = %v", root["type"])
	}
	if decoded["statements"] != float64(11) {
		t.Errorf("JSON statements = %v, want 11", decoded["statements"])
	}
}

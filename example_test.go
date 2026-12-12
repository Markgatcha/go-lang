package golang_test

import (
	"encoding/json"
	"fmt"
	"strings"

	golang "github.com/Markgatcha/go-lang"
)

// ExampleParse shows the batch path: parse a complete program and
// render the resulting tree to the terminal.
func ExampleParse() {
	lib := golang.TerminalLibrary()
	result := golang.Parse("root = TextContent(\"hello\")\n", lib)
	fmt.Println(golang.NewRenderer(40, false).Render(result))
	// Output: hello
}

// ExampleParser_Feed shows the streaming path an LLM host uses:
// feed chunks as they arrive and render each snapshot.
func ExampleParser_Feed() {
	lib := golang.TerminalLibrary()
	p := golang.NewParser(lib)
	for _, chunk := range []string{"root = Stack([t])\n", "t = TextContent(\"hi\")\n"} {
		result := p.Feed(chunk)
		root := "-"
		if result.Root != nil {
			root = result.Root.Type
		}
		fmt.Printf("stmts=%d root=%s\n", result.Statements, root)
	}
	// Output:
	// stmts=1 root=Stack
	// stmts=2 root=Stack
}

// ExampleSession shows the interaction runtime: typing into a
// bound input and clicking a button produce state and events.
func ExampleSession() {
	lib := golang.TerminalLibrary()
	src := "$q = \"\"\nroot = Stack([inp, go])\ninp = Input(\"q\", \"Search\", \"text\", null, $q)\ngo = Button(\"Go\", @ToAssistant(\"sent\"))\n"
	s := golang.NewSession(lib, src, nil)
	s.Type("inp", "golang")
	s.Click("go")
	fmt.Println(s.State()["$q"], s.Events()[0].Message)
	// Output: golang sent
}

// ExampleLibrary_Prompt shows generating the system prompt that
// teaches a model this library's components.
func ExampleLibrary_Prompt() {
	prompt := golang.TerminalLibrary().Prompt()
	fmt.Println(len(prompt) > 0)
	// Output: true
}

// ExampleLibrary_ToSpec shows exporting a hand-built library as a
// deterministic JSON spec.
func ExampleLibrary_ToSpec() {
	lib := &golang.Library{
		ID:   "demo",
		Root: "Stack",
		Components: []*golang.Component{
			golang.DefineComponent("Stack", []golang.Prop{{Name: "children"}}),
			golang.DefineComponent("TextContent", []golang.Prop{{Name: "text", Required: true}}),
		},
	}
	spec, err := lib.ToSpec()
	fmt.Println(err)
	fmt.Println(string(spec))
	// Output:
	// <nil>
	// {"id":"demo","root":"Stack","schema":{"properties":{"Stack":{},"TextContent":{}},"$defs":{"Stack":{"type":"object","properties":{"children":{}}},"TextContent":{"type":"object","properties":{"text":{}},"required":["text"]}}},"components":{"Stack":{"signature":"Stack(children)"},"TextContent":{"signature":"TextContent(text*)"}}}
}

// ExampleGenerateSystemPrompt shows adding host tools and rules to
// the generated prompt for a library.
func ExampleGenerateSystemPrompt() {
	lib := &golang.Library{
		Root: "Stack",
		Components: []*golang.Component{
			golang.DefineComponent("Stack", []golang.Prop{{Name: "children"}}),
		},
	}
	prompt := golang.GenerateSystemPrompt(lib, golang.PromptOptions{
		Tools: []golang.ToolSpec{{
			Name:        "get_rows",
			Description: "list rows",
			InputSchema: json.RawMessage(`{"type":"object"}`),
		}},
		ToolCalls: true,
		Rules:     []string{"no prose"},
	})
	for _, line := range strings.Split(prompt, "\n") {
		if strings.HasPrefix(line, "Tools (call via") ||
			strings.HasPrefix(line, "- get_rows") ||
			strings.HasPrefix(line, "- no prose") {
			fmt.Println(line)
		}
	}
	// Output:
	// Tools (call via Query("name", args, fallback)):
	// - get_rows: list rows input={"type":"object"}
	// - no prose
}

// ExampleWithTools shows a Query answered by a deterministic stub
// tool (no network), and the declared Query fallback when no tool
// is registered.
func ExampleWithTools() {
	lib := golang.TerminalLibrary()
	tools := map[string]golang.ToolFunc{
		"get_rows": func(name string, args *golang.Object) any {
			rows := []any{}
			for _, rowName := range []string{"alpha", "beta"} {
				row := golang.NewObject()
				row.Set("name", rowName)
				rows = append(rows, row)
			}
			out := golang.NewObject()
			out.Set("rows", rows)
			return out
		},
	}
	src := "data = Query(\"get_rows\", {status: \"open\"}, {rows: []})\n" +
		"root = TextContent(@Count(data.rows))\n"
	withTool := golang.Parse(src, lib, golang.WithTools(tools))
	fmt.Println(strings.TrimSpace(golang.NewRenderer(40, false).Render(withTool)))
	withoutTool := golang.Parse(src, lib)
	fmt.Println(strings.TrimSpace(golang.NewRenderer(40, false).Render(withoutTool)))
	// Output:
	// 2
	// 0
}

// ExampleSession_Click shows a full interaction cycle: typing into a
// bound input, clicking a button that sets state, and clicking a
// button that emits an assistant event.
func ExampleSession_Click() {
	lib := golang.TerminalLibrary()
	src := "$q = \"\"\n$n = 0\n" +
		"root = Stack([inp, bump, go])\n" +
		"inp = Input(\"q\", \"Search\", \"text\", null, $q)\n" +
		"bump = Button(\"Bump\", Action([@Set($n, 5)]))\n" +
		"go = Button(\"Go\", @ToAssistant(\"done\"))\n"
	s := golang.NewSession(lib, src, nil)
	s.Type("inp", "golang")
	s.Click("bump")
	events := s.Click("go")
	fmt.Printf("q=%s n=%v events=%d %s\n", s.State()["$q"], s.State()["$n"], len(events), events[0].Message)
	// Output: q=golang n=5 events=1 done
}

// ExampleRenderHTML shows exporting a parsed program as a standalone
// HTML document.
func ExampleRenderHTML() {
	lib := golang.TerminalLibrary()
	result := golang.Parse("root = TextContent(\"hello\")\n", lib)
	doc := golang.RenderHTML(result)
	fmt.Println(strings.SplitN(doc, "\n", 2)[0])
	fmt.Println(strings.Contains(doc, `<p style="">hello</p>`))
	// Output:
	// <!doctype html>
	// true
}

// ExampleSignupExample parses an embedded example program declared
// in examples.go.
func ExampleSignupExample() {
	lib := golang.TerminalLibrary()
	result := golang.Parse(string(golang.SignupExample), lib)
	fmt.Printf("root=%s statements=%d errors=%d\n", result.Root.Type, result.Statements, len(result.Errors))
	// Output: root=Stack statements=11 errors=0
}

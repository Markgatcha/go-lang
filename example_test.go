package golang_test

import (
	"fmt"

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

package golang_test

import (
	"fmt"

	golang "github.com/Markgatcha/go-lang"
)

func ExampleNewParser() {
	p := golang.NewParser(golang.TerminalLibrary(), golang.WithState(map[string]any{"$days": "30"}))
	result := p.Feed("$days = \"7\"\ntitle = TextContent(\"Showing \" + $days + \" days\")\nroot = title\n")
	fmt.Println(golang.NewRenderer(40, false).Render(result))
	// Output: Showing 30 days
}

func ExampleMergeStatements() {
	merged := golang.MergeStatements(
		"root = Stack([a])\na = TextContent(\"A\")\n",
		"b = TextContent(\"B\")\nroot = Stack([a, b])\n",
	)
	fmt.Print(merged)
	// Output:
	// root = Stack([a, b])
	// a = TextContent("A")
	// b = TextContent("B")
}

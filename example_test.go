package golang_test

import (
	"fmt"

	golang "github.com/Markgatcha/go-lang"
)

func ExampleNewParser() {
	p := golang.NewParser(golang.WithInitialState(map[string]string{"days": "30"}))
	p.Feed("$days = \"7\"\ntitle = TextContent(\"Showing \" + $days + \" days\")\nroot = title\n")
	p.Finish()
	fmt.Println(golang.NewRenderer(40, false).RenderParser(p))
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

func ExampleParser_FeedBytes() {
	p := golang.NewParser()
	p.FeedBytes([]byte("root = TextContent(\"hi\")\n"))
	p.Finish()
	fmt.Println(golang.NewRenderer(40, false).RenderParser(p))
	// Output: hi
}

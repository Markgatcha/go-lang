package golang_test

import (
	"os"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func FuzzParseRender(f *testing.F) {
	for _, name := range []string{"examples/signup.lang", "examples/dashboard.lang", "examples/repos.lang"} {
		if data, err := os.ReadFile(name); err == nil {
			f.Add(string(data))
		}
	}
	f.Add("root = Stack([")
	f.Add("$x = \"a\"\nroot = TextContent($x)\n")
	lib := golang.TerminalLibrary()
	f.Fuzz(func(t *testing.T, src string) {
		p := golang.NewParser(lib)
		mid := len(src) / 2
		p.Feed(src[:mid])
		result := p.Feed(src[mid:])
		_ = golang.NewRenderer(72, false).Render(result)
		_ = golang.MergeStatements(src, src)
	})
}

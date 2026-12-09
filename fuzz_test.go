package golang

import (
	"os"
	"testing"
)

func FuzzParser(f *testing.F) {
	for _, name := range []string{"examples/signup.lang", "examples/dashboard.lang", "examples/repos.lang"} {
		if data, err := os.ReadFile(name); err == nil {
			f.Add(string(data))
		}
	}
	f.Add("root = Stack([")
	f.Add("$x = \"a\"\nroot = TextContent($x)\n")
	f.Fuzz(func(t *testing.T, src string) {
		p := NewParser()
		mid := len(src) / 2
		p.Feed(src[:mid])
		p.Feed(src[mid:])
		p.Finish()
		_ = p.Result()
		_ = NewRenderer(72, false).RenderParser(p)
		_ = MergeStatements(src, src)
	})
}

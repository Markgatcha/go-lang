package golang_test

import (
	"io"
	"os"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func readExample(b *testing.B, name string) []byte {
	b.Helper()
	data, err := os.ReadFile("examples/" + name + ".lang")
	if err != nil {
		b.Fatal(err)
	}
	return data
}

func BenchmarkFeedSignup(b *testing.B) {
	src := readExample(b, "signup")
	lib := golang.TerminalLibrary()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := golang.NewParser(lib)
		p.Feed(string(src))
		p.Finish()
	}
}

func BenchmarkFeedByteByByteSignup(b *testing.B) {
	src := readExample(b, "signup")
	lib := golang.TerminalLibrary()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := golang.NewParser(lib)
		for j := 0; j < len(src); j++ {
			p.Feed(string(src[j : j+1]))
		}
		p.Finish()
	}
}

func BenchmarkFeedBytesSignup(b *testing.B) {
	src := readExample(b, "signup")
	lib := golang.TerminalLibrary()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := golang.NewParser(lib)
		p.FeedBytes(src)
		p.Finish()
	}
}

func BenchmarkRenderSignup(b *testing.B) {
	src := readExample(b, "signup")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	r := golang.NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

func BenchmarkRenderDashboard(b *testing.B) {
	src := readExample(b, "dashboard")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	r := golang.NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

func BenchmarkRenderRepos(b *testing.B) {
	src := readExample(b, "repos")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	r := golang.NewRenderer(100, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

func BenchmarkRenderToDashboard(b *testing.B) {
	src := readExample(b, "dashboard")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	r := golang.NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.RenderTo(io.Discard, result)
	}
}

func BenchmarkMergeStatements(b *testing.B) {
	prev := readExample(b, "dashboard")
	patch := "root = Stack([header])\nheader = TextContent(\"Patched\")\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = golang.MergeStatements(string(prev), patch)
	}
}

func BenchmarkParseMessage(b *testing.B) {
	text := "]]>openui:content\nroot = Card([title])\ntitle = TextContent(\"Hi\")\n]]>openui:context {\"formState\":{\"note\":\"rush\"}}\n]]>openui:end\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = golang.ParseMessage(text)
	}
}

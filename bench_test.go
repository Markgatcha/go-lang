package golang

import (
	"io"
	"os"
	"testing"
)

func BenchmarkFeedSignup(b *testing.B) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := NewParser()
		p.Feed(string(src))
		p.Finish()
	}
}

func BenchmarkFeedDashboard(b *testing.B) {
	src, err := os.ReadFile("examples/dashboard.lang")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := NewParser()
		p.Feed(string(src))
		p.Finish()
	}
}

func BenchmarkRenderSignup(b *testing.B) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		b.Fatal(err)
	}
	p := NewParser()
	p.Feed(string(src))
	p.Finish()
	r := NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.RenderParser(p)
	}
}

func BenchmarkRenderDashboard(b *testing.B) {
	src, err := os.ReadFile("examples/dashboard.lang")
	if err != nil {
		b.Fatal(err)
	}
	p := NewParser()
	p.Feed(string(src))
	p.Finish()
	r := NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.RenderParser(p)
	}
}

func BenchmarkFeedByteByByteSignup(b *testing.B) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := NewParser()
		for j := 0; j < len(src); j++ {
			p.Feed(string(src[j]))
		}
		p.Finish()
	}
}

func BenchmarkRenderRepos(b *testing.B) {
	src, err := os.ReadFile("examples/repos.lang")
	if err != nil {
		b.Fatal(err)
	}
	p := NewParser()
	p.Feed(string(src))
	p.Finish()
	r := NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.RenderParser(p)
	}
}

func BenchmarkFeedBytesSignup(b *testing.B) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := NewParser()
		p.FeedBytes(src)
		p.Finish()
	}
}

func BenchmarkMergeStatements(b *testing.B) {
	prev, err := os.ReadFile("examples/dashboard.lang")
	if err != nil {
		b.Fatal(err)
	}
	patch := "root = Stack([header])\nheader = TextContent(\"Patched\")\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = MergeStatements(string(prev), patch)
	}
}

func BenchmarkParseMessage(b *testing.B) {
	text := "]]>openui:content\nroot = Card([title])\ntitle = TextContent(\"Hi\")\n]]>openui:context {\"formState\":{\"note\":\"rush\"}}\n]]>openui:end\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ParseMessage(text)
	}
}

func BenchmarkRenderToDashboard(b *testing.B) {
	src, err := os.ReadFile("examples/dashboard.lang")
	if err != nil {
		b.Fatal(err)
	}
	p := NewParser()
	p.Feed(string(src))
	p.Finish()
	r := NewRenderer(72, false)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.RenderTo(io.Discard, p.Root())
	}
}

package golang

import (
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

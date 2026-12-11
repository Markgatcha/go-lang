package golang_test

import (
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// Extra benchmarks for the streaming / interactive / wide-render paths
// that bench_test.go does not cover. Conventions match bench_test.go:
// readExample (defined there), TerminalLibrary created once before
// ResetTimer, a fresh Parser per iteration for Feed, and results
// discarded with `_ =`. b.ReportAllocs is enabled per benchmark so
// -benchmem and ReportAllocs agree. This file adds no engine code.

// BenchmarkExtraFeed64Dashboard feeds examples/dashboard.lang in
// LLM-sized 64-byte chunks. Chunks are pre-sliced before ResetTimer so
// the measurement isolates parser/evaluator work per Feed, not the
// []byte->string conversion a caller would already have paid when the
// chunk arrived off the wire.
func BenchmarkExtraFeed64Dashboard(b *testing.B) {
	src := readExample(b, "dashboard")
	const chunkSize = 64
	chunks := make([]string, 0, (len(src)+chunkSize-1)/chunkSize)
	for i := 0; i < len(src); i += chunkSize {
		end := i + chunkSize
		if end > len(src) {
			end = len(src)
		}
		chunks = append(chunks, string(src[i:end]))
	}
	lib := golang.TerminalLibrary()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := golang.NewParser(lib)
		for _, chunk := range chunks {
			p.Feed(chunk)
		}
		p.Finish()
	}
}

// BenchmarkExtraBatchParseDashboard is the batch counterpart of
// BenchmarkExtraFeed64Dashboard: one Parse of the whole dashboard.
func BenchmarkExtraBatchParseDashboard(b *testing.B) {
	src := string(readExample(b, "dashboard"))
	lib := golang.TerminalLibrary()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = golang.Parse(src, lib)
	}
}

// BenchmarkExtraRenderWidth40Dashboard renders the parsed dashboard at
// a narrow width (phone-like), where wrapping/truncation dominates.
func BenchmarkExtraRenderWidth40Dashboard(b *testing.B) {
	src := readExample(b, "dashboard")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	r := golang.NewRenderer(40, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

// BenchmarkExtraRenderWidth120Dashboard renders the parsed dashboard at
// a wide width (desktop-like), for comparison against width 40 and the
// width-72 BenchmarkRenderDashboard in bench_test.go.
func BenchmarkExtraRenderWidth120Dashboard(b *testing.B) {
	src := readExample(b, "dashboard")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	r := golang.NewRenderer(120, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

// BenchmarkExtraSessionCycle is one interactive round trip on a single
// reused session: Type into a $q-bound Input (SetState + re-evaluate),
// then Click a button whose @Set action sets $n (seeded evaluator +
// SetState + trailing Feed("")). Reusing the session keeps NewSession's
// initial parse out of the measurement; the @Set-only button appends no
// events, so the session does not grow across iterations.
func BenchmarkExtraSessionCycle(b *testing.B) {
	src := "$q = \"\"\n$n = 1\n" +
		"root = Stack([search, out, bump])\n" +
		"search = Input(\"search\", \"Search\", \"text\", null, $q)\n" +
		"out = TextContent($q)\n" +
		"bump = Button(\"Bump\", Action([@Set($n, 5)]))\n"
	s := golang.NewSession(golang.TerminalLibrary(), src, nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Type("search", "late")
		s.Click("bump")
	}
}

// BenchmarkExtraMergePatchDashboard merges an inline patch (one
// replaced header, one replaced metric, one deleted-by-null statement)
// into the full dashboard program.
func BenchmarkExtraMergePatchDashboard(b *testing.B) {
	prev := string(readExample(b, "dashboard"))
	patch := "header = TextContent(\"Patched dashboard\", \"large-heavy\")\n" +
		"mUsers = Metric(\"Active users\", 2048, \"+20%\")\n" +
		"rangeSlider = null\n"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = golang.MergeStatements(prev, patch)
	}
}

// BenchmarkExtraRenderHTMLDashboard renders the parsed dashboard to a
// standalone HTML document (the second, non-terminal surface).
func BenchmarkExtraRenderHTMLDashboard(b *testing.B) {
	src := readExample(b, "dashboard")
	result := golang.Parse(string(src), golang.TerminalLibrary())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = golang.RenderHTML(result)
	}
}

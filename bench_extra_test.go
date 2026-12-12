package golang_test

import (
	"strconv"
	"strings"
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

// BenchmarkExtraRenderLineChartBraille renders a two-series LineChart
// through the braille dot-grid path (lineChartLinesMode: per-series
// interpolation across dotCols, then brailleCell packing). The chart
// is parsed once before ResetTimer, so the loop measures only the
// grid/interpolation/packing work a terminal frame would pay.
func BenchmarkExtraRenderLineChartBraille(b *testing.B) {
	src := "root = Card([title, chart], \"neutral\", \"column\", 0)\n" +
		"title = TextContent(\"Daily signups\", \"large\")\n" +
		"chart = LineChart([\"Mon\", \"Tue\", \"Wed\", \"Thu\", \"Fri\", \"Sat\", \"Sun\"], [cur, prev], \"line\", \"Day\", \"Signups\", 12)\n" +
		"cur = Series(\"This week\", [42, 67, 38, 91, 74, 103, 88])\n" +
		"prev = Series(\"Last week\", [30, 44, 52, 47, 61, 55, 70])\n"
	result := golang.Parse(src, golang.TerminalLibrary())
	r := golang.NewRenderer(72, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

// BenchmarkExtraRenderMarkdown2 renders a realistic Markdown document
// (headings, wrapped paragraph with bold/italic/code/link inline
// markup, nested and ordered lists, blockquote, rule, fenced code and
// a pipe table) through MarkDownRenderer, whose dispatch delegates to
// the markdownLines2 tokenizer/wrapper. The document is parsed once
// before ResetTimer; strconv.Quote mirrors markdown2_test.go so the
// embedded markup reaches the parser byte-for-byte.
func BenchmarkExtraRenderMarkdown2(b *testing.B) {
	md := strings.Join([]string{
		"# Weekly report",
		"",
		"Signups grew **24%** week over week with *strong* `pro` conversion and more in the [full report](https://example.com/report).",
		"",
		"- Mobile signups",
		"  - New onboarding funnel",
		"- Enterprise trials",
		"",
		"1. Ship the dashboard export",
		"2. Announce the launch",
		"",
		"> Signups are up across every plan.",
		"",
		"---",
		"",
		"~~~go",
		"func main() { **not bold** }",
		"~~~",
		"",
		"| Plan | Users | MRR |",
		"| :--- | ---: | ---: |",
		"| Starter | 128 | $499 |",
		"| Pro | 342 | $3,934 |",
		"| Team | 87 | $1,218 |",
	}, "\n")
	src := "root = MarkDownRenderer(" + strconv.Quote(md) + ")\n"
	result := golang.Parse(src, golang.TerminalLibrary())
	r := golang.NewRenderer(72, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = r.Render(result)
	}
}

// BenchmarkExtraRenderHTMLDashboardSpec exports an inline dashboard
// spec (header, KPI metrics, plan table, two-series LineChart and
// action buttons, modeled on examples/dashboard.lang) to a standalone
// HTML document. Unlike BenchmarkExtraRenderHTMLDashboard it needs no
// fixture file and exercises the HTML line-chart surface as well as
// the table/metric/button surfaces. Parsing stays outside the timer.
func BenchmarkExtraRenderHTMLDashboardSpec(b *testing.B) {
	src := "root = Stack([header, kpis, main, actions], \"column\", 1)\n" +
		"header = TextContent(\"Launch week dashboard\", \"large-heavy\")\n" +
		"kpis = Stack([mUsers, mRevenue], \"row\", 2)\n" +
		"mUsers = Metric(\"Active users\", 1284, \"+12%\")\n" +
		"mRevenue = Metric(\"Revenue\", \"$34,210\", \"+8%\")\n" +
		"main = Card([tableTitle, table, chartTitle, chart], \"info\", \"column\", 1)\n" +
		"tableTitle = TextContent(\"Top plans\", \"large\")\n" +
		"table = Table([colPlan, colUser, colMrr])\n" +
		"colPlan = Col(\"Plan\", [\"Starter\", \"Pro\", \"Team\"], \"text\")\n" +
		"colUser = Col(\"Users\", [128, 342, 87], \"number\")\n" +
		"colMrr = Col(\"MRR\", [\"$499\", \"$3,934\", \"$1,218\"], \"text\")\n" +
		"chartTitle = TextContent(\"Daily signups\", \"large\")\n" +
		"chart = LineChart([\"Mon\", \"Tue\", \"Wed\", \"Thu\", \"Fri\"], [cur, prev], \"line\", \"Day\", \"Signups\", 10)\n" +
		"cur = Series(\"This week\", [42, 67, 38, 91, 74])\n" +
		"prev = Series(\"Last week\", [30, 44, 52, 47, 61])\n" +
		"actions = Buttons([openBtn, exportBtn], \"row\")\n" +
		"openBtn = Button(\"Open report\", @ToAssistant(\"Open the full report\"), \"primary\")\n" +
		"exportBtn = Button(\"Export CSV\", @ToAssistant(\"Export as CSV\"), \"secondary\")\n"
	result := golang.Parse(src, golang.TerminalLibrary())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = golang.RenderHTML(result)
	}
}

// BenchmarkExtraSessionClickTypeCycle is one full interactive frame on
// a single reused session: Type into the $q-bound Input and Click the
// @Set button (both interactions.go paths: SetState, seeded evaluator,
// re-evaluate), then Render the updated Result -- the Type/Click/render
// loop a terminal host runs per keypress or click. NewSession's initial
// parse and the renderer are created before ResetTimer, and the
// @Set-only button appends no events, so the session does not grow
// across iterations.
func BenchmarkExtraSessionClickTypeCycle(b *testing.B) {
	src := "$q = \"\"\n$n = 1\n" +
		"root = Stack([search, out, bump])\n" +
		"search = Input(\"search\", \"Search\", \"text\", null, $q)\n" +
		"out = TextContent($q)\n" +
		"bump = Button(\"Bump\", Action([@Set($n, 5)]))\n"
	s := golang.NewSession(golang.TerminalLibrary(), src, nil)
	r := golang.NewRenderer(72, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Type("search", "late")
		s.Click("bump")
		_ = r.Render(s.Result())
	}
}

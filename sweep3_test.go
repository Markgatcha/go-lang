package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestCardBlocksSweep(t *testing.T) {
	lib := golang.TerminalLibrary()
	src := `
root = Stack([
EntityList([{left: "CPU", right: "8 cores"}, {left: "RAM", right: "16 GB"}], "small", {left: "Host", right: "workstation"}, {left: "Uptime", right: "9 days"}),
SnippetCardBlock([SnippetCardItem("i1", "left text", "right"), SnippetCardItem("i2", "second")]),
OverviewCardBlock([OverviewCardItem("o1", "Active users", "1284"), OverviewCardItem("o2", "Revenue", "$34,210")]),
ContextCardBlock([ContextCardItem("c1", "Context title", "body text", "", "missing.png", "alt")]),
CompositeCardBlock([CompositeCardItem("k1", "Header", TextContent("body"), "footer")]),
VisualCardBlock([VisualCardItem("visual body", "v1", "missing.png", "beta", "cover")]),
Slice("Alpha", 3),
Point(1, 2, 3)
], "column", 1)
`
	res := golang.Parse(src, lib)
	if len(res.Errors) > 0 {
		t.Fatalf("card blocks errors: %+v", res.Errors)
	}
	out := golang.NewRenderer(90, false).Render(res)
	for _, want := range []string{"CPU", "8 cores", "Host", "Uptime", "left text", "right", "Active users", "1284", "Context title", "body text", "Header", "body", "footer", "visual body", "beta", "Alpha: 3", "(1, 2, 3)"} {
		if !strings.Contains(out, want) {
			t.Errorf("card sweep render missing %q:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if visWidth(line) > 90 {
			t.Errorf("card sweep line too wide: %q (%d)", line, visWidth(line))
		}
	}
	html := golang.RenderHTML(res)
	for _, want := range []string{"<table>", "CPU", "left text", "Active users", "Context title", "beta", "(1, 2, 3)"} {
		if !strings.Contains(html, want) {
			t.Errorf("card sweep HTML missing %q", want)
		}
	}
}

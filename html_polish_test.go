package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func renderHTMLPolishProg(t *testing.T, prog string) string {
	t.Helper()
	lib := golang.TerminalLibrary()
	return golang.RenderHTML(golang.Parse(prog, lib))
}

// User text in card items and entity lists must be entity-escaped so
// markup in titles, bodies, and cells cannot break out as live HTML.
func TestHTMLPolishEscapesUserText(t *testing.T) {
	out := renderHTMLPolishProg(t, `root = Stack([
		ContextCardItem('c1', '<script>alert(1)</script>', 'body <b>& "quoted"</b>', '', 'pic.png', 'alt "q" <x>'),
		VisualCardItem('<img src=x onerror=alert(1)>', 'v1', 'pic.png', '<b>tag</b>', ''),
		EntityList([{left: '<Host>', right: 'a & b'}], 'small', {left: 'H<', right: 'R>'}, null),
	], 'column', 1)`)
	for _, bad := range []string{
		"<script>alert(1)</script>",
		"onerror=alert(1)>",
		"<b>tag</b>",
	} {
		if strings.Contains(out, bad) {
			t.Errorf("unescaped user text %q in output:\n%s", bad, out)
		}
	}
	for _, want := range []string{
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"body &lt;b&gt;&amp; &#34;quoted&#34;&lt;/b&gt;",
		"alt=\"alt &#34;q&#34; &lt;x&gt;\"",
		"&lt;img src=x onerror=alert(1)&gt;",
		"&lt;b&gt;tag&lt;/b&gt;",
		"<th scope=\"col\">H&lt;</th>",
		"<th scope=\"col\">R&gt;</th>",
		"<td>&lt;Host&gt;</td><td>a &amp; b</td>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing escaped %q\noutput: %s", want, out)
		}
	}
}

// Quotes in attribute values (image src/alt, editable-table name, id,
// column header, option values, and cell values) must not terminate
// the attribute early.
func TestHTMLPolishQuotesInAttributes(t *testing.T) {
	out := renderHTMLPolishProg(t, `root = Stack([
		ContextCardItem('c1', 'T', 'B', '', 'x.png" onerror="alert(1)', 'a" b'),
		EditableTable('t"x', [{type: 'text', key: 'na"me', header: 'Na"me <H>'}, {type: 'select', key: 'choice', header: 'Ch&oice', options: [{value: 'a"b', label: '<A>'}]}], [{id: 'r"1', values: ['v" <1>', 'a"b']}]),
	], 'column', 1)`)
	for _, bad := range []string{
		`" onerror="`,
		`value="a"b"`,
		`aria-label="Na"me`,
	} {
		if strings.Contains(out, bad) {
			t.Errorf("quote breakout %q in output:\n%s", bad, out)
		}
	}
	for _, want := range []string{
		"src=\"x.png&#34; onerror=&#34;alert(1)\"",
		"alt=\"a&#34; b\"",
		"data-name=\"t&#34;x\"",
		"data-id=\"r&#34;1\"",
		"name=\"t&#34;x[r&#34;1][na&#34;me]\"",
		"aria-label=\"Na&#34;me &lt;H&gt;\"",
		"aria-label=\"Ch&amp;oice\"",
		"value=\"a&#34;b\"",
		"value=\"v&#34; &lt;1&gt;\"",
		"&lt;A&gt;</option>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing escaped attribute %q\noutput: %s", want, out)
		}
	}
}

// bgColor lands inside a style attribute, where entity escaping cannot
// stop CSS injection (';' and ':' pass through htmlEsc). Only a single
// safe color value (hex, keyword, or numeric rgb()/hsl()) may pass.
func TestHTMLPolishBgColorStyleInjection(t *testing.T) {
	for _, tc := range []struct {
		color string
		want  string
	}{
		{"#1d1d1d", `style="background:#1d1d1d"`},
		{"red", `style="background:red"`},
		{"rgb(10, 20, 30)", `style="background:rgb(10, 20, 30)"`},
	} {
		out := renderHTMLPolishProg(t, `root = ContextCardItem('c1', 'T', 'B', '`+tc.color+`', '', '')`)
		if !strings.Contains(out, tc.want) {
			t.Errorf("bgColor %q: missing %q\noutput: %s", tc.color, tc.want, out)
		}
	}
	for _, bad := range []string{
		"red;position:fixed;inset:0",
		"x\" onclick=\"alert(1)",
		"url(javascript:alert(1))",
		"#12g456",
		"red}body{display:none",
	} {
		out := renderHTMLPolishProg(t, `root = ContextCardItem('c1', 'T', 'B', '`+bad+`', '', '')`)
		if strings.Contains(out, "style=\"background:") {
			t.Errorf("bgColor %q reached style attribute\noutput: %s", bad, out)
		}
		if strings.Contains(out, "position:fixed") || strings.Contains(out, "onclick") {
			t.Errorf("bgColor %q injected markup/style\noutput: %s", bad, out)
		}
	}
}

// Script-bearing image schemes never reach an <img src>; ordinary and
// data:image sources are preserved.
func TestHTMLPolishImageSrcSchemes(t *testing.T) {
	for _, src := range []string{"javascript:alert(1)", "JaVaScRiPt:alert(1)", "  javascript:alert(1)", "vbscript:msgbox(1)"} {
		out := renderHTMLPolishProg(t, `root = ContextCardItem('c1', 'T', 'B', '', '`+src+`', 'a')`)
		if strings.Contains(out, "<img") {
			t.Errorf("unsafe src %q rendered an image\noutput: %s", src, out)
		}
	}
	for _, src := range []string{"https://example.com/a.png", "data:image/png;base64,AAA"} {
		out := renderHTMLPolishProg(t, `root = VisualCardItem('B', 'v1', '`+src+`', '', 'a')`)
		if !strings.Contains(out, `src="`+src+`"`) {
			t.Errorf("safe src %q missing\noutput: %s", src, out)
		}
	}
}

// Accessible names: editable inputs/selects are labelled by their
// column header, SVG charts get an aria-label built from their
// non-empty labels, images always carry an alt attribute, and empty
// labels never produce aria-label="".
func TestHTMLPolishA11yLabels(t *testing.T) {
	out := renderHTMLPolishProg(t, `root = Stack([
		EditableTable('grid', [{type: 'text', key: 'name', header: 'Name'}, {type: 'text'}], [{id: 'r1', values: ['a', 'b']}]),
		VisualCardItem('body', 'v1', 'pic.png', '', ''),
		RadarChart(['<Speed>', ''], [Series('s<1>', [8, 5])]),
		RadialChart(['A"lpha', ''], [3, 7]),
		ScatterChart([ScatterSeries('pts', [Point(1, 2)])], 'X<axis>', ''),
		ScatterChart([ScatterSeries('', [Point(1, 2)])]),
	], 'column', 1)`)
	for _, want := range []string{
		"aria-label=\"Name\"",
		"alt=\"\"",
		"aria-label=\"Radar chart: &lt;Speed&gt;, s&lt;1&gt;\"",
		"aria-label=\"Radial chart: A&#34;lpha\"",
		"aria-label=\"Scatter chart: X&lt;axis&gt;, pts\"",
		"aria-label=\"Scatter chart\">",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing a11y attribute %q\noutput: %s", want, out)
		}
	}
	for _, bad := range []string{`aria-label=""`} {
		if strings.Contains(out, bad) {
			t.Errorf("bad accessible name %q in output:\n%s", bad, out)
		}
	}
}

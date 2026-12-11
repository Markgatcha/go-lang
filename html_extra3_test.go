package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// Covers the dedicated HTML cases delivered in html_extra3.go
// (SelectItem, TabItem, Col, ScatterSeries standalone; improved
// Slider, choice groups/items, Carousel). These fragments only
// appear once the html_extra3 switch-case lines are inserted into
// html.go's renderHTMLElement — see the wiring list in the report
// that accompanied html_extra3.go. Until then the standalone
// sub-components fall through to renderHTMLGeneric's <dl> dump,
// which the notWants assertions below reject.

func TestHTMLExtra3StandaloneSubComponents(t *testing.T) {
	lib := golang.TerminalLibrary()
	cases := []struct {
		name    string
		prog    string
		want    []string
		notWant []string
	}{
		{
			name:    "SelectItem",
			prog:    `root = Stack([SelectItem("b", "Bee")], "column", 1)`,
			want:    []string{`<select disabled aria-label="Bee"><option value="b">Bee</option></select>`},
			notWant: []string{"&lt;SelectItem&gt;"},
		},
		{
			name:    "TabItem",
			prog:    `root = Stack([TabItem("week", "This week", TextContent("week body"))], "column", 1)`,
			want:    []string{`role="tabpanel"`, "This week", "week body"},
			notWant: []string{"&lt;TabItem&gt;"},
		},
		{
			name:    "Col",
			prog:    `root = Stack([Col("MRR", ["$499", "$3,934"], "text")], "column", 1)`,
			want:    []string{"<th>MRR</th>", "<td>$499</td>", "<td>$3,934</td>"},
			notWant: []string{"&lt;Col&gt;"},
		},
		{
			name:    "ColNumber",
			prog:    `root = Stack([Col("Stars", [128, 342], "number")], "column", 1)`,
			want:    []string{"<th>Stars</th>", `class="num">342</td>`},
			notWant: []string{"&lt;Col&gt;"},
		},
		{
			name:    "ScatterSeries",
			prog:    `root = Stack([ScatterSeries("pts", [Point(1, 2), Point(3, 5)])], "column", 1)`,
			want:    []string{"<circle", ">pts</text>"},
			notWant: []string{"&lt;ScatterSeries&gt;"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := golang.RenderHTML(golang.Parse(tc.prog, lib))
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q\noutput: %s", want, out)
				}
			}
			for _, bad := range tc.notWant {
				if strings.Contains(out, bad) {
					t.Errorf("fell through to generic rendering (%q present)\noutput: %s", bad, out)
				}
			}
		})
	}
}

func TestHTMLExtra3ImprovedCases(t *testing.T) {
	lib := golang.TerminalLibrary()
	cases := []struct {
		name string
		prog string
		want []string
	}{
		{
			name: "SliderValueBubble",
			prog: `root = Stack([Slider("Vol", 30, 0, 100)], "column", 1)`,
			want: []string{`type="range" min="0" max="100" value="30"`, "<output>30</output>", "Vol"},
		},
		{
			name: "SwitchGroup",
			prog: `root = Stack([SwitchGroup("s", [SwitchItem("n", "Notif", true), SwitchItem("m", "Mail")])], "column", 1)`,
			want: []string{`name="s" value="n" checked role="switch" aria-checked="true"`, `value="m" role="switch" aria-checked="false"`, "Notif", "Mail"},
		},
		{
			name: "SwitchItemStandalone",
			prog: `root = Stack([SwitchItem("n", "Notif", true)], "column", 1)`,
			want: []string{`type="checkbox" value="n" checked role="switch" aria-checked="true"> Notif`},
		},
		{
			name: "RadioGroupName",
			prog: `root = Stack([RadioGroup("r", [RadioItem("a", "A"), RadioItem("b", "B")], "b")], "column", 1)`,
			want: []string{`type="radio" name="r" value="b" checked`, `type="radio" name="r" value="a"`},
		},
		{
			name: "CarouselDots",
			prog: `root = Stack([Carousel([TextContent("slide 1"), TextContent("slide 2"), TextContent("slide 3")])], "column", 1)`,
			want: []string{"slide 1", `aria-label="Slide 1 of 3"`, `aria-current="true"`, `aria-label="Slide 3 of 3"`, "●", "○"},
		},
		{
			name: "CarouselEmpty",
			prog: `root = Stack([Carousel([])], "column", 1)`,
			want: []string{"(empty carousel)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := golang.RenderHTML(golang.Parse(tc.prog, lib))
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q\noutput: %s", want, out)
				}
			}
		})
	}
}

// The parent components that consume these sub-components must keep
// rendering exactly as before once the new cases exist (parents in
// html.go read items/columns themselves and never delegate).
func TestHTMLExtra3ParentsUnchanged(t *testing.T) {
	lib := golang.TerminalLibrary()
	prog := `root = Stack([
		Select("sel", [SelectItem("a", "A"), SelectItem("b", "B")], null, null, "b"),
		Tabs([TabItem("t1", "First", TextContent("tab one")), TabItem("t2", "Second", TextContent("tab two"))]),
		Table([Col("A", [1, 2], "number"), Col("B", ["x", "y"])]),
		ScatterChart([ScatterSeries("pts", [Point(1, 2), Point(3, 5)])]),
	], "column", 1)`
	out := golang.RenderHTML(golang.Parse(prog, lib))
	for _, want := range []string{
		`<option value="a">A</option>`,
		`<option value="b" selected>B</option>`,
		"tab one",
		"<th>A</th>",
		"<circle",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("parent rendering changed: missing %q\noutput: %s", want, out)
		}
	}
}

package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// upstreamStandard82 is the @openuidev/react-ui 0.20.3 component list
// (via gpui-openui's generated openui-library.json), used to count
// honest standard coverage.
var upstreamStandard82 = []string{
	"Accordion", "AccordionItem", "AreaChart", "BarChart", "BoldText", "Button", "Buttons", "Callout", "Card", "CardHeader", "Carousel", "CheckBoxGroup", "CheckBoxItem", "ChipItem", "Chips", "CodeBlock", "Col", "CompositeCardBlock", "CompositeCardItem", "ContextCardBlock", "ContextCardItem", "DatePicker", "EditableTable", "EntityList", "Form", "FormControl", "HorizontalBarChart", "Icon", "IconButton", "IconText", "Image", "ImageBlock", "ImageGallery", "ImageText", "ImageTextLarge", "InlineHeader", "Input", "Label", "LineChart", "ListBlock", "ListItem", "MarkDownRenderer", "MetricIndicatorInline", "MetricIndicatorWithStrikethrough", "Modal", "OptionCard", "OptionCards", "OverviewCardBlock", "OverviewCardItem", "PieChart", "Point", "RadarChart", "RadialChart", "RadioGroup", "RadioItem", "ScatterChart", "ScatterSeries", "Select", "SelectItem", "Separator", "Series", "SingleStackedBarChart", "Slice", "Slider", "SnippetCardBlock", "SnippetCardItem", "Stack", "Steps", "StepsItem", "SwitchGroup", "SwitchItem", "TabItem", "Table", "Tabs", "Tag", "TagBlock", "Text", "TextArea", "TextCallout", "TextContent", "VisualCardBlock", "VisualCardItem",
}

func TestStandardComponentCoverage(t *testing.T) {
	lib := golang.TerminalLibrary()
	if len(lib.Components) != 87 {
		t.Fatalf("terminal components = %d, want 87", len(lib.Components))
	}
	have := map[string]bool{}
	for _, c := range lib.Components {
		have[c.Name] = true
	}
	covered := 0
	for _, name := range upstreamStandard82 {
		if have[name] {
			covered++
		}
	}
	if covered != 82 {
		t.Fatalf("standard coverage = %d/82, want 82", covered)
	}
}

func TestNewComponentsSweep(t *testing.T) {
	lib := golang.TerminalLibrary()
	src := `
root = Stack([
Text("text", "hello", "+2 new", "metric", "md"),
BoldText("text", "bold hello"),
TextCallout("info", "Title", "desc"),
TagBlock(["go", "ui"]),
Chips("c", "single", [ChipItem("a", "Alpha"), ChipItem("b", "Beta")], null, "a"),
ChipItem("x", "Solo"),
IconButton("search", "magnify", @ToAssistant("search")),
Accordion([AccordionItem("s1", "Section 1", [TextContent("body")]), AccordionItem("s2", "Section 2", [TextContent("hidden")])]),
MetricIndicatorInline("42", "users", {direction: "up", value: 12}),
MetricIndicatorWithStrikethrough("42", "users", "40", {direction: "up", value: 5}),
HorizontalBarChart(["a", "b"], [Series("s", [3, 9])]),
PieChart(["A", "B"], [3, 1]),
SingleStackedBarChart(["A", "B"], [2, 2]),
AreaChart(["a", "b", "c"], [Series("s", [1, 5, 2])]),
ImageBlock("missing.png", "caption"),
ImageGallery([{src: "a.png", alt: "A", details: "first"}, {src: "b.png", alt: "B"}]),
ImageText("missing.png", "alt", "Title", "Sub", true, "horizontal", 10),
ImageTextLarge("missing.png", "alt", "Big title"),
Steps([StepsItem("One", "first step"), StepsItem("Two", "second")]),
OptionCards("pick", "single", [OptionCard("a", "Opt A", "sub a"), OptionCard("b", "Opt B")], null, "b"),
OptionCard("z", "Standalone"),
Carousel([TextContent("slide 1"), TextContent("slide 2")]),
MarkDownRenderer("# Heading\n- item one\nplain **bold** text")
])
`
	res := golang.Parse(src, lib)
	if len(res.Errors) > 0 {
		t.Fatalf("new components parse errors: %+v", res.Errors)
	}
	for _, w := range []int{40, 90} {
		out := golang.NewRenderer(w, false).Render(res)
		for _, line := range strings.Split(out, "\n") {
			if visWidth(line) > w {
				t.Errorf("sweep2 width %d: line vis=%d %q", w, visWidth(line), line)
			}
		}
	}
	out := golang.NewRenderer(100, false).Render(res)
	for _, want := range []string{"hello", "+2 new", "bold hello", "Title", "[go]", "Alpha", "Solo", "Section 1", "body", "42", "40", "A 3 (75%)", "caption", "first", "Big title", "One", "Opt B", "[x] Opt B", "slide 1", "Heading", "plain bold text"} {
		if !strings.Contains(out, want) {
			t.Errorf("sweep2 render missing %q", want)
		}
	}
	if strings.Contains(out, "hidden") {
		t.Error("collapsed accordion item content rendered")
	}
	html := golang.RenderHTML(res)
	for _, want := range []string{"<details", "<summary>Section 1</summary>", "<figure>", "<strong>One</strong>", "slide 1"} {
		if !strings.Contains(html, want) {
			t.Errorf("sweep2 HTML missing %q", want)
		}
	}
	// New focusables participate in the tour/focus model.
	n := golang.CountFocusables(res.Root)
	// Groups (Chips/OptionCards) are deliberately not focus stops
	// until they have handlers (see UX audit); IconButton is.
	if n < 1 {
		t.Errorf("focusables = %d, want >= 1 (IconButton)", n)
	}
	for i := 0; i < n; i++ {
		_ = golang.NewRenderer(72, true, golang.WithFocusIndex(i)).Render(res)
	}
}

func TestLiveboardAndGalleryExamples(t *testing.T) {
	lib := golang.TerminalLibrary()
	live := golang.Parse(string(golang.LiveboardExample), lib)
	if len(live.Errors) > 0 {
		t.Fatalf("liveboard errors (fallback): %+v", live.Errors)
	}
	out := golang.NewRenderer(90, false).Render(live)
	if !strings.Contains(out, "Liveboard") {
		t.Errorf("liveboard render missing header:\n%s", out)
	}
	gallery := golang.Parse(string(golang.GalleryExample), lib)
	if len(gallery.Errors) > 0 {
		t.Fatalf("gallery errors: %+v", gallery.Errors)
	}
	out = golang.NewRenderer(90, false).Render(gallery)
	for _, want := range []string{"Section 1", "slide 1", "Heading", "alpha"} {
		if !strings.Contains(strings.ToLower(out), strings.ToLower(want)) {
			t.Errorf("gallery render missing %q", want)
		}
	}
	_ = golang.RenderHTML(live)
	_ = golang.RenderHTML(gallery)
}

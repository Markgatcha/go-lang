package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// TestComponentSweep renders every terminal-library component in
// both terminal and HTML surfaces, at multiple widths, with the
// focus highlight moved across every focusable widget.
func TestComponentSweep(t *testing.T) {
	lib := golang.TerminalLibrary()
	src := `
$name = "Mark"
chk = CheckBoxGroup("opts", [CheckBoxItem("a", "Alpha", true), CheckBoxItem("b", "Beta")], ["a"])
rdg = RadioGroup("r", [RadioItem("x", "X1", true), RadioItem("y", "Y2")], "x")
swg = SwitchGroup("s", [SwitchItem("n", "Notif", true), SwitchItem("m", "Mail")])
ta = TextArea("bio", "About you", 2, null, "hello")
inp = Input("name", "Your name", "text", null, $name)
sel = Select("sel", [SelectItem("a", "A"), SelectItem("b", "B")], null, null, "b")
sld = Slider("Vol", 30, 0, 100)
btnRow = Buttons([Button("One"), Button("Two", null, "primary")], "row")
tabs = Tabs([TabItem("t1", "First", TextContent("tab one")), TabItem("t2", "Second", TextContent("tab two"))])
sendBtn = Button("Send", @ToAssistant("go"))
nameField = FormControl("Name", inp, "hint text")
form = Form("f", [sendBtn], [nameField])
tbl = Table([Col("A", [1, 2], "number"), Col("B", ["x", "y"])])
bchart = BarChart(["a", "b"], [Series("s1", [3, 7]), Series("s2", [1, 2])])
lchart = LineChart(["a", "b", "c"], [Series("line", [1, 9, 4])])
solo = Series("solo", [3, 1])
met = Metric("Users", 42, "+5%")
calls = Stack([Callout("info", "Info", "body i"), Callout("success", "Ok", "body s"), Callout("warning", "Warn", "body w"), Callout("error", "Boom", "body e")])
card = Card([TextContent("in card"), hdr], "warning")
hdr = Header("Head", "sub")
chead = CardHeader("CardHead", "csub")
tag = Tag("v1", "star", "", "primary")
modal = Modal("Title", true, [TextContent("inside")])
modalShut = Modal("Hidden", false, [TextContent("nope")])
code = CodeBlock("package main", "go")
steps = Steps([ListItem("first"), ListItem("second")])
lst = ListBlock([ListItem("one"), ListItem("two")])
skel = Skeleton(2)
lbl = Label("plain label")
icn = Icon("star", "info")
itext = IconText("star", "info", "small", "Title", "Sub")
ihead = InlineHeader("Inline", "isub")
img = Image("missing.png", "alt text")
root = Stack([chead, hdr, card, calls, form, ta, sel, btnRow, tabs, tbl, bchart, lchart, solo, met, tag, modal, modalShut, sld, chk, rdg, swg, code, steps, lst, skel, lbl, icn, itext, ihead, img, Divider(), Separator(), Spacer(1), TextContent("done", "large")])
`
	res := golang.Parse(src, lib)
	if len(res.Errors) > 0 {
		t.Fatalf("sweep parse errors: %+v", res.Errors)
	}
	for _, w := range []int{40, 72, 110} {
		for _, color := range []bool{false, true} {
			out := golang.NewRenderer(w, color).Render(res)
			for _, line := range strings.Split(out, "\n") {
				if visWidth(line) > w {
					t.Errorf("sweep width %d color=%v: line vis=%d %q", w, color, visWidth(line), line)
				}
			}
			for _, want := range []string{"Alpha", "X1", "Notif", "tab one", "Users", "inside", "plain label"} {
				if !strings.Contains(out, want) {
					t.Errorf("sweep w=%d color=%v missing %q", w, color, want)
				}
			}
			if strings.Contains(out, "nope") {
				t.Errorf("closed modal content rendered at w=%d", w)
			}
		}
	}
	n := golang.CountFocusables(res.Root)
	if n == 0 {
		t.Fatal("sweep has no focusables")
	}
	for i := 0; i < n; i++ {
		_ = golang.NewRenderer(72, true, golang.WithFocusIndex(i)).Render(res)
		_ = golang.NewRenderer(72, false, golang.WithFocusIndex(i)).Render(res)
	}
	html := golang.RenderHTML(res)
	for _, want := range []string{"<form", "<table", "<svg", "Alpha", "inside", "tab one"} {
		if !strings.Contains(html, want) {
			t.Errorf("sweep HTML missing %q", want)
		}
	}
	if _, err := res.JSON(); err != nil {
		t.Errorf("sweep JSON: %v", err)
	}
	for _, s2 := range []string{
		"root = Tabs([])\n",
		"root = Select(\"s\", [])\n",
		"root = Table([])\n",
		"root = Stack([], \"column\", 0)\n",
		"root = BarChart([], [])\n",
		"root = LineChart([], [Series(\"e\", [])])\n",
		"root = CheckBoxGroup(\"g\", [])\n",
		"root = Skeleton(0)\n",
		"root = Spacer(0)\n",
	} {
		r2 := golang.Parse(s2, lib)
		_ = golang.NewRenderer(40, true).Render(r2)
		_ = golang.RenderHTML(r2)
	}
}

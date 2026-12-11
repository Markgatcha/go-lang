package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestRenderExtraComponents(t *testing.T) {
	lib := golang.TerminalLibrary()
	render := func(src string) string {
		res := golang.Parse(src, lib)
		if len(res.Errors) > 0 {
			t.Fatalf("errors: %+v\nsrc:\n%s", res.Errors, src)
		}
		return golang.NewRenderer(72, false).Render(res)
	}
	out := render("root = Stack([h, m, c])\nh = CardHeader(\"Tickets\", \"Today\")\nm = Metric(\"Open\", 42, \"+3\")\nc = Callout(\"success\", \"Saved\", \"Your ticket was created.\")\n")
	for _, want := range []string{"Tickets", "Today", "42", "+3", "Open", "Saved", "Your ticket was created."} {
		if !strings.Contains(out, want) {
			t.Errorf("cardheader/metric/callout missing %q:\n%s", want, out)
		}
	}
	out = render("root = LineChart([\"Mon\", \"Tue\", \"Wed\"], [10, 30, 20], \"line\", \"Day\", \"Count\", 6)\n")
	for _, want := range []string{"30", "Mon"} {
		if !strings.Contains(out, want) {
			t.Errorf("linechart missing %q:\n%s", want, out)
		}
	}
	hasBraille := false
	for _, r := range out {
		if r >= 0x2800 && r <= 0x28ff {
			hasBraille = true
		}
	}
	if !hasBraille {
		t.Errorf("linechart missing braille:\n%s", out)
	}
	out = render("root = Slider(\"Volume\", 42, 0, 100)\n")
	if !strings.Contains(out, "Volume") || !strings.Contains(out, "42%") || !strings.Contains(out, "O") {
		t.Errorf("slider:\n%s", out)
	}
	out = render("root = CheckBoxGroup(\"opts\", [\"a\", \"b\"], [\"b\"])\n")
	if !strings.Contains(out, "[x] b") || !strings.Contains(out, "[ ] a") {
		t.Errorf("checkbox group:\n%s", out)
	}
	out = render("root = RadioGroup(\"r\", [\"x\", \"y\"], \"y\")\n")
	if !strings.Contains(out, "(*) y") {
		t.Errorf("radio group:\n%s", out)
	}
	out = render("root = SwitchGroup(\"s\", [SwitchItem(\"wifi\", \"Wi-Fi\", true), SwitchItem(\"bt\", \"Bluetooth\", false)])\n")
	if !strings.Contains(out, "Wi-Fi") || !strings.Contains(out, "(on)") || !strings.Contains(out, "(off)") {
		t.Errorf("switch group:\n%s", out)
	}
	out = render("root = TextArea(\"msg\", \"Tell us more...\", 3, {required: true})\n")
	if !strings.Contains(out, "Tell us more...") {
		t.Errorf("textarea:\n%s", out)
	}
	if n := len(strings.Split(strings.TrimRight(out, "\n"), "\n")); n != 3 {
		t.Errorf("textarea rows = %d, want 3:\n%s", n, out)
	}
	out = render("root = Series(\"Product A\", [120, 150])\n")
	if !strings.Contains(out, "Product A") {
		t.Errorf("series:\n%s", out)
	}
	out = render("root = IconText(icon, \"neutral\", \"m\", \"Revenue\", \"Month to date\", false, \"horizontal\")\nicon = Icon(\"circle-dollar-sign\", \"finance\")\n")
	if !strings.Contains(out, "Revenue") || !strings.Contains(out, "Month to date") {
		t.Errorf("icontext:\n%s", out)
	}
	out = render("root = Image(\"https://example.com/cat.png\", \"Cat\")\n")
	if !strings.Contains(out, "Cat") {
		t.Errorf("image:\n%s", out)
	}
	out = render("root = CodeBlock(\"package main\")\n")
	if !strings.Contains(out, "package main") {
		t.Errorf("codeblock:\n%s", out)
	}
	out = render("root = ListBlock([\"one\", \"two\"])\n")
	if !strings.Contains(out, "- one") || !strings.Contains(out, "- two") {
		t.Errorf("list:\n%s", out)
	}
	out = render("root = Skeleton(2)\n")
	if !strings.Contains(out, "▒") {
		t.Errorf("skeleton:\n%s", out)
	}
	out = render("root = Separator()\n")
	if !strings.Contains(out, "─") {
		t.Errorf("separator:\n%s", out)
	}
}

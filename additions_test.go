package golang

import (
	"strings"
	"testing"
)

func parseRender(t *testing.T, src string) string {
	t.Helper()
	return NewRenderer(48, false).RenderParser(parseAll(t, src))
}

func TestCardHeaderMetricCallout(t *testing.T) {
	out := parseRender(t, "root = Stack([h, m, c])\nh = CardHeader(\"Tickets\", \"Today\")\nm = Metric(\"Open\", 42, \"+3\")\nc = Callout(\"success\", \"Saved\", \"Your ticket was created.\")\n")
	for _, want := range []string{"Tickets", "Today", "42", "+3", "Open", "Saved", "Your ticket was created."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestModalHiddenAndShown(t *testing.T) {
	src := "$show = false\nroot = Stack([b, m])\nb = Button(\"Edit\", @Set($show, true))\nm = Modal(\"Edit ticket\", $show, [TextContent(\"Form body\")])\n"
	if out := parseRender(t, src); strings.Contains(out, "Form body") {
		t.Errorf("modal should be hidden when $show=false:\n%s", out)
	}
	srcShown := "$show = true\nroot = Modal(\"Edit ticket\", $show, [TextContent(\"Form body\")])\n"
	if out := parseRender(t, srcShown); !strings.Contains(out, "Form body") || !strings.Contains(out, "Edit ticket") {
		t.Errorf("modal should show when $show=true:\n%s", out)
	}
}

func TestLineChartRender(t *testing.T) {
	out := parseRender(t, "root = LineChart([\"Mon\", \"Tue\", \"Wed\"], [10, 30, 20], \"line\", \"Day\", \"Count\", 6)\n")
	for _, want := range []string{"*", "30", "Mon"} {
		if !strings.Contains(out, want) {
			t.Errorf("line chart missing %q:\n%s", want, out)
		}
	}
}

func TestSliderAndGroups(t *testing.T) {
	if out := parseRender(t, "root = Slider(\"Volume\", 42, 0, 100)\n"); !strings.Contains(out, "Volume") || !strings.Contains(out, "42%") || !strings.Contains(out, "O") {
		t.Errorf("slider:\n%s", out)
	}
	if out := parseRender(t, "root = CheckBoxGroup(\"opts\", [\"a\", \"b\"], [\"b\"])\n"); !strings.Contains(out, "[x] b") || !strings.Contains(out, "[ ] a") {
		t.Errorf("checkbox group:\n%s", out)
	}
	if out := parseRender(t, "root = RadioGroup(\"r\", [\"x\", \"y\"], \"y\")\n"); !strings.Contains(out, "(*) y") {
		t.Errorf("radio group:\n%s", out)
	}
	if out := parseRender(t, "root = SwitchGroup(\"s\", [SwitchItem(\"wifi\", \"Wi-Fi\", true), SwitchItem(\"bt\", \"Bluetooth\", false)])\n"); !strings.Contains(out, "Wi-Fi") || !strings.Contains(out, "(on)") || !strings.Contains(out, "(off)") {
		t.Errorf("switch group:\n%s", out)
	}
}

func TestImageCodeListSkeletonSeparator(t *testing.T) {
	if out := parseRender(t, "root = Image(\"https://example.com/cat.png\", \"Cat\")\n"); !strings.Contains(out, "Cat") {
		t.Errorf("image:\n%s", out)
	}
	if out := parseRender(t, "root = CodeBlock(\"package main\")\n"); !strings.Contains(out, "package main") {
		t.Errorf("code block:\n%s", out)
	}
	if out := parseRender(t, "root = ListBlock([\"one\", \"two\"])\n"); !strings.Contains(out, "- one") || !strings.Contains(out, "- two") {
		t.Errorf("list:\n%s", out)
	}
	if out := parseRender(t, "root = Skeleton(2)\n"); !strings.Contains(out, "▒") {
		t.Errorf("skeleton:\n%s", out)
	}
	if out := parseRender(t, "root = Separator()\n"); !strings.Contains(out, "─") {
		t.Errorf("separator:\n%s", out)
	}
}

func TestTextAreaAndSeriesAndIconText(t *testing.T) {
	out := parseRender(t, "root = TextArea(\"msg\", \"Tell us more...\", 3, {required: true})\n")
	if !strings.Contains(out, "Tell us more...") {
		t.Errorf("textarea:\n%s", out)
	}
	if n := len(strings.Split(strings.TrimRight(out, "\n"), "\n")); n != 3 {
		t.Errorf("textarea rows = %d, want 3:\n%s", n, out)
	}
	out = parseRender(t, "root = Series(\"Product A\", [120, 150])\n")
	if !strings.Contains(out, "Product A") {
		t.Errorf("series:\n%s", out)
	}
	out = parseRender(t, "root = IconText(icon, \"neutral\", \"m\", \"Revenue\", \"Month to date\", false, \"horizontal\")\nicon = Icon(\"circle-dollar-sign\", \"finance\")\n")
	if !strings.Contains(out, "Revenue") || !strings.Contains(out, "Month to date") {
		t.Errorf("icontext:\n%s", out)
	}
	if prompt := SystemPrompt(); !strings.Contains(prompt, "TextArea(") {
		t.Errorf("system prompt missing TextArea signature")
	}
}

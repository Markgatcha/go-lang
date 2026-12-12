package golang

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func driveKeys(t *testing.T, s *Session, keys string) string {
	t.Helper()
	var out bytes.Buffer
	if err := s.RunInteractive(&out, strings.NewReader(keys+"q"), 72, false); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestChoiceFields(t *testing.T) {
	const src = `$radio = "a"
$checks = ["a"]
$switches = []
$chips = "a"
$cards = ["a"]
root = Form("settings", [Button("Apply", @ToAssistant("saved")), reset], [radio, checks, switches, chips, cards])
radio = RadioGroup("station", [RadioItem("a","First",true), RadioItem("b","Second")], $radio)
checks = CheckBoxGroup("filters", [CheckBoxItem("a","Alpha",true), CheckBoxItem("b","Beta")], $checks)
switches = SwitchGroup("alerts", [SwitchItem("ping","Notifications")], $switches)
chips = Chips("size","single",[ChipItem("a","Small"), ChipItem("x","Blocked",null,true), ChipItem("b","Large")],null,$chips)
cards = OptionCards("extras","multiple",[OptionCard("a","Coffee"),OptionCard("b","Lunch")],null,$cards)
reset = Button("Reset", @Reset($radio,$checks,$switches,$chips,$cards))
`
	s := NewSession(nil, src, nil)
	if len(s.Result().Errors) != 0 {
		t.Fatal(s.Result().Errors)
	}
	driveKeys(t, s, "\x1b[B\t \x1b[B \t\r\t\x1b[C\t\x1b[B \t\r")
	want := map[string]any{"$radio": "b", "$checks": []any{"b"}, "$switches": []any{"ping"}, "$chips": "b", "$cards": []any{"a", "b"}}
	if !reflect.DeepEqual(s.State(), want) {
		t.Fatalf("choices: %#v", s.State())
	}
	events := s.Events()
	if len(events) != 1 || events[0].FormName == nil || *events[0].FormName != "settings" {
		t.Fatalf("inline submit: %+v", events)
	}
	fields := events[0].FormState["settings"].(map[string]any)
	if len(fields) != 5 || fields["size"].(map[string]any)["value"] != "b" {
		t.Fatalf("form submission: %+v", fields)
	}
	frame := NewRenderer(72, false).Render(s.Result())
	for _, want := range []string{"( ) First", "(*) Second", "[ ] Alpha", "[x] Beta", "Notifications (on)", "[x] Large", "[x] Lunch"} {
		if !strings.Contains(frame, want) {
			t.Errorf("missing %q in %s", want, frame)
		}
	}
	html := RenderHTML(s.Result())
	for _, want := range []string{`name="station" value="b" checked`, `name="size" value="b" checked`, `value="x" disabled`, `aria-checked="true"`, "[x] <strong>Lunch"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	s.Click("reset")
	if !reflect.DeepEqual(s.State()["$checks"], []any{"a"}) || s.State()["$chips"] != "a" {
		t.Fatalf("reset: %+v", s.State())
	}
	s.Type("size", "b")
	if s.State()["$chips"] != "b" {
		t.Fatal("Type by field name did not update defaultValue binding")
	}
}

func TestTabsUseVisibleControls(t *testing.T) {
	for _, binding := range []string{"", ", $page"} {
		src := `$page = "one"
$show = false
root = Stack([Modal("hidden", $show, [Button("Wrong")]), panels])
panels = Tabs([TabItem("one","One",Button("Go",@ToAssistant("first"))), TabItem("two","Two",Button("Go",@ToAssistant("second")))]` + binding + ")\n"
		s := NewSession(nil, src, nil)
		out := driveKeys(t, s, "\x1b[C\t\r")
		if len(s.Events()) != 1 || s.Events()[0].Message != "second" || !strings.Contains(out, "[Two]") {
			t.Fatalf("active tab: %s, events: %+v", out, s.Events())
		}
		if binding != "" {
			focus := s.Result().Focusables()
			if s.State()["$page"] != "two" || len(focus) != 2 || focus[1].Label != "Go" || !strings.Contains(RenderHTML(s.Result()), "ToAssistant:second") {
				t.Fatalf("bound tab: %+v %+v", s.State(), focus)
			}
		}
	}
}

func TestMouseChoiceRowsAndTabs(t *testing.T) {
	s := NewSession(nil, `$page = "one"
$selected = []
root = Card([Tabs([TabItem("one","One",TextContent("First")),TabItem("two","Two",TextContent("Next"))],$page),Chips("opts","multiple",[ChipItem("x","Later",null,true),ChipItem("b","Now")],null,$selected)])
`, nil)
	_, spans := computeHitMap(s.Result(), 72, false, 0)
	if len(spans) != 4 {
		t.Fatal(spans)
	}
	var keys strings.Builder
	for _, sp := range spans[1:] {
		fmt.Fprintf(&keys, "\x1b[<0;%d;%dM", sp.col0+2, sp.row0+1)
	}
	driveKeys(t, s, keys.String())
	if s.State()["$page"] != "two" || !reflect.DeepEqual(s.State()["$selected"], []any{"b"}) {
		t.Fatalf("mouse selection: %+v", s.State())
	}
}

func TestUnboundSwitchDefaults(t *testing.T) {
	s := NewSession(nil, `root = SwitchGroup("alerts",[SwitchItem("bell","Bell",true),SwitchItem("mail","Mail")])`, nil)
	out := driveKeys(t, s, " \x1b[B ")
	if !strings.Contains(out, "Bell (off)") || !strings.Contains(out, "Mail (on)") {
		t.Fatal(out)
	}
}

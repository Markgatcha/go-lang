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
	if err := s.RunInteractive(&out, strings.NewReader(keys+"\x03"), 72, false); err != nil {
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

func TestDashboardTabExport(t *testing.T) {
	s := NewSession(nil, string(DashboardExample), nil)
	driveKeys(t, s, "\x1b[C")
	s.Click("openBtn")
	html := RenderHTML(s.Result())
	if !strings.Contains(html, "Cumulative growth") || strings.Contains(html, "Signups are up") {
		t.Fatal("expected All time in exported HTML")
	}
	if s.Events()[0].FormState != nil {
		t.Fatal("tab selection leaked into submitted fields")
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

func TestNightline(t *testing.T) {
	s := NewSession(nil, string(NightlineExample), nil)
	// Private cabin for two with breakfast and flexible tickets.
	out := driveKeys(t, s, "\t\x1b[B\t\x1b[B\t\x1b[B \t \t\r")
	if s.State()["$tab"] != "review" || !strings.Contains(out, "£320 for 2 adults") {
		t.Fatalf("review failed: %+v\n%s", s.State(), out)
	}
	// The focused action moves when ticket fields disappear. A second
	// Enter should edit the fare, without resetting the trip.
	driveKeys(t, s, "\t\r\r\r")
	if s.State()["$tab"] != "tickets" || s.State()["$seat"] != "Private" {
		t.Fatalf("focus lost on panel switch: %+v", s.State())
	}
	s.Click("reset")
	if !strings.Contains(NewRenderer(72, false).Render(s.Result()), "£85") {
		t.Fatal("reset did not restore the original fare")
	}
	for _, width := range []int{24, 32, 48, 72, 120} {
		lines, spans := computeHitMap(s.Result(), width, true, 0)
		for _, line := range lines {
			if visLen(line) > width || strings.Contains(line, markerPrefix) {
				t.Errorf("bad line at width %d: %q", width, line)
			}
		}
		// Three tab headers, nine choices, two buttons.
		if len(spans) != 14 || spans[len(spans)-1].elem.ID != "reset" {
			t.Errorf("missing control at width %d: %+v", width, spans)
		}
	}
}

func TestNightlineNarrowSwitch(t *testing.T) {
	s := NewSession(nil, string(NightlineExample), nil)
	for _, want := range []string{"OFF Flexible +£12", "ON  Flexible +£12"} {
		frame := NewRenderer(24, false).Render(s.Result())
		if !strings.Contains(frame, want) {
			t.Fatalf("missing %q in\n%s", want, frame)
		}
		s.Type("flex", []any{"flex"})
	}
}

func TestLongSelectShowsCurrentLabel(t *testing.T) {
	s := NewSession(nil, `$station = "e6"
root = Select("station",["a","b","c","d","e",SelectItem("e6","East End")],null,null,$station)
`, nil)
	frame := NewRenderer(32, false).Render(s.Result())
	if !strings.Contains(frame, "East End v") || !strings.Contains(frame, "> East End") {
		t.Fatal(frame)
	}
}

func TestSameNamedFormChoices(t *testing.T) {
	s := NewSession(nil, `root = Stack([Form("first", [a], [x]), Form("second", [b], [y])])
x = CheckBoxGroup("tags", ["red", "blue"])
y = CheckBoxGroup("tags", ["red", "blue"])
a = Button("Apply", @ToAssistant("first"))
b = Button("Apply", @ToAssistant("second"))
`, nil)
	driveKeys(t, s, " \t\t\x1b[B ")
	for form, btn := range map[string]string{"first": "a", "second": "b"} {
		event := s.Click(btn)[0]
		if event.FormName == nil || *event.FormName != form {
			t.Fatalf("lost %s form: %+v", form, event)
		}
		fields := event.FormState[form].(map[string]any)
		want := "red"
		if form == "second" {
			want = "blue"
		}
		if !reflect.DeepEqual(fields["tags"].(map[string]any)["value"], []any{want}) {
			t.Fatal(fields)
		}
	}
	frame := NewRenderer(72, false).Render(s.Result())
	if strings.Count(frame, "[x] red") != 1 || strings.Count(frame, "[x] blue") != 1 {
		t.Fatal(frame)
	}
}

func TestAnonymousGroupsKeepEdits(t *testing.T) {
	s := NewSession(nil, `root = Stack([SwitchGroup(null,[SwitchItem("a","First")]),SwitchGroup(null,[SwitchItem("b","Second",true)]),Button("Send",@ToAssistant("go"))])`, nil)
	driveKeys(t, s, " \t \t\r")
	frame := NewRenderer(72, false).Render(s.Result())
	if !strings.Contains(frame, "First (on)") || !strings.Contains(frame, "Second (off)") || s.Events()[0].FormState != nil {
		t.Fatal(frame, s.Events())
	}
}

func TestPasswordSnapshot(t *testing.T) {
	for _, binding := range []string{"", ",null,$entry"} {
		s := NewSession(nil, "$entry = \"\"\nroot = Input(\"entry\",null,\"Password\""+binding+")\n", nil)
		driveKeys(t, s, "sample")
		if strings.Contains(RenderHTML(s.Result()), "sample") || !strings.Contains(NewRenderer(40, false).Render(s.Result()), "••••••") {
			t.Error("expected an empty password field in HTML and masked text in the terminal")
		}
		if binding == "" {
			data, err := s.Result().JSON()
			if err != nil || bytes.Contains(data, []byte("sample")) {
				t.Error("unbound password should stay private to form edits")
			}
		}
	}
}

func TestReplacedPasswordInput(t *testing.T) {
	for _, previous := range []string{`Select("entry",["first","second"])`, `Input("entry")`} {
		s := NewSession(nil, `$next = false
root = Form("details", [toggle,send], [field])
field = $next ? Input("entry",null,"password") : `+previous+`
toggle = Button("Toggle",@Set($next,!$next))
send = Button("Send",@ToAssistant("done"))
`, nil)
		s.Type("field", "first")
		s.Click("toggle")
		driveKeys(t, s, "sample")
		event := s.Click("send")[0]
		fields := event.FormState["details"].(map[string]any)
		if fields["entry"].(map[string]any)["value"] != "sample" {
			t.Error("replacement field inherited previous input")
		}
		s.Click("toggle")
		if strings.Contains(RenderHTML(s.Result()), "sample") {
			t.Error("password inherited by replacement input")
		}
	}
}

func TestNestedPanelEdits(t *testing.T) {
	s := NewSession(nil, `root = Tabs([TabItem("first","First",[[Input("name")]])])`, nil)
	driveKeys(t, s, "\tEdinburgh")
	if !strings.Contains(RenderHTML(s.Result()), "Edinburgh") {
		t.Fatal("lost text in nested panel")
	}
}

func TestInactivePanelKeepsFormEdit(t *testing.T) {
	s := NewSession(nil, `root = Form("trip", [send], [tabs])
tabs = Tabs([TabItem("one","One",Input("entry",null,"password")),TabItem("two","Two",Select("entry",["first","second"]))])
send = Button("Send",@ToAssistant("done"))
`, nil)
	for _, step := range []struct{ keys, want string }{
		{"\tsample", "sample"},
		{"\x1b[C\t\x1b[B\x1b[B", "second"},
		{"\x1b[D", "sample"},
	} {
		driveKeys(t, s, step.keys)
		event := s.Click("send")[0]
		fields, _ := event.FormState["trip"].(map[string]any)
		entry, _ := fields["entry"].(map[string]any)
		if entry["value"] != step.want {
			t.Error("inactive tab dropped the active edit")
		}
	}
}

func TestSubmitBeforeFormDisappears(t *testing.T) {
	s := NewSession(nil, `$done = false
root = $done ? TextContent("Done") : Form("trip",[send],[Input("city")])
send = Button("Send",Action([@Set($done,true),@ToAssistant("done")]))
`, nil)
	s.Type("city", "London")
	checkTripField(t, s, "city", "London")
}

func checkTripField(t *testing.T, s *Session, name, want string) {
	t.Helper()
	fields, _ := s.Click("send")[0].FormState["trip"].(map[string]any)
	field, _ := fields[name].(map[string]any)
	if field["value"] != want {
		t.Errorf("wrong submitted %s", name)
	}
}

func TestSharedInputStatementAcrossTabs(t *testing.T) {
	s := NewSession(nil, `root = Form("trip",[send],[tabs])
tabs = Tabs([TabItem("one","One",city),TabItem("two","Two",city)])
city = Input("city")
send = Button("Send",@ToAssistant("done"))
`, nil)
	s.Type("city", "London")
	checkTripField(t, s, "city", "London")
	s.Type("tabs", "two")
	checkTripField(t, s, "city", "London")
}

func TestVisibleFieldAcrossTabSets(t *testing.T) {
	s := NewSession(nil, `root = Form("trip",[send],[a,b])
a = Tabs([TabItem("one","First",Input("city"))])
b = Tabs([TabItem("two","Second",TextContent("other")),TabItem("three","Third",Input("city"))])
send = Button("Send",@ToAssistant("done"))
`, nil)
	s.Type("city", "London")
	if !strings.Contains(RenderHTML(s.Result()), "London") {
		t.Error("edited a hidden field")
	}
	checkTripField(t, s, "city", "London")
}

func TestNamedEditStaysInFirstForm(t *testing.T) {
	s := NewSession(nil, `root = Stack([Form("trip",[send],[tabs]),Form("other",[second],[Input("city")])])
tabs = Tabs([TabItem("one","First",TextContent("Start")), TabItem("two","Second",Input("city"))])
send = Button("Send",@ToAssistant("done"))
second = Button("Other",@ToAssistant("other"))
`, nil)
	s.Type("city", "London")
	checkTripField(t, s, "city", "London")
	if s.Click("second")[0].FormState != nil {
		t.Error("named edit escaped the first form")
	}
}

func TestRepeatedInlineFieldNames(t *testing.T) {
	s := NewSession(nil, `root = Form("trip",[send],[Input("city"),Select("city",["Paris"]),Input("city")])
send = Button("Send",@ToAssistant("done"))
`, nil)
	s.Type("city", "London")
	checkTripField(t, s, "city", "London")
	if strings.Count(RenderHTML(s.Result()), "London") != 1 {
		t.Error("the edit should only appear in the first input")
	}
	driveKeys(t, s, "\t\tYork")
	checkTripField(t, s, "city", "York")
	html := RenderHTML(s.Result())
	if !strings.Contains(html, "London") || !strings.Contains(html, "York") {
		t.Error("inline fields must retain separate values")
	}
}

func TestNamedTabItemReplacement(t *testing.T) {
	s := NewSession(nil, `$next = false
root = Form("trip",[toggle,send],[Tabs([page])])
page = TabItem($next ? "two" : "one","City",Input("city"))
toggle = Button("Toggle",@Set($next,!$next))
send = Button("Send",@ToAssistant("done"))
`, nil)
	s.Type("city", "London")
	checkTripField(t, s, "city", "London")
	s.Click("toggle")
	if strings.Contains(RenderHTML(s.Result()), "London") || s.Click("send")[0].FormState != nil {
		t.Error("replacement tab inherited an edit")
	}
	s.Click("toggle")
	checkTripField(t, s, "city", "London")
}

func TestReorderedInlineInputs(t *testing.T) {
	s := NewSession(nil, `$extra = false
root = Form("trip",[toggle,send],$extra ? [Input("country"),Input("city")] : [Input("city")])
toggle = Button("Toggle",@Set($extra,!$extra))
send = Button("Send",@ToAssistant("done"))
`, nil)
	s.Type("city", "London")
	s.Click("toggle")
	checkTripField(t, s, "city", "London")
	if !strings.Contains(RenderHTML(s.Result()), "London") {
		t.Error("inserting a field erased a named input")
	}
}

func TestConditionalInlineTabsKeepEdit(t *testing.T) {
	s := NewSession(nil, `$show = false
root = Form("trip",[toggle,send],[$show ? Tabs([TabItem("one","Other",Input("other"))]) : null,Tabs([TabItem("one","First",TextContent("start")),TabItem("two","Second",Input("city"))])])
toggle = Button("Toggle",@Set($show,!$show))
send = Button("Send",@ToAssistant("done"))
`, nil)
	driveKeys(t, s, "\x1b[C\tLondon")
	s.Click("toggle")
	checkTripField(t, s, "city", "London")
	if !strings.Contains(RenderHTML(s.Result()), "London") {
		t.Error("conditional tab set moved the existing selection")
	}
}

func TestIndependentInlineTabSets(t *testing.T) {
	s := NewSession(nil, `root = Form("trip",[send],[Tabs([TabItem("one","First",Input("city"))]),Tabs([TabItem("one","Other",Select("city",["Paris"]))])])
send = Button("Send",@ToAssistant("done"))
`, nil)
	driveKeys(t, s, "\tLondon")
	checkTripField(t, s, "city", "London")
	if !strings.Contains(RenderHTML(s.Result()), "London") {
		t.Error("second inline tabs erased the edited field")
	}
}

func TestActivePanelOwnsSharedFieldName(t *testing.T) {
	s := NewSession(nil, `$tab = "one"
root = Form("trip", [send], [tabs])
tabs = Tabs([TabItem("one","One",Input("entry",null,"password")),TabItem("two","Two",Input("entry"))],$tab)
send = Button("Send",@ToAssistant("done"))
`, nil)
	s.Type("entry", "private")
	s.Type("tabs", "two")
	if s.Click("send")[0].FormState != nil {
		t.Error("hidden edit substituted for untouched active input")
	}
	s.Type("entry", "London")
	if !strings.Contains(RenderHTML(s.Result()), "London") {
		t.Error("name-based edit missed active input")
	}
	s.Type("tabs", "one")
	fields := s.Click("send")[0].FormState["trip"].(map[string]any)
	if fields["entry"].(map[string]any)["value"] != "private" {
		t.Error("name-based edit overwrote hidden input")
	}
}

func TestReplacedFieldDoesNotSubmitOtherTab(t *testing.T) {
	for _, other := range []string{`Select("entry",["second"])`, `Select("entry",["second"],null,null,$choice)`} {
		s := NewSession(nil, `$choice = "second"
$next = false
root = Form("details", [toggle,send], [tabs])
tabs = Tabs([TabItem("one","One",field),TabItem("two","Two",`+other+`)])
field = $next ? Input("entry",null,"password") : Select("entry",["first"])
toggle = Button("Toggle",@Set($next,true))
send = Button("Send",@ToAssistant("done"))
`, nil)
		s.Type("field", "first")
		s.Click("toggle")
		if s.Click("send")[0].FormState != nil {
			t.Error("removed selection survived in the other tab")
		}
	}
}

func TestTypeFindsEditableFields(t *testing.T) {
	s := NewSession(nil, `$city = ""
root = Form("trip", [send], [IconButton("city",Icon("search")), Input("city",null,null,null,$city),date])
date = DatePicker("departure")
send = Button("Send",@ToAssistant("trip"))
`, nil)
	s.Type("city", "London")
	if s.State()["$city"] != "London" {
		t.Error("icon intercepted the named input edit")
	}
	s.Type("date", "2026-12-17")
	event := s.Click("send")[0]
	fields, _ := event.FormState["trip"].(map[string]any)
	date, _ := fields["departure"].(map[string]any)
	if date["value"] != "2026-12-17" {
		t.Errorf("missing date in trip: %+v", event)
	}
}

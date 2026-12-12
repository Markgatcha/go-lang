package golang_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestCapacityControls(t *testing.T) {
	s := golang.NewSession(nil, string(golang.CapacityExample), nil)
	r := golang.NewRenderer(54, false)
	for _, step := range []struct{ key, want string }{
		{"\x1b[C", "Within budget / 0 rps spare"},
		{"\t\t\r", "Dropping 600 requests/sec"},
		{"\t\t\t\r", "Over budget by $15/h"},
		{"\t\t\t\t\r", "Dropping 100 requests/sec"},
	} {
		if err := s.RunInteractive(&strings.Builder{}, strings.NewReader(step.key+"q"), 54, false); err != nil {
			t.Fatal(err)
		}
		if screen := r.Render(s.Result()); !strings.Contains(screen, step.want) {
			t.Fatalf("want %q in:\n%s", step.want, screen)
		}
	}
}

func TestTransitBoard(t *testing.T) {
	s := golang.NewSession(nil, string(golang.TransitExample), nil)
	r := golang.NewRenderer(54, false)
	s.Type("city", "Bay")
	s.Type("order", "fare")
	screen := r.Render(s.Result())
	if !strings.Contains(screen, "Bay Point") || !strings.Contains(screen, "West Bay") ||
		strings.Index(screen, "West Bay") > strings.Index(screen, "Bay Point") || strings.Contains(screen, "North Park") {
		t.Fatalf("unexpected filtered departures:\n%s", screen)
	}
	s.Type("city", "South")
	if !strings.Contains(r.Render(s.Result()), "No trains found") {
		t.Fatal("missing empty search state")
	}
	s.Click("clear")
	if !strings.Contains(r.Render(s.Result()), "North Park") || s.State()["$sort"] != "time" {
		t.Fatal("filters were not cleared")
	}
}

func TestIncidentHandoff(t *testing.T) {
	s := golang.NewSession(nil, string(golang.IncidentExample), nil)
	r := golang.NewRenderer(54, false)
	for _, step := range []struct{ action, want string }{
		{"scale", "780 ms"}, {"undo", "220 ms"}, {"check", "96 ms"},
		{"send", "Checkout restored on v2.7"}, {"reset", "870 ms"},
	} {
		s.Click(step.action)
		if screen := r.Render(s.Result()); !strings.Contains(screen, step.want) {
			t.Fatalf("after %s want %q in:\n%s", step.action, step.want, screen)
		}
	}
	if events := s.Events(); len(events) != 1 || events[0].Type != "continue_conversation" || !strings.Contains(events[0].Message, "96 ms") {
		t.Fatalf("unexpected handoff: %+v", events)
	}
}

func TestLunarDescent(t *testing.T) {
	s := golang.NewSession(golang.TerminalLibrary(), string(golang.LanderExample), nil)
	r := golang.NewRenderer(44, false)
	screen := func(want string, buttons string) {
		t.Helper()
		result := s.Result()
		if len(result.Errors) > 0 || len(result.Unresolved) > 0 || result.Incomplete {
			t.Fatalf("invalid flight: %+v", result)
		}
		var ids []string
		for _, item := range golang.Focusables(result.Root) {
			ids = append(ids, item.ID)
		}
		if got := strings.Join(ids, " "); got != buttons {
			t.Errorf("controls = %q, want %q", got, buttons)
		}
		if got := r.Render(result); !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	const all = "coast burn restart"
	screen("68 m", all)
	for _, button := range strings.Fields("coast coast coast burn burn coast burn") {
		s.Click(button)
	}
	screen("Soft landing!", "restart")
	s.Click("restart")
	screen("68 m", all)
	for range 3 {
		s.Click("burn")
	}
	screen("0 / 3", "coast restart")
	for range 7 {
		s.Click("coast")
	}
	screen("Hard landing!", "restart")
}

func TestSolarForecast(t *testing.T) {
	session := golang.NewSession(golang.TerminalLibrary(), string(golang.SolarExample), nil)
	renderer := golang.NewRenderer(52, false)
	check := func(values ...string) {
		t.Helper()
		result := session.Result()
		if len(result.Errors) != 0 {
			t.Fatal(result.Errors)
		}
		screen := renderer.Render(result)
		for _, value := range values {
			if !strings.Contains(screen, value) {
				t.Errorf("missing %q in forecast:\n%s", value, screen)
			}
		}
	}
	check("272 kWh", "42 kW", "68%", "Grid 128")
	session.Click("clouds")
	check("164 kWh", "29 kW", "41%", "Grid 236")
	session.Click("clear")
	check("272 kWh", "42 kW", "68%", "Grid 128")
}

func TestSessionClickTypeAndRun(t *testing.T) {
	lib := golang.TerminalLibrary()

	s := golang.NewSession(lib, "$n = 1\nroot = Stack([bump, go])\nbump = Button(\"Bump\", Action([@Set($n, 5)]))\ngo = Button(\"Go\", @ToAssistant(\"done\"))\n", nil)
	s.Click("bump")
	if got := s.State()["$n"]; got != float64(5) {
		t.Fatalf("after bump $n = %v, want 5", got)
	}
	events := s.Click("go")
	if len(events) != 1 || events[0].Type != "continue_conversation" || events[0].Message != "done" {
		t.Fatalf("go events = %+v, want one continue_conversation done", events)
	}

	s2 := golang.NewSession(lib, "$q = \"\"\nroot = Stack([search, TextContent($q)])\nsearch = Input(\"search\", \"Search\", \"text\", null, $q)\n", nil)
	s2.Type("search", "late")
	if got := s2.State()["$q"]; got != "late" {
		t.Fatalf("after type $q = %v, want late", got)
	}

	src := "root = Stack([c])\nt = Mutation(\"missing_tool\", {})\nc = Button(\"C\", Action([@Run(t), @ToAssistant(\"x\")]))\n"
	s3 := golang.NewSession(lib, src, nil)
	if events := s3.Click("c"); len(events) != 0 {
		t.Fatalf("unregistered run events = %+v, want none", events)
	}
	if calls := s3.ToolCalls(); len(calls) != 0 {
		t.Fatalf("unregistered run calls = %+v, want none", calls)
	}

	s4 := golang.NewSession(lib, src, map[string]golang.ToolFunc{"missing_tool": nil})
	s4.ProvideToolResult("missing_tool", map[string]any{"id": float64(7)})
	events = s4.Click("c")
	if len(events) != 1 || events[0].Message != "x" {
		t.Fatalf("registered run events = %+v, want ToAssistant x", events)
	}
	if calls := s4.ToolCalls(); len(calls) != 1 || calls[0].Tool != "missing_tool" {
		t.Fatalf("registered run calls = %+v, want one missing_tool call", calls)
	}
}

// TestConformanceLevel2 runs the vendored upstream interaction
// fixtures (interactions.json) through Session: type/click/tool
// steps must produce the expected events, $state and tool calls
// (expected values are matched as subsets, like level-1 errors).
func TestConformanceLevel2(t *testing.T) {
	root := "testdata/conformance/1.0"
	libData, err := os.ReadFile(filepath.Join(root, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	lib, err := golang.LoadLibrary(libData)
	if err != nil {
		t.Fatal(err)
	}
	areas, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	passed, failed := 0, 0
	for _, area := range areas {
		if !area.IsDir() {
			continue
		}
		cases, err := os.ReadDir(filepath.Join(root, area.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if !c.IsDir() {
				continue
			}
			dir := filepath.Join(root, area.Name(), c.Name())
			data, err := os.ReadFile(filepath.Join(dir, "interactions.json"))
			if err != nil {
				continue
			}
			name := area.Name() + "/" + c.Name()
			if runInteractionCase(t, dir, lib, data, name) {
				passed++
			} else {
				failed++
			}
		}
	}
	t.Logf("conformance level2: %d passed, %d failed", passed, failed)
	if failed > 0 {
		t.Errorf("conformance level2: %d case(s) failing (see subtests)", failed)
	}
}

func runInteractionCase(t *testing.T, dir string, lib *golang.Library, data []byte, name string) bool {
	t.Helper()
	var fx struct {
		Interactions []map[string]any
		Expected     map[string]any
	}
	raw := map[string]any{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("%s: interactions.json: %v", name, err)
	}
	stepsRaw, _ := raw["interactions"].([]any)
	for _, sraw := range stepsRaw {
		if sm, ok := sraw.(map[string]any); ok {
			fx.Interactions = append(fx.Interactions, sm)
		}
	}
	fx.Expected, _ = raw["expected"].(map[string]any)
	inputData, err := os.ReadFile(filepath.Join(dir, "input.oui"))
	if err != nil {
		t.Fatalf("%s: input.oui: %v", name, err)
	}
	tools := map[string]golang.ToolFunc{}
	for _, step := range fx.Interactions {
		if tool, ok := step["tool"].(string); ok {
			tools[tool] = nil
		}
	}
	s := golang.NewSession(lib, string(inputData), tools)
	for _, step := range fx.Interactions {
		switch {
		case step["tool"] != nil:
			tool, _ := step["tool"].(string)
			s.ProvideToolResult(tool, step["result"])
		case step["click"] != nil:
			target, _ := step["click"].(string)
			s.Click(target)
		case step["type"] != nil:
			pair, _ := step["type"].([]any)
			if len(pair) == 2 {
				field, _ := pair[0].(string)
				s.Type(field, pair[1])
			}
		}
	}
	ok := true
	check := func(what string, expected, actual any) {
		if !subsetMatch(normalizeJSON(expected), normalizeJSON(actual)) {
			t.Errorf("%s %s: got %s, want (subset) %s", name, what, sprintAny(normalizeJSON(actual)), sprintAny(normalizeJSON(expected)))
			ok = false
		}
	}
	if expEvents, has := fx.Expected["events"]; has {
		actual := mustJSONAny(t, s.Events())
		if actual == nil {
			actual = []any{}
		}
		check("events", expEvents, actual)
	}
	if expState, has := fx.Expected["state"]; has {
		check("state", expState, s.State())
	}
	if expCalls, has := fx.Expected["toolCalls"]; has {
		actual := make([]any, 0, len(s.ToolCalls()))
		for _, call := range s.ToolCalls() {
			actual = append(actual, map[string]any{"tool": call.Tool, "args": plainArgs(call.Args)})
		}
		check("toolCalls", expCalls, actual)
	}
	return ok
}

func plainArgs(o *golang.Object) any {
	if o == nil {
		return map[string]any{}
	}
	out := map[string]any{}
	for _, k := range o.Keys() {
		v, _ := o.Get(k)
		out[k] = v
	}
	return out
}

func mustJSONAny(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// subsetMatch reports whether actual matches expected, where maps
// match when every expected key matches (extra actual keys ignored)
// and arrays match elementwise at equal length.
func subsetMatch(expected, actual any) bool {
	switch e := expected.(type) {
	case map[string]any:
		a, ok := actual.(map[string]any)
		if !ok {
			return false
		}
		for k, ev := range e {
			av, present := a[k]
			if !present {
				if ev == nil {
					continue
				}
				return false
			}
			if !subsetMatch(ev, av) {
				return false
			}
		}
		return true
	case []any:
		a, ok := actual.([]any)
		if !ok || len(a) != len(e) {
			return false
		}
		for i := range e {
			if !subsetMatch(e[i], a[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(expected, actual)
	}
}

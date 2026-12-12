package golang

import (
	"encoding/json"
	"sort"
	"strings"
)

// This file implements the interaction runtime: the host half of
// OpenUI Lang's two-way model. A Session owns a Parser plus the live
// $state, form-field values, queued tool results and the events and
// tool calls produced by user interactions (clicks and typing). It is
// the terminal analogue of lang-core's runtime/session handling:
// plans run step by step, @Set/@Reset mutate state and re-evaluate,
// @Run invokes a registered tool (stopping the plan when the tool is
// not registered), and @ToAssistant/@OpenUrl/custom actions become
// Events for the host to act on.

// ToolCall records one host tool invocation made by a Session.
type ToolCall struct {
	Tool string
	Args *Object
}

// Event is one user-visible outcome of an interaction step.
type Event struct {
	Type    string
	Message string // humanFriendlyMessage
	Params  *Object

	// FormName is the enclosing form's name for ToAssistant events
	// fired from form-scoped state, nil for page-level state.
	FormName *string
	// FormState is the typed-field snapshot (nested by form name, or
	// flat at page level), or the $variables a plan set, when the
	// event carries one.
	FormState map[string]any
}

// toMap renders the event in the wire shape: type,
// humanFriendlyMessage, optional params/formName/formState.
func (e Event) toMap() map[string]any {
	m := map[string]any{"type": e.Type, "humanFriendlyMessage": e.Message}
	if e.Params != nil {
		params := map[string]any{}
		for _, k := range e.Params.Keys() {
			v, _ := e.Params.Get(k)
			params[k] = valueToPlain(v)
		}
		m["params"] = params
	}
	if e.FormState != nil {
		m["formState"] = e.FormState
		if e.FormName != nil {
			m["formName"] = *e.FormName
		} else {
			m["formName"] = nil
		}
	}
	return m
}

// MarshalJSON renders the event as its wire map.
func (e Event) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.toMap())
}

type typedField struct {
	value    any
	binding  string
	form     string
	compType string
}

// Session drives one parsed program through user interactions.
type Session struct {
	lib       *Library
	parser    *Parser
	tools     map[string]ToolFunc
	stubTools map[string]ToolFunc
	queued    map[string][]any
	calls     []ToolCall
	events    []Event
	overrides map[string]any
	defaults  map[string]any
	typed     map[string]typedField
	result    *Result

	mutationResults map[string]any
	notifications   sessionExtraState
}

// NewSession parses source against lib and prepares it for
// interactions. tools registers the host tools @Run may invoke and
// Query may call; a nil ToolFunc means recording-only (queued results
// supplied with ProvideToolResult are returned). When lib is nil the
// terminal library is used.
func NewSession(lib *Library, source string, tools map[string]ToolFunc) *Session {
	if lib == nil {
		lib = TerminalLibrary()
	}
	s := &Session{
		lib:             lib,
		tools:           tools,
		queued:          map[string][]any{},
		overrides:       map[string]any{},
		typed:           map[string]typedField{},
		mutationResults: map[string]any{},
	}
	s.stubTools = make(map[string]ToolFunc, len(tools))
	for name, fn := range tools {
		real := fn
		s.stubTools[name] = func(tool string, args *Object) any {
			s.calls = append(s.calls, ToolCall{Tool: tool, Args: args})
			if q := s.queued[tool]; len(q) > 0 {
				v := q[0]
				s.queued[tool] = q[1:]
				return toObjectValue(v)
			}
			if real != nil {
				return real(tool, args)
			}
			return nil
		}
	}
	s.parser = NewParser(lib, WithTools(s.stubTools))
	s.result = s.parser.Feed(source)
	s.defaults = s.result.StateMap()
	return s
}

// ProvideToolResult queues the next result for a tool: the following
// invocation of that tool (initial Query runs included when queued
// before they happen via a rerun) returns it. Queued results also
// invalidate cached Query results for the tool.
func (s *Session) ProvideToolResult(tool string, result any) {
	s.queued[tool] = append(s.queued[tool], result)
	if s.parser.cfg.toolCache != nil {
		prefix := tool + "\x00"
		for k := range s.parser.cfg.toolCache {
			if strings.HasPrefix(k, prefix) {
				delete(s.parser.cfg.toolCache, k)
			}
		}
	}
}

// Result returns the current evaluated result.
func (s *Session) Result() *Result { return s.result }

// State returns the current $variable values.
func (s *Session) State() map[string]any { return s.result.StateMap() }

// Events returns every event produced so far, in order.
func (s *Session) Events() []Event { return append([]Event(nil), s.events...) }

// ToolCalls returns every recorded tool invocation, in order.
func (s *Session) ToolCalls() []ToolCall { return append([]ToolCall(nil), s.calls...) }

// MutationResult returns the stored result of a @Run mutation.
func (s *Session) MutationResult(stmt string) (any, bool) {
	v, ok := s.mutationResults[stmt]
	return v, ok
}

// Type enters value into the input named inputName. A two-way bound
// input updates its $variable and re-evaluates (rerunning queries
// whose arguments changed); an unbound input records a form field.
func (s *Session) Type(inputName string, value any) *Result {
	// Interactions address inputs by statement name (the fixture
	// convention); resolve that to the input's name prop, falling
	// back to a direct name-prop match.
	target := inputName
	if el := s.elementFor(inputName); el != nil && el.String("name") != "" {
		target = el.String("name")
	}
	el, form := s.findInput(target)
	if el == nil {
		el = s.elementFor(inputName)
		if el == nil {
			return s.result
		}
		form = s.formOf(el)
	}
	return s.editField(el, target, form, value)
}

func (s *Session) editField(el *Element, target, form string, value any) *Result {
	field := typedField{value: value, form: form, compType: strings.ToLower(el.Type)}
	if b, ok := fieldProp(el).(*Binding); ok && b != nil {
		field.binding = b.Name
		s.setState(b.Name, value)
	} else {
		s.result = s.parser.Feed("")
	}
	if target != "" && el.Type != "Tabs" {
		s.typed[target] = field
	}
	s.notifyNewEvents()
	return s.result
}

// Keep edited fields in sync with actions and other controls sharing
// their binding, including the values submitted in form events.
func (s *Session) setState(name string, value any) {
	s.overrides[name] = value
	for key, field := range s.typed {
		if field.binding != "" && field.binding == name {
			field.value = value
			s.typed[key] = field
		}
	}
	s.result = s.parser.SetState(name, value)
}

// Click runs the action plan of the statement named stmtName (a
// Button statement or a statement holding a plan) and returns the
// events it produced. A @Run step whose tool is not registered stops
// the plan, mirroring the reference runtime.
func (s *Session) Click(stmtName string) []Event {
	plan, el := s.planFor(stmtName)
	return s.runPlan(plan, el)
}

func (s *Session) runPlan(plan *Plan, el *Element) []Event {
	start := len(s.events)
	if plan == nil {
		return nil
	}
	btnForm := ""
	if el != nil {
		btnForm = s.formOf(el)
	}
	setInPlan := map[string]bool{}
	for _, step := range plan.Steps {
		switch step.Name {
		case "Set":
			if len(step.Args) < 2 {
				continue
			}
			varName, _ := step.Args[0].(string)
			setInPlan[varName] = true
			s.setState(varName, step.Args[1])
		case "Reset":
			for _, a := range step.Args {
				varName, _ := a.(string)
				if d, ok := s.defaults[varName]; ok {
					s.setState(varName, d)
				}
			}
		case "Run":
			if len(step.Args) == 0 {
				continue
			}
			name, _ := step.Args[0].(string)
			if !s.runStatement(name) {
				s.notifyNewEvents()
				return s.events[start:]
			}
		case "ToAssistant":
			msg := ""
			if len(step.Args) > 0 {
				msg, _ = step.Args[0].(string)
			}
			ev := Event{Type: "continue_conversation", Message: msg}
			if len(step.Args) > 1 {
				p := NewObject()
				p.Set("context", step.Args[1])
				ev.Params = p
			}
			s.attachFormState(&ev, btnForm, setInPlan)
			s.events = append(s.events, ev)
		case "OpenUrl":
			url := ""
			if len(step.Args) > 0 {
				url, _ = step.Args[0].(string)
			}
			p := NewObject()
			p.Set("url", url)
			s.events = append(s.events, Event{Type: "open_url", Params: p})
		case "":
			continue
		default:
			p := NewObject()
			names := s.actionParamNames(step.Name, len(step.Args))
			for i, a := range step.Args {
				p.Set(names[i], a)
			}
			s.events = append(s.events, Event{Type: step.Name, Params: p})
		}
	}
	s.result = s.parser.Feed("")
	s.notifyNewEvents()
	return s.events[start:]
}

func (s *Session) attachFormState(ev *Event, btnForm string, setInPlan map[string]bool) {
	if len(s.typed) > 0 {
		if btnForm != "" {
			inner := map[string]any{}
			for name, f := range s.typed {
				if f.form == btnForm {
					inner[name] = map[string]any{"value": f.value, "componentType": f.compType}
				}
			}
			if len(inner) > 0 {
				ev.FormState = map[string]any{btnForm: inner}
				form := btnForm
				ev.FormName = &form
				return
			}
		} else {
			flat := map[string]any{}
			for name, f := range s.typed {
				if f.form == "" {
					flat[name] = map[string]any{"value": f.value, "componentType": f.compType}
				}
			}
			if len(flat) > 0 {
				ev.FormState = flat
				return
			}
		}
	}
	if len(setInPlan) > 0 {
		fs := map[string]any{}
		for varName := range setInPlan {
			fs[varName] = s.overrides[varName]
		}
		ev.FormState = fs
	}
}

// runStatement executes a @Run target. It reports false when the tool
// is not registered, which stops the calling plan.
func (s *Session) runStatement(stmtName string) bool {
	st := s.parser.stmts[stmtName]
	if st == nil || len(st.expr.kids) == 0 {
		return false
	}
	ev := s.seededEvaluator()
	tool := jsString(ev.eval(st.expr.kids[0], false))
	fn, registered := s.tools[tool]
	if !registered {
		return false
	}
	var argObj *Object
	if len(st.expr.kids) > 1 {
		if o, ok := ev.eval(st.expr.kids[1], false).(*Object); ok {
			argObj = o
		}
	}
	if argObj == nil {
		argObj = NewObject()
	}
	if st.kind == stmtQuery {
		// Queries normally run through evaluation (and record via
		// the stub, cached by arguments); prime the cache so the
		// next evaluation reuses this invocation's result.
		result := s.invokeTool(tool, fn, argObj)
		if s.parser.cfg.toolCache == nil {
			s.parser.cfg.toolCache = map[string]any{}
		}
		key := tool + "\x00" + jsonText(plainDeep(argObj))
		s.parser.cfg.toolCache[key] = result
		return true
	}
	s.calls = append(s.calls, ToolCall{Tool: tool, Args: argObj})
	var result any
	if q := s.queued[tool]; len(q) > 0 {
		result = toObjectValue(q[0])
		s.queued[tool] = q[1:]
	} else if fn != nil {
		result, _ = callTool(fn, tool, argObj)
	}
	s.mutationResults[stmtName] = result
	return true
}

func (s *Session) invokeTool(tool string, fn ToolFunc, args *Object) any {
	s.calls = append(s.calls, ToolCall{Tool: tool, Args: args})
	if q := s.queued[tool]; len(q) > 0 {
		v := q[0]
		s.queued[tool] = q[1:]
		return toObjectValue(v)
	}
	if fn != nil {
		result, err := callTool(fn, tool, args)
		if err == nil {
			return result
		}
	}
	return nil
}

func (s *Session) actionParamNames(action string, n int) []string {
	names := make([]string, 0, n)
	if s.lib != nil {
		if sig := s.lib.Actions[action]; sig != nil {
			for _, p := range sig.Params {
				names = append(names, p.Name)
			}
			if len(names) == 0 && sig.Signature != "" {
				if i := strings.Index(sig.Signature, "("); i >= 0 {
					if j := strings.Index(sig.Signature[i:], ")"); j > 0 {
						inner := sig.Signature[i+1 : i+j]
						for _, part := range strings.Split(inner, ",") {
							part = strings.TrimSpace(part)
							if part == "" {
								continue
							}
							if k := strings.Index(part, ":"); k > 0 {
								part = strings.TrimSpace(part[:k])
							}
							part = strings.TrimSuffix(part, "*")
							names = append(names, part)
						}
					}
				}
			}
		}
	}
	for len(names) < n {
		names = append(names, "arg"+string(rune('0'+len(names))))
	}
	return names[:n]
}

// planFor evaluates the named statement and returns its action plan
// plus the element it produced, when it is a component.
func (s *Session) planFor(stmtName string) (*Plan, *Element) {
	ev := s.seededEvaluator()
	if ev.prog.get(stmtName) == nil {
		return nil, nil
	}
	v := ev.ref(stmtName)
	if p, ok := v.(*Plan); ok {
		return p, nil
	}
	if el, ok := v.(*Element); ok && el != nil {
		if plan, ok := el.Get("action").(*Plan); ok {
			return plan, el
		}
	}
	return nil, nil
}

// seededEvaluator builds an evaluator over the session's current
// program with $state seeded from declared defaults plus host
// overrides, mirroring evaluateProgram's seeding.
func (s *Session) seededEvaluator() *evaluator {
	prog, _, _ := s.parser.read(true)
	if prog == nil {
		prog = newProgram(nil, 0)
	}
	cfg := &s.parser.cfg
	e := &evaluator{
		lib:       s.lib,
		prog:      prog,
		cfg:       cfg,
		streaming: false,
		visiting:  map[string]bool{},
		memo:      map[string]any{},
		seenUnres: map[string]bool{},
		seenErrs:  map[errorKey]bool{},
		dynMemo:   map[string]bool{},
		state:     map[string]any{},
		reading:   -1,
	}
	e.flag = e.report
	declared := &oMap{}
	e.defaults = declared
	prog.each(func(st *statement) {
		if st.kind != stmtState {
			return
		}
		e.current = st.name
		declared.set(st.name, plainDeep(e.stateDefault(st.expr)))
	})
	prog.each(func(st *statement) {
		for _, expr := range statementExprs(st) {
			walkStates(expr, func(ref string) {
				if !declared.has(ref) {
					declared.set(ref, nil)
				}
			})
		}
	})
	e.defaults = nil
	for _, name := range declared.keys {
		e.state[name] = declared.get(name)
	}
	for name, v := range cfg.state {
		e.state[name] = v
	}
	return e
}

func walkTree(e *Element, form string, visit func(*Element, string)) {
	if e == nil {
		return
	}
	if e.Type == "Form" {
		if n := e.String("name"); n != "" {
			form = n
		}
	}
	visit(e, form)
	if e.Props == nil {
		return
	}
	for _, k := range e.Props.Keys() {
		for _, c := range e.Elements(k) {
			walkTree(c, form, visit)
		}
	}
}

func (s *Session) findInput(name string) (*Element, string) {
	var found *Element
	foundForm := ""
	walkTree(s.result.Root, "", func(e *Element, form string) {
		if found != nil {
			return
		}
		if (e.Type == "Input" || e.Type == "TextArea" || e.Type == "Select" || isGroupType(e.Type)) && e.String("name") == name {
			found = e
			foundForm = form
		}
	})
	return found, foundForm
}

func (s *Session) formOf(target *Element) string {
	found := ""
	exact := false
	key := shallowKey(target)
	walkTree(s.result.Root, "", func(e *Element, form string) {
		if e == target {
			found = form
			exact = true
		} else if !exact && shallowKey(e) == key {
			found = form
		}
	})
	return found
}

// shallowKey identifies an element across evaluations (seeded
// evaluators produce distinct instances): type plus its label,
// name or title prop.
func shallowKey(e *Element) string {
	if e == nil {
		return ""
	}
	id := e.String("label")
	if id == "" {
		id = e.String("name")
	}
	if id == "" {
		id = e.String("title")
	}
	return e.Type + "\x00" + id
}

// elementFor evaluates a statement by name and returns its element,
// when the statement holds a component.
func (s *Session) elementFor(stmtName string) *Element {
	ev := s.seededEvaluator()
	if ev.prog.get(stmtName) == nil {
		return nil
	}
	if el, ok := ev.ref(stmtName).(*Element); ok {
		return el
	}
	return nil
}

// valueToPlain converts engine values to plain Go maps/slices for
// wire shapes, recursing into Objects.
func valueToPlain(v any) any {
	switch t := v.(type) {
	case *Object:
		out := map[string]any{}
		for _, k := range t.Keys() {
			val, _ := t.Get(k)
			out[k] = valueToPlain(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = valueToPlain(item)
		}
		return out
	default:
		return plainDeep(v)
	}
}

// toObjectValue converts generic decoded JSON-like values into the
// engine's Object representation, recursively.
func toObjectValue(v any) any {
	switch t := v.(type) {
	case nil, string, bool, float64, int, *Object, *Element:
		return v
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := NewObject()
		for _, k := range keys {
			o.Set(k, toObjectValue(t[k]))
		}
		return o
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = toObjectValue(item)
		}
		return out
	default:
		return v
	}
}

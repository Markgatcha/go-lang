package golang

import (
	"encoding/json"
	"sort"
	"strconv"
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

type fieldKey struct {
	form, name string
	path       string
	occurrence int
}

type typedField struct {
	value    any
	binding  string
	compType string
	password bool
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
	typed     map[fieldKey]typedField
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
		typed:           map[fieldKey]typedField{},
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
	// Prefer a statement ID to a name shared by several forms.
	el := s.findInput(inputName)
	if el == nil {
		el = s.elementFor(inputName)
		if el == nil {
			return s.result
		}
	}
	return s.editField(el, value)
}

func (s *Session) editField(el *Element, value any) *Result {
	key := s.keyOf(el)
	field := typedField{value: value, compType: strings.ToLower(el.Type), password: passwordInput(el)}
	if b, ok := fieldProp(el).(*Binding); ok && b != nil {
		field.binding = b.Name
		if key.name != "" {
			s.typed[key] = field
		}
		s.setState(b.Name, value)
	} else {
		s.typed[key] = field
		s.updateResult(s.parser.Feed(""))
	}
	s.notifyNewEvents()
	return s.result
}

// Reapply local edits to the freshly evaluated tree so hosts see the
// same values as the interactive renderer. Bindings belong to the parser.
func (s *Session) updateResult(result *Result) {
	s.result = result
	for _, field := range s.typed {
		if field.binding != "" {
			continue
		}
		walkFields(result.Root, nil, s.restoreEdit)
		return
	}
}

func (s *Session) restoreEdit(el *Element, key fieldKey, _ bool) {
	edit, ok := s.typed[key]
	if !ok || !isInputField(el.Type) {
		return
	}
	// A conditional can reuse the same form and name for a different
	// field. Never transfer an edit into or out of a password input.
	if !edit.matches(el) {
		delete(s.typed, key)
		return
	}
	if edit.binding != "" {
		return
	}
	value := edit.value
	if passwordInput(el) {
		// Keep the unmasked edit private to the form, outside snapshots.
		value = strings.Repeat("•", len([]rune(anyTextOf(value))))
	}
	// Statement aliases may share their original props.
	el.Props = el.Props.clone()
	el.Props.Set(fieldPropName(el), value)
}

func (field typedField) matches(el *Element) bool {
	binding := ""
	if b, ok := fieldProp(el).(*Binding); ok && b != nil {
		binding = b.Name
	}
	return field.binding == binding && strings.EqualFold(el.Type, field.compType) && field.password == passwordInput(el)
}

func passwordInput(el *Element) bool {
	return el.Type == "Input" && strings.EqualFold(strings.TrimSpace(el.String("type")), "password")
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
	s.updateResult(s.parser.SetState(name, value))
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
		btnForm = s.keyOf(el).form
	}
	// A submit action can close or replace its own form before it
	// emits the event. Capture the fields the user submitted first.
	var submitted map[string]typedField
	if len(s.typed) > 0 {
		for _, step := range plan.Steps {
			if step.Name == "ToAssistant" {
				submitted = s.formFields(btnForm)
				break
			}
		}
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
			s.attachFormState(&ev, btnForm, submitted, setInPlan)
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
	s.updateResult(s.parser.Feed(""))
	s.notifyNewEvents()
	return s.events[start:]
}

func (s *Session) formFields(btnForm string) map[string]typedField {
	// A visible field shadows any hidden namesake across the entire
	// form, even if the visible field hasn't been edited yet.
	fields := map[string]typedField{}
	visible := map[string]bool{}
	walkFields(s.result.Root, &Renderer{state: s.State()}, func(el *Element, key fieldKey, hidden bool) {
		if key.form != btnForm || key.name == "" || !isInputField(el.Type) {
			return
		}
		if hidden && visible[key.name] {
			return
		}
		if !hidden && !visible[key.name] {
			delete(fields, key.name)
			visible[key.name] = true
		}
		if f, ok := s.typed[key]; ok && f.matches(el) {
			fields[key.name] = f
		}
	})
	return fields
}

func (s *Session) attachFormState(ev *Event, btnForm string, submitted map[string]typedField, setInPlan map[string]bool) {
	if len(submitted) > 0 {
		fields := make(map[string]any, len(submitted))
		for name, field := range submitted {
			// Earlier Set and Reset steps may have updated a binding.
			if field.binding != "" {
				field.value = s.overrides[field.binding]
			}
			fields[name] = map[string]any{"value": field.value, "componentType": field.compType}
		}
		ev.FormState = fields
		if btnForm != "" {
			ev.FormName = &btnForm
			ev.FormState = map[string]any{btnForm: fields}
		}
		return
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

// A statement or tab panel anchors its own subtree. Named inputs keep
// their identity when siblings move. Only anonymous controls and inline
// tab sets need their structural position within that subtree.
func walkTree(root *Element, state *Renderer, visit func(*Element, fieldKey, bool)) {
	// Reuse the relative path buffer between siblings. Only inline
	// elements need to retain a copy for their key.
	var walk func(any, fieldKey, []byte, bool)
	walk = func(value any, scope fieldKey, path []byte, hidden bool) {
		switch v := value.(type) {
		case *Element:
			if v == nil {
				return
			}
			if v.Type == "Form" && v.String("name") != "" {
				scope.form = v.String("name")
			}
			if v.ID != "" {
				scope.path = v.ID
				path = path[len(path):]
			}
			// A TabItem statement can render a different panel when
			// its value changes. Qualify both named and inline panels.
			if v.Type == "TabItem" {
				scope.path += ":" + strconv.Quote(v.String("value"))
			}
			key := scope
			if v.Type == "Tabs" || v.String("name") == "" {
				key.path += string(path)
			}
			visit(v, key, hidden)
			if v.Type == "Tabs" {
				items := v.Elements("items")
				active := -1
				if state != nil {
					active = activeTab(items, state.anyText(v.Get("value")))
				}
				for i, item := range items {
					walk(item, key, path[len(path):], hidden || i != active)
				}
				return
			}
			walk(v.Props, scope, path, hidden)
		case []any:
			for i, child := range v {
				switch child.(type) {
				case *Element, []any, *Object:
					slot := strconv.AppendInt(append(path, '['), int64(i), 10)
					walk(child, scope, append(slot, ']'), hidden)
				}
			}
		case *Object:
			for name, child := range v.All() {
				switch child.(type) {
				case *Element, []any, *Object:
					slot := strconv.AppendQuote(append(path, '.'), name)
					walk(child, scope, slot, hidden)
				}
			}
		}
	}
	var buf [128]byte
	walk(root, fieldKey{}, buf[:0], false)
}

// DatePicker is editable through Session.Type even though it has no
// terminal keyboard handler. Buttons can receive focus but never edits.
func isInputField(typ string) bool {
	switch typ {
	case "Input", "TextArea", "DatePicker", "Select", "Slider", "Tabs":
		return true
	}
	return isGroupType(typ)
}

func (s *Session) findInput(name string) *Element {
	var byID, byName, fallback *Element
	var firstForm string
	walkTree(s.result.Root, &Renderer{state: s.State()}, func(e *Element, scope fieldKey, hidden bool) {
		if !isInputField(e.Type) {
			return
		}
		if e.ID == name {
			byID = e
		}
		if e.String("name") == name {
			// Name lookup belongs to the first matching form. Only
			// prefer visible panels within that same form.
			if fallback == nil {
				fallback = e
				firstForm = scope.form
			}
			if !hidden && byName == nil && scope.form == firstForm {
				byName = e
			}
		}
	})
	if byID != nil {
		return byID
	}
	if byName != nil {
		return byName
	}
	return fallback
}

func walkFields(root *Element, state *Renderer, visit func(*Element, fieldKey, bool)) {
	// Distinguish repeated inline fields within the same form and
	// panel. Unrelated names and non-input controls do not count.
	occurrences := make(map[fieldKey]int)
	walkTree(root, state, func(e *Element, key fieldKey, hidden bool) {
		if !isInputField(e.Type) && e.Type != "Button" && e.Type != "IconButton" {
			return
		}
		// A tab selection belongs to the snapshot, not the submission.
		if e.Type != "Tabs" {
			key.name = fieldName(e)
		}
		if e.ID == "" && key.name != "" && isInputField(e.Type) {
			n := occurrences[key]
			occurrences[key] = n + 1
			key.occurrence = n
		}
		visit(e, key, hidden)
	})
}

func (s *Session) keyOf(target *Element) fieldKey {
	found := fieldKey{name: fieldName(target)}
	walkFields(s.result.Root, nil, func(e *Element, key fieldKey, _ bool) {
		if e == target || (target.ID != "" && e.ID == target.ID) {
			found = key
		}
	})
	return found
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

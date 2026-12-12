package golang

import "fmt"

// Calls (language.md, sections 3.5, 6 and 8): a component call becomes an
// element with named props, checked against the library; a library function
// runs; an action call becomes a plan.

// component evaluates a call to a library component. Positional arguments
// map to the component's props in schema key order. In a value position
// each prop is validated and a component with a required prop that is
// missing, null or invalid is dropped; inside a computation nothing is
// checked and every argument is kept as it comes.
func (e *evaluator) component(n *node, valPos bool) any {
	def := e.lib.Component(n.name)
	count := min(len(n.kids), len(def.Props))
	el := &Element{Type: n.name, Props: newObjectCap(count)}
	if !valPos {
		for i := 0; i < count; i++ {
			el.Props.Set(def.Props[i].Name, e.eval(n.kids[i], true))
		}
		return el
	}
	dropped := false
	for i := 0; i < count; i++ {
		p := &def.Props[i]
		var next any
		if p.Bindable && n.kids[i].kind == nState {
			next = &Binding{Name: n.kids[i].name}
		} else {
			next = e.eval(n.kids[i], true)
			if p.Schema != nil {
				next = e.validate(next, p.Schema, n.name, "/"+p.Name)
			}
		}
		if next == invalid {
			if next = resolveInvalid(p.Required, p.Default, p.HasDefault); next == invalid {
				dropped = true
				continue
			}
		}
		if next != absent {
			el.Props.Set(p.Name, next)
		}
	}
	if len(n.kids) > len(def.Props) {
		e.report(issue{code: errExcessArgs, component: n.name, declared: len(def.Props), got: len(n.kids)})
	}
	for i := range def.Props {
		p := &def.Props[i]
		if !p.Required {
			continue
		}
		v, present := el.Props.Get(p.Name)
		if present && !isNullish(v) {
			continue
		}
		if p.HasDefault {
			el.Props.Set(p.Name, p.Default)
			continue
		}
		code := errMissingRequired
		if present {
			code = errNullRequired
		}
		e.report(issue{code: code, component: n.name, path: "/" + p.Name, params: def.Props})
		return none
	}
	if dropped {
		return none
	}
	return el
}

// function evaluates a call to a library function. Literal arguments are
// checked while parsing; the rest is checked when the call runs. An invalid
// call is null.
func (e *evaluator) function(n *node) any {
	sig := e.lib.Functions[n.name]
	omit, ok := e.checkLiteralArgs(n, sig, false)
	if !ok {
		return none
	}
	return nullIfNone(e.runFunction(n, sig, omit))
}

// runFunction calls the host's implementation with the arguments keyed by
// parameter name, and checks what it returns.
func (e *evaluator) runFunction(n *node, sig *Signature, omit []bool) any {
	args, miss := e.callObject(n, sig, omit)
	if miss {
		return nil // a required argument that is null at run time: null, no error
	}
	fn := e.cfg.functions[n.name]
	if fn == nil {
		// Declared but not implemented by the host: its arguments stand in,
		// as an element a renderer can show a diagnostic for.
		el := &Element{Type: n.name, Props: args}
		return el
	}
	if _, ok := e.checkValue(args, sig, "", false); !ok {
		return nil
	}
	result, err := callHost(fn, args)
	if err != nil {
		e.thrown(n.name, err.Error())
		return nil
	}
	if sig.Returns == nil {
		return result
	}
	checked, ok := e.checkValue(result, sig, "/returns", false)
	if !ok {
		return nil
	}
	return checked
}

// callHost runs a host function, turning a panic into an error.
func callHost(fn Function, args *Object) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return fn(args), nil
}

// customAction evaluates a call to a library action: a plan of one step
// carrying the arguments in the key order of its parameters. Any invalid
// argument, even an optional one with a default, makes the plan empty: an
// action never runs with a value the model did not write.
func (e *evaluator) customAction(n *node) any {
	sig := e.lib.Actions[n.name]
	omit, ok := e.checkLiteralArgs(n, sig, true)
	if !ok {
		return &Plan{}
	}
	args, miss := e.callObject(n, sig, omit)
	if miss {
		return &Plan{}
	}
	if _, ok := e.checkValue(args, sig, "", true); !ok {
		return &Plan{}
	}
	values := make([]any, len(sig.Params))
	for i := range sig.Params {
		v, _ := args.Get(sig.Params[i].Name)
		values[i] = v
	}
	return &Plan{Steps: []Step{{Name: n.name, Args: values}}}
}

// checkLiteralArgs checks the literal arguments of a library call while
// parsing. It returns the positions left out (an optional literal that
// failed and has no default) and whether the call is valid.
func (e *evaluator) checkLiteralArgs(n *node, sig *Signature, action bool) ([]bool, bool) {
	if len(n.kids) > len(sig.Params) {
		e.report(issue{code: errExcessArgs, component: n.name, declared: len(sig.Params), got: len(n.kids)})
	}
	var omit []bool
	bad := false
	errorsBefore := len(e.errs)
	fail := func(i int) {
		if omit == nil {
			omit = make([]bool, len(sig.Params))
		}
		omit[i] = true
	}
	for i := range sig.Params {
		p := &sig.Params[i]
		if i >= len(n.kids) {
			if p.Required && !p.HasDefault {
				e.report(issue{code: errMissingRequired, component: n.name, path: "/" + p.Name, params: sig.Params})
				bad = true
			}
			continue
		}
		lit, isLit := literalOf(n.kids[i])
		if !isLit {
			continue // known at run time
		}
		if lit == nil {
			if !p.Required || p.HasDefault {
				continue
			}
			e.report(issue{code: errNullRequired, component: n.name, path: "/" + p.Name, params: sig.Params})
			bad = true
			continue
		}
		next := e.validate(lit, p.Schema, n.name, "/"+p.Name)
		if next == invalid {
			if next = resolveInvalid(p.Required, p.Default, p.HasDefault); next == invalid {
				bad = true
			} else if next == absent {
				fail(i)
			}
		}
	}
	if action && len(e.errs) > errorsBefore {
		bad = true
	}
	return omit, !bad
}

// callObject evaluates the arguments of a library call into an object
// keyed by parameter name. An explicit null for an optional parameter is
// left out, so the default applies. miss reports a required parameter that
// is null with no default to fall back on.
func (e *evaluator) callObject(n *node, sig *Signature, omit []bool) (*Object, bool) {
	obj := newObjectCap(len(sig.Params))
	miss := false
	for i := range sig.Params {
		p := &sig.Params[i]
		if omit != nil && omit[i] {
			continue
		}
		var v any
		if i < len(n.kids) {
			v = plain(e.eval(n.kids[i], false))
		}
		if v == nil && !p.Required {
			continue
		}
		if v == nil && p.Required && !p.HasDefault {
			miss = true
		}
		obj.Set(p.Name, v)
	}
	return obj, miss
}

// checkValue validates evaluated arguments (path "") or a returned value
// ("/returns") against a library call's schemas. Problems are runtime
// errors worded "@Name: ...". It returns the cleaned value, and false when
// it is unusable: invalid outright, or, with strict set, reported at all.
func (e *evaluator) checkValue(value any, sig *Signature, path string, strict bool) (any, bool) {
	saved, savedStreaming, savedCall := e.flag, e.streaming, e.callName
	e.flag, e.streaming, e.callName = e.runtimeFlag, false, sig.Name
	before := len(e.errs)
	var next any
	if path == "" {
		next = e.validateObject(value, sig.object(), sig.Name, "")
	} else {
		next = e.validate(value, sig.Returns, sig.Name, path)
	}
	ok := next != invalid && !(strict && len(e.errs) > before)
	e.flag, e.streaming, e.callName = saved, savedStreaming, savedCall
	return next, ok
}

// runtimeFlag reports a validation problem as a runtime error.
func (e *evaluator) runtimeFlag(in issue) { e.runtimeError(in) }

// object returns the schema that checks a call's arguments as one object.
// It is built once per signature.
func (s *Signature) object() *Schema {
	if s.obj == nil {
		obj := &Schema{kind: schemaObject}
		for _, p := range s.Params {
			obj.fields = append(obj.fields, field{
				name: p.Name, schema: p.Schema, required: p.Required,
				def: p.Default, hasDefault: p.HasDefault,
			})
		}
		s.obj = obj
	}
	return s.obj
}

// actionPlan evaluates Action([...]): the plans it lists, flattened into
// one. Anything that is not a plan is left out.
func (e *evaluator) actionPlan(n *node) any {
	if len(n.kids) == 0 {
		return &Plan{}
	}
	list, _ := plain(e.eval(n.kids[0], false)).([]any)
	var steps []Step
	for _, v := range list {
		if plan, ok := v.(*Plan); ok {
			steps = append(steps, plan.Steps...)
		}
	}
	return &Plan{Steps: steps}
}

// step evaluates a built-in action call: a plan of one step, or an empty
// plan when the step cannot work.
func (e *evaluator) step(n *node) any {
	switch n.name {
	case "Set":
		if len(n.kids) < 2 || n.kids[0].kind != nState {
			return &Plan{}
		}
		return &Plan{Steps: []Step{{Name: "Set", Args: []any{n.kids[0].name, plain(e.eval(n.kids[1], false))}}}}
	case "Reset":
		var targets []any
		for _, k := range n.kids {
			if k.kind == nState {
				targets = append(targets, k.name)
			}
		}
		if len(targets) == 0 {
			return &Plan{}
		}
		return &Plan{Steps: []Step{{Name: "Reset", Args: targets}}}
	case "Run":
		if len(n.kids) == 0 || n.kids[0].kind != nRef {
			return &Plan{}
		}
		name := n.kids[0].name
		st := e.prog.get(name)
		if st == nil {
			e.addUnresolved(name)
			return &Plan{}
		}
		if st.kind != stmtQuery && st.kind != stmtMutation {
			return &Plan{}
		}
		return &Plan{Steps: []Step{{Name: "Run", Args: []any{name}}}}
	case "ToAssistant":
		if len(n.kids) == 0 {
			return &Plan{Steps: []Step{{Name: "ToAssistant", Args: []any{""}}}}
		}
		args := []any{jsString(e.eval(n.kids[0], false))}
		if len(n.kids) > 1 {
			if context := plain(e.eval(n.kids[1], false)); context != nil {
				args = append(args, context)
			}
		}
		return &Plan{Steps: []Step{{Name: "ToAssistant", Args: args}}}
	case "OpenUrl":
		var url string
		if len(n.kids) > 0 {
			url = jsString(e.eval(n.kids[0], false))
		}
		return &Plan{Steps: []Step{{Name: "OpenUrl", Args: []any{url}}}}
	}
	return &Plan{}
}

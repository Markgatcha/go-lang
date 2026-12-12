package golang

import (
	"io"
	"math"
	"sort"
	"strings"
)

// evaluator evaluates one parsed program against a library. It resolves
// the entry, follows references, runs expressions and built-ins, checks
// every component call against the library's schema, and collects the
// errors, unresolved references and orphans of language.md, section 8.
//
// One evaluator produces one Result and is not used again.
type evaluator struct {
	lib  *Library
	prog *program
	cfg  *evalConfig

	// streaming is set while the program may still grow: checks that must
	// wait for its end (enums, required keys of data) are skipped.
	streaming bool

	// current is the statement whose expression is being evaluated; the
	// errors found in it are reported against it.
	current string
	// visiting is the chain of statements being resolved, for cycles.
	visiting map[string]bool
	// memo holds the values of statements that do not depend on the path
	// taken to them.
	memo map[string]any
	// bindings are the @Each loop variables in scope.
	bindings map[string]any
	// defaults is non-nil while a state declaration's default is
	// evaluated: $variables then read the defaults declared before it.
	defaults *oMap

	// state is what $variables read: the declared defaults, or the host's
	// live values.
	state map[string]any

	// flag receives validation problems: as parser errors, or, while a
	// library call runs, as runtime errors.
	flag     func(issue)
	callName string

	// reading is the position in reads of the query whose arguments are
	// being evaluated, or -1; reads lists, per query, the other queries
	// those arguments read.
	reading int
	reads   [][]string

	reached    map[string]bool
	unresolved []string
	seenUnres  map[string]bool
	errs       []Error
	seenErrs   map[errorKey]bool
	dynMemo    map[string]bool
}

// evalConfig carries what evaluation needs from the host.
type evalConfig struct {
	// trace, when set, receives per-Feed diagnostics (see WithTrace).
	trace io.Writer
	state map[string]any
	// functions are the library's functions, by name.
	functions map[string]Function
	tools     map[string]ToolFunc
	toolCache map[string]any
}

// program is a parsed response: its completed statements by name in the
// order the names first appeared, and the pending tail laid over them.
type program struct {
	stmts map[string]*statement
	order []string
	// pending are the statements of the half-received tail.
	pending      map[string]*statement
	pendingOrder []string
	// trailingState is a $name the text ends on, which may still grow.
	trailingState string
	// count is how many statements were read, repeated names included.
	count int
}

func (p *program) get(name string) *statement {
	if s, ok := p.pending[name]; ok {
		return s
	}
	return p.stmts[name]
}

// each visits every statement, in the order the names first appeared.
func (p *program) each(fn func(*statement)) {
	for _, name := range p.order {
		fn(p.stmts[name])
	}
	for _, name := range p.pendingOrder {
		if _, ok := p.stmts[name]; !ok {
			fn(p.pending[name])
		}
	}
}

// Function is the implementation of a library's custom @function. It
// receives the arguments keyed by the function's parameter names and
// returns the result, which the function's `returns` schema checks.
type Function func(args *Object) any

// errorKey identifies an error that is reported once however often the
// expression that raised it is evaluated.
type errorKey struct {
	code, statement, component, path string
}

func evaluateProgram(prog *program, lib *Library, cfg *evalConfig, incomplete bool) *Result {
	e := &evaluator{
		lib:       lib,
		prog:      prog,
		cfg:       cfg,
		streaming: incomplete,
		visiting:  map[string]bool{},
		memo:      map[string]any{},
		reached:   map[string]bool{},
		seenUnres: map[string]bool{},
		seenErrs:  map[errorKey]bool{},
		dynMemo:   map[string]bool{},
		state:     map[string]any{},
		reading:   -1,
	}
	e.flag = e.report
	res := &Result{Statements: prog.count, Incomplete: incomplete}

	// State first: defaults evaluate in declaration order, and every
	// expression that follows reads the result.
	declared := &oMap{}
	e.defaults = declared
	prog.each(func(st *statement) {
		if st.kind != stmtState {
			return
		}
		e.current = st.name
		declared.set(st.name, plainDeep(e.stateDefault(st.expr)))
	})
	// A $name the program uses without declaring it is declared with the
	// default null.
	prog.each(func(st *statement) {
		for _, expr := range statementExprs(st) {
			walkStates(expr, func(ref string) {
				if ref == prog.trailingState && st.pending {
					return
				}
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
	for _, name := range declared.keys {
		v := declared.get(name)
		if cur, ok := e.state[name]; ok {
			v = cur
		}
		res.State = append(res.State, StateVar{Name: name, Value: v})
	}

	// Queries and mutations: their arguments are evaluated here so the
	// statements they reference count as reached, and to see which other
	// queries they read.
	e.reads = make([][]string, 0, 4)
	for _, name := range prog.order {
		st := prog.stmts[name]
		if st.kind != stmtQuery && st.kind != stmtMutation {
			continue
		}
		e.current = name
		q := Query{ID: name, Mutation: st.kind == stmtMutation}
		e.reading = len(e.reads)
		e.reads = append(e.reads, nil)
		kids := st.expr.kids
		if len(kids) > 0 {
			q.Tool = jsString(e.eval(kids[0], false))
			if len(kids) > 1 {
				e.eval(kids[1], false)
				q.args = kids[1]
			}
			if len(kids) > 2 && !q.Mutation {
				q.defaults = kids[2]
			}
			e.reading = -1
		}
		res.Queries = append(res.Queries, q)
	}
	for _, cycle := range queryCycles(res.Queries, e.reads) {
		e.current = cycle[0]
		e.report(issue{code: errQueryCycle, component: callQuery, cycle: cycle})
	}

	// The entry, then everything it reaches.
	entryID, fallback := pickEntry(prog, lib)
	if entryID != "" {
		e.current = entryID
		e.reached[entryID] = true
		res.Root, _ = e.ref(entryID).(*Element)
	} else {
		e.current = "root"
		e.report(issue{code: errNoRoot, component: lib.Root, reason: "missing"})
	}
	if entryID != "" {
		if res.Root == nil {
			e.reportNoRoot(entryID, fallback)
		} else if fallback {
			e.report(issue{code: errNoRoot, component: lib.Root, reason: "fallback"})
		}
		staticReach := map[string]bool{entryID: true}
		var walkRefs func(n *node)
		walkRefs = func(n *node) {
			if n == nil {
				return
			}
			if n.kind == nRef {
				if !staticReach[n.name] {
					staticReach[n.name] = true
					if st := prog.get(n.name); st != nil {
						walkRefs(st.expr)
					}
				}
				return
			}
			for _, k := range n.kids {
				walkRefs(k)
			}
		}
		if st := prog.get(entryID); st != nil {
			walkRefs(st.expr)
		}
		for _, name := range prog.order {
			if st := prog.stmts[name]; st.kind == stmtValue && !staticReach[name] {
				res.Orphans = append(res.Orphans, name)
			}
		}
	}
	res.Root, _ = plainDeep(res.Root).(*Element)
	res.Unresolved = e.unresolved
	res.Errors = e.errs
	return res
}

// queryCycles returns the groups of queries that read each other's
// results, around a loop or themselves; each group is in statement order.
func queryCycles(queries []Query, reads [][]string) [][]string {
	order := make(map[string]int, len(queries))
	for i, q := range queries {
		order[q.ID] = i
	}
	done := make([]bool, len(queries))
	var path []int
	var cycles [][]string
	var visit func(i int)
	visit = func(i int) {
		path = append(path, i)
		var deps []string
		if i < len(reads) {
			deps = reads[i]
		}
		for _, dep := range deps {
			at := -1
			for k, p := range path {
				if queries[p].ID == dep {
					at = k
				}
			}
			j, ok := order[dep]
			switch {
			case at >= 0:
				cycle := make([]string, 0, len(path)-at)
				for _, p := range path[at:] {
					cycle = append(cycle, queries[p].ID)
				}
				sortStringsBy(cycle, order)
				cycles = append(cycles, cycle)
			case ok && !done[j]:
				visit(j)
			}
		}
		path = path[:len(path)-1]
		done[i] = true
	}
	for i := range queries {
		if !done[i] {
			visit(i)
		}
	}
	return cycles
}

func sortStringsBy(s []string, order map[string]int) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && order[s[j]] < order[s[j-1]]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// statementExprs returns the expressions whose $variables a statement
// declares implicitly by using them.
func statementExprs(st *statement) []*node {
	if st.kind == stmtQuery || st.kind == stmtMutation {
		return st.expr.kids
	}
	return []*node{st.expr}
}

// walkStates calls fn for every $variable the expression mentions.
func walkStates(n *node, fn func(string)) {
	if n == nil {
		return
	}
	if n.kind == nState || n.kind == nAssign {
		fn(n.name)
	}
	for _, k := range n.kids {
		walkStates(k, fn)
	}
}

// pickEntry returns the entry statement: root, or else the first value
// statement whose value calls the library's root component.
func pickEntry(prog *program, lib *Library) (id string, fallback bool) {
	if prog.get("root") != nil {
		return "root", false
	}
	if lib.Root == "" {
		return "", false
	}
	var found string
	prog.each(func(st *statement) {
		if found == "" && st.kind == stmtValue && isComponentCall(st.expr, lib) && st.expr.name == lib.Root {
			found = st.name
		}
	})
	return found, found != ""
}

// isComponentCall reports a call to a library component: not an @
// function, built-in, Query or Mutation.
func isComponentCall(n *node, lib *Library) bool {
	return n != nil && n.kind == nCall && !n.at && !isBuiltinName(n.name) &&
		!isReservedCall(n.name) && lib.Component(n.name) != nil
}

// reportNoRoot applies the entry rule of language.md, section 2.2 to an
// entry that did not render.
func (e *evaluator) reportNoRoot(entryID string, fallback bool) {
	// A component call that did not render was dropped by validation: its
	// own error is the report.
	st := e.prog.get(entryID)
	if resolvesToComponentCall(st.expr, e.prog, e.lib, map[string]bool{}) {
		return
	}
	if e.isDynamic(st.expr) {
		e.report(issue{code: errNoRoot, source: "runtime", statement: entryID, reason: "not-component"})
	} else if fallback {
		e.report(issue{code: errNoRoot, component: e.lib.Root, reason: "missing"})
	} else {
		e.report(issue{code: errNoRoot, component: e.lib.Root, reason: "not-component"})
	}
}

// resolvesToComponentCall reports whether an expression is a component
// call, or a reference chain that ends in one.
func resolvesToComponentCall(n *node, prog *program, lib *Library, seen map[string]bool) bool {
	for n != nil && n.kind == nRef && !seen[n.name] {
		seen[n.name] = true
		st := prog.get(n.name)
		if st == nil {
			return false
		}
		n = st.expr
	}
	return isComponentCall(n, lib)
}

// ref evaluates a reference to a statement: its value in a value position,
// with cycles cut and results shared.
func (e *evaluator) ref(name string) any {
	if v, ok := e.bindings[name]; ok {
		return v // a loop variable shadows the statement of the same name
	}
	st := e.prog.get(name)
	if st == nil || e.visiting[name] {
		e.addUnresolved(name)
		return none
	}
	e.reached[name] = true
	switch st.kind {
	case stmtQuery:
		if e.reading >= 0 {
			e.reads[e.reading] = append(e.reads[e.reading], name)
		}
		if e.defaults != nil {
			return nil // a state default reads a query result as null
		}
		return e.queryResult(st)
	case stmtMutation:
		if e.defaults != nil {
			return nil
		}
		return mutationResult()
	}
	if v, ok := e.memo[name]; ok {
		return v
	}
	unresolvedBefore := len(e.unresolved)
	previous := e.current
	e.current = name
	e.visiting[name] = true
	v := e.eval(st.expr, true)
	delete(e.visiting, name)
	e.current = previous
	if el, ok := v.(*Element); ok && el.ID != name {
		// The element belongs to the statement that made it. An alias
		// gets its own copy to name.
		if el.ID == "" {
			el.ID = name
		} else {
			c := *el
			c.ID = name
			v = &c
		}
	}
	// A value that met an unresolved reference depends on the path that
	// led to it, so it is not shared.
	if len(e.unresolved) == unresolvedBefore {
		e.memo[name] = v
	}
	return v
}

// queryResult is a query's value before the host has run its tool: the
// declared defaults, or null.
func (e *evaluator) queryResult(st *statement) any {
	if len(st.expr.kids) > 0 && e.cfg.tools != nil {
		toolName := jsString(e.eval(st.expr.kids[0], false))
		if fn, ok := e.cfg.tools[toolName]; ok && fn != nil {
			var argObj *Object
			if len(st.expr.kids) > 1 {
				if o, ok := e.eval(st.expr.kids[1], false).(*Object); ok {
					argObj = o
				}
			}
			if argObj == nil {
				argObj = NewObject()
			}
			key := toolName + "\x00" + jsonText(plainDeep(argObj))
			if e.cfg.toolCache != nil {
				if v, ok := e.cfg.toolCache[key]; ok {
					return v
				}
			}
			result, err := callTool(fn, toolName, argObj)
			if err != nil {
				e.report(issue{code: errRuntime, component: toolName})
			} else if result != nil {
				if e.cfg.toolCache == nil {
					e.cfg.toolCache = map[string]any{}
				}
				e.cfg.toolCache[key] = result
				return result
			}
			// A nil result means the host has not provided one yet
			// (pending): fall through to the declared defaults
			// instead of caching nil as the tool's answer.
		}
	}
	if len(st.expr.kids) > 2 {
		return e.eval(st.expr.kids[2], false)
	}
	return nil
}

// mutationResult is a mutation that has not run.
func mutationResult() any {
	o := newObjectCap(3)
	o.Set("status", "idle")
	o.Set("data", nil)
	o.Set("error", nil)
	return o
}

func (e *evaluator) addUnresolved(name string) {
	if !e.seenUnres[name] {
		e.seenUnres[name] = true
		e.unresolved = append(e.unresolved, name)
	}
}

// isDynamic reports whether an expression's value is computed when it is
// evaluated: a call, a $variable, an operator, or a reference to a
// statement that holds one. A null from such an expression is a result
// that may still change; a static null is an error in the program.
func (e *evaluator) isDynamic(n *node) bool {
	if n == nil {
		return false
	}
	if n.kind != nRef {
		return n.dyn
	}
	if v, ok := e.dynMemo[n.name]; ok {
		return v
	}
	st := e.prog.get(n.name)
	if st == nil {
		return false
	}
	e.dynMemo[n.name] = false // a reference cycle is not a computation
	dyn := e.isDynamic(st.expr)
	e.dynMemo[n.name] = dyn
	return dyn
}

// stateDefault evaluates a state declaration's default (language.md,
// section 5.1): once, with the built-in functions, reading the defaults
// of states declared before it. A default that calls anything but a
// built-in is null.
func (e *evaluator) stateDefault(n *node) any {
	if !n.dyn {
		return e.eval(n, true)
	}
	if !onlyBuiltinCalls(n) {
		// Evaluated for the errors it reports and the statements it
		// reaches; the value is not used.
		e.eval(n, true)
		return nil
	}
	return e.eval(n, true)
}

// onlyBuiltinCalls reports whether every call in an expression is a
// built-in function.
func onlyBuiltinCalls(n *node) bool {
	if n.kind == nCall && !(n.at && builtinFunctions[n.name]) {
		return false
	}
	for _, k := range n.kids {
		if !onlyBuiltinCalls(k) {
			return false
		}
	}
	return true
}

// eval evaluates an expression. valPos reports a value position, a direct
// argument of a component call or element of an array literal, where an
// invalid component is dropped; elsewhere null is the result.
func (e *evaluator) eval(n *node, valPos bool) any {
	switch n.kind {
	case nNull:
		return nil
	case nLit:
		return n.lit
	case nArray:
		return e.evalArray(n, valPos)
	case nObject:
		o := newObjectCap(len(n.keys))
		for i, k := range n.keys {
			o.Set(k, e.eval(n.kids[i], valPos))
		}
		return o
	case nRef:
		if v := e.ref(n.name); v == nil && e.isDynamic(n) {
			return dynNull
		} else {
			return v
		}
	case nState:
		if e.defaults != nil {
			return e.defaults.get(n.name)
		}
		if v, ok := e.state[n.name]; ok {
			return v
		}
		return nil
	case nAssign:
		return Binding{Name: n.name}
	case nMember:
		return member(e.eval(n.kids[0], false), n.name)
	case nIndex:
		return indexOf(e.eval(n.kids[0], false), e.eval(n.kids[1], false))
	case nUnary:
		v := e.eval(n.kids[0], false)
		if n.op == "!" {
			return !truthy(v)
		}
		return -toNumber(v)
	case nTernary:
		if truthy(e.eval(n.kids[0], false)) {
			return nullIfNone(e.eval(n.kids[1], false))
		}
		return nullIfNone(e.eval(n.kids[2], false))
	case nBinary:
		return e.binary(n)
	case nCall:
		return e.call(n, valPos)
	}
	return nil
}

func (e *evaluator) evalArray(n *node, valPos bool) any {
	out := make([]any, 0, len(n.kids))
	for _, k := range n.kids {
		if v := e.eval(k, valPos); v != none {
			out = append(out, v)
		}
	}
	return out
}

// nullIfNone turns "nothing" into a null that keeps its place: inside a
// larger expression an unresolved reference is simply null.
func nullIfNone(v any) any {
	if v == none || v == nil {
		return dynNull
	}
	return v
}

func (e *evaluator) binary(n *node) any {
	switch n.op {
	case "&&":
		left := e.eval(n.kids[0], false)
		if !truthy(left) {
			return nullIfNone(left)
		}
		return nullIfNone(e.eval(n.kids[1], false))
	case "||":
		left := e.eval(n.kids[0], false)
		if truthy(left) {
			return left
		}
		return nullIfNone(e.eval(n.kids[1], false))
	}
	left := plain(e.eval(n.kids[0], false))
	right := plain(e.eval(n.kids[1], false))
	switch n.op {
	case "+":
		_, ls := left.(string)
		_, rs := right.(string)
		if ls || rs {
			// null joins a string as nothing, never as "null".
			return jsString(left) + jsString(right)
		}
		return toNumber(left) + toNumber(right)
	case "-":
		return toNumber(left) - toNumber(right)
	case "*":
		return toNumber(left) * toNumber(right)
	case "/":
		if toNumber(right) == 0 {
			return float64(0)
		}
		return toNumber(left) / toNumber(right)
	case "%":
		if toNumber(right) == 0 {
			return float64(0)
		}
		return math.Mod(toNumber(left), toNumber(right))
	case "==":
		return looseEqual(left, right)
	case "!=":
		return !looseEqual(left, right)
	case ">":
		return toNumber(left) > toNumber(right)
	case "<":
		return toNumber(left) < toNumber(right)
	case ">=":
		return toNumber(left) >= toNumber(right)
	case "<=":
		return toNumber(left) <= toNumber(right)
	}
	return dynNull
}

// member evaluates a.field (language.md, section 3.3).
func member(obj any, field string) any {
	switch o := plain(obj).(type) {
	case []any:
		if field == "length" {
			return float64(len(o))
		}
		out := make([]any, len(o))
		for i, item := range o {
			out[i] = memberValue(item, field)
		}
		return out
	case *Object:
		if v, ok := o.Get(field); ok {
			return v
		}
	case string:
		if field == "length" {
			return float64(jsLength(o))
		}
	}
	return dynNull
}

// memberValue applies a field to one element of a pluck: a numeric field
// on an array element indexes it, anything else defers to member (which
// plucks again for nested arrays of objects).
func memberValue(obj any, field string) any {
	switch o := plain(obj).(type) {
	case []any:
		if field == "length" {
			return float64(len(o))
		}
		if v, ok := arrayIndex(o, field); ok {
			return v
		}
		return member(o, field)
	case *Object:
		if v, ok := o.Get(field); ok {
			return v
		}
	case string:
		if field == "length" {
			return float64(jsLength(o))
		}
	}
	return dynNull
}

func arrayIndex(obj []any, field string) (any, bool) {
	if field == "" || (len(field) > 1 && field[0] == '0') {
		return nil, false
	}
	n := 0
	for i := 0; i < len(field); i++ {
		c := field[i]
		if c < '0' || c > '9' {
			return nil, false
		}
		n = n*10 + int(c-'0')
		if n > 1<<30 {
			return nil, false
		}
	}
	if n >= len(obj) {
		return nil, false
	}
	return obj[n], true
}

// indexOf evaluates a[b].
func indexOf(obj, idx any) any {
	idx = plain(idx)
	if isNullish(obj) || isNullish(idx) {
		return dynNull
	}
	switch o := plain(obj).(type) {
	case []any:
		i := toNumber(idx)
		if i == math.Trunc(i) && i >= 0 && i < float64(len(o)) {
			return o[int(i)]
		}
	case *Object:
		if v, ok := o.Get(jsString(idx)); ok {
			return v
		}
	case string:
		return stringUnit(o, int(toNumber(idx)))
	}
	return dynNull
}

// stringUnit returns the character at a UTF-16 index of a string, joining
// a surrogate pair, as JavaScript string indexing does.
func stringUnit(s string, i int) any {
	if i < 0 {
		return dynNull
	}
	unit := 0
	for _, r := range s {
		size := 1
		if r > 0xffff {
			size = 2
		}
		if unit == i {
			return string(r)
		}
		if size == 2 && unit+1 == i {
			return string(r)
		}
		unit += size
	}
	return dynNull
}

// call evaluates a call: a built-in or custom function, an action, a
// component, or a Query or Mutation used inline.
func (e *evaluator) call(n *node, valPos bool) any {
	name := n.name
	if n.at {
		switch {
		case name == "Each":
			return e.each(n)
		case builtinFunctions[name]:
			return e.builtin(n)
		case name == callAction:
			return e.actionPlan(n)
		case builtinSteps[name]:
			return e.step(n)
		case e.lib.Actions[name] != nil:
			return e.customAction(n)
		case e.lib.Functions[name] != nil:
			return e.function(n)
		}
		e.report(issue{code: errUnknownFunction, component: name})
		return none
	}
	switch {
	case isReservedCall(name):
		if valPos {
			e.report(issue{code: errInlineReserved, component: name})
			return none
		}
		return dynNull
	case name == callAction:
		return e.actionPlan(n)
	case e.lib.Component(name) != nil:
		return e.component(n, valPos)
	}
	e.report(issue{code: errUnknownComponent, component: name, available: e.lib.Names()})
	return none
}

// builtin evaluates a built-in function (language.md, section 3.4).
func (e *evaluator) builtin(n *node) any {
	args := e.args(n)
	list, isList := plain(args(0)).([]any)
	number := func(i int) float64 {
		if i < len(n.kids) {
			return toNumber(plain(args(i)))
		}
		return 0
	}
	switch n.name {
	case "Count":
		if isList {
			return float64(len(list))
		}
		return float64(0)
	case "First", "Last":
		if !isList || len(list) == 0 {
			return dynNull
		}
		if n.name == "First" {
			return list[0]
		}
		return list[len(list)-1]
	case "Sum", "Avg", "Min", "Max":
		if !isList || len(list) == 0 {
			return float64(0)
		}
		sum, mn, mx := 0.0, toNumber(list[0]), toNumber(list[0])
		for _, item := range list {
			v := toNumber(item)
			sum += v
			mn, mx = math.Min(mn, v), math.Max(mx, v)
		}
		switch n.name {
		case "Sum":
			return sum
		case "Avg":
			return sum / float64(len(list))
		case "Min":
			return mn
		}
		return mx
	case "Sort":
		return sortList(args(0), jsString(plain(args(1))), jsString(plain(args(2))) == "desc")
	case "Filter":
		return filterList(list, isList, jsString(plain(args(1))), jsString(plain(args(2))), plain(args(3)))
	case "Round":
		places := 0.0
		if len(n.kids) > 1 {
			places = number(1)
		}
		factor := math.Pow(10, places)
		return elementwise(args(0), func(x float64) float64 { return math.Floor(x*factor+0.5) / factor })
	case "Abs":
		return elementwise(args(0), math.Abs)
	case "Floor":
		return elementwise(args(0), math.Floor)
	case "Ceil":
		return elementwise(args(0), math.Ceil)
	}
	return dynNull
}

// args evaluates every argument of a call and returns a lookup by position.
func (e *evaluator) args(n *node) func(int) any {
	values := make([]any, len(n.kids))
	for i, k := range n.kids {
		values[i] = e.eval(k, false)
	}
	return func(i int) any {
		if i < len(values) {
			return values[i]
		}
		return nil
	}
}

// elementwise applies a numeric function to a number, or to each element
// of a list, nested lists included.
func elementwise(v any, fn func(float64) float64) any {
	if list, ok := plain(v).([]any); ok {
		out := make([]any, len(list))
		for i, item := range list {
			out[i] = elementwise(item, fn)
		}
		return out
	}
	return fn(toNumber(v))
}

// sortList is @Sort: a stable sort on a field, numeric when both values
// are numbers, otherwise by locale collation. A non-array is returned as
// it is.
func sortList(v any, field string, desc bool) any {
	list, ok := plain(v).([]any)
	if !ok {
		return v
	}
	out := append([]any(nil), list...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := fieldValue(out[i], field), fieldValue(out[j], field)
		var c int
		if numericLike(a) && numericLike(b) {
			switch d := toNumber(a) - toNumber(b); {
			case d < 0:
				c = -1
			case d > 0:
				c = 1
			}
		} else {
			c = collate(jsString(a), jsString(b))
		}
		if desc {
			return c > 0
		}
		return c < 0
	})
	return out
}

// fieldValue reads a field of a row for @Sort and @Filter. An empty field
// is the row itself; a dotted path reads nested objects.
func fieldValue(row any, field string) any {
	if field == "" {
		return plain(row)
	}
	v := row
	for _, part := range strings.Split(field, ".") {
		o, ok := plain(v).(*Object)
		if !ok {
			return nil
		}
		v, _ = o.Get(part)
	}
	return plain(v)
}

// numericLike reports a number, or a string that parses as one.
func numericLike(v any) bool {
	switch t := v.(type) {
	case float64:
		return true
	case string:
		if t == "" {
			return false
		}
		_, ok := jsParseNumber(t)
		return ok
	}
	return false
}

// filterList is @Filter.
func filterList(list []any, isList bool, field, op string, value any) any {
	out := []any{}
	if !isList {
		return out
	}
	for _, item := range list {
		v := fieldValue(item, field)
		var keep bool
		switch op {
		case "==":
			keep = looseEqual(v, value)
		case "!=":
			keep = !looseEqual(v, value)
		case ">":
			keep = toNumber(v) > toNumber(value)
		case "<":
			keep = toNumber(v) < toNumber(value)
		case ">=":
			keep = toNumber(v) >= toNumber(value)
		case "<=":
			keep = toNumber(v) <= toNumber(value)
		case "contains":
			keep = strings.Contains(jsString(v), jsString(value))
		}
		if keep {
			out = append(out, item)
		}
	}
	return out
}

// each is @Each(array, varName, template): the template evaluated once
// per element, with varName bound to it.
func (e *evaluator) each(n *node) any {
	out := []any{}
	if len(n.kids) < 3 {
		return out
	}
	list, ok := plain(e.eval(n.kids[0], false)).([]any)
	if !ok {
		return out
	}
	varName := n.kids[1]
	if varName.kind != nRef && varName.kind != nLit {
		return out
	}
	name, isName := varName.lit.(string)
	if varName.kind == nRef {
		name, isName = varName.name, true
	}
	if !isName || name == "" {
		return out
	}
	previous, had := e.bindings[name]
	for _, item := range list {
		if e.bindings == nil {
			e.bindings = map[string]any{}
		}
		e.bindings[name] = item
		out = append(out, e.eval(n.kids[2], false))
	}
	if had {
		e.bindings[name] = previous
	} else {
		delete(e.bindings, name)
	}
	return out
}

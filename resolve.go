package golang

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ---- reactive state API ----

// SetVariable updates a $variable (declared in the stream with a default)
// as if the user had changed a bound input. The next Root() re-evaluates
// every expression that reads the variable, mirroring the reactive
// behavior of the OpenUI reference renderer.
func (p *Parser) SetVariable(name string, value string) {
	if p.closed {
		return
	}
	before := p.version
	if !strings.HasPrefix(name, "$") {
		name = "$" + name
	}
	if _, ok := p.assigns[name]; !ok {
		p.order = append(p.order, name)
	}
	p.assigns[name] = strVal(value)
	p.version++
	p.notifyChange(before)
}

// State returns a snapshot of current $variable values (scalar text).
func (p *Parser) State() map[string]string {
	out := map[string]string{}
	for k, v := range p.assigns {
		if strings.HasPrefix(k, "$") {
			out[k] = v.Text()
		}
	}
	return out
}

// ---- evaluator helpers ----

func refDefined(name string, assigns, bindings map[string]*Value) bool {
	if bindings != nil {
		if _, ok := bindings[name]; ok {
			return true
		}
	}
	_, ok := assigns[name]
	return ok
}

func numVal(n float64) *Value { return &Value{Kind: KindNumber, Num: n} }
func boolVal(b bool) *Value   { return &Value{Kind: KindBool, Bool: b} }

func numOf(v *Value) float64 {
	n, _ := asNumber(v)
	return n
}

func asNumber(v *Value) (float64, bool) {
	if v == nil {
		return 0, false
	}
	switch v.Kind {
	case KindNumber:
		return v.Num, true
	case KindString:
		if n, err := strconv.ParseFloat(strings.TrimSpace(v.Str), 64); err == nil {
			return n, true
		}
	case KindBool:
		if v.Bool {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func truthy(v *Value) bool {
	if v == nil {
		return false
	}
	switch v.Kind {
	case KindNull:
		return false
	case KindBool:
		return v.Bool
	case KindNumber:
		return v.Num != 0
	case KindString:
		return v.Str != "" && v.Str != "false"
	case KindArray:
		return len(v.Arr) > 0
	case KindObject:
		return len(v.Obj) > 0
	}
	return true
}

func compareVals(a, b *Value) int {
	if a == nil || b == nil {
		return 0
	}
	if an, aok := asNumber(a); aok {
		if bn, bok := asNumber(b); bok {
			switch {
			case an < bn:
				return -1
			case an > bn:
				return 1
			default:
				return 0
			}
		}
	}
	return strings.Compare(a.Text(), b.Text())
}

func equalVals(a, b *Value) bool {
	if a == nil || b == nil {
		return a == b
	}
	if an, aok := asNumber(a); aok {
		if bn, bok := asNumber(b); bok {
			return an == bn
		}
	}
	return a.Text() == b.Text()
}

func memberOf(target *Value, field string) *Value {
	if target == nil {
		return strVal("")
	}
	switch target.Kind {
	case KindObject:
		if e, ok := target.Obj[field]; ok {
			return e
		}
		return strVal("")
	case KindArray:
		out := &Value{Kind: KindArray}
		for _, e := range target.Arr {
			out.Arr = append(out.Arr, memberOf(e, field))
		}
		return out
	case KindString:
		if field == "length" {
			return numVal(float64(len([]rune(target.Str))))
		}
		return strVal("")
	case KindNumber:
		if field == "length" {
			return numVal(1)
		}
		return strVal("")
	}
	return strVal("")
}

func indexOf(target, idx *Value) *Value {
	if target == nil {
		return strVal("")
	}
	switch target.Kind {
	case KindArray:
		i := int(numOf(idx))
		if i >= 0 && i < len(target.Arr) {
			return target.Arr[i]
		}
	case KindObject:
		if e, ok := target.Obj[idx.Text()]; ok {
			return e
		}
	case KindString:
		r := []rune(target.Str)
		i := int(numOf(idx))
		if i >= 0 && i < len(r) {
			return strVal(string(r[i]))
		}
	}
	return strVal("")
}

func countOf(v *Value) int {
	if v == nil {
		return 0
	}
	switch v.Kind {
	case KindArray:
		return len(v.Arr)
	case KindObject:
		return len(v.Obj)
	case KindString:
		return len([]rune(v.Str))
	}
	return 0
}

func numericList(v *Value) []float64 {
	if v == nil {
		return nil
	}
	if v.Kind == KindArray {
		var out []float64
		for _, e := range v.Arr {
			if n, ok := asNumber(e); ok {
				out = append(out, n)
			}
		}
		return out
	}
	if n, ok := asNumber(v); ok {
		return []float64{n}
	}
	return nil
}

func evalBinary(v *Value, assigns, bindings map[string]*Value, tools map[string]ToolFunc, depth int) *Value {
	if v.Str == "+" {
		if leaves, ok := flattenPlus(v); ok {
			return evalPlusLeaves(leaves, assigns, bindings, tools, depth)
		}
	}
	l := resolve(v.Left, assigns, bindings, tools, depth+1)
	r := resolve(v.Right, assigns, bindings, tools, depth+1)
	switch v.Str {
	case "+":
		return plusValues(l, r)
	case "-":
		return numVal(numOf(l) - numOf(r))
	case "*":
		return numVal(numOf(l) * numOf(r))
	case "/":
		if numOf(r) == 0 {
			return numVal(0)
		}
		return numVal(numOf(l) / numOf(r))
	case "%":
		if int(numOf(r)) == 0 {
			return numVal(0)
		}
		return numVal(float64(int(numOf(l)) % int(numOf(r))))
	case "==":
		return boolVal(equalVals(l, r))
	case "!=":
		return boolVal(!equalVals(l, r))
	case "<":
		return boolVal(compareVals(l, r) < 0)
	case "<=":
		return boolVal(compareVals(l, r) <= 0)
	case ">":
		return boolVal(compareVals(l, r) > 0)
	case ">=":
		return boolVal(compareVals(l, r) >= 0)
	case "&&":
		return boolVal(truthy(l) && truthy(r))
	case "||":
		return boolVal(truthy(l) || truthy(r))
	}
	return strVal("")
}

func filterMatch(fv *Value, op string, needle *Value) bool {
	if op == "contains" {
		if fv != nil && fv.Kind == KindString {
			return strings.Contains(strings.ToLower(fv.Str), strings.ToLower(needle.Text()))
		}
		return equalVals(fv, needle)
	}
	cmp := compareVals(fv, needle)
	switch op {
	case "!=":
		return cmp != 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	default: // "==" and anything else
		return cmp == 0
	}
}

func resolveCall(v *Value, assigns, bindings map[string]*Value, tools map[string]ToolFunc, depth int) *Value {
	switch v.Str {
	case "Query":
		name := ""
		if v.Arg(0) != nil {
			name = v.Arg(0).Text()
		}
		if fn, ok := tools[name]; ok && fn != nil {
			if got := fn(name, resolve(v.Arg(1), assigns, bindings, tools, depth+1)); got != nil {
				return got
			}
		}
		if v.Arg(2) != nil {
			return resolve(v.Arg(2), assigns, bindings, tools, depth+1)
		}
		return &Value{Kind: KindObject, Obj: map[string]*Value{}}
	case "Mutation":
		name := ""
		if v.Arg(0) != nil {
			name = v.Arg(0).Text()
		}
		if fn, ok := tools[name]; ok && fn != nil {
			if got := fn(name, resolve(v.Arg(1), assigns, bindings, tools, depth+1)); got != nil {
				return got
			}
		}
		if v.Arg(2) != nil {
			return resolve(v.Arg(2), assigns, bindings, tools, depth+1)
		}
		return &Value{Kind: KindObject, Obj: map[string]*Value{}}
	case "@Each":
		rows := resolve(v.Arg(0), assigns, bindings, tools, depth+1)
		name := ""
		if v.Arg(1) != nil {
			name = v.Arg(1).Text()
		}
		out := &Value{Kind: KindArray}
		if rows != nil && rows.Kind == KindArray && v.Arg(2) != nil {
			for _, row := range rows.Arr {
				nb := make(map[string]*Value, len(bindings)+1)
				for k, val := range bindings {
					nb[k] = val
				}
				nb[name] = row
				out.Arr = append(out.Arr, resolve(v.Arg(2), assigns, nb, tools, depth+1))
			}
		}
		return out
	case "@Filter":
		rows := resolve(v.Arg(0), assigns, bindings, tools, depth+1)
		field := ""
		if v.Arg(1) != nil {
			field = v.Arg(1).Text()
		}
		op := "=="
		if v.Arg(2) != nil {
			op = v.Arg(2).Text()
		}
		needle := resolve(v.Arg(3), assigns, bindings, tools, depth+1)
		out := &Value{Kind: KindArray}
		if rows != nil && rows.Kind == KindArray {
			for _, row := range rows.Arr {
				if filterMatch(memberOf(row, field), op, needle) {
					out.Arr = append(out.Arr, row)
				}
			}
		}
		return out
	case "@Sort":
		rows := resolve(v.Arg(0), assigns, bindings, tools, depth+1)
		field := resolve(v.Arg(1), assigns, bindings, tools, depth+1).Text()
		desc := strings.EqualFold(resolve(v.Arg(2), assigns, bindings, tools, depth+1).Text(), "desc")
		out := &Value{Kind: KindArray}
		if rows != nil && rows.Kind == KindArray {
			items := slices.Clone(rows.Arr)
			sort.SliceStable(items, func(i, j int) bool {
				c := compareVals(memberOf(items[i], field), memberOf(items[j], field))
				if desc {
					return c > 0
				}
				return c < 0
			})
			out.Arr = items
		}
		return out
	case "@Count":
		return numVal(float64(countOf(resolve(v.Arg(0), assigns, bindings, tools, depth+1))))
	case "@Sum", "@Avg", "@Min", "@Max":
		vals := numericList(resolve(v.Arg(0), assigns, bindings, tools, depth+1))
		if len(vals) == 0 {
			return numVal(0)
		}
		sum := 0.0
		mn, mx := vals[0], vals[0]
		for _, n := range vals {
			sum += n
			if n < mn {
				mn = n
			}
			if n > mx {
				mx = n
			}
		}
		switch v.Str {
		case "@Sum":
			return numVal(sum)
		case "@Avg":
			return numVal(sum / float64(len(vals)))
		case "@Min":
			return numVal(mn)
		default:
			return numVal(mx)
		}
	case "@First":
		rows := resolve(v.Arg(0), assigns, bindings, tools, depth+1)
		if rows != nil && rows.Kind == KindArray && len(rows.Arr) > 0 {
			return rows.Arr[0]
		}
		return strVal("")
	case "@Last":
		rows := resolve(v.Arg(0), assigns, bindings, tools, depth+1)
		if rows != nil && rows.Kind == KindArray && len(rows.Arr) > 0 {
			return rows.Arr[len(rows.Arr)-1]
		}
		return strVal("")
	case "@Round":
		x := numOf(resolve(v.Arg(0), assigns, bindings, tools, depth+1))
		places := numOf(resolve(v.Arg(1), assigns, bindings, tools, depth+1))
		f := math.Pow(10, places)
		return numVal(math.Round(x*f) / f)
	case "@Abs":
		return numVal(math.Abs(numOf(resolve(v.Arg(0), assigns, bindings, tools, depth+1))))
	case "@Floor":
		return numVal(math.Floor(numOf(resolve(v.Arg(0), assigns, bindings, tools, depth+1))))
	case "@Ceil":
		return numVal(math.Ceil(numOf(resolve(v.Arg(0), assigns, bindings, tools, depth+1))))
	case "@Set", "@Reset", "@Run":
		// Deferred actions: keep $variable references intact for hosts
		// that execute them; resolve everything else.
		out := &Value{Kind: KindCall, Str: v.Str}
		for _, a := range v.Arr {
			if a != nil && a.Kind == KindRef {
				out.Arr = append(out.Arr, a)
			} else {
				out.Arr = append(out.Arr, resolve(a, assigns, bindings, tools, depth+1))
			}
		}
		return out
	default:
		out := &Value{Kind: KindCall, Str: v.Str}
		for _, a := range v.Arr {
			out.Arr = append(out.Arr, resolve(a, assigns, bindings, tools, depth+1))
		}
		return out
	}
}

// flattenPlus collects the leaves of a left/right-deep + tree in order.
// Long concatenation chains (a + b + c + ...) evaluate in a single
// builder pass instead of copying the accumulator string at every
// binary node, which is quadratic in the chain length.
func flattenPlus(v *Value) ([]*Value, bool) {
	var out []*Value
	var walk func(x *Value)
	walk = func(x *Value) {
		if x != nil && x.Kind == KindBinary && x.Str == "+" {
			walk(x.Left)
			walk(x.Right)
			return
		}
		out = append(out, x)
	}
	walk(v)
	if len(out) < 3 {
		return nil, false
	}
	return out, true
}

func evalPlusLeaves(leaves []*Value, assigns, bindings map[string]*Value, tools map[string]ToolFunc, depth int) *Value {
	resolved := make([]*Value, 0, len(leaves))
	for _, leaf := range leaves {
		resolved = append(resolved, resolve(leaf, assigns, bindings, tools, depth+1))
	}
	for _, rv := range resolved {
		if rv == nil {
			continue
		}
		switch rv.Kind {
		case KindString, KindNumber, KindBool, KindNull:
		default:
			return foldPlus(resolved)
		}
	}
	var sb strings.Builder
	var num float64
	isStr := false
	started := false
	for _, rv := range resolved {
		if rv == nil {
			continue
		}
		if !isStr && rv.Kind == KindNumber {
			num += rv.Num
			started = true
			continue
		}
		if !isStr {
			if started {
				sb.WriteString(strconv.FormatFloat(num, 'f', -1, 64))
			}
			isStr = true
		}
		sb.WriteString(rv.Text())
	}
	if !isStr {
		return numVal(num)
	}
	return strVal(sb.String())
}

func foldPlus(resolved []*Value) *Value {
	var acc *Value
	for _, rv := range resolved {
		if acc == nil {
			acc = rv
			continue
		}
		acc = plusValues(acc, rv)
	}
	if acc == nil {
		return numVal(0)
	}
	return acc
}

func plusValues(l, r *Value) *Value {
	if (l != nil && l.Kind == KindString) || (r != nil && r.Kind == KindString) {
		return strVal(l.Text() + r.Text())
	}
	if l != nil && r != nil && l.Kind == KindArray && r.Kind == KindArray {
		return &Value{Kind: KindArray, Arr: append(slices.Clone(l.Arr), r.Arr...)}
	}
	return numVal(numOf(l) + numOf(r))
}

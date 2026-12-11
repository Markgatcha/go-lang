package golang

import (
	"strconv"
	"strings"
)

// Validation (language.md, section 8.4): every component call is checked
// against the library's schema when it is parsed, one prop at a time, and
// an invalid value is resolved at each edge by the same rule.

// resolveInvalid is the edge rule: an invalid value becomes the schema
// default when there is one; without one it is a required prop's whole
// component that is dropped, and an optional prop is left out.
func resolveInvalid(required bool, def any, hasDefault bool) any {
	if hasDefault {
		return def
	}
	if required {
		return invalid
	}
	return absent
}

// validate checks a value against a schema and returns the value to use:
// the value itself when it passes, a copy with the bad parts replaced or
// pruned, or the invalid marker. A null value is the parent's required
// check to make, and a computed value (dynNull, or one inside a composite
// value) is known only at run time, so both pass through.
func (e *evaluator) validate(value any, s *Schema, component, path string) any {
	if s == nil || value == nil || value == none || value == dynNull {
		return value
	}
	if el, ok := value.(*Element); ok {
		if e.elementFits(s, el, component, path) {
			return value
		}
		return invalid
	}
	switch s.kind {
	case schemaAny:
		return value
	case schemaComponent:
		// Data in a slot that only takes components.
		e.report(issue{
			code: errTypeMismatch, component: component, path: path,
			expected: strings.Join(s.refs, " | "), actual: dataType(value),
		})
		return invalid
	case schemaObject:
		return e.validateObject(value, s, component, path)
	case schemaArray:
		return e.validateArray(value, s, component, path)
	}
	return e.validateLeaf(value, s, component, path)
}

// elementFits is the position check for a component in a prop: a slot that
// admits components takes any of them, and a slot that declares plain data
// can never hold one.
func (e *evaluator) elementFits(s *Schema, el *Element, component, path string) bool {
	var expected string
	switch s.kind {
	case schemaAny, schemaComponent:
		return true
	case schemaScalar:
		expected = s.typ
	case schemaEnum:
		expected = s.typ
		if expected == "" {
			expected = "a literal value"
		}
	case schemaObject:
		expected = "object"
	case schemaArray:
		expected = "array"
	}
	e.report(issue{
		code: errTypeMismatch, component: component, path: path,
		expected: expected, actual: `component "` + el.Type + `"`,
	})
	return false
}

// dataType names a plain value in a type-mismatch message.
func dataType(v any) string {
	switch plain(v).(type) {
	case []any:
		return "array"
	case string, float64, bool, nil:
		return jsTypeOf(v)
	}
	return "plain object"
}

// validateObject checks a data object: the container type, the required
// keys, and each declared key by its own schema.
func (e *evaluator) validateObject(value any, s *Schema, component, path string) any {
	obj, ok := value.(*Object)
	if !ok {
		e.report(issue{
			code: errTypeMismatch, component: component, path: path,
			expected: "object", actual: jsTypeOf(value),
		})
		return invalid
	}
	var out *Object
	bad := false
	// Structural checks wait for the end of the stream: a key that is
	// missing now may be on its way.
	if !e.streaming {
		for i := range s.fields {
			f := &s.fields[i]
			if !f.required {
				continue
			}
			v, present := obj.Get(f.name)
			if present && !isNullish(v) {
				continue
			}
			if f.hasDefault {
				if out == nil {
					out = obj.clone()
				}
				out.Set(f.name, f.def)
				continue
			}
			code := errMissingRequired
			if present {
				code = errNullRequired
			}
			e.report(issue{code: code, component: component, path: path + "/" + f.name})
			bad = true
		}
	}
	for i := range s.fields {
		f := &s.fields[i]
		v, present := obj.Get(f.name)
		if !present {
			continue
		}
		next := e.validate(v, f.schema, component, path+"/"+f.name)
		if next == invalid {
			next = resolveInvalid(f.required, f.def, f.hasDefault)
			if next == invalid {
				bad = true
				continue
			}
		}
		if identical(next, v) {
			continue
		}
		if out == nil {
			out = obj.clone()
		}
		if next == absent {
			out.Delete(f.name)
		} else {
			out.Set(f.name, next)
		}
	}
	if bad {
		return invalid
	}
	if out != nil {
		return out
	}
	return obj
}

// validateArray checks a list and prunes the items that fail their schema,
// keeping the original index in the error path.
func (e *evaluator) validateArray(value any, s *Schema, component, path string) any {
	list, ok := value.([]any)
	if !ok {
		e.report(issue{
			code: errTypeMismatch, component: component, path: path,
			expected: "array", actual: jsTypeOf(value),
		})
		return invalid
	}
	if s.items == nil {
		return list
	}
	var out []any
	for i, item := range list {
		next := e.validate(item, s.items, component, path+"/"+strconv.Itoa(i))
		if !identical(next, item) && out == nil {
			out = append([]any(nil), list[:i]...)
		}
		if out != nil && next != invalid {
			out = append(out, next)
		}
	}
	if out != nil {
		return out
	}
	return list
}

// validateLeaf checks a scalar type or an enum. Enum membership waits for
// the end of the stream, as a half-received literal may still complete to
// a valid member; a wrong type never becomes right.
func (e *evaluator) validateLeaf(value any, s *Schema, component, path string) any {
	if s.typ == "" && s.enum == nil {
		return value
	}
	if s.enum != nil {
		if e.streaming {
			return value
		}
		switch value.(type) {
		case string, float64, bool:
		default:
			return value
		}
		for _, member := range s.enum {
			if sameValue(member, value) {
				return value
			}
		}
		quoted := make([]string, len(s.enum))
		for i, member := range s.enum {
			quoted[i] = jsonText(member)
		}
		e.report(issue{
			code: errTypeMismatch, component: component, path: path,
			expected: "one of [" + strings.Join(quoted, ", ") + "]", actual: jsonText(value),
		})
		return invalid
	}
	if actual := jsTypeOf(value); actual != s.typ {
		e.report(issue{
			code: errTypeMismatch, component: component, path: path, expected: s.typ, actual: actual,
		})
		return invalid
	}
	return value
}

// identical reports whether two values are the same value: equal scalars,
// or the same array or object.
func identical(a, b any) bool {
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		return ok && len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
	case *Object:
		y, ok := b.(*Object)
		return ok && x == y
	}
	switch b.(type) {
	case []any, *Object:
		return false
	}
	return a == b
}

// literalOf returns the constant value of an expression made only of
// literals, and whether it is one. Only a literal is checked when parsing:
// any other value is known at run time.
func literalOf(n *node) (any, bool) {
	switch n.kind {
	case nNull:
		return nil, true
	case nLit:
		return n.lit, true
	case nArray:
		out := make([]any, len(n.kids))
		for i, k := range n.kids {
			v, ok := literalOf(k)
			if !ok {
				return nil, false
			}
			out[i] = v
		}
		return out, true
	case nObject:
		out := newObjectCap(len(n.keys))
		for i, k := range n.keys {
			v, ok := literalOf(n.kids[i])
			if !ok {
				return nil, false
			}
			out.Set(k, v)
		}
		return out, true
	}
	return nil, false
}

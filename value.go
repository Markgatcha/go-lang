package golang

import "iter"

// Runtime values are plain Go values: nil, bool, float64, string, []any,
// *Object, and the three special values below (*Element, Binding, *Plan).

// Object is an ordered string-keyed map. Data objects keep the key order
// they were written in, which serialization preserves.
type Object struct {
	keys []string
	vals map[string]any
}

func newObjectCap(n int) *Object {
	return &Object{vals: make(map[string]any, n)}
}

// NewObject returns an empty ordered object.
func NewObject() *Object { return &Object{vals: map[string]any{}} }

// Get returns the value stored under key.
func (o *Object) Get(key string) (any, bool) {
	if o == nil || o.vals == nil {
		return nil, false
	}
	v, ok := o.vals[key]
	return v, ok
}

// Set stores value under key, appending the key when it is new.
func (o *Object) Set(key string, value any) {
	if o.vals == nil {
		o.vals = map[string]any{}
	}
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = value
}

// Delete removes a key, keeping the order of the others.
func (o *Object) Delete(key string) {
	if o == nil || o.vals == nil {
		return
	}
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

// Len returns the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys returns the keys in order. The slice must not be modified.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return o.keys
}

// All iterates over the entries in key order.
func (o *Object) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		if o == nil {
			return
		}
		for _, k := range o.keys {
			if !yield(k, o.vals[k]) {
				return
			}
		}
	}
}

// clone returns a copy with its own key storage.
func (o *Object) clone() *Object {
	c := newObjectCap(o.Len())
	for k, v := range o.All() {
		c.Set(k, v)
	}
	return c
}

// Element is a component instance in the evaluated tree: the component type
// and its props, which are named by the library rather than positional.
type Element struct {
	Type string
	// Props holds the evaluated props. Null and absent props are left out.
	Props *Object
	// ID is the statement that produced this element when the element is
	// that statement's value, and "" for an inline element. Hosts use it to
	// address rendered components (for example to click statement "saveBtn").
	ID string
	// Unknown reports a component the library does not define. It stays in
	// the tree so an error can point at it; renderers draw it as a diagnostic.
	Unknown bool
}

func (e *Element) prop(name string) any {
	if e == nil || e.Props == nil {
		return nil
	}
	return e.Props.vals[name]
}

// Get returns a prop value, or nil when it is null or absent.
func (e *Element) Get(name string) any { return e.prop(name) }

// String returns a prop as text: strings as they are, numbers and booleans
// in their JavaScript form, and "" for anything else.
func (e *Element) String(name string) string { return jsString(e.prop(name)) }

// Bool returns a prop by JavaScript truthiness.
func (e *Element) Bool(name string) bool { return truthy(e.prop(name)) }

// Elements returns the components in a prop: one component, or the
// components of an array with nulls skipped.
func (e *Element) Elements(name string) []*Element {
	return elementsOf(e.prop(name))
}

func elementsOf(v any) []*Element {
	switch t := v.(type) {
	case *Element:
		return []*Element{t}
	case []any:
		var out []*Element
		for _, item := range t {
			if el, ok := item.(*Element); ok {
				out = append(out, el)
			}
		}
		return out
	}
	return nil
}

// Binding is a two-way binding to a $variable in a bindable prop: the
// component shows the variable and writes user changes back to it.
type Binding struct {
	Name string // the $variable, with its $
}

// Plan is an action plan: the steps a component runs, in order, when the
// user triggers it. Every @action call is a Plan of one step, and
// Action([...]) holds several.
type Plan struct {
	Steps []Step
}

// Step is one action: a built-in step (Set, Reset, Run, ToAssistant,
// OpenUrl) or a custom action, with its arguments.
type Step struct {
	// Name is the action name without the @.
	Name string
	Args []any
}

// markers are the few results that are not values. They never leave an
// evaluation: arrays drop them, operators read them as null.
type marker int

const (
	// markNone is nothing to render: an unresolved reference, or a
	// component that validation dropped.
	markNone marker = iota
	// markDynNull is a computation that gave null. It renders nothing but
	// keeps its place in an array, and a required prop does not reject it.
	markDynNull
	// markInvalid is a value its schema rejects; markAbsent is an
	// optional prop that a rejected value leaves out.
	markInvalid
	markAbsent
)

var (
	none    any = markNone
	dynNull any = markDynNull
	// invalid is the result of a check a value failed.
	invalid any = markInvalid
	// absent is an optional prop left out because its value was invalid.
	absent any = markAbsent
)

// isNullish reports a result that every operator and renderer treats as
// null: real null and both markers. The validation results (invalid and
// absent) are not null.
func isNullish(v any) bool {
	return v == nil || v == none || v == dynNull
}

// plain converts a marker to the null it stands for.
func plain(v any) any {
	if v == none || v == dynNull {
		return nil
	}
	return v
}

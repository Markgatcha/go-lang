package golang

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Library is a compiled OpenUI LibrarySpec (prompt.md, section 2): the
// components a program may call, their positional arguments, and the custom
// functions and actions. A Library is read-only once built and safe to share.
type Library struct {
	ID      string
	Version string
	// Root names the library's root component, used by the entry rule
	// (language.md, section 2.2). Empty when the library declares none.
	Root string
	// Components lists every component in the library's order.
	Components []*Component
	Groups     []ComponentGroup

	// Functions and Actions are the library's custom @calls, by name.
	Functions map[string]*Signature
	Actions   map[string]*Signature

	byName map[string]*Component
	names  []string // Names(), built once
}

// Component is one component definition.
type Component struct {
	Name        string
	Description string
	// Props are the component's arguments in positional order.
	Props []Prop
}

// Prop is one component argument.
type Prop struct {
	Name     string
	Schema   *Schema // nil accepts any value
	Required bool
	// Default is the schema default, filled in for a missing or invalid
	// argument. HasDefault tells it apart from a null default.
	Default    any
	HasDefault bool
	// Bindable reports a two-way binding prop, printed as $binding<type> in
	// the signature: a $variable passed to it binds instead of evaluating.
	Bindable bool
}

// Signature describes a custom function or action.
type Signature struct {
	Name        string
	Description string
	Params      []Prop
	Returns     *Schema
	Signature   string

	// obj is the schema that checks a call's arguments as one object.
	obj *Schema
}

// ComponentGroup is a named group of components for prompt generation.
type ComponentGroup struct {
	Name       string
	Components []string
	Notes      []string
}

// Component looks a component up by name. It returns nil for an unknown
// name and for a nil library.
func (l *Library) Component(name string) *Component {
	if l == nil {
		return nil
	}
	if l.byName == nil {
		// Hand-built libraries never populated byName; build it
		// lazily so Component works for them too.
		l.byName = make(map[string]*Component, len(l.Components))
		for _, c := range l.Components {
			if c != nil {
				l.byName[c.Name] = c
			}
		}
	}
	if c, ok := l.byName[name]; ok {
		return c
	}
	// Fallback scan covers components appended after the map was built.
	for _, c := range l.Components {
		if c != nil && c.Name == name {
			return c
		}
	}
	return nil
}

// Names returns the component names in library order.
func (l *Library) Names() []string {
	if l == nil {
		return nil
	}
	if l.names != nil {
		return l.names
	}
	names := make([]string, 0, len(l.Components))
	for _, c := range l.Components {
		if c == nil {
			continue
		}
		names = append(names, c.Name)
	}
	return names
}

// Prop returns the named prop of a component, or nil.
func (c *Component) Prop(name string) *Prop {
	if i := c.PropIndex(name); i >= 0 {
		return &c.Props[i]
	}
	return nil
}

// PropIndex returns the position of a prop, or -1.
func (c *Component) PropIndex(name string) int {
	if c == nil {
		return -1
	}
	for i := range c.Props {
		if c.Props[i].Name == name {
			return i
		}
	}
	return -1
}

// LoadLibrary compiles a LibrarySpec JSON document. Positional argument order
// is the key order of each component's properties, which this reader keeps
// (prompt.md, section 2.3).
func LoadLibrary(data []byte) (*Library, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	doc, err := decodeOrdered(dec)
	if err != nil {
		return nil, fmt.Errorf("golang: invalid LibrarySpec: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("golang: invalid LibrarySpec: trailing data after document")
	}
	top, ok := doc.(*oMap)
	if !ok {
		return nil, fmt.Errorf("golang: invalid LibrarySpec: document is not an object")
	}
	schema, _ := top.get("schema").(*oMap)
	if schema == nil {
		return nil, fmt.Errorf("golang: invalid LibrarySpec: missing schema")
	}
	lib := &Library{
		ID:        top.str("id"),
		Version:   top.str("version"),
		Root:      top.str("root"),
		Functions: map[string]*Signature{},
		Actions:   map[string]*Signature{},
		byName:    map[string]*Component{},
	}
	defs, _ := schema.get("$defs").(*oMap)
	c := &compiler{lib: lib, defs: defs, data: map[string]any{}}

	// Component names: the schema's top-level properties, in order. A schema
	// without that list treats every $defs entry as a component.
	names, _ := schema.get("properties").(*oMap)
	if names == nil {
		names = defs
	}
	if names != nil {
		for _, name := range names.keys {
			if lib.byName[name] == nil {
				comp := &Component{Name: name}
				lib.byName[name] = comp
				lib.Components = append(lib.Components, comp)
			}
		}
	}
	for _, comp := range lib.Components {
		if defs != nil {
			comp.Props = c.props(defs.get(comp.Name), true)
		}
	}
	if defs != nil {
		for _, name := range defs.keys {
			if lib.byName[name] == nil {
				c.data[name] = defs.get(name)
			}
		}
	}
	for key, into := range map[string]map[string]*Signature{"functions": lib.Functions, "actions": lib.Actions} {
		if entries, ok := schema.get(key).(*oMap); ok {
			for _, name := range entries.keys {
				into[name] = c.signature(name, entries.get(name))
			}
		}
	}
	lib.applyDescriptions(top)
	lib.applyGroups(top)
	lib.names = lib.Names()
	if lib.Root != "" && lib.byName[lib.Root] == nil {
		return nil, fmt.Errorf("golang: invalid LibrarySpec: root %q is not a component", lib.Root)
	}
	return lib, nil
}

// MustLoadLibrary is LoadLibrary for embedded, trusted specs. It panics on
// an invalid document.
func MustLoadLibrary(data []byte) *Library {
	lib, err := LoadLibrary(data)
	if err != nil {
		panic(err)
	}
	return lib
}

// compiler builds the library model.
type compiler struct {
	lib  *Library
	defs *oMap // every $defs entry
	// data holds the $defs that are data types, inlined into prop schemas.
	data      map[string]any
	compiling map[string]bool
}

// props reads an object schema's properties in key order.
func (c *compiler) props(def any, markRequired bool) []Prop {
	d, ok := def.(*oMap)
	if !ok {
		return nil
	}
	properties, _ := d.get("properties").(*oMap)
	if properties == nil {
		return nil
	}
	required := map[string]bool{}
	if list, ok := d.get("required").([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok {
				required[s] = true
			}
		}
	}
	props := make([]Prop, 0, len(properties.keys))
	for _, name := range properties.keys {
		prop := Prop{Name: name, Required: markRequired && required[name]}
		raw := properties.get(name)
		prop.Schema = c.schema(raw)
		if ps, ok := raw.(*oMap); ok {
			// A null default is no default: it would read as "no value".
			if v := ps.get("default"); v != nil {
				prop.Default, prop.HasDefault = jsonValue(v), true
			}
		}
		props = append(props, prop)
	}
	return props
}

func (c *compiler) signature(name string, def any) *Signature {
	sig := &Signature{Name: name}
	if d, ok := def.(*oMap); ok {
		src := d
		if pm, ok := d.get("params").(*oMap); ok {
			src = pm
		}
		sig.Params = c.props(src, true)
		sig.Returns = c.schema(d.get("returns"))
		sig.Description = d.str("description")
	}
	return sig
}

// applyDescriptions copies the per-component signature and description text
// and marks the bindable props, which only the signature records.
func (l *Library) applyDescriptions(top *oMap) {
	if components, ok := top.get("components").(*oMap); ok {
		for _, name := range components.keys {
			entry, _ := components.get(name).(*oMap)
			comp := l.byName[name]
			if comp == nil || entry == nil {
				continue
			}
			comp.Description = entry.str("description")
			for _, prop := range bindableProps(entry.str("signature")) {
				if p := comp.Prop(prop); p != nil {
					p.Bindable = true
				}
			}
		}
	}
	for key, from := range map[string]map[string]*Signature{"functions": l.Functions, "actions": l.Actions} {
		entries, _ := top.get(key).(*oMap)
		if entries == nil {
			continue
		}
		for _, name := range entries.keys {
			entry, _ := entries.get(name).(*oMap)
			sig := from[name]
			if sig == nil || entry == nil {
				continue
			}
			sig.Signature = entry.str("signature")
			if d := entry.str("description"); d != "" {
				sig.Description = d
			}
		}
	}
}

func (l *Library) applyGroups(top *oMap) {
	groups, _ := top.get("componentGroups").([]any)
	for _, item := range groups {
		g, ok := item.(*oMap)
		if !ok {
			continue
		}
		group := ComponentGroup{Name: g.str("name")}
		group.Components = append(group.Components, g.strings("components")...)
		group.Notes = append(group.Notes, g.strings("notes")...)
		l.Groups = append(l.Groups, group)
	}
}

func (m *oMap) strings(key string) []string {
	list, _ := m.get(key).([]any)
	var out []string
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// bindablePattern matches one prop in a signature that binds to state, such
// as `value?: $binding<string>`.
var bindablePattern = regexp.MustCompile(`(\w+)\??: \$binding<`)

func bindableProps(signature string) []string {
	var out []string
	for _, m := range bindablePattern.FindAllStringSubmatch(signature, -1) {
		out = append(out, m[1])
	}
	return out
}

// Schema is the validation rule compiled from a prop's JSON Schema fragment
// (language.md, section 8.4). A nil *Schema accepts any value.
type Schema struct {
	kind schemaKind
	typ  string // scalar: "string", "number" or "boolean"
	enum []any  // allowed literals
	// items is the array item rule; nil accepts any item.
	items *Schema
	// refs are the components a slot names; any component is accepted.
	refs []string
	// fields lists an object's declared keys in order.
	fields []field
	// Label is the type as signatures print it: a named type, the enum
	// members ("a"|"b"), or the scalar type.
	Label string
}

type schemaKind uint8

const (
	schemaAny schemaKind = iota
	schemaScalar
	schemaEnum
	schemaObject
	schemaArray
	schemaComponent
)

// field is one declared key of an object schema.
type field struct {
	name       string
	schema     *Schema
	required   bool
	def        any
	hasDefault bool
}

func (c *compiler) schema(raw any) *Schema {
	s, ok := raw.(*oMap)
	if !ok {
		return nil
	}
	sc := c.compile(s)
	if sc != nil {
		sc.Label = schemaLabel(s)
	}
	return sc
}

// schemaLabel is the type a signature shows for a schema fragment
// (getTypeFromSchema in the reference): the name a $ref points to, the
// members of an enum, the scalar type, or the composite kind.
func schemaLabel(s *oMap) string {
	if ref := s.str("$ref"); ref != "" {
		return refName(ref)
	}
	if list, ok := s.get("enum").([]any); ok {
		labels := make([]string, len(list))
		for i, v := range list {
			labels[i] = jsonText(jsonValue(v))
		}
		return strings.Join(labels, "|")
	}
	if v, ok := s.get("const"), s.has("const"); ok {
		return jsonText(jsonValue(v))
	}
	return s.str("type")
}

func (c *compiler) compile(s *oMap) *Schema {
	if c.compiling == nil {
		c.compiling = map[string]bool{}
	}
	if ref, ok := s.get("$ref").(string); ok {
		return c.refSchema(ref)
	}
	// A union is a component slot when every option names a component; any
	// other union (actions, mixed data) accepts the value as it is.
	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		options, ok := s.get(key).([]any)
		if !ok {
			continue
		}
		if key == "allOf" || len(options) == 0 {
			return nil
		}
		var refs []string
		for _, option := range options {
			om, ok := option.(*oMap)
			if !ok {
				return nil
			}
			name := refName(om.str("$ref"))
			if !c.isComponent(name) {
				return nil
			}
			refs = append(refs, name)
		}
		return &Schema{kind: schemaComponent, refs: refs}
	}
	switch t, _ := s.get("type").(string); t {
	case "object":
		return c.objectSchema(s)
	case "array":
		return &Schema{kind: schemaArray, items: c.schema(s.get("items"))}
	}
	return leafSchema(s)
}

// refSchema compiles a $ref: to a component it is a slot; to a data type it
// is the referenced body, so named prop types validate as inline schemas.
func (c *compiler) refSchema(ref string) *Schema {
	name := refName(ref)
	if c.isComponent(name) {
		return &Schema{kind: schemaComponent, refs: []string{name}}
	}
	body, ok := c.data[name]
	if !ok || c.compiling[name] {
		return nil
	}
	c.compiling[name] = true
	defer delete(c.compiling, name)
	return c.schema(body)
}

func (c *compiler) isComponent(name string) bool {
	return name != "" && c.lib.byName[name] != nil
}

// objectSchema compiles an object's declared keys.
func (c *compiler) objectSchema(s *oMap) *Schema {
	out := &Schema{kind: schemaObject}
	for _, p := range c.props(s, true) {
		out.fields = append(out.fields, field{
			name: p.Name, schema: p.Schema, required: p.Required,
			def: p.Default, hasDefault: p.HasDefault,
		})
	}
	return out
}

// leafSchema compiles a scalar or enum leaf. A leaf with no type or enum
// information accepts any value.
func leafSchema(s *oMap) *Schema {
	if list, ok := s.get("enum").([]any); ok {
		return &Schema{kind: schemaEnum, enum: enumValues(list), typ: s.str("type")}
	}
	if v, ok := s.get("const"), s.has("const"); ok {
		return &Schema{kind: schemaEnum, enum: []any{jsonValue(v)}, typ: s.str("type")}
	}
	switch t, _ := s.get("type").(string); t {
	case "string", "boolean":
		return &Schema{kind: schemaScalar, typ: t}
	case "number", "integer":
		return &Schema{kind: schemaScalar, typ: "number"}
	}
	return nil
}

// enumValues converts a schema's enum list to runtime values.
func enumValues(list []any) []any {
	enum := make([]any, len(list))
	for i, v := range list {
		enum[i] = jsonValue(v)
	}
	return enum
}

func refName(ref string) string {
	if i := strings.LastIndexByte(ref, '/'); i >= 0 {
		return ref[i+1:]
	}
	return ref
}

// oMap is an ordered JSON object: key order is meaningful in a LibrarySpec.
type oMap struct {
	keys []string
	vals map[string]any
}

func (m *oMap) get(key string) any {
	if m == nil {
		return nil
	}
	return m.vals[key]
}

func (m *oMap) has(key string) bool {
	if m == nil {
		return false
	}
	_, ok := m.vals[key]
	return ok
}

func (m *oMap) str(key string) string {
	s, _ := m.get(key).(string)
	return s
}

func (m *oMap) set(key string, value any) {
	if m.vals == nil {
		m.vals = map[string]any{}
	}
	if _, ok := m.vals[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.vals[key] = value
}

// decodeOrdered reads one JSON value, keeping object key order.
func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	return decodeRest(dec, tok)
}

func decodeRest(dec *json.Decoder, tok json.Token) (any, error) {
	delim, ok := tok.(json.Delim)
	if !ok {
		if n, ok := tok.(json.Number); ok {
			return n.Float64()
		}
		return tok, nil
	}
	switch delim {
	case '{':
		m := &oMap{vals: map[string]any{}}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyTok.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			value, err := decodeOrdered(dec)
			if err != nil {
				return nil, err
			}
			m.set(key, value)
		}
		if _, err := dec.Token(); err != nil { // closing brace
			return nil, err
		}
		return m, nil
	case '[':
		list := []any{}
		for dec.More() {
			value, err := decodeOrdered(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		if _, err := dec.Token(); err != nil { // closing bracket
			return nil, err
		}
		return list, nil
	}
	return nil, fmt.Errorf("unexpected delimiter %v", delim)
}

// jsonValue converts a decoded ordered value to a runtime value with
// Go-native types (nil, bool, float64, string, []any, *Object).
func jsonValue(v any) any {
	switch t := v.(type) {
	case *oMap:
		if t == nil {
			return nil
		}
		o := newObjectCap(len(t.keys))
		for _, k := range t.keys {
			o.Set(k, jsonValue(t.vals[k]))
		}
		return o
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = jsonValue(item)
		}
		return out
	}
	return v
}

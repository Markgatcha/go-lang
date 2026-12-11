package golang

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// This file holds the Library-level API mirroring lang-core's
// createLibrary surface: prompt generation, spec/schema serialization,
// extension, and programmatic definition helpers.

// DefineComponent creates a component definition for use in a Library
// built by hand (see Extend for assembling libraries).
func DefineComponent(name string, props []Prop) *Component {
	return &Component{Name: name, Props: props}
}

// DefineFunction creates a custom @function definition.
func DefineFunction(name string, params []Prop, returns *Schema) *Signature {
	sig := &Signature{Name: name, Params: params, Returns: returns}
	sig.Signature = signatureFor(name, params)
	return sig
}

// DefineAction creates a custom @action definition.
func DefineAction(name string, params []Prop, returns *Schema) *Signature {
	sig := &Signature{Name: name, Params: params, Returns: returns}
	sig.Signature = signatureFor(name, params)
	return sig
}

func propSigPart(p Prop) string {
	if p.Bindable {
		return p.Name + "?: $binding<string>"
	}
	if p.Required {
		return p.Name + "*"
	}
	return p.Name
}

func signatureFor(name string, props []Prop) string {
	parts := make([]string, 0, len(props))
	for _, p := range props {
		parts = append(parts, propSigPart(p))
	}
	return name + "(" + strings.Join(parts, ", ") + ")"
}

func componentSignature(c *Component) string {
	if c == nil {
		return ""
	}
	return signatureFor(c.Name, c.Props)
}

func sortedSigNames(m map[string]*Signature) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Prompt generates the system prompt for this library: the root rule,
// grouped component signatures, and custom functions/actions. It is the
// analogue of lang-core's library.prompt().
func (l *Library) Prompt() string {
	var b strings.Builder
	b.WriteString("Respond with an OpenUI Lang program only, no prose.\n")
	if l != nil && l.Root != "" {
		b.WriteString("Every program starts with root = " + l.Root + "(...).\n")
	}
	b.WriteString("Rules:\n")
	b.WriteString("- One statement per line: name = Expression. Forward references are allowed; arguments are positional.\n")
	b.WriteString("- Use $variables for reactive state, @Filter/@Sort/@Count builtins for data, and Query(\"name\", args, fallback) for data sources.\n")
	b.WriteString("- Unknown components render generically; prefer supported ones.\n")
	if l == nil {
		return b.String()
	}
	b.WriteString("Supported components by group:\n")
	b.WriteString(groupedComponentsFor(l) + "\n")
	b.WriteString("Component signatures:\n")
	for _, c := range l.Components {
		b.WriteString("- " + componentSignature(c) + "\n")
	}
	if len(l.Functions) > 0 {
		b.WriteString("Functions:\n")
		for _, name := range sortedSigNames(l.Functions) {
			if l.Functions[name] == nil {
				continue
			}
			b.WriteString("- " + signatureText(l.Functions[name]) + "\n")
		}
	}
	if len(l.Actions) > 0 {
		b.WriteString("Actions:\n")
		for _, name := range sortedSigNames(l.Actions) {
			if l.Actions[name] == nil {
				continue
			}
			b.WriteString("- " + signatureText(l.Actions[name]) + "\n")
		}
	}
	return b.String()
}

func signatureText(sig *Signature) string {
	if sig == nil {
		return ""
	}
	if sig.Signature != "" {
		return sig.Signature
	}
	return signatureFor(sig.Name, sig.Params)
}

func groupedComponentsFor(l *Library) string {
	var b strings.Builder
	if l == nil || len(l.Groups) == 0 {
		if l != nil {
			b.WriteString("- Components: " + strings.Join(l.Names(), ", "))
		}
		return b.String()
	}
	for i, g := range l.Groups {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("- " + g.Name + ": " + strings.Join(g.Components, ", "))
		for _, n := range g.Notes {
			b.WriteString("\n  " + n)
		}
	}
	return b.String()
}

// ToolSpec describes a host tool for prompt generation, mirroring
// lang-core's ToolSpec (shape inspired by MCP tool schemas).
type ToolSpec struct {
	Name         string
	Description  string
	InputSchema  json.RawMessage
	OutputSchema json.RawMessage
}

// PromptOptions mirrors lang-core's PromptSpec feature flags and extras.
type PromptOptions struct {
	Tools      []ToolSpec
	Examples   []string
	Rules      []string
	ToolCalls  bool
	Bindings   bool
	EditMode   bool
	InlineMode bool
}

// GenerateSystemPrompt generates a system prompt from a library plus
// prompt options, mirroring lang-core's generateSystemPrompt(spec).
func GenerateSystemPrompt(lib *Library, opts PromptOptions) string {
	var b strings.Builder
	b.WriteString(lib.Prompt())
	if opts.ToolCalls && len(opts.Tools) > 0 {
		b.WriteString("\nTools (call via Query(\"name\", args, fallback)):\n")
		for _, t := range opts.Tools {
			line := "- " + t.Name
			if t.Description != "" {
				line += ": " + t.Description
			}
			if len(t.InputSchema) > 0 {
				line += " input=" + string(t.InputSchema)
			}
			if len(t.OutputSchema) > 0 {
				line += " output=" + string(t.OutputSchema)
			}
			b.WriteString(line + "\n")
		}
	}
	if opts.Bindings {
		b.WriteString("\nBindings: props marked $binding<T> in signatures are two-way: passing $name binds the prop to that $variable, and user edits write back.\n")
	}
	if opts.EditMode {
		b.WriteString("\nEdits: for follow-up turns reply with a patch program containing only changed or new statements; the host merges it by statement name.\n")
	}
	if opts.InlineMode {
		b.WriteString("\nInline mode: reply with a single component tree and no page-level layout chrome.\n")
	}
	for _, ex := range opts.Examples {
		b.WriteString("\nExample:\n" + ex + "\n")
	}
	if len(opts.Rules) > 0 {
		b.WriteString("\nRules:\n")
		for _, r := range opts.Rules {
			b.WriteString("- " + r + "\n")
		}
	}
	return b.String()
}

const systemPromptExample = "root = Stack([title, form])\n" +
	"title = TextContent(\"Sign up\", \"large-heavy\")\n" +
	"form = Form(\"signup\", actions, [nameField])\n" +
	"nameField = FormControl(\"Name\", Input(\"name\", \"Your name\", \"text\", {required: true}))\n" +
	"actions = Buttons([Button(\"Submit\", @ToAssistant(\"Sign me up\"), \"primary\")])"

// Extend returns a new library: this library's components with other's
// components merged over them (same-name components are replaced, new
// ones appended), functions and actions merged by name (other wins),
// groups merged by name, and root/id/version taken from other when set.
// Neither input is modified.
func (l *Library) Extend(other *Library) *Library {
	if l == nil {
		return other
	}
	if other == nil {
		return l
	}
	out := &Library{
		ID:        firstNonEmpty(other.ID, l.ID),
		Version:   firstNonEmpty(other.Version, l.Version),
		Root:      firstNonEmpty(other.Root, l.Root),
		Functions: map[string]*Signature{},
		Actions:   map[string]*Signature{},
		byName:    map[string]*Component{},
	}
	index := map[string]int{}
	addComp := func(c *Component, replace bool) {
		if c == nil {
			return
		}
		cp := &Component{Name: c.Name, Description: c.Description, Props: append([]Prop(nil), c.Props...)}
		if i, ok := index[c.Name]; ok {
			if replace {
				out.Components[i] = cp
				out.byName[c.Name] = cp
			}
			return
		}
		index[c.Name] = len(out.Components)
		out.Components = append(out.Components, cp)
		out.byName[c.Name] = cp
	}
	for _, c := range l.Components {
		addComp(c, false)
	}
	for _, c := range other.Components {
		addComp(c, true)
	}
	for k, v := range l.Functions {
		out.Functions[k] = v
	}
	for k, v := range other.Functions {
		out.Functions[k] = v
	}
	for k, v := range l.Actions {
		out.Actions[k] = v
	}
	for k, v := range other.Actions {
		out.Actions[k] = v
	}
	groupIndex := map[string]int{}
	addGroup := func(g ComponentGroup) {
		if i, ok := groupIndex[g.Name]; ok {
			eg := &out.Groups[i]
			for _, name := range g.Components {
				if !containsString(eg.Components, name) {
					eg.Components = append(eg.Components, name)
				}
			}
			for _, n := range g.Notes {
				if !containsString(eg.Notes, n) {
					eg.Notes = append(eg.Notes, n)
				}
			}
			return
		}
		groupIndex[g.Name] = len(out.Groups)
		out.Groups = append(out.Groups, ComponentGroup{
			Name:       g.Name,
			Components: append([]string(nil), g.Components...),
			Notes:      append([]string(nil), g.Notes...),
		})
	}
	for _, g := range l.Groups {
		addGroup(g)
	}
	for _, g := range other.Groups {
		addGroup(g)
	}
	if out.Component(out.Root) == nil {
		// Keep the merged library loadable: an unresolvable root
		// falls back to the base root, then the first component.
		if out.Component(l.Root) != nil {
			out.Root = l.Root
		} else if len(out.Components) > 0 && out.Components[0] != nil {
			out.Root = out.Components[0].Name
		}
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ToSpec serializes the library back to a LibrarySpec JSON document
// loadable by LoadLibrary (the analogue of lang-core's toSpec()).
func (l *Library) ToSpec() ([]byte, error) {
	if l == nil {
		return nil, fmt.Errorf("golang: nil library")
	}
	spec := NewObject()
	if l.ID != "" {
		spec.Set("id", l.ID)
	}
	if l.Version != "" {
		spec.Set("version", l.Version)
	}
	if l.Root != "" && l.Component(l.Root) != nil {
		spec.Set("root", l.Root)
	}
	spec.Set("schema", l.specSchema())
	if len(l.Components) > 0 {
		comps := NewObject()
		for _, c := range l.Components {
			if c == nil {
				continue
			}
			entry := NewObject()
			if c.Description != "" {
				entry.Set("description", c.Description)
			}
			entry.Set("signature", componentSignature(c))
			comps.Set(c.Name, entry)
		}
		spec.Set("components", comps)
	}
	if len(l.Functions) > 0 {
		spec.Set("functions", signaturesObject(l.Functions))
	}
	if len(l.Actions) > 0 {
		spec.Set("actions", signaturesObject(l.Actions))
	}
	if len(l.Groups) > 0 {
		groups := make([]any, 0, len(l.Groups))
		for _, g := range l.Groups {
			grp := NewObject()
			grp.Set("name", g.Name)
			grp.Set("components", stringsToAny(g.Components))
			if len(g.Notes) > 0 {
				grp.Set("notes", stringsToAny(g.Notes))
			}
			groups = append(groups, grp)
		}
		spec.Set("componentGroups", groups)
	}
	var b strings.Builder
	writeJSON(&b, spec)
	return []byte(b.String()), nil
}

// ToJSONSchema returns only the schema portion of the library spec
// (the analogue of lang-core's toJSONSchema()).
func (l *Library) ToJSONSchema() ([]byte, error) {
	if l == nil {
		return nil, fmt.Errorf("golang: nil library")
	}
	var b strings.Builder
	writeJSON(&b, l.specSchema())
	return []byte(b.String()), nil
}

func (l *Library) specSchema() *Object {
	props := NewObject()
	defs := NewObject()
	for _, c := range l.Components {
		if c == nil {
			continue
		}
		props.Set(c.Name, NewObject())
		defs.Set(c.Name, componentSchema(c))
	}
	schema := NewObject()
	schema.Set("properties", props)
	schema.Set("$defs", defs)
	if len(l.Functions) > 0 {
		fns := NewObject()
		for _, name := range sortedSigNames(l.Functions) {
			fns.Set(name, signatureSchema(l.Functions[name]))
		}
		schema.Set("functions", fns)
	}
	if len(l.Actions) > 0 {
		acts := NewObject()
		for _, name := range sortedSigNames(l.Actions) {
			acts.Set(name, signatureSchema(l.Actions[name]))
		}
		schema.Set("actions", acts)
	}
	return schema
}

func signaturesObject(m map[string]*Signature) *Object {
	out := NewObject()
	for _, name := range sortedSigNames(m) {
		sig := m[name]
		if sig == nil {
			continue
		}
		entry := NewObject()
		entry.Set("signature", signatureText(sig))
		if sig.Description != "" {
			entry.Set("description", sig.Description)
		}
		out.Set(name, entry)
	}
	return out
}

func componentSchema(c *Component) *Object {
	obj := NewObject()
	if c == nil {
		obj.Set("type", "object")
		obj.Set("properties", NewObject())
		return obj
	}
	obj.Set("type", "object")
	props := NewObject()
	var required []any
	for _, p := range c.Props {
		frag := schemaFragment(p.Schema)
		if p.HasDefault {
			if fo, ok := frag.(*Object); ok {
				fo.Set("default", plainForJSON(p.Default))
			}
		}
		props.Set(p.Name, frag)
		if p.Required {
			required = append(required, p.Name)
		}
	}
	obj.Set("properties", props)
	if len(required) > 0 {
		obj.Set("required", required)
	}
	return obj
}

func signatureSchema(sig *Signature) *Object {
	obj := NewObject()
	if sig == nil {
		obj.Set("type", "object")
		obj.Set("properties", NewObject())
		return obj
	}
	obj.Set("type", "object")
	props := NewObject()
	var required []any
	for _, p := range sig.Params {
		frag := schemaFragment(p.Schema)
		if p.HasDefault {
			if fo, ok := frag.(*Object); ok {
				fo.Set("default", plainForJSON(p.Default))
			}
		}
		props.Set(p.Name, frag)
		if p.Required {
			required = append(required, p.Name)
		}
	}
	obj.Set("properties", props)
	if len(required) > 0 {
		obj.Set("required", required)
	}
	if sig.Returns != nil {
		obj.Set("returns", schemaFragment(sig.Returns))
	}
	return obj
}

func schemaFragment(s *Schema) any {
	if s == nil {
		return NewObject()
	}
	obj := NewObject()
	switch s.kind {
	case schemaScalar:
		obj.Set("type", s.typ)
	case schemaEnum:
		obj.Set("enum", s.enum)
	case schemaArray:
		obj.Set("type", "array")
		if s.items != nil {
			obj.Set("items", schemaFragment(s.items))
		}
	case schemaObject:
		obj.Set("type", "object")
		props := NewObject()
		var required []any
		for _, f := range s.fields {
			frag := schemaFragment(f.schema)
			if f.hasDefault {
				if fo, ok := frag.(*Object); ok {
					fo.Set("default", plainForJSON(f.def))
				}
			}
			props.Set(f.name, frag)
			if f.required {
				required = append(required, f.name)
			}
		}
		obj.Set("properties", props)
		if len(required) > 0 {
			obj.Set("required", required)
		}
	case schemaComponent:
		if len(s.refs) == 1 {
			obj.Set("$ref", "#/$defs/"+s.refs[0])
		} else {
			refs := make([]any, 0, len(s.refs))
			for _, r := range s.refs {
				refObj := NewObject()
				refObj.Set("$ref", "#/$defs/"+r)
				refs = append(refs, refObj)
			}
			obj.Set("anyOf", refs)
		}
	default:
		return NewObject()
	}
	return obj
}

func plainForJSON(v any) any {
	switch t := v.(type) {
	case nil, string, float64, bool:
		return t
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = plainForJSON(item)
		}
		return out
	case *Object:
		out := NewObject()
		for _, k := range t.Keys() {
			val, _ := t.Get(k)
			out.Set(k, plainForJSON(val))
		}
		return out
	case *oMap:
		out := NewObject()
		for _, k := range t.keys {
			out.Set(k, plainForJSON(t.get(k)))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = plainForJSON(val)
		}
		return out
	default:
		return fmt.Sprint(v)
	}
}

func stringsToAny(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

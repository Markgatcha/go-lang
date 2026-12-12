package golang

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Message is a parsed stored message in the OpenUI 1.0 message protocol:
// a program between openui:content markers, optional JSON context holding
// form state, and an openui:end marker when the stream finished.
type Message struct {
	Program   string
	FormState map[string]string
	Finished  bool
}

// ParseMessage extracts the program, form state, and finished flag from a
// stored message. With multiple content sections the last one wins. Input
// without markers is treated as a bare program, except that fenced
// openui blocks (and only those, not openui-js) are joined as the program
// when present.
func ParseMessage(text string) Message {
	msg := Message{FormState: map[string]string{}}
	if idx := strings.LastIndex(text, "openui:content"); idx >= 0 {
		start := idx + len("openui:content")
		if nl := strings.IndexByte(text[start:], '\n'); nl >= 0 {
			start += nl + 1
		} else {
			start = len(text)
		}
		end := len(text)
		for _, marker := range []string{"openui:context", "openui:end"} {
			if j := strings.Index(text[start:], marker); j >= 0 {
				abs := start + j
				end = abs
				if nl := strings.LastIndexByte(text[start:abs], '\n'); nl >= 0 {
					end = start + nl + 1
				}
			}
		}
		msg.Program = strings.TrimSpace(text[start:end])
	} else if blocks := extractFencedPrograms(text); len(blocks) > 0 {
		msg.Program = strings.Join(blocks, "\n")
	} else {
		msg.Program = strings.TrimSpace(text)
	}
	msg.Finished = strings.Contains(text, "openui:end")
	if idx := strings.Index(text, "openui:context"); idx >= 0 {
		start := idx + len("openui:context")
		end := len(text)
		if j := strings.Index(text[start:], "]]>"); j >= 0 {
			end = start + j
		}
		msg.FormState = parseFormStateJSON(text[start:end])
	}
	return msg
}

func extractFencedPrograms(text string) []string {
	fence := string([]byte{96, 96, 96})
	var blocks []string
	var cur []string
	lang := ""
	inBlock := false
	flush := func() {
		if lang == "openui" {
			blocks = append(blocks, strings.Join(cur, "\n"))
		}
		cur = nil
		lang = ""
		inBlock = false
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inBlock && strings.HasPrefix(trimmed, fence) {
			inBlock = true
			lang = strings.TrimSpace(strings.TrimPrefix(trimmed, fence))
			continue
		}
		if inBlock && strings.HasPrefix(trimmed, fence) {
			flush()
			continue
		}
		if inBlock {
			cur = append(cur, line)
		}
	}
	if inBlock {
		flush()
	}
	return blocks
}

func parseFormStateJSON(raw string) map[string]string {
	out := map[string]string{}
	var top map[string]any
	if err := json.Unmarshal([]byte(raw), &top); err != nil {
		return out
	}
	fs, _ := top["formState"].(map[string]any)
	for k, val := range fs {
		out[k] = scalarJSONText(val)
	}
	return out
}

func scalarJSONText(val any) string {
	switch t := val.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

// NewParserFromMessage parses a stored message and returns a parser fed
// with its program, initial $variables hydrated from its form state, and
// finished when the message carries an openui:end marker.
func NewParserFromMessage(text string, lib *Library, opts ...Option) *Parser {
	msg := ParseMessage(text)
	opts = append([]Option{WithState(stateAny(msg.FormState))}, opts...)
	p := NewParser(lib, opts...)
	p.Feed(msg.Program)
	if msg.Finished {
		p.Finish()
	}
	return p
}

func stateAny(state map[string]string) map[string]any {
	out := make(map[string]any, len(state))
	for k, v := range state {
		name := k
		if !strings.HasPrefix(name, "$") {
			name = "$" + name
		}
		out[name] = v
	}
	return out
}

// SetState sets a $variable's current value (as if the user changed a
// bound input) and returns the re-evaluated result. It is a no-op after
// Finish, returning the final result unchanged.
func (p *Parser) SetState(name string, value any) *Result {
	if p.finished {
		return p.result
	}
	if !strings.HasPrefix(name, "$") {
		name = "$" + name
	}
	if p.cfg.state == nil {
		p.cfg.state = map[string]any{}
	}
	p.cfg.state[name] = value
	result := p.evaluate(false)
	p.traceResult("setstate "+name, 0, result)
	p.notifyChange(result)
	return result
}

// MergeStatements merges a patch program into a previous program by
// statement name, mirroring mergeStatements in @openuidev/lang-core:
// statements only in the patch are added, statements in both are
// replaced by the patch version, and statements only in the previous
// program are kept. Order is the previous order with new statements
// appended. An incomplete trailing statement in either input is dropped.
func MergeStatements(previous, latest string) string {
	base := parseForMerge(previous)
	patch := parseForMerge(latest)
	order := append([]string(nil), base.order...)
	merged := make(map[string]*statement, len(base.stmts))
	for name, st := range base.stmts {
		merged[name] = st
	}
	for _, name := range patch.order {
		st := patch.stmts[name]
		if st != nil && st.expr != nil && st.expr.kind == nNull {
			delete(merged, name)
			continue
		}
		if _, ok := merged[name]; !ok {
			order = append(order, name)
		}
		merged[name] = st
	}
	order = gcStatements(merged, order)
	var b strings.Builder
	for _, name := range order {
		st, ok := merged[name]
		if !ok {
			continue
		}
		b.WriteString(name)
		b.WriteString(" = ")
		writeNode(&b, st.expr)
		b.WriteString("\n")
	}
	return b.String()
}

func parseForMerge(text string) *program {
	trimmed := prepare(text)
	if strings.TrimSpace(trimmed) == "" {
		return newProgram(nil, 0)
	}
	closed, _ := autoClose(trimmed)
	stmts := parseStatements(closed)
	return newProgram(stmts, len(stmts))
}

func writeNode(b *strings.Builder, n *node) {
	if n == nil {
		b.WriteString("null")
		return
	}
	switch n.kind {
	case nLit:
		b.WriteString(literalText(n.lit))
	case nArray:
		b.WriteByte('[')
		for i, k := range n.kids {
			if i > 0 {
				b.WriteString(", ")
			}
			writeNode(b, k)
		}
		b.WriteByte(']')
	case nObject:
		b.WriteByte('{')
		for i, k := range n.keys {
			if i > 0 {
				b.WriteString(", ")
			}
			if isIdentText(k) {
				b.WriteString(k)
			} else {
				b.WriteString(quoteLang(k))
			}
			b.WriteString(": ")
			if i < len(n.kids) {
				writeNode(b, n.kids[i])
			}
		}
		b.WriteByte('}')
	case nRef, nState:
		b.WriteString(n.name)
	case nCall:
		if n.at {
			b.WriteByte('@')
		}
		b.WriteString(n.name)
		b.WriteByte('(')
		for i, k := range n.kids {
			if i > 0 {
				b.WriteString(", ")
			}
			writeNode(b, k)
		}
		b.WriteByte(')')
	case nBinary:
		b.WriteByte('(')
		writeNode(b, n.kids[0])
		b.WriteByte(' ')
		b.WriteString(n.op)
		b.WriteByte(' ')
		writeNode(b, n.kids[1])
		b.WriteByte(')')
	case nUnary:
		b.WriteString(n.op)
		b.WriteByte('(')
		writeNode(b, n.kids[0])
		b.WriteByte(')')
	case nTernary:
		writeNode(b, n.kids[0])
		b.WriteString(" ? ")
		writeNode(b, n.kids[1])
		b.WriteString(" : ")
		writeNode(b, n.kids[2])
	case nMember:
		writeNodeTarget(b, n.kids[0])
		b.WriteByte('.')
		b.WriteString(n.name)
	case nIndex:
		writeNodeTarget(b, n.kids[0])
		b.WriteByte('[')
		writeNode(b, n.kids[1])
		b.WriteByte(']')
	case nAssign:
		b.WriteString(n.name)
		b.WriteString(" = ")
		if len(n.kids) > 0 {
			writeNode(b, n.kids[0])
		}
	default:
		b.WriteString("null")
	}
}

func writeNodeTarget(b *strings.Builder, n *node) {
	if n != nil && n.kind == nTernary {
		b.WriteByte('(')
		writeNode(b, n)
		b.WriteByte(')')
		return
	}
	writeNode(b, n)
}

func literalText(v any) string {
	switch t := v.(type) {
	case string:
		return quoteLang(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case nil:
		return "null"
	default:
		return fmt.Sprint(v)
	}
}

func isIdentText(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c == '_' || c == '$' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c >= 0x80
		if !ok {
			return false
		}
	}
	return true
}

func quoteLang(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		case '\t':
			b.WriteString("\\t")
		case '\r':
			b.WriteString("\\r")
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, "\\u%04x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

var defaultTerminalLib = TerminalLibrary()

// SupportedComponents returns the sorted names of components with
// dedicated terminal renderings.
func SupportedComponents() []string {
	names := append([]string(nil), defaultTerminalLib.Names()...)
	sort.Strings(names)
	return names
}

// SystemPrompt returns a system prompt for an LLM that teaches the
// supported subset of OpenUI Lang, generated from the terminal library
// (mirroring prompt generation from a LibrarySpec in lang-core).
func SystemPrompt() string {
	return GenerateSystemPrompt(defaultTerminalLib, PromptOptions{
		ToolCalls: true,
		Bindings:  true,
		Examples:  []string{systemPromptExample},
	})
}

// FeedBytes is Feed for byte-slice chunks (for example network reads).
func (p *Parser) FeedBytes(chunk []byte) *Result {
	return p.Feed(string(chunk))
}

// ToolFunc executes a Query tool by name with its evaluated arguments
// object. Register tools with WithTools; results are cached per parser
// by tool name plus arguments JSON. A panicking tool reports a runtime
// error and the query falls back to its declared defaults.
type ToolFunc func(name string, args *Object) any

// WithTools registers host tool implementations for Query calls,
// mirroring lang-core's QueryManager/toolProvider.
func WithTools(tools map[string]ToolFunc) Option {
	return func(c *evalConfig) { c.tools = tools }
}

func callTool(fn ToolFunc, name string, args *Object) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
			result = nil
		}
	}()
	return fn(name, args), nil
}

// SetOnChange registers the change callback at runtime.
func (p *Parser) SetOnChange(fn func(*Result)) { p.onChange = fn }

func (p *Parser) notifyChange(result *Result) {
	if p.onChange == nil || p.notifying || result == nil {
		return
	}
	outline := outlineString(result.Root)
	if outline == p.lastOutline {
		return
	}
	p.lastOutline = outline
	p.notifying = true
	defer func() { p.notifying = false }()
	p.onChange(result)
}

func outlineString(e *Element) string {
	var b strings.Builder
	writeOutline(&b, e, 0)
	return b.String()
}

func writeOutline(b *strings.Builder, e *Element, depth int) {
	if e == nil || depth > 32 {
		return
	}
	b.WriteString(e.Type)
	b.WriteByte('#')
	b.WriteString(e.ID)
	b.WriteByte('{')
	if e.Props != nil {
		for _, k := range e.Props.Keys() {
			v, _ := e.Props.Get(k)
			b.WriteString(k)
			b.WriteByte('=')
			switch t := v.(type) {
			case *Element:
				writeOutline(b, t, depth+1)
			case []any:
				for _, item := range t {
					if el, ok := item.(*Element); ok {
						writeOutline(b, el, depth+1)
					} else {
						b.WriteString(jsString(item))
						b.WriteByte(',')
					}
				}
			case *Binding:
				b.WriteString(t.Name)
			case *Plan:
				for _, s := range t.Steps {
					b.WriteString(s.Name)
					b.WriteByte(',')
				}
			default:
				b.WriteString(jsString(v))
			}
			b.WriteByte(';')
		}
	}
	b.WriteByte('}')
}

// Set resets the parser to a fresh stream containing only text, then
// feeds it (and finishes when complete is true). It mirrors the
// streaming parser's set(fullText, complete?) in lang-core.
func (p *Parser) Set(text string, complete bool) *Result {
	p.raw = nil
	p.scanned = 0
	p.fenced = false
	p.stripped.Reset()
	p.mark = 0
	p.quote = 0
	p.prefix = ""
	p.done = 0
	p.stmts = map[string]*statement{}
	p.order = nil
	p.count = 0
	p.finished = false
	p.result = nil
	p.lastOutline = ""
	result := p.Feed(text)
	if complete {
		result = p.Finish()
	}
	return result
}

// Result returns the current evaluated result without consuming input.
func (p *Parser) Result() *Result {
	if p.finished && p.result != nil {
		return p.result
	}
	return p.evaluate(false)
}

// Close ends the stream (the analogue of runtime unmount): the final
// result is returned and later Feed calls return it unchanged.
func (p *Parser) Close() *Result {
	return p.Finish()
}

// BuildMessage serializes a stored message in the OpenUI 1.0 message
// protocol (the analogue of lang-core's buildMessage).
func BuildMessage(program string, formState map[string]string, finished bool) string {
	var b strings.Builder
	b.WriteString("]]>openui:content\n")
	b.WriteString(program)
	if program != "" && !strings.HasSuffix(program, "\n") {
		b.WriteString("\n")
	}
	if len(formState) > 0 {
		state := NewObject()
		for _, k := range sortedKeysOf(formState) {
			state.Set(k, formState[k])
		}
		ctx := NewObject()
		ctx.Set("formState", state)
		b.WriteString("]]>openui:context ")
		writeJSON(&b, ctx)
		b.WriteString("\n")
	}
	if finished {
		b.WriteString("]]>openui:end\n")
	}
	return b.String()
}

func sortedKeysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// String serializes the message back to stored-message text.
func (m Message) String() string {
	return BuildMessage(m.Program, m.FormState, m.Finished)
}

// JSON renders the result as canonical JSON for inspect/devtools hosts:
// root summary, errors, unresolved/orphans, incomplete, state, queries.
func (r *Result) JSON() ([]byte, error) {
	if r == nil {
		return []byte("null"), nil
	}
	errs := make([]any, 0, len(r.Errors))
	for _, e := range r.Errors {
		errs = append(errs, map[string]any{
			"code": e.Code, "message": e.Message, "component": e.Component,
			"path": e.Path, "statementId": e.Statement, "severity": e.Severity,
			"source": e.Source, "hint": e.Hint,
		})
	}
	queries := make([]any, 0, len(r.Queries))
	for _, q := range r.Queries {
		queries = append(queries, map[string]any{"id": q.ID, "tool": q.Tool, "mutation": q.Mutation})
	}
	out := map[string]any{
		"root":       elementSummary(r.Root),
		"errors":     errs,
		"unresolved": r.Unresolved,
		"orphans":    r.Orphans,
		"incomplete": r.Incomplete,
		"statements": r.Statements,
		"state":      plainForJSON(r.StateMap()),
		"queries":    queries,
	}
	return json.Marshal(out)
}

func elementSummary(e *Element) any {
	if e == nil {
		return nil
	}
	props := map[string]any{}
	if e.Props != nil {
		for _, k := range e.Props.Keys() {
			v, _ := e.Props.Get(k)
			if v == nil {
				continue
			}
			props[k] = plainValue(v)
		}
	}
	return map[string]any{"type": e.Type, "props": props}
}

func plainValue(v any) any {
	switch t := v.(type) {
	case nil, string, float64, bool:
		return t
	case *Element:
		return elementSummary(t)
	case *Binding:
		return map[string]any{"$binding": t.Name}
	case *Plan:
		steps := make([]any, 0, len(t.Steps))
		for _, s := range t.Steps {
			args := make([]any, 0, len(s.Args))
			for _, a := range s.Args {
				if b, ok := a.(*Binding); ok {
					args = append(args, b.Name)
				} else {
					args = append(args, plainValue(a))
				}
			}
			steps = append(steps, map[string]any{"action": s.Name, "args": args})
		}
		return map[string]any{"actions": steps}
	case *Object:
		out := map[string]any{}
		for _, k := range t.Keys() {
			val, _ := t.Get(k)
			out[k] = plainValue(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = plainValue(item)
		}
		return out
	default:
		return plainDeep(v)
	}
}

// reachableOrder filters merged statements to those reachable from the
// entry statement (root, or the first statement whose value is a
// component call), mirroring editing-case garbage collection: statements
// a patch stops referencing are dropped from the merged program.
func gcStatements(merged map[string]*statement, order []string) []string {
	if _, hasRoot := merged["root"]; !hasRoot {
		present := make([]string, 0, len(order))
		for _, name := range order {
			if _, ok := merged[name]; ok {
				present = append(present, name)
			}
		}
		return present
	}
	reach := map[string]bool{"root": true}
	var walk func(n *node)
	walk = func(n *node) {
		if n == nil {
			return
		}
		if n.kind == nRef || n.kind == nState {
			name := n.name
			if !reach[name] {
				reach[name] = true
				if st, ok := merged[name]; ok {
					walk(st.expr)
				}
			}
			return
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(merged["root"].expr)
	out := make([]string, 0, len(order))
	for _, name := range order {
		st, ok := merged[name]
		if !ok {
			continue
		}
		if reach[name] || st.kind == stmtState {
			out = append(out, name)
		}
	}
	return out
}

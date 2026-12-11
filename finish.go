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
	return p.evaluate(false)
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
		if _, ok := merged[name]; !ok {
			order = append(order, name)
		}
		merged[name] = patch.stmts[name]
	}
	var b strings.Builder
	for _, name := range order {
		b.WriteString(name)
		b.WriteString(" = ")
		writeNode(&b, merged[name].expr)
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
	var b strings.Builder
	b.WriteString("Respond with an OpenUI Lang program only, no prose.\n")
	b.WriteString("Rules:\n")
	b.WriteString("- One statement per line: name = Expression. Start with root = Stack([...]) (or Card([...])).\n")
	b.WriteString("- Forward references are allowed; arguments are positional.\n")
	b.WriteString("- Use $variables for reactive state (for example $days = \"7\"), @Filter/@Sort/@Count builtins for data, and Query(\"name\", args, fallback) for data sources.\n")
	b.WriteString("- Unknown components render generically; prefer supported ones.\n")
	b.WriteString("Supported components by group:\n")
	for _, g := range defaultTerminalLib.Groups {
		b.WriteString("- " + g.Name + ": " + strings.Join(g.Components, ", ") + "\n")
	}
	b.WriteString("Key signatures: Stack(children, direction?, gap?) | Card(children, variant?, direction?, gap?) | Table([Col(label, data, type?)]) | BarChart(labels, series, variant?) | Metric(label, value, trend?) | Input(name, placeholder?, type?, rules?, value?) | Select(name, items, placeholder?, rules?, value?) | TextArea(name, placeholder?, rows?, rules?, value?).\n")
	b.WriteString("Series items for charts: Series(name, data), plain arrays, or {label, data} objects.\n")
	return b.String()
}

// FeedBytes is Feed for byte-slice chunks (for example network reads).
func (p *Parser) FeedBytes(chunk []byte) *Result {
	return p.Feed(string(chunk))
}

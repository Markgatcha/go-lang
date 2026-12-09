package golang

import (
	"bufio"
	"fmt"
	"io"
	"iter"
	"maps"
	"strconv"
	"strings"
)

// ToolFunc resolves a Query(...) or Mutation(...) call by name. It receives
// the resolved arguments object (the second argument of the call) and
// returns the value the expression evaluates to. Tools are called during
// resolution, which happens when the assignment version changes, so Query
// tools should be read-only and idempotent.
type ToolFunc func(name string, args *Value) *Value

// ParserOption configures a Parser. See NewParser.
type ParserOption func(*Parser)

// WithTool registers a tool provider for Query/Mutation calls with the
// given name, mirroring the toolProvider prop of the OpenUI reference
// Renderer. Without a registered tool, queries evaluate to their declared
// fallback argument.
func WithTool(name string, fn ToolFunc) ParserOption {
	return func(p *Parser) { p.RegisterTool(name, fn) }
}

// WithTools registers a set of tool providers at once.
func WithTools(tools map[string]ToolFunc) ParserOption {
	return func(p *Parser) {
		for name, fn := range tools {
			p.RegisterTool(name, fn)
		}
	}
}

// WithInitialState hydrates $variables before the stream starts, mirroring
// the reference Renderer's initialState prop. An initial value wins over
// the variable's declared default; SetVariable can still change it later.
func WithInitialState(state map[string]string) ParserOption {
	return func(p *Parser) {
		if p.initial == nil {
			p.initial = map[string]*Value{}
		}
		for name, value := range state {
			if !strings.HasPrefix(name, "$") {
				name = "$" + name
			}
			p.initial[name] = strVal(value)
			if _, ok := p.assigns[name]; !ok {
				p.order = append(p.order, name)
			}
			p.assigns[name] = p.initial[name]
		}
	}
}

// RegisterTool registers (or replaces) a tool provider at runtime.
func (p *Parser) RegisterTool(name string, fn ToolFunc) {
	if p.tools == nil {
		p.tools = map[string]ToolFunc{}
	}
	p.tools[name] = fn
}

// Streaming reports whether the stream is still open (Finish not called).
// It mirrors the isStreaming prop of the reference Renderer: hosts merge
// incremental patches only once streaming finishes.
func (p *Parser) Streaming() bool { return !p.finished }

// Finished reports whether Finish has been called since the last Feed.
func (p *Parser) Finished() bool { return p.finished }

// ParseResult is a snapshot of the latest parse, for debug/inspect hosts
// (the onParseResult hook of the reference Renderer).
type ParseResult struct {
	Root        *Value // resolved root tree, nil before any statement
	Assignments map[string]*Value
	Errors      []string
	State       map[string]string
	Streaming   bool
	Statements  int
	Bytes       int
	ParseErrors int
}

// Result returns the current ParseResult snapshot.
func (p *Parser) Result() ParseResult {
	stmts, bytes, nerrs := p.Stats()
	return ParseResult{
		Root:        p.Root(),
		Assignments: maps.Clone(p.assigns),
		Errors:      p.Errors(),
		State:       p.State(),
		Streaming:   p.Streaming(),
		Statements:  stmts,
		Bytes:       bytes,
		ParseErrors: nerrs,
	}
}

// ActionEvent is one actionable node found in a resolved tree: an
// @ToAssistant/@Set/@Reset/@Run/@OpenUrl call. Hosts use Actions to wire
// interactivity (the onAction hook of the reference Renderer).
type ActionEvent struct {
	Name  string // full action name, e.g. "@ToAssistant"
	Args  []*Value
	Label string // first argument text (message payload, variable, URL)
}

// Actions walks a resolved tree depth-first and collects action events in
// document order. Action([...]) containers are unwrapped: their member
// actions are recorded individually.
func Actions(root *Value) []ActionEvent {
	var out []ActionEvent
	var walk func(v *Value)
	walk = func(v *Value) {
		if v == nil {
			return
		}
		switch v.Kind {
		case KindCall:
			switch v.Str {
			case "@ToAssistant", "@Set", "@Reset", "@Run", "@OpenUrl":
				ev := ActionEvent{Name: v.Str, Args: v.Arr}
				if len(v.Arr) > 0 {
					ev.Label = v.Arr[0].Text()
				}
				out = append(out, ev)
			}
			for _, a := range v.Arr {
				walk(a)
			}
		case KindArray:
			for _, e := range v.Arr {
				walk(e)
			}
		case KindObject:
			for _, k := range v.ObjKeys {
				walk(v.Obj[k])
			}
		case KindBinary:
			walk(v.Left)
			walk(v.Right)
		case KindUnary:
			walk(v.Left)
		case KindTernary:
			walk(v.Cond)
			walk(v.Then)
			walk(v.Else)
		case KindMember:
			walk(v.Left)
		case KindIndex:
			walk(v.Left)
			walk(v.Right)
		}
	}
	walk(root)
	return out
}

// MergeStatements merges a patch program into a previous program by
// statement name, mirroring mergeStatements in @openuidev/lang-core:
// statements only in the patch are added, statements in both are replaced
// by the patch version, and statements only in the previous program are
// kept. Order is the previous order with new statements appended. An
// incomplete trailing statement in either input is dropped.
func MergeStatements(previous, latest string) string {
	base := NewParser()
	base.Feed(previous)
	base.Finish()
	patch := NewParser()
	patch.Feed(latest)
	patch.Finish()
	order := append([]string(nil), base.order...)
	merged := maps.Clone(base.assigns)
	for _, name := range patch.order {
		if _, ok := merged[name]; !ok {
			order = append(order, name)
		}
		merged[name] = patch.assigns[name]
	}
	var b strings.Builder
	for _, name := range order {
		b.WriteString(name)
		b.WriteString(" = ")
		b.WriteString(merged[name].String())
		b.WriteString("\n")
	}
	return b.String()
}

// String returns the value serialized back to OpenUI Lang source. It is a
// faithful round-trip for parsed programs (used by MergeStatements).
func (v *Value) String() string {
	var b strings.Builder
	writeLang(&b, v)
	return b.String()
}

func writeLang(b *strings.Builder, v *Value) {
	if v == nil {
		b.WriteString("null")
		return
	}
	switch v.Kind {
	case KindString:
		b.WriteString(quoteLang(v.Str))
	case KindNumber:
		b.WriteString(strconv.FormatFloat(v.Num, 'f', -1, 64))
	case KindBool:
		if v.Bool {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case KindNull:
		b.WriteString("null")
	case KindRef:
		b.WriteString(v.Str)
	case KindArray:
		b.WriteByte('[')
		for i, e := range v.Arr {
			if i > 0 {
				b.WriteString(", ")
			}
			writeLang(b, e)
		}
		b.WriteByte(']')
	case KindObject:
		b.WriteByte('{')
		for i, k := range v.ObjKeys {
			if i > 0 {
				b.WriteString(", ")
			}
			if isIdentText(k) {
				b.WriteString(k)
			} else {
				b.WriteString(quoteLang(k))
			}
			b.WriteString(": ")
			writeLang(b, v.Obj[k])
		}
		b.WriteByte('}')
	case KindCall:
		b.WriteString(v.Str)
		b.WriteByte('(')
		for i, a := range v.Arr {
			if i > 0 {
				b.WriteString(", ")
			}
			writeLang(b, a)
		}
		b.WriteByte(')')
	case KindBinary:
		b.WriteByte('(')
		writeLang(b, v.Left)
		b.WriteByte(' ')
		b.WriteString(v.Str)
		b.WriteByte(' ')
		writeLang(b, v.Right)
		b.WriteByte(')')
	case KindUnary:
		b.WriteString(v.Str)
		b.WriteByte('(')
		writeLang(b, v.Left)
		b.WriteByte(')')
	case KindTernary:
		writeLang(b, v.Cond)
		b.WriteString(" ? ")
		writeLang(b, v.Then)
		b.WriteString(" : ")
		writeLang(b, v.Else)
	case KindMember:
		writeLangTarget(b, v.Left)
		b.WriteByte('.')
		b.WriteString(v.Str)
	case KindIndex:
		writeLangTarget(b, v.Left)
		b.WriteByte('[')
		writeLang(b, v.Right)
		b.WriteByte(']')
	default:
		b.WriteString("null")
	}
}

func writeLangTarget(b *strings.Builder, v *Value) {
	if v != nil && v.Kind == KindTernary {
		b.WriteByte('(')
		writeLang(b, v)
		b.WriteByte(')')
		return
	}
	writeLang(b, v)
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

// WithOnChange registers a callback invoked with a ParseResult snapshot
// whenever completed statements or $variable changes alter the parse.
// Like the reference runtime's keyed commits, a chunk that completes no
// statement does not fire the callback. The callback must not call Feed.
func WithOnChange(fn func(ParseResult)) ParserOption {
	return func(p *Parser) { p.onChange = fn }
}

// SetOnChange registers the change callback at runtime.
func (p *Parser) SetOnChange(fn func(ParseResult)) { p.onChange = fn }

// Close stops the parser: later Feed and SetVariable calls are no-ops, so
// no further tool calls or change callbacks fire. The last parse remains
// available through Root and Result. Close is idempotent.
func (p *Parser) Close() { p.closed = true }

// Closed reports whether Close has been called.
func (p *Parser) Closed() bool { return p.closed }

func (p *Parser) notifyChange(before int) {
	if p.closed || p.onChange == nil || p.notifying || p.version == before {
		return
	}
	p.notifying = true
	defer func() { p.notifying = false }()
	p.onChange(p.Result())
}

// All returns an iterator over assignments in declaration order, for use
// with range-over-func loops:
//
//	for name, value := range p.All() { ... }
func (p *Parser) All() iter.Seq2[string, *Value] {
	return func(yield func(string, *Value) bool) {
		for _, name := range p.order {
			if v, ok := p.assigns[name]; ok {
				if !yield(name, v) {
					return
				}
			}
		}
	}
}

// Parse is the one-shot convenience form of NewParser: it creates a
// parser, feeds the whole program, and finishes the stream. Use Feed on
// a Parser directly for live LLM streaming.
func Parse(text string, opts ...ParserOption) *Parser {
	p := NewParser(opts...)
	p.Feed(text)
	p.Finish()
	return p
}

// supportedComponents lists every component the terminal renderer handles
// explicitly (rather than via the generic fallback), in sorted order.
var supportedComponents = []string{
	"BarChart", "Button", "Buttons", "Callout", "Card", "CardHeader",
	"CheckBoxGroup", "CheckBoxItem", "CodeBlock", "Col", "Divider",
	"Form", "FormControl", "IconText", "Image", "InlineHeader", "Input",
	"Label", "LineChart", "ListBlock", "ListItem", "Metric", "Modal",
	"RadioGroup", "RadioItem", "Select", "SelectItem", "Separator", "Series", "Skeleton",
	"Slider", "Spacer", "Stack", "Steps", "SwitchGroup", "SwitchItem",
	"TabItem", "Table", "Tabs", "Tag", "TextArea", "TextContent",
}

// SupportedComponents returns the sorted names of components with
// dedicated terminal renderings. Unknown components still render via a
// generic fallback, so prompts may use them, with less fidelity.
func SupportedComponents() []string {
	return append([]string(nil), supportedComponents...)
}

// SystemPrompt returns a system prompt for an LLM that teaches the
// supported subset of OpenUI Lang, mirroring prompt generation from a
// library spec in @openuidev/lang-core.
func SystemPrompt() string {
	return "Respond with an OpenUI Lang program only, no prose.\n" +
		"Rules:\n" +
		"- One statement per line: name = Expression. Start with root = Stack([...]) (or Card([...])).\n" +
		"- Forward references are allowed; arguments are positional.\n" +
		"- Use $variables for reactive state (for example $days = \"7\"), @Filter/@Sort/@Count builtins for data, and Query(\"name\", args, fallback) for data sources.\n" +
		"- Unknown components render generically; prefer supported ones.\n" +
		"Supported components by group:\n" + groupedComponents() + "\n" +
		"Key signatures: Stack(children, direction?, gap?) | Card(children, variant?, direction?, gap?) | Table([Col(label, data, type?)]) | BarChart(labels, series, variant?) | Metric(label, value, trend?) | Input(name, placeholder?, type?, rules?, value?) | Select(name, items, placeholder?, rules?, value?) | TextArea(name, placeholder?, rows?, rules?, value?).\n" +
		"Series items for charts: Series(name, data), plain arrays, or {label, data} objects.\n"
}

// componentGroups mirrors the componentGroups concept in OpenUI's
// createLibrary: grouping components in the generated prompt helps the
// model locate relevant components quickly.
var componentGroups = []struct {
	Name       string
	Components []string
}{
	{"Layout", []string{"Stack", "Card", "CardHeader", "Modal", "Divider", "Separator", "Spacer"}},
	{"Text", []string{"TextContent", "Label", "IconText", "InlineHeader", "CodeBlock"}},
	{"Forms", []string{"Form", "FormControl", "Input", "TextArea", "Select", "SelectItem", "Slider", "CheckBoxGroup", "CheckBoxItem", "RadioGroup", "RadioItem", "SwitchGroup", "SwitchItem", "Button", "Buttons"}},
	{"Data", []string{"Table", "Col", "BarChart", "LineChart", "Series", "Metric"}},
	{"Feedback", []string{"Callout", "Tag", "Skeleton"}},
	{"Media and lists", []string{"Image", "ListBlock", "ListItem", "Steps"}},
	{"Navigation", []string{"Tabs", "TabItem"}},
}

func groupedComponents() string {
	var b strings.Builder
	for _, g := range componentGroups {
		b.WriteString("- " + g.Name + ": " + strings.Join(g.Components, ", ") + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// FeedReader streams a program from r line by line (for example an LLM
// HTTP response body), feeding each line as it arrives, and finishes the
// stream at EOF. It is a no-op (returning nil) on a closed parser.
func (p *Parser) FeedReader(r io.Reader) error {
	if p.closed {
		return nil
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		p.Feed(scanner.Text() + "\n")
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	p.Finish()
	return nil
}

// Package golang is a streaming OpenUI Lang engine for Go.
//
// A Parser is built from a Library (see LoadLibrary and
// TerminalLibrary): the component specs a program may call, with
// positional arguments mapped to named props. Feed streams a response
// chunk at a time; each call returns a *Result -- the evaluated element
// tree, the $state it declares, the Query/Mutation calls it wants, any
// errors, and whether more text may complete it. The terminal Renderer
// (render.go) draws a Result as native terminal UI. The parser core is
// renderer agnostic, so the same Result can later target other
// surfaces.
package golang

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Result is what a program evaluates to at one moment: the tree to render,
// the state it declares, the tool calls it wants, and what is wrong with it.
// A Result is a snapshot; the next chunk fed to a Parser gives a new one.
type Result struct {
	// Root is the entry component, or nil when nothing renders.
	Root *Element
	// Errors lists the problems found, in the order they were met.
	Errors []Error
	// Unresolved lists the references to statements that do not exist.
	Unresolved []string
	// Orphans lists the statements that are declared but never rendered.
	Orphans []string
	// Incomplete reports that the program ended inside a string or a
	// bracket: more text may complete it.
	Incomplete bool
	// State lists the $variables the program declares, in declaration
	// order, with their defaults.
	State []StateVar
	// Queries lists the Query and Mutation statements, in order.
	Queries []Query
	// Statements counts the statements read, a repeated name included.
	Statements int

	lib *Library
}

// StateMap returns the declared $variables and their defaults as a map.
func (r *Result) StateMap() map[string]any {
	m := make(map[string]any, len(r.State))
	for _, v := range r.State {
		m[v.Name] = v.Value
	}
	return m
}

// StateVar is one $variable the program declares, and its default.
type StateVar struct {
	// Name includes the $.
	Name string
	// Value is the default evaluated once, when the declaration was read.
	Value any
}

// Query is a Query or Mutation statement: a tool call the program declares
// (language.md, section 3.5). The host runs it and hands the result back.
type Query struct {
	// ID is the statement's name, which references resolve through.
	ID string
	// Tool is the name of the tool to call.
	Tool string
	// Mutation tells a Mutation from a Query.
	Mutation bool

	args, defaults *node
}

// Parser reads one streamed response a chunk at a time (language.md,
// section 4). Each Feed returns what the program received so far evaluates
// to: a statement renders as soon as the newline that ends it arrives, and
// a half-received statement renders what there is of it.
//
// A Parser is not safe for concurrent use. Create one with NewParser.
type Parser struct {
	lib *Library
	cfg evalConfig

	raw []byte
	// scanned is how far into raw the text was checked for a fence.
	scanned int
	// fenced is set once a markdown fence appears: fences move text
	// around, so the whole response is prepared again on every feed.
	fenced bool
	// stripped holds raw[:mark] with the comments removed, whole lines
	// only; quote is the string state at mark.
	stripped []byte
	mark     int
	quote    byte

	// prefix is the part of the prepared text whose statements are read,
	// kept to detect that the text moved.
	prefix string
	// done is how far into the prepared text statements are complete.
	done int
	// stmts are the completed statements, by name, in first-seen order.
	stmts map[string]*statement
	order []string
	// count is how many statements were read, repeated names included.
	count int

	finished    bool
	result      *Result
	onChange    func(*Result)
	lastOutline string
	notifying   bool
}

// Option configures a Parser.
type Option func(*evalConfig)

// WithFunctions gives a library's functions their implementations, by
// name. A library function without one evaluates to its arguments.
func WithFunctions(fns map[string]Function) Option {
	return func(c *evalConfig) { c.functions = fns }
}

// WithState makes $variables read the given values, by name with the $,
// instead of their declared defaults.
func WithState(state map[string]any) Option {
	return func(c *evalConfig) { c.state = state }
}

// WithTrace writes per-Feed diagnostics to w: chunk/total byte
// counts, statement counts, the root type, and every error with its
// hint. It is the first stop when a streamed program renders
// unexpectedly - feed the same chunks again with tracing on and
// compare against a batch Parse.
func WithTrace(w io.Writer) Option {
	return func(c *evalConfig) { c.trace = w }
}

// NewParser returns a parser for one response written against lib. A nil
// library accepts no components: every call is unknown.
func NewParser(lib *Library, opts ...Option) *Parser {
	p := &Parser{lib: lib, stmts: map[string]*statement{}}
	for _, o := range opts {
		o(&p.cfg)
	}
	if p.cfg.state == nil {
		p.cfg.state = map[string]any{}
	}
	return p
}

// Parse reads a complete program and returns what it evaluates to.
func Parse(text string, lib *Library, opts ...Option) *Result {
	var cfg evalConfig
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.state == nil {
		cfg.state = map[string]any{}
	}
	trimmed := prepare(text)
	if trimmed == "" {
		return emptyResult(lib, true)
	}
	closed, incomplete := autoClose(trimmed)
	stmts := parseStatements(closed)
	if len(stmts) == 0 {
		return emptyResult(lib, incomplete)
	}
	return evaluateProgram(newProgram(stmts, len(stmts)), lib, &cfg, incomplete)
}

func emptyResult(lib *Library, incomplete bool) *Result {
	return &Result{Incomplete: incomplete, lib: lib}
}

// Feed adds the next chunk of the response and returns the new result. The
// returned Result is valid until the next call.
func (p *Parser) Feed(chunk string) *Result {
	if p.finished {
		return p.result
	}
	p.raw = append(p.raw, chunk...)
	result := p.evaluate(false)
	p.traceResult("feed", len(chunk), result)
	p.notifyChange(result)
	return result
}

// Finish ends the response: the text received so far is all of it. The
// result is final, and later chunks are ignored.
func (p *Parser) Finish() *Result {
	if !p.finished {
		p.finished = true
		p.result = p.evaluate(true)
		p.traceResult("finish", 0, p.result)
		p.notifyChange(p.result)
	}
	return p.result
}

// Text returns the response received so far.
func (p *Parser) Text() string { return string(p.raw) }

// newProgram builds a program from statements in order. A repeated name
// keeps the place of its first statement and the value of its last.
func newProgram(stmts []*statement, count int) *program {
	prog := &program{stmts: make(map[string]*statement, len(stmts)), count: count}
	for _, s := range stmts {
		prog.add(s, false)
	}
	return prog
}

// add records a statement; pending marks one from the half-received tail.
func (p *program) add(s *statement, pending bool) {
	name := s.name
	if pending {
		if p.pending == nil {
			p.pending = map[string]*statement{}
		}
		if _, ok := p.pending[name]; !ok {
			p.pendingOrder = append(p.pendingOrder, name)
		}
		p.pending[name] = s
		if _, ok := p.stmts[name]; ok {
			return
		}
	} else {
		if _, ok := p.stmts[name]; !ok {
			p.order = append(p.order, name)
		}
		p.stmts[name] = s
	}
}

// evaluate reads what the response received so far evaluates to.
func (p *Parser) evaluate(final bool) *Result {
	prog, _, incomplete := p.read(final)
	if prog == nil {
		return emptyResult(p.lib, incomplete)
	}
	return evaluateProgram(prog, p.lib, &p.cfg, incomplete)
}

// read brings the completed statements up to date with the text received
// and returns the program: the completed statements, with the pending tail
// laid over them. It returns nil when there is no statement at all.
func (p *Parser) read(final bool) (*program, string, bool) {
	var stable, tail string
	if p.fenced {
		stable = prepare(string(p.raw))
		if !strings.HasPrefix(stable, p.prefix) {
			// The text moved under the statements read so far: read again.
			p.done, p.prefix = 0, ""
			clear(p.stmts)
			p.order, p.count = nil, 0
		}
		tail = ""
	} else {
		if !final {
			p.checkFence()
		}
		stable, tail = p.strip(final)
	}
	var sc scanner
	var spans []span
	sc.begin(p.done)
	spans, _ = sc.scan(stable[p.done:], p.done, false, spans)
	// The half-received last line continues the statement being read.
	spans, pend := sc.scan(tail, len(stable), final, spans)
	prog := &program{stmts: p.stmts, order: p.order, count: p.count}
	for _, sp := range spans {
		for _, s := range parseStatements(slice(stable, tail, sp.start, sp.end)) {
			p.count++
			prog.count++
			prog.add(s, false)
		}
	}
	p.done = pend
	p.order = prog.order
	incomplete := sc.quote != 0 || sc.depth > 0 || sc.ternary > 0
	if p.fenced {
		p.prefix = strings.Clone(stable[:pend])
	}

	// The pending tail: what follows the last completed statement.
	var pendingText string
	if pend < len(stable) {
		pendingText = stable[pend:]
	}
	pendingText = trimSpace(pendingText + tail)
	if pendingText == "" {
		if p.count == 0 {
			return nil, "", true
		}
		return prog, "", incomplete
	}
	closed, incomplete := autoClose(pendingText)
	pending := parseStatements(closed)
	prog.count += len(pending)
	if len(pending) == 0 {
		if p.count == 0 {
			return nil, "", incomplete
		}
		return prog, "", incomplete
	}
	// New names render as they arrive. A half-received statement does not
	// replace one of the same name that is already complete.
	for _, s := range pending {
		if incomplete {
			if _, ok := prog.stmts[s.name]; ok {
				continue
			}
		}
		s.pending = true
		prog.add(s, true)
	}
	if final {
		return prog, "", incomplete
	}
	// A $name ending the raw text may still be growing, as $d grows into
	// $dishes: it is not declared until the whole name appears in the
	// pending text, or the stream is complete.
	tailName := trailingStateName(string(p.raw))
	if tailName != "" && (!strings.HasSuffix(pendingText, tailName) ||
		mentions(pendingText[:len(pendingText)-len(tailName)], tailName)) {
		tailName = ""
	}
	prog.trailingState = tailName
	return prog, tailName, incomplete
}

// checkFence notices a markdown fence in the text received. From then on
// the response is prepared as a whole, since a fence can move the program.
func (p *Parser) checkFence() {
	from := p.scanned - 2
	if from < 0 {
		from = 0
	}
	if bytes.Contains(p.raw[from:], fence) {
		// What was read so far sits at other offsets now.
		p.fenced = true
		p.done, p.prefix = 0, ""
		clear(p.stmts)
		p.order, p.count = nil, 0
		return
	}
	p.scanned = len(p.raw)
}

var fence = []byte("```")

// strip removes comments from the complete lines received so far, which
// stay removed, and returns the prepared text as two parts: the lines that
// are final, and the half-received last line after them.
func (p *Parser) strip(final bool) (stable, tail string) {
	raw := p.raw
	for {
		nl := bytes.IndexByte(raw[p.mark:], '\n')
		if nl < 0 {
			break
		}
		p.stripped = append(p.stripped, stripCommentLine(string(raw[p.mark:p.mark+nl]), &p.quote)...)
		p.stripped = append(p.stripped, '\n')
		p.mark += nl + 1
	}
	rest := raw[p.mark:]
	if len(rest) == 0 {
		return string(p.stripped), ""
	}
	quote := p.quote
	tail = stripCommentLine(string(rest), &quote)
	if final {
		p.stripped = append(p.stripped, tail...)
		p.mark = len(raw)
		p.quote = quote
		tail = ""
	}
	return string(p.stripped), tail
}

// slice returns text[start:end] of text held in two parts.
func slice(stable, tail string, start, end int) string {
	if end <= len(stable) {
		return stable[start:end]
	}
	if start >= len(stable) {
		return tail[start-len(stable) : end-len(stable)]
	}
	return stable[start:] + tail[:end-len(stable)]
}

// traceResult writes one diagnostic block for an evaluation when
// tracing is enabled (see WithTrace).
func (p *Parser) traceResult(phase string, chunkBytes int, result *Result) {
	w := p.cfg.trace
	if w == nil || result == nil {
		return
	}
	root := "-"
	if result.Root != nil {
		root = result.Root.Type
	}
	fmt.Fprintf(w, "[trace] %s +%dB total=%dB stmts=%d incomplete=%v root=%s errors=%d\n",
		phase, chunkBytes, len(p.raw), result.Statements, result.Incomplete, root, len(result.Errors))
	for _, e := range result.Errors {
		fmt.Fprintf(w, "[trace] error code=%s stmt=%q comp=%s msg=%s hint=%s\n",
			e.Code, e.Statement, e.Component, e.Message, e.Hint)
	}
	if len(result.Unresolved) > 0 {
		fmt.Fprintf(w, "[trace] unresolved: %s\n", strings.Join(result.Unresolved, ", "))
	}
	if len(result.Orphans) > 0 {
		fmt.Fprintf(w, "[trace] orphans: %s\n", strings.Join(result.Orphans, ", "))
	}
}

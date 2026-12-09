// Package golang is a streaming OpenUI Lang renderer for Go.
//
// OpenUI Lang is a line-oriented expression language: an LLM streams
// statements such as
//
//	root = Stack([title, form])
//	title = TextContent("Sign up", "large-heavy")
//
// and a renderer turns each completed statement into native UI. This
// package parses the stream incrementally (partial lines and split tokens
// are buffered), resolves references (including forward references), and
// renders the component tree as terminal UI. The parser core is renderer
// agnostic, so the same AST can later target other surfaces. The public API mirrors the reference Renderer:
// functional options, tool providers for Query/Mutation, initial
// $state, keyed change callbacks, parse snapshots, collected actions,
// incremental MergeStatements, and the 1.0 message protocol.
package golang

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Kind identifies the shape of a parsed Value.
type Kind int

const (
	KindString Kind = iota
	KindNumber
	KindBool
	KindNull
	KindArray
	KindObject
	KindRef
	KindCall
	KindBinary
	KindUnary
	KindTernary
	KindMember
	KindIndex
)

// Value is one parsed OpenUI Lang expression.
type Value struct {
	Kind    Kind
	Str     string            // KindString payload, KindRef name, KindCall name
	Num     float64           // KindNumber payload
	Bool    bool              // KindBool payload
	Arr     []*Value          // KindArray items, KindCall arguments
	Obj     map[string]*Value // KindObject members
	ObjKeys []string          // KindObject member order
	Op      string            // KindBinary/KindUnary operator, KindMember field
	Left    *Value            // KindBinary/KindUnary operand, KindMember/KindIndex target
	Right   *Value            // KindBinary right operand, KindIndex index
	Cond    *Value            // KindTernary condition
	Then    *Value            // KindTernary then branch
	Else    *Value            // KindTernary else branch
}

func strVal(s string) *Value { return &Value{Kind: KindString, Str: s} }

// Text returns a display string for scalars and a compact summary for
// composite values. It never recurses into nested calls deeply.
func (v *Value) Text() string {
	if v == nil {
		return ""
	}
	switch v.Kind {
	case KindString, KindRef:
		return v.Str
	case KindNumber:
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	case KindBool:
		if v.Bool {
			return "true"
		}
		return "false"
	case KindNull:
		return "null"
	case KindArray:
		parts := make([]string, 0, len(v.Arr))
		for _, e := range v.Arr {
			parts = append(parts, e.Text())
		}
		return strings.Join(parts, ", ")
	case KindObject:
		if s, ok := v.objLabel(); ok {
			return s
		}
		if len(v.ObjKeys) > 0 {
			return v.Obj[v.ObjKeys[0]].Text()
		}
		return "{}"
	case KindCall:
		if v.Str == "__missing__" {
			return ""
		}
		if len(v.Arr) > 0 {
			return v.Arr[0].Text()
		}
		return v.Str
	}
	return ""
}

func (v *Value) objLabel() (string, bool) {
	for _, k := range []string{"label", "title", "name", "value"} {
		if e, ok := v.Obj[k]; ok {
			return e.Text(), true
		}
	}
	return "", false
}

// Arg returns the i-th call argument or array item, or nil.
func (v *Value) Arg(i int) *Value {
	if v == nil || i < 0 || i >= len(v.Arr) {
		return nil
	}
	return v.Arr[i]
}

func arrItems(v *Value) []*Value {
	if v == nil {
		return nil
	}
	if v.Kind == KindArray {
		return v.Arr
	}
	return []*Value{v}
}

// Parser incrementally parses an OpenUI Lang stream. Feed chunks as they
// arrive (any split points are fine); call Finish at end of stream.
// A Parser is not safe for concurrent use; give each goroutine or
// stream its own Parser (like bytes.Buffer).
type Parser struct {
	buf        []byte
	assigns    map[string]*Value
	order      []string
	errs       []string
	bytes      int
	version    int
	cachedRoot *Value
	cachedVer  int
	finished   bool
	tools      map[string]ToolFunc
	initial    map[string]*Value
	onChange   func(ParseResult)
	closed     bool
	notifying  bool
}

// NewParser returns an empty streaming parser.
func NewParser(opts ...ParserOption) *Parser {
	p := &Parser{assigns: map[string]*Value{}}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Feed consumes one chunk of the stream and returns the names of
// statements completed by this chunk.
func (p *Parser) Feed(chunk string) []string {
	return p.feedBytes([]byte(chunk))
}

// FeedBytes is Feed for byte-slice chunks (for example network reads),
// avoiding a string conversion copy.
func (p *Parser) FeedBytes(chunk []byte) []string {
	return p.feedBytes(chunk)
}

func (p *Parser) feedBytes(chunk []byte) []string {
	if p.closed {
		return nil
	}
	p.bytes += len(chunk)
	p.finished = false
	p.buf = append(p.buf, chunk...)
	before := p.version
	changed := p.drain(false)
	p.notifyChange(before)
	return changed
}

// Finish flushes any trailing statement without a final newline.
func (p *Parser) Finish() []string {
	before := p.version
	changed := p.drain(true)
	p.finished = true
	p.notifyChange(before)
	return changed
}

// Assignments returns the current name → expression map.
func (p *Parser) Assignments() map[string]*Value { return p.assigns }

// Errors returns recoverable parse errors (bad lines are skipped so one
// bad statement never blocks the rest of the stream).
func (p *Parser) Errors() []string { return append([]string(nil), p.errs...) }

// Stats returns statement and byte counts.
func (p *Parser) Stats() (statements, bytes int, errs int) {
	return len(p.assigns), p.bytes, len(p.errs)
}

// Root resolves the entry expression: the "root" assignment if present,
// otherwise the first assignment whose value is a component call,
// otherwise the first assignment.
func (p *Parser) Root() *Value {
	if p.cachedRoot != nil && p.cachedVer == p.version {
		return p.cachedRoot
	}
	var root *Value
	if v, ok := p.assigns["root"]; ok {
		root = v
	} else {
		for _, name := range p.order {
			if p.assigns[name].Kind == KindCall {
				root = p.assigns[name]
				break
			}
		}
		if root == nil && len(p.order) > 0 {
			root = p.assigns[p.order[0]]
		}
	}
	if root == nil {
		return nil
	}
	p.cachedRoot = p.Resolve(root)
	p.cachedVer = p.version
	return p.cachedRoot
}

// Resolve deep-resolves references in v against current assignments.
// Missing references become __missing__ calls; reference cycles are cut.
func (p *Parser) Resolve(v *Value) *Value {
	return resolve(v, p.assigns, nil, p.tools, 0)
}

func resolve(v *Value, assigns map[string]*Value, bindings map[string]*Value, tools map[string]ToolFunc, depth int) *Value {
	if v == nil {
		return nil
	}
	if depth > 256 {
		return &Value{Kind: KindCall, Str: "__missing__", Arr: []*Value{strVal("cycle")}}
	}
	switch v.Kind {
	case KindRef:
		if bindings != nil {
			if t, ok := bindings[v.Str]; ok {
				return resolve(t, assigns, bindings, tools, depth+1)
			}
		}
		if t, ok := assigns[v.Str]; ok {
			return resolve(t, assigns, bindings, tools, depth+1)
		}
		return &Value{Kind: KindCall, Str: "__missing__", Arr: []*Value{strVal(v.Str)}}
	case KindArray:
		// While streaming, unresolved references inside arrays are left
		// out (OpenUI Lang spec), instead of rendering placeholders.
		out := &Value{Kind: KindArray}
		for _, e := range v.Arr {
			if e != nil && e.Kind == KindRef && !refDefined(e.Str, assigns, bindings) {
				continue
			}
			r := resolve(e, assigns, bindings, tools, depth+1)
			if r != nil && r.Kind == KindNull {
				continue
			}
			out.Arr = append(out.Arr, r)
		}
		return out
	case KindObject:
		out := &Value{Kind: KindObject, Obj: map[string]*Value{}, ObjKeys: slices.Clone(v.ObjKeys)}
		for _, k := range v.ObjKeys {
			out.Obj[k] = resolve(v.Obj[k], assigns, bindings, tools, depth+1)
		}
		return out
	case KindMember:
		return memberOf(resolve(v.Left, assigns, bindings, tools, depth+1), v.Str)
	case KindIndex:
		target := resolve(v.Left, assigns, bindings, tools, depth+1)
		idx := resolve(v.Right, assigns, bindings, tools, depth+1)
		return indexOf(target, idx)
	case KindBinary:
		return evalBinary(v, assigns, bindings, tools, depth)
	case KindUnary:
		operand := resolve(v.Left, assigns, bindings, tools, depth+1)
		if v.Str == "!" {
			return &Value{Kind: KindBool, Bool: !truthy(operand)}
		}
		if operand != nil && operand.Kind == KindNumber {
			return &Value{Kind: KindNumber, Num: -operand.Num}
		}
		return strVal("")
	case KindTernary:
		if truthy(resolve(v.Cond, assigns, bindings, tools, depth+1)) {
			return resolve(v.Then, assigns, bindings, tools, depth+1)
		}
		if v.Else == nil {
			return &Value{Kind: KindNull}
		}
		return resolve(v.Else, assigns, bindings, tools, depth+1)
	case KindCall:
		return resolveCall(v, assigns, bindings, tools, depth)
	default:
		return v
	}
}

// ---- expression parser ----

type parseErr struct {
	msg        string
	incomplete bool
}

func (e *parseErr) Error() string { return e.msg }

type exprParser struct {
	s     []byte
	i     int
	final bool
}

func (p *Parser) drain(final bool) []string {
	var changed []string
	for {
		start := skipSpaceAndComments(p.buf, 0)
		rest := p.buf[start:]
		if len(bytes.TrimSpace(rest)) == 0 {
			if !final {
				p.buf = p.buf[:0]
				return changed
			}
			p.buf = p.buf[:0]
			return changed
		}
		if !final && !hasStatementBoundary(rest) {
			// No depth-0 newline yet: the statement cannot be
			// complete. Skip the parse attempt entirely (this is
			// the byte-at-a-time streaming fast path).
			p.buf = rest
			return changed
		}
		ep := &exprParser{s: rest, final: final}
		name, val, perr := ep.parseStatement()
		if perr != nil {
			var pe *parseErr
			if errors.As(perr, &pe) && pe.incomplete && !final {
				p.buf = rest
				return changed
			}
			preview := rest
			if nl := bytes.IndexByte(rest, '\n'); nl >= 0 {
				preview = rest[:nl]
			}
			p.errs = append(p.errs, fmt.Sprintf("%s: %s", string(preview), perr.Error()))
			// Drop the offending line and keep going (streaming reliability).
			if idx := bytes.IndexByte(rest, '\n'); idx >= 0 {
				p.buf = rest[idx+1:]
				continue
			}
			p.buf = p.buf[:0]
			return changed
		}
		if _, existed := p.assigns[name]; !existed {
			p.order = append(p.order, name)
		}
		if strings.HasPrefix(name, "$") {
			if iv, ok := p.initial[name]; ok {
				val = iv
			}
		}
		p.assigns[name] = val
		p.version++
		changed = append(changed, name)
		if start+ep.i > 4096 {
			p.buf = append([]byte(nil), p.buf[start+ep.i:]...)
		} else {
			p.buf = rest[ep.i:]
		}
	}
}

func skipSpaceAndComments(s []byte, i int) int {
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		break
	}
	return i
}

func (ep *exprParser) skipWS() { ep.i = skipSpaceAndComments(ep.s, ep.i) }

func (ep *exprParser) eofErr(what string) error {
	if !ep.final {
		return &parseErr{msg: "unexpected end of input waiting for " + what, incomplete: true}
	}
	return &parseErr{msg: "unexpected end of input waiting for " + what}
}

func (ep *exprParser) atLineBoundary() bool {
	j := ep.i
	for j > 0 && (ep.s[j-1] == ' ' || ep.s[j-1] == '\t' || ep.s[j-1] == '\r') {
		j--
	}
	return j > 0 && ep.s[j-1] == '\n'
}

func (ep *exprParser) parseStatement() (string, *Value, error) {
	ep.skipWS()
	name, err := ep.parseIdent()
	if err != nil {
		return "", nil, err
	}
	ep.skipWS()
	if ep.i >= len(ep.s) {
		return "", nil, ep.eofErr("'='")
	}
	if ep.s[ep.i] != '=' {
		return "", nil, &parseErr{msg: fmt.Sprintf("expected '=' after %q, found %q", name, string(ep.s[ep.i]))}
	}
	ep.i++
	val, err := ep.parseValue()
	if err != nil {
		return "", nil, err
	}
	return name, val, nil
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func (ep *exprParser) parseIdent() (string, error) {
	ep.skipWS()
	if ep.i >= len(ep.s) {
		return "", ep.eofErr("identifier")
	}
	start := ep.i
	if ep.s[ep.i] == '$' {
		ep.i++
		if ep.i >= len(ep.s) {
			return "", ep.eofErr("identifier after '$'")
		}
	}
	isIdentByte := func(c byte) bool {
		return c == '_' || c == '$' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c >= 0x80
	}
	if c := ep.s[ep.i]; !(c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c >= 0x80) {
		return "", &parseErr{msg: fmt.Sprintf("expected identifier, found %q", string(c))}
	}
	for ep.i < len(ep.s) && isIdentByte(ep.s[ep.i]) {
		ep.i++
	}
	if ep.i >= len(ep.s) && !ep.final {
		// Identifier may continue in the next chunk.
		return "", &parseErr{msg: "identifier may continue", incomplete: true}
	}
	return string(ep.s[start:ep.i]), nil
}

func (ep *exprParser) parseValue() (*Value, error) {
	return ep.parseTernary()
}

func (ep *exprParser) parseTernary() (*Value, error) {
	cond, err := ep.parseBinary(0)
	if err != nil {
		return nil, err
	}
	ep.skipWS()
	if ep.i >= len(ep.s) {
		if !ep.final && !ep.atLineBoundary() {
			return nil, ep.eofErr("end of expression")
		}
		return cond, nil
	}
	if ep.s[ep.i] != '?' {
		return cond, nil
	}
	ep.i++
	thenV, err := ep.parseTernary()
	if err != nil {
		return nil, err
	}
	ep.skipWS()
	if ep.i >= len(ep.s) {
		return nil, ep.eofErr("':' in ternary")
	}
	if ep.s[ep.i] != ':' {
		return nil, &parseErr{msg: fmt.Sprintf("expected ':' in ternary, found %q", string(ep.s[ep.i]))}
	}
	ep.i++
	elseV, err := ep.parseTernary()
	if err != nil {
		return nil, err
	}
	return &Value{Kind: KindTernary, Cond: cond, Then: thenV, Else: elseV}, nil
}

func (ep *exprParser) peekOp() (op string, prec int, n int, ok bool) {
	rest := ep.s[ep.i:]
	if len(rest) == 0 || bytes.HasPrefix(rest, []byte("//")) {
		return "", 0, 0, false
	}
	if len(rest) >= 2 {
		switch string(rest[:2]) {
		case "||":
			return "||", 1, 2, true
		case "&&":
			return "&&", 2, 2, true
		case "==":
			return "==", 3, 2, true
		case "!=":
			return "!=", 3, 2, true
		case "<=":
			return "<=", 4, 2, true
		case ">=":
			return ">=", 4, 2, true
		}
	}
	switch rest[0] {
	case '<':
		return "<", 4, 1, true
	case '>':
		return ">", 4, 1, true
	case '+':
		return "+", 5, 1, true
	case '-':
		return "-", 5, 1, true
	case '*':
		return "*", 6, 1, true
	case '/':
		return "/", 6, 1, true
	case '%':
		return "%", 6, 1, true
	}
	return "", 0, 0, false
}

func (ep *exprParser) parseBinary(minPrec int) (*Value, error) {
	left, err := ep.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		ep.skipWS()
		if ep.i >= len(ep.s) {
			if !ep.final && !ep.atLineBoundary() {
				return nil, ep.eofErr("end of expression")
			}
			return left, nil
		}
		op, prec, n, ok := ep.peekOp()
		if !ok || prec < minPrec {
			return left, nil
		}
		ep.i += n
		right, err := ep.parseBinary(prec + 1)
		if err != nil {
			return nil, err
		}
		left = &Value{Kind: KindBinary, Str: op, Left: left, Right: right}
	}
}

func (ep *exprParser) parseUnary() (*Value, error) {
	ep.skipWS()
	if ep.i < len(ep.s) && ep.s[ep.i] == '!' {
		ep.i++
		operand, err := ep.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Value{Kind: KindUnary, Str: "!", Left: operand}, nil
	}
	if ep.i < len(ep.s) && ep.s[ep.i] == '-' {
		nextIsDigit := ep.i+1 < len(ep.s) && ep.s[ep.i+1] >= '0' && ep.s[ep.i+1] <= '9'
		if !nextIsDigit {
			ep.i++
			operand, err := ep.parseUnary()
			if err != nil {
				return nil, err
			}
			return &Value{Kind: KindUnary, Str: "-", Left: operand}, nil
		}
	}
	return ep.parsePostfix()
}

func (ep *exprParser) parsePostfix() (*Value, error) {
	v, err := ep.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		ep.skipWS()
		if ep.i >= len(ep.s) {
			if !ep.final && !ep.atLineBoundary() {
				return nil, ep.eofErr("end of expression")
			}
			return v, nil
		}
		switch ep.s[ep.i] {
		case '.':
			ep.i++
			ep.skipWS()
			if ep.i >= len(ep.s) {
				return nil, ep.eofErr("field name after '.'")
			}
			var field string
			if c := ep.s[ep.i]; c >= '0' && c <= '9' {
				start := ep.i
				for ep.i < len(ep.s) && ep.s[ep.i] >= '0' && ep.s[ep.i] <= '9' {
					ep.i++
				}
				field = string(ep.s[start:ep.i])
			} else {
				f, ferr := ep.parseIdent()
				if ferr != nil {
					return nil, ferr
				}
				field = f
			}
			v = &Value{Kind: KindMember, Left: v, Str: field}
		case '[':
			ep.i++
			idx, ierr := ep.parseTernary()
			if ierr != nil {
				return nil, ierr
			}
			ep.skipWS()
			if ep.i >= len(ep.s) {
				return nil, ep.eofErr("']'")
			}
			if ep.s[ep.i] != ']' {
				return nil, &parseErr{msg: fmt.Sprintf("expected ']' in index, found %q", string(ep.s[ep.i]))}
			}
			ep.i++
			v = &Value{Kind: KindIndex, Left: v, Right: idx}
		default:
			return v, nil
		}
	}
}

func (ep *exprParser) parsePrimary() (*Value, error) {
	ep.skipWS()
	if ep.i >= len(ep.s) {
		return nil, ep.eofErr("value")
	}
	c := ep.s[ep.i]
	switch {
	case c == '"':
		return ep.parseString()
	case c == '[':
		return ep.parseArray()
	case c == '{':
		return ep.parseObject()
	case c == '(':
		ep.i++
		v, err := ep.parseTernary()
		if err != nil {
			return nil, err
		}
		ep.skipWS()
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("')'")
		}
		if ep.s[ep.i] != ')' {
			return nil, &parseErr{msg: fmt.Sprintf("expected ')' found %q", string(ep.s[ep.i]))}
		}
		ep.i++
		return v, nil
	case c == '@':
		ep.i++
		name, err := ep.parseIdent()
		if err != nil {
			return nil, err
		}
		args, err := ep.parseArgs()
		if err != nil {
			return nil, err
		}
		return &Value{Kind: KindCall, Str: "@" + name, Arr: args}, nil
	case c == '$':
		name, err := ep.parseIdent()
		if err != nil {
			return nil, err
		}
		return &Value{Kind: KindRef, Str: name}, nil
	case c == '-' || (c >= '0' && c <= '9'):
		return ep.parseNumber()
	case isIdentStart(rune(c)):
		name, err := ep.parseIdent()
		if err != nil {
			return nil, err
		}
		save := ep.i
		ep.skipWS()
		if ep.i < len(ep.s) && ep.s[ep.i] == '(' {
			args, err := ep.parseArgs()
			if err != nil {
				return nil, err
			}
			return &Value{Kind: KindCall, Str: name, Arr: args}, nil
		}
		ep.i = save
		switch name {
		case "true":
			return &Value{Kind: KindBool, Bool: true}, nil
		case "false":
			return &Value{Kind: KindBool, Bool: false}, nil
		case "null":
			return &Value{Kind: KindNull}, nil
		}
		return &Value{Kind: KindRef, Str: name}, nil
	}
	return nil, &parseErr{msg: fmt.Sprintf("unexpected character %q", string(c))}
}

func (ep *exprParser) parseString() (*Value, error) {
	ep.i++ // opening quote
	var b strings.Builder
	for {
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("closing quote")
		}
		c := ep.s[ep.i]
		ep.i++
		switch c {
		case '"':
			return &Value{Kind: KindString, Str: b.String()}, nil
		case '\\':
			if ep.i >= len(ep.s) {
				return nil, ep.eofErr("escape sequence")
			}
			e := ep.s[ep.i]
			ep.i++
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'u':
				code := 0
				for k := 0; k < 4; k++ {
					if ep.i >= len(ep.s) {
						return nil, ep.eofErr("unicode escape")
					}
					h := ep.s[ep.i]
					ep.i++
					n, err := strconv.ParseUint(string(h), 16, 32)
					if err != nil {
						return nil, &parseErr{msg: "bad unicode escape"}
					}
					code = code*16 + int(n)
				}
				b.WriteRune(rune(code))
			default:
				b.WriteByte(e)
			}
		default:
			b.WriteByte(c)
		}
	}
}

func (ep *exprParser) parseNumber() (*Value, error) {
	start := ep.i
	for ep.i < len(ep.s) {
		c := ep.s[ep.i]
		if (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '+' || c == 'e' || c == 'E' {
			ep.i++
		} else {
			break
		}
	}
	if ep.i >= len(ep.s) && !ep.final {
		return nil, &parseErr{msg: "number may continue", incomplete: true}
	}
	text := string(ep.s[start:ep.i])
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, &parseErr{msg: fmt.Sprintf("bad number %q", text)}
	}
	return &Value{Kind: KindNumber, Num: n}, nil
}

func (ep *exprParser) parseArray() (*Value, error) {
	ep.i++ // [
	out := &Value{Kind: KindArray}
	ep.skipWS()
	if ep.i < len(ep.s) && ep.s[ep.i] == ']' {
		ep.i++
		return out, nil
	}
	for {
		v, err := ep.parseValue()
		if err != nil {
			return nil, err
		}
		out.Arr = append(out.Arr, v)
		ep.skipWS()
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("']'")
		}
		switch ep.s[ep.i] {
		case ',':
			ep.i++
			continue
		case ']':
			ep.i++
			return out, nil
		default:
			return nil, &parseErr{msg: fmt.Sprintf("expected ',' or ']' in array, found %q", string(ep.s[ep.i]))}
		}
	}
}

func (ep *exprParser) parseObject() (*Value, error) {
	ep.i++ // {
	out := &Value{Kind: KindObject, Obj: map[string]*Value{}}
	ep.skipWS()
	if ep.i < len(ep.s) && ep.s[ep.i] == '}' {
		ep.i++
		return out, nil
	}
	for {
		ep.skipWS()
		var key string
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("object key")
		}
		if ep.s[ep.i] == '"' {
			sv, err := ep.parseString()
			if err != nil {
				return nil, err
			}
			key = sv.Str
		} else {
			k, err := ep.parseIdent()
			if err != nil {
				return nil, err
			}
			key = k
		}
		ep.skipWS()
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("':'")
		}
		if ep.s[ep.i] != ':' {
			return nil, &parseErr{msg: fmt.Sprintf("expected ':' in object, found %q", string(ep.s[ep.i]))}
		}
		ep.i++
		v, err := ep.parseValue()
		if err != nil {
			return nil, err
		}
		if _, dup := out.Obj[key]; !dup {
			out.ObjKeys = append(out.ObjKeys, key)
		}
		out.Obj[key] = v
		ep.skipWS()
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("'}'")
		}
		switch ep.s[ep.i] {
		case ',':
			ep.i++
			continue
		case '}':
			ep.i++
			return out, nil
		default:
			return nil, &parseErr{msg: fmt.Sprintf("expected ',' or '}' in object, found %q", string(ep.s[ep.i]))}
		}
	}
}

func (ep *exprParser) parseArgs() ([]*Value, error) {
	ep.skipWS()
	if ep.i >= len(ep.s) {
		return nil, ep.eofErr("'('")
	}
	if ep.s[ep.i] != '(' {
		return nil, &parseErr{msg: fmt.Sprintf("expected '(' found %q", string(ep.s[ep.i]))}
	}
	ep.i++
	var args []*Value
	ep.skipWS()
	if ep.i < len(ep.s) && ep.s[ep.i] == ')' {
		ep.i++
		return args, nil
	}
	for {
		v, err := ep.parseValue()
		if err != nil {
			return nil, err
		}
		args = append(args, v)
		ep.skipWS()
		if ep.i >= len(ep.s) {
			return nil, ep.eofErr("')'")
		}
		switch ep.s[ep.i] {
		case ',':
			ep.i++
			continue
		case ')':
			ep.i++
			return args, nil
		default:
			return nil, &parseErr{msg: fmt.Sprintf("expected ',' or ')' in call, found %q", string(ep.s[ep.i]))}
		}
	}
}

// hasStatementBoundary reports whether b contains a newline at bracket
// depth zero outside strings and comments, where a statement may end.
// It is a zero-allocation scan used to skip parse attempts on buffered
// partial statements during streaming.
func hasStatementBoundary(b []byte) bool {
	depth := 0
	inStr := false
	esc := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		if c == '/' && i+1 < len(b) && b[i+1] == '/' {
			for i < len(b) && b[i] != '\n' {
				i++
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '[', '{', '(':
			depth++
		case ']', '}', ')':
			if depth > 0 {
				depth--
			}
		case '\n':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

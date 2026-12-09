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
// agnostic, so the same AST can later target other surfaces.
package golang

import (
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
type Parser struct {
	buf        string
	assigns    map[string]*Value
	order      []string
	errs       []string
	bytes      int
	version    int
	cachedRoot *Value
	cachedVer  int
}

// NewParser returns an empty streaming parser.
func NewParser() *Parser {
	return &Parser{assigns: map[string]*Value{}}
}

// Feed consumes one chunk of the stream and returns the names of
// statements completed by this chunk.
func (p *Parser) Feed(chunk string) []string {
	p.bytes += len(chunk)
	p.buf += chunk
	return p.drain(false)
}

// Finish flushes any trailing statement without a final newline.
func (p *Parser) Finish() []string {
	return p.drain(true)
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
	return resolve(v, p.assigns, 0)
}

func resolve(v *Value, assigns map[string]*Value, depth int) *Value {
	if v == nil {
		return nil
	}
	if depth > 128 {
		return &Value{Kind: KindCall, Str: "__missing__", Arr: []*Value{strVal("cycle")}}
	}
	switch v.Kind {
	case KindRef:
		if t, ok := assigns[v.Str]; ok {
			return resolve(t, assigns, depth+1)
		}
		return &Value{Kind: KindCall, Str: "__missing__", Arr: []*Value{strVal(v.Str)}}
	case KindArray:
		out := &Value{Kind: KindArray}
		for _, e := range v.Arr {
			out.Arr = append(out.Arr, resolve(e, assigns, depth+1))
		}
		return out
	case KindObject:
		out := &Value{Kind: KindObject, Obj: map[string]*Value{}, ObjKeys: slices.Clone(v.ObjKeys)}
		for _, k := range v.ObjKeys {
			out.Obj[k] = resolve(v.Obj[k], assigns, depth+1)
		}
		return out
	case KindCall:
		out := &Value{Kind: KindCall, Str: v.Str}
		for _, a := range v.Arr {
			out.Arr = append(out.Arr, resolve(a, assigns, depth+1))
		}
		return out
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
	s     string
	i     int
	final bool
}

func (p *Parser) drain(final bool) []string {
	var changed []string
	for {
		start := skipSpaceAndComments(p.buf, 0)
		rest := p.buf[start:]
		if strings.TrimSpace(rest) == "" {
			if !final {
				p.buf = ""
				return changed
			}
			p.buf = ""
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
			p.errs = append(p.errs, fmt.Sprintf("%s: %s", strings.SplitN(rest, "\n", 2)[0], perr.Error()))
			// Drop the offending line and keep going (streaming reliability).
			if idx := strings.Index(rest, "\n"); idx >= 0 {
				p.buf = rest[idx+1:]
				continue
			}
			p.buf = ""
			return changed
		}
		if _, existed := p.assigns[name]; !existed {
			p.order = append(p.order, name)
		}
		p.assigns[name] = val
		p.version++
		changed = append(changed, name)
		p.buf = rest[ep.i:]
	}
}

func skipSpaceAndComments(s string, i int) int {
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
func isIdentPart(r rune) bool  { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func (ep *exprParser) parseIdent() (string, error) {
	ep.skipWS()
	if ep.i >= len(ep.s) {
		return "", ep.eofErr("identifier")
	}
	start := ep.i
	for ep.i < len(ep.s) {
		r := rune(ep.s[ep.i])
		if ep.i == start {
			if !isIdentStart(r) {
				return "", &parseErr{msg: fmt.Sprintf("expected identifier, found %q", string(r))}
			}
		} else if !isIdentPart(r) {
			break
		}
		ep.i++
	}
	if ep.i >= len(ep.s) && !ep.final {
		// Identifier may continue in the next chunk.
		return "", &parseErr{msg: "identifier may continue", incomplete: true}
	}
	return ep.s[start:ep.i], nil
}

func (ep *exprParser) parseValue() (*Value, error) {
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
					b.WriteRune(rune(n))
				}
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
	text := ep.s[start:ep.i]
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

package golang

import "math"

// nodeKind identifies an expression tree node.
type nodeKind uint8

const (
	nNull    nodeKind = iota // the null literal, or a token that gave nothing
	nLit                     // a string, number or boolean literal
	nArray                   // [a, b]
	nObject                  // {k: v}
	nRef                     // a reference to a statement
	nState                   // a $variable
	nCall                    // Name(args) or @name(args)
	nBinary                  // a op b
	nUnary                   // !a, -a
	nTernary                 // c ? a : b
	nMember                  // a.field
	nIndex                   // a[b]
	nAssign                  // $name = expression: a binding
)

// node is one expression tree node. It is a tagged struct rather than an
// interface so that a whole tree can live in a few contiguous slices.
type node struct {
	kind nodeKind
	// at marks a call written with the @ prefix.
	at bool
	// dyn reports that the subtree holds a computation (a call, a
	// $variable, an operator): its value is only known at evaluation time.
	dyn bool
	// name is a reference, $variable, call or member name; op is an
	// operator; keys are object keys; lit is a literal value.
	name string
	op   string
	lit  any
	keys []string
	kids []*node
}

// call names the parser knows without a library.
const (
	callQuery    = "Query"
	callMutation = "Mutation"
	callAction   = "Action"
)

// reservedWords are the keywords: none of them is a call.

// builtinFunctions are the @functions of language.md, section 3.4.
var builtinFunctions = map[string]bool{
	"Count": true, "First": true, "Last": true, "Sum": true, "Avg": true,
	"Min": true, "Max": true, "Filter": true, "Sort": true, "Round": true,
	"Abs": true, "Floor": true, "Ceil": true, "Each": true,
}

// builtinSteps are the built-in actions of language.md, section 6.3.
var builtinSteps = map[string]bool{
	"Set": true, "Reset": true, "Run": true, "ToAssistant": true, "OpenUrl": true,
}

// isBuiltinName reports a call name the language reserves: a built-in
// function, a built-in step, or Action. Written without @, such a name is
// an ordinary reference, and the arguments are lost.
func isBuiltinName(name string) bool {
	return name == callAction || builtinFunctions[name] || builtinSteps[name]
}

func isReservedCall(name string) bool {
	return name == callQuery || name == callMutation
}

// exprParser is a Pratt parser over one statement's tokens.
type exprParser struct {
	tokens []token
	pos    int
}

// Operator precedence, lowest first (language.md, section 1.5).
const (
	precTernary = 1
	precOr      = 2
	precAnd     = 3
	precEqual   = 4
	precCompare = 5
	precAdd     = 6
	precMul     = 7
	precUnary   = 8
	precPostfix = 9
)

func infixPrec(k tokenKind) int {
	switch k {
	case tQuestion:
		return precTernary
	case tOr:
		return precOr
	case tAnd:
		return precAnd
	case tEq, tNotEq:
		return precEqual
	case tGreater, tLess, tGreaterEq, tLessEq:
		return precCompare
	case tPlus, tMinus:
		return precAdd
	case tStar, tSlash, tPercent:
		return precMul
	case tDot, tLBrack:
		return precPostfix
	}
	return 0
}

// parseExpression parses the expression at the start of the tokens. Tokens
// left after a complete expression are ignored.
func parseExpression(tokens []token) *node {
	p := &exprParser{tokens: tokens}
	return p.parse(0)
}

func (p *exprParser) cur() token {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return token{kind: tEOF}
}

func (p *exprParser) kindAt(offset int) tokenKind {
	if p.pos+offset < len(p.tokens) {
		return p.tokens[p.pos+offset].kind
	}
	return tEOF
}

func (p *exprParser) next() token {
	tok := p.cur()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *exprParser) accept(k tokenKind) {
	if p.cur().kind == k {
		p.pos++
	}
}

func (p *exprParser) parse(minPrec int) *node {
	left := p.prefix()
	for {
		for p.cur().kind == tNewline {
			p.next()
		}
		if infixPrec(p.cur().kind) <= minPrec {
			break
		}
		left = p.infix(left)
	}
	return left
}

// prefix parses an operand.
func (p *exprParser) prefix() *node {
	for p.cur().kind == tNewline {
		p.next()
	}
	tok := p.cur()
	switch tok.kind {
	case tString:
		p.next()
		return &node{kind: nLit, lit: tok.text}
	case tNumber:
		p.next()
		if tok.bad {
			return &node{kind: nLit, lit: math.NaN()}
		}
		return &node{kind: nLit, lit: tok.num}
	case tTrue:
		p.next()
		return &node{kind: nLit, lit: true}
	case tFalse:
		p.next()
		return &node{kind: nLit, lit: false}
	case tNull:
		p.next()
		return &node{kind: nNull}
	case tLBrack:
		return p.array()
	case tLBrace:
		return p.object()
	case tState:
		p.next()
		// $var = expression is a binding assignment.
		if p.cur().kind == tAssign {
			p.next()
			return p.mark(&node{kind: nAssign, name: tok.text, kids: []*node{p.parse(0)}})
		}
		return p.mark(&node{kind: nState, name: tok.text})
	case tType:
		// Built-in names need the @; only Action works without it.
		if p.kindAt(1) == tLParen && (!isBuiltinName(tok.text) || tok.text == callAction) {
			return p.call()
		}
		p.next()
		return &node{kind: nRef, name: tok.text}
	case tAt:
		if p.kindAt(1) == tLParen {
			return p.call()
		}
		p.next()
		return &node{kind: nRef, name: tok.text}
	case tIdent:
		p.next()
		return &node{kind: nRef, name: tok.text}
	case tNot:
		p.next()
		return p.mark(&node{kind: nUnary, op: "!", kids: []*node{p.parse(precUnary)}})
	case tMinus:
		p.next()
		return p.mark(&node{kind: nUnary, op: "-", kids: []*node{p.parse(precUnary)}})
	case tLParen:
		p.next()
		inner := p.parse(0)
		p.accept(tRParen)
		return inner
	}
	p.next() // a token that starts no expression: skip it
	return &node{kind: nNull}
}

func (p *exprParser) infix(left *node) *node {
	tok := p.next()
	binary := func(op string, prec int) *node {
		return p.mark(&node{kind: nBinary, op: op, kids: []*node{left, p.parse(prec)}})
	}
	switch tok.kind {
	case tPlus:
		return binary("+", precAdd)
	case tMinus:
		return binary("-", precAdd)
	case tStar:
		return binary("*", precMul)
	case tSlash:
		return binary("/", precMul)
	case tPercent:
		return binary("%", precMul)
	case tEq:
		return binary("==", precEqual)
	case tNotEq:
		return binary("!=", precEqual)
	case tGreater:
		return binary(">", precCompare)
	case tLess:
		return binary("<", precCompare)
	case tGreaterEq:
		return binary(">=", precCompare)
	case tLessEq:
		return binary("<=", precCompare)
	case tAnd:
		return binary("&&", precAnd)
	case tOr:
		return binary("||", precOr)
	case tQuestion:
		// Right-associative: a ? b : c ? d : e nests on the else side.
		then := p.parse(0)
		for p.cur().kind == tNewline {
			p.next()
		}
		p.accept(tColon)
		els := p.parse(0)
		return p.mark(&node{kind: nTernary, kids: []*node{left, then, els}})
	case tDot:
		field := p.next()
		return p.mark(&node{kind: nMember, name: fieldText(field), kids: []*node{left}})
	case tLBrack:
		index := p.parse(0)
		p.accept(tRBrack)
		return p.mark(&node{kind: nIndex, kids: []*node{left, index}})
	}
	return left
}

// fieldText reads a member name or object key: a name, a string, a number,
// or a $variable without its $. Any other token reads as "?".
func fieldText(tok token) string {
	switch tok.kind {
	case tIdent, tType, tString:
		return tok.text
	case tNumber:
		return jsNumber(tok.num)
	case tState:
		return tok.text[1:]
	}
	return "?"
}

func (p *exprParser) call() *node {
	tok := p.next() // the name
	p.next()        // (
	n := &node{kind: nCall, name: tok.text, at: tok.kind == tAt}
	for k := p.cur().kind; k != tRParen && k != tEOF; k = p.cur().kind {
		n.kids = append(n.kids, p.parse(0))
		p.accept(tComma)
	}
	p.accept(tRParen)
	return p.mark(n)
}

func (p *exprParser) array() *node {
	p.next() // [
	n := &node{kind: nArray}
	for k := p.cur().kind; k != tRBrack && k != tEOF; k = p.cur().kind {
		n.kids = append(n.kids, p.parse(0))
		p.accept(tComma)
	}
	p.accept(tRBrack)
	return p.mark(n)
}

func (p *exprParser) object() *node {
	p.next() // {
	n := &node{kind: nObject}
	for k := p.cur().kind; k != tRBrace && k != tEOF; k = p.cur().kind {
		key := p.next()
		p.accept(tColon)
		n.keys = append(n.keys, fieldText(key))
		n.kids = append(n.kids, p.parse(0))
		p.accept(tComma)
	}
	p.accept(tRBrace)
	return p.mark(n)
}

// mark sets the dyn flag: a node is a computation when it is a call, a
// $variable, an operator, or holds one.
func (p *exprParser) mark(n *node) *node {
	dyn := false
	switch n.kind {
	case nCall, nState, nBinary, nUnary, nTernary, nMember, nIndex, nAssign:
		dyn = true
	default:
		for _, k := range n.kids {
			if k.dyn {
				dyn = true
				break
			}
		}
	}
	n.dyn = dyn
	return n
}

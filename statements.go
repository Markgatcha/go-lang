package golang

// Statements (language.md, sections 1.4 and 2.1). A statement is
// `name = expression`, and continues past a newline inside unclosed
// brackets, inside a string, or while a ternary is open.

// stmtKind classifies a statement by its right side and its name.
type stmtKind uint8

const (
	stmtValue stmtKind = iota
	stmtState
	stmtQuery
	stmtMutation
)

// statement is one parsed statement. The parser reads each completed
// statement once; a statement is never modified afterwards.
type statement struct {
	name string
	kind stmtKind
	expr *node
	// pending marks a statement of the half-received tail.
	pending bool
}

// parseStatements splits source text into statements, in order. A line
// without the shape of a statement is skipped without an error.
func parseStatements(src string) []*statement {
	tokens := tokenize(src)
	var out []*statement
	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if tok.kind == tNewline || tok.kind == tEOF {
			i++
			continue
		}
		if (tok.kind != tIdent && tok.kind != tType && tok.kind != tState) ||
			i+1 >= len(tokens) || tokens[i+1].kind != tAssign {
			i = skipLine(tokens, i)
			continue
		}
		start := i + 2
		i = start
		depth, ternary := 0, 0
		for i < len(tokens) && tokens[i].kind != tEOF {
			k := tokens[i].kind
			if k == tNewline {
				if depth <= 0 && ternary <= 0 {
					// The statement goes on when the next line starts a
					// ternary's ? branch.
					j := i + 1
					for j < len(tokens) && tokens[j].kind == tNewline {
						j++
					}
					if tokens[j].kind == tQuestion {
						i++
						continue
					}
					break
				}
				i++
				continue
			}
			switch k {
			case tLParen, tLBrack, tLBrace:
				depth++
			case tRParen, tRBrack, tRBrace:
				if depth > 0 {
					depth--
				}
			case tQuestion:
				if depth == 0 {
					ternary++
				}
			case tColon:
				if depth == 0 && ternary > 0 {
					ternary--
				}
			}
			i++
		}
		if i > start {
			out = append(out, classifyStatement(tok, parseExpression(tokens[start:i])))
		}
	}
	return out
}

// skipLine returns the index of the token after the next newline.
func skipLine(tokens []token, i int) int {
	for i < len(tokens) && tokens[i].kind != tNewline && tokens[i].kind != tEOF {
		i++
	}
	return i + 1
}

func classifyStatement(name token, expr *node) *statement {
	s := &statement{name: name.text, kind: stmtValue, expr: expr}
	if expr.kind == nCall && !expr.at {
		switch expr.name {
		case callQuery:
			s.kind = stmtQuery
		case callMutation:
			s.kind = stmtMutation
		}
	}
	// $x = Query(...) is a query statement with the id $x; the $ only
	// marks state for anything else on the left.
	if s.kind == stmtValue && name.kind == tState {
		s.kind = stmtState
	}
	return s
}

// span is a completed statement's byte range in the prepared text.
type span struct {
	start, end int
}

// scanner finds the statements that are complete in text which grows by
// appending (language.md, section 4). A statement ends at a newline outside
// brackets, outside a string and outside an open ternary, unless the next
// line starts with the ternary's ?; until that newline arrives the
// statement is pending. A scanner keeps its place between two pieces of
// text, so a statement that spans them is read as one.
type scanner struct {
	start          int // where the statement being read begins, in the whole text
	depth, ternary int
	quote          byte
	esc            bool
}

// begin starts reading at offset start of the whole text.
func (s *scanner) begin(start int) { *s = scanner{start: start} }

// scan reads src, whose first byte is at offset base in the whole text. It
// appends the completed statements' ranges to spans and returns them with
// the offset where the pending tail begins. With final set, the text up to
// its end is complete.
func (s *scanner) scan(src string, base int, final bool, spans []span) ([]span, int) {
	start, depth, ternary := s.start, s.depth, s.ternary
	quote, esc := s.quote, s.esc
	n := len(src)
loop:
	for i := 0; i < n; i++ {
		c := src[i]
		if esc {
			esc = false
			continue
		}
		if c == '\\' && quote != 0 {
			esc = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '?':
			if depth == 0 {
				ternary++
			}
		case ':':
			if depth == 0 && ternary > 0 {
				ternary--
			}
		case '\n':
			if depth > 0 || ternary > 0 {
				continue // inside brackets or a ternary: the statement goes on
			}
			j := i + 1
			for j < n && isSpaceByte(src[j]) {
				j++
			}
			if j >= n && !final {
				break loop // next line unseen: the statement may continue there
			}
			if j < n && src[j] == '?' {
				continue // the ternary's branches start on the next line
			}
			if i > start-base {
				spans = append(spans, span{start, base + i})
			}
			start = base + i + 1
		}
	}
	if final {
		if n > start-base {
			spans = append(spans, span{start, base + n})
		}
		start = base + n
	}
	s.start, s.depth, s.ternary, s.quote, s.esc = start, depth, ternary, quote, esc
	return spans, start
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

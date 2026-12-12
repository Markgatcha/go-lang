package golang

import (
	"strings"
	"unicode/utf16"
)

// tokenKind identifies a lexical token.
type tokenKind uint8

const (
	tEOF tokenKind = iota
	tNewline
	tIdent  // lowercase identifier: a reference
	tType   // uppercase identifier: a component name at a call head
	tState  // $name, with the $
	tAt     // @name, without the @
	tString // string literal (text is the value)
	tNumber // number literal (num is the value)
	tTrue
	tFalse
	tNull
	tAssign    // =
	tEq        // ==
	tNotEq     // !=
	tNot       // !
	tLess      // <
	tLessEq    // <=
	tGreater   // >
	tGreaterEq // >=
	tAnd       // && (a single & is accepted)
	tOr        // || (a single | is accepted)
	tQuestion  // ?
	tColon     // :
	tPlus      // +
	tMinus     // - (binary or unary)
	tStar      // *
	tSlash     // /
	tPercent   // %
	tDot       // .
	tLParen    // (
	tRParen    // )
	tLBrack    // [
	tRBrack    // ]
	tLBrace    // {
	tRBrace    // }
	tComma     // ,
)

// token is one lexical token. pos is its byte offset in the source.
type token struct {
	text string
	num  float64
	pos  int
	kind tokenKind
	// bad marks a number the lexer could not read, such as a dangling
	// exponent: it is not a usable number.
	bad bool
}

// tokenize lexes one statement. Lexing never fails (language.md, section
// 1.3): a character that matches no rule is skipped, and an unterminated
// string ends at the end of the input.
func tokenize(src string) []token {
	tokens := make([]token, 0, len(src)/4+2)
	i := 0
	n := len(src)
	for i < n {
		pos := i
		c := src[i]
		switch c {
		case ' ', '\t', '\r':
			i++
		case '\n':
			tokens = append(tokens, token{kind: tNewline, pos: pos})
			i++
		case '(':
			tokens, i = append(tokens, token{kind: tLParen, pos: pos}), i+1
		case ')':
			tokens, i = append(tokens, token{kind: tRParen, pos: pos}), i+1
		case '[':
			tokens, i = append(tokens, token{kind: tLBrack, pos: pos}), i+1
		case ']':
			tokens, i = append(tokens, token{kind: tRBrack, pos: pos}), i+1
		case '{':
			tokens, i = append(tokens, token{kind: tLBrace, pos: pos}), i+1
		case '}':
			tokens, i = append(tokens, token{kind: tRBrace, pos: pos}), i+1
		case ',':
			tokens, i = append(tokens, token{kind: tComma, pos: pos}), i+1
		case ':':
			tokens, i = append(tokens, token{kind: tColon, pos: pos}), i+1
		case '.':
			tokens, i = append(tokens, token{kind: tDot, pos: pos}), i+1
		case '?':
			tokens, i = append(tokens, token{kind: tQuestion, pos: pos}), i+1
		case '+':
			tokens, i = append(tokens, token{kind: tPlus, pos: pos}), i+1
		case '*':
			tokens, i = append(tokens, token{kind: tStar, pos: pos}), i+1
		case '%':
			tokens, i = append(tokens, token{kind: tPercent, pos: pos}), i+1
		case '/':
			if i+1 < n && src[i+1] == '/' {
				i = skipComment(src, i)
			} else {
				tokens, i = append(tokens, token{kind: tSlash, pos: pos}), i+1
			}
		case '#':
			i = skipComment(src, i)
		case '=':
			if i+1 < n && src[i+1] == '=' {
				tokens, i = append(tokens, token{kind: tEq, pos: pos}), i+2
			} else {
				tokens, i = append(tokens, token{kind: tAssign, pos: pos}), i+1
			}
		case '!':
			if i+1 < n && src[i+1] == '=' {
				tokens, i = append(tokens, token{kind: tNotEq, pos: pos}), i+2
			} else {
				tokens, i = append(tokens, token{kind: tNot, pos: pos}), i+1
			}
		case '>':
			if i+1 < n && src[i+1] == '=' {
				tokens, i = append(tokens, token{kind: tGreaterEq, pos: pos}), i+2
			} else {
				tokens, i = append(tokens, token{kind: tGreater, pos: pos}), i+1
			}
		case '<':
			if i+1 < n && src[i+1] == '=' {
				tokens, i = append(tokens, token{kind: tLessEq, pos: pos}), i+2
			} else {
				tokens, i = append(tokens, token{kind: tLess, pos: pos}), i+1
			}
		case '&':
			i = skipTwin(src, i, '&')
			tokens = append(tokens, token{kind: tAnd, pos: pos})
		case '|':
			i = skipTwin(src, i, '|')
			tokens = append(tokens, token{kind: tOr, pos: pos})
		case '"':
			value, end := readDoubleQuoted(src, i)
			tokens, i = append(tokens, token{kind: tString, text: value, pos: pos}), end
		case '\'':
			if isApostrophe(src, i) {
				i++ // prose between words, not a string
			} else {
				value, end := readSingleQuoted(src, i)
				tokens, i = append(tokens, token{kind: tString, text: value, pos: pos}), end
			}
		case '$', '@', '-', '_', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9',
			'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j', 'k', 'l', 'm',
			'n', 'o', 'p', 'q', 'r', 's', 't', 'u', 'v', 'w', 'x', 'y', 'z',
			'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I', 'J', 'K', 'L', 'M',
			'N', 'O', 'P', 'Q', 'R', 'S', 'T', 'U', 'V', 'W', 'X', 'Y', 'Z':
			tokens, i = lexWord(src, i, tokens)
		default:
			i++ // any other character is skipped
		}
	}
	return append(tokens, token{kind: tEOF, pos: n})
}

// skipComment returns the offset of the newline that ends the comment
// starting at i, or the end of the source.
func skipComment(src string, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return i
}

// skipTwin consumes src[i], and src[i+1] when it repeats the character:
// && and || are the operators, and a single & or | means the same.
func skipTwin(src string, i int, twin byte) int {
	if i+1 < len(src) && src[i+1] == twin {
		return i + 2
	}
	return i + 1
}

// lexWord lexes a $variable, an @call, an identifier, a keyword or a number
// (including one that starts with a minus) at i.
func lexWord(src string, i int, tokens []token) ([]token, int) {
	n := len(src)
	pos := i
	c := src[i]
	if c == '$' || c == '@' {
		i++
		if i >= n || !isIdentStart(src[i]) {
			return tokens, i // a lone $ or @ is skipped
		}
		start := i
		for i < n && isIdentByte(src[i]) {
			i++
		}
		if c == '@' {
			return append(tokens, token{kind: tAt, text: src[start:i], pos: pos}), i
		}
		return append(tokens, token{kind: tState, text: src[pos:i], pos: pos}), i
	}
	if c == '-' {
		if !minusStartsNumber(tokens, src, i) {
			return append(tokens, token{kind: tMinus, pos: pos}), i + 1
		}
		i++
	}
	// Numbers: a digit here (possibly after a minus consumed above).
	if i < n && src[i] >= '0' && src[i] <= '9' {
		start := i
		if c == '-' {
			start = pos
		}
		for i < n && src[i] >= '0' && src[i] <= '9' {
			i++
		}
		if i+1 < n && src[i] == '.' && src[i+1] >= '0' && src[i+1] <= '9' {
			i++
			for i < n && src[i] >= '0' && src[i] <= '9' {
				i++
			}
		}
		if i < n && (src[i] == 'e' || src[i] == 'E') {
			i++
			if i < n && (src[i] == '+' || src[i] == '-') {
				i++
			}
			for i < n && src[i] >= '0' && src[i] <= '9' {
				i++
			}
		}
		tok := token{kind: tNumber, pos: pos}
		if num, ok := jsParseNumber(src[start:i]); ok {
			tok.num = num
		} else {
			// A dangling exponent such as 1e: the token is not usable.
			tok.bad = true
		}
		return append(tokens, tok), i
	}
	// Identifiers, keywords and type names.
	start := i
	for i < n && isIdentByte(src[i]) {
		i++
	}
	word := src[start:i]
	switch word {
	case "true":
		return append(tokens, token{kind: tTrue, text: word, pos: pos}), i
	case "false":
		return append(tokens, token{kind: tFalse, text: word, pos: pos}), i
	case "null":
		return append(tokens, token{kind: tNull, text: word, pos: pos}), i
	}
	kind := tIdent
	if src[start] >= 'A' && src[start] <= 'Z' {
		kind = tType
	}
	return append(tokens, token{kind: kind, text: word, pos: pos}), i
}

// minusStartsNumber reports whether a minus starts a number literal: the
// next byte must be a digit, and the previous token must not be a value (a
// literal, reference, call, ) or ], but not }), which makes it subtraction
// or negation (language.md, section 1.3).
func minusStartsNumber(tokens []token, src string, i int) bool {
	if i+1 >= len(src) || src[i+1] < '0' || src[i+1] > '9' {
		return false
	}
	if len(tokens) == 0 {
		return true
	}
	switch tokens[len(tokens)-1].kind {
	case tString, tNumber, tIdent, tType, tRParen, tRBrack, tTrue, tFalse, tNull, tState:
		return false
	}
	return true
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentByte(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// isApostrophe tells a single-quoted string from an apostrophe in prose
// such as "don't": a quote between a word character and a letter is text.
func isApostrophe(src string, i int) bool {
	return i > 0 && i+1 < len(src) && isIdentByte(src[i-1]) && isIdentStart(src[i+1])
}

// readDoubleQuoted reads a "..." string starting at its opening quote.
// Escapes follow JSON; one that JSON does not define invalidates the
// literal, which then keeps its raw text. A raw newline is part of the
// string. It returns the value and the offset after the string.
func readDoubleQuoted(src string, i int) (string, int) {
	n := len(src)
	end := stringEnd(src, i)
	raw := func() string {
		last := end
		if last > i+1 && src[last-1] == '"' {
			last-- // the closing quote, or one that closed implicitly
		}
		return src[i+1 : last]
	}
	var b strings.Builder
	for j := i + 1; j < n; {
		c := src[j]
		if c == '"' {
			return b.String(), j + 1
		}
		if c != '\\' {
			k := j + 1
			for k < n && src[k] != '"' && src[k] != '\\' {
				k++
			}
			b.WriteString(src[j:k])
			j = k
			continue
		}
		j++
		if j >= n {
			b.WriteByte('\\') // truncated escape at EOF keeps the backslash
			break
		}
		e := src[j]
		j++
		switch e {
		case '"', '\\', '/':
			b.WriteByte(e)
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'u':
			r, ok := hex4(src, j)
			if !ok {
				return raw(), end
			}
			j += 4
			// A surrogate pair is one rune.
			if r >= 0xd800 && r < 0xdc00 && j+1 < n && src[j] == '\\' && src[j+1] == 'u' {
				if lo, ok := hex4(src, j+2); ok && lo >= 0xdc00 {
					b.WriteRune(utf16.DecodeRune(rune(r), rune(lo)))
					j += 6
					continue
				}
			}
			b.WriteRune(rune(r))
		default:
			return raw(), end
		}
	}
	return b.String(), n // unterminated: closed implicitly
}

// stringEnd returns the offset just past the string literal that opens at
// start, or the end of the source when it never closes.
func stringEnd(src string, start int) int {
	for i := start + 1; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(src)
}

// hex4 reads four hexadecimal digits at i as a rune value.
func hex4(src string, i int) (int32, bool) {
	if i+4 > len(src) {
		return 0, false
	}
	var v int32
	for k := 0; k < 4; k++ {
		c := src[i+k]
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 | int32(c-'0')
		case c >= 'a' && c <= 'f':
			v = v<<4 | int32(c-'a'+10)
		case c >= 'A' && c <= 'F':
			v = v<<4 | int32(c-'A'+10)
		default:
			return 0, false
		}
	}
	return v, true
}

// readSingleQuoted reads a '...' string, which escapes only \', \\, \n and
// \t; any other escaped character is kept as it is.
func readSingleQuoted(src string, i int) (string, int) {
	n := len(src)
	var b strings.Builder
	for j := i + 1; j < n; j++ {
		c := src[j]
		switch {
		case c == '\'':
			return b.String(), j + 1
		case c == '\\' && j+1 < n:
			j++
			switch src[j] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(src[j]) // a backslash or a quote: the character itself
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), n
}

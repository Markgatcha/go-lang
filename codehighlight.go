package golang

import (
	"strings"
	"unicode"
)

// Lightweight syntax highlighting for CodeBlock lines.
//
// highlightedCodeLines is a drop-in replacement for codeBlockLines: it
// keeps the exact framing of the original (a "|" gutter, now in
// the palette accent color, followed by one space) and only adds
// color spans inside the code. The gutter and keyword colors come
// from highlightPalette, resolved through the renderer's
// effective color profile.
// Long lines are wrapped with wrapText on the plain text first and
// each wrapped segment is highlighted afterwards, so a wrap can never
// split an ANSI sequence. Lines that already fit are passed through
// verbatim (indentation included), so with Color disabled the output
// is byte-identical to the plain framing. Tokenizing is per line:
// a block comment without a closing marker on the same line is
// colored to end of line.
func (r *Renderer) highlightedCodeLines(code, language string, width int) []string {
	if width <= 0 {
		// Mirror truncVis(..., width<=0), which yields "" per line.
		lines := strings.Split(code, "\n")
		return make([]string, len(lines))
	}
	keywords, hashComments, rust := codeHighlightKeywords(language)
	avail := width - 2 // "|" plus the following space
	if avail < 1 {
		avail = 1
	}
	cols := r.highlightPalette()
	split := strings.Split(code, "\n")
	out := make([]string, 0, len(split))
	for _, cl := range split {
		var segments []string
		if visLen(cl) <= avail {
			segments = []string{cl}
		} else {
			segments = wrapText(cl, avail)
		}
		for _, segment := range segments {
			line := r.styled("|", cols.keyword) + " " + r.highlightCodeSegment(segment, keywords, hashComments, rust)
			out = append(out, truncVis(line, width))
		}
	}
	return out
}

// highlightCodeSegment colorizes one plain code segment (a single
// line, or one wrapped piece of a line) with the semantic palette
// resolved by highlightPalette: keywords in accent, primitive
// type keywords in cyan, strings in success, numbers in warning
// and comments in muted; anything else is emitted plain. Token
// spans are exactly as before — only the ANSI codes changed. With
// Color disabled it returns the segment unchanged, so no markup
// is ever introduced on the plain path.
// hashComments enables Python '#' comments and triple-quoted
// strings; rust makes a lone '\” a lifetime, not a char literal.
func (r *Renderer) highlightCodeSegment(segment string, keywords map[string]bool, hashComments bool, rust bool) string {
	if !r.Color {
		return segment
	}
	cols := r.highlightPalette()
	runes := []rune(segment)
	var b strings.Builder
	b.Grow(len(segment) + 16)
	for i := 0; i < len(runes); {
		c := runes[i]
		// Comments: // and /* */ everywhere, # for Python.
		if c == '/' && i+1 < len(runes) && runes[i+1] == '/' {
			b.WriteString(r.styled(string(runes[i:]), cols.comment))
			break
		}
		if c == '/' && i+1 < len(runes) && runes[i+1] == '*' {
			end := len(runes)
			for k := i + 2; k+1 < len(runes); k++ {
				if runes[k] == '*' && runes[k+1] == '/' {
					end = k + 2
					break
				}
			}
			b.WriteString(r.styled(string(runes[i:end]), cols.comment))
			i = end
			continue
		}
		if hashComments && c == '#' {
			b.WriteString(r.styled(string(runes[i:]), cols.comment))
			break
		}
		// Strings and char literals: "...", '...', `...`.
		// Tokens are consumed whole left to right, so comment
		// markers inside strings and keywords or quotes inside
		// comments are never re-lexed. An unterminated string
		// runs to end of line (tokenizing is per line).
		if c == '"' || c == '\'' || c == '`' {
			// Rust lifetimes ('a, 'static, '_) are not char
			// literals: a lone apostrophe that does not open a
			// well-formed char literal is emitted plain instead
			// of swallowing the rest of the line as a string.
			if rust && c == '\'' && !codeHLIsRustCharLiteral(runes, i) {
				b.WriteRune(c)
				i++
				continue
			}
			// Python triple-quoted strings ("""...""" or
			// '''...''') on one line are consumed to the closing
			// triple so a quote inside does not end the string
			// early; hashComments is the Python gate. An
			// unterminated triple runs to end of line.
			if hashComments && c != '`' && i+2 < len(runes) && runes[i+1] == c && runes[i+2] == c {
				end := len(runes)
				for j := i + 3; j < len(runes); {
					if runes[j] == '\\' {
						j += 2
						continue
					}
					if runes[j] == c && j+2 < len(runes) && runes[j+1] == c && runes[j+2] == c {
						end = j + 3
						break
					}
					j++
				}
				b.WriteString(r.styled(string(runes[i:end]), cols.str))
				i = end
				continue
			}
			j := i + 1
			for j < len(runes) {
				if c != '`' && runes[j] == '\\' {
					j += 2
					continue
				}
				j++
				if runes[j-1] == c {
					break
				}
			}
			if j > len(runes) {
				j = len(runes)
			}
			b.WriteString(r.styled(string(runes[i:j]), cols.str))
			i = j
			continue
		}
		// Numbers: decimal, hex/octal/binary/grouped forms, floats
		// and exponents are consumed as one token, suffixes
		// included (42u, 0xFF, 1_000, 3.14f64, 1e-10, 0x1p-2). A
		// '.' only joins the token when it can be a decimal
		// point, so "1..10" (range), "1...10" (ellipsis) and
		// "1.foo" (member access) keep their dots outside the
		// number; the (i == 0 || previous != '.') guard stops
		// the second dot of "..10" from starting a ".10" float.
		if codeHLIsDigit(c) || (c == '.' && i+1 < len(runes) && codeHLIsDigit(runes[i+1]) && (i == 0 || runes[i-1] != '.')) {
			j := i
			seenDot := false
			for j < len(runes) {
				ch := runes[j]
				if ch == '.' {
					if seenDot {
						break
					}
					stop := false
					if j+1 < len(runes) {
						nx := runes[j+1]
						switch {
						case nx == '.':
							stop = true // range / ellipsis
						case codeHLIsDigit(nx):
							seenDot = true
						case (nx == 'e' || nx == 'E' || nx == 'p' || nx == 'P') && j+2 < len(runes) && (codeHLIsDigit(runes[j+2]) || runes[j+2] == '+' || runes[j+2] == '-'):
							seenDot = true // 1.e10, 1.e-10
						case codeHLIsIdentStart(nx):
							stop = true // member access: 1.foo
						default:
							seenDot = true // trailing point: 1.
						}
					} else {
						seenDot = true // trailing point at end of line
					}
					if stop {
						break
					}
				} else if !codeHLIsDigit(ch) && ch != '_' && !codeHLIsIdentPart(ch) {
					break
				}
				j++
				if (ch == 'e' || ch == 'E' || ch == 'p' || ch == 'P') && j < len(runes) && (runes[j] == '+' || runes[j] == '-') {
					j++
				}
			}
			b.WriteString(r.styled(string(runes[i:j]), cols.num))
			i = j
			continue
		}
		// Identifiers: keyword-colored, otherwise plain.
		if codeHLIsIdentStart(c) {
			j := i + 1
			for j < len(runes) && codeHLIsIdentPart(runes[j]) {
				j++
			}
			word := string(runes[i:j])
			if keywords[word] {
				sgr := cols.keyword
				if codeHLTypeWords[word] {
					sgr = cols.typ
				}
				b.WriteString(r.styled(word, sgr))
			} else {
				b.WriteString(word)
			}
			i = j
			continue
		}
		b.WriteRune(c)
		i++
	}
	return b.String()
}

// codeHLPalette holds the resolved SGR parameters for one color
// profile. An empty field means "emit plain" (ProfileNone, or an
// invalid hex): styled() returns the text unchanged for "".
type codeHLPalette struct {
	keyword string // Palette["accent"]
	str     string // Palette["success"]
	num     string // Palette["warning"]
	comment string // Palette["muted"]
	typ     string // Palette["cyan"]
}

// highlightPalette resolves the semantic syntax palette through
// the renderer's effective color profile (ANSI256 when the
// renderer carries no explicit profile), so the same tokens
// downsample correctly to TrueColor, 256-color and 16-color
// terminals and vanish entirely when color is off.
func (r *Renderer) highlightPalette() codeHLPalette {
	p := r.effectiveProfile()
	return codeHLPalette{
		keyword: p.FG(Palette["accent"]),
		str:     p.FG(Palette["success"]),
		num:     p.FG(Palette["warning"]),
		comment: p.FG(Palette["muted"]),
		typ:     p.FG(Palette["cyan"]),
	}
}

// codeHLIsRustCharLiteral reports whether runes[i] (a '\”) opens a
// Rust char literal ('a', ' ', '\”, '\n', '\x41', '\u{1F600}')
// rather than a lifetime ('a, 'static, '_). Lifetimes never start
// with a backslash and have no closing quote right after their
// single rune, so the short forms are unambiguous in practice.
func codeHLIsRustCharLiteral(runes []rune, i int) bool {
	if i+1 >= len(runes) {
		return false
	}
	if runes[i+1] == '\\' {
		// Escaped char literal: accept only if a closing quote
		// appears within a plausible char-literal length.
		for j := i + 1; j < len(runes); {
			if runes[j] == '\\' {
				j += 2
				continue
			}
			if runes[j] == '\'' {
				return true
			}
			j++
			if j-i > 12 {
				return false
			}
		}
		return false
	}
	return i+2 < len(runes) && runes[i+2] == '\''
}
func codeHLIsDigit(c rune) bool { return c >= '0' && c <= '9' }

func codeHLIsIdentStart(c rune) bool {
	return c == '_' || c == '$' || unicode.IsLetter(c)
}

func codeHLIsIdentPart(c rune) bool {
	return codeHLIsIdentStart(c) || codeHLIsDigit(c)
}

func codeHLWordSet(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Primitive type keywords that already appear in the Java and
// C-like keyword sets below. They keep their existing keyword
// spans but take the "cyan" palette color; the check in
// highlightCodeSegment is gated on the language keyword set, so
// a type word that is a plain predeclared identifier in the
// language (Go's int, say) stays plain — no new spans, only
// different ANSI codes on existing ones.
var codeHLTypeWords = codeHLWordSet(
	"bool", "boolean", "byte", "char", "double", "float", "int",
	"long", "short", "signed", "unsigned", "void",
)

var codeHLKeywordsGo = codeHLWordSet(
	"break", "case", "chan", "const", "continue", "default", "defer",
	"else", "fallthrough", "for", "func", "go", "goto", "if", "import",
	"interface", "map", "package", "range", "return", "select", "struct",
	"switch", "type", "var", "nil", "true", "false", "iota",
)

var codeHLKeywordsJS = codeHLWordSet(
	"as", "async", "await", "break", "case", "catch", "class", "const",
	"continue", "debugger", "default", "delete", "do", "else", "export",
	"extends", "false", "finally", "for", "from", "function", "get",
	"if", "import", "in", "instanceof", "let", "new", "null", "of",
	"return", "set", "static", "super", "switch", "this", "throw",
	"true", "try", "typeof", "var", "void", "while", "yield",
	// TypeScript-flavored words, colored when present.
	"abstract", "declare", "enum", "implements", "interface", "namespace",
	"private", "protected", "public", "readonly", "type",
)

var codeHLKeywordsPython = codeHLWordSet(
	"and", "as", "assert", "async", "await", "break", "case", "class",
	"continue", "def", "del", "elif", "else", "except", "finally",
	"for", "from", "global", "if", "import", "in", "is", "lambda",
	"match", "nonlocal", "not", "None", "True", "False", "or", "pass",
	"raise", "return", "try", "while", "with", "yield",
)

var codeHLKeywordsRust = codeHLWordSet(
	"as", "async", "await", "box", "break", "const", "continue", "crate",
	"dyn", "else", "enum", "extern", "false", "fn", "for", "if", "impl",
	"in", "let", "loop", "match", "mod", "move", "mut", "pub", "ref",
	"return", "self", "Self", "static", "struct", "super", "trait",
	"true", "type", "unsafe", "use", "where", "while",
)

var codeHLKeywordsJava = codeHLWordSet(
	"abstract", "assert", "boolean", "break", "byte", "case", "catch",
	"char", "class", "const", "continue", "default", "do", "double",
	"else", "enum", "exports", "extends", "false", "final", "finally",
	"float", "for", "goto", "if", "implements", "import", "instanceof",
	"int", "interface", "long", "module", "native", "new", "null",
	"package", "permits", "private", "protected", "public", "record",
	"return", "sealed", "short", "static", "strictfp", "super",
	"switch", "synchronized", "this", "throw", "throws", "transient",
	"true", "try", "var", "void", "volatile", "while", "yield",
)

// Generic C-like fallback for c, c++, c#, objc and unknown languages.
var codeHLKeywordsCLike = codeHLWordSet(
	"bool", "break", "case", "catch", "char", "class", "const",
	"continue", "default", "delete", "do", "double", "else", "enum",
	"explicit", "extern", "false", "float", "for", "friend", "goto",
	"if", "inline", "int", "long", "mutable", "namespace", "new",
	"nullptr", "null", "operator", "private", "protected", "public",
	"register", "restrict", "return", "short", "signed", "sizeof",
	"static", "struct", "switch", "template", "this", "throw", "true",
	"try", "typedef", "typeid", "typename", "union", "unsigned",
	"using", "virtual", "void", "volatile", "while",
)

// codeHighlightKeywords selects the keyword set for a language name
// (case-insensitive) and reports two lexical gates used by
// highlightCodeSegment: hashComments ('#' comments and Python
// triple-quoted strings, only Python) and rust (a lone '\” is a
// lifetime such as 'a or 'static, not a char literal).
func codeHighlightKeywords(language string) (map[string]bool, bool, bool) {
	switch lang := strings.ToLower(strings.TrimSpace(language)); {
	case lang == "go" || lang == "golang":
		return codeHLKeywordsGo, false, false
	case lang == "js" || lang == "javascript" || lang == "jsx" ||
		lang == "ts" || lang == "typescript" || lang == "tsx":
		return codeHLKeywordsJS, false, false
	case lang == "py" || lang == "python" || lang == "python3" ||
		strings.HasPrefix(lang, "python"):
		return codeHLKeywordsPython, true, false
	case lang == "rs" || lang == "rust":
		return codeHLKeywordsRust, false, true
	case lang == "java":
		return codeHLKeywordsJava, false, false
	default:
		return codeHLKeywordsCLike, false, false
	}
}

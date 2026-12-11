package golang

import (
	"regexp"
	"strings"
)

// Preparing a response for parsing (language.md, section 1.2). A model may
// wrap its program in prose, markdown fences and comments, and a host wraps
// it in marker lines; the client renders only the program.

// prepare extracts the program from a response and strips comments and
// surrounding whitespace. The result is what the statement splitter reads.
func prepare(src string) string {
	s := trimSpace(src)
	if strings.Contains(s, "```") {
		s = trimSpace(stripFences(s))
	}
	s = stripComments(s)
	return trimSpace(s)
}

// trimSpace is strings.TrimSpace without the allocation in the common
// case of text that is already trimmed.
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isASCIISpace(s[start]) {
		start++
	}
	for end > start && isASCIISpace(s[end-1]) {
		end--
	}
	if start == 0 && end == len(s) {
		if needsUnicodeTrim(s) {
			return strings.TrimSpace(s)
		}
		return s
	}
	return strings.TrimSpace(s[start:end])
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

// needsUnicodeTrim reports a first or last rune that is non-ASCII and
// could be a Unicode space.
func needsUnicodeTrim(s string) bool {
	if s == "" {
		return false
	}
	if s[0] < 0x80 && s[len(s)-1] < 0x80 {
		return false
	}
	t := strings.TrimSpace(s)
	return len(t) != len(s)
}

var fenceLine = regexp.MustCompile("^[ \t]*```[ \t]*([\\w.+-]*)[ \\t]*(.*?)[ \\t]*\\r?$")

// isStatementStart reports whether a line opens a statement: `name =` or
// `$name =`.
func isStatementStart(line string) bool {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i < len(line) && line[i] == '$' {
		i++
	}
	if i >= len(line) || !(isIdentStart(line[i])) {
		return false
	}
	for i < len(line) && isIdentByte(line[i]) {
		i++
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i < len(line) && line[i] == '=' && (i+1 >= len(line) || line[i+1] != '=')
}

// openerCode reads code written on a fence's opening line, such as
// "```openui root = Stack([" or "```root = Stack([", and returns "" when
// the rest of the line is a language tag or nothing.
func openerCode(tag, rest string) string {
	if isStatementStart(rest) {
		return rest
	}
	if tag != "" && strings.HasPrefix(rest, "=") && !strings.HasPrefix(rest, "==") {
		return tag + " " + rest
	}
	return ""
}

// scanCodeLine tracks the double-quoted strings and bracket depth of a
// code line, so a quote in prose, such as 5", is never taken for code.
func scanCodeLine(line string, open *bool, depth *int) {
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case *open:
			if c == '\\' {
				i++
			} else if c == '"' {
				*open = false
			}
		case c == '"':
			*open = true
		case c == '(' || c == '[' || c == '{':
			*depth++
		case (c == ')' || c == ']' || c == '}') && *depth > 0:
			*depth--
		}
	}
}

// statementStartLine is the reference's STATEMENT_START: text that opens a
// statement, allowing the name and the = to sit on different lines.
var statementStartLine = regexp.MustCompile(`^\s*\$?[A-Za-z_]\w*\s*=(?:[^=]|$)`)

// startsProgram reports whether a fenced block's first code line, after
// blank and comment lines, starts a statement.
func startsProgram(block string) bool {
	rest := block
	for {
		trimmed := strings.TrimLeft(rest, " \t\r\n\f\v")
		if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
			nl := strings.IndexByte(trimmed, '\n')
			if nl < 0 {
				return false // only comment lines
			}
			rest = trimmed[nl+1:]
			continue
		}
		return statementStartLine.MatchString(trimmed)
	}
}

// stripFences extracts the program from markdown code fences, or returns
// the input when no fence holds one (language.md, section 1.2).
func stripFences(input string) string {
	var blocks, outside, body []string
	inBody, script := false, false
	open, depth := false, 0
	rest := input
	for {
		line, after, found := strings.Cut(rest, "\n")
		var fence []string
		if !open {
			fence = fenceLine.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		}
		if fence == nil {
			if !script {
				if inBody {
					body = append(body, line)
				} else {
					outside = append(outside, line)
				}
			}
			// Code lines are scanned for strings: every line inside a
			// fence, and outside one a statement and its continuations.
			if open || depth > 0 || inBody || isStatementStart(line) {
				scanCodeLine(line, &open, &depth)
			}
			if !found {
				break
			}
			rest = after
			continue
		}
		depth = 0 // a fence line ends any statement
		tag, tail := fence[1], fence[2]
		if inBody {
			// Any fence line closes an open fence; what follows the fence
			// on that line is ignored.
			if !script {
				blocks = append(blocks, strings.Join(body, "\n"))
			}
			inBody, body, script = false, nil, false
		} else if strings.Contains(tail, "```") {
			// A ``` pair on one line is inline code in prose.
		} else {
			if code := openerCode(tag, tail); code != "" {
				body = append(body, code)
			}
			script = strings.EqualFold(tag, "openui-js")
			inBody = true
		}
		if !found {
			break
		}
		rest = after
	}
	if inBody && !script {
		blocks = append(blocks, strings.Join(body, "\n")) // unterminated
	}
	for _, block := range blocks {
		if startsProgram(block) {
			return strings.Join(blocks, "\n")
		}
	}
	// No fence starts a program: use an unfenced program (a stray closing
	// fence, or helper blocks after the code).
	for _, line := range outside {
		if isStatementStart(line) {
			return strings.Join(outside, "\n")
		}
	}
	for _, block := range blocks {
		if strings.TrimSpace(block) != "" {
			return strings.Join(blocks, "\n")
		}
	}
	return strings.Join(outside, "\n")
}

// stripComments removes // and # comments, which run to the end of the
// line. Comment markers inside a string, even one that spans lines, are
// not comments.
func stripComments(input string) string {
	if !strings.ContainsAny(input, "/#'\"") {
		return input
	}
	var b strings.Builder
	b.Grow(len(input))
	var quote byte
	rest := input
	for {
		line, after, found := strings.Cut(rest, "\n")
		b.WriteString(stripCommentLine(line, &quote))
		if !found {
			break
		}
		b.WriteByte('\n')
		rest = after
	}
	return b.String()
}

// stripCommentLine removes the comment, if any, from one line. quote is
// the string state the line starts in (0, '"' or '\”), carried from the
// lines before it; it is updated to the state the line ends in.
func stripCommentLine(line string, quote *byte) string {
	cut := -1
	for i := 0; i < len(line); i++ {
		c := line[i]
		if *quote != 0 {
			if c == '\\' && i+1 < len(line) {
				i++ // skip the escaped character
			} else if c == *quote {
				*quote = 0
			}
			continue
		}
		if c == '"' {
			*quote = c
		} else if c == '\'' && !isApostrophe(line, i) {
			*quote = c
		} else if c == '#' || c == '/' && i+1 < len(line) && line[i+1] == '/' {
			cut = i
			break
		}
	}
	if cut < 0 {
		return line
	}
	return strings.TrimRight(line[:cut], " \t")
}

// autoClose closes a string and any brackets left open by a half-received
// statement, so a partial program still parses while it streams
// (language.md, section 4). It reports whether anything had to be closed.
func autoClose(input string) (string, bool) {
	var stack []byte
	var quote byte
	esc := false
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case esc:
			esc = false
		case c == '\\' && quote != 0:
			esc = true
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"':
			quote = c
		case c == '\'':
			if !isApostrophe(input, i) {
				quote = c
			}
		case c == '(' || c == '[' || c == '{':
			stack = append(stack, c)
		case c == ')' || c == ']' || c == '}':
			if len(stack) > 0 {
				want := byte('(')
				switch c {
				case ']':
					want = '['
				case '}':
					want = '{'
				}
				if stack[len(stack)-1] == want {
					stack = stack[:len(stack)-1]
				}
			}
		}
	}
	if quote == 0 && len(stack) == 0 {
		return input, false
	}
	var b strings.Builder
	b.Grow(len(input) + len(stack) + 2)
	b.WriteString(input)
	if quote != 0 {
		if esc {
			b.WriteByte('\\')
		}
		b.WriteByte(quote)
	}
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i] {
		case '(':
			b.WriteByte(')')
		case '[':
			b.WriteByte(']')
		default:
			b.WriteByte('}')
		}
	}
	return b.String(), true
}

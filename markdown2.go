package golang

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// markdownLines2 renders a Markdown subset more completely than
// markdownLines (components_extra.go), which it supersedes:
//
//   - ATX headings (# through ######)
//   - paragraphs with inline **bold** ("1"), *italic* ("3"),
//     `code` ("38;5;81") and [text](url) links (text underlined
//     "4"; the URL is appended dimmed when it differs from the text)
//   - unordered lists (-, *, +, bullet) and ordered lists
//     (numbers preserved), nested by two spaces per level
//   - blockquotes (>), rendered with a dim bar
//   - fenced code blocks (``` or ~~~), dimmed and otherwise verbatim;
//     the fence line, including its language, is kept dimmed
//   - horizontal rules (---, ***, ___, - - -): a full-width dim line
//   - pipe tables: a header row plus a |---|---| separator row,
//     rendered as aligned columns joined by " | " and sized to the
//     widest cell, honoring the separator's alignment colons and
//     truncated to the available width
//
// Inline markup is tokenized into styled segments first and wrapping
// walks those segments by visible (plain-text) width, splitting words
// by rune only. ANSI escapes are applied to finished words, so a
// wrap can never split an escape sequence. Setext headings, reference
// links, HTML, nested emphasis of the same marker, and list-item
// continuation lines are outside this subset; unmatched markers are
// left as literal text.
//
// To adopt it, point the MarkDownRenderer dispatch (render.go) at
// markdownLines2, or replace the body of markdownLines with a call
// to it.
func (r *Renderer) markdownLines2(e *Element, width int) []string {
	if width < 1 {
		width = 1
	}
	text := ""
	if e != nil {
		text = r.anyText(e.Get("textMarkdown"))
		if text == "" {
			text = e.String("text")
		}
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	for i := range rawLines {
		rawLines[i] = strings.TrimSuffix(rawLines[i], "\r")
	}

	var out []string
	inCode := false
	for i := 0; i < len(rawLines); i++ {
		raw := rawLines[i]

		if inCode {
			if _, ok := md2Fence(raw); ok {
				inCode = false
				out = append(out, r.md2DimLine(strings.TrimRight(strings.TrimLeft(raw, " \t"), " \t"), width))
			} else {
				// Verbatim: no Markdown processing inside a fence.
				out = append(out, r.md2DimLine(raw, width))
			}
			continue
		}
		if _, ok := md2Fence(raw); ok {
			inCode = true
			out = append(out, r.md2DimLine(strings.TrimRight(strings.TrimLeft(raw, " \t"), " \t"), width))
			continue
		}
		if strings.TrimSpace(raw) == "" {
			out = append(out, "")
			continue
		}
		if i+1 < len(rawLines) && strings.Contains(raw, "|") {
			if aligns, ok := md2TableSeparator(rawLines[i+1]); ok {
				header := md2SplitTableRow(raw)
				if len(header) > 0 && len(header) == len(aligns) {
					var rows [][]string
					j := i + 2
					for ; j < len(rawLines); j++ {
						rowLine := rawLines[j]
						if strings.TrimSpace(rowLine) == "" || !strings.Contains(rowLine, "|") {
							break
						}
						cells := md2SplitTableRow(rowLine)
						for len(cells) < len(header) {
							cells = append(cells, "")
						}
						rows = append(rows, cells[:len(header)])
					}
					out = append(out, r.md2TableLines(header, rows, aligns, width)...)
					i = j - 1
					continue
				}
			}
		}
		if md2IsHR(raw) {
			out = append(out, r.md2DimLine(strings.Repeat("─", width), width))
			continue
		}
		if level, content, ok := md2ATXHeading(raw); ok {
			code := "1"
			if level == 1 {
				code = "1;4"
			}
			out = append(out, r.md2Wrap(md2TokenizeInline(content, code), width, "", "")...)
			continue
		}
		if levels, content, ok := md2Blockquote(raw); ok {
			prefix := strings.Repeat(r.styled("│", "2")+" ", levels)
			out = append(out, r.md2Wrap(md2TokenizeInline(content, ""), width, prefix, prefix)...)
			continue
		}
		if prefix, cont, content, ok := md2ListItem(raw); ok {
			out = append(out, r.md2Wrap(md2TokenizeInline(content, ""), width, prefix, cont)...)
			continue
		}
		// Paragraph: gather soft-wrapped lines until a blank line or
		// the start of another block.
		para := []string{strings.TrimSpace(raw)}
		j := i + 1
		for ; j < len(rawLines); j++ {
			next := rawLines[j]
			if strings.TrimSpace(next) == "" || md2StartsBlock(rawLines, j) {
				break
			}
			para = append(para, strings.TrimSpace(next))
		}
		out = append(out, r.md2Wrap(md2TokenizeInline(strings.Join(para, " "), ""), width, "", "")...)
		i = j - 1
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

// md2DimLine renders one dimmed line (fence, code, rule), truncated
// to width. An empty line stays empty rather than carrying codes.
func (r *Renderer) md2DimLine(s string, width int) string {
	if s == "" {
		return ""
	}
	return truncVis(r.styled(s, "2"), width)
}

// md2Fence reports whether raw opens or closes a fenced code block
// (a run of at least three backticks or tildes) and returns the
// fence's language tag, if any.
func md2Fence(raw string) (string, bool) {
	t := strings.TrimLeft(raw, " \t")
	if len(t) < 3 {
		return "", false
	}
	ch := t[0]
	if ch != '`' && ch != '~' {
		return "", false
	}
	n := 0
	for n < len(t) && t[n] == ch {
		n++
	}
	if n < 3 {
		return "", false
	}
	info := strings.TrimSpace(t[n:])
	if idx := strings.IndexAny(info, " \t"); idx >= 0 {
		info = info[:idx]
	}
	return info, true
}

// md2ATXHeading parses an ATX heading: one to six '#' followed by a
// space, tab, or end of line. A trailing closing run of '#'s preceded
// by a space is stripped.
func md2ATXHeading(raw string) (level int, content string, ok bool) {
	t := strings.TrimLeft(raw, " \t")
	n := 0
	for n < len(t) && t[n] == '#' {
		n++
	}
	if n == 0 || n > 6 {
		return 0, "", false
	}
	rest := t[n:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return 0, "", false
	}
	content = strings.TrimSpace(rest)
	if idx := strings.LastIndex(content, " #"); idx >= 0 && strings.Trim(content[idx+1:], "#") == "" {
		content = strings.TrimSpace(content[:idx])
	} else if strings.Trim(content, "#") == "" {
		content = ""
	}
	return n, content, true
}

// md2IsHR reports whether raw is a horizontal rule: at least three
// of the same '-', '*', or '_' marker, optionally space separated.
func md2IsHR(raw string) bool {
	var ch byte
	count := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == ' ' || c == '\t' {
			continue
		}
		if c != '-' && c != '*' && c != '_' {
			return false
		}
		if count == 0 {
			ch = c
		} else if c != ch {
			return false
		}
		count++
	}
	return count >= 3
}

// md2Blockquote parses a blockquote line: one or more '>' markers,
// each optionally followed by one space. It returns the nesting
// level and the remaining content.
func md2Blockquote(raw string) (levels int, content string, ok bool) {
	t := strings.TrimLeft(raw, " \t")
	for len(t) > 0 && t[0] == '>' {
		levels++
		t = t[1:]
		if len(t) > 0 && (t[0] == ' ' || t[0] == '\t') {
			t = t[1:]
		}
	}
	if levels == 0 {
		return 0, "", false
	}
	return levels, strings.TrimRight(t, " \t"), true
}

// md2ListItem parses a list item line. The indent is two columns per
// nesting level (a tab counts as two). Unordered markers render as
// a bullet; ordered markers keep their number ("3." or "3)").
func md2ListItem(raw string) (prefix, cont, content string, ok bool) {
	cols, i := 0, 0
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
		if raw[i] == '\t' {
			cols += 2
		} else {
			cols++
		}
		i++
	}
	rest := raw[i:]
	if rest == "" {
		return "", "", "", false
	}
	indent := strings.Repeat(" ", (cols/2)*2)
	if rest[0] == '-' || rest[0] == '*' || rest[0] == '+' {
		after := rest[1:]
		if after != "" && after[0] != ' ' && after[0] != '\t' {
			return "", "", "", false
		}
		return indent + "• ", indent + "  ", strings.TrimLeft(after, " \t"), true
	}
	if strings.HasPrefix(rest, "•") {
		after := strings.TrimPrefix(rest, "•")
		if after != "" && after[0] != ' ' && after[0] != '\t' {
			return "", "", "", false
		}
		return indent + "• ", indent + "  ", strings.TrimLeft(after, " \t"), true
	}
	j := 0
	for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
		j++
	}
	if j > 0 && j < len(rest) && (rest[j] == '.' || rest[j] == ')') {
		after := rest[j+1:]
		if after == "" || after[0] == ' ' || after[0] == '\t' {
			marker := rest[:j] + ". "
			return indent + marker, indent + strings.Repeat(" ", len(marker)), strings.TrimLeft(after, " \t"), true
		}
	}
	return "", "", "", false
}

// md2StartsBlock reports whether lines[i] begins a non-paragraph
// block, so paragraph gathering can stop before it.
func md2StartsBlock(lines []string, i int) bool {
	raw := lines[i]
	if _, ok := md2Fence(raw); ok {
		return true
	}
	if md2IsHR(raw) {
		return true
	}
	if _, _, ok := md2ATXHeading(raw); ok {
		return true
	}
	if _, _, ok := md2Blockquote(raw); ok {
		return true
	}
	if _, _, _, ok := md2ListItem(raw); ok {
		return true
	}
	if i+1 < len(lines) && strings.Contains(raw, "|") {
		if aligns, ok := md2TableSeparator(lines[i+1]); ok && len(aligns) == len(md2SplitTableRow(raw)) {
			return true
		}
	}
	return false
}

// --- inline tokenization ---

// md2Seg is one run of inline text sharing a single ANSI code (""
// for plain). Segments hold plain text only; escapes are applied
// when a finished line is assembled, never before wrapping.
type md2Seg struct {
	text string
	code string
}

// md2JoinCodes merges two ANSI parameter lists, dropping duplicate
// parameters while preserving order.
func md2JoinCodes(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	seen := map[string]bool{}
	var parts []string
	for _, code := range []string{a, b} {
		for _, p := range strings.Split(code, ";") {
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ";")
}

func md2IsEscapable(b byte) bool {
	if b >= 128 {
		return false
	}
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == ' ', b == '\t':
		return false
	}
	return true
}

// md2TokenizeInline splits s into styled segments. base is the ANSI
// code inherited by plain text (and merged into nested constructs);
// emphasis and link contents are tokenized recursively under their
// merged code. Unmatched markers stay literal.
func md2TokenizeInline(s, base string) []md2Seg {
	var segs []md2Seg
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			segs = append(segs, md2Seg{text: buf.String(), code: base})
			buf.Reset()
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && md2IsEscapable(s[i+1]):
			buf.WriteByte(s[i+1])
			i += 2
		case c == '`':
			n := 0
			for i+n < len(s) && s[i+n] == '`' {
				n++
			}
			marker := strings.Repeat("`", n)
			if idx := strings.Index(s[i+n:], marker); idx >= 0 {
				flush()
				content := s[i+n : i+n+idx]
				if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.TrimSpace(content) != "" {
					content = content[1 : len(content)-1]
				}
				segs = append(segs, md2Seg{text: content, code: md2JoinCodes(base, "38;5;81")})
				i += n + idx + n
			} else {
				buf.WriteString(marker)
				i += n
			}
		case c == '[':
			if text, url, end, ok := md2ParseLink(s, i); ok {
				flush()
				if text == "" {
					text = url
				}
				segs = append(segs, md2TokenizeInline(text, md2JoinCodes(base, "4"))...)
				if url != "" && url != text {
					segs = append(segs, md2Seg{text: " (" + url + ")", code: md2JoinCodes(base, "2")})
				}
				i = end
			} else {
				buf.WriteByte(c)
				i++
			}
		case c == '*' || c == '_':
			if inner, end, code, ok := md2ParseEmphasis(s, i); ok {
				flush()
				segs = append(segs, md2TokenizeInline(inner, md2JoinCodes(base, code))...)
				i = end
			} else {
				buf.WriteByte(c)
				i++
			}
		default:
			buf.WriteByte(c)
			i++
		}
	}
	flush()
	return segs
}

// md2ParseLink parses "[text](url)" starting at s[i] == '['. An
// optional link title after the URL is dropped, as is an
// angle-bracketed URL's brackets.
func md2ParseLink(s string, i int) (text, url string, end int, ok bool) {
	closeIdx := strings.Index(s[i+1:], "]")
	if closeIdx < 0 {
		return "", "", 0, false
	}
	closeBracket := i + 1 + closeIdx
	if closeBracket+1 >= len(s) || s[closeBracket+1] != '(' {
		return "", "", 0, false
	}
	endParen := strings.Index(s[closeBracket+2:], ")")
	if endParen < 0 {
		return "", "", 0, false
	}
	url = strings.TrimSpace(s[closeBracket+2 : closeBracket+2+endParen])
	if idx := strings.IndexAny(url, " \t"); idx >= 0 {
		url = url[:idx]
	}
	url = strings.Trim(url, "<>")
	return s[i+1 : closeBracket], url, closeBracket + 2 + endParen + 1, true
}

// md2ParseEmphasis parses an emphasis opener at s[i]: a run of one
// (italic), two (bold), or three (bold+italic) '*' or '_'. Runs of
// '_' may not open or close inside a word, so snake_case survives.
func md2ParseEmphasis(s string, i int) (inner string, end int, code string, ok bool) {
	ch := s[i]
	if ch == '_' && i > 0 {
		if prev, _ := utf8.DecodeLastRuneInString(s[:i]); unicode.IsLetter(prev) || unicode.IsDigit(prev) {
			return "", 0, "", false
		}
	}
	n := 0
	for i+n < len(s) && s[i+n] == ch {
		n++
	}
	run := n
	if run > 3 {
		run = 3
	}
	marker := strings.Repeat(string(ch), run)
	switch run {
	case 3:
		code = "1;3"
	case 2:
		code = "1"
	default:
		code = "3"
	}
	rest := s[i+run:]
	idx := strings.Index(rest, marker)
	if idx <= 0 {
		return "", 0, "", false
	}
	inner = rest[:idx]
	if strings.TrimSpace(inner) == "" {
		return "", 0, "", false
	}
	end = i + run + idx + run
	if ch == '_' && end < len(s) {
		if next, _ := utf8.DecodeRuneInString(s[end:]); unicode.IsLetter(next) || unicode.IsDigit(next) {
			return "", 0, "", false
		}
	}
	return inner, end, code, true
}

// --- segment-aware wrapping ---

// md2Word is one whitespace-separated word of a segment, with the
// segment's ANSI code. Word text is always plain.
type md2Word struct {
	text string
	code string
}

// md2Wrap lays segments out on lines of at most width visible
// columns, greedily packing words (hard-splitting a word longer
// than a line, by rune). firstPrefix starts the first line and
// contPrefix the rest; both may already contain ANSI codes.
func (r *Renderer) md2Wrap(segs []md2Seg, width int, firstPrefix, contPrefix string) []string {
	if width < 1 {
		width = 1
	}
	var words []md2Word
	for _, s := range segs {
		for _, f := range strings.Fields(s.text) {
			words = append(words, md2Word{text: f, code: s.code})
		}
	}
	if len(words) == 0 {
		line := strings.TrimRight(firstPrefix, " ")
		if visLen(line) == 0 {
			return []string{""}
		}
		return []string{truncVis(line, width)}
	}
	availFor := func(prefix string) int {
		if a := width - visLen(prefix); a >= 1 {
			return a
		}
		return 1
	}
	prefix := firstPrefix
	avail := availFor(prefix)
	var lines []string
	var cur []md2Word
	curVis := 0
	flush := func() {
		var b strings.Builder
		b.WriteString(prefix)
		for idx, w := range cur {
			if idx > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(r.styled(w.text, w.code))
		}
		lines = append(lines, truncVis(b.String(), width))
	}
	resetLine := func() {
		prefix = contPrefix
		avail = availFor(prefix)
		cur = cur[:0]
		curVis = 0
	}
	for _, wd := range words {
		rest := []rune(wd.text)
		for len(rest) > 0 {
			if len(cur) > 0 {
				if curVis+1+len(rest) <= avail {
					cur = append(cur, md2Word{text: string(rest), code: wd.code})
					curVis += 1 + len(rest)
					rest = nil
				} else {
					flush()
					resetLine()
				}
				continue
			}
			if len(rest) <= avail {
				cur = append(cur, md2Word{text: string(rest), code: wd.code})
				curVis = len(rest)
				rest = nil
			} else {
				cur = append(cur, md2Word{text: string(rest[:avail]), code: wd.code})
				flush()
				resetLine()
				rest = rest[avail:]
			}
		}
	}
	if len(cur) > 0 {
		flush()
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

// --- pipe tables ---

const (
	md2AlignLeft = iota
	md2AlignRight
	md2AlignCenter
)

// md2SplitTableRow splits a pipe-table row into trimmed cells.
// Leading and trailing pipes are optional; "\|" is a literal pipe.
func md2SplitTableRow(raw string) []string {
	t := strings.TrimSpace(raw)
	if strings.HasPrefix(t, "|") {
		t = t[1:]
	}
	if strings.HasSuffix(t, "|") && !strings.HasSuffix(t, "\\|") {
		t = t[:len(t)-1]
	}
	var cells []string
	var b strings.Builder
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c == '\\' && i+1 < len(t) && (t[i+1] == '|' || t[i+1] == '\\') {
			b.WriteByte(t[i+1])
			i++
			continue
		}
		if c == '|' {
			cells = append(cells, strings.TrimSpace(b.String()))
			b.Reset()
			continue
		}
		b.WriteByte(c)
	}
	cells = append(cells, strings.TrimSpace(b.String()))
	return cells
}

// md2TableSeparator parses a header separator row ("|---|---|"),
// returning the column alignment from its colons. Every cell must
// be dashes with at most one colon on either side.
func md2TableSeparator(raw string) ([]int, bool) {
	if !strings.Contains(raw, "-") {
		return nil, false
	}
	cells := md2SplitTableRow(raw)
	if len(cells) == 0 {
		return nil, false
	}
	aligns := make([]int, len(cells))
	for i, c := range cells {
		left := strings.HasPrefix(c, ":")
		right := strings.HasSuffix(c, ":")
		core := strings.Trim(c, ":")
		if core == "" || strings.Trim(core, "-") != "" {
			return nil, false
		}
		switch {
		case left && right:
			aligns[i] = md2AlignCenter
		case right:
			aligns[i] = md2AlignRight
		default:
			aligns[i] = md2AlignLeft
		}
	}
	return aligns, true
}

// md2TableLines renders a pipe table as aligned columns joined by
// " | ", sized to the widest cell in each column and shrunk from
// the widest column until the row fits width. Header cells are
// bold; cell content keeps its inline styling. The separator row
// itself is not emitted.
func (r *Renderer) md2TableLines(header []string, rows [][]string, aligns []int, width int) []string {
	n := len(header)
	if n == 0 {
		return nil
	}
	type md2Cell struct {
		styled string
		vis    int
	}
	renderCell := func(text, base string) md2Cell {
		var b strings.Builder
		vis := 0
		for _, s := range md2TokenizeInline(text, base) {
			b.WriteString(r.styled(s.text, s.code))
			vis += len([]rune(s.text))
		}
		return md2Cell{styled: b.String(), vis: vis}
	}
	headerCells := make([]md2Cell, n)
	widths := make([]int, n)
	for i := 0; i < n; i++ {
		headerCells[i] = renderCell(header[i], "1")
		widths[i] = headerCells[i].vis
	}
	rowCells := make([][]md2Cell, len(rows))
	for ri, row := range rows {
		rowCells[ri] = make([]md2Cell, n)
		for i := 0; i < n; i++ {
			rowCells[ri][i] = renderCell(row[i], "")
			if rowCells[ri][i].vis > widths[i] {
				widths[i] = rowCells[ri][i].vis
			}
		}
	}
	for i := range widths {
		if widths[i] < 1 {
			widths[i] = 1
		}
	}
	total := func() int {
		t := 0
		for _, w := range widths {
			t += w
		}
		if n > 1 {
			t += 3 * (n - 1)
		}
		return t
	}
	for total() > width {
		maxIdx, maxW := -1, 1
		for i, w := range widths {
			if w > maxW {
				maxIdx, maxW = i, w
			}
		}
		if maxIdx < 0 {
			break
		}
		widths[maxIdx]--
	}
	build := func(cells []md2Cell) string {
		parts := make([]string, n)
		for i, c := range cells {
			s := c.styled
			if c.vis > widths[i] {
				s = truncVis(s, widths[i])
			}
			switch aligns[i] {
			case md2AlignRight:
				s = padLeftVis(s, widths[i])
			case md2AlignCenter:
				if d := widths[i] - visLen(s); d > 0 {
					s = strings.Repeat(" ", d/2) + s + strings.Repeat(" ", d-d/2)
				}
			default:
				s = padVis(s, widths[i])
			}
			parts[i] = s
		}
		return truncVis(strings.Join(parts, " | "), width)
	}
	lines := []string{build(headerCells)}
	for _, rc := range rowCells {
		lines = append(lines, build(rc))
	}
	return lines
}

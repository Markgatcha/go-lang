package golang_test

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

var md2ANSIRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func md2Render(t *testing.T, md string, width int, color bool) (out string) {
	t.Helper()
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("render panicked: %v\nmarkdown:\n%s", rec, md)
		}
	}()
	src := "root = MarkDownRenderer(" + strconv.Quote(md) + ")\n"
	result := golang.Parse(src, golang.TerminalLibrary())
	if len(result.Errors) > 0 {
		t.Fatalf("parse errors: %+v\nmarkdown:\n%s", result.Errors, md)
	}
	return golang.NewRenderer(width, color).Render(result)
}

func md2Strip(s string) string {
	return md2ANSIRe.ReplaceAllString(s, "")
}

func md2CheckWidths(t *testing.T, out string, width int) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if n := len([]rune(md2Strip(line))); n > width {
			t.Errorf("line %d visible width = %d, want <= %d: %q", i, n, width, md2Strip(line))
		}
	}
}

func md2PipePositions(line string) []int {
	var pos []int
	for i, r := range []rune(line) {
		if r == '|' {
			pos = append(pos, i)
		}
	}
	return pos
}

func TestMarkdown2Fixture(t *testing.T) {
	width := 40
	md := strings.Join([]string{
		"# Title Here",
		"## Section Two",
		"###### Deep Heading",
		"Paragraph with **bold words** and *italic words* and `code` plus a [link](https://example.com) and trailing words so this paragraph wraps.",
		"- top bullet",
		"  - nested bullet",
		"3. third ordered",
		"4. fourth ordered",
		"> quoted text here",
		"---",
		"```go",
		"**not bold** x := 1",
		"```",
		"| Name | Role | Score |",
		"| :--- | ---: | :---: |",
		"| Ada | dev | 9 |",
		"| Bo | ops | 10 |",
	}, "\n")

	colored := md2Render(t, md, width, true)
	md2CheckWidths(t, colored, width)
	for _, want := range []string{
		"\x1b[1m",       // **bold**
		"\x1b[3m",       // *italic*
		"\x1b[38;5;81m", // `code`
		"\x1b[4m",       // link text underlined
		"\x1b[2m",       // dim URL / fence / quote / rule
		"\x1b[2m```go",  // fence language kept, dimmed
		"https://example.com",
		"**not bold** x := 1", // (plain text present in both modes)
	} {
		if !strings.Contains(colored, want) {
			t.Errorf("colored output missing %q:\n%s", want, colored)
		}
	}

	if stripped := md2Strip(colored); !strings.Contains(stripped, "Title Here") {
		t.Errorf("stripped colored output missing heading text:\n%s", stripped)
	}

	plain := md2Render(t, md, width, false)
	md2CheckWidths(t, plain, width)
	if strings.Contains(plain, "\x1b") {
		t.Errorf("plain output contains escape codes:\n%q", plain)
	}
	for _, want := range []string{
		"Title Here",
		"Section Two",
		"Deep Heading",
		"bold",
		"italic",
		"code",
		"link",
		"https://example.com",
		"top bullet",
		"nested bullet",
		"3. third ordered",
		"4. fourth ordered",
		"quoted text here",
		"**not bold** x := 1",
		"```go",
		"Ada",
		"Bo",
		"Score",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain output missing %q:\n%s", want, plain)
		}
	}
	for _, bad := range []string{"# Title", "## Section", "###### Deep"} {
		if strings.Contains(plain, bad) {
			t.Errorf("plain output still contains heading marker %q:\n%s", bad, plain)
		}
	}

	lines := strings.Split(plain, "\n")
	wantHR := strings.Repeat("─", width)
	foundHR := false
	foundNested := false
	foundQuote := false
	var headerPipes []int
	var rowPipes [][]int
	for _, line := range lines {
		if line == wantHR {
			foundHR = true
		}
		if strings.HasPrefix(line, "  • nested") {
			foundNested = true
		}
		if strings.Contains(line, "nested bullet") && !strings.HasPrefix(line, "  • ") {
			t.Errorf("nested bullet line = %q, want %q prefix", line, "  • ")
		}
		if strings.Contains(line, "│") && strings.Contains(line, "quoted text") {
			foundQuote = true
		}
		if strings.Contains(line, "Name") && strings.Contains(line, "Role") && strings.Contains(line, "Score") {
			headerPipes = md2PipePositions(line)
		}
		if strings.Contains(line, "Ada") || strings.Contains(line, "Bo") {
			rowPipes = append(rowPipes, md2PipePositions(line))
		}
	}
	if !foundHR {
		t.Errorf("plain output missing full-width rule %q:\n%s", wantHR, plain)
	}
	if !foundNested {
		t.Errorf("plain output missing nested bullet line:\n%s", plain)
	}
	if !foundQuote {
		t.Errorf("plain output missing quoted text line:\n%s", plain)
	}
	if len(headerPipes) == 0 {
		t.Fatalf("table header line not found:\n%s", plain)
	}
	if len(rowPipes) != 2 {
		t.Fatalf("found %d table data rows, want 2:\n%s", len(rowPipes), plain)
	}
	for i, pos := range rowPipes {
		if !reflect.DeepEqual(pos, headerPipes) {
			t.Errorf("table row %d pipe positions = %v, header = %v (columns misaligned):\n%s", i, pos, headerPipes, plain)
		}
	}
}

func TestMarkdown2Edges(t *testing.T) {
	cases := []struct {
		name     string
		md       string
		width    int
		plainHas string
	}{
		{name: "empty", md: "", width: 24},
		{name: "unclosed markers", md: "plain **unclosed and `open code and [broken](url", width: 24, plainHas: "unclosed"},
		{name: "seven hashes not heading", md: "####### not a heading", width: 24, plainHas: "####### not a heading"},
		{name: "pipe without separator", md: "a | b\nplain continuation\nmore text here", width: 24, plainHas: "a | b"},
		{name: "hr variants", md: "***\n___\n- - -", width: 12, plainHas: "─"},
		{name: "nested quote", md: "> > deep quote", width: 24, plainHas: "deep quote"},
		{name: "unclosed fence", md: "```py\nx = 1", width: 24, plainHas: "x = 1"},
		{name: "tiny width long word", md: "antidisestablishmentarianism and **bold** words", width: 8, plainHas: "bold"},
		{name: "url equals text", md: "see [https://example.com](https://example.com) now", width: 24, plainHas: "https://example.com"},
		{name: "snake case", md: "foo_bar_baz and _italic_ here", width: 24, plainHas: "foo_bar_baz"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			colored := md2Render(t, tc.md, tc.width, true)
			md2CheckWidths(t, colored, tc.width)
			plain := md2Render(t, tc.md, tc.width, false)
			md2CheckWidths(t, plain, tc.width)
			if strings.Contains(plain, "\x1b") {
				t.Errorf("plain output contains escape codes: %q", plain)
			}
			if tc.plainHas != "" && !strings.Contains(md2Strip(plain), tc.plainHas) {
				t.Errorf("plain output missing %q:\n%s", tc.plainHas, plain)
			}
		})
	}
}

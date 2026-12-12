package golang_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	golang "github.com/Markgatcha/go-lang"
)

// cardBorderRender parses src against the terminal library and renders
// it at the given width/color, failing on parse errors.
func cardBorderRender(t *testing.T, src string, width int, color bool, opts ...golang.RendererOption) string {
	t.Helper()
	res := golang.Parse(src, golang.TerminalLibrary())
	if len(res.Errors) > 0 {
		t.Fatalf("parse errors: %+v\nsrc:\n%s", res.Errors, src)
	}
	return golang.NewRenderer(width, color, opts...).Render(res)
}

func cardBorderStrip(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
}

// cardBorderContentIndex returns the rune index of needle in the first
// stripped line containing it, or -1.
func cardBorderContentIndex(out, needle string) int {
	for _, line := range strings.Split(out, "\n") {
		stripped := cardBorderStrip(line)
		if strings.Contains(stripped, needle) {
			runes := []rune(stripped)
			for i := 0; i+utf8.RuneCountInString(needle) <= len(runes); i++ {
				if string(runes[i:i+utf8.RuneCountInString(needle)]) == needle {
					return i
				}
			}
			return -1
		}
	}
	return -1
}

func cardBorderCheckWidth(t *testing.T, out string, width int) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		stripped := cardBorderStrip(line)
		if n := utf8.RuneCountInString(stripped); n != width {
			t.Errorf("line visible width = %d, want %d: %q", n, width, stripped)
		}
	}
}

func TestCardBorderRounded(t *testing.T) {
	src := `root = Card([TextContent("hello card")], "info", "column", 1, null, null, null, "rounded")` + "\n"
	out := cardBorderRender(t, src, 40, false)
	for _, want := range []string{"╭", "╮", "╰", "╯", "hello card"} {
		if !strings.Contains(out, want) {
			t.Errorf("rounded card missing %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"┌", "┐", "└", "┘", "╔", "╚"} {
		if strings.Contains(out, bad) {
			t.Errorf("rounded card unexpectedly contains %q:\n%s", bad, out)
		}
	}
	lines := strings.Split(cardBorderStrip(out), "\n")
	if len(lines) < 3 {
		t.Fatalf("rounded card lines = %d, want >= 3:\n%s", len(lines), out)
	}
	if !strings.HasPrefix(lines[0], "╭") || !strings.HasSuffix(lines[0], "╮") {
		t.Errorf("top border = %q, want ╭...╮", lines[0])
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "╰") || !strings.HasSuffix(last, "╯") {
		t.Errorf("bottom border = %q, want ╰...╯", last)
	}
	for _, line := range lines[1 : len(lines)-1] {
		if !strings.HasPrefix(line, "│") || !strings.HasSuffix(line, "│") {
			t.Errorf("middle line = %q, want │...│ bars", line)
		}
	}
	cardBorderCheckWidth(t, out, 40)
}

func TestCardBorderNormal(t *testing.T) {
	src := `root = Card([TextContent("hello card")], "success", "column", 1, null, null, null, "normal")` + "\n"
	out := cardBorderRender(t, src, 40, false)
	for _, want := range []string{"┌", "┐", "└", "┘", "│", "hello card"} {
		if !strings.Contains(out, want) {
			t.Errorf("normal card missing %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"╭", "╮", "╰", "╯", "╔", "╚"} {
		if strings.Contains(out, bad) {
			t.Errorf("normal card unexpectedly contains %q:\n%s", bad, out)
		}
	}
	cardBorderCheckWidth(t, out, 40)
}

func TestCardBorderDouble(t *testing.T) {
	src := `root = Card([TextContent("hello card")], "warning", "column", 1, null, null, null, "double")` + "\n"
	out := cardBorderRender(t, src, 40, false)
	for _, want := range []string{"╔", "╗", "╚", "╝", "║", "═", "hello card"} {
		if !strings.Contains(out, want) {
			t.Errorf("double card missing %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"╭", "┌", "└"} {
		if strings.Contains(out, bad) {
			t.Errorf("double card unexpectedly contains %q:\n%s", bad, out)
		}
	}
	cardBorderCheckWidth(t, out, 40)
}

func TestCardBorderPaddingShiftsContent(t *testing.T) {
	base := `root = Card([TextContent("hello card")], "info", "column", 1, null, null, null, "rounded")` + "\n"
	padded := `root = Card([TextContent("hello card")], "info", "column", 1, null, null, null, "rounded", 3)` + "\n"
	outBase := cardBorderRender(t, base, 40, false)
	outPadded := cardBorderRender(t, padded, 40, false)
	idxBase := cardBorderContentIndex(outBase, "hello card")
	idxPadded := cardBorderContentIndex(outPadded, "hello card")
	if idxBase < 0 || idxPadded < 0 {
		t.Fatalf("content indexes base=%d padded=%d:\nbase:\n%s\npadded:\n%s", idxBase, idxPadded, outBase, outPadded)
	}
	if idxPadded != idxBase+3 {
		t.Errorf("padding=3 shifted content index from %d to %d, want %d", idxBase, idxPadded, idxBase+3)
	}
	cardBorderCheckWidth(t, outBase, 40)
	cardBorderCheckWidth(t, outPadded, 40)
}

func TestCardBorderPaddingWithoutBorderProp(t *testing.T) {
	base := `root = Card([TextContent("hello card")], "info")` + "\n"
	padded := `root = Card([TextContent("hello card")], "info", "column", 1, null, null, null, null, 2)` + "\n"
	outBase := cardBorderRender(t, base, 40, false)
	outPadded := cardBorderRender(t, padded, 40, false)
	if !strings.HasPrefix(cardBorderStrip(outPadded), "┌") {
		t.Errorf("padding-only card should keep legacy corners:\n%s", outPadded)
	}
	idxBase := cardBorderContentIndex(outBase, "hello card")
	idxPadded := cardBorderContentIndex(outPadded, "hello card")
	if idxPadded != idxBase+2 {
		t.Errorf("padding=2 shifted content index from %d to %d, want %d", idxBase, idxPadded, idxBase+2)
	}
	cardBorderCheckWidth(t, outPadded, 40)
}

func TestCardNoBorderPropLegacyUnchanged(t *testing.T) {
	src := `root = Card([TextContent("hello")])` + "\n"
	out := cardBorderRender(t, src, 20, false)
	want := strings.Join([]string{
		"┌" + strings.Repeat("─", 18) + "┐",
		"│ hello" + strings.Repeat(" ", 11) + " │",
		"└" + strings.Repeat("─", 18) + "┘",
	}, "\n")
	if out != want {
		t.Errorf("legacy card rendering changed:\ngot:\n%q\nwant:\n%q", out, want)
	}
	// The legacy path colors with borderCode, so a requested color
	// profile must not change its bytes either.
	colorDefault := cardBorderRender(t, src, 20, true)
	colorTrue := cardBorderRender(t, src, 20, true, golang.WithColorProfile(golang.ProfileTrueColor))
	color256 := cardBorderRender(t, src, 20, true, golang.WithColorProfile(golang.ProfileANSI256))
	if colorTrue != colorDefault || color256 != colorDefault {
		t.Errorf("legacy colored card changed with profile:\ndefault:\n%q\ntruecolor:\n%q\nansi256:\n%q", colorDefault, colorTrue, color256)
	}
}

func TestCardBorderColorProfiles(t *testing.T) {
	src := `root = Card([TextContent("hello card")], "info", "column", 1, null, null, null, "rounded")` + "\n"
	trueColor := cardBorderRender(t, src, 40, true, golang.WithColorProfile(golang.ProfileTrueColor))
	ansi256 := cardBorderRender(t, src, 40, true, golang.WithColorProfile(golang.ProfileANSI256))
	def := cardBorderRender(t, src, 40, true)
	if !strings.Contains(trueColor, "\x1b[38;2;95;215;255m") {
		t.Errorf("truecolor card missing info truecolor SGR for #5FD7FF:\n%q", trueColor)
	}
	if !strings.Contains(ansi256, "\x1b[38;5;") {
		t.Errorf("ansi256 card missing 256-color SGR:\n%q", ansi256)
	}
	if strings.Contains(ansi256, "38;2;") {
		t.Errorf("ansi256 card unexpectedly contains truecolor SGR:\n%q", ansi256)
	}
	if trueColor == ansi256 {
		t.Errorf("truecolor and ansi256 cards rendered identically:\n%q", trueColor)
	}
	if def != ansi256 {
		t.Errorf("default profile should resolve deterministically to ANSI256:\ndefault:\n%q\nansi256:\n%q", def, ansi256)
	}
	plain := cardBorderRender(t, src, 40, false, golang.WithColorProfile(golang.ProfileTrueColor))
	if strings.Contains(plain, "\x1b[") {
		t.Errorf("Color=false card contains ANSI escapes:\n%q", plain)
	}
	if cardBorderStrip(trueColor) != cardBorderStrip(plain) {
		t.Errorf("color profile changed card geometry:\ncolor:\n%q\nplain:\n%q", cardBorderStrip(trueColor), cardBorderStrip(plain))
	}
}

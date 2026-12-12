package golang

import (
	"os"
	"slices"
	"testing"
)

func TestParseHexColor(t *testing.T) {
	valid := []struct {
		in      string
		r, g, b uint8
	}{
		{"#FF0000", 255, 0, 0},
		{"FF0000", 255, 0, 0},
		{"#ff0000", 255, 0, 0},
		{"#Ff00Aa", 255, 0, 170},
		{"#f00", 255, 0, 0},
		{"f00", 255, 0, 0},
		{"#0F8", 0, 255, 136},
		{"#abc", 170, 187, 204},
		{"#ABC", 170, 187, 204},
		{"#7AA2F7", 122, 162, 247},
		{"#000000", 0, 0, 0},
		{"#FFFFFF", 255, 255, 255},
		{"#000", 0, 0, 0},
	}
	for _, tc := range valid {
		r, g, b, ok := ParseHexColor(tc.in)
		if !ok || r != tc.r || g != tc.g || b != tc.b {
			t.Errorf("ParseHexColor(%q) = (%d,%d,%d,%v), want (%d,%d,%d,true)", tc.in, r, g, b, ok, tc.r, tc.g, tc.b)
		}
	}

	invalid := []string{"", "#", "#12", "#1234", "#12345", "#1234567", "#GG0000", "#FF00ZZ", "red", "##FF0000", "#gggggg"}
	for _, in := range invalid {
		r, g, b, ok := ParseHexColor(in)
		if ok || r != 0 || g != 0 || b != 0 {
			t.Errorf("ParseHexColor(%q) = (%d,%d,%d,%v), want (0,0,0,false)", in, r, g, b, ok)
		}
	}
}

func TestColorProfileConstants(t *testing.T) {
	if ProfileNone != 0 {
		t.Errorf("ProfileNone = %d, want 0 (zero value must mean no color)", ProfileNone)
	}
	if !(ProfileNone < ProfileANSI16 && ProfileANSI16 < ProfileANSI256 && ProfileANSI256 < ProfileTrueColor) {
		t.Errorf("profile order = %d,%d,%d,%d, want ascending None<ANSI16<ANSI256<TrueColor",
			ProfileNone, ProfileANSI16, ProfileANSI256, ProfileTrueColor)
	}
}

func TestTrueColorCodes(t *testing.T) {
	cases := []struct{ hex, fg, bg string }{
		{"#FF0000", "38;2;255;0;0", "48;2;255;0;0"},
		{"FF0000", "38;2;255;0;0", "48;2;255;0;0"},
		{"#0F8", "38;2;0;255;136", "48;2;0;255;136"},
		{"#7AA2F7", "38;2;122;162;247", "48;2;122;162;247"},
		{"#000000", "38;2;0;0;0", "48;2;0;0;0"},
	}
	for _, tc := range cases {
		if got := ProfileTrueColor.FG(tc.hex); got != tc.fg {
			t.Errorf("TrueColor.FG(%q) = %q, want %q", tc.hex, got, tc.fg)
		}
		if got := ProfileTrueColor.BG(tc.hex); got != tc.bg {
			t.Errorf("TrueColor.BG(%q) = %q, want %q", tc.hex, got, tc.bg)
		}
	}
}

func TestANSI256ColorCodes(t *testing.T) {
	cases := []struct{ hex, fg, bg string }{
		{"#FF0000", "38;5;196", "48;5;196"},
		{"#808080", "38;5;244", "48;5;244"},
		{"#000000", "38;5;16", "48;5;16"},
		{"#FFFFFF", "38;5;231", "48;5;231"},
	}
	for _, tc := range cases {
		if got := ProfileANSI256.FG(tc.hex); got != tc.fg {
			t.Errorf("ANSI256.FG(%q) = %q, want %q", tc.hex, got, tc.fg)
		}
		if got := ProfileANSI256.BG(tc.hex); got != tc.bg {
			t.Errorf("ANSI256.BG(%q) = %q, want %q", tc.hex, got, tc.bg)
		}
	}
}

func TestANSI16ColorCodes(t *testing.T) {
	cases := []struct{ hex, fg, bg string }{
		{"#FF0000", "91", "101"},
		{"#000000", "30", "40"},
		{"#FFFFFF", "97", "107"},
		{"#808080", "90", "100"},
	}
	for _, tc := range cases {
		if got := ProfileANSI16.FG(tc.hex); got != tc.fg {
			t.Errorf("ANSI16.FG(%q) = %q, want %q", tc.hex, got, tc.fg)
		}
		if got := ProfileANSI16.BG(tc.hex); got != tc.bg {
			t.Errorf("ANSI16.BG(%q) = %q, want %q", tc.hex, got, tc.bg)
		}
	}
}

// TestPaletteDownsample pins the euclidean nearest-color results for
// every palette color at ANSI-256 and ANSI-16 so downsampler changes
// are caught explicitly.
func TestPaletteDownsample(t *testing.T) {
	cases := []struct {
		name string
		hex  string
		c256 string
		c16  string
	}{
		{"accent", "#7AA2F7", "38;5;111", "94"},
		{"purple", "#BB9AF7", "38;5;141", "37"},
		{"cyan", "#7DCFFF", "38;5;117", "37"},
		{"success", "#9ECE6A", "38;5;149", "90"},
		{"warning", "#E0AF68", "38;5;179", "33"},
		{"danger", "#F7768E", "38;5;210", "90"},
		{"muted", "#7A8299", "38;5;102", "90"},
		{"border", "#3B4261", "38;5;239", "90"},
		{"info", "#5FD7FF", "38;5;81", "96"},
		{"text", "#E2E6F0", "38;5;254", "37"},
	}
	for _, tc := range cases {
		if got := Palette[tc.name]; got != tc.hex {
			t.Errorf("Palette[%q] = %q, want %q", tc.name, got, tc.hex)
		}
		if got := ProfileANSI256.FG(tc.hex); got != tc.c256 {
			t.Errorf("ANSI256.FG(%q) (%s) = %q, want %q", tc.name, tc.hex, got, tc.c256)
		}
		if got := ProfileANSI16.FG(tc.hex); got != tc.c16 {
			t.Errorf("ANSI16.FG(%q) (%s) = %q, want %q", tc.name, tc.hex, got, tc.c16)
		}
		if got := ProfileANSI256.BG(tc.hex); got != "48;5;"+tc.c256[len("38;5;"):] {
			t.Errorf("ANSI256.BG(%q) (%s) = %q, want 48;5; twin of %q", tc.name, tc.hex, got, tc.c256)
		}
	}
}

func TestNoneAndInvalidColor(t *testing.T) {
	if got := ProfileNone.FG("#FF0000"); got != "" {
		t.Errorf("None.FG(valid) = %q, want \"\"", got)
	}
	if got := ProfileNone.BG("#FF0000"); got != "" {
		t.Errorf("None.BG(valid) = %q, want \"\"", got)
	}
	for _, p := range []ColorProfile{ProfileNone, ProfileANSI16, ProfileANSI256, ProfileTrueColor} {
		for _, hex := range []string{"", "notacolor", "#12345", "#GG0000"} {
			if got := p.FG(hex); got != "" {
				t.Errorf("profile %d FG(%q) = %q, want \"\"", p, hex, got)
			}
			if got := p.BG(hex); got != "" {
				t.Errorf("profile %d BG(%q) = %q, want \"\"", p, hex, got)
			}
		}
	}
	if got := ColorProfile(99).FG("#FF0000"); got != "" {
		t.Errorf("unknown profile FG(valid) = %q, want \"\"", got)
	}
}

func TestPaletteExactValues(t *testing.T) {
	want := map[string]string{
		"accent":  "#7AA2F7",
		"purple":  "#BB9AF7",
		"cyan":    "#7DCFFF",
		"success": "#9ECE6A",
		"warning": "#E0AF68",
		"danger":  "#F7768E",
		"muted":   "#7A8299",
		"border":  "#3B4261",
		"info":    "#5FD7FF",
		"text":    "#E2E6F0",
	}
	if len(Palette) != len(want) {
		t.Errorf("len(Palette) = %d, want %d (%v)", len(Palette), len(want), Palette)
	}
	for k, v := range want {
		if Palette[k] != v {
			t.Errorf("Palette[%q] = %q, want %q", k, Palette[k], v)
		}
	}
}

func TestChartPaletteHex(t *testing.T) {
	want := []string{"#7AA2F7", "#9ECE6A", "#E0AF68", "#BB9AF7", "#7DCFFF", "#F7768E"}
	got := ChartPaletteHex()
	if !slices.Equal(got, want) {
		t.Errorf("ChartPaletteHex() = %v, want %v", got, want)
	}
	got[0] = "#000000"
	if again := ChartPaletteHex(); !slices.Equal(again, want) {
		t.Errorf("ChartPaletteHex() after mutating a returned slice = %v, want %v", again, want)
	}
}

func TestColorize(t *testing.T) {
	wrapped := []struct {
		name string
		p    ColorProfile
		hex  string
		want string
	}{
		{"truecolor", ProfileTrueColor, "#FF0000", "\x1b[38;2;255;0;0mhi\x1b[0m"},
		{"ansi256", ProfileANSI256, "#FF0000", "\x1b[38;5;196mhi\x1b[0m"},
		{"ansi16", ProfileANSI16, "#FF0000", "\x1b[91mhi\x1b[0m"},
	}
	for _, tc := range wrapped {
		if got := tc.p.Colorize("hi", tc.hex); got != tc.want {
			t.Errorf("%s Colorize = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := ProfileTrueColor.Colorize("", "#FF0000"); got != "\x1b[38;2;255;0;0m\x1b[0m" {
		t.Errorf("empty-string Colorize = %q, want wrapped empty string", got)
	}
	if got := ProfileNone.Colorize("hi", "#FF0000"); got != "hi" {
		t.Errorf("None Colorize = %q, want passthrough %q", got, "hi")
	}
	for _, p := range []ColorProfile{ProfileANSI16, ProfileANSI256, ProfileTrueColor} {
		if got := p.Colorize("hi", "notacolor"); got != "hi" {
			t.Errorf("profile %d Colorize(invalid hex) = %q, want passthrough %q", p, got, "hi")
		}
	}
}

func clearColorEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"NO_COLOR", "CLICOLOR", "COLORTERM", "TERM_PROGRAM", "TERM"} {
		if v, ok := os.LookupEnv(k); ok {
			if err := os.Unsetenv(k); err != nil {
				t.Fatalf("unset %s: %v", k, err)
			}
			restore := func() { _ = os.Setenv(k, v) }
			t.Cleanup(restore)
		}
	}
}

func TestDetectColorProfile(t *testing.T) {
	clearColorEnv(t)
	cases := []struct {
		name string
		env  map[string]string
		want ColorProfile
	}{
		{"NO_COLOR present empty", map[string]string{"NO_COLOR": ""}, ProfileNone},
		{"NO_COLOR present value", map[string]string{"NO_COLOR": "1"}, ProfileNone},
		{"NO_COLOR beats truecolor", map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, ProfileNone},
		{"CLICOLOR zero", map[string]string{"CLICOLOR": "0"}, ProfileNone},
		{"CLICOLOR zero beats 256", map[string]string{"CLICOLOR": "0", "TERM": "xterm-256color"}, ProfileNone},
		{"CLICOLOR one falls through", map[string]string{"CLICOLOR": "1", "TERM": "xterm-256color"}, ProfileANSI256},
		{"COLORTERM truecolor", map[string]string{"COLORTERM": "truecolor"}, ProfileTrueColor},
		{"COLORTERM 24bit", map[string]string{"COLORTERM": "24bit"}, ProfileTrueColor},
		{"COLORTERM beats TERM 256", map[string]string{"COLORTERM": "truecolor", "TERM": "xterm-256color"}, ProfileTrueColor},
		{"TERM_PROGRAM ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, ProfileTrueColor},
		{"TERM_PROGRAM kitty", map[string]string{"TERM_PROGRAM": "kitty"}, ProfileTrueColor},
		{"TERM_PROGRAM wezterm", map[string]string{"TERM_PROGRAM": "wezterm"}, ProfileTrueColor},
		{"TERM_PROGRAM WezTerm", map[string]string{"TERM_PROGRAM": "WezTerm"}, ProfileTrueColor},
		{"TERM_PROGRAM beats TERM 256", map[string]string{"TERM_PROGRAM": "kitty", "TERM": "xterm-256color"}, ProfileTrueColor},
		{"TERM 256color", map[string]string{"TERM": "xterm-256color"}, ProfileANSI256},
		{"TERM screen 256color", map[string]string{"TERM": "screen-256color"}, ProfileANSI256},
		{"TERM empty", map[string]string{"TERM": ""}, ProfileANSI16},
		{"TERM dumb", map[string]string{"TERM": "dumb"}, ProfileANSI16},
		{"TERM plain xterm", map[string]string{"TERM": "xterm"}, ProfileANSI16},
		{"TERM vt100", map[string]string{"TERM": "vt100"}, ProfileANSI16},
		{"nothing set", map[string]string{}, ProfileANSI16},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if got := DetectColorProfile(); got != tc.want {
				t.Errorf("DetectColorProfile() with env %v = %d, want %d", tc.env, got, tc.want)
			}
		})
	}
}

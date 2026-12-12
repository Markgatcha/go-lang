package golang

import (
	"os"
	"strconv"
	"strings"
)

// ColorProfile describes the color capability of a terminal. The zero
// value, ProfileNone, means no color output.
type ColorProfile int

const (
	ProfileNone ColorProfile = iota
	ProfileANSI16
	ProfileANSI256
	ProfileTrueColor
)

// Palette is the shared hex color palette used across renderers.
var Palette = map[string]string{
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

// ChartPaletteHex returns the chart series colors in series order:
// accent, success, warning, purple, cyan, danger.
func ChartPaletteHex() []string {
	return []string{
		Palette["accent"],
		Palette["success"],
		Palette["warning"],
		Palette["purple"],
		Palette["cyan"],
		Palette["danger"],
	}
}

// DetectColorProfile reports the terminal color capability from the
// environment. NO_COLOR present (even empty) or CLICOLOR=0 disables
// color; COLORTERM truecolor/24bit and the ghostty, kitty and wezterm
// terminal programs imply truecolor; a TERM containing 256color implies
// ANSI 256 colors; everything else (including empty or "dumb" TERM)
// falls back to ANSI 16 colors.
func DetectColorProfile() ColorProfile {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return ProfileNone
	}
	if os.Getenv("CLICOLOR") == "0" {
		return ProfileNone
	}
	switch strings.ToLower(os.Getenv("COLORTERM")) {
	case "truecolor", "24bit":
		return ProfileTrueColor
	}
	switch strings.ToLower(os.Getenv("TERM_PROGRAM")) {
	case "ghostty", "kitty", "wezterm":
		return ProfileTrueColor
	}
	if strings.Contains(strings.ToLower(os.Getenv("TERM")), "256color") {
		return ProfileANSI256
	}
	return ProfileANSI16
}

// ParseHexColor parses "#rgb" or "#rrggbb" (the leading # is optional)
// into red, green and blue components. It reports false for malformed
// input.
func ParseHexColor(hex string) (uint8, uint8, uint8, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	switch len(s) {
	case 3:
		r, ok1 := hexNibble(s[0])
		g, ok2 := hexNibble(s[1])
		b, ok3 := hexNibble(s[2])
		if !ok1 || !ok2 || !ok3 {
			return 0, 0, 0, false
		}
		return r * 17, g * 17, b * 17, true
	case 6:
		hi0, ok1 := hexNibble(s[0])
		lo0, ok2 := hexNibble(s[1])
		hi1, ok3 := hexNibble(s[2])
		lo1, ok4 := hexNibble(s[3])
		hi2, ok5 := hexNibble(s[4])
		lo2, ok6 := hexNibble(s[5])
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			return 0, 0, 0, false
		}
		return hi0*16 + lo0, hi1*16 + lo1, hi2*16 + lo2, true
	default:
		return 0, 0, 0, false
	}
}

func hexNibble(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// FG returns the SGR parameters selecting hex as the foreground color
// at this profile, or "" when the profile is ProfileNone (or unknown)
// or hex is not a valid color.
func (p ColorProfile) FG(hex string) string {
	return p.sgr(hex, false)
}

// BG returns the SGR parameters selecting hex as the background color
// at this profile, or "" when the profile is ProfileNone (or unknown)
// or hex is not a valid color.
func (p ColorProfile) BG(hex string) string {
	return p.sgr(hex, true)
}

// Colorize wraps s in the foreground color hex at this profile,
// terminated by an SGR reset. It returns s unchanged when FG would
// return "".
func (p ColorProfile) Colorize(s, hex string) string {
	code := p.FG(hex)
	if code == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p ColorProfile) sgr(hex string, bg bool) string {
	r, g, b, ok := ParseHexColor(hex)
	if !ok {
		return ""
	}
	switch p {
	case ProfileTrueColor:
		prefix := "38"
		if bg {
			prefix = "48"
		}
		return prefix + ";2;" + strconv.Itoa(int(r)) + ";" + strconv.Itoa(int(g)) + ";" + strconv.Itoa(int(b))
	case ProfileANSI256:
		prefix := "38"
		if bg {
			prefix = "48"
		}
		return prefix + ";5;" + strconv.Itoa(nearestANSI256(r, g, b))
	case ProfileANSI16:
		idx := nearestANSI16(r, g, b)
		if bg {
			if idx < 8 {
				return strconv.Itoa(40 + idx)
			}
			return strconv.Itoa(100 + idx - 8)
		}
		if idx < 8 {
			return strconv.Itoa(30 + idx)
		}
		return strconv.Itoa(90 + idx - 8)
	default:
		return ""
	}
}

func rgbDist2(r1, g1, b1, r2, g2, b2 uint8) int {
	dr := int(r1) - int(r2)
	dg := int(g1) - int(g2)
	db := int(b1) - int(b2)
	return dr*dr + dg*dg + db*db
}

// xtermCubeLevels are the channel values of the 6x6x6 xterm color cube
// (palette indexes 16-231).
var xtermCubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

// nearestANSI256 returns the nearest xterm 256-palette index (16-255,
// the color cube plus the grayscale ramp) to the given RGB color by
// euclidean distance in RGB space.
func nearestANSI256(r, g, b uint8) int {
	bestIdx := 16
	bestDist := rgbDist2(r, g, b, 0, 0, 0)
	for ri, rv := range xtermCubeLevels {
		for gi, gv := range xtermCubeLevels {
			for bi, bv := range xtermCubeLevels {
				if d := rgbDist2(r, g, b, rv, gv, bv); d < bestDist {
					bestDist = d
					bestIdx = 16 + 36*ri + 6*gi + bi
				}
			}
		}
	}
	for i := 0; i < 24; i++ {
		v := uint8(8 + 10*i)
		if d := rgbDist2(r, g, b, v, v, v); d < bestDist {
			bestDist = d
			bestIdx = 232 + i
		}
	}
	return bestIdx
}

// ansi16Table is the xterm 16-color palette in index order.
var ansi16Table = [16][3]uint8{
	{0x00, 0x00, 0x00},
	{0xCD, 0x00, 0x00},
	{0x00, 0xCD, 0x00},
	{0xCD, 0xCD, 0x00},
	{0x00, 0x00, 0xEE},
	{0xCD, 0x00, 0xCD},
	{0x00, 0xCD, 0xCD},
	{0xE5, 0xE5, 0xE5},
	{0x7F, 0x7F, 0x7F},
	{0xFF, 0x00, 0x00},
	{0x00, 0xFF, 0x00},
	{0xFF, 0xFF, 0x00},
	{0x5C, 0x5C, 0xFF},
	{0xFF, 0x00, 0xFF},
	{0x00, 0xFF, 0xFF},
	{0xFF, 0xFF, 0xFF},
}

// nearestANSI16 returns the index (0-15) of the nearest color in
// ansi16Table to the given RGB color by euclidean distance.
func nearestANSI16(r, g, b uint8) int {
	bestIdx := 0
	bestDist := rgbDist2(r, g, b, ansi16Table[0][0], ansi16Table[0][1], ansi16Table[0][2])
	for i, c := range ansi16Table {
		if d := rgbDist2(r, g, b, c[0], c[1], c[2]); d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return bestIdx
}

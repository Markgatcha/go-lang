package golang

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// JavaScript value semantics. OpenUI Lang evaluates expressions with the
// rules of ECMA-262 (language.md, section 3.1): ToNumber for arithmetic,
// ToBoolean for truthiness, IsLooselyEqual for ==, and Number::toString for
// turning numbers into text. A client in another language must reproduce
// them, so they live here, apart from the evaluator that uses them.

// toNumber converts a value the way ToNumber does. NaN never appears: a
// string that is not a number, and every composite value, are 0.
func toNumber(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		if n, ok := jsParseNumber(t); ok {
			return n
		}
	case bool:
		if t {
			return 1
		}
	}
	return 0
}

// truthy is ToBoolean: false, 0, NaN, "" and null are falsy; every array,
// object and component is truthy, empty or not.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case marker:
		return false
	case bool:
		return t
	case float64:
		return t != 0 && !math.IsNaN(t)
	case string:
		return t != ""
	}
	return true
}

// jsString is String(v ?? ""): the text form of a value. Arrays join their
// elements with commas, null elements as nothing.
func jsString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case marker:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		return jsNumber(t)
	case []any:
		var b strings.Builder
		for i, item := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if item != nil {
				b.WriteString(jsString(item))
			}
		}
		return b.String()
	}
	return "[object Object]"
}

// jsTypeOf names a value's type the way JavaScript's typeof does, with
// "array" told apart from "object".
func jsTypeOf(v any) string {
	switch plain(v).(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	}
	return "object"
}

// jsNumber formats a number as Number::toString does: the shortest digits
// that round-trip, plain notation up to 21 integer digits and down to six
// decimal places, and an exponent outside that ("1e+21", "1e-7").
func jsNumber(n float64) string {
	switch {
	case math.IsNaN(n):
		return "NaN"
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case n == 0:
		return "0"
	case n < 0:
		return "-" + jsNumber(-n)
	}
	// Go's shortest %e form gives the same digits JavaScript picks.
	text := strconv.FormatFloat(n, 'e', -1, 64)
	mantissa, exponent, _ := strings.Cut(text, "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	digits = strings.TrimRight(digits, "0")
	if digits == "" {
		digits = "0"
	}
	exp, _ := strconv.Atoi(exponent)
	point := exp + 1 // decimal point position relative to the digits
	size := len(digits)
	switch {
	case size <= point && point <= 21:
		return digits + strings.Repeat("0", point-size)
	case 0 < point && point <= 21:
		return digits[:point] + "." + digits[point:]
	case -6 < point && point <= 0:
		return "0." + strings.Repeat("0", -point) + digits
	}
	out := digits[:1]
	if size > 1 {
		out += "." + digits[1:]
	}
	if point -= 1; point >= 0 {
		return out + "e+" + strconv.Itoa(point)
	}
	return out + "e" + strconv.Itoa(point)
}

// jsParseNumber is ToNumber for strings: surrounding whitespace is ignored,
// an empty string is 0, and hex, octal and binary literals are read without
// a sign. Underscores, "inf" and "nan" are not numbers.
func jsParseNumber(s string) (float64, bool) {
	s = strings.TrimFunc(s, isJSSpace)
	if s == "" {
		return 0, true
	}
	if s[0] != '+' && s[0] != '-' && len(s) > 2 && s[0] == '0' {
		var base int
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base > 0 {
			digits := s[2:]
			if digits == "" {
				return 0, false
			}
			if n, err := strconv.ParseUint(digits, base, 64); err == nil {
				return float64(n), true
			}
			// Longer than 64 bits: keep the magnitude JavaScript would see.
			z, ok := new(big.Int).SetString(digits, base)
			if !ok {
				return 0, false
			}
			f, _ := new(big.Float).SetInt(z).Float64()
			return f, true
		}
	}
	body := s
	if s[0] == '+' || s[0] == '-' {
		body = s[1:]
	}
	if body == "Infinity" {
		if s[0] == '-' {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	}
	if !decimalLiteral(body) {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// A literal too large for a float64 is Infinity in JavaScript.
		if numErr, ok := err.(*strconv.NumError); ok && numErr.Err == strconv.ErrRange {
			if s[0] == '-' {
				return math.Inf(-1), true
			}
			return math.Inf(1), true
		}
		return 0, false
	}
	return n, true
}

// decimalLiteral reports whether s is digits with an optional fraction and
// exponent, needing at least one digit in the integer or fraction part.
func decimalLiteral(s string) bool {
	i := 0
	digits := func() bool {
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i > start
	}
	integer := digits()
	if i < len(s) && s[i] == '.' {
		i++
		if !digits() && !integer {
			return false
		}
	} else if !integer {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if !digits() {
			return false
		}
	}
	return i == len(s)
}

// isJSSpace reports the characters ECMAScript counts as white space: its
// own set, not Unicode's.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029,
		0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// looseEqual is IsLooselyEqual: 5 == "5", "" == 0 and null == undefined are
// true; null equals nothing else, and two objects are equal only when they
// are the same object.
func looseEqual(a, b any) bool {
	a, b = plain(a), plain(b)
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		if _, ok := b.(bool); ok {
			return a == b
		}
		return looseEqual(boolNumber(x), b)
	case float64:
		switch y := b.(type) {
		case float64:
			return x == y
		case string:
			n, ok := jsParseNumber(y)
			return ok && x == n
		case bool:
			return x == boolNumber(y)
		case nil:
			return false
		default:
			return looseEqual(x, toNumber(primitiveOf(b)))
		}
	case string:
		switch y := b.(type) {
		case string:
			return x == y
		case float64:
			n, ok := jsParseNumber(x)
			return ok && n == y
		case bool:
			return looseEqual(a, boolNumber(y))
		case nil:
			return false
		default:
			return looseEqual(x, primitiveOf(b))
		}
	}
	// a is an object: objects never equal each other by content.
	switch b.(type) {
	case nil, bool, float64, string:
		return looseEqual(primitiveOf(a), b)
	}
	return sameObject(a, b)
}

func boolNumber(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// primitiveOf is ToPrimitive with no hint: an array becomes its text, and
// any other object the string "[object Object]".
func primitiveOf(v any) any {
	if _, ok := v.([]any); ok {
		return jsString(v)
	}
	return "[object Object]"
}

// sameObject reports whether two composite values are the same object.
func sameObject(a, b any) bool {
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		return ok && len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
	case *Object:
		y, ok := b.(*Object)
		return ok && x == y
	case *Element:
		y, ok := b.(*Element)
		return ok && x == y
	case *Plan:
		y, ok := b.(*Plan)
		return ok && x == y
	}
	return false
}

// sameValue is strict equality (===) for two values of any kind.
func sameValue(a, b any) bool {
	a, b = plain(a), plain(b)
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	}
	return sameObject(a, b)
}

// jsLength is the length of a string in UTF-16 code units, as JavaScript
// counts it.
func jsLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// Collation. @Sort compares text with the runtime's locale collation
// (language.md, section 3.4): case-insensitive on the first level, so "a"
// sorts before "B". The standard collation needs ICU; this is the root
// collation for Latin text (letters first by base letter, then accents,
// then case, with lowercase first) and code point order for other scripts.

// collate compares two strings the way localeCompare does for Latin text.
func collate(a, b string) int {
	ap, as, at := collationKeys(a)
	bp, bs, bt := collationKeys(b)
	if c := compareWeights(ap, bp); c != 0 {
		return c
	}
	if c := compareWeights(as, bs); c != 0 {
		return c
	}
	return compareWeights(at, bt)
}

func compareWeights(a, b []uint32) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}

// collationKeys returns the primary (class and letter), secondary (accent)
// and tertiary (case) weights of a string.
func collationKeys(s string) ([]uint32, []uint32, []uint32) {
	var primary, secondary, tertiary []uint32
	for _, r := range s {
		base, accent, upper, kind := collationBase(r)
		if kind == collationMark {
			// A combining mark accents the letter before it.
			if len(secondary) > 0 && secondary[len(secondary)-1] == 0 {
				secondary[len(secondary)-1] = 1
			}
			continue
		}
		primary = append(primary, kind<<24|base)
		secondary = append(secondary, accent)
		tertiary = append(tertiary, upper)
	}
	return primary, secondary, tertiary
}

// Collation classes, most significant first: space and punctuation, digits,
// Latin letters, then every other script by code point.
const (
	collationMark   uint32 = 0
	collationOther  uint32 = 1
	collationDigit  uint32 = 2
	collationLatin  uint32 = 3
	collationScript uint32 = 4
)

// latinBases gives the base letter of each precomposed pair in Latin
// Extended-A (U+0100 to U+017F), which the code point alone does not tell.
const latinBases = "AAACCCCDDEEEEEGGGGHHIIIIIIJJKLLLLNNNNNOOOORRRRSSSSTTTUUUUUUWYYZZZ"

// collationBase reduces one rune to its base letter, accent and case.
func collationBase(r rune) (base, accent, upper, kind uint32) {
	if unicode.Is(unicode.Mn, r) {
		return 0, 1, 0, collationMark
	}
	lower := unicode.ToLower(r)
	if lower != r {
		upper = 1
	}
	switch {
	case r >= '0' && r <= '9':
		return uint32(r - '0'), 0, 0, collationDigit
	case r >= 'a' && r <= 'z':
		return uint32(r - 'a'), 0, 0, collationLatin
	case r >= 'A' && r <= 'Z':
		return uint32(r - 'A'), 0, 1, collationLatin
	case r < 0x80:
		// Space, punctuation and symbols.
		return uint32(r), 0, 0, collationOther
	case lower >= 'a' && lower <= 'z':
		// A letter of another script that folds to ASCII, such as the
		// Kelvin sign: an accented form of that letter.
		return uint32(lower - 'a'), 1, upper, collationLatin
	case r == 0xdf: // sharp s
		return 's' - 'a', 1, 0, collationLatin
	case r == 0xff: // y with diaeresis
		return 'y' - 'a', 1, 0, collationLatin
	case r >= 0xc0 && r <= 0xfe:
		if r == 0xd7 || r == 0xf7 { // multiplication and division signs
			return uint32(r), 0, 0, collationOther
		}
		// Latin-1 letters come in upper/lower pairs 32 apart.
		pair := r
		if pair >= 0xe0 {
			pair -= 32
		}
		base := uint32("AAAAEEIIDOOOOUUUY"[(pair-0xc0)/2]) - 'A'
		switch pair {
		case 0xd0, 0xde: // eth and thorn sort after z
			base = 26
		}
		return base, 1, upper, collationLatin
	case r >= 0x100 && r <= 0x17f:
		offset := r - 0x100
		if offset == 0x31 { // dotless i stands alone
			return 'i' - 'a', 0, 0, collationLatin
		}
		index := offset / 2
		if offset >= 0x32 {
			index = 25 + (offset-0x32)/2
		}
		if int(index) >= len(latinBases) {
			return uint32(lower), 1, upper, collationScript
		}
		if offset%2 != 0 {
			upper = 0
		} else {
			upper = 1
		}
		return uint32(latinBases[index] - 'A'), 1, upper, collationLatin
	case unicode.IsLetter(r):
		return uint32(lower), 0, upper, collationScript
	}
	return uint32(r), 0, 0, collationOther
}

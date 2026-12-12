package golang_test

import (
	"os"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// Tests for the branches of value.go and coerce.go that the rest of the
// suite did not reach (measured with go tool cover -func): nil and zero
// Object receivers, Element accessors over odd prop shapes, JavaScript
// number parsing and formatting corners, string conversion and truthiness,
// loose equality through ToPrimitive and object identity, UTF-16 string
// length, locale collation classes, type names in mismatch errors, and
// strict equality (===) behind enum validation. Everything goes through
// the public API: rendering expressions, or the exported Object/Element
// surface directly.

func w04Expr(t *testing.T, expr string) string {
	t.Helper()
	return strings.TrimSpace(renderClean(t, "root = TextContent("+expr+")\n"))
}

func w04ExprPrefix(t *testing.T, prefix, expr string) string {
	t.Helper()
	return strings.TrimSpace(renderClean(t, prefix+"root = TextContent("+expr+")\n"))
}

func w04Check(t *testing.T, cases map[string]string) {
	t.Helper()
	for expr, want := range cases {
		if got := w04Expr(t, expr); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
}

func TestCoverageGapsObjectNilZeroAndOrder(t *testing.T) {
	var nilObj *golang.Object
	if v, ok := nilObj.Get("k"); ok || v != nil {
		t.Errorf("nil Object Get = %v, %v, want nil, false", v, ok)
	}
	if nilObj.Len() != 0 {
		t.Errorf("nil Object Len = %d, want 0", nilObj.Len())
	}
	if nilObj.Keys() != nil {
		t.Errorf("nil Object Keys = %v, want nil", nilObj.Keys())
	}
	nilObj.Delete("k") // must not panic
	steps := 0
	nilObj.All()(func(string, any) bool { steps++; return true })
	if steps != 0 {
		t.Errorf("nil Object All yielded %d entries, want 0", steps)
	}

	zero := &golang.Object{} // vals is nil until the first Set
	if _, ok := zero.Get("k"); ok {
		t.Error("zero Object Get hit a missing key")
	}
	zero.Delete("k") // nil-map delete path, must not panic
	zero.Set("a", 1.0)
	zero.Set("b", 2.0)
	zero.Set("a", 3.0) // overwriting keeps the original position
	if keys := zero.Keys(); len(keys) != 2 || keys[0] != "a" || keys[1] != "b" {
		t.Errorf("Keys after overwrite = %v, want [a b]", keys)
	}
	if v, _ := zero.Get("a"); v != 3.0 {
		t.Errorf("Get(a) = %v, want 3", v)
	}
	zero.Delete("missing") // absent key: order untouched
	zero.Delete("a")
	if keys := zero.Keys(); len(keys) != 1 || keys[0] != "b" {
		t.Errorf("Keys after Delete(a) = %v, want [b]", keys)
	}
	zero.Set("c", nil) // present with a null value is not absent
	if v, ok := zero.Get("c"); !ok || v != nil {
		t.Errorf("Get(c) = %v, %v, want nil, true", v, ok)
	}
	if zero.Len() != 2 {
		t.Errorf("Len with a null-valued key = %d, want 2", zero.Len())
	}

	o := golang.NewObject()
	o.Set("x", 1.0)
	o.Set("y", 2.0)
	o.Set("z", 3.0)
	var keys []string
	for k := range o.All() {
		keys = append(keys, k)
	}
	if strings.Join(keys, ",") != "x,y,z" {
		t.Errorf("All order = %v, want [x y z]", keys)
	}
	n := 0
	o.All()(func(string, any) bool { n++; return false }) // early stop
	if n != 1 {
		t.Errorf("All early stop visited %d entries, want 1", n)
	}
}

func TestCoverageGapsElementAccessors(t *testing.T) {
	var nilEl *golang.Element
	if nilEl.Get("x") != nil || nilEl.String("x") != "" || nilEl.Bool("x") || nilEl.Elements("x") != nil {
		t.Error("nil Element accessors must return zero values")
	}
	bare := &golang.Element{Type: "TextContent"} // Props is nil
	if bare.Get("text") != nil || bare.String("text") != "" || bare.Bool("text") || bare.Elements("text") != nil {
		t.Error("Props-less Element accessors must return zero values")
	}

	props := golang.NewObject()
	props.Set("s", "hi")
	props.Set("n", 42.0)
	props.Set("b", true)
	props.Set("f", false)
	props.Set("arr", []any{"a", 1.0, true})
	props.Set("obj", golang.NewObject())
	props.Set("emptyArr", []any{})
	props.Set("emptyStr", "")
	props.Set("zero", 0.0)
	props.Set("nul", nil)
	el := &golang.Element{Type: "Widget", Props: props}

	strCases := map[string]string{
		"s": "hi", "n": "42", "b": "true", "f": "false",
		"arr": "a,1,true", "obj": "[object Object]",
		"missing": "", "nul": "",
	}
	for name, want := range strCases {
		if got := el.String(name); got != want {
			t.Errorf("String(%q) = %q, want %q", name, got, want)
		}
	}
	boolCases := map[string]bool{
		"s": true, "n": true, "b": true, "f": false,
		"emptyArr": true, "obj": true, // empty composites are truthy
		"emptyStr": false, "zero": false, "nul": false, "missing": false,
	}
	for name, want := range boolCases {
		if got := el.Bool(name); got != want {
			t.Errorf("Bool(%q) = %v, want %v", name, got, want)
		}
	}
	if v := el.Get("nul"); v != nil {
		t.Errorf("Get(nul) = %v, want nil", v)
	}

	child1 := &golang.Element{Type: "TextContent"}
	child2 := &golang.Element{Type: "TextContent"}
	props.Set("one", child1)
	props.Set("kids", []any{child1, nil, "nope", 7.0, child2})
	if one := el.Elements("one"); len(one) != 1 || one[0] != child1 {
		t.Errorf("Elements(one) = %v, want [child1]", one)
	}
	if kids := el.Elements("kids"); len(kids) != 2 || kids[0] != child1 || kids[1] != child2 {
		t.Errorf("Elements(kids) = %v, want [child1 child2] (nulls and scalars skipped)", kids)
	}
	if el.Elements("s") != nil || el.Elements("missing") != nil {
		t.Error("Elements of a scalar or absent prop must be nil")
	}
}

func TestCoverageGapsNumberStringParsing(t *testing.T) {
	w04Check(t, map[string]string{
		`"0x10" * 1`:  "16",
		`"0X1f" * 1`:  "31",
		`"0o17" * 1`:  "15",
		`"0O10" * 1`:  "8",
		`"0b101" * 1`: "5",
		`"0B11" * 1`:  "3",
		// Seventeen hex digits overflow uint64: the big.Int path keeps
		// the magnitude JavaScript would see.
		`"0xFFFFFFFFFFFFFFFFF" == 295147905179352830000`: "true",
		`"0xZZ" * 1`:             "0", // big.Int rejects it too
		`"0o18" * 1`:             "0", // 8 is not an octal digit
		`"0x" * 1`:               "0",
		`"-0x10" * 1`:            "0", // a sign disqualifies the radix forms
		`"+0x10" * 1`:            "0",
		`" 42 " * 1`:             "42",
		`"" * 1`:                 "0",
		`"   " * 1`:              "0",
		`"+42" * 1`:              "42",
		`".5" * 1`:               "0.5",
		`"5." * 1`:               "5",
		`"." * 1`:                "0", // neither part has a digit
		`"1e" * 1`:               "0",
		`"1e+" * 1`:              "0",
		`"+.5e2" * 1`:            "50",
		`"Infinity" * 1`:         "Infinity",
		`"-Infinity" * 1`:        "-Infinity",
		`"infinity" * 1`:         "0",         // case-sensitive, unlike strconv
		`"1e999" * 1`:            "Infinity",  // range error becomes Infinity
		`"-1e999" * 1`:           "-Infinity", // ... with its sign
		`"1_000" * 1`:            "0",         // underscores are not JS number syntax
		`"12a" * 1`:              "0",
		`true * 5`:               "5",
		`false * 5`:              "0",
		`null * 5`:               "0",
		`[3] * 2`:                "0", // composites coerce to 0, not via ToPrimitive
		`-"3"`:                   "-3",
		`-true`:                  "-1",
		"\"\u00a042\u00a0\" * 1": "42", // NBSP is ECMAScript whitespace
		"\"\u200342\u2003\" * 1": "42", // em space, U+2000..U+200A range
		"\"\ufeff42\" * 1":       "42", // byte order mark
		"\"\u300042\u3000\" * 1": "42", // ideographic space
	})
}

func TestCoverageGapsNumberFormatting(t *testing.T) {
	w04Check(t, map[string]string{
		"0":                     "0",
		"-0":                    "0",
		"1e20":                  "100000000000000000000",
		"1e21":                  "1e+21",
		"1.5e21":                "1.5e+21",
		"123456789012345680000": "123456789012345680000",
		"0.000001":              "0.000001", // six decimal places stay plain
		"0.0000001":             "1e-7",     // seven switch to exponent
		"1.23e-7":               "1.23e-7",
		"-1.5e-7":               "-1.5e-7",
		"123.456":               "123.456",
		"100":                   "100",
		"0.5":                   "0.5",
		"9007199254740993":      "9007199254740992", // rounds to 2^53
		"5e-324":                "5e-324",           // smallest subnormal
		"1 / 0":                 "0",                // this language: x/0 is 0
		"0 / 0":                 "0",
		"5 % 0":                 "0",
		"2.5 * 4":               "10",
	})
}

func TestCoverageGapsStringConversionAndTruthiness(t *testing.T) {
	w04Check(t, map[string]string{
		`"" + [1, null, 2]`:   "1,,2", // null elements join as nothing
		`"" + []`:             "",
		`"" + [[1, 2], [3]]`:  "1,2,3",
		`"" + {a: 1}`:         "[object Object]",
		`"" + true`:           "true",
		`"" + false`:          "false",
		`"x" + null`:          "x",
		`null + "x"`:          "x",
		`[] ? "T" : "F"`:      "T", // every composite is truthy
		`[0] ? "T" : "F"`:     "T",
		`{} ? "T" : "F"`:      "T",
		`"0" ? "T" : "F"`:     "T",
		`"false" ? "T" : "F"`: "T",
		`" " ? "T" : "F"`:     "T",
		`0 ? "T" : "F"`:       "F",
		`"" ? "T" : "F"`:      "F",
		`null ? "T" : "F"`:    "F",
		`![]`:                 "false",
		`!""`:                 "true",
		`!null`:               "true",
	})
}

func TestCoverageGapsLooseEquality(t *testing.T) {
	w04Check(t, map[string]string{
		`null == null`:                "true",
		`null == 0`:                   "false",
		`0 == null`:                   "false",
		`null == false`:               "false",
		`null == ""`:                  "false",
		`"" == false`:                 "true",
		`"0" == false`:                "true",
		`"2" == true`:                 "false",
		`"1" == true`:                 "true",
		`1 == true`:                   "true",
		`0 == false`:                  "true",
		`"0x10" == 16`:                "true",
		`"abc" == 0`:                  "false",
		`"" == 0`:                     "true",
		`[1, 2] == "1,2"`:             "true", // array ToPrimitive is its text
		`{a: 1} == "[object Object]"`: "true",
		`"[object Object]" == {a: 1}`: "true",
		`1 == [1]`:                    "true", // number vs object: ToNumber of the text
		`[1] == 1`:                    "true",
		`true == [1]`:                 "true",
		`[] == 0`:                     "true",
		`[] == ""`:                    "true",
		`[1, 2] == {a: 1}`:            "false", // different composites
		`1 != "1"`:                    "false",
		`"a" != 1`:                    "true",
	})

	// Identity: a composite equals itself, never a lookalike.
	prefix := "a = [1, 2]\nb = [1, 2]\no = {k: 1}\np = {k: 1}\n"
	for expr, want := range map[string]string{
		`a == a`:      "true",
		`a == b`:      "false",
		`o == o`:      "true",
		`o == p`:      "false",
		`o == {k: 1}`: "false",
	} {
		if got := w04ExprPrefix(t, prefix, expr); got != want {
			t.Errorf("%s (with %q) = %q, want %q", expr, prefix, got, want)
		}
	}
	// Action plans are composites too: same plan, equal; two plans, not.
	planPrefix := "pa = @ToAssistant(\"x\")\npb = @ToAssistant(\"x\")\n"
	for expr, want := range map[string]string{
		`pa == pa`: "true",
		`pa == pb`: "false",
	} {
		if got := w04ExprPrefix(t, planPrefix, expr); got != want {
			t.Errorf("%s (plans) = %q, want %q", expr, got, want)
		}
	}
	// Elements are composites too: the same element is equal, a lookalike
	// with the same type and props is not.
	elPrefix := "e1 = TextContent(\"x\")\ne2 = TextContent(\"x\")\n"
	for expr, want := range map[string]string{
		`e1 == e1`: "true",
		`e1 == e2`: "false",
	} {
		if got := w04ExprPrefix(t, elPrefix, expr); got != want {
			t.Errorf("%s (elements) = %q, want %q", expr, got, want)
		}
	}
}

func TestCoverageGapsStringLength(t *testing.T) {
	w04Check(t, map[string]string{
		`"hello".length`:          "5",
		`"".length`:               "0",
		`[1, 2, 3].length`:        "3",
		"\"\U0001F600\".length":   "2", // astral rune: a surrogate pair
		"\"a\U0001F600b\".length": "4",
		"\"e\u0301\".length":      "2", // letter + combining mark
	})
}

func TestCoverageGapsCollationSort(t *testing.T) {
	// @Sort on bare strings collates with the root Latin collation:
	// primary base letter, then accent, then case (lowercase first).
	w04Check(t, map[string]string{
		`"" + @Sort(["B", "a"], "", "asc")`:                 "a,B", // case-insensitive first level
		`"" + @Sort(["a", "A"], "", "asc")`:                 "a,A", // tertiary: lowercase first
		`"" + @Sort(["A", "a"], "", "asc")`:                 "a,A",
		"\"\" + @Sort([\"\u00e9\", \"e\"], \"\", \"asc\")":  "e,\u00e9",  // accentless first
		"\"\" + @Sort([\"e\u0301\", \"e\"], \"\", \"asc\")": "e,e\u0301", // combining mark accents the letter
		`"" + @Sort(["a", "1"], "", "asc")`:                 "1,a",       // digits before letters
		`"" + @Sort(["1", "!"], "", "asc")`:                 "!,1",       // punctuation before digits
		`"" + @Sort(["ab", "a"], "", "asc")`:                "a,ab",      // prefix is shorter
		`"" + @Sort(["10", "2"], "", "asc")`:                "2,10",      // numeric strings sort numerically
		`"" + @Sort(["10", "a"], "", "asc")`:                "10,a",      // mixed: collation, digit class first
		"\"\" + @Sort([\"t\", \"\u00df\"], \"\", \"asc\")":  "\u00df,t",  // sharp s has base s
		"\"\" + @Sort([\"z\", \"\u00ff\"], \"\", \"asc\")":  "\u00ff,z",  // y-diaeresis has base y
		"\"\" + @Sort([\"a\", \"\u00d7\"], \"\", \"asc\")":  "\u00d7,a",  // multiplication sign: punctuation class
		"\"\" + @Sort([\"a\", \"\u00f7\"], \"\", \"asc\")":  "\u00f7,a",  // division sign likewise
		"\"\" + @Sort([\"\u00d0\", \"z\"], \"\", \"asc\")":  "z,\u00d0",  // eth sorts after z
		"\"\" + @Sort([\"\u00c9\", \"B\"], \"\", \"asc\")":  "B,\u00c9",  // Latin-1 pairs collate by base letter (U+00C9 as E, after B)
		"\"\" + @Sort([\"B\", \"\u0100\"], \"\", \"asc\")":  "\u0100,B",  // Latin Extended-A base A
		"\"\" + @Sort([\"i\", \"\u0131\"], \"\", \"asc\")":  "i,\u0131",  // dotless i: equal keys, stable order
		"\"\" + @Sort([\"\u0131\", \"i\"], \"\", \"asc\")":  "\u0131,i",
		"\"\" + @Sort([\"l\", \"\u212a\"], \"\", \"asc\")":  "\u212a,l", // Kelvin sign folds to k
		"\"\" + @Sort([\"\u03b1\", \"z\"], \"\", \"asc\")":  "z,\u03b1", // other scripts after Latin
		"\"\" + @Sort([\"a\", \"\u2605\"], \"\", \"asc\")":  "\u2605,a", // symbols: punctuation class
		"\"\" + @Sort([\"z\", \"\u017f\"], \"\", \"asc\")":  "z,\u017f", // long s has base z in the table
		`"" + @Sort(["a", "b"], "", "desc")`:                "b,a",
	})
}

func w04ConformanceLib(t *testing.T) *golang.Library {
	t.Helper()
	data, err := os.ReadFile("testdata/conformance/1.0/library.json")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := golang.LoadLibrary(data)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// The typed (JSON-schema) conformance library names the actual type in its
// mismatch messages; the programmatic terminal library leaves these props
// untyped. Each case pins one word jsTypeOf can produce.
func TestCoverageGapsTypeNamesInErrors(t *testing.T) {
	lib := w04ConformanceLib(t)
	cases := map[string]string{
		"root = Stack([Text(5)])\n":                     "number",
		"root = Stack([Text(true)])\n":                  "boolean",
		"root = Stack([Text([1, 2])])\n":                "array",
		"root = Stack([Text({a: 1})])\n":                "object",
		"root = Stack(\"nope\")\n":                      "string",
		"root = Stack([Metric(\"users\", \"many\")])\n": "string",
	}
	for src, want := range cases {
		res := golang.Parse(src, lib)
		found := false
		for _, e := range res.Errors {
			if e.Code == "type-mismatch" && strings.Contains(e.Message, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no type-mismatch naming %q in %+v", src, want, res.Errors)
		}
	}
}

// w04FixtureLib loads the conformance library with one enum replaced, so
// strict equality (sameValue) can be exercised with numeric, boolean, null
// and composite members that the string-only fixture does not have.
func w04FixtureLib(t *testing.T, oldEnum, newEnum string) *golang.Library {
	t.Helper()
	data, err := os.ReadFile("testdata/conformance/1.0/library.json")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, oldEnum) {
		t.Fatalf("fixture no longer contains enum %s", oldEnum)
	}
	text = strings.Replace(text, oldEnum, newEnum, 1)
	lib, err := golang.LoadLibrary([]byte(text))
	if err != nil {
		t.Fatalf("LoadLibrary with %s: %v", newEnum, err)
	}
	return lib
}

func w04HasTypeMismatch(lib *golang.Library, src string) bool {
	for _, e := range golang.Parse(src, lib).Errors {
		if e.Code == "type-mismatch" {
			return true
		}
	}
	return false
}

func TestCoverageGapsEnumSameValue(t *testing.T) {
	numLib := w04FixtureLib(t, `["row", "column"]`, `[1, 2]`)
	if w04HasTypeMismatch(numLib, "root = Stack([], 2)\n") {
		t.Error("Stack direction 2 rejected by numeric enum [1 2]")
	}
	if !w04HasTypeMismatch(numLib, "root = Stack([], 3)\n") {
		t.Error("Stack direction 3 accepted by numeric enum [1 2]")
	}

	boolLib := w04FixtureLib(t, `["body", "heading"]`, `[true, false]`)
	if w04HasTypeMismatch(boolLib, "root = Stack([Text(\"x\", true)])\n") {
		t.Error("Text variant true rejected by boolean enum")
	}
	if !w04HasTypeMismatch(boolLib, "root = Stack([Text(\"x\", \"yes\")])\n") {
		t.Error("Text variant \"yes\" accepted by boolean enum")
	}

	nullLib := w04FixtureLib(t, `["gray", "green", "red"]`, `[null, "gray"]`)
	if w04HasTypeMismatch(nullLib, "root = Stack([Tag(\"x\", \"gray\")])\n") {
		t.Error("Tag color \"gray\" rejected when a null member comes first")
	}
	if !w04HasTypeMismatch(nullLib, "root = Stack([Tag(\"x\", \"blue\")])\n") {
		t.Error("Tag color \"blue\" accepted by enum [null \"gray\"]")
	}

	compLib := w04FixtureLib(t, `["primary", "secondary"]`, `[[1, 2], {"a": 1}]`)
	if !w04HasTypeMismatch(compLib, "root = Stack([Button(\"b\", null, \"primary\")])\n") {
		t.Error("Button variant \"primary\" accepted by composite-member enum")
	}
}

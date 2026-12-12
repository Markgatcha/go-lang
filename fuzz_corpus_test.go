package golang_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// fuzzCorpusSeed is one tricky input for TestFuzzCorpusSeeds. The only
// assertion is that nothing panics: the input may be invalid, incomplete,
// cyclic, or enormous, and every public surface must report errors
// instead of crashing.
type fuzzCorpusSeed struct {
	name string
	src  string
	// chunked feeds in 4 KiB chunks instead of byte-by-byte. Every Feed
	// re-evaluates the program received so far, so literal byte-at-a-time
	// feeding of a very large generated program (the ten-k-line
	// program and the huge-identifier seeds below) would make this test
	// quadratic in wall-clock time for no extra panic coverage.
	chunked bool
	// click and typeName name a Button/plan statement and an input
	// statement for Session probing, when the seed is interactive.
	click    string
	typeName string
}

// TestFuzzCorpusSeeds runs each seed through Parse, byte-by-byte Feed
// (chunked for the very large generated programs), Render,
// RenderHTML, Result.JSON, MergeStatements (and a re-parse of the merged
// text), and a Session with click/type probes. A panic in any seed fails
// that seed's subtest and names the seed.
func TestFuzzCorpusSeeds(t *testing.T) {
	// Right-nested ternary built by a loop: false ? "x" : false ? "x" : ...
	rightNestedTernary := func() string {
		var b strings.Builder
		b.WriteString("root = TextContent(")
		for i := 0; i < 100; i++ {
			b.WriteString("false ? \"x\" : ")
		}
		b.WriteString("\"end\")\n")
		return b.String()
	}()

	// Exactly 10,000 lines: 9,999 leaf statements plus a root Stack that
	// references every one of them.
	tenKProgram := func() string {
		var b strings.Builder
		for i := 0; i < 9999; i++ {
			n := strconv.Itoa(i)
			b.WriteString("s" + n + " = TextContent(\"line " + n + "\")\n")
		}
		b.WriteString("root = Stack([")
		for i := 0; i < 9999; i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("s" + strconv.Itoa(i))
		}
		b.WriteString("])\n")
		return b.String()
	}()

	seeds := []fuzzCorpusSeed{
		// Empty, whitespace, garbage, and missing root.
		{name: "empty", src: ""},
		{name: "whitespace-only", src: " \t\r\n\v\f \n"},
		{name: "garbage-tokens", src: "!!! ??? ;;; @@@ $$$\n"},
		{name: "no-root-value-statements", src: "x = 1\ny = \"two\"\nz = [1, 2, 3]\n"},
		{name: "root-null-then-duplicates", src: "root = null\nroot = TextContent(\"second\")\nroot = TextContent(\"third\")\n"},
		{name: "comments-only-then-program", src: "// leading comment\n# hash comment\nroot = TextContent(\"x\") // trailing\n// final comment no newline"},

		// Deeply nested arrays, objects, calls, and mixes (depth 200/1000).
		{name: "nested-array-200", src: "root = " + strings.Repeat("[", 200) + strings.Repeat("]", 200) + "\n"},
		{name: "nested-array-1000", src: "root = " + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + "\n"},
		{name: "nested-object-200", src: "$deep = " + strings.Repeat("{a: ", 200) + "1" + strings.Repeat("}", 200) + "\nroot = TextContent($deep)\n"},
		{name: "nested-object-1000", src: "$deep = " + strings.Repeat("{a: ", 1000) + "1" + strings.Repeat("}", 1000) + "\nroot = TextContent($deep)\n"},
		{name: "nested-component-calls-200", src: "root = " + strings.Repeat("Stack([", 200) + strings.Repeat("])", 200) + "\n"},
		{name: "nested-component-calls-1000", src: "root = " + strings.Repeat("Stack([", 1000) + strings.Repeat("])", 1000) + "\n"},
		{name: "mixed-deep-nest-300", src: "root = TextContent(" + strings.Repeat("[{a:", 300) + "1" + strings.Repeat("}]", 300) + ")\n"},

		// String escapes: valid, unicode, surrogate, broken, trailing.
		{name: "escapes-standard", src: `root = TextContent("a\"b\\c\nd\te\rf\bg\fh\/i\'j\0k")` + "\n"},
		{name: "escapes-unicode-valid", src: `root = TextContent("\u0041\u2603\u00e9\u20ac")` + "\n"},
		{name: "escapes-unicode-surrogates", src: `root = TextContent("\uD83D\uDE00\uD83D\uDC4D\uD83D\u0041\uDE00")` + "\n"},
		{name: "escapes-unicode-bad", src: `root = TextContent("\uZZZZ\u12\u\uD83D\xGG\q\777")` + "\n"},
		{name: "escapes-trailing-backslash-eof", src: `root = TextContent("abc\`},
		{name: "escapes-quote-runs", src: `root = TextContent("\"\"\"\\")` + "\n"},
		{name: "long-escape-run", src: "root = TextContent(\"" + strings.Repeat("\\u2603", 800) + strings.Repeat("\\n", 400) + "\")\n"},
		{name: "long-plain-string", src: "root = TextContent(\"" + strings.Repeat("x", 5000) + "\")\n"},
		{name: "string-real-newline-inside", src: "root = TextContent(\"line1\nline2\")\n"},
		{name: "string-controls-inside", src: "root = TextContent(\"a\rb\tc\x01d\x1fe\x7ff\")\n"},

		// Huge and malformed numbers.
		{name: "huge-exponents", src: "$a = 1e999\n$b = -1e999\n$c = 1e-999\n$d = 5e-324\n$e = 1e308\nroot = Stack([TextContent($a), TextContent($b), TextContent($c), TextContent($d), TextContent($e)])\n"},
		{name: "nan-and-division-by-zero", src: "$x = 1e999 - 1e999\n$y = 0 / 0\n$z = 1 / 0\n$w = 1 % 0\nroot = Stack([TextContent($x), TextContent($y), TextContent($z), TextContent($w)])\n"},
		{name: "hex-and-radix-forms", src: "$a = 0x10\n$b = 0x\n$c = 0xFF\n$d = 0xG\n$e = 0b101\n$f = 0b102\n$g = 0o17\n$h = 0o89\nroot = Stack([TextContent($a), TextContent($c), TextContent($e), TextContent($g)])\n"},
		{name: "giant-integer-literal", src: "$big = " + strings.Repeat("9", 5000) + "\nroot = TextContent($big + 1)\n"},
		{name: "number-forms", src: "$a = .5\n$b = 5.\n$c = 007\n$d = 1e\n$e = 1e+\n$f = 1E5\n$g = +5\n$h = -5\n$i = 1_000\n$j = 0.5e-2\nroot = Stack([TextContent($a), TextContent($f), TextContent($g), TextContent($h), TextContent($j)])\n"},
		{name: "overflow-arithmetic", src: "$a = 1e308 * 1e308\n$b = -1e308 * 1e308\n$c = 9007199254740993\n$d = 2e308\nroot = Stack([TextContent($a), TextContent($b), TextContent($c), TextContent($d)])\n"},

		// Ternary chains and broken ternaries.
		{name: "ternary-chain-200", src: "root = " + strings.Repeat("true ? ", 200) + "1" + strings.Repeat(" : 2", 200) + "\n"},
		{name: "ternary-right-nested-100", src: rightNestedTernary},
		{name: "ternary-missing-parts", src: "a = true ? 1\nb = ? 2 : 3\nc = 1 ? : 2\nd = : 3\ne = 1 ?\nroot = TextContent(a)\n"},
		{name: "ternary-with-deep-members", src: "data = Query(\"x\", {}, {a: {b: {c: \"deep\"}}})\nroot = TextContent(data.a.b.c == \"deep\" ? data.a.b.c : data.a.z.z.z == \"x\" ? \"x\" : \"fallback\")\n"},

		// @Each / @Filter / @Sort / @Count edge cases.
		{name: "each-basic", src: "data = Query(\"x\", {}, {rows: [{name: \"a\"}, {name: \"b\"}]})\nroot = Stack([TextContent(@Count(@Each(data.rows, \"r\", r.name)))])\n"},
		{name: "each-nested", src: "data = Query(\"x\", {}, {rows: [{kids: [{name: \"a\"}, {name: \"b\"}]}, {kids: [{name: \"c\"}]}]})\nroot = TextContent(@Count(@Each(data.rows, \"r\", @Each(r.kids, \"k\", k.name))))\n"},
		{name: "each-on-nonarray-values", src: "a = @Each(5, \"r\", r)\nb = @Each(null, \"r\", r)\nc = @Each(\"str\", \"r\", r)\nd = @Each({}, \"r\", r)\nroot = Stack([TextContent(@Count(a)), TextContent(@Count(b)), TextContent(@Count(c))])\n"},
		{name: "builtins-missing-args", src: "data = Query(\"x\", {}, {rows: [1]})\na = @Each()\nb = @Each(data.rows)\nc = @Each(data.rows, \"r\")\nd = @Filter()\ne = @Count()\nf = @Sort()\ng = @Sort(data.rows)\nroot = TextContent(\"ok\")\n"},
		{name: "each-shadowing-and-self-name", src: "data = Query(\"x\", {}, {rows: [{name: \"a\"}, {name: \"b\"}]})\nroot = TextContent(@Count(@Each(data.rows, \"data\", data.name)))\nselfEach = @Each(data.rows, \"r\", @Each(r.rows, \"r\", r))\n"},
		{name: "filter-all-operators", src: "data = Query(\"x\", {}, {rows: [{n: \"apple\", v: 1}, {n: \"banana\", v: 5}, {n: \"cherry\", v: 9}, {n: \"date\", v: null}, {}]})\nroot = Stack([TextContent(@Count(@Filter(data.rows, \"v\", \"==\", 5))), TextContent(@Count(@Filter(data.rows, \"v\", \"!=\", 5))), TextContent(@Count(@Filter(data.rows, \"v\", \">\", 2))), TextContent(@Count(@Filter(data.rows, \"v\", \"<\", 9))), TextContent(@Count(@Filter(data.rows, \"v\", \">=\", 5))), TextContent(@Count(@Filter(data.rows, \"v\", \"<=\", 5))), TextContent(@Count(@Filter(data.rows, \"n\", \"contains\", \"a\"))), TextContent(@Count(@Filter(data.rows, \"n\", \"~~\", \"a\"))), TextContent(@Count(@Filter(data.rows, \"n\", \"\", \"a\")))])\n"},
		{name: "filter-nonarray-and-missing-fields", src: "$a = @Filter(null, \"f\", \"==\", 1)\n$b = @Filter(5, \"f\", \"==\", 1)\n$c = @Filter(\"s\", \"f\", \"contains\", \"x\")\ndata = Query(\"x\", {}, {rows: [{v: 1}]})\nroot = Stack([TextContent(@Count(@Filter(data.rows, \"missing.deep\", \"==\", 1))), TextContent(@Count(@Filter(data.rows, \"v\", \"contains\", null)))])\n"},
		{name: "sort-and-count-edges", src: "data = Query(\"x\", {}, {rows: [{v: 2}, {v: 1}, {}]})\na = @Sort(data.rows, \"v\", \"desc\")\nb = @Sort(null, \"v\", \"desc\")\nc = @Sort(data.rows, \"missing\", \"bogus\")\nd = @Sort(data.rows, \"v\")\nroot = Stack([TextContent(@Count(a)), TextContent(@Count(b)), TextContent(@Count(@Sort(c, \"v\", \"asc\")))])\n"},
		{name: "each-and-filter-on-empty", src: "data = Query(\"x\", {}, {rows: []})\nroot = Stack([TextContent(@Count(@Each(data.rows, \"r\", r))), TextContent(@Count(@Filter(data.rows, \"n\", \"==\", \"a\")))])\n"},

		// Unicode text and invalid UTF-8. The escapes below are Go string
		// escapes, so at runtime the seeds really contain accented Latin,
		// CJK, emoji (including ZWJ, flag, and skin-tone sequences),
		// combining marks, and RTL/bidi-control text, while this file
		// stays plain ASCII. Byte-by-byte Feed also splits multi-byte
		// runes across chunks.
		{name: "unicode-accented-and-symbols", src: "root = TextContent(\"h\u00e9llo w\u00f6rld \u2603 \u2192 \u20ac\")\n"},
		{name: "unicode-cjk", src: "root = TextContent(\"\u4f60\u597d\u4e16\u754c \u3053\u3093\u306b\u3061\u306f\u3001\u4e16\u754c \ud55c\uad6d\uc5b4\")\n"},
		{name: "unicode-emoji-zwj-flag-skin-tone", src: "root = TextContent(\"\U0001F600 \U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466 \U0001F1FA\U0001F1F8 \U0001F44B\U0001F3FD \u2764\ufe0f\u200d\U0001F525\")\n"},
		{name: "unicode-combining-and-rtl-bidi", src: "root = TextContent(\"e\u0301 a\u0308 \u05e9\u05dc\u05d5\u05dd \u0645\u0631\u062d\u0628\u0627 \u202eabc\u202c xyz\u200f\")\n"},
		{name: "invalid-utf8-bytes", src: string([]byte{0xff, 0xfe, 0x61, 0x80, 0xc3, 0x28}) + "root = TextContent(\"a" + string([]byte{0xe2, 0x82, 0xff}) + "b\")\n"},
		{name: "unicode-identifiers", src: "\u00e9t\u00e9 = TextContent(\"caf\u00e9\")\n\U0001F600 = 1\nroot = TextContent(\"\u00e9t\u00e9\")\n"},

		// NUL bytes and other control characters, in and between tokens.
		{name: "nul-in-string", src: "root = TextContent(\"a\x00b\x00c\")\n"},
		{name: "nul-between-tokens", src: "root\x00=\x00Stack([\x00a\x00])\na\x00=\x00TextContent(\"x\")\n\x00"},
		{name: "control-bytes-everywhere", src: "\x01\x02root\x0b=\x0cTextContent(\"\x1f\x7f\x08\")\n"},

		// Unterminated everything and dangling syntax.
		{name: "unterminated-string-eof", src: "root = TextContent(\"abc"},
		{name: "unterminated-array-object-call", src: "a = Stack([b, c\nb = {x: 1, y: {z: 2}\nc = TextContent(\"hi\"\nroot = a\n"},
		{name: "unterminated-query-each-ternary", src: "data = Query(\"x\", {}, {rows: [\nfiltered = @Filter(data.rows, \"n\", \"==\", \"a\"\nroot = TextContent(true ? @Each(data.rows, \"r\", r.name)\n"},
		{name: "only-brackets", src: "(((( [[[[ {{{{\nroot = ((([\n"},
		{name: "dangling-operators", src: "$a = 1 +\n$b = 2 *\n$c = -\nroot = TextContent($a +)\n"},
		{name: "dangling-member-and-index", src: "data = Query(\"x\", {}, {rows: [{name: \"a\"}]})\n$a = data.\n$b = data.rows[\n$c = data..rows\n$d = data.rows[0]\n$e = data.rows[-1]\nroot = TextContent($d)\n"},
		{name: "trailing-commas-and-empty-slots", src: "root = Stack([TextContent(\"x\"),, TextContent(\"y\"),])\ntbl = Table([Col(\"N\", [1,, 2,])])\n"},
		{name: "equals-and-semicolons-garbage", src: "= = =\n;;;\n$empty =\nroot = TextContent(\"x\");;;\n"},
		{name: "unterminated-fence-and-comment-eof", src: "```\nroot = TextContent(\"open fence\") // tail no newline"},

		// Self-referencing and mutually referencing statements, including
		// component cycles that must not make rendering recurse forever.
		{name: "self-reference-value", src: "a = a\nroot = TextContent(a)\n"},
		{name: "mutual-reference-values", src: "a = b\nb = a\nroot = TextContent(a)\n"},
		{name: "self-reference-root", src: "root = root\n"},
		{name: "self-reference-component", src: "root = Stack([root])\n"},
		{name: "mutual-component-cycle", src: "a = Stack([b])\nb = Stack([a])\nroot = a\n"},
		{name: "state-cycles", src: "$x = $x\n$y = $z\n$z = $y\nroot = Stack([TextContent($x), TextContent($y)])\n"},
		{name: "self-member-chain", src: "a = a.b.c.d\nroot = TextContent(a)\n"},

		// Query self-cycles, mutual cycles, and malformed Query/Mutation.
		{name: "query-self-cycle", src: "q = Query(\"t\", {x: @Count(q.rows)}, {rows: [1]})\nroot = TextContent(@Count(q.rows))\n"},
		{name: "query-two-cycle", src: "a = Query(\"ta\", {x: @Count(b.rows)}, {rows: [1]})\nb = Query(\"tb\", {y: @Count(a.rows)}, {rows: [2]})\nroot = TextContent(\"ok\")\n"},
		{name: "query-three-cycle", src: "a = Query(\"ta\", {x: @Count(b.rows)}, {rows: [1]})\nb = Query(\"tb\", {y: @Count(c.rows)}, {rows: [2]})\nc = Query(\"tc\", {z: @Count(a.rows)}, {rows: [3]})\nroot = TextContent(\"ok\")\n"},
		{name: "query-and-mutation-bad-args", src: "a = Query()\nb = Query(\"t\")\nc = Query(5, [], null)\nd = Mutation()\ne = Mutation(\"m\")\nroot = Stack([TextContent(@Count(a.rows)), TextContent(@Count(c.rows))])\n"},

		// Large generated programs.
		{name: "ten-k-line-program", src: tenKProgram, chunked: true},
		{name: "long-plus-chain-1000", src: "root = TextContent(" + strings.Repeat("\"a\" + ", 1000) + "\"b\")\n"},
		{name: "deep-member-chain-500", src: "data = Query(\"x\", {}, {a: {}})\nroot = TextContent(data" + strings.Repeat(".a", 500) + ")\n"},
		{name: "many-duplicate-statements", src: strings.Repeat("s = TextContent(\"x\")\n", 500) + "root = s\n"},

		// Line endings, tabs, BOM, and unicode spaces.
		{name: "crlf-everywhere", src: "root = Stack([\r\n  a,\r\n  b,\r\n])\r\na = TextContent(\"x\")\r\nb = TextContent(\"y\")\r\n"},
		{name: "cr-only-and-mixed-endings", src: "root = Stack([a, b])\ra = TextContent(\"x\")\nb = TextContent(\"y\")\r\n"},
		{name: "tabs-everywhere", src: "\troot\t=\tStack([\n\t\ta,\n\t\tb\n\t])\n\ta\t=\tTextContent(\"x\ty\")\n\tb\t=\tTextContent(\"z\")\n"},
		{name: "bom-and-unicode-spaces", src: "\ufeffroot = TextContent(\"x\")\n\u00a0\u2003\n$y = 1\n\u2003$z\u2003=\u20032\n"},

		// Operator/member garbage, unknown names, fences, and markers.
		{name: "operators-galore", src: "$a = 1 + 2 * 3 - 4 / 2 % 3\n$b = \"a\" + 1\n$c = 1 + \"a\"\n$d = !true\n$e = 1 < 2 && 3 >= 3 || false\n$f = null + 1\n$g = -\"neg\"\nroot = Stack([TextContent($a), TextContent($b), TextContent($c), TextContent($d), TextContent($e), TextContent($f)])\n"},
		{name: "member-and-index-garbage", src: "data = Query(\"x\", {}, {rows: [{name: \"a\"}], obj: {k: \"v\"}})\n$a = data.rows.missing\n$b = data.missing.deeper.evenmore\n$c = null.x\n$d = 5.b\n$e = data.obj.k\nroot = Stack([TextContent($a), TextContent($b), TextContent($e)])\n"},
		{name: "unknown-components-and-functions", src: "root = BogusThing(1, {a: [1, 2]})\nother = TextContent(@Bogus(1, 2))\nthird = Nope()\n"},
		{name: "fenced-with-prose", src: "Prose before the program.\n```lang\nroot = TextContent(\"fenced\")\n```\nTrailing prose.\n"},
		{name: "message-markers-as-input", src: "]]>openui:content\nroot = TextContent(\"marked\")\n]]>openui:end\n"},

		// Interactive seeds: Session click/type with real targets, on top
		// of the generic missing-target probes every seed gets.
		{name: "session-input-and-button", src: "$q = \"\"\n$n = 1\nroot = Stack([search, bump, TextContent($q), TextContent($n)])\nsearch = Input(\"search\", \"Search\", \"text\", null, $q)\nbump = Button(\"Bump\", Action([@Set($n, 5)]))\n", click: "bump", typeName: "search"},
		{name: "session-to-assistant-button", src: "$q = \"\"\nroot = Stack([field, submit])\nfield = Input(\"q\", \"Query\", \"text\", null, $q)\nsubmit = Button(\"Go\", @ToAssistant(\"done\"))\n", click: "submit", typeName: "field"},
		{name: "session-missing-tool-plan", src: "root = Stack([c])\nt = Mutation(\"missing_tool\", {})\nc = Button(\"C\", Action([@Run(t), @ToAssistant(\"x\")]))\n", click: "c", typeName: "c"},

		// Unterminated block-comment-shaped text, line comments, and
		// strings at EOF. (The .lang lexer has // and # line comments;
		// /* ... shapes are division/multiply tokens to it, and must
		// still not panic when never closed.)
		{name: "unterminated-block-comment-open-eof", src: "root = TextContent(\"x\")\n/* never closed\nstill open at eof"},
		{name: "unterminated-block-comment-inside-expression", src: "root = TextContent(1 /* 2\n"},
		{name: "block-comment-star-slash-mismatches", src: "root = TextContent(\"a\")\n/**/\n/*/\n/**\nroot2 = TextContent(\"b\")\n"},
		{name: "unterminated-line-comment-after-incomplete-call", src: "$a = Stack([TextContent(\"x\") // no closing bracket, no newline"},
		{name: "unterminated-hash-comment-after-incomplete-call", src: "root = Stack([TextContent(\"x\") # no closing bracket, no newline"},
		{name: "unterminated-single-quoted-string-eof", src: "root = TextContent('abc"},
		{name: "unterminated-string-dangling-unicode-escape", src: "root = TextContent(\"abc\\u12"},
		{name: "unterminated-string-multiline-eof", src: "root = TextContent(\"line1\nline2\nline3"},
		{name: "unterminated-strings-in-array-eof", src: "root = Stack([TextContent(\"one\"), TextContent(\"two"},

		// Deeply nested expressions in shapes the seeds above do not
		// use: parentheses, unary operators, repeated indexing,
		// directives, and nested component calls as arguments.
		{name: "nested-parens-400", src: "root = TextContent(" + strings.Repeat("(", 400) + "\"x\"" + strings.Repeat(")", 400) + ")\n"},
		{name: "nested-not-operators-300", src: "$a = " + strings.Repeat("!", 300) + "true\nroot = TextContent($a)\n"},
		{name: "nested-parens-plus-chain-200", src: "root = TextContent(" + strings.Repeat("(", 200) + "1" + strings.Repeat(" + 1)", 200) + ")\n"},
		{name: "nested-each-directives-60", src: "data = Query(\"x\", {}, {rows: [{kids: [{name: \"a\"}]}]})\nroot = TextContent(@Count(" + strings.Repeat("@Each(data.rows, \"r\", ", 60) + "r.name" + strings.Repeat(")", 60) + "))\n"},
		{name: "nested-index-chains-200", src: "root = TextContent(" + strings.Repeat("[", 200) + "\"x\"" + strings.Repeat("]", 200) + strings.Repeat("[0]", 200) + ")\n"},
		{name: "nested-ternary-parens-150", src: "root = TextContent(" + strings.Repeat("(true ? ", 150) + "\"x\"" + strings.Repeat(" : \"y\")", 150) + ")\n"},
		{name: "nested-textcontent-calls-50", src: "root = " + strings.Repeat("TextContent(", 50) + "\"x\"" + strings.Repeat(")", 50) + "\n"},

		// Malformed Query/Mutation tool calls beyond bad arg counts:
		// non-string tools, non-object args/defaults, extra arguments,
		// inline calls, and calls without parentheses or wrong case.
		{name: "query-tool-nonstring-values", src: "a = Query(5, {}, {rows: [1]})\nb = Query(null, {}, {rows: [2]})\nc = Query(true, {}, {rows: [3]})\nd = Query([\"t\"], {}, {rows: [4]})\ne = Query({name: \"t\"}, {}, {rows: [5]})\nroot = Stack([TextContent(@Count(a.rows)), TextContent(@Count(d.rows))])\n"},
		{name: "query-tool-empty-and-control-names", src: "a = Query(\"\", {}, {rows: [1]})\nb = Query(\" \\t\", {}, {rows: [2]})\nc = Query(\"a\x00b\x01c\", {}, {rows: [3]})\nroot = Stack([TextContent(@Count(a.rows)), TextContent(@Count(b.rows)), TextContent(@Count(c.rows))])\n"},
		{name: "query-extra-arguments", src: "a = Query(\"t\", {}, {rows: [1]}, \"extra\", 42, {more: 1}, [1, 2])\nb = Mutation(\"m\", {}, {x: 1}, \"extra\", 42)\nroot = Stack([TextContent(@Count(a.rows)), TextContent(b.status)])\n"},
		{name: "query-defaults-nonobject-shapes", src: "a = Query(\"t\", {}, [1, 2])\nb = Query(\"t\", {}, \"defaults\")\nc = Query(\"t\", {}, 42)\nd = Query(\"t\", {}, null)\ne = Query(\"t\", {}, true)\nroot = Stack([TextContent(a), TextContent(b), TextContent(c), TextContent(d), TextContent(e)])\n"},
		{name: "query-args-nonobject-shapes", src: "a = Query(\"t\", [1, 2], {rows: [1]})\nb = Query(\"t\", \"args\", {rows: [2]})\nc = Query(\"t\", 42, {rows: [3]})\nd = Query(\"t\", null, {rows: [4]})\nroot = Stack([TextContent(@Count(a.rows)), TextContent(@Count(d.rows))])\n"},
		{name: "query-and-mutation-inline-in-expression", src: "root = Stack([TextContent(@Count(Query(\"t\", {}, {rows: [1, 2, 3]}).rows)), TextContent(Query(\"t\", {}, \"inline\")), TextContent(Mutation(\"m\", {}).status)])\n"},
		{name: "query-tool-from-expression", src: "$tool = \"t\"\na = Query($tool, {}, {rows: [1]})\nb = Query(\"t\" + \"x\", {}, {rows: [2]})\nc = Query(true ? \"t\" : \"u\", {}, {rows: [3]})\nd = Query(@Count(a.rows), {}, {rows: [4]})\nroot = Stack([TextContent(@Count(a.rows)), TextContent(@Count(c.rows))])\n"},
		{name: "query-no-parens-lowercase-and-uppercase", src: "a = Query\nb = query(\"t\", {}, {rows: [1]})\nc = QUERY(\"t\", {}, {rows: [2]})\nd = Queryx(\"t\", {}, {rows: [3]})\nroot = TextContent(\"ok\")\n"},
		{name: "mutation-wrong-value-shapes", src: "a = Mutation(5, [], null, {rows: [1]})\nb = Mutation()\nc = Mutation(\"\", {}, {})\nd = Mutation(null)\nroot = Stack([TextContent(a.status), TextContent(b.data), TextContent(c.error)])\n"},

		// Control and binary-ish bytes inside strings, around
		// programs, and between tokens. Byte lists avoid a quote or
		// backslash where the point is one intact string literal;
		// other seeds let those bytes land wherever they fall.
		{name: "binary-bytes-in-string", src: "root = TextContent(\"" + string([]byte{0x00, 0x01, 0x02, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x1b, 0x1f, 0x7f, 0x80, 0x9f, 0xa0, 0xc0, 0xc3, 0x28, 0xe2, 0x82, 0xff}) + "\")\n"},
		{name: "binary-prefix-and-suffix-around-program", src: string([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46}) + "root = TextContent(\"x\")\n" + string([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0xde, 0xad})},
		{name: "control-bytes-between-every-token", src: "root\x1f=\x1eStack\x1d([\x1cTextContent\x1b(\x1a\"x\"\x19)\x18])\n"},
		{name: "ansi-escape-sequences-in-string", src: "root = TextContent(\"\x1b[31mred\x1b[0m \x1b]8;;https://example.com\x07link\x1b]8;;\x07\")\n"},
		{name: "c1-controls-and-line-separators-in-string", src: "root = TextContent(\"\u0080\u0085\u009f\u2028\u2029\")\n"},
		{name: "binary-bytes-in-variable-and-tool-name", src: "$a" + string([]byte{0xff, 0x80}) + "b = 1\nq = Query(\"t" + string([]byte{0x80, 0xff}) + "\", {}, {rows: [1]})\nroot = Stack([TextContent($a), TextContent(@Count(q.rows))])\n"},
		{name: "nul-and-control-bytes-at-eof", src: "root = TextContent(\"x\")" + string([]byte{0x00, 0x01, 0x02, 0x1f, 0xff})},

		// Huge identifiers (chunked feeding: byte-by-byte would be
		// quadratic in wall-clock time for no extra panic coverage).
		{name: "huge-identifier-5000", src: strings.Repeat("a", 5000) + " = TextContent(\"x\")\nroot = " + strings.Repeat("a", 5000) + "\n", chunked: true},
		{name: "huge-state-variable-3000", src: "$" + strings.Repeat("s", 3000) + " = \"x\"\nroot = TextContent($" + strings.Repeat("s", 3000) + ")\n", chunked: true},
		{name: "huge-component-name-4000", src: "root = " + strings.Repeat("Z", 4000) + "(\"x\")\n", chunked: true},
		{name: "huge-query-tool-name-3000", src: "d = Query(\"" + strings.Repeat("t", 3000) + "\", {}, {rows: [1]})\nroot = TextContent(@Count(d.rows))\n", chunked: true},
		{name: "huge-identifier-underscore-digits", src: strings.Repeat("var_1_", 1500) + " = 1\nroot = TextContent(" + strings.Repeat("var_1_", 1500) + ")\n", chunked: true},

		// Incomplete @directives at EOF, with and without
		// parentheses, plus lone @/$ markers and a fence cut off
		// in the middle of its info string.
		{name: "incomplete-at-directives-eof", src: "a = @\nb = @E\nc = @Each(\nd = @Each(data.rows,\ne = @Filter(data.rows, \"n\",\nf = @Count\ng = @Sort(\nroot = TextContent(\"ok\")\n@"},
		{name: "incomplete-set-action-eof", src: "$n = 1\nroot = Stack([b])\nb = Button(\"B\", Action([@Set($n,"},
		{name: "incomplete-run-action-eof", src: "t = Mutation(\"m\", {})\nroot = Stack([b])\nb = Button(\"B\", Action([@Run("},
		{name: "incomplete-to-assistant-action-eof", src: "$q = \"\"\nroot = Stack([b])\nb = Button(\"B\", Action([@ToAssistant("},
		{name: "lone-dollar-and-at-signs-eof", src: "root = TextContent(\"x\")\n$\n@\n$@\n@$"},
		{name: "incomplete-filter-directive-in-root-eof", src: "data = Query(\"x\", {}, {rows: [{n: \"a\"}]})\nroot = TextContent(@Count(@Filter(data.rows, \"n\", \"==\", \"a\""},
		{name: "directives-without-parens", src: "a = @Each\nb = @Count(\nc = @Set\nd = @Run\nroot = TextContent(\"ok\")\n"},
		{name: "incomplete-fence-info-string-eof", src: "```lang"},
	}

	documentedCases := len(seeds)
	t.Logf("documentedCases: %d", documentedCases)
	for _, seed := range seeds {
		t.Run(seed.name, func(t *testing.T) {
			runFuzzCorpusSeed(t, seed)
		})
	}
}

// runFuzzCorpusSeed drives one seed through every public surface. The
// deferred recover converts a panic into a failure that names the seed
// and shows a preview of its exact input.
func runFuzzCorpusSeed(t *testing.T, seed fuzzCorpusSeed) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("seed %q panicked: %v\nseed input (%d bytes): %q", seed.name, r, len(seed.src), fuzzCorpusPreview(seed.src))
		}
	}()

	lib := golang.TerminalLibrary()

	// Parse the complete program, then render/serialize the result.
	exerciseFuzzCorpusResult(golang.Parse(seed.src, lib))

	// Stream it through a Parser: byte-by-byte, except the chunked
	// ten-k-line seed (see the chunked field). Finish exercises the
	// final-text path after the last chunk.
	p := golang.NewParser(lib)
	var streamed *golang.Result
	if seed.chunked {
		const chunk = 4096
		for i := 0; i < len(seed.src); i += chunk {
			end := i + chunk
			if end > len(seed.src) {
				end = len(seed.src)
			}
			streamed = p.Feed(seed.src[i:end])
		}
	} else {
		for i := 0; i < len(seed.src); i++ {
			streamed = p.Feed(seed.src[i : i+1])
		}
	}
	_ = streamed
	exerciseFuzzCorpusResult(p.Finish())

	// Merge the seed with itself (exercises statement parsing and the
	// node writer, including deeply nested expressions), then parse and
	// exercise whatever came out.
	merged := golang.MergeStatements(seed.src, seed.src)
	exerciseFuzzCorpusResult(golang.Parse(merged, lib))

	// Session: generic probes against missing targets on every seed,
	// plus the seed's own click/type targets where applicable.
	sess := golang.NewSession(lib, seed.src, nil)
	exerciseFuzzCorpusResult(sess.Result())
	_ = sess.Click("__fuzz_missing__")
	_ = sess.Type("__fuzz_missing__", "x")
	if seed.click != "" {
		_ = sess.Click(seed.click)
	}
	if seed.typeName != "" {
		_ = sess.Type(seed.typeName, "typed by fuzz corpus")
		_ = sess.Type(seed.typeName, float64(42))
	}
	exerciseFuzzCorpusResult(sess.Result())
}

// exerciseFuzzCorpusResult renders and serializes one Result through the
// terminal renderer, the HTML renderer, and Result.JSON. Any of them
// panicking is a corpus failure; the values themselves are not asserted.
func exerciseFuzzCorpusResult(res *golang.Result) {
	if res == nil {
		return
	}
	_ = golang.NewRenderer(72, false).Render(res)
	_ = golang.RenderHTML(res)
	_, _ = res.JSON()
}

// fuzzCorpusPreview bounds a seed for panic reports: at most the first
// 2000 bytes, quoted so NULs and other control bytes stay visible.
func fuzzCorpusPreview(src string) string {
	const maxPreview = 2000
	if len(src) <= maxPreview {
		return src
	}
	return fmt.Sprintf("%s...(%d more bytes)", src[:maxPreview], len(src)-maxPreview)
}

package golang

import (
	"strings"
	"testing"
	"time"
)

func TestPathologicalInputs(t *testing.T) {
	cases := map[string]string{
		"deepNest2000":    "root = " + strings.Repeat("[", 2000) + strings.Repeat("]", 2000) + "\n",
		"longPlusChain":   "root = TextContent(" + strings.Repeat("\"a\"+", 20000) + "\"b\")\n",
		"longString100k":  "root = TextContent(\"" + strings.Repeat("x", 100000) + "\")\n",
		"manyStatements":  strings.Repeat("s = TextContent(\"x\")\n", 5000) + "root = s\n",
		"nestedCalls500":  "root = " + strings.Repeat("Stack([", 500) + strings.Repeat("])", 500) + "\n",
		"nestedTernary":   "root = " + strings.Repeat("true ? ", 1000) + "1" + strings.Repeat(" : 2", 1000) + "\n",
		"nestedEach":      "data = Query(\"x\", {}, {rows: [{kids: [{name: \"a\"}, {name: \"b\"}]}, {kids: [{name: \"c\"}]}]})\nroot = TextContent(@Count(@Each(data.rows, \"r\", @Each(r.kids, \"k\", k.name))))\n",
		"deepMemberChain": "data = Query(\"x\", {}, {a: {}})\nroot = TextContent(data" + strings.Repeat(".a", 1000) + ")\n",
	}
	for name, src := range cases {
		start := time.Now()
		p := NewParser()
		p.Feed(src)
		p.Finish()
		_ = p.Root()
		out := NewRenderer(72, false).RenderParser(p)
		_ = MergeStatements(src, src)
		t.Logf("%s: %v (input %d bytes, out %d bytes)", name, time.Since(start), len(src), len(out))
	}
}

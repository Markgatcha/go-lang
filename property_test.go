package golang_test

// Tear-style model/property tests (methodology adapted from
// anomalyco/tear: seeded generators drive the real engine through
// action sequences, failures shrink to a minimal program, and the
// seed is the replay token). Oracles: streamed-final equals batch,
// rendering never exceeds its width, results are deterministic, and
// merge-with-self is a render fixed point. Any panic in any surface
// (parse, stream, render, HTML, JSON, merge, Session) is a failure.

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	golang "github.com/Markgatcha/go-lang"
)

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func visWidth(s string) int {
	return len([]rune(ansiRe.ReplaceAllString(s, "")))
}

type progGen struct{ r *rand.Rand }

func (g *progGen) pick[T any](xs []T) T { return xs[g.r.Intn(len(xs))] }

var genStrings = []string{"", "hi", "a@b.co", "x y", "42", "hello world", "true"}

func (g *progGen) literal() string {
	switch g.r.Intn(5) {
	case 0, 1:
		return fmt.Sprint(g.r.Intn(20) - 5)
	case 2:
		return fmt.Sprintf("%q", g.pick(genStrings))
	case 3:
		return g.pick([]string{"true", "false"})
	default:
		n := g.r.Intn(4)
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprint(g.r.Intn(10))
		}
		if g.r.Intn(3) == 0 {
			return "[" + strings.Join(parts, ", ") + "]"
		}
		return fmt.Sprint(g.r.Intn(100))
	}
}

func (g *progGen) expr(vars []string, depth int) string {
	if depth <= 0 || g.r.Intn(3) == 0 {
		if len(vars) > 0 && g.r.Intn(2) == 0 {
			return "$" + g.pick(vars)
		}
		return g.literal()
	}
	switch g.r.Intn(7) {
	case 0:
		return g.expr(vars, depth-1) + " " + g.pick([]string{"+", "-", "*", "==", "<", "&&"}) + " " + g.expr(vars, depth-1)
	case 1:
		return g.expr(vars, depth-1) + " ? " + g.expr(vars, depth-1) + " : " + g.expr(vars, depth-1)
	case 2:
		return "@" + g.pick([]string{"Count", "Sum", "Abs", "Round"}) + "(" + g.expr(vars, depth-1) + ")"
	case 3:
		return "@Count(data.rows)"
	case 4:
		return "data.rows"
	case 5:
		if len(vars) > 0 {
			return "$" + g.pick(vars) + " + \"!\""
		}
		return g.literal()
	default:
		return "\"v=\" + " + g.expr(vars, depth-1)
	}
}

func (g *progGen) action(vars []string) string {
	switch g.r.Intn(5) {
	case 0:
		if len(vars) > 0 {
			return "@Set($" + g.pick(vars) + ", " + g.literal() + ")"
		}
		return "@ToAssistant(\"go\")"
	case 1:
		return "@ToAssistant(\"msg\")"
	case 2:
		return "Action([@ToAssistant(\"a\"), @OpenUrl(\"https://openui.com\")])"
	case 3:
		return "@Run(data)"
	default:
		return "null"
	}
}

// generate builds one random program. Deterministic in seed.
func generateProgram(seed int64) (string, []string, []string) {
	g := &progGen{r: rand.New(rand.NewSource(seed))}
	vars := []string{"a", "b", "s"}
	var lines []string
	lines = append(lines, "$a = "+g.literal())
	lines = append(lines, "$b = "+g.literal())
	lines = append(lines, "$s = "+g.literal())
	var elems []string
	n := 2 + g.r.Intn(5)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("e%d", i)
		elems = append(elems, name)
		switch g.r.Intn(9) {
		case 0:
			lines = append(lines, fmt.Sprintf("%s = TextContent(%s)", name, g.expr(vars, 2)))
		case 1:
			lines = append(lines, fmt.Sprintf("%s = Button(\"B%d\", %s)", name, i, g.action(vars)))
		case 2:
			v := g.pick(vars)
			lines = append(lines, fmt.Sprintf("%s = Input(\"in%d\", \"ph\", \"text\", null, $%s)", name, i, v))
		case 3:
			lines = append(lines, fmt.Sprintf("%s = Metric(\"M%d\", %s)", name, i, g.expr(vars, 1)))
		case 4:
			lines = append(lines, fmt.Sprintf("%s = Table([Col(\"A\", [%s]), Col(\"B\", [%s], \"number\")])", name, strings.Trim(g.literal(), "[]"), strings.Trim(g.literal(), "[]")))
			if !strings.Contains(lines[len(lines)-1], "[") {
				lines[len(lines)-1] = fmt.Sprintf("%s = Table([Col(\"A\", [1, 2])])", name)
			}
		case 5:
			kind := g.pick([]string{"BarChart", "LineChart"})
			lines = append(lines, fmt.Sprintf("%s = %s([\"a\", \"b\"], [Series(\"s\", [%d, %d])])", name, kind, g.r.Intn(24)-6, g.r.Intn(24)-6))
		case 6:
			lines = append(lines, fmt.Sprintf("%s = Select(\"sel%d\", [SelectItem(\"x\", \"X\"), SelectItem(\"y\", \"Y\")])", name, i))
		case 7:
			lines = append(lines, fmt.Sprintf("%s = Stack([TextContent(%s), Metric(\"N\", %s)], \"column\", 1)", name, g.expr(vars, 1), g.expr(vars, 1)))
		default:
			lines = append(lines, fmt.Sprintf("%s = Slider(\"S%d\", %s, 0, 10)", name, i, g.literal()))
		}
	}
	lines = append(lines, "data = Query(\"t1\", {}, {rows: [{name: \"r1\", n: 1}, {name: \"r2\", n: 2}]})")
	if g.r.Intn(4) == 0 {
		lines = append(lines, "root = "+g.expr(vars, 1))
	} else {
		lines = append(lines, "root = Stack(["+strings.Join(elems, ", ")+"], \"column\", 1)")
	}
	if g.r.Intn(6) == 0 {
		lines = append(lines, "broken = TextContent(")
	}
	return strings.Join(lines, "\n") + "\n", elems, vars
}

func propTools() map[string]golang.ToolFunc {
	return map[string]golang.ToolFunc{
		"t1": func(name string, args *golang.Object) any {
			r1 := golang.NewObject()
			r1.Set("name", "r1")
			r1.Set("n", float64(1))
			r2 := golang.NewObject()
			r2.Set("name", "r2")
			r2.Set("n", float64(2))
			o := golang.NewObject()
			o.Set("rows", []any{r1, r2})
			return o
		},
	}
}

func errCodes(res *golang.Result) []string {
	out := make([]string, 0, len(res.Errors))
	for _, e := range res.Errors {
		out = append(out, e.Code)
	}
	sort.Strings(out)
	return out
}

func queryTools(res *golang.Result) []string {
	out := []string{}
	for _, q := range res.Queries {
		out = append(out, q.Tool)
	}
	sort.Strings(out)
	return out
}

// checkProgram runs every oracle against src. It returns a failure
// label ("") when all pass. Panics propagate to the caller's recover.
func checkProgram(lib *golang.Library, src string, chunkSeed int64) string {
	tools := propTools()
	batch := golang.Parse(src, lib, golang.WithTools(tools))

	// Determinism: batch twice, identical JSON.
	j1, err1 := batch.JSON()
	batch2 := golang.Parse(src, lib, golang.WithTools(tools))
	j2, err2 := batch2.JSON()
	if (err1 == nil) != (err2 == nil) || string(j1) != string(j2) {
		return "determinism"
	}

	// Streaming in random chunks must settle to the batch result.
	rng := rand.New(rand.NewSource(chunkSeed))
	p := golang.NewParser(lib, golang.WithTools(tools))
	rest := src
	for len(rest) > 0 {
		n := 1 + rng.Intn(17)
		if n > len(rest) {
			n = len(rest)
		}
		_ = p.Feed(rest[:n])
		rest = rest[n:]
	}
	streamed := p.Finish()
	if golang.NewRenderer(72, false).Render(batch) != golang.NewRenderer(72, false).Render(streamed) {
		return "stream-vs-batch render"
	}
	if !reflect.DeepEqual(batch.StateMap(), streamed.StateMap()) {
		return "stream-vs-batch state"
	}
	if !reflect.DeepEqual(errCodes(batch), errCodes(streamed)) {
		return "stream-vs-batch errors"
	}
	if !reflect.DeepEqual(queryTools(batch), queryTools(streamed)) {
		return "stream-vs-batch queries"
	}

	// Width invariant at several widths, color on and off.
	for _, w := range []int{20, 40, 72, 100} {
		for _, color := range []bool{false, true} {
			out := golang.NewRenderer(w, color).Render(batch)
			for _, line := range strings.Split(out, "\n") {
				if visWidth(line) > w {
					return fmt.Sprintf("width %d color=%v line=%q", w, color, line)
				}
			}
		}
	}

	// Other surfaces must not panic.
	_ = golang.RenderHTML(batch)
	merged := golang.MergeStatements(src, src)
	if golang.NewRenderer(72, false).Render(golang.Parse(merged, lib)) != golang.NewRenderer(72, false).Render(batch) {
		return "merge-self render"
	}
	s := golang.NewSession(lib, src, tools)
	s.Click("e0")
	s.Click("e1")
	s.Type("in2", "typed")
	_ = s.Events()
	_ = s.ToolCalls()
	_ = golang.NewRenderer(50, true).Render(s.Result())
	return ""
}

func runCheck(lib *golang.Library, src string, chunkSeed int64) (label string) {
	defer func() {
		if r := recover(); r != nil {
			label = fmt.Sprintf("panic: %v", r)
		}
	}()
	return checkProgram(lib, src, chunkSeed)
}

// shrinkProgram greedily removes lines while the failure persists.
func shrinkProgram(lib *golang.Library, src string, chunkSeed int64, want string) string {
	fails := func(s string) bool {
		l := runCheck(lib, s, chunkSeed)
		return l != "" && (want == "" || strings.HasPrefix(l, want) || strings.Contains(l, want))
	}
	lines := strings.Split(strings.TrimRight(src, "\n"), "\n")
	for {
		changed := false
		for i := 0; i < len(lines); i++ {
			cand := append(append([]string{}, lines[:i]...), lines[i+1:]...)
			candSrc := strings.Join(cand, "\n") + "\n"
			if fails(candSrc) {
				lines = cand
				changed = true
				i--
			}
		}
		if !changed {
			break
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestTearModelPrograms(t *testing.T) {
	lib := golang.TerminalLibrary()
	for seed := int64(1); seed <= 800; seed++ {
		src, _, _ := generateProgram(seed)
		if label := runCheck(lib, src, seed*7919); label != "" {
			shrunk := shrinkProgram(lib, src, seed*7919, label)
			t.Fatalf("seed=%d invariant=%q\nminimal program:\n%s", seed, label, shrunk)
		}
	}
}

// FuzzModelPrograms drives the same generator from fuzz bytes:
// the seed is derived from the input, so corpus entries replay as
// plain seeds.
func FuzzModelPrograms(f *testing.F) {
	lib := golang.TerminalLibrary()
	for _, seed := range []int64{1, 2, 3, 42, 99} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed int64) {
		if seed < 0 {
			seed = -seed
		}
		src, _, _ := generateProgram(seed % 100000)
		if label := runCheck(lib, src, seed); label != "" {
			t.Fatalf("seed=%d invariant=%q program:\n%s", seed, label, src)
		}
	})
}

// ---------------------------------------------------------------------------
// w07 properties: table2 / markdown2 width, panic-freedom, and output
// hygiene. Same discipline as the tear harness above: deterministic
// seeded generators (the seed is the replay token), 800 seeds, and
// failures shrink before reporting. tableLines2 (table2.go) is
// dispatched for "Table" and markdownLines2 (markdown2.go) via
// markdownLines for "MarkDownRenderer"; both are exercised through
// the public Renderer/RenderString surface using visWidth above as
// the ANSI-aware visible-width oracle.
//
//	(a) rendered table2 tables never exceed the requested width
//	(b) markdown2 rendering never panics and lines stay in width
//	(c) no line grows invalid UTF-8, U+FFFD, or "%!" format errors
//	    (the last two only count when the input lacked the marker)
//
// NewRenderer clamps width <= 0 to 72 and width < 8 to 8 (render.go),
// so requests below 8 are judged against that effective width.
// ---------------------------------------------------------------------------

func propEffWidth(w int) int {
	if w <= 0 {
		return 72
	}
	if w < 8 {
		return 8
	}
	return w
}

var propWidths = []int{8, 12, 20, 40, 72}

func propKind(label string) string {
	kind := label
	if i := strings.Index(kind, " "); i >= 0 {
		kind = kind[:i]
	}
	return strings.TrimSuffix(kind, ":")
}

func propPick(r *rand.Rand, xs []string) string { return xs[r.Intn(len(xs))] }

// propCleanLabel implements oracle (c) for one rendered output.
func propCleanLabel(out, inputs string) string {
	for _, line := range strings.Split(out, "\n") {
		if !utf8.ValidString(line) {
			return fmt.Sprintf("utf8 invalid line=%q", line)
		}
		if !strings.Contains(inputs, "%!") && strings.Contains(line, "%!") {
			return fmt.Sprintf("format growth line=%q", line)
		}
		if !strings.Contains(inputs, "\ufffd") && strings.Contains(line, "\ufffd") {
			return fmt.Sprintf("utf8-replacement growth line=%q", line)
		}
	}
	return ""
}

// --- (a) table2 --------------------------------------------------------

type propT2Col struct {
	label    string
	typ      string
	omitData bool
	nilCol   bool
	cells    []any
}

type propT2Spec struct {
	cols []propT2Col
}

var propT2Texts = []string{
	"", "x", "hi", "hello world", "a very long description spanning columns",
	strings.Repeat("longword", 8), strings.Repeat("x", 70),
	"line1\nline2 longer", "trailing\n", "\nleading break",
	"a\tb\tc", "   padded   ", "a | b | c",
	"%v %d %s %%", "%!x literal marker",
	"caf\u00e9 \u65e5\u672c\u8a9e \U0001F600", "e\u0301 combining",
	"\x1b[31mred text here\x1b[0m",
	"-42", "00123", "true",
}

func propT2Gen(seed int64) propT2Spec {
	r := rand.New(rand.NewSource(seed*1000003 + 17))
	spec := propT2Spec{}
	for i, ncols := 0, r.Intn(7); i < ncols; i++ {
		col := propT2Col{
			label:    propPick(r, propT2Texts),
			typ:      propPick(r, []string{"", "", "number", "Number", "text"}),
			omitData: r.Intn(12) == 0,
			nilCol:   r.Intn(24) == 0,
		}
		for j, ncells := 0, r.Intn(5); j < ncells; j++ {
			switch r.Intn(10) {
			case 0:
				col.cells = append(col.cells, nil)
			case 1:
				col.cells = append(col.cells, float64(r.Intn(2000)-1000))
			case 2:
				col.cells = append(col.cells, r.Intn(100))
			case 3:
				col.cells = append(col.cells, r.Intn(2) == 0)
			default:
				col.cells = append(col.cells, propPick(r, propT2Texts))
			}
		}
		spec.cols = append(spec.cols, col)
	}
	return spec
}

func propT2Element(spec propT2Spec) *golang.Element {
	props := golang.NewObject()
	list := make([]any, 0, len(spec.cols))
	for _, c := range spec.cols {
		if c.nilCol {
			list = append(list, nil)
			continue
		}
		cp := golang.NewObject()
		cp.Set("label", c.label)
		if c.typ != "" {
			cp.Set("type", c.typ)
		}
		if !c.omitData {
			cells := make([]any, len(c.cells))
			copy(cells, c.cells)
			cp.Set("data", cells)
		}
		list = append(list, &golang.Element{Type: "Col", Props: cp})
	}
	props.Set("columns", list)
	return &golang.Element{Type: "Table", Props: props}
}

func propT2Inputs(spec propT2Spec) string {
	var b strings.Builder
	for _, c := range spec.cols {
		b.WriteString(c.label)
		b.WriteByte('\n')
		for _, cell := range c.cells {
			if s, ok := cell.(string); ok {
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

func propT2Check(spec propT2Spec) (label string) {
	defer func() {
		if r := recover(); r != nil {
			label = fmt.Sprintf("panic: %v", r)
		}
	}()
	for _, w := range propWidths {
		for _, color := range []bool{false, true} {
			out := golang.NewRenderer(w, color).RenderString(propT2Element(spec))
			for _, line := range strings.Split(out, "\n") {
				if vw := visWidth(line); vw > propEffWidth(w) {
					return fmt.Sprintf("width w=%d color=%v vis=%d line=%q", w, color, vw, line)
				}
			}
		}
	}
	return ""
}

func propT2CleanCheck(spec propT2Spec) (label string) {
	defer func() {
		if r := recover(); r != nil {
			label = fmt.Sprintf("panic: %v", r)
		}
	}()
	inputs := propT2Inputs(spec)
	for _, w := range propWidths {
		for _, color := range []bool{false, true} {
			out := golang.NewRenderer(w, color).RenderString(propT2Element(spec))
			if l := propCleanLabel(out, inputs); l != "" {
				return fmt.Sprintf("%s w=%d color=%v", l, w, color)
			}
		}
	}
	return ""
}

func propT2Clone(spec propT2Spec) propT2Spec {
	out := propT2Spec{cols: make([]propT2Col, len(spec.cols))}
	for i, c := range spec.cols {
		nc := c
		if c.cells != nil {
			nc.cells = make([]any, len(c.cells))
			copy(nc.cells, c.cells)
		}
		out.cols[i] = nc
	}
	return out
}

func propT2Shorter(s string) []string {
	if s == "" {
		return nil
	}
	runes := []rune(s)
	out := []string{""}
	if len(runes) > 2 {
		out = append(out, string(runes[:len(runes)/2]))
	}
	if len(runes) > 1 {
		out = append(out, string(runes[:len(runes)-1]))
	}
	return out
}

func propT2Shrink(spec propT2Spec, kind string, check func(propT2Spec) string) propT2Spec {
	fails := func(s propT2Spec) bool {
		l := check(s)
		return l != "" && propKind(l) == kind
	}
	for iter := 0; iter < 500; iter++ {
		changed := false
		for i := range spec.cols {
			cand := propT2Clone(spec)
			cand.cols = append(cand.cols[:i:i], cand.cols[i+1:]...)
			if fails(cand) {
				spec = cand
				changed = true
				break
			}
		}
		if changed {
			continue
		}
	cells:
		for i := range spec.cols {
			for j := range spec.cols[i].cells {
				cand := propT2Clone(spec)
				cand.cols[i].cells = append(cand.cols[i].cells[:j:j], cand.cols[i].cells[j+1:]...)
				if fails(cand) {
					spec = cand
					changed = true
					break cells
				}
			}
			for _, short := range propT2Shorter(spec.cols[i].label) {
				cand := propT2Clone(spec)
				cand.cols[i].label = short
				if fails(cand) {
					spec = cand
					changed = true
					break cells
				}
			}
			for j, cell := range spec.cols[i].cells {
				s, ok := cell.(string)
				if !ok {
					continue
				}
				for _, short := range propT2Shorter(s) {
					cand := propT2Clone(spec)
					cand.cols[i].cells[j] = short
					if fails(cand) {
						spec = cand
						changed = true
						break cells
					}
				}
			}
		}
		if !changed {
			break
		}
	}
	return spec
}

// --- (b) markdown2 -----------------------------------------------------

var propMD2Words = []string{
	"alpha", "beta", "word", "x", "42", "%v", "%d", "%%s", "a|b", "[x]", "(y)",
	"caf\u00e9", "\u65e5\u672c\u8a9e", "\U0001F600", "e\u0301",
	strings.Repeat("longword", 6), strings.Repeat("z", 50), "tab\tword",
}

func propMD2Inline(r *rand.Rand) string {
	parts := make([]string, 0, 6)
	for i, n := 0, 1+r.Intn(6); i < n; i++ {
		w := propPick(r, propMD2Words)
		switch r.Intn(9) {
		case 0:
			w = "**" + w + "**"
		case 1:
			w = "*" + w + "*"
		case 2:
			w = "`" + w + "`"
		case 3:
			w = "[" + w + "](https://example.com/" + w + ")"
		case 4:
			w = "**" + w
		case 5:
			w = "[" + w + "]("
		case 6:
			w = "__" + w + "__"
		case 7:
			w = "\\*" + w
		}
		parts = append(parts, w)
	}
	return strings.Join(parts, " ")
}

func propMD2Gen(seed int64) (string, bool) {
	r := rand.New(rand.NewSource(seed*1000003 + 99))
	useText := r.Intn(4) == 0
	var lines []string
	for i, nlines := 0, 1+r.Intn(9); i < nlines; i++ {
		var line string
		switch r.Intn(12) {
		case 0:
			line = strings.Repeat("#", r.Intn(9)) + " " + propMD2Inline(r)
			if r.Intn(3) == 0 {
				line = strings.Repeat("#", r.Intn(9))
			}
		case 1, 2:
			line = propMD2Inline(r)
			if r.Intn(3) == 0 {
				line += " " + strings.Repeat("longword", 4+r.Intn(6))
			}
		case 3:
			line = propPick(r, []string{"- ", "* ", "+ ", "\u2022 "}) + propMD2Inline(r)
		case 4:
			line = fmt.Sprintf("%d. %s", r.Intn(100), propMD2Inline(r))
		case 5:
			line = strings.Repeat(" ", 2*r.Intn(4)) + propPick(r, []string{"- ", "1. "}) + propMD2Inline(r)
		case 6:
			line = strings.Repeat(">", 1+r.Intn(3)) + " " + propMD2Inline(r)
		case 7:
			line = propPick(r, []string{"---", "***", "___", "- - -", "  ---  ", "*** " + propMD2Inline(r)})
		case 8:
			lines = append(lines, propPick(r, []string{"```", "```go", "~~~", "````", "```rust extra"}))
			if r.Intn(2) == 0 {
				lines = append(lines, propMD2Inline(r))
			}
			if r.Intn(2) == 0 {
				lines = append(lines, propPick(r, []string{"```", "~~~"}))
			}
			continue
		case 9:
			lines = append(lines, "| "+propMD2Inline(r)+" | "+propMD2Inline(r)+" |")
			lines = append(lines, propPick(r, []string{"|---|---|", "|:--|--:|", "| - | - |", "|---|"}))
			for k := 0; k < r.Intn(3); k++ {
				lines = append(lines, "| "+propMD2Inline(r)+" | "+propMD2Inline(r)+" |")
			}
			continue
		case 10:
			line = propPick(r, []string{"", "   ", "\t"})
		default:
			line = strings.Repeat("word ", 3+r.Intn(8)) + propMD2Inline(r)
		}
		if r.Intn(8) == 0 {
			line += "\r"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), useText
}

func propMD2Element(md string, useText bool) *golang.Element {
	props := golang.NewObject()
	if useText {
		props.Set("text", md)
	} else {
		props.Set("textMarkdown", md)
	}
	return &golang.Element{Type: "MarkDownRenderer", Props: props}
}

func propMD2Check(md string, useText bool) (label string) {
	defer func() {
		if r := recover(); r != nil {
			label = fmt.Sprintf("panic: %v", r)
		}
	}()
	for _, w := range propWidths {
		for _, color := range []bool{false, true} {
			out := golang.NewRenderer(w, color).RenderString(propMD2Element(md, useText))
			for _, line := range strings.Split(out, "\n") {
				if vw := visWidth(line); vw > propEffWidth(w) {
					return fmt.Sprintf("width w=%d color=%v vis=%d line=%q", w, color, vw, line)
				}
			}
		}
	}
	return ""
}

func propMD2CleanCheck(md string, useText bool) (label string) {
	defer func() {
		if r := recover(); r != nil {
			label = fmt.Sprintf("panic: %v", r)
		}
	}()
	for _, w := range propWidths {
		for _, color := range []bool{false, true} {
			out := golang.NewRenderer(w, color).RenderString(propMD2Element(md, useText))
			if l := propCleanLabel(out, md); l != "" {
				return fmt.Sprintf("%s w=%d color=%v", l, w, color)
			}
		}
	}
	return ""
}

func propMD2Shrink(md string, useText bool, kind string, check func(string, bool) string) string {
	fails := func(s string) bool {
		l := check(s, useText)
		return l != "" && propKind(l) == kind
	}
	dropLines := func(lines []string) []string {
		for {
			changed := false
			for i := 0; i < len(lines); i++ {
				cand := append(append([]string{}, lines[:i]...), lines[i+1:]...)
				if fails(strings.Join(cand, "\n")) {
					lines = cand
					changed = true
					i--
				}
			}
			if !changed {
				return lines
			}
		}
	}
	lines := dropLines(strings.Split(md, "\n"))
	for i := range lines {
		for {
			runes := []rune(lines[i])
			if len(runes) == 0 {
				break
			}
			cand := append([]string{}, lines...)
			cand[i] = string(runes[:len(runes)-1])
			if !fails(strings.Join(cand, "\n")) {
				break
			}
			lines = cand
		}
		if lines[i] != "" {
			cand := append([]string{}, lines...)
			cand[i] = ""
			if fails(strings.Join(cand, "\n")) {
				lines = cand
			}
		}
	}
	lines = dropLines(lines)
	return strings.Join(lines, "\n")
}

// --- tests -------------------------------------------------------------

func TestPropertyTable2Width(t *testing.T) {
	for seed := int64(1); seed <= 800; seed++ {
		spec := propT2Gen(seed)
		if label := propT2Check(spec); label != "" {
			shrunk := propT2Shrink(spec, propKind(label), propT2Check)
			t.Fatalf("seed=%d invariant=%q\ninput spec=%+v\nshrunk spec=%+v\nshrunk check=%q", seed, label, spec, shrunk, propT2Check(shrunk))
		}
	}
}

func TestPropertyMarkdown2NoPanicWidth(t *testing.T) {
	for seed := int64(1); seed <= 800; seed++ {
		md, useText := propMD2Gen(seed)
		if label := propMD2Check(md, useText); label != "" {
			shrunk := propMD2Shrink(md, useText, propKind(label), propMD2Check)
			t.Fatalf("seed=%d invariant=%q useText=%v\ninput=%q\nshrunk=%q\nshrunk check=%q", seed, label, useText, md, shrunk, propMD2Check(shrunk, useText))
		}
	}
}

func TestPropertyNoInvalidUTF8OrFormatGrowth(t *testing.T) {
	for seed := int64(1); seed <= 800; seed++ {
		spec := propT2Gen(seed)
		if label := propT2CleanCheck(spec); label != "" {
			shrunk := propT2Shrink(spec, propKind(label), propT2CleanCheck)
			t.Fatalf("seed=%d invariant=%q\ninput spec=%+v\nshrunk spec=%+v\nshrunk check=%q", seed, label, spec, shrunk, propT2CleanCheck(shrunk))
		}
		md, useText := propMD2Gen(seed)
		if label := propMD2CleanCheck(md, useText); label != "" {
			shrunk := propMD2Shrink(md, useText, propKind(label), propMD2CleanCheck)
			t.Fatalf("seed=%d invariant=%q useText=%v\ninput=%q\nshrunk=%q\nshrunk check=%q", seed, label, useText, md, shrunk, propMD2CleanCheck(shrunk, useText))
		}
	}
}

var _ = fnv.New64a

// TestTearRegressions pins the bugs the model harness found:
// the empty-program placeholder overflowing narrow widths, and
// negative chart values panicking strings.Repeat.
func TestTearRegressions(t *testing.T) {
	lib := golang.TerminalLibrary()
	// NewRenderer clamps widths below 8 to 8 by design.
	for _, w := range []int{1, 3, 10, 20} {
		eff := w
		if eff < 8 {
			eff = 8
		}
		out := golang.NewRenderer(w, false).Render(golang.Parse("", lib))
		for _, line := range strings.Split(out, "\n") {
			if visWidth(line) > eff {
				t.Errorf("empty render width %d: line %q vis=%d", w, line, visWidth(line))
			}
		}
	}
	src := "root = Stack([BarChart([\"a\", \"b\"], [Series(\"s\", [-3, 5])]), Series(\"neg\", [-2, 3])])\n"
	out := golang.NewRenderer(40, false).Render(golang.Parse(src, lib))
	for _, line := range strings.Split(out, "\n") {
		if visWidth(line) > 40 {
			t.Errorf("negative chart width: line %q vis=%d", line, visWidth(line))
		}
	}
	// Long text truncates inside the width at every size.
	long := golang.Parse("root = TextContent(\"abcdefghijklmnopqrstuvwxyz0123456789\")\n", lib)
	for _, w := range []int{5, 10, 20, 33} {
		eff := w
		if eff < 8 {
			eff = 8
		}
		for _, line := range strings.Split(golang.NewRenderer(w, false).Render(long), "\n") {
			if visWidth(line) > eff {
				t.Errorf("long text width %d: line %q vis=%d", w, line, visWidth(line))
			}
		}
	}
}

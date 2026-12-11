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

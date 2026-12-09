package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	oui "github.com/Markgatcha/go-lang"
)

// colorEnabled reports whether ANSI color should be used, honoring the
// NO_COLOR convention (any value, including empty, disables color) and
// TERM=dumb terminals, the -no-color flag disables, and an explicit -color flag overrides
// the environment (per the NO_COLOR guidance that CLI arguments
// take precedence over the environment variable).
func colorEnabled(noColorFlag, forceColor bool) bool {
	if forceColor {
		return true
	}
	if noColorFlag {
		return false
	}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	return true
}

// resolveWidth picks the render width: an explicit -width flag wins,
// then the COLUMNS environment variable, then the 72-column default.
func resolveWidth(flagWidth int, explicit bool, columnsEnv string) int {
	if explicit && flagWidth > 0 {
		return flagWidth
	}
	if n, err := strconv.Atoi(strings.TrimSpace(columnsEnv)); err == nil && n >= 20 && n <= 400 {
		return n
	}
	if flagWidth > 0 {
		return flagWidth
	}
	return 72
}

// formatInspect renders a compact parse inspection report, in the spirit
// of OpenUI Inspect: counts, streaming flag, $state, errors, root source.
func formatInspect(p *oui.Parser) string {
	res := p.Result()
	var b strings.Builder
	fmt.Fprintf(&b, "statements: %d\n", res.Statements)
	fmt.Fprintf(&b, "bytes: %d\n", res.Bytes)
	fmt.Fprintf(&b, "streaming: %v\n", res.Streaming)
	fmt.Fprintf(&b, "parse errors: %d\n", res.ParseErrors)
	if len(res.State) > 0 {
		keys := make([]string, 0, len(res.State))
		for k := range res.State {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "state %s = %s\n", k, res.State[k])
		}
	}
	for _, e := range res.Errors {
		fmt.Fprintf(&b, "error: %s\n", e)
	}
	if res.Root != nil {
		b.WriteString("root:\n")
		b.WriteString(res.Root.String())
		b.WriteString("\n")
	}
	return b.String()
}

// exitWithSummary prints the summary line (and inspection report when
// requested) and exits with the summary status code.
func exitWithSummary(p *oui.Parser, inspect bool) {
	code := summary(p)
	if inspect {
		fmt.Print(formatInspect(p))
	}
	os.Exit(code)
}

func writeDemos(w io.Writer) {
	fmt.Fprintln(w, "Built-in demos:")
	fmt.Fprintln(w, "  signup      sign-up form (default)")
	fmt.Fprintln(w, "  dashboard   KPIs, tabs, table, bar chart, slider")
	fmt.Fprintln(w, "  repos       reactive $variables + @Filter/@Sort table")
	fmt.Fprintln(w, "Example files: examples/signup.lang, examples/dashboard.lang, examples/repos.lang")
}

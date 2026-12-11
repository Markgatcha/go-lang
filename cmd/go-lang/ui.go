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
// TERM=dumb terminals. An explicit -color flag overrides the
// environment (per the NO_COLOR guidance that CLI arguments take
// precedence over the environment variable); -no-color disables.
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

func writeDemos(w io.Writer) {
	fmt.Fprintln(w, "Built-in demos:")
	fmt.Fprintln(w, "  signup      sign-up form (default)")
	fmt.Fprintln(w, "  dashboard   KPIs, tabs, table, bar chart, slider")
	fmt.Fprintln(w, "  repos       reactive $variables + @Filter/@Sort table")
	fmt.Fprintln(w, "  live        live Query via -live URL (stdlib HTTP host tool)")
	fmt.Fprintln(w, "  liveboard   github + weather + hacker news + xkcd image (needs -tools)")
	fmt.Fprintln(w, "  gallery     every terminal-library component in one program")
	fmt.Fprintln(w, "Example files: examples/signup.lang, examples/dashboard.lang, examples/repos.lang")
}

// formatInspect renders a compact parse inspection report, in the spirit
// of OpenUI Inspect: counts, flags, errors, state, queries, root outline.
func formatInspect(result *oui.Result, bytes int) string {
	var b strings.Builder
	if result == nil {
		fmt.Fprintf(&b, "statements: 0\nbytes: %d\nparse errors: 0\n", bytes)
		return b.String()
	}
	fmt.Fprintf(&b, "statements: %d\n", result.Statements)
	fmt.Fprintf(&b, "bytes: %d\n", bytes)
	fmt.Fprintf(&b, "incomplete: %v\n", result.Incomplete)
	fmt.Fprintf(&b, "parse errors: %d\n", len(result.Errors))
	for _, e := range result.Errors {
		fmt.Fprintf(&b, "error: %s stmt=%s %s: %s\n", e.Code, e.Statement, e.Component, e.Message)
		if e.Hint != "" {
			fmt.Fprintf(&b, "  hint: %s\n", e.Hint)
		}
	}
	if len(result.Unresolved) > 0 {
		fmt.Fprintf(&b, "unresolved: %s\n", strings.Join(result.Unresolved, ", "))
	}
	if len(result.Orphans) > 0 {
		fmt.Fprintf(&b, "orphans: %s\n", strings.Join(result.Orphans, ", "))
	}
	for _, q := range result.Queries {
		kind := "query"
		if q.Mutation {
			kind = "mutation"
		}
		fmt.Fprintf(&b, "%s: id=%s tool=%s\n", kind, q.ID, q.Tool)
	}
	state := result.StateMap()
	if len(state) > 0 {
		keys := make([]string, 0, len(state))
		for k := range state {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "state %s = %v\n", k, state[k])
		}
	}
	if result.Root != nil {
		b.WriteString("root:\n")
		writeElementOutline(&b, result.Root, 0)
	}
	return b.String()
}

func writeElementOutline(b *strings.Builder, e *oui.Element, depth int) {
	if e == nil || depth > 12 {
		return
	}
	indent := strings.Repeat("  ", depth)
	id := ""
	if e.ID != "" {
		id = " #" + e.ID
	}
	unknown := ""
	if e.Unknown {
		unknown = " (unknown)"
	}
	fmt.Fprintf(b, "%s%s%s%s\n", indent, e.Type, id, unknown)
	if e.Props == nil {
		return
	}
	for _, k := range e.Props.Keys() {
		for _, child := range e.Elements(k) {
			writeElementOutline(b, child, depth+1)
		}
	}
}

// exitWithSummary prints the summary line (and inspection report when
// requested) and exits with the summary status code.
func exitWithSummary(result *oui.Result, bytes int, inspect bool, htmlPath string, jsonOut bool) {
	code := summary(result, bytes)
	if inspect {
		fmt.Print(formatInspect(result, bytes))
	}
	if jsonOut && result != nil {
		if jb, err := result.JSON(); err == nil {
			fmt.Println(string(jb))
		}
	}
	if htmlPath != "" && result != nil {
		html := oui.RenderHTML(result)
		if htmlPath == "-" {
			fmt.Print(html)
		} else if err := os.WriteFile(htmlPath, []byte(html), 0644); err != nil {
			fmt.Fprintln(os.Stderr, "go-lang: write html:", err)
			code = 1
		}
	}
	os.Exit(code)
}

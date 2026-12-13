package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	oui "github.com/Markgatcha/go-lang"
)

// colorEnabled reports whether ANSI color should be used, honoring the
// NO_COLOR convention (any value, including empty, disables color),
// CLICOLOR=0, and TERM=dumb terminals. An explicit -color flag overrides the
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
	if os.Getenv("CLICOLOR") == "0" {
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

// Keep -demo, -list, flag help and shell completions in sync.
var demos = []struct {
	name, description string
	source            []byte
}{
	{"signup", "sign-up form (default)", oui.SignupExample},
	{"dashboard", "KPIs, tabs, table, bar chart, slider", oui.DashboardExample},
	{"repos", "reactive $variables + @Filter/@Sort table", oui.ReposExample},
	{"live", "live Query via -live URL (stdlib HTTP host tool)", oui.LiveExample},
	{"liveboard", "GitHub, weather, Hacker News and xkcd (needs -tools)", oui.LiveboardExample},
	{"gallery", "every terminal-library component in one program", oui.GalleryExample},
	{"solar", "switch weather to recalculate generation and grid demand", oui.SolarExample},
	{"showcase", "bordered cards, palette charts, code block", oui.ShowcaseExample},
	{"lander", "land a lunar module with three braking burns (-ui)", oui.LanderExample},
	{"capacity", "balance traffic and worker cost with sliders (-ui)", oui.CapacityExample},
	{"transit", "search departures and compare train fares (-ui)", oui.TransitExample},
	{"incident", "restore checkout and prepare a local handoff (-ui)", oui.IncidentExample},
	{"nightline", "plan a sleeper train trip with live fares and tabs (-ui)", oui.NightlineExample},
}

func demoNames() []string {
	names := make([]string, len(demos))
	for i, demo := range demos {
		names[i] = demo.name
	}
	return names
}

func demoSource(name string) []byte {
	if name == "" {
		name = "signup"
	}
	for _, demo := range demos {
		if strings.EqualFold(name, demo.name) {
			return demo.source
		}
	}
	return nil
}

func writeDemos(w io.Writer) {
	fmt.Fprintln(w, "Built-in demos:")
	for _, demo := range demos {
		fmt.Fprintf(w, "  %-11s %s  (examples/%s.lang)\n", demo.name, demo.description, demo.name)
	}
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
	code := summary(os.Stdout, result, bytes)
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

// ---- Accessibility tour (-tour) -------------------------------------
//
// runTour drives the -tour sequence: headline-feature steps first
// (Query tools, image rendering, HTML export, interactive session,
// trace/inspect debugging), then the original per-widget focus cycle,
// then a final unfocused frame. main.go's -tour branch delegates
// here (runTour(os.Stdout, result, renderer, 900*time.Millisecond))
// and still ends via exitWithSummary, so -inspect/-json/-html apply
// after the tour exactly as before.
//
// Every frame goes through drawFrame (main.go): home position,
// overwrite each line, clear below the last (ESC[H / ESC[2K / ESC[J).
// Never add a full-screen clear (ESC[2J) here - that strobes in
// terminal recordings; the draw_test.go guard covers drawFrame.

// tourStep is one non-focus tour frame: caption lines appended below
// the rendered program.
type tourStep struct {
	caption []string
}

// tourFrameLines renders result at the renderer's current focus and
// appends caption lines (blank separator first), mirroring the
// original tour loop's "> tour i/N: ..." footer.
func tourFrameLines(renderer *oui.Renderer, result *oui.Result, caption ...string) []string {
	if result == nil {
		return append([]string{}, caption...)
	}
	lines := strings.Split(renderer.Render(result), "\n")
	if len(caption) > 0 {
		lines = append(lines, "")
	}
	return append(lines, caption...)
}

// countTourImages counts image-bearing elements in the parsed tree,
// following the same bounded walk as writeElementOutline. It also
// counts the composite components that synthesize an Image element
// at render time from a bgImageSrc prop.
func countTourImages(e *oui.Element, depth int) int {
	if e == nil || depth > 12 {
		return 0
	}
	n := 0
	switch e.Type {
	case "Image", "ImageBlock", "ImageGallery":
		n++
	}
	if e.String("bgImageSrc") != "" {
		n++
	}
	if e.Props == nil {
		return n
	}
	for _, k := range e.Props.Keys() {
		for _, child := range e.Elements(k) {
			n += countTourImages(child, depth+1)
		}
	}
	return n
}

// tourFeatureSteps builds the headline-feature tour steps for result.
// Query and image steps appear only when this program uses them;
// export/session/debug steps always apply and describe the real
// flags (see main.go). Keep every caption line short enough not to
// wrap at terminal width: wrapped rows would break drawFrame's
// overwrite-in-place row mapping.
func tourFeatureSteps(result *oui.Result) []tourStep {
	steps := []tourStep{{caption: []string{
		"> tour: accessibility tour - headline features first, then",
		"> focus cycling through every focusable widget in turn",
	}}}
	if result == nil {
		return steps
	}
	if len(result.Queries) > 0 {
		caption := []string{fmt.Sprintf("> tour feature: Query tools (%d in this program):", len(result.Queries))}
		for _, q := range result.Queries {
			kind := "query"
			if q.Mutation {
				kind = "mutation"
			}
			caption = append(caption, fmt.Sprintf(">   %s id=%s tool=%s", kind, q.ID, q.Tool))
		}
		caption = append(caption,
			">   add -tools for built-in live tools (github_repos, open_meteo,",
			">   xkcd_latest, hackernews_top), or -live <URL> to fetch live JSON",
			">   for every Query tool from one URL (stdlib HTTP, no API key)",
		)
		steps = append(steps, tourStep{caption: caption})
	}
	if result.Root != nil {
		if n := countTourImages(result.Root, 0); n > 0 {
			steps = append(steps, tourStep{caption: []string{
				fmt.Sprintf("> tour feature: image rendering (%d image element(s) here):", n),
				">   decodable png/jpeg/gif (local file or http(s) URL) renders as",
				">   truecolor half-blocks, or sixel/kitty graphics where supported;",
				">   undecodable/missing images fall back to their alt/src line",
			}})
		}
	}
	steps = append(steps,
		tourStep{caption: []string{
			"> tour feature: HTML export: -html <path> writes a standalone",
			">   HTML rendering (inline CSS) after the tour; -html - streams",
			">   it to stdout. -json likewise prints the result as JSON",
		}},
		tourStep{caption: []string{
			"> tour feature: interactive session: -ui runs this -demo/-file",
			">   live: Tab/Shift-Tab cycle focus, typing edits inputs,",
			">   Enter/click activates buttons, q/Esc/Ctrl-C quits",
		}},
		tourStep{caption: []string{
			"> tour feature: debugging: in streaming runs -trace writes",
			">   per-chunk parser diagnostics (errors+hints) to stderr;",
			">   -inspect prints statements/errors/state/queries/root outline",
		}},
	)
	return steps
}

// runTour plays the full -tour sequence to w (one drawFrame per step,
// delay between frames when delay > 0) and returns the number of
// focusable widgets highlighted. The renderer is left unfocused.
func runTour(w io.Writer, result *oui.Result, renderer *oui.Renderer, delay time.Duration) int {
	var focusables []oui.FocusInfo
	if result != nil {
		focusables = result.Focusables()
	}
	pause := func() {
		if delay > 0 {
			time.Sleep(delay)
		}
	}
	renderer.FocusIndex = -1
	for _, step := range tourFeatureSteps(result) {
		drawFrame(w, tourFrameLines(renderer, result, step.caption...))
		pause()
	}
	for i, info := range focusables {
		renderer.FocusIndex = i
		drawFrame(w, tourFrameLines(renderer, result, fmt.Sprintf("> tour %d/%d: %s %s", i+1, len(focusables), info.Type, info.Label)))
		pause()
	}
	renderer.FocusIndex = -1
	if len(focusables) == 0 {
		drawFrame(w, tourFrameLines(renderer, result,
			"> tour: no focusable elements in this program",
			"> tour done: 0 focusable(s); feature steps above still apply",
		))
	} else {
		drawFrame(w, tourFrameLines(renderer, result,
			fmt.Sprintf("> tour done: %d focusable element(s) highlighted.", len(focusables)),
			">   try: -demo liveboard -tour -tools -inspect -html out.html",
		))
	}
	return len(focusables)
}

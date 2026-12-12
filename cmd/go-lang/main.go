// Command go-lang renders a streaming OpenUI Lang source as terminal UI.
//
// Modes:
//
//	go run ./cmd/go-lang                  animated streaming demo (sign-up form)
//	go run ./cmd/go-lang -demo dashboard  animated streaming demo (dashboard)
//	go run ./cmd/go-lang -demo repos      reactive searchable table demo
//	go run ./cmd/go-lang -file f.lang     stream-render a file
//	go run ./cmd/go-lang -stdin           render lines arriving on stdin, live
//	go run ./cmd/go-lang -once -file f    render a single static frame
//	go run ./cmd/go-lang -demo dashboard -replay demo.html
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	oui "github.com/Markgatcha/go-lang"
	"github.com/Markgatcha/go-lang/internal/console"
)

// drawFrame paints lines from the home position, overwriting
// each line and clearing below the last. It deliberately avoids
// the full-screen clear (ESC[2J) the old code used per chunk:
// that strobed badly in terminal recordings (visible flicker
// when captured on video), while overwrite-in-place is steady.
func drawFrame(w io.Writer, lines []string) {
	var b strings.Builder
	b.WriteString("\033[H")
	for i, l := range lines {
		b.WriteString("\033[2K" + l)
		if i < len(lines)-1 {
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\033[J")
	restore := console.EnableOutput(w)
	defer restore()
	fmt.Fprint(w, b.String())
}

func draw(result *oui.Result, r *oui.Renderer) {
	drawFrame(os.Stdout, strings.Split(r.Render(result), "\n"))
}

func summary(out io.Writer, result *oui.Result, bytes int) int {
	stmts := 0
	var errs []oui.Error
	if result != nil {
		stmts = result.Statements
		errs = result.Errors
	}
	fmt.Fprintf(out, "[go-lang] %d statements, %d bytes, %d parse errors\n", stmts, bytes, len(errs))
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "parse error: %s %s %s\n", e.Code, e.Component, e.Message)
	}
	if len(errs) > 0 {
		return 1
	}
	return 0
}

func main() {
	var (
		file             = flag.String("file", "", "OpenUI Lang source file")
		demo             = flag.String("demo", "", "built-in demo: signup (default), dashboard, repos, live, liveboard, gallery, solar, showcase or lander")
		stdin            = flag.Bool("stdin", false, "stream-render from stdin")
		once             = flag.Bool("once", false, "render one static frame (no animation)")
		width            = flag.Int("width", 0, "terminal width in columns (0 = auto: COLUMNS env or 72)")
		noColor          = flag.Bool("no-color", false, "disable ANSI colors")
		delay            = flag.Int("delay-ms", 18, "milliseconds per chunk (replay defaults to 45, or 450 for stdin)")
		inspect          = flag.Bool("inspect", false, "print parse inspection after rendering")
		listDemos        = flag.Bool("list", false, "list built-in demos and example files")
		maxLines         = flag.Int("max-lines", 0, "truncate rendered output to N lines (0 = unlimited)")
		colorForce       = flag.Bool("color", false, "force color even when NO_COLOR is set or TERM=dumb")
		tour             = flag.Bool("tour", false, "cycle focus through interactive elements (accessibility tour)")
		htmlPath         = flag.String("html", "", "write standalone HTML rendering to path (or - for stdout)")
		replayPath       = flag.String("replay", "", "export a standalone HTML stream player to path (or - for stdout)")
		jsonOut          = flag.Bool("json", false, "print the result as JSON after rendering")
		liveURL          = flag.String("live", "", "fetch live JSON from URL for every Query tool in the source (stdlib HTTP, no API key)")
		toolsFlag        = flag.Bool("tools", false, "register built-in live tools (github_repos, open_meteo, xkcd_latest, hackernews_top)")
		sseURL           = flag.String("sse", "", "stream an OpenUI program from an SSE endpoint URL (gateway-style), rendering as it arrives")
		interactive      = flag.Bool("ui", false, "interactive full-screen mode: focus cycling, typing into inputs, button activation, mouse clicks")
		traceFlag        = flag.Bool("trace", false, "write per-chunk parser diagnostics (statements, root, errors+hints) to stderr while streaming")
		completionsShell = flag.String("completions", "", "print shell completion script for shell (bash, zsh, fish) to stdout and exit")
	)
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "go-lang - render streaming OpenUI Lang as terminal UI\n\n")
		fmt.Fprintf(out, "Usage:\n")
		fmt.Fprintf(out, "  go run ./cmd/go-lang [flags]\n\n")
		fmt.Fprintf(out, "Examples:\n")
		fmt.Fprintf(out, "  go run ./cmd/go-lang\n")
		fmt.Fprintf(out, "  go run ./cmd/go-lang -demo repos -width 96\n")
		fmt.Fprintf(out, "  go run ./cmd/go-lang -demo dashboard -replay demo.html\n")
		fmt.Fprintf(out, "  go run ./cmd/go-lang -demo showcase\n")
		fmt.Fprintf(out, "  go run ./cmd/go-lang -file examples/dashboard.lang -once\n")
		fmt.Fprintf(out, "  cat examples/signup.lang | go run ./cmd/go-lang -stdin\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *completionsShell != "" {
		script, err := completionsScript(*completionsShell)
		if err != nil {
			fmt.Fprintln(os.Stderr, "go-lang:", err)
			os.Exit(2)
		}
		fmt.Print(script)
		return
	}
	if *listDemos {
		writeDemos(os.Stdout)
		return
	}

	visited := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	lib := oui.TerminalLibrary()
	// Color enablement: -color forces color and -no-color disables it.
	// Otherwise NO_COLOR (any value, incl. empty), CLICOLOR=0 and
	// TERM=dumb disable color - colorEnabled covers NO_COLOR/TERM=dumb
	// and CLICOLOR=0 is honored here at the CLI entry point. The
	// detected profile then picks truecolor / 256-color / 16-color
	// rendering for the palette downsampling.
	useColor := colorEnabled(*noColor, *colorForce)
	if !*colorForce {
		if _, ok := os.LookupEnv("NO_COLOR"); ok {
			useColor = false
		}
		if os.Getenv("CLICOLOR") == "0" {
			useColor = false
		}
	}
	renderer := oui.NewRenderer(
		resolveWidth(*width, visited["width"], os.Getenv("COLUMNS")),
		useColor,
		oui.WithColorProfile(oui.DetectColorProfile()),
		oui.WithMaxLines(*maxLines),
	)
	var traceOptList []oui.Option
	if *traceFlag {
		traceOptList = append(traceOptList, oui.WithTrace(os.Stderr))
	}
	parser := oui.NewParser(lib, traceOptList...)
	if *toolsFlag {
		parser = oui.NewParser(lib, append([]oui.Option{oui.WithTools(oui.BuiltinTools())}, traceOptList...)...)
	}

	if *interactive && *stdin {
		fmt.Fprintln(os.Stderr, "go-lang: -ui needs a -demo or -file source, not stdin")
		os.Exit(2)
	}
	if *interactive && *sseURL != "" {
		fmt.Fprintln(os.Stderr, "go-lang: -ui and -sse cannot be combined")
		os.Exit(2)
	}
	if *liveURL != "" && *stdin {
		fmt.Fprintln(os.Stderr, "go-lang: -live needs a -demo or -file source, not stdin")
		os.Exit(2)
	}
	if *tour && *stdin {
		fmt.Fprintln(os.Stderr, "go-lang: -tour needs a -demo or -file source, not stdin")
		os.Exit(2)
	}
	var recording *replay
	if *replayPath != "" {
		if *once || *interactive || *tour || *htmlPath != "" || *jsonOut || *inspect {
			fmt.Fprintln(os.Stderr, "go-lang: -replay is a streaming export; omit -once, -ui, -tour, -html, -json and -inspect")
			os.Exit(2)
		}
		// Use portable text/half-block images in the browser.
		os.Setenv("GO_LANG_KITTY", "0")
		os.Setenv("GO_LANG_SIXEL", "0")
		recording = &replay{}
		if !visited["delay-ms"] {
			*delay = 45
			if *stdin {
				*delay = 450 // stdin supplies whole lines
			}
		}
	}

	// All sources share the same feed and finalization path. Record from
	// the actual parser snapshots so playback never has to re-run tools.
	external := *stdin || *sseURL != ""
	var prevRoot *oui.Element
	bytes := 0
	show := func(chunk string, result *oui.Result, final bool) {
		if recording != nil {
			if err := recording.add(chunk, renderer.Render(result), result); err != nil {
				fmt.Fprintln(os.Stderr, "go-lang: replay:", err)
				os.Exit(1)
			}
			return
		}
		if external && result.Root == prevRoot {
			return
		}
		if result.Root != nil || (final && !external) {
			draw(result, renderer)
			prevRoot = result.Root
		}
	}
	feed := func(chunk string) {
		bytes += len(chunk)
		show(chunk, parser.Feed(chunk), false)
	}
	finish := func() {
		result := parser.Finish()
		show("", result, true)
		if recording != nil {
			if err := recording.save(*replayPath, renderer.Width, *delay); err != nil {
				fmt.Fprintln(os.Stderr, "go-lang: replay:", err)
				os.Exit(1)
			}
			os.Exit(summary(os.Stderr, result, bytes))
		}
		exitWithSummary(result, bytes, *inspect, *htmlPath, *jsonOut)
	}
	if *stdin {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			feed(scanner.Text() + "\n")
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintln(os.Stderr, "go-lang: stdin:", err)
			os.Exit(1)
		}
		finish()
		return
	}
	if *sseURL != "" {
		body, err := oui.OpenSSE(*sseURL)
		if err != nil {
			fmt.Fprintln(os.Stderr, "go-lang:", err)
			os.Exit(2)
		}
		err = oui.PipeSSE(body, feed)
		body.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, "go-lang: sse:", err)
			os.Exit(1)
		}
		finish()
		return
	}

	var src []byte
	switch {
	case *file != "":
		b, err := os.ReadFile(*file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "go-lang:", err)
			os.Exit(2)
		}
		src = b
	case strings.EqualFold(*demo, "dashboard"):
		src = oui.DashboardExample
	case strings.EqualFold(*demo, "solar"):
		src = oui.SolarExample
	case strings.EqualFold(*demo, "lander"):
		src = oui.LanderExample
	case strings.EqualFold(*demo, "repos"):
		src = oui.ReposExample
	case strings.EqualFold(*demo, "live"):
		src = oui.LiveExample
	case strings.EqualFold(*demo, "liveboard"):
		src = oui.LiveboardExample
	case strings.EqualFold(*demo, "gallery"):
		src = oui.GalleryExample
	case strings.EqualFold(*demo, "showcase"):
		src = oui.ShowcaseExample
	case strings.EqualFold(*demo, "signup"), *demo == "":
		src = oui.SignupExample
	default:
		fmt.Fprintf(os.Stderr, "go-lang: unknown demo %q (try -list)\n", *demo)
		os.Exit(2)
	}

	var parseOpts []oui.Option
	var sessionTools map[string]oui.ToolFunc
	if *liveURL != "" || *toolsFlag {
		tools := map[string]oui.ToolFunc{}
		if *toolsFlag {
			for name, fn := range oui.BuiltinTools() {
				tools[name] = fn
			}
		}
		if *liveURL != "" {
			for _, q := range oui.Parse(string(src), lib).Queries {
				if !q.Mutation {
					tools[q.Tool] = oui.HTTPTool(*liveURL)
				}
			}
		}
		if len(tools) > 0 {
			parseOpts = append(parseOpts, oui.WithTools(tools))
			sessionTools = tools
		}
		parseOpts = append(parseOpts, traceOptList...)
		parser = oui.NewParser(lib, parseOpts...)
	}

	if *interactive {
		sess := oui.NewSession(lib, string(src), sessionTools)
		if err := sess.RunInteractive(os.Stdout, os.Stdin, renderer.Width, useColor); err != nil {
			fmt.Fprintln(os.Stderr, "go-lang:", err)
			os.Exit(1)
		}
		exitWithSummary(sess.Result(), len(src), *inspect, *htmlPath, *jsonOut)
		return
	}

	if *once {
		result := oui.Parse(string(src), lib, parseOpts...)
		restore := console.EnableOutput(os.Stdout)
		fmt.Println(renderer.Render(result))
		restore()
		exitWithSummary(result, len(src), *inspect, *htmlPath, *jsonOut)
		return
	}

	if *tour {
		result := oui.Parse(string(src), lib, parseOpts...)
		runTour(os.Stdout, result, renderer, 900*time.Millisecond)
		exitWithSummary(result, len(src), *inspect, *htmlPath, *jsonOut)
		return
	}

	// Animated streaming: feed the source in small chunks so components
	// appear the moment their statement completes, like a live LLM
	// stream driving a OpenUI renderer. Partial programs render what
	// they have so far (the engine auto-closes open brackets).
	runes := []rune(string(src))
	const step = 6
	for i := 0; i < len(runes); i += step {
		j := i + step
		if j > len(runes) {
			j = len(runes)
		}
		feed(string(runes[i:j]))
		if recording == nil && *delay > 0 {
			time.Sleep(time.Duration(*delay) * time.Millisecond)
		}
	}
	finish()
}

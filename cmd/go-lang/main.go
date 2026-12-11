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
	fmt.Fprint(w, b.String())
}

func draw(result *oui.Result, r *oui.Renderer) {
	drawFrame(os.Stdout, strings.Split(r.Render(result), "\n"))
}

func summary(result *oui.Result, bytes int) int {
	stmts := 0
	var errs []oui.Error
	if result != nil {
		stmts = result.Statements
		errs = result.Errors
	}
	fmt.Printf("[go-lang] %d statements, %d bytes, %d parse errors\n", stmts, bytes, len(errs))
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
		file        = flag.String("file", "", "OpenUI Lang source file")
		demo        = flag.String("demo", "", "built-in demo: signup (default), dashboard or repos")
		stdin       = flag.Bool("stdin", false, "stream-render from stdin")
		once        = flag.Bool("once", false, "render one static frame (no animation)")
		width       = flag.Int("width", 0, "terminal width in columns (0 = auto: COLUMNS env or 72)")
		noColor     = flag.Bool("no-color", false, "disable ANSI colors")
		delay       = flag.Int("delay-ms", 18, "delay between streamed chunks (animated mode)")
		inspect     = flag.Bool("inspect", false, "print parse inspection after rendering")
		listDemos   = flag.Bool("list", false, "list built-in demos and example files")
		maxLines    = flag.Int("max-lines", 0, "truncate rendered output to N lines (0 = unlimited)")
		colorForce  = flag.Bool("color", false, "force color even when NO_COLOR is set or TERM=dumb")
		tour        = flag.Bool("tour", false, "cycle focus through interactive elements (accessibility tour)")
		htmlPath    = flag.String("html", "", "write standalone HTML rendering to path (or - for stdout)")
		jsonOut     = flag.Bool("json", false, "print the result as JSON after rendering")
		liveURL     = flag.String("live", "", "fetch live JSON from URL for every Query tool in the source (stdlib HTTP, no API key)")
		toolsFlag   = flag.Bool("tools", false, "register built-in live tools (github_repos, open_meteo, xkcd_latest)")
		sseURL      = flag.String("sse", "", "stream an OpenUI program from an SSE endpoint URL (gateway-style), rendering as it arrives")
		interactive = flag.Bool("ui", false, "interactive full-screen mode: focus cycling, typing into inputs, button activation, mouse clicks")
		traceFlag   = flag.Bool("trace", false, "write per-chunk parser diagnostics (statements, root, errors+hints) to stderr while streaming")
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
	renderer := oui.NewRenderer(resolveWidth(*width, visited["width"], os.Getenv("COLUMNS")), colorEnabled(*noColor, *colorForce), oui.WithMaxLines(*maxLines))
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
	if *stdin {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		bytes := 0
		var prevRoot *oui.Element
		var result *oui.Result
		for scanner.Scan() {
			line := scanner.Text() + "\n"
			bytes += len(line)
			result = parser.Feed(line)
			if result.Root != nil && result.Root != prevRoot {
				draw(result, renderer)
				prevRoot = result.Root
			}
		}
		result = parser.Finish()
		if result.Root != nil && result.Root != prevRoot {
			draw(result, renderer)
		}
		exitWithSummary(result, bytes, *inspect, *htmlPath, *jsonOut)
		return
	}

	if *sseURL != "" {
		body, err := oui.OpenSSE(*sseURL)
		if err != nil {
			fmt.Fprintln(os.Stderr, "go-lang:", err)
			os.Exit(2)
		}
		bytes := 0
		var prevRoot *oui.Element
		var result *oui.Result
		err = oui.PipeSSE(body, func(text string) {
			bytes += len(text)
			result = parser.Feed(text)
			if result.Root != nil && result.Root != prevRoot {
				draw(result, renderer)
				prevRoot = result.Root
			}
		})
		body.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, "go-lang: sse:", err)
			os.Exit(1)
		}
		result = parser.Finish()
		if result.Root != nil && result.Root != prevRoot {
			draw(result, renderer)
		}
		exitWithSummary(result, bytes, *inspect, *htmlPath, *jsonOut)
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
	case strings.EqualFold(*demo, "repos"):
		src = oui.ReposExample
	case strings.EqualFold(*demo, "live"):
		src = oui.LiveExample
	case strings.EqualFold(*demo, "liveboard"):
		src = oui.LiveboardExample
	case strings.EqualFold(*demo, "gallery"):
		src = oui.GalleryExample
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
		if err := sess.RunInteractive(os.Stdout, os.Stdin, renderer.Width, colorEnabled(*noColor, *colorForce)); err != nil {
			fmt.Fprintln(os.Stderr, "go-lang:", err)
			os.Exit(1)
		}
		exitWithSummary(sess.Result(), len(src), *inspect, *htmlPath, *jsonOut)
		return
	}

	if *once {
		result := oui.Parse(string(src), lib, parseOpts...)
		fmt.Println(renderer.Render(result))
		exitWithSummary(result, len(src), *inspect, *htmlPath, *jsonOut)
		return
	}

	if *tour {
		result := oui.Parse(string(src), lib, parseOpts...)
		focusables := oui.Focusables(result.Root)
		if len(focusables) == 0 {
			fmt.Println("no focusable elements")
			exitWithSummary(result, len(src), *inspect, *htmlPath, *jsonOut)
			return
		}
		for i, info := range focusables {
			renderer.FocusIndex = i
			tourLines := append(strings.Split(renderer.Render(result), "\n"), "", fmt.Sprintf("> tour %d/%d: %s %s", i+1, len(focusables), info.Type, info.Label))
			drawFrame(os.Stdout, tourLines)
			time.Sleep(900 * time.Millisecond)
		}
		renderer.FocusIndex = -1
		draw(result, renderer)
		exitWithSummary(result, len(src), *inspect, *htmlPath, *jsonOut)
		return
	}

	// Animated streaming: feed the source in small chunks so components
	// appear the moment their statement completes, like a live LLM
	// stream driving a OpenUI renderer. Partial programs render what
	// they have so far (the engine auto-closes open brackets).
	runes := []rune(string(src))
	const step = 6
	var result *oui.Result
	for i := 0; i < len(runes); i += step {
		j := i + step
		if j > len(runes) {
			j = len(runes)
		}
		result = parser.Feed(string(runes[i:j]))
		if result.Root != nil {
			draw(result, renderer)
		}
		if *delay > 0 {
			time.Sleep(time.Duration(*delay) * time.Millisecond)
		}
	}
	result = parser.Finish()
	draw(result, renderer)
	exitWithSummary(result, len(src), *inspect, *htmlPath, *jsonOut)
}

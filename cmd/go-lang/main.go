// Command go-lang renders a streaming OpenUI Lang source as terminal UI.
//
// Modes:
//
//	go run ./cmd/go-lang                  animated streaming demo (sign-up form)
//	go run ./cmd/go-lang -demo dashboard  animated streaming demo (dashboard)
//	go run ./cmd/go-lang -file f.lang     stream-render a file
//	go run ./cmd/go-lang -stdin           render lines arriving on stdin, live
//	go run ./cmd/go-lang -once -file f    render a single static frame
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	oui "github.com/Markgatcha/go-lang"
)

func draw(p *oui.Parser, r *oui.Renderer) {
	fmt.Print("\033[H\033[2J")
	fmt.Println(r.RenderParser(p))
}

func summary(p *oui.Parser) int {
	stmts, bytes, nerrs := p.Stats()
	fmt.Printf("[go-lang] %d statements, %d bytes, %d parse errors\n", stmts, bytes, nerrs)
	for _, e := range p.Errors() {
		fmt.Fprintln(os.Stderr, "parse error:", e)
	}
	if nerrs > 0 {
		return 1
	}
	return 0
}

func main() {
	var (
		file       = flag.String("file", "", "OpenUI Lang source file")
		demo       = flag.String("demo", "", "built-in demo: signup (default) or dashboard")
		stdin      = flag.Bool("stdin", false, "stream-render from stdin")
		once       = flag.Bool("once", false, "render one static frame (no animation)")
		width      = flag.Int("width", 0, "terminal width in columns (0 = auto: COLUMNS env or 72)")
		noColor    = flag.Bool("no-color", false, "disable ANSI colors")
		delay      = flag.Int("delay-ms", 18, "delay between streamed chunks (animated mode)")
		inspect    = flag.Bool("inspect", false, "print parse inspection after rendering")
		listDemos  = flag.Bool("list", false, "list built-in demos and example files")
		maxLines   = flag.Int("max-lines", 0, "truncate rendered output to N lines (0 = unlimited)")
		colorForce = flag.Bool("color", false, "force color even when NO_COLOR is set or TERM=dumb")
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
	if *listDemos {
		writeDemos(os.Stdout)
		return
	}

	visited := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	renderer := oui.NewRenderer(resolveWidth(*width, visited["width"], os.Getenv("COLUMNS")), colorEnabled(*noColor, *colorForce), oui.WithMaxLines(*maxLines))
	parser := oui.NewParser()

	if *stdin {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			if changed := parser.Feed(scanner.Text() + "\n"); len(changed) > 0 {
				draw(parser, renderer)
			}
		}
		if changed := parser.Finish(); len(changed) > 0 {
			draw(parser, renderer)
		}
		exitWithSummary(parser, *inspect)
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
	case strings.EqualFold(*demo, "signup"), *demo == "":
		src = oui.SignupExample
	default:
		fmt.Fprintf(os.Stderr, "go-lang: unknown demo %q (try -list)\n", *demo)
		os.Exit(2)
	}

	if *once {
		parser.Feed(string(src))
		parser.Finish()
		fmt.Println(renderer.RenderParser(parser))
		exitWithSummary(parser, *inspect)
	}

	// Animated streaming: feed the source in small chunks so component
	// statements appear the moment their line completes, like a live LLM
	// stream driving a OpenUI renderer.
	runes := []rune(string(src))
	const step = 6
	for i := 0; i < len(runes); i += step {
		j := i + step
		if j > len(runes) {
			j = len(runes)
		}
		if changed := parser.Feed(string(runes[i:j])); len(changed) > 0 {
			draw(parser, renderer)
		}
		if *delay > 0 {
			time.Sleep(time.Duration(*delay) * time.Millisecond)
		}
	}
	if changed := parser.Finish(); len(changed) > 0 {
		draw(parser, renderer)
	}
	exitWithSummary(parser, *inspect)
}

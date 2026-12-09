# Go Lang - an OpenUI renderer for Go

Go Lang makes OpenUI render somewhere it does not run yet: your terminal.

It reads a streaming OpenUI Lang program (the line-oriented expression
language an LLM emits, for example root = Stack([title, form])), builds the
component tree statement by statement as the stream arrives, and draws it
as native terminal UI - cards, forms, inputs, selects, buttons, tabs,
tables, and bar charts - updating live while the answer is still streaming.

Built for Burn The Chat (OpenUI Buildathon), Track 1: Renderer.

## Quickstart

You need Go 1.27 or newer (the current stable Go line). There are no other dependencies.

The demo honors NO_COLOR and TERM=dumb, and auto-detects its width
from COLUMNS when -width is not given.

    # animated streaming demo: a sign-up form appears line by line
    go run ./cmd/go-lang

    # dashboard demo with tabs, a table, and a bar chart
    go run ./cmd/go-lang -demo dashboard

    # reactive pattern from the OpenUI docs: $variables, Query fallback,
    # @Filter/@Sort/@Count, ternary empty state, sorted table
    go run ./cmd/go-lang -demo repos

    # render a file once (static frame)
    go run ./cmd/go-lang -once -file examples/dashboard.lang

    # render a live stream from stdin, line by line as it arrives
    go run ./cmd/go-lang -stdin -width 96

Build a binary:

    go build -o go-lang ./cmd/go-lang

## How it works

1. Stream parser (lang.go)
   - Incremental: feed any chunk sizes, including one byte at a time.
     Partial lines and split tokens are buffered until complete.
   - Statements are name = Expression. Expressions cover component
     calls, strings, numbers, booleans, null, arrays, objects,
     references, and actions such as @ToAssistant("...").
   - Forward references are allowed; references resolve against all
     assignments received so far. While streaming, unresolved
     references inside arrays are omitted (per the OpenUI Lang spec)
     instead of showing placeholder noise; missing direct values
     render empty.
   - Reactive state: a statement whose name starts with $ declares a
     variable with a default (for example $days = "7"). Any expression
     can read it, and Parser.SetVariable re-evaluates every reader,
     mirroring the reference renderer's two-way input binding.
   - Expressions: operators (+, -, *, /, %, ==, !=, <, <=, >, >=, &&,
     ||, !), ternaries (cond ? a : b), member access (sorted.name
     plucks a column), and indexing (rows[0]) are evaluated at render
     time, including string concatenation ("Showing " + $days).
   - Builtins: @Count, @Sum, @Avg, @Min, @Max, @First, @Last, @Filter,
     @Sort, @Round, @Abs, @Floor, @Ceil, and @Each (row templates such
     as @Each(rows, "t", Tag(t.priority, ...))) run at render time.
     Query(...) and Mutation(...) evaluate to their declared fallback
     when no host tool provider is configured, so data-driven patterns
     render out of the box.
   - Reliability: a malformed line is recorded and skipped, so one bad
     statement never blocks the rest of the stream.

2. Resolver (lang.go)
   - Deep-resolves the root expression (the root assignment, or the
     first component-calling statement) into a plain component tree.
   - Reference cycles are cut at a depth limit.

3. Terminal renderer (render.go)
   - Stack and Card handle vertical and horizontal layout with gaps.
   - TextContent wraps text with size styles (small, large, heavy).
   - Form and FormControl render labels, hints, and fields.
   - Input renders an editable-looking field (passwords are masked);
     Select renders a dropdown field plus its options.
   - Button and Buttons render focusable buttons in a row or column;
     the first button is shown focused.
   - Tabs render a trigger bar with the first tab active.
   - Table renders Col(label, data, type) columns with numeric
     right-alignment (row-major arrays are also accepted).
   - BarChart renders scaled bar rows from labels plus a number array,
     per-series arrays, or {label, data} objects.
   - CardHeader (title + subtitle), Metric (KPI value, label, and trend),
     Callout (info/success/warning/error), Tag pills, and Modal
     (renders only when its visibility argument is truthy).
   - LineChart plots series as an ASCII line plot with axis labels;
     BarChart renders scaled bars. Both accept a plain number array,
     per-series arrays, or {label, data} objects.
   - Slider, CheckBoxGroup, RadioGroup, and SwitchGroup (with
     CheckBoxItem/RadioItem/SwitchItem rows) render selected state.
   - Image, CodeBlock, ListBlock/ListItem, Steps, Skeleton loading
     bars, Label, IconText, and InlineHeader.
   - Divider and Separator render a rule; Spacer renders blank space.
   - Unknown components fall back to a labelled generic rendering of
     their arguments, so new Lang components degrade gracefully.

The parser core is renderer-agnostic: the same resolved tree can later
target other surfaces (for example Unity UI Toolkit in C#, or HTML).

## Library use

    import oui "github.com/markiegatcha2/go-lang"

    p := oui.NewParser()
    p.Feed(chunk)              // call as stream chunks arrive
    frame := oui.NewRenderer(80, true).RenderParser(p)
    p.SetVariable("days", "30")    // re-evaluates every $days reader

## Performance

Rendering stays fast while a stream is live: the parser caches the
resolved tree per assignment version (a frame only re-resolves when a
new statement lands), visible-width measurement scans bytes instead of
decoding runes, and word wrap avoids repeated rune conversions.
Checked-in benchmarks guard the hot paths:

    go test -bench . -run '^

    go test ./...
    go vet ./...
    go run ./cmd/go-lang -demo dashboard -no-color

## Roadmap

- Raw-terminal interaction: arrow-key focus movement, typing into
  Input and Select fields, Enter on buttons dispatching @ToAssistant.
- Scrolling for content taller than the terminal, and mouse support.
- A second target using the same AST (HTML export; Unity C# port).
- Host tool providers for Query/Mutation (today they render their fallback).

## Links

- OpenUI Lang syntax: https://www.openui.com/docs/openui-lang/syntax
- OpenUI: https://www.openui.com
- Burn The Chat: https://www.burnthechat.com


## Development

    go test ./...
    go vet ./...
    go run ./cmd/go-lang -demo dashboard -no-color

## Roadmap

- Raw-terminal interaction: arrow-key focus movement, typing into
  Input and Select fields, Enter on buttons dispatching @ToAssistant.
- Scrolling for content taller than the terminal, and mouse support.
- A second target using the same AST (HTML export; Unity C# port).

## Links

- OpenUI Lang syntax: https://www.openui.com/docs/openui-lang/syntax
- OpenUI: https://www.openui.com
- Burn The Chat: https://www.burnthechat.com

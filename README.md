# Go Lang - an OpenUI renderer for Go terminals

Go Lang makes OpenUI render somewhere it does not run yet: your terminal.

It reads a streaming OpenUI Lang program (the line-oriented language an
LLM emits), builds the component tree statement by statement as the stream
arrives, and draws it as native terminal UI - cards, forms, KPIs, tables,
charts, tabs, and buttons - updating live while the answer streams.

↓ streamed into the terminal, live ↓

![demo](docs/demo.gif)

▶ [Watch the 4K demo](https://x.com/hitvdrs_rblx/status/2131507802333990995) · [Liveboard demo](docs/ARCHITECTURE.md)

```text
root = Stack([title, chart])
title = TextContent("Launch week")
chart = BarChart(["Mon", "Tue"], [Series("Signups", [42, 67])])
```

Built for Burn The Chat (OpenUI Buildathon), Track 1: Renderer.

**59/59** upstream Level-1 conformance fixtures · **12/12** Level-2 interaction cases · **87 components (all 82 upstream standard)** · **zero dependencies** (Go standard library only) · single binary · terminal, HTML, and JSON output

[![CI](https://img.shields.io/github/actions/workflow/status/Markgatcha/go-lang/ci.yml?style=flat-square)](https://github.com/Markgatcha/go-lang/actions/workflows/ci.yml) [![Go](https://img.shields.io/badge/Go-1.27+-blue.svg?style=flat-square)](go.mod) [![Zero dependencies](https://img.shields.io/badge/dependencies-zero-brightgreen.svg?style=flat-square)]() [![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square)](LICENSE)

## Quickstart

You need Go 1.27 or newer. There are no other dependencies.

```bash
go run ./cmd/go-lang
```

That plays a sign-up form streaming in, line by line. Or install the
command:

```bash
go install github.com/Markgatcha/go-lang/cmd/go-lang@latest
```

### Try it in 30 seconds

Run any of these offline. Press **Tab** to move between controls, **Enter**
to press a button, and **Esc** to quit.

```bash
go run ./cmd/go-lang -demo nightline -ui
go run ./cmd/go-lang -demo capacity -ui
go run ./cmd/go-lang -demo transit -ui
go run ./cmd/go-lang -demo incident -ui
go run ./cmd/go-lang -demo lander -ui
go run ./cmd/go-lang -list
```

| Demo | Try this |
| --- | --- |
| [Nightline](examples/nightline.lang) | Plan an overnight train trip. Press Tab, then Down to upgrade from a berth to a private cabin. Change the passenger count and add breakfast to see the fare update. |
| [Capacity Lab](examples/capacity.lang) | Press Right to add a worker. Trigger a traffic spike, then match demand and check the hourly budget. |
| [Central Departures](examples/transit.lang) | Type `Bay`, press Tab, then Down to sort by fare. Clear filters to bring back all six trains. |
| [On Call](examples/incident.lang) | Scale the service or roll back a release. Verify recovery, then choose Prepare summary. Quit to see the local `@ToAssistant` event message. |
| [Lunar Descent](examples/lander.lang) | Choose Coast or Burn each turn. Land at 4 m/s or slower with only three burns. |

### Dashboards and component gallery

```bash
go run ./cmd/go-lang -demo solar -ui          # switch forecasts with Tab and Enter
go run ./cmd/go-lang -demo dashboard -ui      # switch dashboard tabs with Left and Right
go run ./cmd/go-lang -demo liveboard -tools   # every built-in live tool in one program
go run ./cmd/go-lang -demo gallery            # every terminal-library component
go run ./cmd/go-lang -demo showcase           # bordered cards, palette charts, code, table
```


### Share a stream as an offline replay

```bash
go run ./cmd/go-lang -demo solar -width 52 -color -replay solar.html
```

Open `solar.html` in a browser and press **Replay**. Watch the forecast
fill in as the readings arrive. Click a source line to jump to its frame,
drag the timeline, or use the arrow keys to inspect individual chunks.
The player shows the terminal output, unresolved references and parser
hints at each step. It opens on the finished frame.

Record a `-demo`, `-file`, `-stdin` or `-sse` stream. Each replay includes
the source and rendered output, including any displayed tool data.
Playback runs entirely offline at a fixed pace. Use `-delay-ms` to set
the interval per chunk (45 ms by default, 450 ms for stdin lines) or
change speed in the player. Use `-replay -` for HTML on stdout.
Recordings are limited to 20,000 frames including finalization and
24 MiB of frame data. For tall screens, `-max-lines` reduces output size.

### More demos

```bash
go run ./cmd/go-lang -demo repos       # reactive $variables + @Filter/@Sort table
go run ./cmd/go-lang -demo live -live https://api.github.com/users/Markgatcha/repos  # live Query over stdlib HTTP
go run ./cmd/go-lang -once -file examples/dashboard.lang
cat examples/signup.lang | go run ./cmd/go-lang -stdin
```

What the reactive demo prints (`-once`, trimmed):

```text
Repositories
Live from Query with reactive filter and sort

Search                               Sort by
[ Filter repos...                 ]  [ stars ▾                         ]
                                       ▸ Stars
                                       ◦ Forks
                                       ◦ Recent

Name      │ Stars │ Forks
──────────┼───────┼──────
go-lang   │  9500 │   720
openui    │  4200 │   310
```

On Windows PowerShell, replace the last line with
`Get-Content examples/signup.lang | go run ./cmd/go-lang -stdin`.

The demo honors `NO_COLOR`, `CLICOLOR=0`, and `TERM=dumb` (override with
`-color`; disable anytime with `-no-color`), and auto-detects width from
`COLUMNS` when `-width` is not given. Run `go run ./cmd/go-lang -h` for flags.

## Color & themes

Color is hand-rolled with zero dependencies: the renderer detects your
terminal's color profile from the environment (`DetectColorProfile()`) and
downsamples a small built-in hex palette to whatever it supports -
truecolor (24-bit), 256-color, or 16-color ANSI. Detection follows the
usual conventions: `COLORTERM=truecolor`/`24bit` and terminals such as
Ghostty, Kitty, and WezTerm get truecolor, a `TERM` containing
`256color` gets 256 colors, and everything else falls back to 16 colors.

The CLI honors `NO_COLOR` (any value, including empty), `CLICOLOR=0`, and
`TERM=dumb` by disabling color; `-no-color` disables it explicitly and
`-color` forces color back on. Palette entries such as `accent`
(`#7AA2F7`), `success` (`#9ECE6A`), `warning` (`#E0AF68`), and `border`
(`#3B4261`) are exposed for reuse, and charts draw their series from the
same palette. Cards can opt into a framed look with the `border` prop
(`border="rounded"`, `"normal"`, or `"double"`) plus extra inner
horizontal padding via `padding`; without `border`, card output is
unchanged. Try it all in one program with
`go run ./cmd/go-lang -demo showcase`.

## How it compares

| | Go Lang (this repo) | [openui-go](https://github.com/Nirikshak01/openui-go) | [openui-solid](https://github.com/MandalorianBatman/openui-solid) |
| --- | --- | --- | --- |
| Dependencies | Zero external dependencies (Go standard library only) | External Go modules (Bubble Tea, Lip Gloss, and others) | Node 22.12+ and pnpm; built on `@openuidev/lang-core` |
| Conformance | 59/59 Level-1 fixtures, 12/12 Level-2 cases (`testdata/conformance/1.0`) | No conformance claim in its README | Runs upstream 1.0 fixtures through its `<Renderer>` (153 tests total, per its README) |
| Components | 87 (all 82 upstream standard) | Listed by category; no upstream-standard total stated | All 82 standard components |
| Outputs | Terminal, standalone HTML (`-html`), offline stream replay (`-replay`), canonical JSON (`-json`) | Terminal TUI (Bubble Tea alt-screen) | Browser DOM (Solid components) |
| Install | `go install github.com/Markgatcha/go-lang/cmd/go-lang@latest` | `git clone` + `go build ./cmd/openui-go` | `git clone` + `pnpm install` + `pnpm dev` (packages not on npm yet) |

## Why Lang

OpenUI Lang is line-oriented, token-efficient, and streaming-first
(by design; see the benchmarks link below): a model emits one
statement per line and renderers draw each component the moment its
line completes. Go Lang is built for exactly that flow - incremental
parsing with a boundary prescan, reactive $state without another
model call, and incremental merges so follow-up turns send patches,
not whole programs. Measured here: changing the dashboard header is a 115-byte patch
instead of re-sending the full 1,428-byte program (92% fewer bytes
for that edit).

## Features

| Area | Components |
| --- | --- |
| Layout | `Stack`, `Card`, `CardHeader`, `Header`, `Modal`, `Divider`/`Separator`, `Spacer` |
| Text | `TextContent`, `Text`, `BoldText`, `TextCallout`, `MarkDownRenderer`, `Label`, `IconText`, `Icon`, `InlineHeader`, `CodeBlock` |
| Forms | `Form`, `FormControl`, `Input`, `TextArea`, `Select`/`SelectItem`, `Slider`, `CheckBoxGroup`, `RadioGroup`, `SwitchGroup` (+ `CheckBoxItem`/`RadioItem`/`SwitchItem` rows), `Chips`/`ChipItem`, `DatePicker`, `IconButton`, `OptionCards`/`OptionCard` |
| Data | `Table`/`Col`, `EditableTable`, `BarChart`, `HorizontalBarChart`, `LineChart`, `AreaChart`, `PieChart`, `SingleStackedBarChart`, `RadarChart`, `RadialChart`, `ScatterChart`/`ScatterSeries`, `Metric`, `MetricIndicatorInline`, `MetricIndicatorWithStrikethrough`, `Series`/`Slice`/`Point` (chart helpers) |
| Feedback | `Callout`, `Tag`, `Skeleton` |
| Interactive | `Button`/`Buttons`, `Tabs`/`TabItem` |
| Media & lists | `Image`, `ImageBlock`, `ImageGallery`, `ImageText`, `ImageTextLarge` (truecolor half-block rendering for local/HTTP PNG/JPEG/GIF, alt-text fallback), `ListBlock`/`ListItem`, `Steps`/`StepsItem` |
| Sections | `Accordion`/`AccordionItem`, `Carousel`, `TagBlock` |
| Cards | `SnippetCardBlock`/`SnippetCardItem`, `OverviewCardBlock`/`OverviewCardItem`, `ContextCardBlock`/`ContextCardItem`, `CompositeCardBlock`/`CompositeCardItem`, `VisualCardBlock`/`VisualCardItem`, `EntityList` |

Language support:

- Reactive state: `$variables` with declared defaults, read anywhere
  (`"Showing " + $days + " days"`). `Parser.SetState` re-evaluates
  every reader, like the reference renderer's two-way binding.
- Expressions: operators (`+ - * / % == != < <= > >= && || !`),
  ternaries, member access (`sorted.name` plucks a column), indexing.
- Builtins: `@Count @Sum @Avg @Min @Max @First @Last @Filter @Sort
  @Round @Abs @Floor @Ceil @Each`, evaluated at render time.
- `Query(...)`/`Mutation(...)` evaluate to their declared fallback
  unless a tool provider is registered (see Library usage).
- Streaming: feed any chunk sizes; partial statements buffer, and
  unresolved references inside arrays are omitted while streaming
  (per the OpenUI Lang spec).
- Conformance: passes all 59 vendored upstream level-1 fixtures and
  all 12 level-2 interaction cases (testdata/conformance/1.0) - see
  conformance_test.go and interactions_test.go.
- Interactions: `NewSession` runs clicks and typing against a live
  program - `@Set`/`@Reset` mutate state, `@Run` invokes registered
  tools (stopping the plan when a tool is missing), and
  `@ToAssistant`/`@OpenUrl`/custom actions surface as host events.
- Live data: `HTTPTool(url)` executes any Query tool over plain
  HTTP with the standard library - no API key, no dependencies;
  failures fall back to the program's declared defaults.

## Library usage

```go
import golang "github.com/Markgatcha/go-lang"

lib := golang.TerminalLibrary()
p := golang.NewParser(lib, golang.WithState(map[string]any{"$days": "30"}))
chunks := []string{"root = Stack([title])\n", "title = TextContent(\"Hi\")\n"} // from your LLM stream
for _, chunk := range chunks {
    result := p.Feed(chunk) // evaluated snapshot: root element tree, state, queries, errors
    fmt.Println(golang.NewRenderer(80, true).Render(result))
}
p.SetState("days", "90") // user picked 90 days: every reader updates

merged := golang.MergeStatements(previousProgram, patchProgram)
msg := golang.ParseMessage(storedMessage) // OpenUI 1.0 message protocol
parser := golang.NewParserFromMessage(storedMessage, lib)
result := parser.Finish() // root element, state, queries (host tools), errors
```

## API at a glance

| Symbol | Purpose |
| --- | --- |
| `Parse` / `NewParser(opts...)` | One-shot or streaming parser (options: tools, initial state, on-change) |
| `Feed` / `FeedBytes` / `Finish` / `Close` | Stream lifecycle |
| `SetState` / `Session.State()` | Reactive $state; readers re-evaluate on update |
| `Result` | Parse snapshots (root, errors, unresolved/orphans, incomplete, $state, queries) |
| `Session` (`Click`/`Type`/`Events`) | Interactions; `@ToAssistant`/`@OpenUrl`/custom actions surface as host events |
| `MergeStatements` | Incremental patch merging by statement name |
| `ParseMessage` / `NewParserFromMessage` | OpenUI 1.0 stored-message protocol |
| `SupportedComponents` / `SystemPrompt` | Library spec and prompt generation |
| `NewRenderer(w, color, opts...)` / `RenderTo` | Terminal rendering (WithMaxLines truncates) |
| `Object.All()` | Range-over-func iterator over object entries, in key order |

## Surfaces

The same evaluated tree renders to the terminal by default, to
standalone HTML with `-html out.html` (or `-html -` for stdout), and to
canonical JSON with `-json` for inspect/devtools hosts. `-tour` cycles
focus through interactive widgets (inputs, selects, buttons, sliders,
option groups) with a persistent focus highlight. `-ui` goes further: a
full-screen interactive mode (alt-screen, raw terminal input, mouse clicks)
where you type into bound inputs, cycle selects, and activate buttons.
Left and Right move sliders in 5% steps. Bind a slider to a numeric
`$variable` to update charts and other controls as you move it.

Use Left and Right on `Tabs` to switch panels. Pass a second argument
like `Tabs([tickets, journey], $page)` to bind the active tab by value.
The keyboard skips controls in hidden panels. Click a tab or option
directly, or move with the arrows and toggle with Space or Enter.
Radio groups and single-choice chips and option cards select on movement.
Checkboxes, switches and multiple-choice groups hold arrays of values.
Bind the third argument of `CheckBoxGroup`, `RadioGroup` or `SwitchGroup`,
or the fifth argument of `Chips` or `OptionCards`. The HTML export captures
the active panel and bound selections at export time.

Linux, macOS and Windows terminals accept individual keystrokes.
Page Up, Page Down and the mouse wheel scroll tall views.
Hosts can read events through the same `Session` API (`Click`/`Type`/`Events`).
`-sse <url>` streams a program from any SSE gateway endpoint into the
renderer as it arrives, and `-tools` registers the built-in zero-key live
tools (`github_repos`, `open_meteo`, `xkcd_latest`).

## How it works

```text
stream chunks -> Parser -> Evaluator -> Result -> Renderer -> terminal
                 |            |           |
                 |            |           +- Stack/Card layout, widgets, ANSI color
                 |            |              (named props, bindings resolved)
                 |            +- library validation/coercion, $state,
                 |               @builtins, Query/Mutation collection
                 +- prepare (fences/comments) -> lexer -> statements
                    (pending tail auto-closed, like the spec)
```

## Performance

Checked-in benchmarks (`go test -run BENCHNONE -bench . -benchmem`, i5-13420H):

- Parse signup (whole feed): ~220µs/op; render: ~28µs/op
- Feed byte-by-byte: ~40ms/op - by design each Feed re-evaluates the
  prepared program (spec streaming semantics with auto-closed partial
  statements), so feed LLM-sized chunks for best throughput
- Render dashboard: ~89µs/op; render repos table: ~30µs/op
- MergeStatements (dashboard + patch): ~150µs/op; ParseMessage: ~7µs/op

Pathological inputs (deep nesting, 20k-term concatenation chains,
100KB strings) stay under ~60ms each (see robustness_test.go).

Feed LLM-sized chunks for best throughput: byte-at-a-time feeding is
supported and correct, but re-attempts the partial statement per byte.

## Debugging

When a program renders wrong, start with `-inspect` (errors with
hints, unresolved/orphan names, queries, state, tree outline),
`-trace` (per-chunk diagnostics on stderr while streaming), and
`-json` (canonical result for scripts). In Go, `WithTrace(os.Stderr)`
gives the same trace, and every `Error` carries a fix-it `Hint`.
Full playbook: [docs/DEBUGGING.md](docs/DEBUGGING.md) · How the
engine is put together: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)

## Development

```bash
gofmt -w .
go vet ./...
go test ./...                                    # unit tests + runnable examples
go test -run BENCHNONE -bench . -benchmem -benchtime 200x .
```

CI runs format/vet/test on Linux and Windows (see `.github/workflows/ci.yml`).
See `CONTRIBUTING.md` before sending changes.

## Roadmap

- More built-in host tools.
- A Unity C# port of the terminal renderer (same AST; HTML export shipped).

## Links

- OpenUI Lang syntax: https://www.openui.com/docs/openui-lang/syntax
- OpenUI: https://www.openui.com
- Burn The Chat: https://www.burnthechat.com
- Demos and integrations: https://www.openui.com/demos / https://www.openui.com/integrations

## License

MIT - see `LICENSE`.

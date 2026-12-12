# Debugging guide

When a program renders wrong (or not at all), work through this list.
Every `Result` tells you what happened: `Errors` (with `Code`,
`Message`, `Component`, `Path`, `Statement`, `Severity`, `Source` and a
fix-it `Hint`), `Unresolved` (names nothing declared), `Orphans`
(declared but not reached from `root`), `Incomplete` (more text may
complete it), plus the evaluated `State` and the `Queries` the host
still owes. `Severity` is `"warning"` for an error that still leaves a
usable result (the `no-root` fallback) and `""` otherwise. `Source` is
`"parser"` for problems found while reading the program and `"runtime"`
for problems found when a value is computed (host tools/functions).
The same error found repeatedly during one evaluation (for example a
template re-run per item) is reported only once.

## The five commands

```bash
# What did the parser/evaluator make of this program?
go run ./cmd/go-lang -once -file prog.lang -inspect

# Same, as canonical JSON for scripts/devtools
go run ./cmd/go-lang -once -file prog.lang -json

# Watch a stream arrive chunk by chunk (trace goes to stderr)
go run ./cmd/go-lang -file prog.lang -trace

# Feed it exactly as your host does
cat prog.lang | go run ./cmd/go-lang -stdin -inspect

# In Go: trace every Feed, including every error and hint
p := golang.NewParser(lib, golang.WithTrace(os.Stderr))
```

`-inspect` prints statement/byte counts, `incomplete`, each error with
its statement and hint, unresolved names, orphans, queries (id + tool),
state values, and the root tree outline with statement ids (`#name`)
and an `(unknown)` mark on unknown components.

## Recipes: trace, inspect, JSON

### `-trace` (CLI) and `WithTrace` (Go)

Tracing is per `Feed`. Each evaluation writes one summary line to
stderr, then one line per error, plus unresolved/orphans lines when
there are any:

```text
[trace] feed +123B total=456B stmts=3 incomplete=false root=Stack errors=1
[trace] error code=missing-required stmt="root" comp=Metric msg=... hint=...
[trace] unresolved: titl
[trace] orphans: unusedCard
```

`root=-` means nothing renders yet; `incomplete=true` means the text
so far ended inside a string or a bracket. In Go, turn tracing on for
the exact chunking your host uses, then compare against a batch
`Parse(...)` of the same text — the `WithTrace` doc comment calls this
out as the first stop for streamed programs that render unexpectedly:

```go
p := golang.NewParser(lib, golang.WithTrace(os.Stderr))
res := p.Feed(chunk1)
res = p.Feed(chunk2) // a Result is a snapshot; the next Feed replaces it
res = p.Finish()
```

Use `os.Stderr` from the CLI (`-trace` wires exactly
`WithTrace(os.Stderr)`) so diagnostics never mix into rendered stdout.

### `-inspect` (CLI)

`-inspect` prints one report after rendering: statement and byte
counts, `incomplete`, every error (`code stmt=... component: message`
plus its `hint:` line when present), `unresolved:` and `orphans:`
lists, each query/mutation (`id=... tool=...`), the state map sorted
by name, and the root outline. It is the fastest way to answer "did
the parser see the statement I think it saw?" without adding logging.
Note the CLI summary line also exits `1` when the result has any
errors, `0` otherwise — a non-zero exit after an apparently fine
render usually means errors were recorded but a usable tree still
rendered (see `excess-args` and the `no-root` warning below).

### `Result.JSON()` (Go) and `-json` (CLI)

`Result.JSON()` renders the canonical inspect JSON and returns
`([]byte, error)`; a nil `*Result` yields `"null"`. Keys: `root`
(`{"type": ..., "props": {...}}` or `null`, with nested elements
summarised the same way, bindings as `{"$binding": name}` and action
plans as steps), `errors` (each with `code`, `message`, `component`,
`path`, `statementId`, `severity`, `source`, `hint` — note
`statementId`, not the struct field name `Statement`), `unresolved`,
`orphans`, `incomplete`, `statements`, `state` (the `StateMap()`
values), and `queries` (each with `id`, `tool`, `mutation`):

```go
res := golang.Parse(text, lib)
b, err := res.JSON()
if err != nil { /* handle */ }
os.WriteFile("result.json", b, 0o644)
```

The CLI `-json` flag prints the same `Result.JSON()` after rendering,
which makes it handy for diffing snapshots in shell pipelines
(`... -json | jq .errors`).

## Error codes

The complete set is defined in `errors.go` (language.md §8.3). Read
`Message` first — it names the field, the expected/actual types and,
for required props, the component signature — then apply `Hint`.

| Code | Meaning | Likely cause | Fix |
| --- | --- | --- | --- |
| `unknown-component` | `Unknown component "X" - not found in catalog or builtins` (the message appends the available list when known) | Typo in the component name, or the parser was built with the wrong (or a nil) library: a nil library accepts no components, so every call is unknown | Check the spelling; `Library.Prompt()` lists what exists; add the component to the library spec (`LoadLibrary` / `DefineComponent`) |
| `type-mismatch` | `field "path" expects <type> but got <type>` | A literal or computed value does not fit the prop's declared type/schema | Fix the value's type, or convert it — appending `+ ""` stringifies a number |
| `missing-required` | `missing required field "path" — signature: Comp(a*: string, ...)` | A required prop (marked `*` in the signature) was not passed at all | Pass it; `Hint` repeats the signature with required props starred |
| `null-required` | `required field "path" cannot be null — signature: ...` | A required prop was passed but evaluated to null — commonly an unresolved name, or an `@function` that evaluated to null | Declare the missing name, or stop passing null/unresolved values; provide a non-null value per the signature in the message |
| `excess-args` | `Comp takes N arg(s), got M (K excess dropped)` | More positional arguments than the signature declares; the extras are dropped and rendering continues with the declared ones | Remove the extra positional arguments |
| `unknown-function` | `Unknown function "@X": not a built-in or action step. The call evaluates to null` | `@X` is not a builtin, not defined in the library spec, and not registered with `WithFunctions` | Fix the `@` name, define it in the library spec, or register it with `WithFunctions`; watch for knock-on `null-required` errors where its result feeds a required prop |
| `inline-reserved` | `Comp() must be declared as a top-level statement, not used inline as a value` | A component call was used inline as a value (e.g. nested as another call's argument) | Declare it as a top-level statement and reference that name: `myVar = Comp(...)` |
| `query-cycle` | `Queries A, B read each other's results, so none of them can run first. They do not run` | Query arguments read each other's results, directly or transitively | Break the cycle: a query's arguments must not read a query that (transitively) reads it |
| `no-root` | Three shapes: `No root statement` (plus `...and no statement calls the root component X` when the library names one); `root does not evaluate to a component`; or the warning `No root statement. Rendering the first statement that calls the root component X` | No `root` statement was declared, `root` was bound to a non-component value, or nothing reachable calls the library's root component | Add a root statement, e.g. `root = Stack([...])`, referencing the components to render. The third shape has `Severity="warning"` and still renders the fallback statement |
| `runtime-error` | `@call failed at run time` for a failing host tool; `@call: <message>` when a run-time schema failure is re-stamped; `@call threw: <detail>` for a panicking host function | A registered tool/function panicked, or a library call whose arguments are only known at run time failed its schema. `HTTPTool` panics on HTTP/decode failures by design and lands here too | Check the `WithTools`/`WithFunctions` registration and the tool itself; queries fall back to their declared defaults, so identical fallback output is the symptom to match against this code. Trust `Code` over `Source` here: the Query-tool path reports through the generic `report()` helper, so `Source` can read `"parser"` even for this code |

`Result.Unresolved` lists names that were referenced but never
declared (typos are the usual cause). `Result.Orphans` lists
statements not reachable from `root` - harmless, but a sign the
wiring may be wrong.

## Symptom playbook

- **Blank / "(waiting for OpenUI Lang...)" render.** The renderer
  prints exactly that line when `Result.Root` is nil. Separate the
  cases with `-trace`/`-inspect`: `statements: 0` with
  `incomplete: true` means the text ended inside a string/bracket (or
  was empty — an empty program evaluates to an incomplete result with
  no statements) and more is still expected; `stmts` growing but
  `root=-` and `incomplete=false` means parsing finished and the
  problem is structural — look for `no-root` (missing, or `root` does
  not evaluate to a component). A parser built with a nil library
  makes every component `unknown-component`, which also leaves no
  renderable root. If instead you see the fallback first statement
  rendered, that is the `no-root` *warning* path, not a blank render.
- **Width overflow, odd wrapping, or text ending in `...`.** Width
  resolution, in order: an explicit `-width` flag wins, then the
  `COLUMNS` environment variable (only honoured when it parses to
  20–400), then a 72-column default; the renderer then clamps anything
  below 8 columns up to 8, so `-width 4` still renders at 8. In Go,
  `NewRenderer(width, color)`: `width <= 0` means 72, widths below 8
  clamp to 8. Long lines are truncated to the configured width with
  `...`; compare the effective width against your terminal before
  blaming the program. Tables and side-by-side blocks are laid out
  against that same width, so a too-narrow `COLUMNS` squeezes them
  first. Avoid double-width glyphs (some emoji/CJK) - they can skew
  column alignment.
- **Image shows `alt - src` text instead of a picture (or renders
  black/blocky).** This fallback is silent — no error is recorded.
  `Image` decoding only happens when rendering with color enabled and
  `src` is non-empty; `-no-color`, `NO_COLOR`, or `TERM=dumb` all
  produce the text line (`alt`, defaulting to `image`, plus
  ` - <src>`). Otherwise the usual culprits, in order: `src` is a
  missing local path (after stripping an optional `file://` prefix;
  relative paths resolve against the working directory), an `http(s)`
  URL that fails, times out (5s), or returns non-2xx, a file larger
  than the 8 MiB read cap (it is truncated and then fails to decode),
  or a format outside the stdlib PNG/JPEG/GIF decoders. Fully
  transparent pixels render as black, extreme aspect ratios are
  squeezed into at most 28 character rows, and the sixel/Kitty
  pixel paths require width >= 16 — below that you get half-blocks.
  An animated GIF in a one-shot render shows a single frame; the
  120ms playback ticker only runs in interactive mode.
- **A Query shows its fallback, not live data.** With no tool
  registered for its name, a `Query` evaluates to its declared
  default (or null) by design. (Do not confuse this with
  `unknown-function`, which is for `@Name(...)` *function* calls:
  an unregistered Query *tool* name yields no error at all, just the
  fallback.) `runtime-error` means the tool was registered but failed. With
  `-live`/`-tools`/`WithTools`, a `runtime-error` means the
  endpoint/tool failed (check the trace; `HTTPTool` panics on
  non-2xx responses and on JSON decode failures, and the engine's
  tool boundary recovers that as `runtime-error` plus fallback —
  note the reported message is the generic `@tool failed at run
  time`, so the underlying cause lives in your tool/endpoint, not
  in the error text). Results are cached
  per parser by tool name + arguments, so identical args never rerun
  the tool — a changed argument is what triggers a rerun. Also check
  the payload shape: a top-level JSON array is wrapped as
  `{"rows": [...]}`, and field names in the payload must match the
  program's member accesses, or data silently reads as missing.
  On the CLI, `-live` needs a `-demo` or `-file` source (it exits
  with an error if combined with `-stdin`) and registers only
  non-Mutation queries.
- **Interactive (`-ui`) mode hangs, won't quit, or ignores keys.**
  First rule out the modes that exit immediately instead: `-ui` with
  `-stdin` or `-sse`, and `-tour`/`-live` with `-stdin`, are rejected
  up front (exit code 2) — that is configuration, not a hang. A real
  `-ui` session runs until `q`, Esc, Ctrl-C, or end of input, except
  that `q` typed while an `Input`/`TextArea` is focused is text, not
  quit — move focus (Tab) or use Esc/Ctrl-C. On terminals without raw
  mode the loop is line-buffered, so keypresses may need Enter before
  anything reacts. If it is not `-ui` at all: plain file/demo mode
  animates the source a few runes at a time with a per-chunk delay
  (`-delay-ms`, default 18) and `-stdin`/`-sse` run until their
  stream ends — both look hung on large or slow inputs; use `-once`
  for a static frame. Content cut off at the bottom of `-ui` is the
  viewport: height comes from `LINES`, else 40 rows, minus the
  footer; scroll with PageUp/PageDown, Ctrl+U/Ctrl+D, or the mouse
  wheel. A `-tour` run that prints `no focusable elements` is
  telling you the root has nothing focusable, not hanging.
- **UI updates lag or flicker between chunks.** Streaming snapshots
  are provisional: unresolved array entries are omitted and the
  pending tail is auto-closed. Anything correct-looking only at
  `Finish` is expected; compare `parser.Finish()` with batch
  `Parse(...)` - they must agree (the property tests enforce this).
- **State does not update the UI.** Bound inputs need a bindable
  prop (`value` on `Input`/`Select`) passed a `$variable`;
  `Parser.SetState("name", v)` (the `$` is optional) re-evaluates
  every reader. Unbound inputs record form state for events but do
  not re-render themselves.
- **Byte-by-byte feeding is slow.** By design: every `Feed`
  re-evaluates the whole prepared program (spec streaming
  semantics). Feed token/line-sized chunks from real LLMs, not
  single bytes. See Performance in the README.
- **Merge looks wrong after an edit.** `MergeStatements` replaces
  by statement name, `null` deletes, and unreachable statements are
  garbage-collected only when a `root` exists. Inspect the merged
  text, then `-inspect` it.

## Reproducing in tests

```bash
go test -count=1 ./...                       # full suite
go test -run TestConformance -v .            # upstream fixtures (L1 + L2)
go test -run TestWithTrace -v .              # trace diagnostics
go test -run TestTearModelPrograms -v .      # 800 seeded model programs
go test -fuzz FuzzParseRender -fuzztime 30s .# random-input fuzzing
go test -coverprofile=cover.out . && go tool cover -func=cover.out
```

`FuzzModelPrograms` derives its program from the fuzz seed, so a
failing seed replays the exact generated program. The property
harness shrinks failures to a minimal program and prints it.
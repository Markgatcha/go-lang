# Debugging guide

When a program renders wrong (or not at all), work through this list.
Every `Result` tells you what happened: `Errors` (with `Code`,
`Statement`, `Component`, `Message` and a fix-it `Hint`),
`Unresolved` (names nothing declared), `Orphans` (declared but not
reached from `root`), `Incomplete` (more text may complete it), plus
the evaluated `State` and the `Queries` the host still owes.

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

`-inspect` prints statement/byte counts, each error with its
statement and hint, unresolved names, orphans, queries (id + tool),
state values, and the root tree outline with statement ids (`#name`).

## Error codes

| Code | Meaning | Fix |
| --- | --- | --- |
| `no-root` | No `root` statement and no statement calls the root component | Add `root = Stack([...])` referencing your components |
| `unknown-component` | Component not in the library spec | Check spelling; `lib.Prompt()` lists components; add via `DefineComponent`/`Extend` |
| `missing-required` | A required prop was not passed | Pass it positionally or by signature order; the message includes the signature |
| `null-required` | A required prop evaluated to null (often an unresolved name) | Declare the name, or stop passing null/unresolved values |
| `type-mismatch` | Value type does not fit the prop (incl. enum violations) | Convert the value (e.g. `+ ""` to stringify) or fix the literal |
| `excess-args` | More positional args than the signature declares (extras dropped) | Remove the extras |
| `unknown-function` | `@Name` is not a builtin, library function or action | Register it with `WithFunctions`, or fix the name |
| `inline-reserved` | A component call was used inline as a value | Declare it as a top-level statement and reference it |
| `query-cycle` | Queries read each other's results in a cycle | Break the dependency between query arguments |
| `runtime-error` | A host tool/function panicked or returned an error | Check `WithTools`/`WithFunctions` registration; the query falls back to its declared default |

`Result.Unresolved` lists names that were referenced but never
declared (typos are the usual cause). `Result.Orphans` lists
statements not reachable from `root` - harmless, but a sign the
wiring may be wrong.

## Symptom playbook

- **Blank / "waiting for OpenUI Lang..." render.** No `root` yet:
  either the stream has not reached a complete `root` statement
  (`Incomplete=true` in trace output), or `root` was never declared.
  Trace shows per-chunk statement counts.
- **UI updates lag or flicker between chunks.** Streaming snapshots
  are provisional: unresolved array entries are omitted and the
  pending tail is auto-closed. Anything correct-looking only at
  `Finish` is expected; compare `parser.Finish()` with batch
  `Parse(...)` - they must agree (the property tests enforce this).
- **A Query shows its fallback, not live data.** With no tool
  registered, `Query` evaluates to its declared default by design.
  With `-live`/`-tools`/`WithTools`, a `runtime-error` means the
  endpoint/tool failed (check trace). Results are cached per parser
  by tool+args, so a changed arg is what triggers a rerun.
- **State does not update the UI.** Bound inputs need a bindable
  prop (`value` on `Input`/`Select`) passed a `$variable`;
  `Parser.SetState("name", v)` (the `$` is optional) re-evaluates
  every reader. Unbound inputs record form state for events but do
  not re-render themselves.
- **Text is truncated or wraps oddly.** The renderer truncates to
  the configured width (`-width`, minimum 8). Long lines end with
  `...`; check `-width` against your terminal. Avoid double-width
  glyphs (some emoji/CJK) - they can skew column alignment.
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
go test -run TestTearModelPrograms -v .      # 800 seeded model programs
go test -fuzz FuzzParseRender -fuzztime 30s .# random-input fuzzing
go test -coverprofile=cover.out . && go tool cover -func=cover.out
```

`FuzzModelPrograms` derives its program from the fuzz seed, so a
failing seed replays the exact generated program. The property
harness shrinks failures to a minimal program and prints it.
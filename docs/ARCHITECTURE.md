# Architecture

How a stream of OpenUI Lang text becomes terminal UI (or HTML/JSON),
and where each piece lives. For day-to-day problems see
[DEBUGGING.md](DEBUGGING.md).

## Pipeline

```text
LLM / SSE / file / stdin (text chunks)
        |
        v
Parser.Feed ── prepare (strip fences/comments) ── statement scanner
        |            (provisional boundaries at depth-0 newlines,
        |             pending tail auto-closed for partial renders)
        v
expression parser (expr.go) ──▶ program (statements by name, in order)
        |
        v
evaluator (eval.go, calls.go, coerce.go, validate*.go)
  - seeds $state defaults, applies host overrides
  - evaluates Query/Mutation args, calls host tools (cached per parser)
  - resolves the entry (root, or first root-component call)
  - collects Errors (code/component/path/hint), Unresolved, Orphans
        |
        v
Result { Root *Element, State, Queries, Errors, Unresolved, Orphans,
         Incomplete, Statements }
        |
        ├─▶ terminal Renderer (render.go, charts.go, image.go)
        ├─▶ RenderHTML (html.go)
        └─▶ Result.JSON (canonical plain JSON for devtools/hosts)
```

Key semantics, mirroring the upstream reference (`@openuidev/lang-core`):

- **Streaming is re-evaluation.** Every `Feed` re-evaluates the whole
  prepared program, so a snapshot is always self-consistent. Feed
  LLM-sized chunks; byte-at-a-time feeding is supported but slow by
  design (see Performance in the README).
- **Partial programs render what they can.** Open brackets/quotes in
  the pending tail are auto-closed for display; `Result.Incomplete`
  says the program may still grow. Unresolved names inside arrays are
  omitted while streaming; orphan GC (in `MergeStatements`) only
  applies once a `root` exists.
- **State is two-way.** `$vars` have declared defaults; hosts override
  them with `WithState`/`Parser.SetState`/`Session.Type`, and every
  reader re-evaluates. Bound props (`bind("value")` in the library
  spec) keep a `*Binding` in the tree instead of a frozen value.
- **Actions are data.** `@Set`, `@Run`, `@ToAssistant`, `@OpenUrl` and
  custom actions evaluate to `*Plan` values on the element props.
  Hosts execute them via `Session.Click` (see `interactions.go`);
  the renderer only displays them.

## The library is the spec

`Library` (built by `LoadLibrary` from a JSON spec, `TerminalLibrary`
in code, composed with `Extend`, defined with `DefineComponent` /
`DefineFunction` / `DefineAction`) drives everything downstream:
positional arguments map to named props by signature order, props are
validated (required/type/enum/rules), and `Prompt()` /
`GenerateSystemPrompt` render the same spec as instructions for a
model. `ToSpec` round-trips a library back to JSON.

## Host integration points

- **Tools**: `WithTools(map[string]ToolFunc)` executes `Query`
  statements (cached per parser by tool+args). `HTTPTool` /
  `EndpointTool` / `BuiltinTools` (`live.go`) fetch real JSON with
  the standard library only; failures surface as `runtime-error`
  and queries fall back to their declared default value.
- **Functions**: `WithFunctions` supplies custom `@Fn` implementations.
- **Interactions**: `Session` (`interactions.go`) owns live state,
  form-field values, queued tool results and the events/tool calls
  produced by clicks and typing. `RunInteractive` (`interactive.go`,
  CLI `-ui`) is a full-screen terminal driver over a Session.
- **Streaming sources**: `Parse` (batch), `Parser` (chunks),
  `PipeSSE` + `-sse` (gateway-style endpoints), `-stdin`, `-file`.

## File map

| File | Role |
| --- | --- |
| `parser.go` | `Parser` streaming API, `Result`, options (`WithTrace`…), pending-tail read |
| `prepare.go` / `statements.go` | fence/comment stripping, statement boundaries, auto-close |
| `lexer.go` / `expr.go` | tokenizer and expression parser |
| `eval.go` / `calls.go` | evaluator: state seeding, entry pick, components/functions/plans |
| `coerce.go` / `value.go` | JS-like coercions/equality, `Element`/`Object` value model |
| `validate*.go` / `errors.go` | schema + form-rule validation; error codes and hints |
| `library.go` / `library_api.go` | `LoadLibrary` spec compiler; `Prompt`/`ToSpec`/`Extend`/`GenerateSystemPrompt` |
| `library_terminal.go` | the 44-component terminal library spec |
| `render.go` / `charts.go` / `image.go` | terminal renderer, braille/bar charts, truecolor half-block images |
| `html.go` | standalone HTML rendering of a `Result` |
| `finish.go` | message protocol (`ParseMessage`/`BuildMessage`), `MergeStatements`, `Result.JSON`, lifecycle (`Set`/`Result`/`Close`) |
| `interactions.go` | `Session`: clicks, typing, tool results, events |
| `interactive*.go` | `-ui` full-screen driver (Windows raw mode + portable stub) |
| `live.go` | `HTTPTool`, `BuiltinTools`, `PipeSSE`/`OpenSSE` |
| `cmd/go-lang` | CLI demo/inspect/trace/tour/ui/sse modes |
| `testdata/conformance/1.0` | vendored upstream conformance fixtures (MIT) |

## Conformance

`conformance_test.go` runs all 59 upstream level-1 fixtures (batch,
streaming chunks, editing merges, validation rules) and
`interactions_test.go` runs the 12 level-2 interaction cases through
`Session`. `property_test.go` adds seeded model tests (streamed-final
equals batch, width invariants, determinism) with a shrinker.
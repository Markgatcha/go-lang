# Components - terminal coverage

Honest coverage for the terminal surface: `TerminalLibrary` (`library_terminal.go`), rendered by `render.go`, `components_extra.go`, `components_extra2.go` and `charts.go`/`charts_extra.go`.

## Counts (computed from source)

- Upstream standard components: **82** (the `components` map in the gpui-openui `openui-library.json`).
- Registered in `TerminalLibrary`: **85** unique `add(...)` calls.
- Standard components covered: **80 of 82**.
- Not yet: **2** - `EditableTable`, `DatePicker`.
- Ours beyond the standard: **5** - `Header`, `Metric`, `Skeleton`, `Divider`, `Spacer`.
- Check: 80 covered + 5 extra = 85 registered; 82 - 2 missing = 80 covered. (85 registered does not mean 85 standard.)

Status key:

- **Native rendering** - dedicated case whose renderer implements the component itself.
- **Composition** - own case that mainly delegates to another component's renderer or a shared multi-component helper (alias or flag variant).
- **Data carrier** - spec'd for a parent to consume; no independent visual design (standalone use is a trivial line or the generic fallback).
- **Not yet** - not registered in `TerminalLibrary`.

Standard breakdown: Native rendering 42; Composition 31; Data carrier 7; Not yet 2 (total 82).

## Table 1 - upstream standard components (82, upstream order)

| Component | Status | Notes |
|---|---|---|
| `Card` | Composition | bordered container around stackLines(children) |
| `CardHeader` | Native rendering | bold title, dim subtitle (inline case) |
| `TextContent` | Native rendering | wrapped text; size maps to bold/dim styling |
| `MarkDownRenderer` | Native rendering | markdown subset: headings, lists, quotes, fenced code |
| `Callout` | Native rendering | variant bar with icon title; body via renderAny |
| `TextCallout` | Native rendering | variant bar with icon title and description |
| `Image` | Native rendering | sixel/half-block if loadable, else dim alt/src line |
| `ImageBlock` | Composition | Image renderer plus alt caption line |
| `ImageGallery` | Composition | stacked Image per item with numbered caption |
| `CodeBlock` | Native rendering | verbatim lines with a coloured bar prefix |
| `InlineHeader` | Native rendering | bold title, dim subtitle (inline case) |
| `Table` | Native rendering | headed grid from Col elements; numeric columns right-aligned |
| `Col` | Data carrier | label/data/type read by Table; no own case |
| `EditableTable` | Not yet | not registered in TerminalLibrary |
| `BarChart` | Native rendering | labelled block bars (label, bar, value) per series |
| `LineChart` | Native rendering | braille line plot with min/max axis labels |
| `AreaChart` | Composition | braille plot with fill under the line |
| `RadarChart` | Native rendering | braille polar polygon plot plus axis value rows |
| `HorizontalBarChart` | Composition | alias of BarChart: same barLines renderer |
| `Series` | Data carrier | name/data consumed by chart parents; standalone bar-list fallback |
| `PieChart` | Native rendering | segmented block bar plus percentage legend (not a round pie) |
| `RadialChart` | Native rendering | braille polar spokes plus labelled percentage rows |
| `SingleStackedBarChart` | Composition | alias of PieChart via pieLines segmented bar |
| `Slice` | Data carrier | standalone category: value line only |
| `ScatterChart` | Native rendering | shared braille dot grid, axis ranges and legend |
| `ScatterSeries` | Data carrier | name/points consumed by ScatterChart parser; no own case |
| `Point` | Data carrier | x/y/z consumed by ScatterChart; standalone coordinate line |
| `Form` | Composition | fields then buttons elements, blank-line separated |
| `FormControl` | Composition | bold label, nested input, dim hint |
| `Label` | Native rendering | bold wrapped text (inline case) |
| `Input` | Native rendering | boxed field line; password masked; focus markers |
| `TextArea` | Native rendering | boxed multi-row field (rows clamped 1-8) |
| `Select` | Native rendering | field line plus up to five item lines, selected marked |
| `SelectItem` | Data carrier | value/label read by Select helpers; no own case |
| `DatePicker` | Not yet | not registered in TerminalLibrary |
| `Slider` | Native rendering | labelled track with thumb and percent suffix |
| `CheckBoxGroup` | Composition | shared group renderer (checkbox kind) |
| `CheckBoxItem` | Composition | standalone line via shared group item renderer |
| `RadioGroup` | Composition | shared group renderer (radio kind) |
| `RadioItem` | Composition | standalone line via shared group item renderer |
| `SwitchGroup` | Composition | shared group renderer (switch kind) |
| `SwitchItem` | Composition | standalone line via shared group item renderer |
| `ChipItem` | Native rendering | standalone chip line; disabled dimmed |
| `Chips` | Native rendering | one chip line per item from the selected set |
| `OptionCard` | Native rendering | standalone title/subtitle line via optionCardLine |
| `OptionCards` | Composition | OptionCard line per element item; default selected |
| `Button` | Native rendering | labelled button line; primary inverted; focus marker |
| `Buttons` | Composition | Button elements joined in a row, or stacked if column |
| `IconButton` | Native rendering | icon button line; circle shape uses parentheses |
| `Stack` | Native rendering | row/column flex layout of children |
| `Tabs` | Native rendering | trigger header row plus first item content |
| `TabItem` | Data carrier | trigger/content read directly by Tabs; no own case |
| `Accordion` | Composition | item lines via shared helper; first item open |
| `AccordionItem` | Native rendering | open standalone item: trigger plus indented content |
| `Steps` | Composition | numbered list via shared list renderer |
| `StepsItem` | Native rendering | one-line title/details item (inline case) |
| `Carousel` | Composition | first child rendered plus dot indicator row |
| `Separator` | Native rendering | full-width dim rule line (inline case) |
| `TagBlock` | Native rendering | tags joined as bracketed labels, wrapped |
| `Tag` | Native rendering | bracketed label line coloured by variant |
| `Icon` | Native rendering | bracketed icon name text (inline case) |
| `EntityList` | Native rendering | aligned left/right rows with optional header/footer |
| `ListBlock` | Native rendering | bulleted items via shared list renderer |
| `ListItem` | Native rendering | prefixed text/children lines |
| `Text` | Native rendering | value plus optional subtext; metric subtext coloured by sign |
| `BoldText` | Composition | Text renderer with bold flag |
| `IconText` | Native rendering | title/subtitle line, else icon/tone text |
| `ImageText` | Composition | Image plus title/subtitle; side-by-side if horizontal |
| `ImageTextLarge` | Composition | ImageText renderer in large mode |
| `MetricIndicatorInline` | Native rendering | bold value, trend in parentheses, subtext |
| `MetricIndicatorWithStrikethrough` | Native rendering | value with dimmed previous value, trend, subtext |
| `SnippetCardItem` | Native rendering | lhs/rhs pair on one line |
| `SnippetCardBlock` | Composition | shared card-block grid/list of SnippetCardItems |
| `OverviewCardItem` | Native rendering | bold top line, dim bottom line |
| `OverviewCardBlock` | Composition | shared card-block grid/list of OverviewCardItems |
| `ContextCardItem` | Composition | optional background Image plus bold title, dim body |
| `ContextCardBlock` | Composition | shared card-block grid/list of ContextCardItems |
| `CompositeCardItem` | Composition | bold header, rendered body, dim footer |
| `CompositeCardBlock` | Composition | shared card-block grid/list of CompositeCardItems |
| `VisualCardItem` | Composition | optional background Image, bracketed tag, bold body |
| `VisualCardBlock` | Composition | shared card-block grid/list of VisualCardItems |
| `Modal` | Composition | synthetic Card with title when open; nothing when closed |

## Table 2 - extra components beyond the standard 82 (5)

| Component | Status | Notes |
|---|---|---|
| `Header` | Composition | alias of CardHeader (shared case) |
| `Metric` | Native rendering | bold value plus coloured trend, label below |
| `Skeleton` | Native rendering | dim placeholder bars (lines prop, clamped 1-10) |
| `Divider` | Composition | alias of Separator (shared case) |
| `Spacer` | Native rendering | blank lines (count prop, clamped 0-5) |

## Adding or requesting a component

This library is spec-first. A JSON LibrarySpec can be compiled with `LoadLibrary(data)` (`MustLoadLibrary` for embedded trusted specs); components and props come from the spec schema, with descriptions/groups applied. Libraries can also be built in code: define components with `DefineComponent(name, props)`, assemble or replace them with `Library.Extend(other)`, inspect them via `Library.Prompt()`/`GenerateSystemPrompt`, and round-trip with `Library.ToSpec()`. `TerminalLibrary` is the compiled-in example: one `add(name, req/opt/bind props...)` line per component, prop names and order following the upstream signatures.

To request a component, open an issue with: the component name, its upstream signature/props, a small example program using it, and the expected terminal rendering. To land it: register it in `library_terminal.go`, add a case in `renderElementBody` dispatching to a dedicated or composition renderer in `render.go`/`components_extra*.go`/`charts*.go`, and add a test/example showing it. Unknown components fall back to a generic rendering (type name plus props) instead of disappearing.

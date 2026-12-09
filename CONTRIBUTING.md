# Contributing

Thanks for helping improve Go Lang. Small, focused changes are best:
one component, one language feature, or one demo per change.

## Prerequisites

- Go 1.27 or newer (see go.mod). No other dependencies: the module is
  standard-library only by design, so please discuss before adding one.

## Checks

Run these before opening a pull request:

    gofmt -w .
    go vet ./...
    go test ./...

For performance changes, also compare benchmarks:

    go test -run BENCHNONE -bench . -benchmem -benchtime 200x .

## Guidelines

- Parse or resolve changes need tests in lang_test.go, eval_test.go, or
  api_test.go. New components need a render test in additions_test.go.
- Keep files focused: parser in lang.go, evaluation in resolve.go,
  widgets in render.go, charts in charts.go, public API in api.go.
- Match the surrounding style: short comments explaining why, stock
  library types, and no new dependencies.
- Update the README coverage list when you add a component or feature.

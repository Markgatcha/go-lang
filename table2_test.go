package golang_test

import (
	"regexp"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// These tests exercise tableLines2 through the public renderer: after
// the one-line swap in render.go's switch ("Table" case calling
// tableLines2 instead of tableLines), RenderString on a Table element
// renders with multi-line wrapping cells.

var table2ANSIRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func table2VisWidth(s string) int {
	return len([]rune(table2ANSIRe.ReplaceAllString(s, "")))
}

// table2Col builds a Col element. A nil data slice omits the data prop
// entirely (a column with no cells).
func table2Col(label, typ string, data []any) *golang.Element {
	props := golang.NewObject()
	props.Set("label", label)
	if typ != "" {
		props.Set("type", typ)
	}
	if data != nil {
		props.Set("data", data)
	}
	return &golang.Element{Type: "Col", Props: props}
}

func table2Table(cols ...*golang.Element) *golang.Element {
	props := golang.NewObject()
	list := make([]any, 0, len(cols))
	for _, c := range cols {
		list = append(list, c)
	}
	props.Set("columns", list)
	return &golang.Element{Type: "Table", Props: props}
}

// table2Render renders without colour and fails the test if any line
// exceeds the requested visible width.
func table2Render(t *testing.T, e *golang.Element, width int) []string {
	t.Helper()
	out := golang.NewRenderer(width, false).RenderString(e)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if w := table2VisWidth(l); w > width {
			t.Errorf("line %d visible width = %d, want <= %d: %q", i, w, width, l)
		}
	}
	return lines
}

func TestTable2WrapsLongTextWithinWidth(t *testing.T) {
	tbl := table2Table(
		table2Col("Item", "", []any{"a very long description here"}),
		table2Col("Qty", "number", []any{float64(2)}),
	)
	lines := table2Render(t, tbl, 24)
	// Header + separator + two physical lines for the one logical row
	// (the cell wraps at the shrunk column width instead of being
	// truncated with "...").
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4 (header, separator, 2 wrapped row lines):\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if strings.Contains(strings.Join(lines, "\n"), "...") {
		t.Errorf("wrapped cell must not be truncated with '...':\n%s", strings.Join(lines, "\n"))
	}
	first, second := lines[2], lines[3]
	if !strings.Contains(first, "a very long") {
		t.Errorf("first physical line = %q, want it to start the cell text", first)
	}
	if !strings.Contains(second, "description here") {
		t.Errorf("second physical line = %q, want the wrapped remainder", second)
	}
	// The short numeric cell sits on the first physical line and is
	// blank-padded on the continuation line.
	parts := strings.Split(first, " | ")
	if len(parts) != 2 || strings.TrimSpace(parts[1]) != "2" {
		t.Errorf("first row line parts = %q, want numeric cell %q", parts, "2")
	}
	parts = strings.Split(second, " | ")
	if len(parts) != 2 || strings.TrimSpace(parts[1]) != "" {
		t.Errorf("continuation line parts = %q, want blank-padded numeric cell", parts)
	}
}

func TestTable2NumericAlignmentPreserved(t *testing.T) {
	tbl := table2Table(
		table2Col("Name", "", []any{"a", "bb"}),
		table2Col("Count", "number", []any{float64(7), float64(123)}),
	)
	lines := table2Render(t, tbl, 20)
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4 (header, separator, 2 rows):\n%s", len(lines), strings.Join(lines, "\n"))
	}
	for i, want := range map[int]string{2: "    7", 3: "  123"} {
		parts := strings.Split(lines[i], " | ")
		if len(parts) != 2 {
			t.Fatalf("row %d = %q, want two cells joined by ' | '", i, lines[i])
		}
		if parts[1] != want {
			t.Errorf("row %d numeric cell = %q, want right-aligned %q", i, parts[1], want)
		}
	}
}

func TestTable2MultilineCellRendersBothLines(t *testing.T) {
	tbl := table2Table(
		table2Col("Note", "", []any{"first line\nsecond line"}),
		table2Col("Flag", "", []any{"x"}),
	)
	lines := table2Render(t, tbl, 30)
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4 (header, separator, 2 row lines):\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if !strings.Contains(lines[2], "first line") || !strings.Contains(lines[2], "x") {
		t.Errorf("first physical line = %q, want 'first line' beside the flag cell", lines[2])
	}
	if !strings.Contains(lines[3], "second line") {
		t.Errorf("second physical line = %q, want 'second line'", lines[3])
	}
	parts := strings.Split(lines[3], " | ")
	if len(parts) != 2 || strings.TrimSpace(parts[1]) != "" {
		t.Errorf("second physical line = %q, want blank-padded flag cell", lines[3])
	}
}

func TestTable2EmptyAndMismatchedNoPanic(t *testing.T) {
	// No columns prop at all, and an empty columns list, both render
	// the empty-table placeholder instead of panicking.
	noCols := &golang.Element{Type: "Table", Props: golang.NewObject()}
	if lines := table2Render(t, noCols, 20); len(lines) != 1 || lines[0] != "(empty table)" {
		t.Errorf("no-columns table = %q, want [(empty table)]", lines)
	}
	if lines := table2Render(t, table2Table(), 20); len(lines) != 1 || lines[0] != "(empty table)" {
		t.Errorf("empty-columns table = %q, want [(empty table)]", lines)
	}
	// Columns with no data render just header + separator.
	bare := table2Table(table2Col("A", "", nil), table2Col("B", "number", nil))
	if lines := table2Render(t, bare, 20); len(lines) != 2 {
		t.Errorf("data-less table = %d lines, want 2 (header + separator): %q", len(lines), lines)
	}
	// Mismatched cell counts: rows beyond a column's data are blank,
	// and long cells still wrap at word boundaries inside a reduced
	// width (the widest column shrinks from 14 to 8 here, so every
	// word of "two words here" lands intact on its own physical line).
	ragged := table2Table(
		table2Col("Wide", "", []any{"one", "two words here"}),
		table2Col("Short", "number", []any{float64(9)}),
		table2Col("Empty", "", nil),
	)
	lines := table2Render(t, ragged, 24)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"one", "two", "words", "here"} {
		if !strings.Contains(joined, want) {
			t.Errorf("ragged table missing %q:\n%s", want, joined)
		}
	}
}

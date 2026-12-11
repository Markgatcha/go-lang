package golang_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	golang "github.com/Markgatcha/go-lang"
)

// editableVisibleLen counts visible cells the way the renderer's own
// visLen does: ANSI styling (ansiPattern, from render_test.go) is
// removed, then runes are counted.
func editableVisibleLen(s string) int {
	return utf8.RuneCountInString(ansiPattern.ReplaceAllString(s, ""))
}

func editableAssertWithinWidth(t *testing.T, lines []string, width int) {
	t.Helper()
	if len(lines) == 0 {
		t.Fatal("expected at least one line")
	}
	for i, l := range lines {
		if got := editableVisibleLen(l); got > width {
			t.Errorf("line %d visible width %d exceeds %d: %q", i, got, width, l)
		}
	}
}

func editableColObj(header, key, typ string) *golang.Object {
	o := golang.NewObject()
	o.Set("header", header)
	o.Set("key", key)
	o.Set("type", typ)
	return o
}

func editableRowObj(id string, values []any) *golang.Object {
	o := golang.NewObject()
	o.Set("id", id)
	o.Set("values", values)
	return o
}

func editableBasicElement() *golang.Element {
	nameCol := editableColObj("Name", "name", "text")
	nameCol.Set("width", float64(12))
	props := golang.NewObject()
	props.Set("name", "people")
	props.Set("columns", []any{
		nameCol,
		editableColObj("Age", "age", "number"),
		editableColObj("Email", "email", "url"),
	})
	props.Set("data", []any{
		editableRowObj("r1", []any{"Ada", float64(36), "ada@example.com"}),
		editableRowObj("r2", []any{"Grace", float64(85), "grace@example.com"}),
	})
	return &golang.Element{Type: "EditableTable", Props: props}
}

func TestEditableTableLinesBasic(t *testing.T) {
	lines := golang.NewRenderer(60, false).EditableTableLines(editableBasicElement(), 60)
	editableAssertWithinWidth(t, lines, 60)
	if len(lines) != 4 {
		t.Fatalf("expected header, separator and 2 rows, got %d lines: %q", len(lines), lines)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Name", "Age", "Email", "[ Ada ]", "[ 36 ]", "[ ada@example.com ]", "[ Grace ]", "[ grace@example.com ]"} {
		if !strings.Contains(joined, want) {
			t.Errorf("output missing %q:\n%s", want, joined)
		}
	}
	// name is the form field edits save back under, not a title.
	if strings.Contains(joined, "people") {
		t.Errorf("form field name should not be displayed:\n%s", joined)
	}
}

func TestEditableTableLinesEmpty(t *testing.T) {
	props := golang.NewObject()
	props.Set("columns", []any{editableColObj("Name", "name", "text")})
	props.Set("data", []any{})

	el := &golang.Element{Type: "EditableTable", Props: props}
	lines := golang.NewRenderer(40, false).EditableTableLines(el, 40)
	if len(lines) != 1 || lines[0] != "(empty table)" {
		t.Fatalf("empty data: got %q, want single (empty table) line", lines)
	}

	noData := &golang.Element{Type: "EditableTable", Props: golang.NewObject()}
	noData.Props.Set("columns", []any{editableColObj("Name", "name", "text")})
	lines = golang.NewRenderer(40, false).EditableTableLines(noData, 40)
	if len(lines) != 1 || lines[0] != "(empty table)" {
		t.Fatalf("absent data: got %q, want single (empty table) line", lines)
	}

	lines = golang.NewRenderer(8, false).EditableTableLines(nil, 8)
	editableAssertWithinWidth(t, lines, 8)
	if len(lines) != 1 || !strings.Contains(lines[0], "empty") && !strings.Contains(lines[0], "...") {
		t.Fatalf("nil element: got %q", lines)
	}
}

func TestEditableTableLinesNarrowWidth(t *testing.T) {
	for _, width := range []int{20, 12, 8} {
		lines := golang.NewRenderer(width, false).EditableTableLines(editableBasicElement(), width)
		editableAssertWithinWidth(t, lines, width)
	}
}

func TestEditableTableLinesFocusCell(t *testing.T) {
	el := editableBasicElement()
	focus := golang.NewObject()
	focus.Set("row", float64(1))
	focus.Set("column", float64(0))
	el.Props.Set("focus", focus)

	lines := golang.NewRenderer(60, true).EditableTableLines(el, 60)
	editableAssertWithinWidth(t, lines, 60)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "\x1b[1;7m") {
		t.Errorf("expected reverse-video editing cell:\n%q", joined)
	}
	if !strings.Contains(joined, "[ Grace ]") {
		t.Errorf("expected focused cell value:\n%s", joined)
	}
}

func TestEditableTableLinesSelectOptions(t *testing.T) {
	roleCol := editableColObj("Role", "role", "select")
	admin := golang.NewObject()
	admin.Set("value", "admin")
	admin.Set("label", "Administrator")
	user := golang.NewObject()
	user.Set("value", "user")
	user.Set("label", "User")
	roleCol.Set("options", []any{admin, user})

	props := golang.NewObject()
	props.Set("columns", []any{roleCol})
	props.Set("data", []any{
		editableRowObj("r1", []any{"admin"}),
		editableRowObj("r2", []any{"user"}),
	})
	el := &golang.Element{Type: "EditableTable", Props: props}

	lines := golang.NewRenderer(40, false).EditableTableLines(el, 40)
	editableAssertWithinWidth(t, lines, 40)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Role", "[ Administrator ]", "[ User ]"} {
		if !strings.Contains(joined, want) {
			t.Errorf("output missing %q:\n%s", want, joined)
		}
	}
}

func TestEditableTableLinesMalformed(t *testing.T) {
	junkScalars := golang.NewObject()
	junkScalars.Set("columns", "junk")
	junkScalars.Set("data", float64(42))

	junkItems := golang.NewObject()
	junkItems.Set("columns", []any{nil, float64(42), golang.NewObject()})
	junkItems.Set("data", []any{nil, golang.NewObject(), "x", float64(3)})

	cases := []*golang.Element{
		{Type: "EditableTable"},
		{Type: "EditableTable", Props: junkScalars},
		{Type: "EditableTable", Props: junkItems},
	}
	r := golang.NewRenderer(24, false)
	for i, el := range cases {
		lines := r.EditableTableLines(el, 24) // must not panic
		if len(lines) == 0 {
			t.Errorf("case %d: expected at least one line", i)
			continue
		}
		editableAssertWithinWidth(t, lines, 24)
	}
}

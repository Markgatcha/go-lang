package golang_test

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	golang "github.com/Markgatcha/go-lang"
)

func datePickerElement(value any, mode string) *golang.Element {
	props := golang.NewObject()
	props.Set("name", "dob")
	if mode != "" {
		props.Set("mode", mode)
	}
	if value != nil {
		props.Set("value", value)
	}
	return &golang.Element{Type: "DatePicker", Props: props}
}

func renderDatePicker(e *golang.Element, width int, color bool) string {
	return golang.NewRenderer(width, color).RenderString(e)
}

func TestDatePickerRendersMonthGrid(t *testing.T) {
	// Plain (no color): selected day carries the [day] marker, grid
	// shows the month/year title and a Sunday-first weekday header.
	out := renderDatePicker(datePickerElement("2026-12-11", ""), 72, false)
	for _, want := range []string{"December 2026", "2026", "Su Mo Tu We Th Fr Sa", "[11]"} {
		if !strings.Contains(out, want) {
			t.Errorf("datepicker plain missing %q:\n%s", want, out)
		}
	}
	// Color: selected day is reverse video (styled code "7").
	out = renderDatePicker(datePickerElement("2026-12-11", ""), 72, true)
	if !strings.Contains(out, "\x1b[7m11\x1b[0m") {
		t.Errorf("datepicker color missing reverse-video 11:\n%q", out)
	}
	if !strings.Contains(out, "December 2026") {
		t.Errorf("datepicker color missing title:\n%s", out)
	}
	// RFC3339 values parse by their date part.
	out = renderDatePicker(datePickerElement("2026-12-11T09:30:00Z", ""), 72, false)
	if !strings.Contains(out, "[11]") || !strings.Contains(out, "December 2026") {
		t.Errorf("datepicker RFC3339 not rendered as 2026-12-11:\n%s", out)
	}
}

func TestDatePickerFallback(t *testing.T) {
	cases := map[string]*golang.Element{
		"empty":   datePickerElement(nil, ""),
		"invalid": datePickerElement("not-a-date", ""),
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			out := renderDatePicker(e, 72, false)
			if !strings.Contains(out, "[ YYYY-MM-DD ]") {
				t.Errorf("datepicker fallback missing placeholder line:\n%s", out)
			}
			if strings.Contains(out, "December") {
				t.Errorf("datepicker fallback must not render a calendar:\n%s", out)
			}
		})
	}
}

func TestDatePickerRangeAndWidth(t *testing.T) {
	// Range mode is only honoured via the mode prop: both endpoints are
	// highlighted and a "start .. end" footer is shown.
	e := datePickerElement([]any{"2026-12-05", "2026-12-11"}, "range")
	out := renderDatePicker(e, 72, false)
	for _, want := range []string{"[5]", "[11]", "2026-12-05 .. 2026-12-11"} {
		if !strings.Contains(out, want) {
			t.Errorf("datepicker range missing %q:\n%s", want, out)
		}
	}

	// Every rendered line fits the requested width.
	ansi := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, tc := range []struct {
		e     *golang.Element
		width int
	}{
		{datePickerElement("2026-12-11", ""), 32},
		{datePickerElement("2026-12-11", ""), 8},
		{datePickerElement(nil, ""), 8},
	} {
		out := renderDatePicker(tc.e, tc.width, true)
		for _, line := range strings.Split(out, "\n") {
			if n := utf8.RuneCountInString(ansi.ReplaceAllString(line, "")); n > tc.width {
				t.Errorf("datepicker line %q = %d visible cols, want <= %d", line, n, tc.width)
			}
		}
	}
}

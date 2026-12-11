package golang

import (
	"fmt"
	"strings"
	"time"
)

// datePickerLines renders a DatePicker as a compact month calendar.
//
// Upstream (sameerbandaru/gpui-openui assets/openui-library.json) declares
// DatePicker(name: string, mode?: "single" | "range", rules?: {...},
// value?: $binding<any>); its Rust renderer has no calendar popup at all
// (Today / +1 day buttons over an ISO "YYYY-MM-DD" string value), so there
// is no upstream weekday order to match — this renderer uses the
// conventional Sunday-first header "Su Mo Tu We Th Fr Sa".
//
// A parseable value shows "<Month> <Year>", the weekday header, and one
// row per week of that month. The selected day is reverse video (styled
// code "7") when color is on, and a plain "[day]" marker otherwise. A
// missing or unparseable value falls back to the input-like placeholder
// line "[ YYYY-MM-DD ]". Range mode is only honoured when the mode prop
// says so ("range"): then a two-date value (list or from/to object)
// highlights both endpoints and gains a "start .. end" footer line.
// It never panics, and every line is truncated to width.
func (r *Renderer) datePickerLines(e *Element, width int) []string {
	if r == nil {
		r = &Renderer{}
	}
	if width < 8 {
		width = 8
	}
	fallback := []string{truncVis(r.styled("[ YYYY-MM-DD ]", "2"), width)}
	if e == nil {
		return fallback
	}
	dates, isRange := r.datePickerDates(e)
	if len(dates) == 0 {
		return fallback
	}

	anchor := dates[0]
	first := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, time.UTC)
	daysInMonth := first.AddDate(0, 1, -1).Day()

	selected := map[int]bool{}
	for _, d := range dates {
		if d.Year() == anchor.Year() && d.Month() == anchor.Month() {
			selected[d.Day()] = true
		}
	}

	lines := []string{
		r.styled(first.Format("January 2006"), "1"),
		r.styled("Su Mo Tu We Th Fr Sa", "2"),
	}
	// Go's Weekday is Sunday=0, matching the Sunday-first header.
	cells := make([]string, 0, 7)
	for i := 0; i < int(first.Weekday()); i++ {
		cells = append(cells, "  ")
	}
	for day := 1; day <= daysInMonth; day++ {
		cell := fmt.Sprintf("%2d", day)
		if selected[day] {
			if r.Color {
				cell = r.styled(cell, "7")
			} else {
				cell = fmt.Sprintf("[%d]", day)
			}
		}
		cells = append(cells, cell)
		if len(cells) == 7 {
			lines = append(lines, strings.Join(cells, " "))
			cells = cells[:0]
		}
	}
	if len(cells) > 0 {
		lines = append(lines, strings.Join(cells, " "))
	}
	if isRange && len(dates) >= 2 {
		footer := dates[0].Format(time.DateOnly) + " .. " + dates[1].Format(time.DateOnly)
		lines = append(lines, r.styled(footer, "2"))
	}
	for i := range lines {
		lines[i] = truncVis(lines[i], width)
	}
	return lines
}

// datePickerDates extracts the date(s) from the value prop, resolving a
// $binding through renderer state (r.anyText-style). Single mode keeps at
// most the first parseable date; range mode (mode prop == "range") keeps
// up to two, from a list or a from/to-style object.
func (r *Renderer) datePickerDates(e *Element) ([]time.Time, bool) {
	if e == nil {
		return nil, false
	}
	isRange := strings.EqualFold(strings.TrimSpace(e.String("mode")), "range")

	var candidates []any
	switch t := r.resolve(e.Get("value")).(type) {
	case nil:
	case []any:
		candidates = append(candidates, t...)
	case *Object:
		for _, k := range []string{"from", "start", "startDate", "to", "end", "endDate", "date"} {
			if v, ok := t.Get(k); ok && v != nil {
				candidates = append(candidates, v)
			}
		}
	default:
		candidates = []any{t}
	}

	var dates []time.Time
	for _, c := range candidates {
		c = r.resolve(c)
		if list, ok := c.([]any); ok {
			for _, item := range list {
				if d, ok := parseDatePickerValue(r.resolve(item)); ok {
					dates = append(dates, d)
				}
			}
			continue
		}
		if d, ok := parseDatePickerValue(c); ok {
			dates = append(dates, d)
		}
	}
	if !isRange && len(dates) > 1 {
		dates = dates[:1]
	}
	if isRange && len(dates) > 2 {
		dates = dates[:2]
	}
	return dates, isRange
}

// parseDatePickerValue parses one value as a calendar date: a time.Time
// as-is, or a string in YYYY-MM-DD form or RFC3339 (whose date part is
// taken in the timestamp's own zone). Anything else is not a date.
func parseDatePickerValue(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return time.Time{}, false
		}
		layouts := []string{
			time.DateOnly,
			time.RFC3339,
			time.RFC3339Nano,
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
		}
		for _, layout := range layouts {
			if parsed, err := time.Parse(layout, s); err == nil {
				return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), true
			}
		}
		// RFC3339 with a malformed time part: keep the date part.
		if i := strings.IndexByte(s, 'T'); i > 0 {
			if parsed, err := time.Parse(time.DateOnly, s[:i]); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

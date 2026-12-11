package golang

import (
	"sort"
	"strconv"
	"strings"
)

// editableColDef is one parsed EditableTable column. Header falls back
// through header/label/title/name/key (upstream sends header); key is the
// stable column identifier used by keyed rows and focus references.
type editableColDef struct {
	header  string
	key     string
	typ     string
	hint    int // upstream width hint, 0 when absent or invalid
	options map[string]string
}

// EditableTableLines renders an EditableTable element as terminal lines.
// It is exported so callers outside the package (and tests) can render
// the component directly; terminal dispatch uses editableTableLines.
func (r *Renderer) EditableTableLines(e *Element, width int) []string {
	return r.editableTableLines(e, width)
}

// editableTableLines renders an upstream EditableTable:
//
//	EditableTable(name?: string,
//	  columns?: {type: "text"|"number"|"date-single"|"select"|"url",
//	              key?: string, header?: string, width?: number,
//	              options?: {value: string, label: string}[]}[],
//	  data?: {id: string, values: (string|number)[]}[])
//
// from openui-library.json. The upstream signature has no focus/editing
// prop (name is the form field the edits save back under, so it is not
// displayed); cells are therefore all shown as editable "[ value ]"
// fields, and a focus-like prop ("focus", "focused", "editing", ...)
// is honoured when present: that one cell gets reverse-video styling.
// Malformed props of any shape degrade to empty cells/columns rather
// than panicking, and no returned line exceeds width visible cells.
func (r *Renderer) editableTableLines(e *Element, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	if r == nil {
		r = &Renderer{}
	}
	empty := []string{r.styled(truncVis("(empty table)", width), "2")}
	if e == nil {
		return empty
	}
	cols, rows, rowIDs := r.editableRows(e.Get("data"), editableColumns(e.Get("columns")))
	if len(rows) == 0 || len(cols) == 0 {
		return empty
	}
	focusRow, focusCol, hasFocus := editableFocusCell(e, cols, rowIDs)

	// Bracket every cell: the terminal affordance for "this cell edits".
	cells := make([][]string, len(rows))
	for ri, row := range rows {
		cells[ri] = make([]string, len(cols))
		for ci, bare := range row {
			cells[ri][ci] = "[ " + bare + " ]"
		}
	}

	// Column widths follow tableLines: widest header/cell (or the
	// column's own width hint), then shrink the widest column until
	// the table fits. Shrinking by the whole excess at once keeps
	// huge hints/cells from looping; the floor is 4 ("[  ]").
	n := len(cols)
	const minColW = 4
	widths := make([]int, n)
	for i, cd := range cols {
		w := visLen(cd.header)
		if cd.hint > 0 && cd.hint > w {
			w = cd.hint
		}
		for _, row := range cells {
			if cw := visLen(row[i]); cw > w {
				w = cw
			}
		}
		if width > 0 && w > width {
			w = width
		}
		if w < minColW {
			w = minColW
		}
		widths[i] = w
	}
	for {
		total := 3 * (n - 1)
		for _, w := range widths {
			total += w
		}
		if total <= width {
			break
		}
		maxI, maxW := -1, 0
		for i, w := range widths {
			if w > maxW {
				maxI, maxW = i, w
			}
		}
		if maxI < 0 || widths[maxI] <= minColW {
			break
		}
		red := widths[maxI] - minColW
		if excess := total - width; red > excess {
			red = excess
		}
		widths[maxI] -= red
	}

	formatRow := func(row []string, header bool, ri int) string {
		parts := make([]string, 0, n)
		for i := 0; i < n; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			cell = truncVis(cell, widths[i])
			if !header && strings.Contains(cols[i].typ, "number") {
				cell = padLeftVis(cell, widths[i])
			} else {
				cell = padVis(cell, widths[i])
			}
			if !header && hasFocus && ri == focusRow && i == focusCol {
				cell = r.styled(cell, "1;7")
			}
			parts = append(parts, cell)
		}
		return strings.Join(parts, " | ")
	}

	headers := make([]string, 0, n)
	for _, cd := range cols {
		headers = append(headers, cd.header)
	}
	lines := []string{r.styled(formatRow(headers, true, -1), "1")}
	seps := make([]string, 0, n)
	for _, w := range widths {
		seps = append(seps, strings.Repeat("─", w))
	}
	lines = append(lines, r.styled(strings.Join(seps, "─┼─"), "90"))
	for ri, row := range cells {
		lines = append(lines, formatRow(row, false, ri))
	}
	// Final guarantee: nothing exceeds width, even when every column
	// is already at the floor (many columns in a narrow pane).
	for i := range lines {
		lines[i] = truncVis(lines[i], width)
	}
	return lines
}

// editableColumns parses the columns prop. Objects are the upstream
// shape; elements, maps and bare scalars are tolerated so malformed
// input yields a label instead of a panic.
func editableColumns(raw any) []editableColDef {
	var cols []editableColDef
	for _, item := range anyList(raw) {
		if item == nil {
			continue
		}
		cd := editableColDef{
			header: editableStringField(item, "header", "label", "title", "name", "key"),
			key:    editableStringField(item, "key", "name", "header"),
			typ:    editableStringField(item, "type"),
		}
		if cd.header == "" {
			cd.header = editableScalar(item)
		}
		if val, ok := editableGet(item, "width"); ok {
			if hint := int(anyNum(val, 0)); hint > 0 {
				cd.hint = hint
			}
		}
		if val, ok := editableGet(item, "options"); ok {
			opts := map[string]string{}
			for _, opt := range anyList(val) {
				if opt == nil {
					continue
				}
				value := editableStringField(opt, "value", "key", "name")
				if value == "" {
					value = editableScalar(opt)
				}
				label := editableStringField(opt, "label", "title", "name", "value")
				if label == "" {
					label = value
				}
				if value != "" {
					opts[value] = label
				}
			}
			if len(opts) > 0 {
				cd.options = opts
			}
		}
		cols = append(cols, cd)
	}
	return cols
}

// editableRows parses the data prop into bare cell texts aligned to
// cols. Rows are {id, values} objects upstream; plain value arrays,
// keyed objects (matched by column key/header, or deriving the columns
// when none were given) and bare scalars (single-cell rows) are also
// accepted. Columns are synthesized positionally when upstream sent
// none but rows carry values.
func (r *Renderer) editableRows(raw any, cols []editableColDef) ([]editableColDef, [][]string, []string) {
	type rawRow struct {
		id   string
		vals []any
	}
	var rawRows []rawRow
	var derived []string
	for _, item := range anyList(raw) {
		if item == nil {
			continue
		}
		rr := rawRow{id: editableStringField(item, "id")}
		switch item.(type) {
		case []any:
			rr.vals = item.([]any)
		case *Object, *Element, map[string]any:
			if val, ok := editableGet(item, "values"); ok {
				rr.vals = anyList(val)
			} else if len(cols) > 0 {
				vals := make([]any, len(cols))
				found := false
				for ci, cd := range cols {
					if cd.key != "" {
						if val, ok := editableGet(item, cd.key); ok {
							vals[ci], found = val, true
						}
					}
					if vals[ci] == nil && cd.header != "" && cd.header != cd.key {
						if val, ok := editableGet(item, cd.header); ok {
							vals[ci], found = val, true
						}
					}
				}
				if found {
					rr.vals = vals
				}
			} else {
				var keys []string
				for _, k := range editableKeys(item) {
					if k != "id" && k != "values" {
						keys = append(keys, k)
					}
				}
				if len(keys) > 0 {
					if len(derived) == 0 {
						derived = keys
					}
					rr.vals = make([]any, len(keys))
					for i, k := range keys {
						rr.vals[i], _ = editableGet(item, k)
					}
				}
			}
		default:
			rr.vals = []any{item}
		}
		rawRows = append(rawRows, rr)
	}
	if len(cols) == 0 {
		for _, k := range derived {
			cols = append(cols, editableColDef{header: k, key: k})
		}
	}
	n := len(cols)
	if n == 0 {
		for _, rr := range rawRows {
			if len(rr.vals) > n {
				n = len(rr.vals)
			}
		}
		for i := 0; i < n; i++ {
			cols = append(cols, editableColDef{})
		}
	}
	if n == 0 {
		return cols, nil, nil
	}
	rows := make([][]string, 0, len(rawRows))
	rowIDs := make([]string, 0, len(rawRows))
	for _, rr := range rawRows {
		row := make([]string, n)
		for ci := 0; ci < n && ci < len(rr.vals); ci++ {
			row[ci] = r.editableCellText(rr.vals[ci], cols[ci])
		}
		rows = append(rows, row)
		rowIDs = append(rowIDs, rr.id)
	}
	return cols, rows, rowIDs
}

// editableCellText renders one bare cell value (the caller adds the
// brackets). Select values show their option label when known; Tag
// elements show their label so the brackets are not doubled.
func (r *Renderer) editableCellText(v any, col editableColDef) string {
	v = r.resolve(v)
	if el, ok := v.(*Element); ok && el.Type == "Tag" {
		return el.String("label")
	}
	if col.typ == "select" && len(col.options) > 0 {
		if s := editableScalar(v); s != "" {
			if label, ok := col.options[s]; ok {
				return label
			}
		}
	}
	return r.cellText(v)
}

// editableFocusCell finds the editing cell, if a focus-like prop is
// present. Upstream EditableTable has no such prop, so this is purely
// defensive: {row, column} objects (numbers, numeric strings, a row id
// or a column key/header), [row, column] pairs and "row:col" strings
// under focus/focused/editing/active/selected/selection (and *Cell
// spellings) are understood.
func editableFocusCell(e *Element, cols []editableColDef, rowIDs []string) (int, int, bool) {
	for _, name := range []string{"focus", "focused", "editing", "active", "selected", "selection", "focusCell", "editingCell", "activeCell"} {
		val := e.Get(name)
		if val == nil {
			continue
		}
		if row, col, ok := editableParseFocus(val, cols, rowIDs); ok {
			return row, col, true
		}
	}
	return 0, 0, false
}

func editableParseFocus(v any, cols []editableColDef, rowIDs []string) (int, int, bool) {
	rowVal, hasRow := editableFirstField(v, "row", "rowIndex", "rowIdx")
	colVal, hasCol := editableFirstField(v, "column", "col", "colIndex", "colIdx")
	if !hasRow {
		rowVal, hasRow = editableGet(v, "id")
	}
	if !hasCol {
		colVal, hasCol = editableGet(v, "key")
	}
	if hasRow && hasCol {
		row, rok := editableResolveRow(rowVal, rowIDs)
		col, cok := editableResolveCol(colVal, cols)
		if rok && cok {
			return row, col, true
		}
	}
	if arr, ok := v.([]any); ok && len(arr) >= 2 {
		row, rok := editableResolveRow(arr[0], rowIDs)
		col, cok := editableResolveCol(arr[1], cols)
		if rok && cok {
			return row, col, true
		}
	}
	if s := editableScalar(v); s != "" {
		for _, sep := range []string{":", ",", "/"} {
			if i := strings.Index(s, sep); i > 0 {
				row, rok := editableResolveRow(strings.TrimSpace(s[:i]), rowIDs)
				col, cok := editableResolveCol(strings.TrimSpace(s[i+1:]), cols)
				if rok && cok {
					return row, col, true
				}
			}
		}
	}
	return 0, 0, false
}

func editableResolveRow(v any, rowIDs []string) (int, bool) {
	if n, ok := editableIndex(v); ok {
		return n, true
	}
	if s := editableScalar(v); s != "" {
		for i, id := range rowIDs {
			if id == s {
				return i, true
			}
		}
	}
	return 0, false
}

func editableResolveCol(v any, cols []editableColDef) (int, bool) {
	if n, ok := editableIndex(v); ok {
		return n, true
	}
	if s := editableScalar(v); s != "" {
		for i, cd := range cols {
			if cd.key == s || cd.header == s {
				return i, true
			}
		}
	}
	return 0, false
}

func editableIndex(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case string:
		s := strings.TrimSpace(n)
		if i, err := strconv.Atoi(s); err == nil {
			return i, true
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int(f), true
		}
	}
	return 0, false
}

// --- generic prop access over plain data shapes ---

func editableGet(v any, name string) (any, bool) {
	switch t := v.(type) {
	case *Object:
		val, ok := t.Get(name)
		return val, ok && val != nil
	case *Element:
		val := t.prop(name)
		return val, val != nil
	case map[string]any:
		val, ok := t[name]
		return val, ok && val != nil
	}
	return nil, false
}

func editableFirstField(v any, names ...string) (any, bool) {
	for _, name := range names {
		if val, ok := editableGet(v, name); ok {
			return val, true
		}
	}
	return nil, false
}

func editableKeys(v any) []string {
	switch t := v.(type) {
	case *Object:
		if t == nil {
			return nil
		}
		return t.Keys()
	case *Element:
		if t == nil || t.Props == nil {
			return nil
		}
		return t.Props.Keys()
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys
	}
	return nil
}

func editableStringField(v any, names ...string) string {
	for _, name := range names {
		if val, ok := editableGet(v, name); ok {
			if s := editableScalar(val); s != "" {
				return s
			}
		}
	}
	return ""
}

// editableScalar renders scalar prop values as text; objects, arrays
// and elements yield "" so callers can fall through to other fields.
func editableScalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return jsString(t)
	case bool:
		return jsString(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	}
	return ""
}

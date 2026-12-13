package golang

import "strings"

// Chips and option cards store their initial selection in defaultValue.
// A live binding overrides item-level checked defaults, even when empty.
func fieldProp(e *Element) any {
	return e.Get(fieldPropName(e))
}

func fieldPropName(e *Element) string {
	if e.Type == "Chips" || e.Type == "OptionCards" {
		return "defaultValue"
	}
	return "value"
}

func singleChoice(e *Element) bool {
	return e.Type == "RadioGroup" || e.String("type") == "single"
}

func disabledChoice(item any) bool {
	el, ok := item.(*Element)
	return ok && el.Bool("disabled")
}

func choiceValues(e *Element, value any) []any {
	if value != nil || fieldProp(e) != nil {
		return anyList(value)
	}
	var defaults []any
	for _, item := range anyList(e.Get("items")) {
		if el, ok := item.(*Element); ok && el.Bool("checked") {
			defaults = append(defaults, itemValueAny(&Renderer{}, el))
			if singleChoice(e) {
				break
			}
		}
	}
	return defaults
}

func selectedSet(r *Renderer, e *Element) map[string]bool {
	value := r.resolve(fieldProp(e))
	selected := map[string]bool{}
	for _, v := range choiceValues(e, value) {
		selected[r.anyText(v)] = true
	}
	return selected
}

func fieldName(e *Element) string {
	if name := e.String("name"); name != "" {
		return name
	}
	return e.ID
}

func choiceCursor(items []any, selected map[string]bool, cursor int) int {
	if cursor >= 0 && cursor < len(items) && !disabledChoice(items[cursor]) {
		return cursor
	}
	first := -1
	for i, item := range items {
		if disabledChoice(item) {
			continue
		}
		if selected[itemValueAny(&Renderer{}, item)] {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

func (r *Renderer) groupLines(e *Element, width int, focused bool) []string {
	items := anyList(e.Get("items"))
	if len(items) == 0 {
		return []string{r.styled(truncVis("(no options)", width), "2")}
	}
	selected := selectedSet(r, e)
	cursor := -1
	if focused {
		cursor = choiceCursor(items, selected, r.cursor)
		r.cursor = cursor
	}
	kind := "checkbox"
	switch e.Type {
	case "RadioGroup":
		kind = "radio"
	case "SwitchGroup":
		kind = "switch"
	}
	lines := make([]string, 0, len(items))
	for i, item := range items {
		checked := selected[itemValueAny(r, item)]
		var line string
		if card, ok := item.(*Element); ok && e.Type == "OptionCards" {
			line = r.optionCardLine(card, checked)
			if i == cursor {
				line = "> " + line
			} else {
				line = "  " + line
			}
		} else {
			line = r.groupItemLine(item, checked, kind, i == cursor)
			if disabledChoice(item) {
				line = r.styled(line+" (disabled)", "2")
			}
		}
		line = truncVis(line, width)
		if i == cursor {
			line = r.styled(line, "1;4")
		}
		lines = append(lines, r.markTarget(line, hitSpan{elem: e, idx: r.focusCount - 1, item: i, row1: 1, col1: visLen(line)}))
	}
	return lines
}

// A multi-select cursor moves independently so browsing never changes
// a form. Radio-style controls select immediately on arrow movement.
func (cn *interactiveCore) moveChoice(el *Element, dir int) {
	items := anyList(el.Get("items"))
	if cn.cursor < 0 {
		return
	}
	for range items {
		cn.cursor = (cn.cursor + dir + len(items)) % len(items)
		if !disabledChoice(items[cn.cursor]) {
			if singleChoice(el) {
				cn.choose(el, cn.cursor)
			}
			return
		}
	}
}

func (cn *interactiveCore) choose(el *Element, index int) {
	items := anyList(el.Get("items"))
	if index < 0 || index >= len(items) || disabledChoice(items[index]) {
		return
	}
	cn.cursor = index
	value := itemValueAny(&Renderer{}, items[index])
	if singleChoice(el) {
		cn.applyEdit(el, value)
		return
	}
	current := choiceValues(el, cn.fieldValue(el))
	// Do not mutate a declaration default or a previous event snapshot.
	next := make([]any, 0, len(current)+1)
	found := false
	for _, v := range current {
		if anyTextOf(v) == value {
			found = true
		} else {
			next = append(next, v)
		}
	}
	if !found {
		next = append(next, value)
	}
	cn.applyEdit(el, next)
}

// Named tab sets keep their local selection across redraws. Inline sets
// have no ID, so use their position in the current focus order.
type tabKey struct {
	id       string
	position int
}

func tabsKey(e *Element, focus int) tabKey {
	if e.ID != "" {
		return tabKey{id: e.ID}
	}
	return tabKey{position: focus}
}

func activeTab(items []*Element, value string) int {
	for i, item := range items {
		if item.String("value") == value {
			return i
		}
	}
	return 0
}

func (r *Renderer) tabsLines(e *Element, width int, focused bool) []string {
	items := e.Elements("items")
	if len(items) == 0 {
		return []string{r.styled("(no tabs)", "2")}
	}
	idx := r.focusCount - 1
	value := r.anyText(e.Get("value"))
	if local, ok := r.tabs[tabsKey(e, idx)]; ok {
		value = local
	}
	active := activeTab(items, value)
	parts := make([]string, 0, len(items))
	for i, item := range items {
		label := " " + item.String("trigger") + " "
		code := "2"
		if i == active {
			label = "[" + item.String("trigger") + "]"
			code = "1;4"
			if focused {
				r.cursor = i
				label = ">" + label
				code = "1;7"
			}
		}
		label = r.styled(truncVis(label, width), code)
		parts = append(parts, r.markTarget(label, hitSpan{elem: e, idx: idx, item: i, row1: 1, col1: visLen(label)}))
	}
	lines := wrapControls(parts, width)
	lines = append(lines, r.styled(strings.Repeat("─", width), "90"))
	return append(lines, r.renderAny(items[active].Get("content"), width)...)
}

func (cn *interactiveCore) switchTab(el *Element, focus, dir, index int) {
	items := el.Elements("items")
	if len(items) == 0 {
		return
	}
	key := tabsKey(el, focus)
	if dir != 0 {
		index = (cn.cursor + dir + len(items)) % len(items)
	}
	value := items[index].String("value")
	if _, bound := el.Get("value").(*Binding); bound {
		cn.applyEdit(el, value)
	} else {
		if cn.tabs == nil {
			cn.tabs = make(map[tabKey]string)
		}
		cn.tabs[key] = value
	}
}

// Wrap between controls, preserving the hit marker and complete label.
func wrapControls(parts []string, width int) []string {
	var lines []string
	start, used := 0, 0
	for i, part := range parts {
		n := visLen(part)
		if i > start && used+n > width {
			lines = append(lines, strings.Join(parts[start:i], " "))
			start, used = i, 0
		}
		used += n + 1
	}
	return append(lines, strings.Join(parts[start:], " "))
}

package golang

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// HTML rendering for terminal-library sub-components that previously
// fell through renderHTMLElement to renderHTMLGeneric (a <dl> dump of
// every prop): SelectItem, TabItem, Col and ScatterSeries have no
// dedicated case in html.go or render.go and are normally consumed by
// their parents (Select, Tabs, Table, ScatterChart), so used
// standalone they rendered as raw prop dumps. Also here: improved
// replacements for the inline Slider case, the shared
// CheckBox/Radio/Switch group+item cases, and htmlCarousel's text
// dots. Wire-up lines are listed in html_extra3_test.go's companion
// report; each func below is a drop-in for one switch case.

func htmlSelectItem(e *Element, state map[string]any) string {
	_ = state
	value := itemValueHTML(e)
	label := itemLabelHTML(e)
	if label == e.Type {
		label = value
	}
	// A bare <option> is not rendered by browsers outside a <select>,
	// so a standalone SelectItem previews as a disabled select holding
	// just this option (inside a real Select, html.go's Select case
	// renders items itself and never reaches this func).
	return fmt.Sprintf("<select disabled aria-label=\"%s\"><option value=\"%s\">%s</option></select>", htmlEsc(label), htmlEsc(value), htmlEsc(label))
}

func htmlTabItem(e *Element, state map[string]any) string {
	trigger := e.String("trigger")
	if trigger == "" {
		trigger = e.String("value")
	}
	// Mirrors the Tabs case (bold trigger nav + first tab's content)
	// for a lone TabItem.
	out := "<div role=\"tabpanel\"><nav><button style=\"font-weight:700\">" + htmlEsc(trigger) + "</button></nav>"
	out += renderHTMLAny(e.Get("content"), state)
	return out + "</div>"
}

func htmlCol(e *Element, state map[string]any) string {
	label := e.String("label")
	cells := anyListOf(e.Get("data"))
	if label == "" && len(cells) == 0 {
		return "<div class=\"sub\">(empty column)</div>"
	}
	// Single-column version of renderHTMLTable. Cells go through
	// renderHTMLAny (not just anyTextOf) so element/binding cells
	// render/resolve like they do elsewhere.
	class := ""
	if strings.Contains(e.String("type"), "number") {
		class = " class=\"num\""
	}
	var b strings.Builder
	b.WriteString("<table><thead><tr><th>" + htmlEsc(label) + "</th></tr></thead><tbody>")
	for _, c := range cells {
		b.WriteString(fmt.Sprintf("<tr><td%s>%s</td></tr>", class, renderHTMLAny(c, state)))
	}
	return b.String() + "</tbody></table>"
}

func htmlScatterSeries(e *Element, state map[string]any) string {
	_ = state
	ds, ok := cxDatasetFrom(&Renderer{}, e)
	if !ok || len(ds.points) == 0 {
		name := e.String("name")
		if name == "" {
			name = "(unnamed series)"
		}
		return "<div class=\"sub\">" + htmlEsc(name) + ": (no points)</div>"
	}
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range ds.points {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	if maxX == minX {
		maxX++
		minX--
	}
	if maxY == minY {
		maxY++
		minY--
	}
	const x0, x1, y0, y1 = 50.0, 620.0, 195.0, 15.0
	color := htmlChartColors[0]
	var b strings.Builder
	b.WriteString("<svg viewBox=\"0 0 640 230\" width=\"100%\" height=\"220\" role=\"img\">")
	b.WriteString(fmt.Sprintf("<line x1=\"%.0f\" y1=\"%.0f\" x2=\"%.0f\" y2=\"%.0f\" stroke=\"#555\"/>", x0, y0, x1, y0))
	b.WriteString(fmt.Sprintf("<text x=\"4\" y=\"%.0f\" fill=\"#eee\">%s</text>", y1+4, htmlEsc(cxFmtNum(maxY))))
	b.WriteString(fmt.Sprintf("<text x=\"4\" y=\"%.0f\" fill=\"#eee\">%s</text>", y0+4, htmlEsc(cxFmtNum(minY))))
	if ds.name != "" {
		b.WriteString(fmt.Sprintf("<text x=\"%.0f\" y=\"16\" fill=\"%s\">%s</text>", x1-140, color, htmlEsc(ds.name)))
	}
	for _, p := range ds.points {
		cx := x0 + (p.x-minX)/(maxX-minX)*(x1-x0)
		cy := y0 - (p.y-minY)/(maxY-minY)*(y0-y1)
		rad := 3.5
		if p.hasZ && p.z > 0 {
			rad = 3 + math.Sqrt(p.z)
			if rad > 10 {
				rad = 10
			}
			if rad < 2 {
				rad = 2
			}
		}
		b.WriteString(fmt.Sprintf("<circle cx=\"%.1f\" cy=\"%.1f\" r=\"%.1f\" fill=\"%s\"/>", cx, cy, rad, color))
	}
	return b.String() + "</svg>"
}

// htmlSlider replaces html.go's inline Slider case: it adds the value
// bubble the old case lacked (<output> beside the range input), a
// name attribute, min/max defaults matching the terminal renderer
// (0/100, max clamped above min) instead of empty min=""/max=""
// attributes, an optional step when the prop is present, and
// state-binding resolution for value like the Input case.
func htmlSlider(e *Element, state map[string]any) string {
	min := numProp(e, "min", 0)
	max := numProp(e, "max", 100)
	if max <= min {
		max = min + 1
	}
	val := numProp(e, "value", min)
	if b, ok := e.Get("value").(*Binding); ok && state != nil {
		if sv, ok2 := state[b.Name]; ok2 {
			val = anyNum(sv, val)
		}
	}
	if val < min {
		val = min
	}
	if val > max {
		val = max
	}
	fmtNum := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	nameAttr := ""
	if n := e.String("name"); n != "" {
		nameAttr = " name=\"" + htmlEsc(n) + "\""
	}
	stepAttr := ""
	if e.Get("step") != nil {
		stepAttr = " step=\"" + htmlEsc(anyTextOf(e.Get("step"))) + "\""
	}
	out := "<label>"
	if label := e.String("label"); label != "" {
		out += htmlEsc(label) + " "
	}
	out += fmt.Sprintf("<input type=\"range\"%s min=\"%s\" max=\"%s\"%s value=\"%s\">", nameAttr, fmtNum(min), fmtNum(max), stepAttr, fmtNum(val))
	out += fmt.Sprintf(" <output>%s</output>", htmlEsc(fmtNum(val)))
	return out + "</label>"
}

// htmlChoiceGroup replaces html.go's shared CheckBoxGroup/RadioGroup/
// SwitchGroup case. Fixes over the inline version: inputs now carry
// the group's name attribute (without it, rendered radios are not
// mutually exclusive in a browser), SwitchGroup inputs get
// role="switch" + aria-checked (the old code rendered them as plain
// checkboxes), and the group value resolves through state when it is
// a binding.
func htmlChoiceGroup(e *Element, state map[string]any) string {
	kind := "checkbox"
	isSwitch := e.Type == "SwitchGroup"
	if e.Type == "RadioGroup" {
		kind = "radio"
	}
	nameAttr := ""
	if n := e.String("name"); n != "" {
		nameAttr = " name=\"" + htmlEsc(n) + "\""
	}
	rawVal := e.Get("value")
	if b, ok := rawVal.(*Binding); ok && state != nil {
		if sv, ok2 := state[b.Name]; ok2 {
			rawVal = sv
		}
	}
	sel := map[string]bool{}
	for _, v := range anyListOf(rawVal) {
		sel[anyTextOf(v)] = true
	}
	var b strings.Builder
	for _, item := range anyListOf(e.Get("items")) {
		checked := false
		if el, ok := item.(*Element); ok && el != nil && el.Props != nil {
			if cv, present := el.Props.Get("checked"); present && truthy(cv) {
				checked = true
			}
		}
		if !checked && sel[itemValueHTML(item)] {
			checked = true
		}
		checkedAttr, ariaChecked, roleAttr := "", "", ""
		if checked {
			checkedAttr = " checked"
		}
		if isSwitch {
			roleAttr = " role=\"switch\""
			ariaChecked = fmt.Sprintf(" aria-checked=\"%t\"", checked)
		}
		b.WriteString(fmt.Sprintf("<label><input type=\"%s\"%s value=\"%s\"%s%s%s> %s</label> ", kind, nameAttr, htmlEsc(itemValueHTML(item)), checkedAttr, roleAttr, ariaChecked, htmlEsc(itemLabelHTML(item))))
	}
	return b.String()
}

// htmlChoiceItem replaces html.go's shared CheckBoxItem/RadioItem/
// SwitchItem case: SwitchItem gets role="switch" + aria-checked, and
// a name attribute is emitted when the item carries one.
func htmlChoiceItem(e *Element) string {
	kind := "checkbox"
	isSwitch := e.Type == "SwitchItem"
	if e.Type == "RadioItem" {
		kind = "radio"
	}
	checked := truthy(e.Get("checked"))
	checkedAttr, ariaChecked, roleAttr := "", "", ""
	if checked {
		checkedAttr = " checked"
	}
	if isSwitch {
		roleAttr = " role=\"switch\""
		ariaChecked = fmt.Sprintf(" aria-checked=\"%t\"", checked)
	}
	nameAttr := ""
	if n := e.String("name"); n != "" {
		nameAttr = " name=\"" + htmlEsc(n) + "\""
	}
	return fmt.Sprintf("<label><input type=\"%s\"%s value=\"%s\"%s%s%s> %s</label>", kind, nameAttr, htmlEsc(e.String("value")), checkedAttr, roleAttr, ariaChecked, htmlEsc(itemLabelHTML(e)))
}

// htmlCarouselPro replaces htmlCarousel: same first-slide-only
// rendering as the terminal carousel, but the "o ." text dots become
// announced slide indicators (aria-label "Slide i of n", current
// slide bold with aria-current), and an empty carousel renders the
// terminal's "(empty carousel)" placeholder instead of "".
func htmlCarouselPro(e *Element, state map[string]any) string {
	children := anyListOf(e.Get("children"))
	if len(children) == 0 {
		return "<div class=\"sub\">(empty carousel)</div>"
	}
	if len(children) == 1 {
		return renderHTMLAny(children[0], state)
	}
	var b strings.Builder
	b.WriteString("<div>" + renderHTMLAny(children[0], state))
	b.WriteString("<div class=\"sub\" role=\"group\" aria-label=\"Carousel slides\">")
	for i := range children {
		label := fmt.Sprintf("Slide %d of %d", i+1, len(children))
		if i == 0 {
			b.WriteString(fmt.Sprintf("<span aria-current=\"true\" aria-label=\"%s\" style=\"font-weight:700\">●</span> ", label))
		} else {
			b.WriteString(fmt.Sprintf("<span aria-label=\"%s\">○</span> ", label))
		}
	}
	return b.String() + "</div></div>"
}

// htmlDatePicker is ready for the DatePicker component (not yet in
// TerminalLibrary as of this writing; the parallel terminal-renderer
// work may add it). It reads only conventional props — value
// (bindable, resolved through state like Input), label, name, min,
// max — and degrades to a bare date input when they are absent, so it
// stays correct whatever subset the library spec finally declares.
func htmlDatePicker(e *Element, state map[string]any) string {
	val := anyTextOf(e.Get("value"))
	if b, ok := e.Get("value").(*Binding); ok && state != nil {
		if sv, ok2 := state[b.Name]; ok2 {
			val = anyTextOf(sv)
		}
	}
	attrs := " type=\"date\""
	if n := e.String("name"); n != "" {
		attrs += " name=\"" + htmlEsc(n) + "\""
	}
	if val != "" {
		attrs += " value=\"" + htmlEsc(val) + "\""
	}
	if mn := e.String("min"); mn != "" {
		attrs += " min=\"" + htmlEsc(mn) + "\""
	}
	if mx := e.String("max"); mx != "" {
		attrs += " max=\"" + htmlEsc(mx) + "\""
	}
	input := "<input" + attrs + ">"
	if label := e.String("label"); label != "" {
		return "<label>" + htmlEsc(label) + " " + input + "</label>"
	}
	return input
}

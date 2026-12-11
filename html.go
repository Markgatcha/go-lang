package golang

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

// RenderHTML renders a Result as a standalone HTML document with inline
// CSS: a second surface for the same element tree (like lang-core's
// channel renderers), useful for snapshots, embeds, and sharing.
func RenderHTML(result *Result) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>OpenUI Lang</title><style>")
	b.WriteString("body{font-family:system-ui,sans-serif;background:#141414;color:#eee;margin:24px;line-height:1.45}")
	b.WriteString(".card{border:1px solid #555;border-radius:10px;padding:14px;margin:10px 0}")
	b.WriteString(".sub{color:#999}table{border-collapse:collapse}td,th{border:1px solid #444;padding:4px 10px;text-align:left}")
	b.WriteString("td.num{text-align:right}input,select,textarea{background:#222;color:#eee;border:1px solid #555;border-radius:6px;padding:6px 8px}")
	b.WriteString("button{background:#333;color:#eee;border:1px solid #666;border-radius:8px;padding:6px 14px;cursor:pointer}")
	b.WriteString("button.primary{background:#0072b2;border-color:#0072b2;color:#fff}")
	b.WriteString(".callout{border-left:4px solid #56b4e9;padding:8px 12px;margin:10px 0;background:#1d1d1d}")
	b.WriteString(".tag{display:inline-block;border:1px solid #666;border-radius:999px;padding:1px 8px;font-size:.85em}")
	b.WriteString(".skeleton{background:#2a2a2a;border-radius:6px;height:14px;margin:6px 0}")
	b.WriteString(".modal{background:#1d1d1d;border:1px solid #777;border-radius:12px;padding:18px;margin:12px 0}")
	b.WriteString("pre{background:#1d1d1d;padding:10px;border-radius:8px;overflow:auto}")
	b.WriteString("</style></head><body>\n")
	if result != nil {
		b.WriteString(renderHTMLAny(result.Root, result.StateMap()))
	}
	b.WriteString("\n</body></html>\n")
	return b.String()
}

func htmlEsc(s string) string { return html.EscapeString(s) }

func renderHTMLAny(v any, state map[string]any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case *Element:
		return renderHTMLElement(t, state)
	case []any:
		var b strings.Builder
		for _, item := range t {
			b.WriteString(renderHTMLAny(item, state))
		}
		return b.String()
	case *Binding:
		if state != nil {
			if val, ok := state[t.Name]; ok {
				return htmlEsc(anyTextOf(val))
			}
		}
		return ""
	case *Object:
		var b strings.Builder
		b.WriteString("<dl>")
		for _, k := range t.Keys() {
			val, _ := t.Get(k)
			b.WriteString("<dt>" + htmlEsc(k) + "</dt><dd>" + renderHTMLAny(val, state) + "</dd>")
		}
		b.WriteString("</dl>")
		return b.String()
	case *Plan:
		return "<span>[action: " + htmlEsc(planNames(t)) + "]</span>"
	default:
		return htmlEsc(anyTextOf(v))
	}
}

func anyTextOf(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return jsString(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case *Element:
		return elementText(t)
	case *Object:
		for _, k := range []string{"label", "title", "name", "value"} {
			if val, ok := t.Get(k); ok {
				return anyTextOf(val)
			}
		}
		return ""
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, anyTextOf(item))
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(v)
	}
}

func renderHTMLElement(e *Element, state map[string]any) string {
	if e == nil {
		return ""
	}
	if e.Unknown {
		return "<div class=\"unknown\">&lt;" + htmlEsc(e.Type) + "&gt; (unknown component)</div>"
	}
	str := func(name string) string { return htmlEsc(e.String(name)) }
	elems := func(name string) string { return renderHTMLAny(anyListOf(e.Get(name)), state) }
	_ = elems
	switch e.Type {
	case "Stack":
		dir := e.String("direction")
		if dir == "" {
			dir = "column"
		}
		gap := int(anyNum(e.Get("gap"), 0)) * 8
		return fmt.Sprintf("<div style=\"display:flex;flex-direction:%s;gap:%dpx\">%s</div>", dir, gap, renderHTMLAny(e.Get("children"), state))
	case "Card":
		variant := e.String("variant")
		color := "#555"
		switch variant {
		case "info":
			color = "#56b4e9"
		case "success":
			color = "#009e73"
		case "warning":
			color = "#e69f00"
		case "error", "danger":
			color = "#d55e00"
		}
		return fmt.Sprintf("<div class=\"card\" style=\"border-color:%s\">%s</div>", color, renderHTMLAny(e.Get("children"), state))
	case "CardHeader", "Header", "InlineHeader":
		out := "<h2>" + str("title") + "</h2>"
		if sub := e.String("subtitle"); sub != "" {
			out += "<p class=\"sub\">" + htmlEsc(sub) + "</p>"
		}
		return out
	case "TextContent", "Label":
		size := e.String("size")
		style := ""
		if strings.Contains(size, "heavy") {
			style = "font-weight:700;font-size:1.3em"
		} else if strings.Contains(size, "large") {
			style = "font-size:1.25em"
		} else if size == "small" {
			style = "font-size:.85em;color:#bbb"
		}
		return fmt.Sprintf("<p style=\"%s\">%s</p>", style, htmlEsc(anyTextOf(e.Get("text"))))
	case "Form":
		return "<form onsubmit=\"return false\">" + renderHTMLAny(e.Get("fields"), state) + renderHTMLAny(e.Get("buttons"), state) + "</form>"
	case "FormControl":
		out := ""
		if label := e.String("label"); label != "" {
			out += "<label>" + htmlEsc(label) + " "
		}
		out += renderHTMLAny(e.Get("input"), state)
		if label := e.String("label"); label != "" {
			out += "</label>"
		}
		if hint := e.String("hint"); hint != "" {
			out += "<div class=\"sub\">" + htmlEsc(hint) + "</div>"
		}
		return out
	case "Input":
		val := anyTextOf(e.Get("value"))
		if b, ok := e.Get("value").(*Binding); ok {
			if state != nil {
				if sv, ok2 := state[b.Name]; ok2 {
					val = anyTextOf(sv)
				}
			}
		}
		typ := e.String("type")
		if typ == "" {
			typ = "text"
		}
		return fmt.Sprintf("<input name=\"%s\" type=\"%s\" placeholder=\"%s\" value=\"%s\">", str("name"), htmlEsc(typ), str("placeholder"), htmlEsc(val))
	case "TextArea":
		val := anyTextOf(e.Get("value"))
		return fmt.Sprintf("<textarea name=\"%s\" placeholder=\"%s\">%s</textarea>", str("name"), str("placeholder"), htmlEsc(val))
	case "Select":
		out := "<select name=\"" + str("name") + "\">"
		selected := anyTextOf(e.Get("value"))
		for _, item := range anyListOf(e.Get("items")) {
			label := itemLabelHTML(item)
			value := itemValueHTML(item)
			sel := ""
			if label == selected || value == selected {
				sel = " selected"
			}
			out += fmt.Sprintf("<option value=\"%s\"%s>%s</option>", htmlEsc(value), sel, htmlEsc(label))
		}
		return out + "</select>"
	case "Button":
		action := ""
		if plan, ok := e.Get("action").(*Plan); ok && len(plan.Steps) > 0 {
			step := plan.Steps[0]
			arg := ""
			if len(step.Args) > 0 {
				arg = anyTextOf(step.Args[0])
			}
			action = fmt.Sprintf(" data-action=\"%s:%s\"", htmlEsc(step.Name), htmlEsc(arg))
		}
		class := ""
		if e.String("variant") == "primary" {
			class = " class=\"primary\""
		}
		return fmt.Sprintf("<button%s%s>%s</button>", class, action, str("label"))
	case "Buttons":
		dir := e.String("direction")
		if dir == "" {
			dir = "row"
		}
		return fmt.Sprintf("<div style=\"display:flex;flex-direction:%s;gap:8px\">%s</div>", dir, renderHTMLAny(e.Get("buttons"), state))
	case "Tabs":
		items := e.Elements("items")
		if len(items) == 0 {
			return ""
		}
		var b strings.Builder
		b.WriteString("<div><nav>")
		for i, it := range items {
			style := ""
			if i == 0 {
				style = " style=\"font-weight:700\""
			}
			b.WriteString(fmt.Sprintf("<button%s>%s</button> ", style, htmlEsc(it.String("trigger"))))
		}
		b.WriteString("</nav>")
		b.WriteString(renderHTMLAny(items[0].Get("content"), state))
		b.WriteString("</div>")
		return b.String()
	case "Table":
		return renderHTMLTable(e, state)
	case "BarChart":
		return renderHTMLBars(e, state, false)
	case "LineChart":
		return renderHTMLBars(e, state, true)
	case "Series":
		return "<div>" + htmlEsc(e.String("name")) + ": " + htmlEsc(anyTextOf(e.Get("data"))) + "</div>"
	case "Metric":
		trend := e.String("trend")
		trendHTML := ""
		if trend != "" {
			color := "#999"
			if strings.HasPrefix(trend, "+") {
				color = "#009e73"
			} else if strings.HasPrefix(trend, "-") {
				color = "#d55e00"
			}
			trendHTML = fmt.Sprintf(" <span style=\"color:%s\">%s</span>", color, htmlEsc(trend))
		}
		return fmt.Sprintf("<div><strong style=\"font-size:1.4em\">%s</strong>%s<div class=\"sub\">%s</div></div>", htmlEsc(anyTextOf(e.Get("value"))), trendHTML, str("label"))
	case "Callout":
		variant := e.String("variant")
		icon := "-"
		switch variant {
		case "info":
			icon = "i"
		case "success":
			icon = "+"
		case "warning":
			icon = "!"
		case "error", "danger":
			icon = "x"
		}
		out := "<div class=\"callout\"><strong>(" + icon + ") " + str("title") + "</strong>"
		out += renderHTMLAny(e.Get("body"), state)
		return out + "</div>"
	case "Tag":
		return "<span class=\"tag\">" + str("label") + "</span>"
	case "Modal":
		open := e.Get("open")
		if b, ok := open.(*Binding); ok && state != nil {
			open = state[b.Name]
		}
		if !truthy(open) {
			return ""
		}
		return "<div class=\"modal\"><h2>" + str("title") + "</h2>" + renderHTMLAny(e.Get("children"), state) + "</div>"
	case "Slider":
		return fmt.Sprintf("<label>%s <input type=\"range\" min=\"%s\" max=\"%s\" value=\"%s\"></label>",
			str("label"), htmlEsc(anyTextOf(e.Get("min"))), htmlEsc(anyTextOf(e.Get("max"))), htmlEsc(anyTextOf(e.Get("value"))))
	case "CheckBoxGroup", "RadioGroup", "SwitchGroup":
		kind := "checkbox"
		if e.Type == "RadioGroup" {
			kind = "radio"
		}
		var b strings.Builder
		sel := map[string]bool{}
		for _, v := range anyListOf(e.Get("value")) {
			sel[anyTextOf(v)] = true
		}
		for _, item := range anyListOf(e.Get("items")) {
			checked := ""
			if el, ok := item.(*Element); ok {
				if cv, present := el.Props.Get("checked"); present && truthy(cv) {
					checked = " checked"
				}
			}
			if checked == "" && sel[itemValueHTML(item)] {
				checked = " checked"
			}
			b.WriteString(fmt.Sprintf("<label><input type=\"%s\" value=\"%s\"%s> %s</label> ", kind, htmlEsc(itemValueHTML(item)), checked, htmlEsc(itemLabelHTML(item))))
		}
		return b.String()
	case "CheckBoxItem", "RadioItem", "SwitchItem":
		kind := "checkbox"
		if e.Type == "RadioItem" {
			kind = "radio"
		}
		checked := ""
		if truthy(e.Get("checked")) {
			checked = " checked"
		}
		return fmt.Sprintf("<label><input type=\"%s\" value=\"%s\"%s> %s</label>", kind, str("value"), checked, htmlEsc(itemLabelHTML(e)))
	case "Image":
		return fmt.Sprintf("<img src=\"%s\" alt=\"%s\">", str("src"), str("alt"))
	case "CodeBlock":
		return "<pre>" + htmlEsc(e.String("code")) + "</pre>"
	case "ListBlock":
		return "<ul>" + htmlListItems(e.Get("items"), state) + "</ul>"
	case "ListItem":
		return "<ul><li>" + renderHTMLAny(e.Get("text"), state) + "</li></ul>"
	case "Steps":
		return "<ol>" + htmlListItems(e.Get("items"), state) + "</ol>"
	case "Skeleton":
		n := int(anyNum(e.Get("lines"), 3))
		if n < 1 {
			n = 1
		}
		if n > 10 {
			n = 10
		}
		return strings.Repeat("<div class=\"skeleton\"></div>", n)
	case "IconText":
		text := e.String("title")
		if text == "" {
			text = strings.TrimSpace(e.String("icon") + " " + e.String("tone"))
		}
		if sub := e.String("subtitle"); sub != "" {
			text += " - " + sub
		}
		return "<span>" + htmlEsc(text) + "</span>"
	case "Icon":
		return "<span>[" + str("name") + "]</span>"
	case "Divider", "Separator":
		return "<hr>"
	case "Spacer":
		n := int(anyNum(e.Get("count"), 1)) * 12
		if n < 0 {
			n = 0
		}
		return fmt.Sprintf("<div style=\"height:%dpx\"></div>", n)
	case "Text":
		return htmlTextLine(e, false)
	case "BoldText":
		return htmlTextLine(e, true)
	case "TextCallout":
		return htmlTextCallout(e)
	case "TagBlock":
		return htmlTagBlock(e)
	case "Chips":
		return htmlChips(e, state)
	case "ChipItem":
		return htmlChipItem(e)
	case "IconButton":
		return htmlIconButton(e)
	case "Accordion":
		return htmlAccordionHTML(e, state)
	case "AccordionItem":
		return htmlAccordionItemHTML(e, state, true)
	case "MetricIndicatorInline":
		return htmlMetricIndicator(e, false)
	case "MetricIndicatorWithStrikethrough":
		return htmlMetricIndicator(e, true)
	case "HorizontalBarChart":
		return renderHTMLBars(e, state, false)
	case "PieChart", "SingleStackedBarChart":
		return htmlPie(e)
	case "AreaChart":
		return renderHTMLBars(e, state, true)
	case "RadarChart":
		return htmlRadar(e)
	case "RadialChart":
		return htmlRadial(e)
	case "ScatterChart":
		return htmlScatter(e)
	case "ImageBlock":
		return htmlImageBlock(e)
	case "ImageGallery":
		return htmlImageGallery(e)
	case "ImageText":
		return htmlImageText(e, false)
	case "ImageTextLarge":
		return htmlImageText(e, true)
	case "StepsItem":
		return "<li><strong>" + str("title") + "</strong> " + htmlEsc(e.String("details")) + "</li>"
	case "OptionCard":
		return htmlOptionCardLine(e, false)
	case "OptionCards":
		return htmlOptionCards(e)
	case "Carousel":
		return htmlCarousel(e, state)
	case "MarkDownRenderer":
		return htmlMarkdown(e)
	case "EntityList":
		return htmlEntityList(e, state)
	case "SnippetCardBlock":
		return htmlCardBlock(e, state, "SnippetCardItem")
	case "SnippetCardItem":
		return htmlSnippetItem(e)
	case "OverviewCardBlock":
		return htmlCardBlock(e, state, "OverviewCardItem")
	case "OverviewCardItem":
		return htmlOverviewItem(e)
	case "ContextCardBlock":
		return htmlCardBlock(e, state, "ContextCardItem")
	case "ContextCardItem":
		return htmlContextItem(e)
	case "CompositeCardBlock":
		return htmlCardBlock(e, state, "CompositeCardItem")
	case "CompositeCardItem":
		return htmlCompositeItem(e, state)
	case "VisualCardBlock":
		return htmlCardBlock(e, state, "VisualCardItem")
	case "VisualCardItem":
		return htmlVisualItem(e)
	case "Slice":
		return htmlSlice(e)
	case "Point":
		return htmlPoint(e)
	default:
		return renderHTMLGeneric(e, state)
	}
}

func htmlListItems(v any, state map[string]any) string {
	var b strings.Builder
	for _, item := range anyListOf(v) {
		b.WriteString("<li>" + renderHTMLAny(item, state) + "</li>")
	}
	return b.String()
}

func renderHTMLGeneric(e *Element, state map[string]any) string {
	var b strings.Builder
	b.WriteString("<div>&lt;" + htmlEsc(e.Type) + "&gt;<dl>")
	if e.Props != nil {
		for _, k := range e.Props.Keys() {
			val, _ := e.Props.Get(k)
			b.WriteString("<dt>" + htmlEsc(k) + "</dt><dd>" + renderHTMLAny(val, state) + "</dd>")
		}
	}
	b.WriteString("</dl></div>")
	return b.String()
}

func renderHTMLTable(e *Element, state map[string]any) string {
	cols := e.Elements("columns")
	if len(cols) == 0 {
		return ""
	}
	type colData struct {
		label string
		cells []any
		typ   string
	}
	var defs []colData
	nrows := 0
	for _, c := range cols {
		cd := colData{label: c.String("label"), typ: c.String("type")}
		cd.cells = anyListOf(c.Get("data"))
		if len(cd.cells) > nrows {
			nrows = len(cd.cells)
		}
		defs = append(defs, cd)
	}
	var b strings.Builder
	b.WriteString("<table><thead><tr>")
	for _, cd := range defs {
		b.WriteString("<th>" + htmlEsc(cd.label) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for ri := 0; ri < nrows; ri++ {
		b.WriteString("<tr>")
		for _, cd := range defs {
			class := ""
			if strings.Contains(cd.typ, "number") {
				class = " class=\"num\""
			}
			cell := ""
			if ri < len(cd.cells) {
				cell = htmlEsc(anyTextOf(cd.cells[ri]))
			}
			b.WriteString(fmt.Sprintf("<td%s>%s</td>", class, cell))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	_ = state
	return b.String()
}

var htmlChartColors = []string{"#e69f00", "#56b4e9", "#009e73", "#f0e442", "#0072b2", "#d55e00", "#cc79a7"}

func renderHTMLBars(e *Element, state map[string]any, line bool) string {
	labels, series := parseChartAny(&Renderer{}, e.Get("labels"), e.Get("series"))
	if line {
		return renderHTMLLine(e, labels, series)
	}
	maxV := 0.0
	for _, s := range series {
		for _, v := range s.vals {
			if v > maxV {
				maxV = v
			}
		}
	}
	var b strings.Builder
	for si, s := range series {
		color := htmlChartColors[si%len(htmlChartColors)]
		if s.name != "" {
			b.WriteString("<div class=\"sub\">" + htmlEsc(s.name) + "</div>")
		}
		for i, val := range s.vals {
			label := ""
			if i < len(labels) {
				label = labels[i]
			}
			pct := 0.0
			if maxV > 0 {
				pct = val / maxV * 100
			}
			b.WriteString(fmt.Sprintf("<div style=\"display:flex;align-items:center;gap:8px;margin:4px 0\"><span style=\"min-width:70px\">%s</span><span style=\"display:block;height:14px;background:%s;width:%.1f%%\"></span><span>%s</span></div>",
				htmlEsc(label), color, pct, htmlEsc(strconv.FormatFloat(val, 'f', -1, 64))))
		}
	}
	return b.String()
}

func renderHTMLLine(e *Element, labels []string, series []chartSeries) string {
	maxV, minV := 0.0, 0.0
	first := true
	for _, s := range series {
		for _, v := range s.vals {
			if first || v > maxV {
				maxV = v
			}
			if first || v < minV {
				minV = v
			}
			first = false
		}
	}
	if maxV == minV {
		maxV++
		minV--
	}
	var b strings.Builder
	b.WriteString("<svg viewBox=\"0 0 640 220\" width=\"100%\" height=\"220\" role=\"img\">")
	b.WriteString("<line x1=\"40\" y1=\"200\" x2=\"630\" y2=\"200\" stroke=\"#555\"/>")
	b.WriteString(fmt.Sprintf("<text x=\"4\" y=\"20\" fill=\"#eee\">%s</text>", htmlEsc(strconv.FormatFloat(maxV, 'f', -1, 64))))
	b.WriteString(fmt.Sprintf("<text x=\"4\" y=\"205\" fill=\"#eee\">%s</text>", htmlEsc(strconv.FormatFloat(minV, 'f', -1, 64))))
	for si, s := range series {
		color := htmlChartColors[si%len(htmlChartColors)]
		pts := make([]string, 0, len(s.vals))
		for i, v := range s.vals {
			x := 40.0
			if len(s.vals) > 1 {
				x = 40 + float64(i)/float64(len(s.vals)-1)*590
			}
			y := 200 - (v-minV)/(maxV-minV)*180
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
		}
		b.WriteString(fmt.Sprintf("<polyline fill=\"none\" stroke=\"%s\" stroke-width=\"2\" points=\"%s\"/>", color, strings.Join(pts, " ")))
		if s.name != "" {
			b.WriteString(fmt.Sprintf("<text x=\"%d\" y=\"16\" fill=\"%s\">%s</text>", 500+si*10, color, htmlEsc(s.name)))
		}
	}
	for i, lab := range labels {
		x := 40.0
		if len(labels) > 1 {
			x = 40 + float64(i)/float64(len(labels)-1)*590
		}
		b.WriteString(fmt.Sprintf("<text x=\"%.1f\" y=\"216\" fill=\"#999\" text-anchor=\"middle\">%s</text>", x, htmlEsc(lab)))
	}
	b.WriteString("</svg>")
	return b.String()
}

func anyListOf(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	default:
		return []any{t}
	}
}

func itemLabelHTML(v any) string {
	switch t := v.(type) {
	case *Element:
		if s := t.String("label"); s != "" {
			return s
		}
		if s := t.String("value"); s != "" {
			return s
		}
		return t.Type
	case *Object:
		for _, k := range []string{"label", "title", "name", "value"} {
			if val, ok := t.Get(k); ok {
				return anyTextOf(val)
			}
		}
		return ""
	default:
		return anyTextOf(v)
	}
}

func itemValueHTML(v any) string {
	switch t := v.(type) {
	case *Element:
		if s := t.String("value"); s != "" {
			return s
		}
		return itemLabelHTML(t)
	case *Object:
		if val, ok := t.Get("value"); ok {
			return anyTextOf(val)
		}
		return itemLabelHTML(t)
	default:
		return anyTextOf(v)
	}
}

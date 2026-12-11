package golang

import (
	"fmt"
	"strconv"
	"strings"
)

// HTML rendering for the additional standard-library components
// (terminal counterparts live in components_extra.go).

func htmlTextLine(e *Element, bold bool) string {
	inner := htmlEsc(anyTextOf(e.Get("value")))
	if bold {
		inner = "<strong>" + inner + "</strong>"
	}
	if sub := e.String("subtext"); sub != "" {
		inner += " <span class=\"sub\">" + htmlEsc(sub) + "</span>"
	}
	return "<p>" + inner + "</p>"
}

func htmlTextCallout(e *Element) string {
	out := "<div class=\"callout\">"
	if t := e.String("title"); t != "" {
		out += "<strong>" + htmlEsc(t) + "</strong>"
	}
	if d := e.String("description"); d != "" {
		out += "<p>" + htmlEsc(d) + "</p>"
	}
	return out + "</div>"
}

func htmlTagBlock(e *Element) string {
	var b strings.Builder
	for _, t := range anyListOf(e.Get("tags")) {
		b.WriteString("<span class=\"tag\">" + htmlEsc(anyTextOf(t)) + "</span> ")
	}
	return b.String()
}

func htmlChips(e *Element, state map[string]any) string {
	sel := map[string]bool{}
	for _, v := range anyListOf(e.Get("defaultValue")) {
		sel[anyTextOf(v)] = true
	}
	typ := "checkbox"
	if e.String("type") == "single" {
		typ = "radio"
	}
	var b strings.Builder
	for _, item := range anyListOf(e.Get("items")) {
		checked := ""
		if sel[itemValueHTML(item)] {
			checked = " checked"
		}
		b.WriteString(fmt.Sprintf("<label class=\"tag\"><input type=\"%s\" value=\"%s\"%s> %s</label> ", typ, htmlEsc(itemValueHTML(item)), checked, htmlEsc(itemLabelHTML(item))))
	}
	return b.String()
}

func htmlChipItem(e *Element) string {
	checked := ""
	if truthy(e.Get("checked")) {
		checked = " checked"
	}
	return fmt.Sprintf("<label class=\"tag\"><input type=\"checkbox\" value=\"%s\"%s> %s</label>", htmlEsc(e.String("value")), checked, htmlEsc(itemLabelHTML(e)))
}

func htmlIconButton(e *Element) string {
	icon := anyTextOf(e.Get("icon"))
	if el, ok := e.Get("icon").(*Element); ok && el != nil && el.String("name") != "" {
		icon = el.String("name")
	}
	if icon == "" {
		icon = e.String("name")
	}
	class := ""
	if e.String("variant") == "primary" {
		class = " class=\"primary\""
	}
	return fmt.Sprintf("<button%s aria-label=\"%s\">%s</button>", class, htmlEsc(e.String("name")), htmlEsc(icon))
}

func htmlAccordionItemHTML(e *Element, state map[string]any, open bool) string {
	openAttr := ""
	if open {
		openAttr = " open"
	}
	return "<details" + openAttr + "><summary>" + htmlEsc(e.String("trigger")) + "</summary>" + renderHTMLAny(e.Get("content"), state) + "</details>"
}

func htmlAccordionHTML(e *Element, state map[string]any) string {
	items := e.Elements("items")
	if len(items) == 0 {
		for _, it := range anyListOf(e.Get("items")) {
			if el, ok := it.(*Element); ok {
				items = append(items, el)
			}
		}
	}
	var b strings.Builder
	for i, item := range items {
		b.WriteString(htmlAccordionItemHTML(item, state, i == 0))
	}
	return b.String()
}

func htmlMetricIndicator(e *Element, strike bool) string {
	out := "<div><strong style=\"font-size:1.2em\">" + htmlEsc(anyTextOf(e.Get("value"))) + "</strong>"
	if strike && e.String("previousValue") != "" {
		out += " <s class=\"sub\">" + htmlEsc(e.String("previousValue")) + "</s>"
	}
	if tr := metricTrendText(&Renderer{}, e.Get("trend")); tr != "" {
		out += " <span>" + htmlEsc(tr) + "</span>"
	}
	if sub := e.String("subtext"); sub != "" {
		out += "<div class=\"sub\">" + htmlEsc(sub) + "</div>"
	}
	return out + "</div>"
}

func htmlPie(e *Element) string {
	labels := anyListOf(e.Get("labels"))
	values := anyListOf(e.Get("values"))
	if len(values) == 0 {
		if s := anyListOf(e.Get("series")); len(s) > 0 {
			if el, ok := s[0].(*Element); ok {
				values = anyListOf(el.Get("data"))
			}
		}
	}
	total := 0.0
	nums := make([]float64, len(values))
	for i, v := range values {
		nums[i] = anyNum(v, 0)
		if nums[i] > 0 {
			total += nums[i]
		}
	}
	if total <= 0 {
		return "<div class=\"sub\">(empty chart)</div>"
	}
	var b strings.Builder
	b.WriteString("<div style=\"display:flex;height:18px;border-radius:6px;overflow:hidden\">")
	for i, n := range nums {
		if n <= 0 {
			continue
		}
		pct := n / total * 100
		b.WriteString(fmt.Sprintf("<span style=\"background:%s;width:%.2f%%\"></span>", htmlChartColors[i%len(htmlChartColors)], pct))
	}
	b.WriteString("</div><div>")
	for i, n := range nums {
		label := ""
		if i < len(labels) {
			label = anyTextOf(labels[i])
		}
		pct := int(n/total*100 + 0.5)
		b.WriteString(fmt.Sprintf("<span style=\"color:%s\">■</span> %s (%s%%) ", htmlChartColors[i%len(htmlChartColors)], htmlEsc(label), strconv.Itoa(pct)))
	}
	return b.String() + "</div>"
}

func htmlImageBlock(e *Element) string {
	out := "<figure><img src=\"" + htmlEsc(e.String("src")) + "\" alt=\"" + htmlEsc(e.String("alt")) + "\">"
	if alt := e.String("alt"); alt != "" {
		out += "<figcaption class=\"sub\">" + htmlEsc(alt) + "</figcaption>"
	}
	return out + "</figure>"
}

func htmlImageGallery(e *Element) string {
	var b strings.Builder
	b.WriteString("<div style=\"display:flex;gap:12px;flex-wrap:wrap\">")
	for _, it := range anyListOf(e.Get("images")) {
		el := imageElementFrom(it)
		caption := el.String("details")
		if caption == "" {
			caption = el.String("alt")
		}
		b.WriteString("<figure><img src=\"" + htmlEsc(el.String("src")) + "\" alt=\"" + htmlEsc(el.String("alt")) + "\" style=\"max-height:160px\">")
		if caption != "" {
			b.WriteString("<figcaption class=\"sub\">" + htmlEsc(caption) + "</figcaption>")
		}
		b.WriteString("</figure>")
	}
	return b.String() + "</div>"
}

func htmlImageText(e *Element, large bool) string {
	dir := "row"
	if large || e.String("layout") == "vertical" {
		dir = "column"
	}
	title := "<div><strong>" + htmlEsc(e.String("title")) + "</strong>"
	if sub := e.String("subtitle"); sub != "" {
		title += "<div class=\"sub\">" + htmlEsc(sub) + "</div>"
	}
	title += "</div>"
	return "<div style=\"display:flex;flex-direction:" + dir + ";gap:12px;align-items:center\"><img src=\"" + htmlEsc(e.String("src")) + "\" alt=\"" + htmlEsc(e.String("alt")) + "\" style=\"max-height:200px\">" + title + "</div>"
}

func htmlOptionCardLine(e *Element, selected bool) string {
	mark := "[ ]"
	if selected {
		mark = "[x]"
	}
	out := "<div class=\"tag\">" + mark + " <strong>" + htmlEsc(e.String("title")) + "</strong>"
	if sub := e.String("subtitle"); sub != "" {
		out += " <span class=\"sub\">" + htmlEsc(sub) + "</span>"
	}
	return out + "</div>"
}

func htmlOptionCards(e *Element) string {
	selected := anyTextOf(e.Get("defaultValue"))
	var b strings.Builder
	for _, it := range anyListOf(e.Get("items")) {
		if el, ok := it.(*Element); ok {
			b.WriteString(htmlOptionCardLine(el, el.String("value") == selected))
		}
	}
	return b.String()
}

func htmlCarousel(e *Element, state map[string]any) string {
	children := anyListOf(e.Get("children"))
	if len(children) == 0 {
		return ""
	}
	dots := "o"
	for i := 1; i < len(children); i++ {
		dots += " ."
	}
	return renderHTMLAny(children[0], state) + "<div class=\"sub\">" + dots + "</div>"
}

func htmlMarkdown(e *Element) string {
	text := anyTextOf(e.Get("textMarkdown"))
	if text == "" {
		text = e.String("text")
	}
	var b strings.Builder
	inCode := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inCode = !inCode
			continue
		}
		esc := htmlEsc(stripMarkdownInline(line))
		switch {
		case inCode:
			b.WriteString("<pre>" + esc + "</pre>")
		case strings.HasPrefix(line, "# "):
			b.WriteString("<h3>" + htmlEsc(stripMarkdownInline(strings.TrimSpace(line[2:]))) + "</h3>")
		case strings.HasPrefix(line, "## "):
			b.WriteString("<h4>" + htmlEsc(stripMarkdownInline(strings.TrimSpace(line[3:]))) + "</h4>")
		case strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* "):
			b.WriteString("<li>" + htmlEsc(stripMarkdownInline(strings.TrimSpace(line[2:]))) + "</li>")
		case line != "":
			b.WriteString("<p>" + esc + "</p>")
		}
	}
	return b.String()
}

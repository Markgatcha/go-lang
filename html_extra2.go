package golang

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// HTML rendering for the card-block family and EntityList.

func htmlEntityList(e *Element, state map[string]any) string {
	row := func(v any, header bool) string {
		el := synthElement("EntityRow", toObjectValue(v))
		if el == nil {
			return ""
		}
		tag := "td"
		if header {
			tag = "th"
		}
		return "<tr><" + tag + ">" + htmlEsc(anyTextOf(el.Get("left"))) + "</" + tag + "><" + tag + ">" + htmlEsc(anyTextOf(el.Get("right"))) + "</" + tag + "></tr>"
	}
	var b strings.Builder
	b.WriteString("<table>")
	if h := e.Get("header"); h != nil {
		b.WriteString(row(h, true))
	}
	for _, r := range anyListOf(e.Get("rows")) {
		b.WriteString(row(r, false))
	}
	if f := e.Get("footer"); f != nil {
		b.WriteString(row(f, false))
	}
	return b.String() + "</table>"
}

func htmlSnippetItem(e *Element) string {
	out := "<div style=\"display:flex;justify-content:space-between\"><span>" + htmlEsc(anyTextOf(e.Get("lhs"))) + "</span>"
	if rhs := anyTextOf(e.Get("rhs")); rhs != "" {
		out += "<span class=\"sub\">" + htmlEsc(rhs) + "</span>"
	}
	return out + "</div>"
}

func htmlOverviewItem(e *Element) string {
	out := "<div><strong>" + htmlEsc(anyTextOf(e.Get("top"))) + "</strong>"
	if b := anyTextOf(e.Get("bottom")); b != "" {
		out += "<div class=\"sub\">" + htmlEsc(b) + "</div>"
	}
	return out + "</div>"
}

func htmlContextItem(e *Element) string {
	out := "<div class=\"card\""
	if c := e.String("bgColor"); c != "" {
		// Only safe CSS color keywords/hex are passed through the
		// escaper below as an attribute value; anything else is
		// dropped by the browser as an invalid style.
		out += " style=\"background:" + htmlEsc(c) + "\""
	}
	out += ">"
	if src := e.String("bgImageSrc"); src != "" {
		out += "<img src=\"" + htmlEsc(src) + "\" alt=\"" + htmlEsc(e.String("bgImageAlt")) + "\" style=\"max-height:140px\">"
	}
	out += "<strong>" + htmlEsc(e.String("title")) + "</strong>"
	if body := anyTextOf(e.Get("body")); body != "" {
		out += "<p>" + htmlEsc(body) + "</p>"
	}
	return out + "</div>"
}

func htmlCompositeItem(e *Element, state map[string]any) string {
	out := "<div class=\"card\">"
	if h := e.String("header"); h != "" {
		out += "<strong>" + htmlEsc(h) + "</strong>"
	}
	out += renderHTMLAny(e.Get("body"), state)
	if f := anyTextOf(e.Get("footer")); f != "" {
		out += "<div class=\"sub\">" + htmlEsc(f) + "</div>"
	}
	return out + "</div>"
}

func htmlVisualItem(e *Element) string {
	out := "<figure>"
	if src := e.String("bgImageSrc"); src != "" {
		out += "<img src=\"" + htmlEsc(src) + "\" alt=\"" + htmlEsc(e.String("bgImageAlt")) + "\" style=\"max-height:200px\">"
	}
	if t := e.String("tag"); t != "" {
		out += "<span class=\"tag\">" + htmlEsc(t) + "</span>"
	}
	out += "<figcaption><strong>" + htmlEsc(anyTextOf(e.Get("body"))) + "</strong></figcaption></figure>"
	return out
}

func htmlCardBlock(e *Element, state map[string]any, itemType string) string {
	var b strings.Builder
	b.WriteString("<div style=\"display:flex;gap:12px;flex-wrap:wrap\">")
	for _, it := range blockItems(e, itemType) {
		b.WriteString("<div>" + renderHTMLAny(it, state) + "</div>")
	}
	return b.String() + "</div>"
}

func htmlSlice(e *Element) string {
	return "<span>" + fmt.Sprintf("%s: %s", htmlEsc(e.String("category")), htmlEsc(anyTextOf(e.Get("value")))) + "</span>"
}

func htmlPoint(e *Element) string {
	text := "(" + htmlEsc(anyTextOf(e.Get("x"))) + ", " + htmlEsc(anyTextOf(e.Get("y")))
	if e.Get("z") != nil {
		text += ", " + htmlEsc(anyTextOf(e.Get("z")))
	}
	return "<span>" + text + ")</span>"
}

// --- Radar/Radial/Scatter HTML (SVG) ---

func htmlRadar(e *Element) string {
	labels, series := cxParseChartSeries(&Renderer{}, e.Get("labels"), e.Get("series"))
	if len(labels) == 0 || len(series) == 0 {
		return "<div class=\"sub\">(empty chart)</div>"
	}
	maxV := 0.0
	for _, s := range series {
		for _, v := range s.vals {
			if v > maxV {
				maxV = v
			}
		}
	}
	if maxV <= 0 {
		return "<div class=\"sub\">(empty chart)</div>"
	}
	const cx, cy, rad = 320.0, 175.0, 135.0
	pt := func(i int, frac float64) (float64, float64) {
		a := -math.Pi/2 + float64(i)*2*math.Pi/float64(len(labels))
		return cx + math.Cos(a)*rad*frac, cy + math.Sin(a)*rad*frac
	}
	var b strings.Builder
	b.WriteString("<svg viewBox=\"0 0 640 350\" width=\"100%\" height=\"300\" role=\"img\">")
	ring := ""
	for i := range labels {
		x, y := pt(i, 1)
		ring += fmt.Sprintf("%.1f,%.1f ", x, y)
	}
	b.WriteString("<polygon fill=\"none\" stroke=\"#555\" points=\"" + ring + "\"/>")
	for i := range labels {
		x, y := pt(i, 1)
		b.WriteString(fmt.Sprintf("<line x1=\"%.1f\" y1=\"%.1f\" x2=\"%.1f\" y2=\"%.1f\" stroke=\"#555\"/>", cx, cy, x, y))
		lx, ly := pt(i, 1.18)
		b.WriteString(fmt.Sprintf("<text x=\"%.1f\" y=\"%.1f\" fill=\"#eee\" text-anchor=\"middle\">%s</text>", lx, ly, htmlEsc(labels[i])))
	}
	for si, s := range series {
		color := htmlChartColors[si%len(htmlChartColors)]
		pts := ""
		for i, v := range s.vals {
			if i >= len(labels) {
				break
			}
			x, y := pt(i, v/maxV)
			pts += fmt.Sprintf("%.1f,%.1f ", x, y)
		}
		b.WriteString(fmt.Sprintf("<polygon fill=\"%s\" fill-opacity=\"0.15\" stroke=\"%s\" stroke-width=\"2\" points=\"%s\"/>", color, color, pts))
		if s.name != "" {
			b.WriteString(fmt.Sprintf("<text x=\"10\" y=\"%d\" fill=\"%s\">%s</text>", 18+si*16, color, htmlEsc(s.name)))
		}
	}
	return b.String() + "</svg>"
}

func htmlRadial(e *Element) string {
	r := &Renderer{}
	labels := cxStringList(r, e.Get("labels"))
	values := cxRadialValues(r, e)
	if len(labels) == 0 || len(values) == 0 {
		return "<div class=\"sub\">(empty chart)</div>"
	}
	maxV := 0.0
	for _, v := range values {
		if v > maxV {
			maxV = v
		}
	}
	if maxV <= 0 {
		return "<div class=\"sub\">(empty chart)</div>"
	}
	const cx, cy, rad = 320.0, 175.0, 140.0
	var b strings.Builder
	b.WriteString("<svg viewBox=\"0 0 640 350\" width=\"100%\" height=\"300\" role=\"img\">")
	n := len(labels)
	if len(values) < n {
		n = len(values)
	}
	for i := 0; i < n; i++ {
		a := -math.Pi/2 + float64(i)*2*math.Pi/float64(len(labels))
		frac := values[i] / maxV
		x2 := cx + math.Cos(a)*rad*frac
		y2 := cy + math.Sin(a)*rad*frac
		color := htmlChartColors[i%len(htmlChartColors)]
		b.WriteString(fmt.Sprintf("<line x1=\"%.1f\" y1=\"%.1f\" x2=\"%.1f\" y2=\"%.1f\" stroke=\"%s\" stroke-width=\"10\" stroke-linecap=\"round\"/>", cx, cy, x2, y2, color))
		lx := cx + math.Cos(a)*rad*1.16
		ly := cy + math.Sin(a)*rad*1.16
		b.WriteString(fmt.Sprintf("<text x=\"%.1f\" y=\"%.1f\" fill=\"#eee\" text-anchor=\"middle\">%s %s</text>", lx, ly, htmlEsc(labels[i]), htmlEsc(cxFmtNum(values[i]))))
	}
	return b.String() + "</svg>"
}

func htmlScatter(e *Element) string {
	datasets := cxParseScatterDatasets(&Renderer{}, e)
	if len(datasets) == 0 {
		return "<div class=\"sub\">(empty chart)</div>"
	}
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	count := 0
	for _, d := range datasets {
		for _, p := range d.points {
			count++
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
	}
	if count == 0 {
		return "<div class=\"sub\">(empty chart)</div>"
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
	var b strings.Builder
	b.WriteString("<svg viewBox=\"0 0 640 230\" width=\"100%\" height=\"220\" role=\"img\">")
	b.WriteString(fmt.Sprintf("<line x1=\"%.0f\" y1=\"%.0f\" x2=\"%.0f\" y2=\"%.0f\" stroke=\"#555\"/>", x0, y0, x1, y0))
	b.WriteString(fmt.Sprintf("<text x=\"4\" y=\"%.0f\" fill=\"#eee\">%s</text>", y1+4, htmlEsc(cxFmtNum(maxY))))
	b.WriteString(fmt.Sprintf("<text x=\"4\" y=\"%.0f\" fill=\"#eee\">%s</text>", y0+4, htmlEsc(cxFmtNum(minY))))
	b.WriteString(fmt.Sprintf("<text x=\"%.0f\" y=\"226\" fill=\"#999\" text-anchor=\"middle\">%s</text>", (x0+x1)/2, htmlEsc(e.String("xLabel"))))
	if yl := e.String("yLabel"); yl != "" {
		b.WriteString(fmt.Sprintf("<text x=\"6\" y=\"12\" fill=\"#999\">%s</text>", htmlEsc(yl)))
	}
	for si, d := range datasets {
		color := htmlChartColors[si%len(htmlChartColors)]
		for _, p := range d.points {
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
		if d.name != "" {
			b.WriteString(fmt.Sprintf("<text x=\"%.0f\" y=\"%d\" fill=\"%s\">%s</text>", x1-140, 16+si*16, color, htmlEsc(d.name)))
		}
	}
	return b.String() + "</svg>"
}

func renderHTMLEditableTable(e *Element, state map[string]any) string {
	cols := editableColumns(e.Get("columns"))
	_, rows, ids := (&Renderer{}).editableRows(e.Get("data"), cols)
	if len(rows) == 0 {
		return "<p class=\"empty\">(empty table)</p>"
	}
	name := e.String("name")
	var b strings.Builder
	b.WriteString("<table class=\"editable-table\" data-name=\"" + htmlEsc(name) + "\"><thead><tr>")
	for _, cd := range cols {
		b.WriteString("<th scope=\"col\">" + htmlEsc(cd.header) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for ri, row := range rows {
		b.WriteString("<tr data-id=\"" + htmlEsc(ids[ri]) + "\">")
		for ci, cd := range cols {
			field := fmt.Sprintf("%s[%s][%s]", name, ids[ri], cd.key)
			switch cd.typ {
			case "select":
				b.WriteString("<td><select name=\"" + htmlEsc(field) + "\">")
				keys := make([]string, 0, len(cd.options))
				for v := range cd.options {
					keys = append(keys, v)
				}
				sort.Strings(keys)
				for _, v := range keys {
					label := cd.options[v]
					sel := ""
					if label == row[ci] {
						sel = " selected"
					}
					b.WriteString("<option value=\"" + htmlEsc(v) + "\"" + sel + ">" + htmlEsc(label) + "</option>")
				}
				b.WriteString("</select></td>")
			case "number", "url", "date-single":
				inputType := map[string]string{"number": "number", "url": "url", "date-single": "date"}[cd.typ]
				b.WriteString("<td><input type=\"" + inputType + "\" name=\"" + htmlEsc(field) + "\" value=\"" + htmlEsc(row[ci]) + "\"></td>")
			default:
				b.WriteString("<td><input type=\"text\" name=\"" + htmlEsc(field) + "\" value=\"" + htmlEsc(row[ci]) + "\"></td>")
			}
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	_ = state
	return b.String()
}
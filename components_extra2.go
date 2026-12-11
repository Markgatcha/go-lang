package golang

import (
	"fmt"
	"strings"
)

// Rendering for the card-block family and EntityList (upstream
// @openuidev/react-ui shapes): compositions of the primitives the
// terminal renderer already draws well.

// synthElement adapts a plain object value into an Element of the
// given type so item renderers can treat literals and references
// uniformly.
func synthElement(typeName string, v any) *Element {
	switch t := v.(type) {
	case *Element:
		return t
	case *Object:
		return &Element{Type: typeName, Props: t}
	default:
		return nil
	}
}

func blockItems(e *Element, itemType string) []*Element {
	items := e.Elements("items")
	if len(items) == 0 {
		for _, it := range anyList(e.Get("items")) {
			if el := synthElement(itemType, it); el != nil {
				items = append(items, el)
			}
		}
	}
	return items
}

// pairZip renders item blocks two-per-row (card grid), stacking any
// odd remainder.
func (r *Renderer) pairZipBlocks(blocks [][]string, width int) []string {
	if len(blocks) == 0 {
		return []string{r.styled("(empty)", "2")}
	}
	colW := (width - 2) / 2
	if colW < 12 {
		var lines []string
		for _, b := range blocks {
			lines = append(lines, b...)
		}
		return lines
	}
	var lines []string
	for i := 0; i < len(blocks); i += 2 {
		a := blocks[i]
		var b []string
		if i+1 < len(blocks) {
			b = blocks[i+1]
		}
		// Re-wrap is unnecessary: blocks were rendered at colW by
		// the caller when pairing is possible; zipBlocks pads.
		for _, l := range zipBlocks(a, b, 2) {
			lines = append(lines, truncVis(l, width))
		}
	}
	return lines
}

func (r *Renderer) cardBlockLines(e *Element, width int, itemType string) []string {
	items := blockItems(e, itemType)
	if len(items) == 0 {
		return []string{r.styled("(empty)", "2")}
	}
	layout := e.String("layout")
	if layout == "column" || layout == "vertical" || layout == "list" {
		var lines []string
		for _, it := range items {
			lines = append(lines, r.renderElement(it, width)...)
		}
		return lines
	}
	colW := (width - 2) / 2
	if colW < 12 {
		var lines []string
		for _, it := range items {
			lines = append(lines, r.renderElement(it, width)...)
		}
		return lines
	}
	var blocks [][]string
	for _, it := range items {
		blocks = append(blocks, r.renderElement(it, colW))
	}
	return r.pairZipBlocks(blocks, width)
}

func (r *Renderer) snippetItemLines(e *Element, width int) []string {
	lhs := r.anyText(e.Get("lhs"))
	rhs := r.anyText(e.Get("rhs"))
	if rhs == "" {
		return wrapStyled(r, lhs, width, "")
	}
	gap := width - visLen(lhs) - visLen(rhs)
	if gap < 2 {
		gap = 2
	}
	return []string{truncVis(lhs+strings.Repeat(" ", gap)+r.styled(rhs, "2"), width)}
}

func wrapStyled(r *Renderer, text string, width int, code string) []string {
	var lines []string
	for _, l := range wrapText(text, width) {
		lines = append(lines, r.styled(l, code))
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

func (r *Renderer) overviewItemLines(e *Element, width int) []string {
	lines := wrapStyled(r, r.anyText(e.Get("top")), width, "1")
	if b := r.anyText(e.Get("bottom")); b != "" {
		lines = append(lines, wrapStyled(r, b, width, "2")...)
	}
	return lines
}

func (r *Renderer) contextItemLines(e *Element, width int) []string {
	var lines []string
	if src := e.String("bgImageSrc"); src != "" {
		imgEl := &Element{Type: "Image", Props: NewObject()}
		imgEl.Props.Set("src", src)
		imgEl.Props.Set("alt", e.String("bgImageAlt"))
		lines = append(lines, r.imageLines(imgEl, width)...)
	}
	lines = append(lines, wrapStyled(r, e.String("title"), width, "1")...)
	if body := r.anyText(e.Get("body")); body != "" {
		lines = append(lines, wrapStyled(r, body, width, "2")...)
	}
	return lines
}

func (r *Renderer) compositeItemLines(e *Element, width int) []string {
	var lines []string
	if h := e.String("header"); h != "" {
		lines = append(lines, wrapStyled(r, h, width, "1")...)
	}
	lines = append(lines, r.renderAny(e.Get("body"), width)...)
	if f := r.anyText(e.Get("footer")); f != "" {
		lines = append(lines, wrapStyled(r, f, width, "2")...)
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

func (r *Renderer) visualItemLines(e *Element, width int) []string {
	var lines []string
	if src := e.String("bgImageSrc"); src != "" {
		imgEl := &Element{Type: "Image", Props: NewObject()}
		imgEl.Props.Set("src", src)
		imgEl.Props.Set("alt", e.String("bgImageAlt"))
		lines = append(lines, r.imageLines(imgEl, width)...)
	}
	if tag := e.String("tag"); tag != "" {
		lines = append(lines, truncVis(r.styled("["+tag+"]", "2"), width))
	}
	lines = append(lines, wrapStyled(r, r.anyText(e.Get("body")), width, "1")...)
	return lines
}

func (r *Renderer) entityListLines(e *Element, width int) []string {
	rowLines := func(v any, code string) []string {
		el := synthElement("EntityRow", toObjectValue(v))
		left, right := "", ""
		if el != nil {
			left = r.anyText(el.Get("left"))
			right = r.anyText(el.Get("right"))
		}
		if right == "" {
			return []string{truncVis(r.styled(left, code), width)}
		}
		gap := 2
		return []string{truncVis(r.styled(left, code)+strings.Repeat(" ", gap)+r.styled(right, code), width)}
	}
	var lines []string
	if h := e.Get("header"); h != nil {
		lines = append(lines, rowLines(h, "1")...)
	}
	rows := anyList(e.Get("rows"))
	leftW := 0
	type pair struct{ l, r string }
	var pairs []pair
	for _, row := range rows {
		el := synthElement("EntityRow", toObjectValue(row))
		if el == nil {
			continue
		}
		l, rr := r.anyText(el.Get("left")), r.anyText(el.Get("right"))
		if visLen(l) > leftW {
			leftW = visLen(l)
		}
		pairs = append(pairs, pair{l, rr})
	}
	for _, p := range pairs {
		lines = append(lines, truncVis(padVis(p.l, leftW)+"  "+p.r, width))
	}
	if f := e.Get("footer"); f != nil {
		lines = append(lines, rowLines(f, "2")...)
	}
	if len(lines) == 0 {
		lines = append(lines, r.styled("(empty)", "2"))
	}
	return lines
}

func (r *Renderer) sliceLines(e *Element, width int) []string {
	text := fmt.Sprintf("%s: %s", e.String("category"), r.anyText(e.Get("value")))
	return []string{truncVis(text, width)}
}

func (r *Renderer) pointLines(e *Element, width int) []string {
	text := fmt.Sprintf("(%s, %s)", r.anyText(e.Get("x")), r.anyText(e.Get("y")))
	if e.Get("z") != nil {
		text = fmt.Sprintf("(%s, %s, %s)", r.anyText(e.Get("x")), r.anyText(e.Get("y")), r.anyText(e.Get("z")))
	}
	return []string{truncVis(text, width)}
}

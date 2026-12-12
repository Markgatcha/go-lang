package golang

import "strings"

// jsonText renders a value the way JavaScript's JSON.stringify does: the
// form error messages and summaries quote values in.
func jsonText(v any) string {
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

func writeJSON(b *strings.Builder, v any) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case string:
		writeJSONString(b, t)
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case float64:
		// NaN and the infinities are not JSON: they stringify to null.
		if t != t || t > maxFloat64 || t < -maxFloat64 {
			b.WriteString("null")
		} else {
			b.WriteString(jsNumber(t))
		}
	case []any:
		b.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(b, item)
		}
		b.WriteByte(']')
	case *Object:
		b.WriteByte('{')
		for i, k := range t.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSONString(b, k)
			b.WriteByte(':')
			v, _ := t.Get(k)
			writeJSON(b, v)
		}
		b.WriteByte('}')
	default:
		b.WriteString("null")
	}
}

const maxFloat64 = 1.7976931348623157e308

// writeJSONString writes a quoted string, escaping what JSON.stringify
// escapes and leaving every other character as it is.
func writeJSONString(b *strings.Builder, s string) {
	const hex = "0123456789abcdef"
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&0xf])
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}

// plainDeep replaces the evaluation markers a value tree still holds with
// the nulls they stand for, so no marker leaves an evaluation. It copies
// only the arrays and objects that change.
func plainDeep(v any) any {
	switch t := v.(type) {
	case marker:
		return nil
	case []any:
		var out []any
		for i, item := range t {
			next := plainDeep(item)
			if out == nil {
				if identical(next, item) {
					continue
				}
				out = append(make([]any, 0, len(t)), t[:i]...)
			}
			out = append(out, next)
		}
		if out != nil {
			return out
		}
	case *Object:
		if t == nil {
			return v
		}
		var out *Object
		for _, k := range t.Keys() {
			item, _ := t.Get(k)
			next := plainDeep(item)
			if out == nil {
				if identical(next, item) {
					continue
				}
				out = t.clone()
			}
			out.Set(k, next)
		}
		if out != nil {
			return out
		}
	case *Element:
		if t == nil {
			return v
		}
		if props, ok := plainDeep(t.Props).(*Object); ok && props != t.Props {
			c := *t
			c.Props = props
			return &c
		}
	}
	return v
}

// trailingStateName returns the `$name` a streamed text ends on, which may
// still be growing ("$d" of "$dishes"), or "" when there is none.
func trailingStateName(raw []byte) string {
	end := len(raw)
	i := end
	for i > 0 && isWordByte(raw[i-1]) {
		i--
	}
	if i == end || i == 0 || raw[i-1] != '$' {
		return ""
	}
	return string(raw[i-1 : end])
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// mentions reports whether text holds a $variable name on its own, not as
// the start of a longer name.
func mentions(text, name string) bool {
	for {
		i := strings.Index(text, name)
		if i < 0 {
			return false
		}
		if i+len(name) >= len(text) || !isWordByte(text[i+len(name)]) {
			return true
		}
		text = text[i+len(name):]
	}
}

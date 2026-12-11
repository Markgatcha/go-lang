package golang

import (
	"net/url"
	"regexp"
	"strings"
)

// ValidateValue checks a value against a form-style rules object
// ({required, email, url, numeric, min, max, minLength, maxLength,
// pattern}), mirroring the reference validation rules used by conformance
// validation cases. Keys are the invariants; unknown keys are ignored.
func ValidateValue(rules map[string]any, value any) bool {
	o := NewObject()
	for k, v := range rules {
		o.Set(k, jsonPlainValue(v))
	}
	return validateRules(o, jsonPlainValue(value))
}

func jsonPlainValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		o := NewObject()
		for k, val := range t {
			o.Set(k, jsonPlainValue(val))
		}
		return o
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = jsonPlainValue(item)
		}
		return out
	default:
		return v
	}
}

func validateRules(rules *Object, value any) bool {
	get := func(k string) (any, bool) { return rules.Get(k) }
	if rv, ok := get("required"); ok && truthy(rv) && isEmptyValue(value) {
		return false
	}
	if isEmptyValue(value) {
		return true
	}
	if ev, ok := get("email"); ok && truthy(ev) {
		s, isStr := value.(string)
		if !isStr || !validEmail(s) {
			return false
		}
	}
	if ev, ok := get("url"); ok && truthy(ev) {
		s, isStr := value.(string)
		if !isStr || !validURL(s) {
			return false
		}
	}
	if ev, ok := get("numeric"); ok && truthy(ev) {
		if !isNumericValue(value) {
			return false
		}
	}
	if mv, ok := get("min"); ok {
		if n, ok2 := anyFloat(value); !ok2 || n < anyNum(mv, 0) {
			return false
		}
	}
	if mv, ok := get("max"); ok {
		if n, ok2 := anyFloat(value); !ok2 || n > anyNum(mv, 0) {
			return false
		}
	}
	if mv, ok := get("minLength"); ok {
		s, isStr := value.(string)
		if !isStr || len([]rune(s)) < int(anyNum(mv, 0)) {
			return false
		}
	}
	if mv, ok := get("maxLength"); ok {
		s, isStr := value.(string)
		if !isStr || len([]rune(s)) > int(anyNum(mv, 0)) {
			return false
		}
	}
	if pv, ok := get("pattern"); ok {
		s, isStr := value.(string)
		pat, _ := pv.(string)
		if !isStr || pat == "" {
			return false
		}
		re, err := regexp.Compile(pat)
		if err != nil || !re.MatchString(s) {
			return false
		}
	}
	return true
}

func isEmptyValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case []any:
		return len(t) == 0
	case *Object:
		return t.Len() == 0
	}
	return false
}

func validEmail(s string) bool {
	if strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	at := strings.Index(s, "@")
	if at <= 0 || at != strings.LastIndex(s, "@") {
		return false
	}
	domain := s[at+1:]
	return domain != "" && strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != "" && u.Host != ""
}

// isNumericValue reports whether value reads as a number the way the
// reference numeric rule does: numbers pass, and strings pass when a
// numeric prefix parses (so "12abc" is numeric, like parseFloat).
func isNumericValue(v any) bool {
	if _, ok := anyFloat(v); ok {
		return true
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	return digits > 0
}

package golang

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Message is a parsed stored message in the OpenUI 1.0 message protocol:
// a program between openui:content markers, optional JSON context holding
// form state, and an openui:end marker when the stream finished.
type Message struct {
	Program   string
	FormState map[string]string
	Finished  bool
}

// ParseMessage extracts the program, form state, and finished flag from a
// stored message. With multiple content sections the last one wins. Input
// without markers is treated as a bare program, except that fenced
// openui blocks (and only those, not openui-js) are joined as the program
// when present.
func ParseMessage(text string) Message {
	msg := Message{FormState: map[string]string{}}
	if idx := strings.LastIndex(text, "openui:content"); idx >= 0 {
		start := idx + len("openui:content")
		if nl := strings.IndexByte(text[start:], '\n'); nl >= 0 {
			start += nl + 1
		} else {
			start = len(text)
		}
		end := len(text)
		for _, marker := range []string{"openui:context", "openui:end"} {
			if j := strings.Index(text[start:], marker); j >= 0 {
				abs := start + j
				end = abs
				if nl := strings.LastIndexByte(text[start:abs], '\n'); nl >= 0 {
					end = start + nl + 1
				}
			}
		}
		msg.Program = strings.TrimSpace(text[start:end])
	} else if blocks := extractFencedPrograms(text); len(blocks) > 0 {
		msg.Program = strings.Join(blocks, "\n")
	} else {
		msg.Program = strings.TrimSpace(text)
	}
	msg.Finished = strings.Contains(text, "openui:end")
	if idx := strings.Index(text, "openui:context"); idx >= 0 {
		start := idx + len("openui:context")
		end := len(text)
		if j := strings.Index(text[start:], "]]>"); j >= 0 {
			end = start + j
		}
		msg.FormState = parseFormState(text[start:end])
	}
	return msg
}

func extractFencedPrograms(text string) []string {
	fence := string([]byte{96, 96, 96})
	var blocks []string
	var cur []string
	lang := ""
	inBlock := false
	flush := func() {
		if lang == "openui" {
			blocks = append(blocks, strings.Join(cur, "\n"))
		}
		cur = nil
		lang = ""
		inBlock = false
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inBlock && strings.HasPrefix(trimmed, fence) {
			inBlock = true
			lang = strings.TrimSpace(strings.TrimPrefix(trimmed, fence))
			continue
		}
		if inBlock && strings.HasPrefix(trimmed, fence) {
			flush()
			continue
		}
		if inBlock {
			cur = append(cur, line)
		}
	}
	if inBlock {
		flush()
	}
	return blocks
}

func parseFormState(raw string) map[string]string {
	out := map[string]string{}
	var top map[string]any
	if err := json.Unmarshal([]byte(raw), &top); err != nil {
		return out
	}
	fs, _ := top["formState"].(map[string]any)
	for k, val := range fs {
		out[k] = scalarText(val)
	}
	return out
}

func scalarText(val any) string {
	switch t := val.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

// NewParserFromMessage parses a stored message and returns a parser fed
// with its program, initial $variables hydrated from its form state, and
// finished when the message carries an openui:end marker.
func NewParserFromMessage(text string) *Parser {
	msg := ParseMessage(text)
	p := NewParser(WithInitialState(msg.FormState))
	p.Feed(msg.Program)
	if msg.Finished {
		p.Finish()
	}
	return p
}

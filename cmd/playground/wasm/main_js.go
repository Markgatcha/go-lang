// Command wasm runs the same parser and interactive session as the CLI
// inside a dedicated browser worker. It registers no host tools.
package main

import (
	"errors"
	"net/http"
	"strings"
	"syscall/js"

	oui "github.com/Markgatcha/go-lang"
)

// The terminal image renderer uses the default HTTP transport. Fall
// back to alt text even if a program contains a remote image.
type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline playground")
}

func main() {
	http.DefaultTransport = offline{}
	lib := oui.TerminalLibrary()
	renderer := oui.NewRenderer(44, true, oui.WithColorProfile(oui.ProfileTrueColor), oui.WithMaxLines(160))
	var parser *oui.Parser
	var session *oui.Session

	js.Global().Set("onmessage", js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := args[0].Get("data")
		var result *oui.Result
		var detail string
		switch msg.Get("kind").String() {
		case "start":
			parser = oui.NewParser(lib)
			fallthrough
		case "feed":
			result = parser.Feed(msg.Get("chunk").String())
		case "render":
			if session != nil {
				session.ReleaseNotificationState()
			}
			session = oui.NewSession(lib, msg.Get("source").String(), nil)
			result = session.Result()
		case "click":
			for _, event := range session.Click(msg.Get("id").String()) {
				detail = strings.TrimSpace(event.Type + " " + event.Message)
			}
			result = session.Result()
		default:
			return nil
		}

		var actions []any
		if session != nil && result == session.Result() {
			for _, item := range oui.Focusables(result.Root) {
				if item.Type == "Button" && item.ID != "" {
					actions = append(actions, map[string]any{"id": item.ID, "label": item.Label})
				}
			}
		}
		switch {
		case len(result.Errors) > 0:
			first := result.Errors[0]
			detail = strings.TrimSpace(first.Message + " " + first.Hint)
		case result.Incomplete:
			detail = "Waiting for a complete expression"
		case len(result.Unresolved) > 0:
			detail = "Waiting for " + strings.Join(result.Unresolved, ", ")
		}
		js.Global().Call("postMessage", map[string]any{
			"version":    msg.Get("version"),
			"screen":     renderer.Render(result),
			"statements": result.Statements,
			"actions":    actions,
			"detail":     detail,
		})
		return nil
	}))
	js.Global().Call("postMessage", "ready")
	select {}
}

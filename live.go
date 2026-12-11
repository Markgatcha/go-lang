package golang

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// HTTPTool returns a ToolFunc that executes a Query by GETting url
// with the standard library only (no API key, no third-party
// dependency): the response body is decoded as JSON, and a top-level
// array is wrapped as {"rows": [...]} so the usual
// Query("tool", args, {rows: [...]}) shape works directly; a JSON
// object is returned as the tool result object. Field names in the
// payload must match the program's member accesses (for example the
// GitHub API's name/stargazers_count/forks_count).
//
// HTTP or decode failures panic with the underlying error: the
// engine's tool boundary recovers it as a runtime error and the
// query falls back to its declared defaults, so a flaky endpoint
// degrades to the same data the program declared offline.
func HTTPTool(url string) ToolFunc {
	return HTTPToolClient(http.DefaultClient, url)
}

// HTTPToolClient is HTTPTool with a caller-supplied client (custom
// transports, timeouts, or httptest servers in tests).
func HTTPToolClient(client *http.Client, url string) ToolFunc {
	if client == nil {
		client = http.DefaultClient
	}
	return func(name string, args *Object) any {
		resp, err := client.Get(url)
		if err != nil {
			panic(fmt.Errorf("http tool %s: %w", name, err))
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			panic(fmt.Errorf("http tool %s: %s", name, resp.Status))
		}
		var decoded any
		if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
			panic(fmt.Errorf("http tool %s: decode: %w", name, err))
		}
		if arr, ok := decoded.([]any); ok {
			o := NewObject()
			o.Set("rows", toObjectValue(arr))
			return o
		}
		return toObjectValue(decoded)
	}
}

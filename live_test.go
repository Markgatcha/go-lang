package golang_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestHTTPToolLiveQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[{\"name\":\"a\",\"stars\":3},{\"name\":\"b\",\"stars\":5}]"))
	}))
	defer srv.Close()

	lib := golang.TerminalLibrary()
	src := "data = Query(\"get_rows\", {}, {rows: [{name: \"fallback\"}]})\nroot = TextContent(@Count(data.rows))\n"
	p := golang.NewParser(lib, golang.WithTools(map[string]golang.ToolFunc{"get_rows": golang.HTTPTool(srv.URL)}))
	res := p.Feed(src)
	if got := strings.TrimSpace(golang.NewRenderer(72, false).Render(res)); got != "2" {
		t.Fatalf("live render = %q, want 2 (live rows, not fallback)", got)
	}

	// Object payloads pass through as the tool result object.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{\"total\": 42}"))
	}))
	defer srv2.Close()
	p2 := golang.NewParser(lib, golang.WithTools(map[string]golang.ToolFunc{"get_rows": golang.HTTPTool(srv2.URL)}))
	res2 := p2.Feed("data = Query(\"get_rows\", {}, {total: 0})\nroot = TextContent(data.total)\n")
	if got := strings.TrimSpace(golang.NewRenderer(72, false).Render(res2)); got != "42" {
		t.Fatalf("object payload render = %q, want 42", got)
	}

	// Endpoint failure: runtime error reported, declared fallback used.
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv3.Close()
	p3 := golang.NewParser(lib, golang.WithTools(map[string]golang.ToolFunc{"get_rows": golang.HTTPTool(srv3.URL)}))
	res3 := p3.Feed(src)
	found := false
	for _, e := range res3.Errors {
		if e.Code == "runtime-error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("failure errors = %+v, want runtime-error", res3.Errors)
	}
	if got := strings.TrimSpace(golang.NewRenderer(72, false).Render(res3)); got != "1" {
		t.Fatalf("failure fallback render = %q, want 1", got)
	}
}

package golang_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestPipeSSEShapes(t *testing.T) {
	input := ": heartbeat\n" +
		"event: message\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"root = Stack([t])\\n\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"t = TextContent(\\\"hi\\\")\\n\"}}]}\n\n" +
		"data: {\"content\":\"root = TextContent(2)\"}\n\n" +
		"data: {\"program\":\"root = TextContent(3)\"}\n\n" +
		"data: root = TextContent(4)\n\n" +
		"data: {\"error\":\"nope\"}\n\n" +
		"data: [DONE]\n\n"
	var got []string
	if err := golang.PipeSSE(strings.NewReader(input), func(s string) { got = append(got, s) }); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"root = Stack([t])\n",
		"t = TextContent(\"hi\")\n",
		"root = TextContent(2)",
		"root = TextContent(3)",
		"root = TextContent(4)",
	}
	if len(got) != len(want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestOpenSSEAndPipeToParser(t *testing.T) {
	var ua, accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		accept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"root = TextContent(\\\"streamed\\\")\\n\"}}]}\n\n"))
	}))
	defer srv.Close()
	body, err := golang.OpenSSE(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	if ua != "go-lang/1.0" || accept != "text/event-stream" {
		t.Errorf("headers UA=%q Accept=%q", ua, accept)
	}
	lib := golang.TerminalLibrary()
	p := golang.NewParser(lib)
	err = golang.PipeSSE(body, func(text string) { p.Feed(text) })
	if err != nil {
		t.Fatal(err)
	}
	res := p.Finish()
	if out := golang.NewRenderer(72, false).Render(res); !strings.Contains(out, "streamed") {
		t.Errorf("sse-fed render missing text:\n%s (errors %+v)", out, res.Errors)
	}
}

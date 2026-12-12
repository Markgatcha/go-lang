package golang

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBuiltinTools(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/users/u1/repos", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("[{\"name\":\"r1\",\"stargazers_count\":7,\"forks_count\":2}]"))
	})
	mux.HandleFunc("/v1/forecast", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.RawQuery, "latitude=52.5") {
			t.Errorf("forecast query = %s, want latitude=52.5", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte("{\"current_weather\":{\"temperature\":21}}"))
	})
	mux.HandleFunc("/v0/topstories.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("[101,102,103]"))
	})
	mux.HandleFunc("/v0/item/101.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{\"title\":\"Story One\",\"score\":42,\"by\":\"alice\"}"))
	})
	mux.HandleFunc("/v0/item/102.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{\"title\":\"Story Two\",\"score\":7,\"by\":\"bob\"}"))
	})
	mux.HandleFunc("/info.0.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{\"num\":1,\"title\":\"First\"}"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	tools := builtinToolsBase(srv.URL, srv.URL, srv.URL, srv.URL)

	args := NewObject()
	args.Set("user", "u1")
	res, err := callTool(tools["github_repos"], "github_repos", args)
	if err != nil {
		t.Fatal(err)
	}
	obj, ok := res.(*Object)
	if !ok {
		t.Fatalf("github_repos result type %T, want *Object", res)
	}
	rowsV, _ := obj.Get("rows")
	rows, ok := rowsV.([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("rows = %v, want one row", rowsV)
	}

	margs := NewObject()
	margs.Set("latitude", 52.5)
	margs.Set("longitude", 13.4)
	res, err = callTool(tools["open_meteo"], "open_meteo", margs)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.(*Object).Get("current_weather"); !ok {
		t.Errorf("open_meteo result missing current_weather: %v", res)
	}

	res, err = callTool(tools["xkcd_latest"], "xkcd_latest", NewObject())
	if err != nil {
		t.Fatal(err)
	}
	if title, _ := res.(*Object).Get("title"); title != "First" {
		t.Errorf("xkcd title = %v, want First", title)
	}

	hargs := NewObject()
	hargs.Set("limit", float64(2))
	resHN, err := callTool(tools["hackernews_top"], "hackernews_top", hargs)
	if err != nil {
		t.Fatal(err)
	}
	hnObj, ok := resHN.(*Object)
	if !ok {
		t.Fatalf("hackernews_top result type %T, want *Object", resHN)
	}
	if rowsV, _ := hnObj.Get("rows"); true {
		rows, isList := rowsV.([]any)
		if !isList || len(rows) != 2 {
			t.Fatalf("hn rows = %v, want 2 stories", rowsV)
		}
		first, isObj := rows[0].(*Object)
		if !isObj {
			t.Fatalf("hn row type %T, want *Object", rows[0])
		}
		if title, _ := first.Get("title"); title != "Story One" {
			t.Errorf("hn first title = %v, want Story One", title)
		}
	}

	// Missing required arg: recovered as a tool error (fallback path).
	if _, err := callTool(tools["github_repos"], "github_repos", NewObject()); err == nil {
		t.Error("github_repos without user should error")
	}
	if _, err := callTool(tools["open_meteo"], "open_meteo", NewObject()); err == nil {
		t.Error("open_meteo without coordinates should error")
	}
}

func assertHTTPError(t *testing.T, err error, tool, path string, mustNotContain ...string) string {
	t.Helper()
	if err == nil {
		t.Fatal("expected a tool error, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, tool) {
		t.Errorf("error %q does not contain tool name %q", msg, tool)
	}
	if !strings.Contains(msg, path) {
		t.Errorf("error %q does not contain URL path %q", msg, path)
	}
	for _, secret := range mustNotContain {
		if strings.Contains(msg, secret) {
			t.Errorf("error leaks %q: %q", secret, msg)
		}
	}
	return msg
}

func TestHTTPToolNon2xxErrorSanitized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"token":"BODY-SECRET"}`))
	}))
	defer srv.Close()
	tool := HTTPToolClient(http.DefaultClient, srv.URL+"/fail?api_key=QUERY-SECRET")
	_, err := callTool(tool, "fail_tool", NewObject())
	msg := assertHTTPError(t, err, "fail_tool", "/fail", "BODY-SECRET", "QUERY-SECRET")
	if !strings.Contains(msg, "500") {
		t.Errorf("error %q does not contain status 500", msg)
	}
}

func TestHTTPToolTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	check := func(name string, tool ToolFunc) {
		t.Helper()
		start := time.Now()
		_, err := callTool(tool, name, NewObject())
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("%s: elapsed %v, want timeout well under 3s", name, elapsed)
		}
		msg := assertHTTPError(t, err, name, "/slow")
		lower := strings.ToLower(msg)
		if !strings.Contains(lower, "timeout") && !strings.Contains(lower, "deadline") {
			t.Errorf("error %q does not mention timeout/deadline", msg)
		}
	}

	// Caller-supplied client timeout is enforced.
	check("slow_client_tool", HTTPToolClient(&http.Client{Timeout: 100 * time.Millisecond}, srv.URL+"/slow"))

	// A client with no Timeout (e.g. http.DefaultClient) gets the
	// default context deadline instead of hanging forever.
	old := httpToolTimeout
	httpToolTimeout = 100 * time.Millisecond
	t.Cleanup(func() { httpToolTimeout = old })
	check("slow_default_tool", HTTPToolClient(http.DefaultClient, srv.URL+"/slow?api_key=QUERY-SECRET"))
}

func TestHTTPToolRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("BODY-SECRET"))
			return
		}
		_, _ = w.Write([]byte(`[{"name":"ok"}]`))
	}))
	defer srv.Close()
	tool := HTTPToolClient(http.DefaultClient, srv.URL+"/retry?api_key=QUERY-SECRET")
	start := time.Now()
	res, err := callTool(tool, "retry_tool", NewObject())
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Errorf("elapsed %v, want >= ~1s Retry-After wait", elapsed)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2 (initial + one retry)", got)
	}
	obj, ok := res.(*Object)
	if !ok {
		t.Fatalf("result type %T, want *Object", res)
	}
	rowsV, _ := obj.Get("rows")
	if rows, ok := rowsV.([]any); !ok || len(rows) != 1 {
		t.Fatalf("rows = %v, want one row", rowsV)
	}

	// A Retry-After far beyond the cap fails fast instead of
	// sleeping through it, and reports the requested wait.
	var attempts2 atomic.Int32
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts2.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("BODY-SECRET"))
	}))
	defer srv2.Close()
	tool2 := HTTPToolClient(http.DefaultClient, srv2.URL+"/limited?api_key=QUERY-SECRET")
	start = time.Now()
	_, err = callTool(tool2, "limited_tool", NewObject())
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("elapsed %v, want fail-fast well under the 120s Retry-After", elapsed)
	}
	msg := assertHTTPError(t, err, "limited_tool", "/limited", "BODY-SECRET", "QUERY-SECRET")
	if !strings.Contains(msg, "503") || !strings.Contains(msg, "retry after") {
		t.Errorf("error %q does not report status 503 and retry-after", msg)
	}
	if got := attempts2.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1 (no early retry)", got)
	}
}

func TestHTTPToolNetworkErrorSanitized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL + "/gone?token=QUERY-SECRET"
	srv.Close()
	tool := HTTPToolClient(http.DefaultClient, url)
	_, err := callTool(tool, "net_tool", NewObject())
	assertHTTPError(t, err, "net_tool", "/gone", "QUERY-SECRET")
}

func TestParseRetryAfterTool(t *testing.T) {
	now := time.Now()
	if d, ok := parseRetryAfter("3", now); !ok || d != 3*time.Second {
		t.Errorf("seconds parse = %v, %v; want 3s, true", d, ok)
	}
	if d, ok := parseRetryAfter("500ms", now); !ok || d != 500*time.Millisecond {
		t.Errorf("duration parse = %v, %v; want 500ms, true", d, ok)
	}
	if d, ok := parseRetryAfter(now.Add(2*time.Second).UTC().Format(http.TimeFormat), now); !ok || d <= 0 || d > 2*time.Second {
		t.Errorf("date parse = %v, %v; want (0, 2s], true", d, ok)
	}
	if _, ok := parseRetryAfter("", now); ok {
		t.Error("empty Retry-After should not parse")
	}
	if _, ok := parseRetryAfter("soon", now); ok {
		t.Error("garbage Retry-After should not parse")
	}
}

func TestOpenSSENon2xxSanitized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("BODY-SECRET"))
	}))
	defer srv.Close()
	_, err := OpenSSE(srv.URL + "/stream?token=QUERY-SECRET")
	if err == nil {
		t.Fatal("OpenSSE on 403 should error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "/stream") || !strings.Contains(msg, "403") {
		t.Errorf("error %q does not contain path /stream and status 403", msg)
	}
	if strings.Contains(msg, "BODY-SECRET") || strings.Contains(msg, "QUERY-SECRET") {
		t.Errorf("error leaks a secret: %q", msg)
	}
}

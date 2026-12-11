package golang

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

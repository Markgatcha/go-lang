package golang_test

import (
	"os"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func TestRenderHTMLSurfaces(t *testing.T) {
	lib := golang.TerminalLibrary()
	signup, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	out := golang.RenderHTML(golang.Parse(string(signup), lib))
	for _, want := range []string{"<!doctype html>", "<form", "Create your account", "you@example.com", "<select"} {
		if !strings.Contains(out, want) {
			t.Errorf("signup HTML missing %q", want)
		}
	}
	dash, err := os.ReadFile("examples/dashboard.lang")
	if err != nil {
		t.Fatal(err)
	}
	out = golang.RenderHTML(golang.Parse(string(dash), lib))
	for _, want := range []string{"<table", "Top plans", "$3,934", "Daily signups", "Open report"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard HTML missing %q", want)
		}
	}
	repos, err := os.ReadFile("examples/repos.lang")
	if err != nil {
		t.Fatal(err)
	}
	out = golang.RenderHTML(golang.Parse(string(repos), lib))
	for _, want := range []string{"Repositories", "go-lang", "9500"} {
		if !strings.Contains(out, want) {
			t.Errorf("repos HTML missing %q", want)
		}
	}
	if strings.Index(out, "go-lang") > strings.Index(out, "openui") {
		t.Errorf("repos HTML rows not sorted desc")
	}
}

package main

import (
	"strings"
	"testing"
)

var completionFlags = []string{
	"-demo", "-file", "-stdin", "-once", "-width", "-no-color", "-color",
	"-delay-ms", "-inspect", "-list", "-max-lines", "-tour", "-html",
	"-json", "-live", "-tools", "-sse", "-ui", "-trace",
}

var completionDemos = []string{
	"signup", "dashboard", "repos", "live", "liveboard", "gallery",
}

func TestCompletionsScript(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			script, err := completionsScript(shell)
			if err != nil {
				t.Fatalf("completionsScript(%q) error: %v", shell, err)
			}
			if strings.TrimSpace(script) == "" {
				t.Fatalf("completionsScript(%q) returned empty script", shell)
			}
			for _, flag := range completionFlags {
				if !strings.Contains(script, flag) {
					t.Errorf("%s script missing flag %s", shell, flag)
				}
			}
			for _, demo := range completionDemos {
				if !strings.Contains(script, demo) {
					t.Errorf("%s script missing demo %q", shell, demo)
				}
			}
		})
	}
}

func TestCompletionsScriptShellShapes(t *testing.T) {
	bash, err := completionsScript("bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"_go_lang_complete", "COMPREPLY", "compgen", "complete -F _go_lang_complete go-lang"} {
		if !strings.Contains(bash, want) {
			t.Errorf("bash script missing %q", want)
		}
	}

	zsh, err := completionsScript("zsh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"#compdef go-lang", "_arguments", "_files"} {
		if !strings.Contains(zsh, want) {
			t.Errorf("zsh script missing %q", want)
		}
	}

	fish, err := completionsScript("fish")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"complete -c go-lang", "-l demo", "-l file", "signup dashboard repos live liveboard gallery"} {
		if !strings.Contains(fish, want) {
			t.Errorf("fish script missing %q", want)
		}
	}
}

func TestCompletionsScriptCaseInsensitive(t *testing.T) {
	for _, shell := range []string{"Bash", "ZSH", " Fish "} {
		script, err := completionsScript(shell)
		if err != nil {
			t.Errorf("completionsScript(%q) error: %v", shell, err)
		}
		if strings.TrimSpace(script) == "" {
			t.Errorf("completionsScript(%q) returned empty script", shell)
		}
	}
}

func TestCompletionsScriptUnknownShell(t *testing.T) {
	for _, shell := range []string{"powershell", "tcsh", "sh", ""} {
		script, err := completionsScript(shell)
		if err == nil {
			t.Errorf("completionsScript(%q) = %q, want error", shell, script)
		}
		if script != "" {
			t.Errorf("completionsScript(%q) returned script %q on error, want empty", shell, script)
		}
	}
}

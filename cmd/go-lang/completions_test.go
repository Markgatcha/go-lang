package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// completionFlags lists, by name without dashes, every flag registered in
// main() in main.go. Those flags are defined inside main(), so they do not
// appear in flag.CommandLine under `go test`; keep this list in sync with
// the flag.String/Bool/Int calls there. -completions is easy to forget
// because it is the flag that prints these scripts. The flag package's
// implicit -h/--help (plus -help, which Go's flag package also accepts)
// are not registered in main.go and are asserted separately per shell.
var completionFlags = []string{
	"color", "completions", "delay-ms", "demo", "file", "html", "inspect",
	"json", "list", "live", "max-lines", "no-color", "once", "replay", "sse", "stdin",
	"tools", "tour", "trace", "ui", "width",
}

var completionDemos = []string{
	"signup", "dashboard", "repos", "live", "liveboard", "gallery", "solar", "showcase", "lander",
	"capacity", "transit", "incident", "nightline",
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
			// Every registered flag must appear in the shell's actual
			// completion entries for that shell (not merely in a header
			// comment, and not merely as a substring of the --flag form),
			// and the shell must not complete any unregistered flag name.
			switch shell {
			case "bash":
				assertBashCompletionFlags(t, script)
			case "zsh":
				assertZshCompletionFlags(t, script)
			case "fish":
				assertFishCompletionFlags(t, script)
			}
			// The demos must appear as one exact list: a per-name substring
			// check would let "live" pass on the strength of "liveboard".
			if want := strings.Join(completionDemos, " "); !strings.Contains(script, want) {
				t.Errorf("%s script missing demo list %q", shell, want)
			}
		})
	}
}

func assertBashCompletionFlags(t *testing.T, script string) {
	t.Helper()
	m := regexp.MustCompile(`flags="([^"]*)"`).FindStringSubmatch(script)
	if m == nil {
		t.Fatalf("bash script: flags=\"...\" token list not found")
	}
	got := strings.Fields(m[1])
	seen := make(map[string]bool, len(got))
	for _, tok := range got {
		if seen[tok] {
			t.Errorf("bash flags list duplicates %q", tok)
		}
		seen[tok] = true
	}
	want := []string{"-h", "--help", "-help"}
	for _, name := range completionFlags {
		want = append(want, "-"+name, "--"+name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("bash flags mismatch\n got %v\nwant %v", got, want)
	}
}

func assertZshCompletionFlags(t *testing.T, script string) {
	t.Helper()
	for _, name := range completionFlags {
		for _, form := range []string{"'-" + name + "[", "'--" + name + "["} {
			if !strings.Contains(script, form) {
				t.Errorf("zsh script missing completion entry %s", form)
			}
		}
	}
	got := extractedNames(`'--?([a-z-]+)\[`, script)
	want := append(slices.Clone(completionFlags), "h", "help")
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("zsh flag names mismatch\n got %v\nwant %v", got, want)
	}
}

func assertFishCompletionFlags(t *testing.T, script string) {
	t.Helper()
	// Fish entries use the long form (-l <name>); the single-dash forms are
	// only documented in the script header, so a plain "-<name>" substring
	// check would pass even with no fish entry at all.
	for _, name := range completionFlags {
		if want := "-l " + name; !strings.Contains(script, want) {
			t.Errorf("fish script missing completion entry %q", want)
		}
	}
	if !strings.Contains(script, "-s h -l help") {
		t.Errorf("fish script missing short-help entry %q", "-s h -l help")
	}
	got := extractedNames(`-l ([a-z-]+)`, script)
	want := append(slices.Clone(completionFlags), "help")
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("fish flag names mismatch\n got %v\nwant %v", got, want)
	}
}

// extractedNames returns the sorted, de-duplicated capture group 1 of every
// match of pattern in script.
func extractedNames(pattern, script string) []string {
	matches := regexp.MustCompile(pattern).FindAllStringSubmatch(script, -1)
	seen := make(map[string]bool, len(matches))
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		if !seen[m[1]] {
			seen[m[1]] = true
			names = append(names, m[1])
		}
	}
	slices.Sort(names)
	return names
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
	for _, want := range []string{"complete -c go-lang", "-l demo", "-l file", "-l completions", strings.Join(completionDemos, " ")} {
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

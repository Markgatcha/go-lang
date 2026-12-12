package golang_test

import (
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// TestShowcaseExample parses the embedded showcase spec against the
// terminal library and renders it with a truecolor profile: palette
// colors must arrive as 24-bit SGR codes and the KPI cards must draw
// rounded corners.
func TestShowcaseExample(t *testing.T) {
	result := golang.Parse(string(golang.ShowcaseExample), golang.TerminalLibrary())
	if len(result.Errors) > 0 {
		t.Fatalf("ShowcaseExample parse errors: %+v", result.Errors)
	}
	if result.Root == nil {
		t.Fatal("ShowcaseExample root is nil")
	}
	out := golang.NewRenderer(72, true,
		golang.WithColorProfile(golang.ProfileTrueColor)).Render(result)
	if out == "" {
		t.Fatal("ShowcaseExample render is empty")
	}
	if !strings.Contains(out, "38;2;") {
		t.Errorf("render missing truecolor SGR codes (38;2;)")
	}
	if !strings.Contains(out, "\u256d") || !strings.Contains(out, "\u2570") {
		t.Errorf("render missing rounded card corners:\n%s", out)
	}
	for _, want := range []string{
		"Showcase", "Active users", "p95 latency",
		"Signups by day", "Weekly trend", "Render it yourself",
		"Top plans", "Open report",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q", want)
		}
	}
}

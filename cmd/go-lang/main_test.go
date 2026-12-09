package main

import (
	"bytes"
	"os"

	oui "github.com/Markgatcha/go-lang"
	"strings"
	"testing"
)

func TestColorEnabled(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	os.Unsetenv("NO_COLOR")
	if !colorEnabled(false, false) {
		t.Error("plain color should be enabled")
	}
	if colorEnabled(true, false) {
		t.Error("-no-color flag should disable color")
	}
	t.Setenv("NO_COLOR", "")
	if colorEnabled(false, false) {
		t.Error("NO_COLOR (even empty) should disable color")
	}
	os.Unsetenv("NO_COLOR")
	t.Setenv("TERM", "dumb")
	if colorEnabled(false, false) {
		t.Error("TERM=dumb should disable color")
	}
}

func TestResolveWidth(t *testing.T) {
	cases := []struct {
		flag     int
		explicit bool
		columns  string
		want     int
	}{
		{96, true, "120", 96},
		{0, false, "120", 120},
		{0, false, "", 72},
		{0, false, "bogus", 72},
		{0, false, "5", 72},
		{80, false, "", 80},
	}
	for _, c := range cases {
		if got := resolveWidth(c.flag, c.explicit, c.columns); got != c.want {
			t.Errorf("resolveWidth(%d, %v, %q) = %d, want %d", c.flag, c.explicit, c.columns, got, c.want)
		}
	}
}

func TestFormatInspect(t *testing.T) {
	p := oui.NewParser()
	p.Feed("$days = \"7\"\nroot = TextContent($days)\n")
	p.Finish()
	out := formatInspect(p)
	for _, want := range []string{"statements:", "streaming: false", "state $days = 7", "root:", "TextContent"} {
		if !strings.Contains(out, want) {
			t.Errorf("inspect missing %q:\n%s", want, out)
		}
	}
}

func TestColorForceOverridesEnvironment(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "dumb")
	if !colorEnabled(false, true) {
		t.Error("explicit -color should override NO_COLOR and TERM=dumb")
	}
}

func TestWriteDemos(t *testing.T) {
	var buf bytes.Buffer
	writeDemos(&buf)
	for _, want := range []string{"signup", "dashboard", "repos", "examples/repos.lang"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("demo list missing %q:\n%s", want, buf.String())
		}
	}
}

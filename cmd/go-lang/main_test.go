package main

import (
	"os"
	"testing"
)

func TestColorEnabled(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	os.Unsetenv("NO_COLOR")
	if !colorEnabled(false) {
		t.Error("plain color should be enabled")
	}
	if colorEnabled(true) {
		t.Error("-no-color flag should disable color")
	}
	t.Setenv("NO_COLOR", "")
	if colorEnabled(false) {
		t.Error("NO_COLOR (even empty) should disable color")
	}
	os.Unsetenv("NO_COLOR")
	t.Setenv("TERM", "dumb")
	if colorEnabled(false) {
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

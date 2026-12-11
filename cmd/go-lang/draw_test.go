package main

import (
	"bytes"
	"strings"
	"testing"
)

// The animated redraw must never clear the whole screen: that
// strobed as visible flicker in captured video of the demos.
func TestDrawFrameAvoidsFullClear(t *testing.T) {
	var buf bytes.Buffer
	drawFrame(&buf, []string{"one", "two"})
	out := buf.String()
	if strings.Contains(out, "\x1b[2J") {
		t.Errorf("drawFrame output contains full-screen clear (ESC[2J), the flicker source:\n%q", out)
	}
	for _, want := range []string{"\x1b[H", "\x1b[2Kone", "\r\n", "\x1b[2Ktwo", "\x1b[J"} {
		if !strings.Contains(out, want) {
			t.Errorf("drawFrame output missing %q in %q", want, out)
		}
	}
}

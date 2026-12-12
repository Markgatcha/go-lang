package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	oui "github.com/Markgatcha/go-lang"
)

func TestReplayRoundTrip(t *testing.T) {
	// Both the source and the terminal may contain markup. Only the
	// template itself should be able to end the script data block.
	const text = "</script><b>café & 海</b>"
	var recording replay
	parser := oui.NewParser(oui.TerminalLibrary())
	renderer := oui.NewRenderer(52, true)
	chunks := []string{"root = Stack([title])\n", "title = TextContent(\"", text, "\")\n", ""}
	var screens []string
	for i, chunk := range chunks {
		var result *oui.Result
		if i == len(chunks)-1 {
			result = parser.Finish()
		} else {
			result = parser.Feed(chunk)
		}
		screen := renderer.Render(result)
		screens = append(screens, screen)
		if err := recording.add(chunk, screen, result); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := recording.writeTo(&out, renderer.Width, 45); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), text) {
		t.Fatal("unescaped markup in player")
	}
	_, data, _ := strings.Cut(out.String(), `<script id="data" type="application/json">`)
	data, _, _ = strings.Cut(data, "</script>")
	var got struct {
		Width, Delay int
		Frames       []replayFrame
	}
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	if got.Width != 52 || got.Delay != 45 || len(got.Frames) != len(chunks) {
		t.Fatalf("unexpected recording: %+v", got)
	}
	var screen string
	for i, frame := range got.Frames {
		if frame.Screen != nil {
			screen = *frame.Screen
		}
		if frame.Chunk != chunks[i] || screen != screens[i] {
			t.Errorf("frame %d lost source or output: %+v", i, frame)
		}
	}
	final := got.Frames[len(chunks)-1]
	if !got.Frames[2].Incomplete || final.Incomplete || final.Statements != 2 || final.Screen != nil || !strings.Contains(screen, text) {
		t.Errorf("unexpected partial/final snapshots: %+v", got.Frames)
	}
}

func TestReplayFrameLimit(t *testing.T) {
	recording := replay{count: maxReplayFrames}
	if err := recording.add("", "", &oui.Result{}); err == nil {
		t.Fatal("accepted an extra frame")
	}
}

func TestFailedReplayPreservesDestination(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.html")
	if err := os.WriteFile(path, []byte("previous recording"), 0600); err != nil {
		t.Fatal(err)
	}
	// Force a failure after the output file has been opened.
	original := replayTemplate
	defer func() { replayTemplate = original }()
	replayTemplate = ""
	var recording replay
	if err := recording.save(path, 72, 45); err == nil {
		t.Fatal("expected a write error")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "previous recording" {
		t.Fatalf("lost previous recording: %q, %v", data, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("unexpected files: %v, %v", entries, err)
	}
}

func TestReplayPreservesFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.html")
	if err := os.WriteFile(path, []byte("previous recording"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var recording replay
	if err := recording.add("", "ready", &oui.Result{}); err != nil {
		t.Fatal(err)
	}
	if err := recording.save(path, 72, 45); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("mode changed from %v to %v", before.Mode(), after.Mode())
	}
}

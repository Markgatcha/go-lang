package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	oui "github.com/Markgatcha/go-lang"
	"github.com/Markgatcha/go-lang/internal/web"
)

//go:embed replay.html
var replayTemplate string

// Bound the recording even for an open-ended SSE stream. We only open
// the destination once Finish and the entire recording have succeeded.
const maxReplayBytes = 24 << 20
const maxReplayFrames = 20000

type replay struct {
	frames     bytes.Buffer
	count      int
	lastScreen string
}

// A nil screen reuses the previous frame. Keep the original chunks so
// the player can seek even when only the source or diagnostics changed.
type replayFrame struct {
	Chunk      string      `json:"chunk"`
	Screen     *string     `json:"screen,omitempty"`
	Statements int         `json:"statements"`
	Incomplete bool        `json:"incomplete,omitempty"`
	Unresolved []string    `json:"unresolved,omitempty"`
	Errors     []oui.Error `json:"errors,omitempty"`
}

func (r *replay) add(chunk, screen string, result *oui.Result) error {
	frame := replayFrame{
		Chunk: chunk, Statements: result.Statements, Incomplete: result.Incomplete,
		Unresolved: result.Unresolved, Errors: result.Errors,
	}
	if r.count == 0 || screen != r.lastScreen {
		frame.Screen = &screen
	}
	// Keep encoding/json's default HTML escaping. The JSON lives inside
	// a script data block and may contain arbitrary source or tool output.
	data, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if r.count >= maxReplayFrames || r.frames.Len()+len(data)+1 > maxReplayBytes {
		return errors.New("recording exceeds 20,000 frames or 24 MiB of frame data; try a shorter stream or -max-lines")
	}
	if r.count > 0 {
		r.frames.WriteByte(',')
	}
	r.frames.Write(data)
	r.count++
	r.lastScreen = screen
	return nil
}

func (r *replay) writeTo(w io.Writer, width, delay int) error {
	page := strings.Replace(replayTemplate, "/* terminal.js */", web.TerminalJS, 1)
	before, after, ok := strings.Cut(page, "<!-- recording -->")
	if !ok {
		return errors.New("missing recording placeholder")
	}
	header := fmt.Sprintf(`{"width":%d,"delay":%d,"frames":[`, width, delay)
	_, err := io.Copy(w, io.MultiReader(strings.NewReader(before+header),
		bytes.NewReader(r.frames.Bytes()), strings.NewReader("]}"+after)))
	return err
}

func (r *replay) save(path string, width, delay int) error {
	if path == "-" {
		return r.writeTo(os.Stdout, width, delay)
	}
	// Write alongside the destination so a failed export leaves any
	// previous recording intact and the final rename stays on one volume.
	previous, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".go-lang-replay-*")
	if err != nil {
		return err
	}
	err = r.writeTo(f, width, delay)
	if err == nil && previous != nil && previous.Mode().IsRegular() {
		err = preserveReplayPermissions(f, previous)
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

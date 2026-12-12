// Command playground bundles the Go renderer, matching Go runtime and
// editable examples into a single HTML file. Run from the module root.
package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	oui "github.com/Markgatcha/go-lang"
	"github.com/Markgatcha/go-lang/internal/web"
)

//go:embed index.html
var page string

func main() {
	output := flag.String("out", "playground.html", "standalone HTML destination")
	flag.Parse()
	if err := build(*output); err != nil {
		fmt.Fprintln(os.Stderr, "playground:", err)
		os.Exit(1)
	}
}

func build(output string) error {
	dir, err := os.MkdirTemp("", "go-lang-playground-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	root := runtime.GOROOT()
	binary := filepath.Join(dir, "renderer.wasm")
	cmd := exec.Command(filepath.Join(root, "bin", "go"), "build", "-trimpath",
		"-ldflags=-s -w", "-o", binary, "./cmd/playground/wasm")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	data, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	var compressed bytes.Buffer
	zip := gzip.NewWriter(&compressed)
	if _, err := zip.Write(data); err != nil {
		return err
	}
	if err := zip.Close(); err != nil {
		return err
	}
	runtimeJS, err := os.ReadFile(filepath.Join(root, "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return err
	}
	license, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	if err != nil {
		return err
	}
	examples, err := json.Marshal(map[string]string{
		"lander":   string(oui.LanderExample),
		"solar":    string(oui.SolarExample),
		"showcase": string(oui.ShowcaseExample),
	})
	if err != nil {
		return err
	}
	html := strings.NewReplacer(
		"/* terminal.js */", web.TerminalJS,
		"/* wasm_exec.js */", string(runtimeJS),
		"<!-- Go license -->", "<!--\n"+string(license)+"\n-->",
		"<!-- examples -->", string(examples),
		"<!-- wasm -->", base64.StdEncoding.EncodeToString(compressed.Bytes()),
	).Replace(page)
	return os.WriteFile(output, []byte(html), 0644)
}

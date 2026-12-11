package golang_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if y < h/2 {
				img.Set(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageTruecolorBlockRender(t *testing.T) {
	lib := golang.TerminalLibrary()
	path := filepath.Join(t.TempDir(), "pic.png")
	if err := os.WriteFile(path, testPNG(t, 8, 4), 0644); err != nil {
		t.Fatal(err)
	}
	src := "root = Image(\"" + path + "\", \"a picture\")\n"
	res := golang.Parse(src, lib)
	out := golang.NewRenderer(8, true).Render(res)
	if !strings.Contains(out, "38;2;255;0;0") || !strings.Contains(out, "48;2;0;0;255") {
		t.Errorf("truecolor block missing:\n%q", out)
	}
	// Without color the alt/src text fallback stays.
	plain := golang.NewRenderer(80, false).Render(res)
	if !strings.Contains(plain, "a picture") {
		t.Errorf("plain fallback missing alt:\n%s", plain)
	}
	// Missing file also falls back to alt text.
	missing := golang.Parse("root = Image(\"/nonexistent/pic.png\", \"gone\")\n", lib)
	if out := golang.NewRenderer(80, true).Render(missing); !strings.Contains(out, "gone") {
		t.Errorf("missing image fallback missing alt:\n%s", out)
	}
	// HTTP-served image renders the same way.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(testPNG(t, 6, 6))
	}))
	defer srv.Close()
	remote := golang.Parse("root = Image(\""+srv.URL+"/pic.png\", \"remote\")\n", lib)
	out = golang.NewRenderer(6, true).Render(remote)
	if !strings.Contains(out, "38;2;") {
		t.Errorf("http image missing truecolor:\n%q", out)
	}
	// Non-image bytes fall back cleanly.
	bad := filepath.Join(t.TempDir(), "bad.png")
	_ = os.WriteFile(bad, []byte("not an image"), 0644)
	badRes := golang.Parse("root = Image(\""+bad+"\", \"broken\")\n", lib)
	if out := golang.NewRenderer(80, true).Render(badRes); !strings.Contains(out, "broken") {
		t.Errorf("undecodable fallback missing alt:\n%s", out)
	}
}

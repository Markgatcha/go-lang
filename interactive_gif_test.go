package golang

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
)

func TestHasAnimatedGIFDetection(t *testing.T) {
	// Two-frame GIF on disk (red -> blue, 500ms each).
	img1 := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img1.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	img2 := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img2.Set(x, y, color.RGBA{0, 0, 255, 255})
		}
	}
	var buf bytes.Buffer
	g := &gif.GIF{Image: []*image.Paletted{
		{Rect: image.Rect(0, 0, 4, 4), Pix: []uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Stride: 4, Palette: []color.Color{color.RGBA{255, 0, 0, 255}}},
		{Rect: image.Rect(0, 0, 4, 4), Pix: []uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Stride: 4, Palette: []color.Color{color.RGBA{0, 0, 255, 255}}},
	}, Delay: []int{50, 50}}
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "anim.gif")
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	lib := TerminalLibrary()
	s := NewSession(lib, "root = Image(\""+path+"\")\n", nil)
	cn := &interactiveCore{s: s}
	if !cn.hasAnimatedGIF() {
		t.Fatal("hasAnimatedGIF = false for .gif Image src")
	}
	s2 := NewSession(lib, "root = TextContent(\"x\")\n", nil)
	cn2 := &interactiveCore{s: s2}
	if cn2.hasAnimatedGIF() {
		t.Fatal("hasAnimatedGIF = true without any gif src")
	}
	_ = img1
	_ = img2
}

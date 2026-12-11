package golang

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"time"
)

// Animated GIF support: stdlib decoding (image/gif DecodeAll) plus
// compositing of every frame onto a full-size canvas, so the terminal
// renderers in image.go (imageBlockLines and friends, which sample by
// image.Bounds and treat alpha < 0x8000 as black) can consume any frame
// exactly like a still image. One composited copy is kept per frame;
// GIF frame rectangles and disposal methods are resolved up front, so
// playback code only has to pick a frame by elapsed time (gifFrameAt).

// defaultGIFDelay is used when a frame carries no (or a non-positive)
// delay: the de-facto browser floor for a 0-delay GIF frame.
const defaultGIFDelay = 100 * time.Millisecond

// maxGIFPixels bounds the composited canvas. Terminal images are
// downsampled to a few hundred cells, so anything far larger is never
// useful here, and a hostile header must not force a huge allocation
// (loadImage already caps the encoded input at maxImageBytes).
const maxGIFPixels = 32 << 20

// gifFrame is one composited GIF frame: a full logical-screen image
// (bounds always start at the origin, matching what imageBlockLines
// expects) and the time it should stay on screen.
type gifFrame struct {
	img   image.Image
	delay time.Duration
}

// GifFrame is the exported name of gifFrame, for external callers.
type GifFrame = gifFrame

// decodeGIF decodes data as an animated (or still) GIF and returns one
// composited full-frame image per GIF frame. ok is false when data is
// not a decodable GIF, is empty, or carries no frames; a single-frame
// GIF still returns one frame with ok=true so callers can treat it
// exactly like a still image.
func decodeGIF(data []byte) ([]gifFrame, bool) {
	if len(data) == 0 {
		return nil, false
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) == 0 {
		return nil, false
	}

	width, height := g.Config.Width, g.Config.Height
	if width <= 0 || height <= 0 {
		// Fall back to the union of the frame rectangles.
		b := image.Rectangle{}
		for _, f := range g.Image {
			if f != nil {
				b = b.Union(f.Bounds())
			}
		}
		width, height = b.Dx(), b.Dy()
	}
	if width <= 0 || height <= 0 || width > maxGIFPixels || height > maxGIFPixels ||
		int64(width)*int64(height) > maxGIFPixels {
		return nil, false
	}

	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	frames := make([]gifFrame, 0, len(g.Image))
	for i, frame := range g.Image {
		disposal := disposalAt(g, i)

		// DisposalPrevious restores the canvas to its state before
		// this frame was drawn; snapshot it now, before drawing.
		var before *image.RGBA
		if disposal == gif.DisposalPrevious {
			before = cloneRGBA(canvas)
		}

		if frame != nil {
			rect := frame.Bounds().Intersect(canvas.Bounds())
			if !rect.Empty() {
				// draw.Over leaves transparent frame pixels (the
				// GIF transparent index, alpha 0) untouched.
				draw.Draw(canvas, rect, frame, rect.Min, draw.Over)
			}
		}
		frames = append(frames, gifFrame{
			img:   cloneRGBA(canvas),
			delay: delayAt(g, i),
		})

		// Apply this frame's disposal so the canvas is ready for the
		// next frame. (After the last frame this is harmless.)
		switch disposal {
		case gif.DisposalBackground:
			// Clear only the rectangle this frame occupied back to
			// transparent; imageBlockLines renders transparent as
			// black, matching the still-image path. Outside the
			// rectangle the previous composite survives.
			if frame != nil {
				rect := frame.Bounds().Intersect(canvas.Bounds())
				if !rect.Empty() {
					draw.Draw(canvas, rect, image.NewUniform(color.Transparent), image.Point{}, draw.Src)
				}
			}
		case gif.DisposalPrevious:
			if before != nil {
				draw.Draw(canvas, canvas.Bounds(), before, before.Bounds().Min, draw.Src)
			}
		default:
			// DisposalNone (and unspecified/unknown values): leave
			// the canvas as-is; the next frame draws over it.
		}
	}
	if len(frames) == 0 {
		return nil, false
	}
	return frames, true
}

// DecodeGIF decodes data as an animated GIF into composited frames.
// See decodeGIF for the full contract; this exported wrapper serves
// external callers (and the golang_test package, which cannot reach
// the unexported helpers).
func DecodeGIF(data []byte) ([]gifFrame, bool) {
	return decodeGIF(data)
}

// gifFrameAt returns the frame on screen t after playback start,
// looping forever over the total duration. Zero or negative delays
// count as defaultGIFDelay so a malformed GIF cannot stall or
// divide-by-zero; negative t clamps to the first frame. It returns
// nil only for an empty frame list (or a list with no image).
func gifFrameAt(frames []gifFrame, t time.Duration) image.Image {
	if len(frames) == 0 {
		return nil
	}
	var total time.Duration
	for i := range frames {
		total += frameDelay(frames[i])
	}
	if total <= 0 {
		return frames[0].img
	}
	if t < 0 {
		t = 0
	}
	tt := t % total
	var acc time.Duration
	for i := range frames {
		acc += frameDelay(frames[i])
		if tt < acc && frames[i].img != nil {
			return frames[i].img
		}
	}
	// Only reachable when trailing frames carry no image.
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].img != nil {
			return frames[i].img
		}
	}
	return nil
}

// GifFrameAt is the exported name of gifFrameAt.
func GifFrameAt(frames []gifFrame, t time.Duration) image.Image {
	return gifFrameAt(frames, t)
}

// frameDelay normalizes a frame's delay for playback.
func frameDelay(f gifFrame) time.Duration {
	if f.delay <= 0 {
		return defaultGIFDelay
	}
	return f.delay
}

// delayAt returns frame i's delay in hundredths of a second (the GIF
// on-disk unit), defaulting to defaultGIFDelay.
func delayAt(g *gif.GIF, i int) time.Duration {
	if i >= 0 && i < len(g.Delay) && g.Delay[i] > 0 {
		return time.Duration(g.Delay[i]) * 10 * time.Millisecond
	}
	return defaultGIFDelay
}

// disposalAt returns frame i's disposal method, defaulting to leaving
// the canvas in place (DisposalNone) when unspecified.
func disposalAt(g *gif.GIF, i int) byte {
	if i >= 0 && i < len(g.Disposal) {
		return g.Disposal[i]
	}
	return gif.DisposalNone
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	if src == nil {
		return nil
	}
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

// gifFramesFor returns the decoded animation frames for src (2+
// frames only), caching per Renderer so repeated renders during
// interactive playback do not re-decode. Nil for static images.
func (r *Renderer) gifFramesFor(src string) []gifFrame {
	if f, ok := r.gifCache[src]; ok {
		return f
	}
	data, err := loadImageBytes(src)
	if err != nil {
		return nil
	}
	frames, ok := decodeGIF(data)
	if !ok || len(frames) < 2 {
		return nil
	}
	if r.gifCache == nil {
		r.gifCache = map[string][]gifFrame{}
	}
	r.gifCache[src] = frames
	return frames
}

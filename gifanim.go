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

// defaultGIFDelay is used when a frame carries no usable delay.
// Browsers (Chromium, Firefox, WebKit) treat GIF frame delays of
// 10ms or less (0 or 1 hundredth of a second on disk) as 100ms,
// replacing overly small delays that would flicker; delays of
// 2 hundredths (20ms) and up are honored as written. Mirroring
// that rule here keeps zero/tiny-delay GIFs from playing at
// uncontrolled speed while leaving legitimate fast animation
// (20ms+) intact.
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
	// loopCount mirrors gif.GIF.LoopCount for the source GIF:
	// 0 means loop forever (also the zero value, preserving the
	// historical GifFrameAt behavior for frames built without
	// decodeGIF), -1 (or any negative value) means show the
	// animation once and then freeze on the last frame, and a
	// positive value n means play it n+1 times in total (the
	// initial play plus n restarts), matching image/gif and
	// browser NETSCAPE2.0 loop-count semantics. decodeGIF stamps
	// the same loopCount on every frame; gifFrameAt reads the
	// first frame's.
	loopCount int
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

	// Logical-screen background color, if the GIF defines one in
	// its global color table; nil when it does not (no global
	// palette, or a BackgroundIndex outside it). The canvas starts
	// filled with it, as a browser composites the first (possibly
	// partial) frame over the logical screen background, and
	// DisposalBackground restores frame rectangles to it below.
	bgColor := gifBackgroundColor(g)

	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	if bgColor != nil {
		draw.Draw(canvas, canvas.Bounds(), image.NewUniform(bgColor), image.Point{}, draw.Src)
	}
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
			img:       cloneRGBA(canvas),
			delay:     delayAt(g, i),
			loopCount: g.LoopCount,
		})

		// Apply this frame's disposal so the canvas is ready for the
		// next frame. (After the last frame this is harmless.)
		switch disposal {
		case gif.DisposalBackground:
			// Clear only the rectangle this frame occupied, back
			// to the logical screen background color when the GIF
			// defines one (disposal method 2 per the GIF89a spec),
			// or to transparent when it does not; imageBlockLines
			// renders transparent as black, matching the
			// still-image path. Outside the rectangle the previous
			// composite survives.
			if frame != nil {
				rect := frame.Bounds().Intersect(canvas.Bounds())
				if !rect.Empty() {
					fill := bgColor
					if fill == nil {
						fill = color.Transparent
					}
					draw.Draw(canvas, rect, image.NewUniform(fill), image.Point{}, draw.Src)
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

// gifFrameAt returns the frame on screen t after playback start.
// Infinite-looping GIFs (loopCount 0, including frames built
// without decodeGIF) repeat over the total duration forever;
// finite-looping GIFs play loopCount+1 times in total and then
// freeze on the last frame, and play-once GIFs (loopCount < 0,
// e.g. files with no NETSCAPE2.0 loop extension) show each frame
// once and likewise freeze on the last frame instead of looping.
// Zero or negative delays count as defaultGIFDelay so a malformed
// GIF cannot stall or divide-by-zero; negative t clamps to the
// first frame. It returns nil only for an empty frame list (or a
// list with no image).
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
	if plays := loopPlays(frames); plays > 0 && t/total >= time.Duration(plays) {
		// Finite playback has finished: freeze on the last
		// frame that carries an image. (Division instead of
		// total*plays avoids Duration overflow for absurd
		// loop counts over long animations.)
		for i := len(frames) - 1; i >= 0; i-- {
			if frames[i].img != nil {
				return frames[i].img
			}
		}
		return nil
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

// frameDelay normalizes a frame's delay for playback: delays of
// 10ms or less (including zero/negative) become defaultGIFDelay,
// mirroring the browser clamp applied in delayAt for delays
// read from disk, so frames constructed by hand are clamped the
// same way.
func frameDelay(f gifFrame) time.Duration {
	if f.delay <= 10*time.Millisecond {
		return defaultGIFDelay
	}
	return f.delay
}

// loopPlays returns the total number of times the animation plays:
// 0 for loop-forever, 1 for play-once (loopCount < 0), and
// loopCount+1 otherwise. See the loopCount field on gifFrame.
func loopPlays(frames []gifFrame) int {
	if len(frames) == 0 {
		return 0
	}
	switch lc := frames[0].loopCount; {
	case lc == 0:
		return 0
	case lc < 0:
		return 1
	default:
		return lc + 1
	}
}

// delayAt returns frame i's delay converted from hundredths of a
// second (the GIF on-disk unit). Missing, zero, negative, and
// 1-hundredth (10ms) delays become defaultGIFDelay (100ms),
// mirroring Chromium/Firefox/WebKit, which rewrite delays of
// 10ms or less to 100ms; delays of 2 hundredths (20ms) and up
// are honored as written.
func delayAt(g *gif.GIF, i int) time.Duration {
	if i >= 0 && i < len(g.Delay) && g.Delay[i] > 1 {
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

// gifBackgroundColor returns the GIF's logical screen background
// color: the global color palette entry at BackgroundIndex.
// It returns nil when the GIF has no global palette (the common
// case for GIFs whose frames carry only local palettes) or when
// BackgroundIndex falls outside it, in which case callers fall
// back to a transparent canvas/clear color.
func gifBackgroundColor(g *gif.GIF) color.Color {
	if g == nil {
		return nil
	}
	pal, ok := g.Config.ColorModel.(color.Palette)
	if !ok || int(g.BackgroundIndex) >= len(pal) {
		return nil
	}
	return pal[g.BackgroundIndex]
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

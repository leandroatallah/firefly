package vfx

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// HorizontalLinesImage builds an image of the given dimensions filled with
// horizontal stripes alternating c0 (gap) and c1 (line). lineW is the pixel
// height of each line row; gaps between lines are also lineW tall so the
// pattern repeats every 2*lineW rows. Values <= 0 fall back to 1.
//
// The returned image owns its pixels; callers should cache it per/source
// dimensions instead of rebuilding every frame.
func HorizontalLinesImage(width, height, lineW int, c0, c1 color.Color) *ebiten.Image {
	if width <= 0 || height <= 0 {
		return ebiten.NewImage(1, 1)
	}
	pixels := HorizontalLinesPixels(width, height, lineW, c0, c1)

	img := ebiten.NewImage(width, height)
	img.WritePixels(pixels)
	return img
}

// HorizontalLinesPixels builds the RGBA byte buffer for horizontal stripes of
// the given dimensions alternating c0 (gap) and c1 (line), period 2*lineW.
// Exposed for testing and for callers that already own the destination image.
func HorizontalLinesPixels(width, height, lineW int, c0, c1 color.Color) []byte {
	pixels := make([]byte, 4*width*height)
	if width <= 0 || height <= 0 {
		return pixels
	}
	if lineW < 1 {
		lineW = 1
	}

	r0, g0, b0, a0 := colorRGBA(c0)
	r1, g1, b1, a1 := colorRGBA(c1)

	stride := width * 4
	for y := 0; y < height; y++ {
		row := y * stride
		onLine := ((y / lineW) & 1) == 1
		var r, g, b, a byte
		if onLine {
			r, g, b, a = r1, g1, b1, a1
		} else {
			r, g, b, a = r0, g0, b0, a0
		}
		for x := 0; x < stride; x += 4 {
			pixels[row+x+0] = r
			pixels[row+x+1] = g
			pixels[row+x+2] = b
			pixels[row+x+3] = a
		}
	}

	return pixels
}

// DrawHorizontalLines renders horizontal stripes into dst at (x, y) with the
// given width/height and line width, alternating c0 (gap) and c1 (line). It
// builds and discards an image each call; prefer HorizontalLinesImage when the
// same pattern is reused across frames.
func DrawHorizontalLines(dst *ebiten.Image, x, y, width, height, lineW int, c0, c1 color.Color) {
	if dst == nil || width <= 0 || height <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(HorizontalLinesImage(width, height, lineW, c0, c1), op)
}

package vfx

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// DitherImage builds an image of the given dimensions filled with a 2x2
// checkerboard pattern alternating c0 and c1. blockSize is the pixel side of
// each square; values <= 0 fall back to 1 (single-pixel dither).
//
// The returned image owns its pixels; callers should cache it per/source
// dimensions instead of rebuilding every frame.
func DitherImage(width, height, blockSize int, c0, c1 color.Color) *ebiten.Image {
	if width <= 0 || height <= 0 {
		return ebiten.NewImage(1, 1)
	}
	pixels := DitherPixels(width, height, blockSize, c0, c1)

	img := ebiten.NewImage(width, height)
	img.WritePixels(pixels)
	return img
}

// DitherPixels builds the RGBA byte buffer for a 2x2 checkerboard dither of the
// given dimensions and block size, alternating c0 and c1. Exposed for testing
// (and for callers that already own the destination image and want to write
// pixels directly without an intermediate allocation).
func DitherPixels(width, height, blockSize int, c0, c1 color.Color) []byte {
	pixels := make([]byte, 4*width*height)
	if width <= 0 || height <= 0 {
		return pixels
	}
	if blockSize < 1 {
		blockSize = 1
	}

	r0, g0, b0, a0 := colorRGBA(c0)
	r1, g1, b1, a1 := colorRGBA(c1)

	for y := 0; y < height; y++ {
		row := y * width * 4
		bx := (y / blockSize) & 1
		for x := 0; x < width; x++ {
			i := row + x*4
			parity := ((x / blockSize) & 1) ^ bx
			if parity == 0 {
				pixels[i+0], pixels[i+1], pixels[i+2], pixels[i+3] = r0, g0, b0, a0
			} else {
				pixels[i+0], pixels[i+1], pixels[i+2], pixels[i+3] = r1, g1, b1, a1
			}
		}
	}

	return pixels
}

// DrawDithering renders a 2x2 checkerboard dither into dst at (x, y) with the
// given width/height and block size. It builds and discards an image each call;
// prefer DitherImage when the same pattern is reused across frames.
func DrawDithering(dst *ebiten.Image, x, y, width, height, blockSize int, c0, c1 color.Color) {
	if dst == nil || width <= 0 || height <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(DitherImage(width, height, blockSize, c0, c1), op)
}

// colorRGBA normalizes any color.Color to 8-bit RGBA components.
func colorRGBA(c color.Color) (r, g, b, a byte) {
	if c == nil {
		return 0, 0, 0, 0xff
	}
	r0, g0, b0, a0 := c.RGBA()
	// RGBA() returns premultiplied 16-bit values in [0, 0xffff]; scale down to 8-bit.
	return byte(r0 >> 8), byte(g0 >> 8), byte(b0 >> 8), byte(a0 >> 8)
}

// bayer4x4 is a standard order-4 Bayer matrix, used to drive an ordered
// dither pattern whose density can be animated smoothly (see DitherPixelsRatio).
//
//nolint:gochecknoglobals // immutable lookup table
var bayer4x4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

// DitherPixelsRatio is the animated-density counterpart to DitherPixels.
// ratio is a value in [0, 1] (clamped): at 0 the buffer is solid c0; as ratio
// increases, pixels progressively flip to c1 following an ordered (Bayer)
// pattern; at ratio == 1 the buffer is solid c1 (fully revealed). The mapping
// is linear in the number of flipped pixels: ratio 0.5 flips half of the
// 16 Bayer levels. blockSize behaves as in DitherPixels.
func DitherPixelsRatio(width, height, blockSize int, c0, c1 color.Color, ratio float64) []byte {
	pixels := make([]byte, 4*width*height)
	if width <= 0 || height <= 0 {
		return pixels
	}
	if blockSize < 1 {
		blockSize = 1
	}
	if ratio < 0 {
		ratio = 0
	} else if ratio > 1 {
		ratio = 1
	}
	threshold := ratio * 16 // 16/16 Bayer levels flip to c1 at ratio == 1
	r0, g0, b0, a0 := colorRGBA(c0)
	r1, g1, b1, a1 := colorRGBA(c1)
	for y := 0; y < height; y++ {
		row := y * width * 4
		by := (y / blockSize) & 3
		for x := 0; x < width; x++ {
			i := row + x*4
			bx := (x / blockSize) & 3
			if float64(bayer4x4[by][bx]) < threshold {
				pixels[i+0], pixels[i+1], pixels[i+2], pixels[i+3] = r1, g1, b1, a1
			} else {
				pixels[i+0], pixels[i+1], pixels[i+2], pixels[i+3] = r0, g0, b0, a0
			}
		}
	}
	return pixels
}

// DitherImageRatio is the animated-density counterpart to DitherImage; see
// DitherPixelsRatio for how ratio behaves.
func DitherImageRatio(width, height, blockSize int, c0, c1 color.Color, ratio float64) *ebiten.Image {
	if width <= 0 || height <= 0 {
		return ebiten.NewImage(1, 1)
	}
	pixels := DitherPixelsRatio(width, height, blockSize, c0, c1, ratio)
	img := ebiten.NewImage(width, height)
	img.WritePixels(pixels)
	return img
}

// DrawDitheringRatio is the animated-density counterpart to DrawDithering;
// see DitherPixelsRatio for how ratio behaves.
func DrawDitheringRatio(dst *ebiten.Image, x, y, width, height, blockSize int, c0, c1 color.Color, ratio float64) {
	if dst == nil || width <= 0 || height <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(DitherImageRatio(width, height, blockSize, c0, c1, ratio), op)
}

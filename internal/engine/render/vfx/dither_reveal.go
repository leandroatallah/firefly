package vfx

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// DitherReveal holds cached scratch image and dither mask for
// animating a source image reveal via Bayer dither.
type DitherReveal struct {
	scratch    *ebiten.Image // cached composite output
	mask       *ebiten.Image // Bayer dither mask (opaque white)
	srcW, srcH int
}

//nolint:gochecknoglobals
var (
	transparentBlack = color.NRGBA{0, 0, 0, 0}
	opaqueWhite      = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

// NewDitherReveal constructs a new DitherReveal with empty cache.
func NewDitherReveal() *DitherReveal {
	return &DitherReveal{}
}

// Image returns a dither-revealed version of src at the given ratio.
// ratio 0 = fully transparent; ratio 1 = pixel-equal to src.
// blockSize < 1 falls back to 1. nil or zero-size src returns 1x1 transparent image.
// Scratch and mask reallocated only when src.Bounds() size changes.
func (d *DitherReveal) Image(src *ebiten.Image, blockSize int, ratio float64) *ebiten.Image {
	if src == nil {
		return ebiten.NewImage(1, 1)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return ebiten.NewImage(1, 1)
	}
	if blockSize < 1 {
		blockSize = 1
	}

	// Reallocate cache if source size changed
	if d.scratch == nil || d.srcW != w || d.srcH != h {
		d.scratch = ebiten.NewImage(w, h)
		d.mask = ebiten.NewImage(w, h)
		d.srcW, d.srcH = w, h
	}

	// Build opaque-white Bayer mask at current ratio
	// c0 = transparent black (0,0,0,0), c1 = opaque white (255,255,255,255)
	maskPixels := DitherPixelsRatio(w, h, blockSize, transparentBlack, opaqueWhite, ratio)
	d.mask.WritePixels(maskPixels)

	// Composite: src atop mask via SourceAtop (src pixels where mask opaque)
	// Draw mask first (as destination), then draw src atop it
	d.scratch.Clear()
	d.scratch.DrawImage(d.mask, nil) // draw mask normally (opaque white = visible)
	op := &ebiten.DrawImageOptions{}
	op.Blend = ebiten.BlendSourceAtop
	d.scratch.DrawImage(src, op) // draw src atop mask: src where mask opaque, transparent where mask transparent

	return d.scratch
}

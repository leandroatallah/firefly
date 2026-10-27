package qte

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Theme-neutral draw primitives over the software vector path (headless-safe
// on ebiten.NewImage). Read parameters only; all color/styling via params.
// Guards: nil dst, empty rect, radius<=0 and ratio NaN/<=0 are safe no-ops.

// DrawBar draws a horizontal bar in r: full track fill, then fill over the
// left ratio*r.Dx(). Ratio<=0/NaN → track only; ratio>=1 → full fill.
func DrawBar(dst *ebiten.Image, r image.Rectangle, ratio float64, fill, track color.Color) {
	if dst == nil || r.Empty() {
		return
	}
	DrawRectFilled(dst, r, track)
	dx := r.Dx()
	width := dx
	switch {
	case math.IsNaN(ratio) || ratio <= 0:
		return
	case ratio < 1:
		width = int(ratio * float64(dx))
	}
	DrawRectFilled(dst, image.Rect(r.Min.X, r.Min.Y, r.Min.X+width, r.Max.Y), fill)
}

// DrawBarTicks draws 1px vertical tick lines across r at
// x = r.Min.X + ratio*r.Dx(). Ratios outside [0,1] (and NaN) are skipped.
func DrawBarTicks(dst *ebiten.Image, r image.Rectangle, ratios []float64, c color.Color) {
	if dst == nil || r.Empty() || len(ratios) == 0 {
		return
	}
	for _, ratio := range ratios {
		if math.IsNaN(ratio) || ratio < 0 || ratio > 1 {
			continue
		}
		x := r.Min.X + int(ratio*float64(r.Dx()))
		DrawRectFilled(dst, image.Rect(x, r.Min.Y, x+1, r.Max.Y), c)
	}
}

// DrawLaneStrip fills r as a continuous strip.
func DrawLaneStrip(dst *ebiten.Image, r image.Rectangle, c color.Color) {
	DrawRectFilled(dst, r, c)
}

// DrawHLine draws a 1px horizontal line spanning x0..x1 inclusive at y.
func DrawHLine(dst *ebiten.Image, x0, x1, y int, c color.Color) {
	if dst == nil {
		return
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	DrawRectFilled(dst, image.Rect(x0, y, x1+1, y+1), c)
}

// DrawVLine draws a 1px vertical line spanning y0..y1 inclusive at x.
func DrawVLine(dst *ebiten.Image, x, y0, y1 int, c color.Color) {
	if dst == nil {
		return
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	DrawRectFilled(dst, image.Rect(x, y0, x+1, y1+1), c)
}

// DrawRectFilled fills r (half-open) with c.
func DrawRectFilled(dst *ebiten.Image, r image.Rectangle, c color.Color) {
	if dst == nil || r.Empty() || c == nil {
		return
	}
	vector.FillRect(
		dst,
		float32(r.Min.X),
		float32(r.Min.Y),
		float32(r.Dx()),
		float32(r.Dy()),
		c,
		false,
	)
}

// DrawCircleFilled fills a circle centered at (cx,cy) with the given radius.
func DrawCircleFilled(dst *ebiten.Image, cx, cy, radius float64, c color.Color) {
	if dst == nil || c == nil || math.IsNaN(radius) || radius <= 0 {
		return
	}
	vector.FillCircle(dst, float32(cx), float32(cy), float32(radius), c, false)
}

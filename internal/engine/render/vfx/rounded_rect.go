package vfx

import (
	"math"

	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// RoundedRectImage builds a width x height image with rounded corners of the
// given radius. A ring border pixels thick is filled with borderColor; the
// interior is filled with fillColor. Pixels outside the rounded outline are
// fully transparent. radius <= 0 produces a plain rectangle; it is clamped to
// at most half the smaller dimension.
//
// The returned image owns its pixels; callers should cache it per source
// dimensions instead of rebuilding every frame.
func RoundedRectImage(width, height, border, radius int, fill, borderColor color.Color) *ebiten.Image {
	if width <= 0 || height <= 0 {
		return ebiten.NewImage(1, 1)
	}
	img := ebiten.NewImage(width, height)
	img.WritePixels(RoundedRectPixels(width, height, border, radius, fill, borderColor))
	return img
}

// RoundedRectPixels builds the RGBA byte buffer for a rounded rectangle. Pixels
// outside the outline are fully transparent. Exposed for testing and callers
// that own the destination image.
func RoundedRectPixels(width, height, border, radius int, fill, borderColor color.Color) []byte {
	pixels := make([]byte, 4*width*height)
	if width <= 0 || height <= 0 {
		return pixels
	}
	if border < 0 {
		border = 0
	}
	maxRadius := width
	if height < maxRadius {
		maxRadius = height
	}
	if maxRadius /= 2; radius > maxRadius {
		radius = maxRadius
	}
	if radius < 0 {
		radius = 0
	}

	fr, fg, fb, fa := colorRGBA(fill)
	br, bg, bb, ba := colorRGBA(borderColor)
	radius2 := float64(radius) * float64(radius)

	for y := 0; y < height; y++ {
		row := y * width * 4
		for x := 0; x < width; x++ {
			i := row + x*4
			if !insideRoundedRect(x, y, width, height, radius, radius2) {
				continue
			}
			if border > 0 && onBorderRing(x, y, width, height, border, radius) {
				pixels[i+0], pixels[i+1], pixels[i+2], pixels[i+3] = br, bg, bb, ba
				continue
			}
			pixels[i+0], pixels[i+1], pixels[i+2], pixels[i+3] = fr, fg, fb, fa
		}
	}
	return pixels
}

// insideRoundedRect reports whether (x, y) lies within the rounded outline of a
// width x height rectangle with corner radius r. r2 is r*r precomputed.
func insideRoundedRect(x, y, width, height, r int, r2 float64) bool {
	if x < 0 || y < 0 || x >= width || y >= height {
		return false
	}
	if r <= 0 {
		return true
	}
	cx, cy := cornerCenter(x, y, width, height, r)
	if cx < 0 || cy < 0 {
		return true
	}
	dx := float64(x - cx)
	dy := float64(y - cy)
	return dx*dx+dy*dy <= r2
}

// onBorderRing reports whether (x, y) is within the outer border-pixel-thick
// ring of the rounded outline.
func onBorderRing(x, y, width, height, border, r int) bool {
	if border <= 0 {
		return false
	}
	// Distance from the straight edges (min of the four straight-edge gaps).
	d := x
	if v := y; v < d {
		d = v
	}
	if v := width - 1 - x; v < d {
		d = v
	}
	if v := height - 1 - y; v < d {
		d = v
	}

	if r <= 0 {
		return d < border
	}

	cx, cy := cornerCenter(x, y, width, height, r)
	if cx < 0 || cy < 0 {
		return d < border
	}
	dx := float64(x - cx)
	dy := float64(y - cy)
	// Distance outward from the arc: radius - distance_from_corner_center.
	dist := float64(r) - math.Sqrt(dx*dx+dy*dy)
	if dist < 0 {
		dist = 0
	}
	// Use the smaller of the straight-edge distance and the arc distance so the
	// border ring stays uniform around corners.
	if float64(d) < dist {
		dist = float64(d)
	}
	return dist < float64(border)
}

// cornerCenter returns the arc center for the corner containing (x, y), or
// (-1, -1) when the point is not in a corner quadrant. Corner centers are at
// (r, r), (w-1-r, r), (r, h-1-r), (w-1-r, h-1-r).
func cornerCenter(x, y, width, height, r int) (int, int) {
	inLeft := x < r
	inRight := x >= width-r
	inTop := y < r
	inBottom := y >= height-r
	if !inLeft && !inRight {
		return -1, -1
	}
	if !inTop && !inBottom {
		return -1, -1
	}
	cx := r
	if inRight {
		cx = width - 1 - r
	}
	cy := r
	if inBottom {
		cy = height - 1 - r
	}
	return cx, cy
}

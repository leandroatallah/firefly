// Package layout provides simple flexbox-inspired position helpers for placing
// elements inside a rectangular range of an image.
package layout

import "image"

// CrossAlign selects how elements are positioned on the cross axis (the axis
// perpendicular to the main layout direction) when there is leftover space.
type CrossAlign int

const (
	// CrossStart aligns elements to the start (top) of the cross axis.
	CrossStart CrossAlign = iota
	// CrossCenter aligns elements to the middle of the cross axis.
	CrossCenter
	// CrossEnd aligns elements to the end (bottom) of the cross axis.
	CrossEnd
)

// CenterRow returns the top-left position of each of count uniform-sized
// elements laid out in a single horizontal row inside r, mimicking CSS flexbox
// `justify-content: center` with the given gap between siblings.
//
// elemW/elemH are the uniform element dimensions. gap is the spacing between
// consecutive siblings (0 produces adjacent elements). cross selects the
// vertical alignment of the row within r (CrossCenter mirrors align-items:
// center).
//
// When the row overflows r (total width exceeds r.Dx()), elements are packed
// starting at r.Min.X with no negative gap; callers must ensure elemW is small
// enough or handle overflow themselves.
//
// Returns a slice of length count; the backing array is freshly allocated.
// count <= 0 returns nil.
func CenterRow(r image.Rectangle, count, elemW, elemH, gap int, cross CrossAlign) []image.Point {
	if count <= 0 || elemW <= 0 || elemH <= 0 {
		return nil
	}
	if gap < 0 {
		gap = 0
	}
	total := count*elemW + (count-1)*gap
	startX := r.Min.X
	if dx := r.Dx(); total <= dx {
		startX += (dx - total) / 2
	}
	// Cross-axis position.
	var startY int
	if dy := r.Dy(); elemH <= dy {
		switch cross {
		case CrossStart:
			startY = r.Min.Y
		case CrossEnd:
			startY = r.Min.Y + (dy - elemH)
		default:
			startY = r.Min.Y + (dy-elemH)/2
		}
	} else {
		startY = r.Min.Y
	}
	pts := make([]image.Point, count)
	x := startX
	for i := range pts {
		pts[i] = image.Pt(x, startY)
		x += elemW + gap
	}
	return pts
}

// Row returns the top-left position of each element in elems, laid out in a
// single horizontal row inside r, mimicking CSS flexbox `justify-content:
// center` with the given gap between siblings. Unlike CenterRow, elements
// may have different widths and heights.
//
// gap is the spacing between consecutive siblings (0 produces adjacent
// elements, negative values are clamped to 0). cross selects the vertical
// alignment of each element within r (CrossCenter mirrors align-items:
// center); it's evaluated per element since heights may differ.
//
// When the row overflows r (total width exceeds r.Dx()), elements are packed
// starting at r.Min.X with no negative gap; callers must ensure widths are
// small enough or handle overflow themselves.
//
// Returns a slice of length len(elems); the backing array is freshly
// allocated. An empty elems returns nil.
func Row(r image.Rectangle, elems []Sized, gap int, cross CrossAlign) []image.Point {
	if len(elems) == 0 {
		return nil
	}
	if gap < 0 {
		gap = 0
	}

	total := (len(elems) - 1) * gap
	for _, e := range elems {
		if w := e.Width(); w > 0 {
			total += w
		}
	}

	startX := r.Min.X
	if dx := r.Dx(); total <= dx {
		startX += (dx - total) / 2
	}

	dy := r.Dy()
	pts := make([]image.Point, len(elems))
	x := startX
	for i, e := range elems {
		w := e.Width()
		if w < 0 {
			w = 0
		}
		h := e.Height()

		var y int
		if h <= dy {
			switch cross {
			case CrossStart:
				y = r.Min.Y
			case CrossEnd:
				y = r.Min.Y + (dy - h)
			default:
				y = r.Min.Y + (dy-h)/2
			}
		} else {
			y = r.Min.Y
		}

		pts[i] = image.Pt(x, y)
		x += w + gap
	}
	return pts
}

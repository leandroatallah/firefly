// flex_test.go
package layout

import (
	"image"
	"testing"
)

// uniform builds a []Sized of n elements all sharing the same w/h, letting us
// port the old CenterRow(count, elemW, elemH, ...) call shape onto Row.
func uniform(n, w, h int) []Sized {
	elems := make([]Sized, n)
	for i := range elems {
		elems[i] = Size{W: w, H: h}
	}
	return elems
}

func TestRowEmptyReturnsNil(t *testing.T) {
	if got := Row(image.Rect(0, 0, 10, 10), nil, 1, CrossCenter); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
	if got := Row(image.Rect(0, 0, 10, 10), []Sized{}, 1, CrossCenter); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestRowZeroSizeElementDoesNotPanic(t *testing.T) {
	// A zero-width/zero-height element is treated as a valid (spacer-like)
	// element rather than rejected; it just contributes nothing to total.
	r := image.Rect(0, 0, 10, 10)
	elems := []Sized{Size{W: 0, H: 2}, Size{W: 2, H: 0}}
	got := Row(r, elems, 1, CrossCenter)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
}

func TestRowNegativeGapClampsToZero(t *testing.T) {
	got := Row(image.Rect(0, 0, 12, 4), uniform(2, 4, 2), -5, CrossCenter)
	want := []image.Point{{2, 1}, {6, 1}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pos[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestRowCenterCenterExact(t *testing.T) {
	// container 10x4, 2 elems 4x2, gap 2 -> total 10 wide, 0 leftover.
	got := Row(image.Rect(0, 0, 10, 4), uniform(2, 4, 2), 2, CrossCenter)
	want := []image.Point{{0, 1}, {6, 1}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pos[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestRowCrossAlignments(t *testing.T) {
	r := image.Rect(0, 0, 10, 8)
	cases := []struct {
		cross CrossAlign
		wantY int
	}{
		{CrossStart, 0},
		{CrossCenter, 3},
		{CrossEnd, 6},
	}
	for _, tc := range cases {
		got := Row(r, uniform(1, 2, 2), 0, tc.cross)
		if got[0].Y != tc.wantY {
			t.Fatalf("cross=%v Y=%d, want %d", tc.cross, got[0].Y, tc.wantY)
		}
		// X always centered: container 10, elem 2 -> leftover 8 -> start at 4.
		if got[0].X != 4 {
			t.Fatalf("cross=%v X=%d, want 4", tc.cross, got[0].X)
		}
	}
}

func TestRowOverflowPacksFromMinX(t *testing.T) {
	// total width 14 > container 4: overflow; packs from r.Min.X=2, step = elemW+gap = 4.
	got := Row(image.Rect(2, 0, 6, 4), uniform(4, 2, 2), 2, CrossCenter)
	want := []image.Point{{2, 1}, {6, 1}, {10, 1}, {14, 1}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pos[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestRowElemTallerThanContainerClampsYToMin(t *testing.T) {
	// elemH 6 > container dy 4 -> Y clamps to r.Min.Y regardless of align.
	got := Row(image.Rect(0, 0, 10, 4), uniform(2, 2, 6), 0, CrossEnd)
	for i := range got {
		if got[i].Y != 0 {
			t.Fatalf("pos[%d].Y = %d, want 0 (overflow clamp)", i, got[i].Y)
		}
	}
}

func TestRowSingleElementCentered(t *testing.T) {
	got := Row(image.Rect(0, 0, 10, 10), uniform(1, 2, 4), 0, CrossCenter)
	want := image.Pt(4, 3)
	if got[0] != want {
		t.Fatalf("single = %v, want %v", got[0], want)
	}
}

func TestRowRespectsRectOrigin(t *testing.T) {
	r := image.Rect(100, 50, 110, 60)
	got := Row(r, uniform(2, 2, 2), 2, CrossCenter)
	// total width 6, container 10 -> leftover 4 -> start X = 102. Y center: (10-2)/2=4 -> 54.
	want := []image.Point{{102, 54}, {106, 54}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pos[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

// TestRowHeterogeneousWidths exercises the actual reason Row exists: elements
// with different widths/heights laid out and cross-aligned independently.
func TestRowHeterogeneousWidths(t *testing.T) {
	r := image.Rect(0, 0, 20, 10)
	elems := []Sized{
		Size{W: 4, H: 2}, // short
		Size{W: 6, H: 8}, // tall
		Size{W: 2, H: 4}, // medium
	}
	// total = 4+6+2 + gaps(2*1) = 12+2 = 14 <= 20 -> centered: leftover 6 -> startX 3.
	got := Row(r, elems, 1, CrossCenter)

	wantX := []int{3, 8, 15} // 3, 3+4+1=8, 8+6+1=15
	for i, wx := range wantX {
		if got[i].X != wx {
			t.Fatalf("pos[%d].X = %d, want %d", i, got[i].X, wx)
		}
	}

	// Cross-center per element against dy=10: y = (10-h)/2.
	wantY := []int{4, 1, 3} // (10-2)/2, (10-8)/2, (10-4)/2
	for i, wy := range wantY {
		if got[i].Y != wy {
			t.Fatalf("pos[%d].Y = %d, want %d", i, got[i].Y, wy)
		}
	}
}

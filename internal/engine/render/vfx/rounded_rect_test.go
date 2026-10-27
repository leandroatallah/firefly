package vfx

import (
	"image/color"
	"testing"
)

func TestRoundedRectPixelsZeroDimsReturnsEmpty(t *testing.T) {
	if buf := RoundedRectPixels(0, 0, 1, 2, color.Black, color.White); len(buf) != 0 {
		t.Fatalf("len(buf) = %d, want 0", len(buf))
	}
}

func TestRoundedRectImageZeroDimsSafe(t *testing.T) {
	if img := RoundedRectImage(0, 0, 1, 2, color.Black, color.White); img == nil {
		t.Fatal("expected non-nil image for zero dims")
	}
}

func TestRoundedRectPixelsRadiusZeroFillsFullRect(t *testing.T) {
	const w, h = 4, 4
	buf := RoundedRectPixels(w, h, 0, 0, color.NRGBA{R: 0, A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			if buf[i+3] != 0xff {
				t.Fatalf("pixel(%d,%d) alpha = %d, want 0xff (no rounding)", x, y, buf[i+3])
			}
		}
	}
}

func TestRoundedRectPixelsClampsOversizedRadius(t *testing.T) {
	const w, h = 4, 4
	buf := RoundedRectPixels(w, h, 0, 100, color.NRGBA{R: 0, A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	// radius clamped to min(w,h)/2 = 2; interior pixel stays opaque.
	i := (2*w + 2) * 4
	if buf[i+3] != 0xff {
		t.Fatalf("center alpha = %d, want 0xff", buf[i+3])
	}
}

func TestRoundedRectPixelsCornersTransparent(t *testing.T) {
	const w, h, r = 8, 8, 3
	buf := RoundedRectPixels(w, h, 0, r, color.NRGBA{R: 0, A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	// (0,0) is outside the arc of radius 3 centered at (3,3).
	for _, p := range [][2]int{{0, 0}, {7, 0}, {0, 7}, {7, 7}} {
		i := (p[1]*w + p[0]) * 4
		if buf[i+3] != 0 {
			t.Fatalf("corner(%d,%d) alpha = %d, want 0", p[0], p[1], buf[i+3])
		}
	}
}

func TestRoundedRectPixelsBorderRingUsesBorderColor(t *testing.T) {
	const w, h = 6, 6
	buf := RoundedRectPixels(w, h, 2, 2, color.NRGBA{R: 0, A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	// Top-middle outer pixel sits on the straight border ring.
	i := (0*w + 3) * 4
	if buf[i+0] != 0xff || buf[i+3] != 0xff {
		t.Fatalf("border pixel(3,0) = (R=%d, a=%d), want R=0xff a=0xff", buf[i+0], buf[i+3])
	}
	// Center belongs to the interior fill (R=0).
	i = (3*w + 3) * 4
	if buf[i+0] != 0 || buf[i+3] != 0xff {
		t.Fatalf("center pixel(3,3) = (R=%d, a=%d), want R=0 a=0xff", buf[i+0], buf[i+3])
	}
}

func TestRoundedRectPixelsInteriorIsFillColor(t *testing.T) {
	const w, h = 7, 7
	buf := RoundedRectPixels(w, h, 0, 2, color.NRGBA{R: 10, G: 20, B: 30, A: 0xff}, color.NRGBA{R: 0xff, A: 0xff})
	i := (5*w + 5) * 4
	if buf[i+0] != 10 || buf[i+1] != 20 || buf[i+2] != 30 || buf[i+3] != 0xff {
		t.Fatalf("interior pixel(5,5) = (%d,%d,%d,%d), want (10,20,30,0xff)",
			buf[i+0], buf[i+1], buf[i+2], buf[i+3])
	}
}

func TestRoundedRectPixelsNilColorsSafe(t *testing.T) {
	buf := RoundedRectPixels(2, 2, 1, 0, nil, nil)
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0xff {
			t.Fatalf("alpha at %d = %d, want 0xff", i, buf[i])
		}
	}
}

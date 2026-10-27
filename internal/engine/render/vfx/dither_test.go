package vfx

import (
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestDitherPixelsAlternatesColors(t *testing.T) {
	c0 := color.NRGBA{R: 0, G: 0, B: 0, A: 0xff}
	c1 := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

	const w, h = 4, 4
	buf := DitherPixels(w, h, 1, c0, c1)
	if len(buf) != 4*w*h {
		t.Fatalf("len(buf) = %d, want %d", len(buf), 4*w*h)
	}
	at := func(x, y int) (byte, byte, byte, byte) {
		i := (y*w + x) * 4
		return buf[i+0], buf[i+1], buf[i+2], buf[i+3]
	}

	cases := []struct {
		x, y     int
		wantByte byte
	}{
		{0, 0, 0},    // parity 0 -> c0 black
		{1, 0, 0xff}, // parity 1 -> c1 white
		{0, 1, 0xff}, // parity 1 -> c1
		{1, 1, 0},    // parity 0 -> c0
		{2, 2, 0},    // parity 0 -> c0
		{3, 3, 0},    // parity 0 -> c0
	}
	for _, tc := range cases {
		r, g, b, _ := at(tc.x, tc.y)
		if r != tc.wantByte || g != tc.wantByte || b != tc.wantByte {
			t.Fatalf("pixel(%d,%d) = (%d,%d,%d), want all %d",
				tc.x, tc.y, r, g, b, tc.wantByte)
		}
	}
}

func TestDitherPixelsBlockSizeCoversRegion(t *testing.T) {
	c0 := color.NRGBA{R: 10, A: 0xff}
	c1 := color.NRGBA{R: 200, A: 0xff}

	const w, h = 4, 4
	buf := DitherPixels(w, h, 2, c0, c1)

	// Top-left 2x2 block belongs to parity 0 -> c0 (R=10).
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			i := (y*w + x) * 4
			if buf[i+0] != 10 {
				t.Fatalf("block(0,0) pixel(%d,%d) R=%d, want 10", x, y, buf[i+0])
			}
		}
	}
	// Block at x>=2,y<2 is parity 1 -> c1 (R=200).
	for y := 0; y < 2; y++ {
		for x := 2; x < 4; x++ {
			i := (y*w + x) * 4
			if buf[i+0] != 200 {
				t.Fatalf("block(1,0) pixel(%d,%d) R=%d, want 200", x, y, buf[i+0])
			}
		}
	}
}

func TestDitherPixelsNilColorsSafe(t *testing.T) {
	buf := DitherPixels(2, 2, 1, nil, nil)
	// nil -> (0,0,0,255); nil for both -> all-black opaque.
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0xff {
			t.Fatalf("alpha at %d = %d, want 0xff", i, buf[i])
		}
	}
}

func TestDitherPixelsZeroDimsReturnsEmpty(t *testing.T) {
	if buf := DitherPixels(0, 0, 1, color.Black, color.White); len(buf) != 0 {
		t.Fatalf("len(buf) = %d, want 0", len(buf))
	}
}

func TestDitherPixelsBlockSizeNonPositiveDefaultsOne(t *testing.T) {
	c0 := color.NRGBA{R: 0, A: 0xff}
	c1 := color.NRGBA{R: 0xff, A: 0xff}

	buf := DitherPixels(2, 2, 0, c0, c1)
	// With effective blockSize=1, (0,0)->c0 and (1,0)->c1.
	if buf[0] != 0 {
		t.Fatalf("pixel(0,0) R=%d, want 0", buf[0])
	}
	if buf[4] != 0xff {
		t.Fatalf("pixel(1,0) R=%d, want 0xff", buf[4])
	}
}

func TestDitherImageNonNil(t *testing.T) {
	img := DitherImage(2, 2, 1, color.Black, color.White)
	if img == nil {
		t.Fatal("expected non-nil image")
	}
}

func TestDitherImageZeroDimsSafe(t *testing.T) {
	if img := DitherImage(0, 0, 1, color.Black, color.White); img == nil {
		t.Fatal("expected non-nil image for zero dims")
	}
}

func TestDrawDitheringNilDstSafe(t *testing.T) {
	// Should not panic on nil destination.
	DrawDithering(nil, 0, 0, 4, 4, 1, color.Black, color.White)
}

func TestDrawDitheringZeroDimsNoop(t *testing.T) {
	dst := ebiten.NewImage(4, 4)
	// Should not panic and should leave dst untouched (no pixels readable in
	// headless, so just exercising the path).
	DrawDithering(dst, 0, 0, 0, 0, 1, color.Black, color.White)
}

func TestColorRGBANil(t *testing.T) {
	r, g, b, a := colorRGBA(nil)
	if r != 0 || g != 0 || b != 0 || a != 0xff {
		t.Fatalf("colorRGBA(nil) = (%d,%d,%d,%d), want (0,0,0,255)", r, g, b, a)
	}
}

func TestColorRGBAScalesTo8Bit(t *testing.T) {
	r, g, b, a := colorRGBA(color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xff})
	if r != 0x10 || g != 0x20 || b != 0x30 || a != 0xff {
		t.Fatalf("colorRGBA = (%d,%d,%d,%d), want (16,32,48,255)", r, g, b, a)
	}
}

func TestDitherPixelsRatioZeroIsSolidC0(t *testing.T) {
	c0 := color.NRGBA{R: 10, A: 0xff}
	c1 := color.NRGBA{R: 200, A: 0xff}
	buf := DitherPixelsRatio(4, 4, 1, c0, c1, 0)
	for i := 0; i < len(buf); i += 4 {
		if buf[i] != 10 {
			t.Fatalf("pixel R=%d at %d, want 10 (solid c0)", buf[i], i)
		}
	}
}

func TestDitherPixelsRatioOneIsFullyC1(t *testing.T) {
	c0 := color.NRGBA{R: 10, A: 0xff}
	c1 := color.NRGBA{R: 200, A: 0xff}
	buf := DitherPixelsRatio(4, 4, 1, c0, c1, 1)
	for i := 0; i < len(buf); i += 4 {
		if buf[i] != 200 {
			t.Fatalf("pixel R=%d at %d, want 200 (fully c1)", buf[i], i)
		}
	}
}

func TestDitherPixelsRatioMidIsEqualSplit(t *testing.T) {
	c0 := color.NRGBA{R: 10, A: 0xff}
	c1 := color.NRGBA{R: 200, A: 0xff}
	buf := DitherPixelsRatio(4, 4, 1, c0, c1, 0.5)
	var c0n, c1n int
	for i := 0; i < len(buf); i += 4 {
		switch buf[i] {
		case 10:
			c0n++
		case 200:
			c1n++
		default:
			t.Fatalf("unexpected R=%d at %d", buf[i], i)
		}
	}
	if c0n != c1n {
		t.Fatalf("c0n=%d c1n=%d, want equal split at ratio=0.5", c0n, c1n)
	}
}

func TestDitherPixelsRatioClampsOutOfRange(t *testing.T) {
	c0 := color.NRGBA{R: 10, A: 0xff}
	c1 := color.NRGBA{R: 200, A: 0xff}
	below := DitherPixelsRatio(4, 4, 1, c0, c1, -1)
	above := DitherPixelsRatio(4, 4, 1, c0, c1, 2)
	zero := DitherPixelsRatio(4, 4, 1, c0, c1, 0)
	one := DitherPixelsRatio(4, 4, 1, c0, c1, 1)
	for i := range below {
		if below[i] != zero[i] {
			t.Fatalf("ratio=-1 should clamp to ratio=0 at %d", i)
		}
		if above[i] != one[i] {
			t.Fatalf("ratio=2 should clamp to ratio=1 at %d", i)
		}
	}
}

func TestDitherImageRatioNonNil(t *testing.T) {
	if img := DitherImageRatio(2, 2, 1, color.Black, color.White, 0.5); img == nil {
		t.Fatal("expected non-nil image")
	}
}

func TestDrawDitheringRatioNilDstSafe(t *testing.T) {
	DrawDitheringRatio(nil, 0, 0, 4, 4, 1, color.Black, color.White, 0.5)
}

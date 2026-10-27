package vfx

import (
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestHorizontalLinesPixelsAlternatesByRow(t *testing.T) {
	c0 := color.NRGBA{R: 0, G: 0, B: 0, A: 0xff}
	c1 := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

	const w, h = 2, 4
	buf := HorizontalLinesPixels(w, h, 1, c0, c1)
	if len(buf) != 4*w*h {
		t.Fatalf("len(buf) = %d, want %d", len(buf), 4*w*h)
	}
	rowColor := func(y int) (byte, byte, byte) {
		i := (y*w + 0) * 4
		return buf[i+0], buf[i+1], buf[i+2]
	}

	// lineW=1: rows alternate. y=0 -> gap (c0 black), y=1 -> line (c1 white).
	want := []byte{0, 0xff, 0, 0xff}
	for y := 0; y < h; y++ {
		r, g, b := rowColor(y)
		wantByte := want[y]
		if r != wantByte || g != wantByte || b != wantByte {
			t.Fatalf("row %d = (%d,%d,%d), want all %d", y, r, g, b, wantByte)
		}
	}
}

func TestHorizontalLinesPixelsLineWCoversRegion(t *testing.T) {
	c0 := color.NRGBA{R: 10, A: 0xff}
	c1 := color.NRGBA{R: 200, A: 0xff}

	const w, h = 1, 4
	buf := HorizontalLinesPixels(w, h, 2, c0, c1)

	// lineW=2: y=0,1 -> gap (R=10); y=2,3 -> line (R=200).
	wantRows := []byte{10, 10, 200, 200}
	for y := 0; y < h; y++ {
		i := (y*w + 0) * 4
		if buf[i+0] != wantRows[y] {
			t.Fatalf("row %d R=%d, want %d", y, buf[i+0], wantRows[y])
		}
	}
}

func TestHorizontalLinesPixelsFillAcrossWidth(t *testing.T) {
	c0 := color.NRGBA{R: 5, G: 6, B: 7, A: 0xff}
	c1 := color.NRGBA{R: 200, G: 201, B: 202, A: 0xff}

	const w, h = 3, 2
	buf := HorizontalLinesPixels(w, h, 1, c0, c1)

	// Row 0 (gap): all 3 pixels must be c0.
	for x := 0; x < w; x++ {
		i := (0*w + x) * 4
		if buf[i+0] != 5 || buf[i+1] != 6 || buf[i+2] != 7 || buf[i+3] != 0xff {
			t.Fatalf("row 0 pixel %d = (%d,%d,%d,%d), want c0", x, buf[i+0], buf[i+1], buf[i+2], buf[i+3])
		}
	}
	// Row 1 (line): all 3 pixels must be c1.
	for x := 0; x < w; x++ {
		i := (1*w + x) * 4
		if buf[i+0] != 200 || buf[i+1] != 201 || buf[i+2] != 202 || buf[i+3] != 0xff {
			t.Fatalf("row 1 pixel %d = (%d,%d,%d,%d), want c1", x, buf[i+0], buf[i+1], buf[i+2], buf[i+3])
		}
	}
}

func TestHorizontalLinesPixelsNilColorsSafe(t *testing.T) {
	buf := HorizontalLinesPixels(2, 2, 1, nil, nil)
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0xff {
			t.Fatalf("alpha at %d = %d, want 0xff", i, buf[i])
		}
	}
}

func TestHorizontalLinesPixelsZeroDimsReturnsEmpty(t *testing.T) {
	if buf := HorizontalLinesPixels(0, 0, 1, color.Black, color.White); len(buf) != 0 {
		t.Fatalf("len(buf) = %d, want 0", len(buf))
	}
}

func TestHorizontalLinesPixelsLineWNonPositiveDefaultsOne(t *testing.T) {
	c0 := color.NRGBA{R: 0, A: 0xff}
	c1 := color.NRGBA{R: 0xff, A: 0xff}

	buf := HorizontalLinesPixels(1, 2, 0, c0, c1)
	// lineW=1: y=0 gap black, y=1 line white.
	if buf[0] != 0 {
		t.Fatalf("row 0 R=%d, want 0", buf[0])
	}
	if buf[4] != 0xff {
		t.Fatalf("row 1 R=%d, want 0xff", buf[4])
	}
}

func TestHorizontalLinesImageNonNil(t *testing.T) {
	img := HorizontalLinesImage(2, 2, 1, color.Black, color.White)
	if img == nil {
		t.Fatal("expected non-nil image")
	}
}

func TestHorizontalLinesImageZeroDimsSafe(t *testing.T) {
	if img := HorizontalLinesImage(0, 0, 1, color.Black, color.White); img == nil {
		t.Fatal("expected non-nil image for zero dims")
	}
}

func TestDrawHorizontalLinesNilDstSafe(t *testing.T) {
	DrawHorizontalLines(nil, 0, 0, 4, 4, 1, color.Black, color.White)
}

func TestDrawHorizontalLinesZeroDimsNoop(t *testing.T) {
	dst := ebiten.NewImage(4, 4)
	DrawHorizontalLines(dst, 0, 0, 0, 0, 1, color.Black, color.White)
}

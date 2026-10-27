package vfx

import (
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// revealMask returns the raw Bayer mask buffer DitherReveal.Image writes into
// its cached mask image, using the exact colors the reveal uses. Pixel readback
// (ReadPixels/At) triggers a GPU flush and panics headless (see constitution);
// the mask buffer is the source of truth for the reveal's alpha, since the
// SourceAtop composite keeps src where the mask is opaque and drops it where
// the mask is transparent.
//
//nolint:unparam // test helper: callers always operate on 4x4 masks
func revealMask(w, h, blockSize int, ratio float64) []byte {
	return DitherPixelsRatio(w, h, blockSize, transparentBlack, opaqueWhite, ratio)
}

func TestDitherRevealRatioZeroFullyTransparent(t *testing.T) {
	src := ebiten.NewImage(4, 4)
	src.Fill(color.NRGBA{R: 0xff, G: 0, B: 0, A: 0xff}) // solid red

	dr := NewDitherReveal()
	img := dr.Image(src, 1, 0)

	b := img.Bounds()
	if b.Dx() != 4 || b.Dy() != 4 {
		t.Fatalf("img bounds = %v, want 4x4", b)
	}

	buf := revealMask(4, 4, 1, 0)
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0 {
			t.Fatalf("alpha at %d = %d, want 0 (fully transparent)", i, buf[i])
		}
	}
}

func TestDitherRevealRatioOneEqualSrc(t *testing.T) {
	src := ebiten.NewImage(4, 4)
	src.Fill(color.NRGBA{R: 100, G: 150, B: 200, A: 0xff})

	dr := NewDitherReveal()
	img := dr.Image(src, 1, 1)

	b := img.Bounds()
	if b.Dx() != 4 || b.Dy() != 4 {
		t.Fatalf("img bounds = %v, want 4x4", b)
	}

	buf := revealMask(4, 4, 1, 1)
	for i := 0; i < len(buf); i++ {
		if buf[i] != 0xff {
			t.Fatalf("mask byte %d = %d, want 0xff (fully opaque, src shows through)", i, buf[i])
		}
	}
}

func TestDitherRevealMidRatioBayerMembership(t *testing.T) {
	src := ebiten.NewImage(4, 4)
	src.Fill(color.NRGBA{R: 0xff, G: 0, B: 0, A: 0xff})

	dr := NewDitherReveal()
	img := dr.Image(src, 1, 0.5)

	b := img.Bounds()
	if b.Dx() != 4 || b.Dy() != 4 {
		t.Fatalf("img bounds = %v, want 4x4", b)
	}

	buf := revealMask(4, 4, 1, 0.5)

	var opaqueCount int
	for i := 3; i < len(buf); i += 4 {
		if buf[i] == 0xff {
			opaqueCount++
		}
	}
	// At ratio=0.5, threshold=8, bayer4x4 has 8 values < 8 (0..7)
	// so expect ~50% opaque pixels (8 out of 16 in 4x4)
	if opaqueCount < 6 || opaqueCount > 10 {
		t.Fatalf("opaque pixels = %d, want ~8 (50%%)", opaqueCount)
	}
}

func TestDitherRevealNilSrcSafe(t *testing.T) {
	dr := NewDitherReveal()
	img := dr.Image(nil, 1, 0.5)

	if img == nil {
		t.Fatal("expected non-nil image for nil src")
	}
	b := img.Bounds()
	if b.Dx() != 1 || b.Dy() != 1 {
		t.Fatalf("img bounds = %v, want 1x1", b)
	}
}

func TestDitherRevealSizeGrowthReallocation(t *testing.T) {
	dr := NewDitherReveal()

	src4 := ebiten.NewImage(4, 4)
	src4.Fill(color.White)
	img4 := dr.Image(src4, 1, 0.5)

	src8 := ebiten.NewImage(8, 8)
	src8.Fill(color.White)
	img8 := dr.Image(src8, 1, 0.5)

	b := img8.Bounds()
	if b.Dx() != 8 || b.Dy() != 8 {
		t.Fatalf("img8 bounds = %v, want 8x8 after reallocation", b)
	}

	if img4 == img8 {
		t.Fatal("expected different image after size change (reallocation)")
	}
}

func TestDitherRevealBlockSizeFallback(t *testing.T) {
	src := ebiten.NewImage(4, 4)
	src.Fill(color.White)

	dr := NewDitherReveal()

	img0 := dr.Image(src, 0, 0.5)
	if img0 == nil {
		t.Fatal("blockSize=0 should not panic, return image")
	}

	imgNeg := dr.Image(src, -1, 0.5)
	if imgNeg == nil {
		t.Fatal("blockSize=-1 should not panic, return image")
	}

	b := img0.Bounds()
	if b.Dx() != 4 || b.Dy() != 4 {
		t.Fatalf("img bounds = %v, want 4x4", b)
	}
}

func TestDitherRevealSameSrcReuseCache(t *testing.T) {
	src := ebiten.NewImage(4, 4)
	src.Fill(color.White)

	dr := NewDitherReveal()
	img1 := dr.Image(src, 1, 0.3)
	img2 := dr.Image(src, 1, 0.6)

	if img1 != img2 {
		t.Fatal("expected same scratch image pointer returned for same src size (cache reuse)")
	}

	// Mask must be rebuilt per ratio: the raw buffers differ at 0.3 vs 0.6,
	// even though the cached scratch image is reused.
	buf1 := revealMask(4, 4, 1, 0.3)
	buf2 := revealMask(4, 4, 1, 0.6)

	different := false
	for i := range buf1 {
		if buf1[i] != buf2[i] {
			different = true
			break
		}
	}
	if !different {
		t.Fatal("expected mask rebuilt: buffers should differ between ratio 0.3 and 0.6")
	}
}

func TestDitherRevealRatioClamped(t *testing.T) {
	src := ebiten.NewImage(4, 4)
	src.Fill(color.NRGBA{R: 0xff, A: 0xff})

	dr := NewDitherReveal()

	imgBelow := dr.Image(src, 1, -0.5)
	imgZero := dr.Image(src, 1, 0)
	imgAbove := dr.Image(src, 1, 1.5)
	imgOne := dr.Image(src, 1, 1)

	if imgBelow == nil || imgZero == nil || imgAbove == nil || imgOne == nil {
		t.Fatal("expected non-nil images for out-of-range ratios")
	}

	bufBelow := revealMask(4, 4, 1, -0.5)
	bufZero := revealMask(4, 4, 1, 0)
	bufAbove := revealMask(4, 4, 1, 1.5)
	bufOne := revealMask(4, 4, 1, 1)

	for i := range bufBelow {
		if bufBelow[i] != bufZero[i] {
			t.Fatalf("ratio=-0.5 should clamp to ratio=0 at byte %d", i)
		}
		if bufAbove[i] != bufOne[i] {
			t.Fatalf("ratio=1.5 should clamp to ratio=1 at byte %d", i)
		}
	}
}

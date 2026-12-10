package qte

// Red-phase tests for SPEC §4 view.go (AC-10): theme-neutral, param-driven
// draw primitives over the software vector path (vector.DrawFilledRect /
// DrawFilledCircle) — headless-constructible on ebiten.NewImage, no
// ebiten.RunGame (TESTING.md §5, ui/button/button.go:300-313).
//
// Pixel-probe deviation: SPEC §5.2's "pixel-probed where cheap" post-
// conditions cannot run headless — ebiten.Image.At() triggers a GPU
// ReadPixels flush that panics before ebiten.RunGame ("ReadPixels cannot be
// called before the game starts"). Same approved deviation as stories 043,
// 082 and 085 (see game/scenes/phases/combat/scene_turn_banner_test.go): V-*
// become no-panic headless smokes that still exercise every guard branch
// (nil dst, empty rect, ratio NaN/<=0/>=1, radius<=0, empty/skipped tick
// ratios) plus input-immutability asserts where the API is by-value.

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

//nolint:gochecknoglobals // shared immutable test colors
var (
	fillNRGBA  = color.NRGBA{R: 255, G: 0, B: 0, A: 255} // bright red
	trackNRGBA = color.NRGBA{R: 0, G: 0, B: 255, A: 255} // bright blue
	lineNRGBA  = color.NRGBA{R: 0, G: 255, B: 0, A: 255} // bright green
)

// requireNoPanic runs f and fails the test if it panics.
func requireNoPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked: %v", name, r)
		}
	}()
	f()
}

// V-1 [AC-10]: DrawBar with ratio 0.5 over a 100×20 rect is a safe fill
// (track + fill colors are by-value params — inputs cannot be mutated).
func TestDrawBar_RatioHalf(t *testing.T) {
	dst := ebiten.NewImage(100, 20)
	r := image.Rect(0, 0, 100, 20)
	fill := fillNRGBA
	track := trackNRGBA

	requireNoPanic(t, "DrawBar(0.5)", func() {
		DrawBar(dst, r, 0.5, fill, track)
	})

	if got := image.Rect(0, 0, 100, 20); got != r {
		t.Fatalf("input rect mutated: %v", r)
	}
	if fill != fillNRGBA || track != trackNRGBA {
		t.Fatal("input colors mutated by DrawBar")
	}
}

// V-2 [AC-10]: ratio NaN and negative → track-only no-panic path; ratio >1
// → clamped full-fill no-panic path.
func TestDrawBar_RatioEdges(t *testing.T) {
	dst := ebiten.NewImage(100, 20)
	r := image.Rect(0, 0, 100, 20)

	requireNoPanic(t, "DrawBar(NaN)", func() {
		DrawBar(dst, r, math.NaN(), fillNRGBA, trackNRGBA)
	})
	requireNoPanic(t, "DrawBar(-1)", func() {
		DrawBar(dst, r, -1, fillNRGBA, trackNRGBA)
	})
	requireNoPanic(t, "DrawBar(2)", func() {
		DrawBar(dst, r, 2, fillNRGBA, trackNRGBA)
	})
}

// V-3 [AC-10 edge]: nil dst, empty rect, zero-radius circle and empty tick
// ratios are safe no-ops — no panic (Behavioral Edge Case 8).
func TestDraw_GuardNoPanic(t *testing.T) {
	emptyRect := image.Rect(0, 0, 0, 0)
	zeroRect := image.Rect(10, 10, 10, 10)
	dst := ebiten.NewImage(64, 64)

	requireNoPanic(t, "DrawBar nil dst", func() { DrawBar(nil, image.Rect(0, 0, 10, 10), 0.5, fillNRGBA, trackNRGBA) })
	requireNoPanic(t, "DrawBar empty rect", func() { DrawBar(dst, emptyRect, 0.5, fillNRGBA, trackNRGBA) })
	requireNoPanic(t, "DrawBar zero-size rect", func() { DrawBar(dst, zeroRect, 0.5, fillNRGBA, trackNRGBA) })
	requireNoPanic(t, "DrawBarTicks nil dst", func() { DrawBarTicks(nil, image.Rect(0, 0, 10, 10), []float64{0.5}, lineNRGBA) })
	requireNoPanic(t, "DrawBarTicks empty ratios", func() { DrawBarTicks(dst, image.Rect(0, 0, 10, 10), nil, lineNRGBA) })
	requireNoPanic(t, "DrawBarTicks empty rect", func() { DrawBarTicks(dst, emptyRect, []float64{0.5}, lineNRGBA) })
	requireNoPanic(t, "DrawLaneStrip nil dst", func() { DrawLaneStrip(nil, image.Rect(0, 0, 10, 10), fillNRGBA) })
	requireNoPanic(t, "DrawLaneStrip empty rect", func() { DrawLaneStrip(dst, emptyRect, fillNRGBA) })
	requireNoPanic(t, "DrawHLine nil dst", func() { DrawHLine(nil, 0, 10, 5, lineNRGBA) })
	requireNoPanic(t, "DrawVLine nil dst", func() { DrawVLine(nil, 5, 0, 10, lineNRGBA) })
	requireNoPanic(t, "DrawRectFilled nil dst", func() { DrawRectFilled(nil, image.Rect(0, 0, 10, 10), fillNRGBA) })
	requireNoPanic(t, "DrawRectFilled empty rect", func() { DrawRectFilled(dst, emptyRect, fillNRGBA) })
	requireNoPanic(t, "DrawCircleFilled nil dst", func() { DrawCircleFilled(nil, 32, 32, 10, fillNRGBA) })
	requireNoPanic(t, "DrawCircleFilled radius zero", func() { DrawCircleFilled(dst, 32, 32, 0, fillNRGBA) })
	requireNoPanic(t, "DrawCircleFilled radius negative", func() { DrawCircleFilled(dst, 32, 32, -3, fillNRGBA) })
}

// V-4 [AC-10]: DrawBarTicks skips out-of-[0,1] and NaN ratios, draws the
// valid ones; whole call is a no-panic smoke on a 64×64 target.
func TestDrawBarTicks_Smoke(t *testing.T) {
	dst := ebiten.NewImage(64, 64)
	r := image.Rect(0, 0, 64, 64)

	requireNoPanic(t, "valid+invalid ratios", func() {
		DrawBarTicks(dst, r, []float64{0.25, 0.5, -0.5, 2, math.NaN(), 1}, lineNRGBA)
	})
}

// V-5 [AC-10]: remaining primitives smoke on a 64×64 target — H/V lines, lane
// strip, filled rect and circle must all complete without panicking.
func TestDrawPrimitives_Smoke(t *testing.T) {
	dst := ebiten.NewImage(64, 64)
	r := image.Rect(8, 8, 56, 56)

	requireNoPanic(t, "DrawLaneStrip", func() { DrawLaneStrip(dst, r, fillNRGBA) })
	requireNoPanic(t, "DrawHLine", func() { DrawHLine(dst, 8, 56, 32, lineNRGBA) })
	requireNoPanic(t, "DrawVLine", func() { DrawVLine(dst, 32, 8, 56, lineNRGBA) })
	requireNoPanic(t, "DrawRectFilled", func() { DrawRectFilled(dst, r, fillNRGBA) })
	requireNoPanic(t, "DrawCircleFilled", func() { DrawCircleFilled(dst, 32, 32, 16, lineNRGBA) })
}

// V-6 [AC-10 edge]: H/V line endpoint order is normalized — swapped endpoints
// draw the same 1px line (the swap branches in DrawHLine/DrawVLine).
func TestDrawLines_ReversedEndpointsSmoke(t *testing.T) {
	dst := ebiten.NewImage(64, 64)
	requireNoPanic(t, "DrawHLine swapped endpoints", func() { DrawHLine(dst, 56, 8, 32, lineNRGBA) })
	requireNoPanic(t, "DrawVLine swapped endpoints", func() { DrawVLine(dst, 32, 56, 8, lineNRGBA) })
}

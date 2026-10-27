package app

import "github.com/hajimehoshi/ebiten/v2"

// Compile-time proof that Game hooks Ebitengine's final-screen pass; without
// it the default presenter (fractional aspect-fit) would be used instead.
var _ ebiten.FinalScreenDrawer = (*Game)(nil)

// IntegerFit returns the largest integer scale that fits fb inside screen,
// plus the centering offsets (Celeste rule: never fractional, never linear).
// The scale is floored by integer division and clamped to at least 1, so a
// screen smaller than the framebuffer still yields a valid 1x blit from the
// top-left; offsets are never negative.
func IntegerFit(screenW, screenH, fbW, fbH int) (s, ox, oy int) {
	s = min(screenW/fbW, screenH/fbH)
	if s < 1 {
		s = 1
	}
	ox = (screenW - fbW*s) / 2
	oy = (screenH - fbH*s) / 2
	if ox < 0 {
		ox = 0
	}
	if oy < 0 {
		oy = 0
	}
	return s, ox, oy
}

// DrawFinalScreen presents the offscreen framebuffer on the real screen with
// an integer, pixel-perfect scale and centered letterbox bars. Ebitengine's
// own geoM (a fractional aspect-fit) is deliberately ignored: recomputing an
// integer fit is what keeps text and art crisp at every fullscreen size.
func (g *Game) DrawFinalScreen(screen ebiten.FinalScreen, offscreen *ebiten.Image, _ ebiten.GeoM) {
	sb := screen.Bounds()
	ob := offscreen.Bounds()
	s, ox, oy := IntegerFit(sb.Dx(), sb.Dy(), ob.Dx(), ob.Dy())

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(s), float64(s))
	op.GeoM.Translate(float64(sb.Min.X+ox), float64(sb.Min.Y+oy))
	screen.DrawImage(offscreen, op)
}

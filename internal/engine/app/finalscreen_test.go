package app

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestIntegerFit covers the SPEC §2 triples: the largest integer scale that
// fits the framebuffer inside the screen, centered. Post-conditions: s is an
// integer >= 1, content is centered, and the content aspect is preserved
// (letterbox bars, never stretch).
func TestIntegerFit(t *testing.T) {
	tests := []struct {
		name                  string
		screenW, screenH      int
		fbW, fbH              int
		wantS, wantOx, wantOy int
	}{
		{
			name: "1080p 16:9 perfect fill",
			// 1920x1080 / 320x180 -> 6x, no bars.
			screenW: 1920, screenH: 1080, fbW: 320, fbH: 180,
			wantS: 6, wantOx: 0, wantOy: 0,
		},
		{
			name: "1366x768 floors to 4x with centered bars",
			// 1366/320 = 4.26 -> 4; ox = (1366-1280)/2 = 43,
			// oy = (768-720)/2 = 24.
			screenW: 1366, screenH: 768, fbW: 320, fbH: 180,
			wantS: 4, wantOx: 43, wantOy: 24,
		},
		{
			name: "16:10 letterbox",
			// 1920x1200 -> 6x vertically centered with bars top/bottom.
			screenW: 1920, screenH: 1200, fbW: 320, fbH: 180,
			wantS: 6, wantOx: 0, wantOy: 60,
		},
		{
			name: "Steam Deck 1280x800",
			// 1280/320 = 4 exactly; 800 -> oy = (800-720)/2 = 40.
			screenW: 1280, screenH: 800, fbW: 320, fbH: 180,
			wantS: 4, wantOx: 0, wantOy: 40,
		},
		{
			name: "screen smaller than framebuffer clamps to 1x",
			// Never 0 or negative: scale 1. X overflows (320 > 300) so the raw
			// negative offset clamps to 0; Y still centers (SPEC post-condition:
			// "content centered" — the triple's oy==0 there is a typo).
			screenW: 300, screenH: 200, fbW: 320, fbH: 180,
			wantS: 1, wantOx: 0, wantOy: 10,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ox, oy := IntegerFit(tt.screenW, tt.screenH, tt.fbW, tt.fbH)
			if s != tt.wantS || ox != tt.wantOx || oy != tt.wantOy {
				t.Fatalf("IntegerFit(%d,%d,%d,%d) = (%d,%d,%d), want (%d,%d,%d)",
					tt.screenW, tt.screenH, tt.fbW, tt.fbH, s, ox, oy,
					tt.wantS, tt.wantOx, tt.wantOy)
			}
			if s < 1 {
				t.Errorf("scale = %d, want >= 1", s)
			}
			// Content centered: leftover space splits into equal-or-1 bars
			// (skipped on axes where the framebuffer overflows the screen —
			// the 1x clamp anchors those to the top-left instead).
			left := ox
			right := tt.screenW - ox - tt.fbW*s
			if right >= 0 && absInt(left-right) > 1 {
				t.Errorf("bars left=%d right=%d, want centered (diff <= 1)", left, right)
			}
			top := oy
			bottom := tt.screenH - oy - tt.fbH*s
			if bottom >= 0 && absInt(top-bottom) > 1 {
				t.Errorf("bars top=%d bottom=%d, want centered (diff <= 1)", top, bottom)
			}
		})
	}
}

// TestGameImplementsFinalScreenDrawer pins the AC-2 wiring: Ebitengine only
// calls DrawFinalScreen when the Game implements ebiten.FinalScreenDrawer.
// (The FinalScreen interface has an unexported method, so the draw itself
// cannot be faked here; the geometry lives in IntegerFit above.)
func TestGameImplementsFinalScreenDrawer(t *testing.T) {
	var g *Game
	if _, ok := any(g).(ebiten.FinalScreenDrawer); !ok {
		t.Fatal("*Game does not implement ebiten.FinalScreenDrawer")
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

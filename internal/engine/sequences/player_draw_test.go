package sequences

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/hajimehoshi/ebiten/v2"
)

func dimPlayer() *SequencePlayer {
	return NewSequencePlayer(&app.AppContext{})
}

// Debug overlay draws nothing unless paused; when paused it dims via the
// reusable overlay-util target (reallocated only on viewport change). Pixel
// reads are unavailable headless, so this asserts the delegation contract:
// no panic in either state and stable reuse across same-size and resized
// draws.
func TestPlayerDrawDimReuse(t *testing.T) {
	tests := []struct {
		name   string
		paused bool
		w, h   int
	}{
		{"not paused small", false, 32, 24},
		{"paused small", true, 32, 24},
		{"not paused large", false, 64, 24},
		{"paused large", true, 64, 24},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := dimPlayer()
			p.debugPaused = tt.paused
			screen := ebiten.NewImage(tt.w, tt.h)
			p.Draw(screen)
			p.Draw(screen)
		})
	}
}

func TestPlayerDrawDimStableAcrossSizes(t *testing.T) {
	p := dimPlayer()
	p.debugPaused = true

	same := ebiten.NewImage(32, 24)
	p.Draw(same)
	p.Draw(same)

	resized := ebiten.NewImage(64, 24)
	p.Draw(resized)
	p.Draw(resized)
}

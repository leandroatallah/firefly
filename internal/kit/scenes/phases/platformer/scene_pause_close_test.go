package platformerphasescene

import (
	"image"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/ui/overlayutil"
)

// TestPauseCloseRect_TopRight pins the shared dismiss geometry: a 12px square
// inset 2px from the screen's top-right corner.
func TestPauseCloseRect_TopRight(t *testing.T) {
	if got := overlayutil.CloseRect(160); got != image.Rect(146, 2, 158, 14) {
		t.Errorf("CloseRect(160) = %v, want (146,2)-(158,14)", got)
	}
}

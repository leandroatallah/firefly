package platformerphasescene

import (
	"image"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/overlayutil"
)

// kitClosePointer is a manually driven pointer with release support.
type kitClosePointer struct {
	x, y                 int
	pressed, justPressed bool
	justReleased         bool
}

func (f *kitClosePointer) Position() (int, int) { return f.x, f.y }

func (f *kitClosePointer) IsButtonPressed(pointer.Button) bool { return f.pressed }
func (f *kitClosePointer) IsButtonJustPressed(pointer.Button) bool {
	return f.justPressed
}
func (f *kitClosePointer) IsButtonJustReleased(pointer.Button) bool {
	return f.justReleased
}

// TestPauseCloseButton_ClickFiresResume: clicking the hub pause X fires the
// resume callback.
func TestPauseCloseButton_ClickFiresResume(t *testing.T) {
	fired := false
	lb := newPauseCloseButton(nil, overlayutil.CloseRect(160), func() { fired = true })

	r := lb.Bounds()
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	pointer.SetSource(&kitClosePointer{x: cx, y: cy, pressed: true, justPressed: true})
	lb.Update()
	pointer.RestoreSource()
	pointer.SetSource(&kitClosePointer{x: cx, y: cy, justReleased: true})
	lb.Update()
	pointer.RestoreSource()

	if !fired {
		t.Error("resume callback not fired after X click, want fire")
	}
}

// TestPauseCloseRect_TopRight pins the shared dismiss geometry: a 12px square
// inset 2px from the screen's top-right corner.
func TestPauseCloseRect_TopRight(t *testing.T) {
	if got := overlayutil.CloseRect(160); got != image.Rect(146, 2, 158, 14) {
		t.Errorf("CloseRect(160) = %v, want (146,2)-(158,14)", got)
	}
}

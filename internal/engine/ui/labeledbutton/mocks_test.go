package labeledbutton

import (
	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// fakeSource is a package-local, in-memory pointer.Source used by every
// T-* test, mirroring internal/engine/ui/button/mocks_test.go (story 077).
// LabeledButton promotes *button.Button.Update/Source, so driving the
// underlying Button state machine is done by mutating the maps between
// Update() calls (SPEC §7.1).
//
// Methods are pointer-receivers so helper mutators (press, hold, release,
// setPos) keep the maps shared with the *button.Button the LabeledButton
// embeds.
//
// No new contract is introduced (SPEC §9): LabeledButton wraps a concrete
// *button.Button, so fakeSource lives here as a package-local test double
// (button's own fakeSource is unexported and not reused).
type fakeSource struct {
	x, y         int
	pressed      map[pointer.Button]bool
	justPressed  map[pointer.Button]bool
	justReleased map[pointer.Button]bool
}

func newFakeSource(x, y int) *fakeSource { //nolint:unparam // test-only helper; x is always 5 (start outside bounds)
	return &fakeSource{
		x:            x,
		y:            y,
		pressed:      make(map[pointer.Button]bool),
		justPressed:  make(map[pointer.Button]bool),
		justReleased: make(map[pointer.Button]bool),
	}
}

func (f *fakeSource) Position() (int, int) { return f.x, f.y }

func (f *fakeSource) IsButtonPressed(b pointer.Button) bool {
	return f.pressed[b]
}

func (f *fakeSource) IsButtonJustPressed(b pointer.Button) bool {
	return f.justPressed[b]
}

func (f *fakeSource) IsButtonJustReleased(b pointer.Button) bool {
	return f.justReleased[b]
}

// setPos moves the pointer for the next promoted Update.
func (f *fakeSource) setPos(x, y int) { f.x, f.y = x, y }

// press arms a primary press for the next Update: justPressed + pressed,
// justReleased cleared. Models the single frame where inpututil reports
// the press edge.
func (f *fakeSource) press(b pointer.Button) { //nolint:unparam // test-only helper; ButtonPrimary exclusively
	f.justPressed[b] = true
	f.justReleased[b] = false
	f.pressed[b] = true
}

// hold continues an in-progress press: pressed only, edges cleared.
// Reserved by SPEC §7.1 even when no current scenario exercises it.
func (f *fakeSource) hold(b pointer.Button) { //nolint:unparam,unused // test-only helper
	f.justPressed[b] = false
	f.justReleased[b] = false
	f.pressed[b] = true
}

// release arms a primary release for the next Update: justReleased set,
// pressed + justPressed cleared.
func (f *fakeSource) release(b pointer.Button) { //nolint:unparam // test-only helper
	f.justReleased[b] = true
	f.justPressed[b] = false
	f.pressed[b] = false
}

package qte

// Package-local fakes for the qte Red-phase tests (SPEC §5). Mirrors the
// pointer.Source faking precedent in internal/engine/ui/button/mocks_test.go
// (story 077): no shared mock in internal/engine/mocks/, no contracts
// additions — qte.Source/qte.Positioner are in-package interfaces faked
// here.
//
// fakeSource backs qte.Source tests (S-*, keyboard seam isolation). It is a
// pointer-receiver fake so helper mutators (press/hold/release) keep the
// maps shared with any Source slot stored in qte.SetSource/pointer.SetSource.
//
// fakePointer implements input/pointer.Source for PointerSource tests (P-*).
// Same shape as button.newFakeSource, including the single-frame press edge
// model (justPressed + pressed set together; hold clears edges; release
// clears both).

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// Compile-time conformance: every shipped adapter and fake satisfies the
// qte contracts. These are Red-phase compile assertions — the exported
// adapter types do not exist until the Feature Implementer lands them.
var (
	_ Source         = (*fakeSource)(nil)
	_ Source         = KeyboardSource{}
	_ Source         = PointerSource{}
	_ Positioner     = PointerSource{}
	_ pointer.Source = (*fakePointer)(nil)
)

// fakeSource is a map-backed qte.Source. Pressed/JustPressed read the sets
// armed by the mutators, so tests drive input transitions explicitly without
// frame counters.
type fakeSource struct {
	pressed     map[Slot]bool
	justPressed map[Slot]bool
}

func newFakeSource() *fakeSource {
	return &fakeSource{
		pressed:     make(map[Slot]bool),
		justPressed: make(map[Slot]bool),
	}
}

func (f *fakeSource) Pressed(s Slot) bool     { return f.pressed[s] }
func (f *fakeSource) JustPressed(s Slot) bool { return f.justPressed[s] }

// press arms a single-frame press edge: justPressed + pressed.
func (f *fakeSource) press(s Slot) {
	f.justPressed[s] = true
	f.pressed[s] = true
}

// release clears a slot's press edge and held state, ending its JustPressed
// frame so a later press arms a fresh edge.
func (f *fakeSource) release(s Slot) {
	f.justPressed[s] = false
	f.pressed[s] = false
}

// fakePointer is a map-backed input/pointer.Source driven by the same
// press/hold/release idiom as button.mocks_test.go's fakeSource.
type fakePointer struct {
	x, y         int
	pressed      map[pointer.Button]bool
	justPressed  map[pointer.Button]bool
	justReleased map[pointer.Button]bool
}

func newFakePointer(x, y int) *fakePointer {
	return &fakePointer{
		x:            x,
		y:            y,
		pressed:      make(map[pointer.Button]bool),
		justPressed:  make(map[pointer.Button]bool),
		justReleased: make(map[pointer.Button]bool),
	}
}

func (f *fakePointer) Position() (int, int) { return f.x, f.y }

func (f *fakePointer) IsButtonPressed(b pointer.Button) bool {
	return f.pressed[b]
}

func (f *fakePointer) IsButtonJustPressed(b pointer.Button) bool {
	return f.justPressed[b]
}

func (f *fakePointer) IsButtonJustReleased(b pointer.Button) bool {
	return f.justReleased[b]
}

// press arms a single-frame press: justPressed + pressed, justReleased
// cleared. Models the one frame where inpututil reports the press edge.
func (f *fakePointer) press(b pointer.Button) {
	f.justPressed[b] = true
	f.justReleased[b] = false
	f.pressed[b] = true
}

// resetSource drains any leftover qte.SetSource stack and reinstalls a clean
// package default, then schedules a cleanup so the package globals never leak
// between tests. Mirrors pointer_test.go's resetSource discipline (NOTES §3).
func resetSource(t *testing.T) {
	t.Helper()
	drain := func() {
		for i := 0; i < 8; i++ {
			RestoreSource()
		}
	}
	drain()
	t.Cleanup(drain)
}

// resetPointerSource drains the input/pointer.SetSource stack (P-3 delegates
// to pointer.Current(), which is package-global state). Same discipline as
// button_test.go T-12.
func resetPointerSource(t *testing.T) {
	t.Helper()
	drain := func() {
		for i := 0; i < 8; i++ {
			pointer.RestoreSource()
		}
	}
	drain()
	t.Cleanup(drain)
}

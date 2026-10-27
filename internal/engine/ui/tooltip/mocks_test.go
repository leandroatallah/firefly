package tooltip

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// fakeSource is a package-local, in-memory pointer.Source used by every
// T-* test. Tooltip hover sampling is driven by mutating the position
// between Update() calls (SPEC §Update). Methods are pointer-receivers so
// setPos keeps the state shared with any pointer.Source slot the widget or
// pointer.SetSource stores.
//
// Mirrors internal/engine/ui/button/mocks_test.go (story 077); press/hold/
// release helpers are omitted because the Tooltip only samples Position()
// (hover), never button edges — including them would trip the unused
// linter (AC-12 requires golangci-lint exit 0).
type fakeSource struct {
	x, y         int
	pressed      map[pointer.Button]bool
	justPressed  map[pointer.Button]bool
	justReleased map[pointer.Button]bool
}

func newFakeSource(x, y int) *fakeSource {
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

// setPos moves the pointer for the next Update.
func (f *fakeSource) setPos(x, y int) { f.x, f.y = x, y }

// fakeContent implements the package-local Content interface (SPEC
// §Contracts) and records every lifecycle call so tests can assert the
// per-tick SetBounds/Update forwarding (AC-9) and Draw forwarding (AC-10).
type fakeContent struct {
	bounds         image.Rectangle
	setBoundsCalls int
	updateCalls    int
	drawCalls      int
}

func (f *fakeContent) SetBounds(r image.Rectangle) {
	f.bounds = r
	f.setBoundsCalls++
}

func (f *fakeContent) Update() { f.updateCalls++ }

func (f *fakeContent) Draw(_ *ebiten.Image) { f.drawCalls++ }

// fakeTarget implements the package-local Target interface (SPEC
// §Contracts). contentFunc runs on every TooltipContent() call so tests
// can return fresh or nil content per fetch; contentCalls counts fetches
// to prove lazy, owner-transition-only fetching (AC-7). Always used via
// *fakeTarget so RemoveTarget identity (==) is comparable.
type fakeTarget struct {
	bounds       image.Rectangle
	contentFunc  func() Content
	contentCalls int
}

func (f *fakeTarget) Bounds() image.Rectangle { return f.bounds }

func (f *fakeTarget) TooltipContent() Content {
	f.contentCalls++
	if f.contentFunc == nil {
		return nil
	}
	return f.contentFunc()
}

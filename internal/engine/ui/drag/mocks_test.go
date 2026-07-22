package drag

import (
	"image"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// fakeSource is a package-local, in-memory pointer.Source used by every
// T-D* test. Button state is driven by mutating the maps between Update()
// calls (SPEC §6). Methods are pointer-receivers so helper mutators (press,
// hold, release, setPos) keep the maps shared with any pointer.Source slot
// the controller or pointer.SetSource stores.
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

// press arms a primary press for the next Update: justPressed + pressed,
// justReleased cleared. Models the single frame where inpututil reports the
// press edge.
func (f *fakeSource) press(b pointer.Button) { //nolint:unparam // test-only helper; drag uses ButtonPrimary exclusively
	f.justPressed[b] = true
	f.justReleased[b] = false
	f.pressed[b] = true
}

// hold continues an in-progress drag: pressed only, edges cleared. Call after
// a press Update to model subsequent held frames.
func (f *fakeSource) hold(b pointer.Button) { //nolint:unparam // test-only helper; drag uses ButtonPrimary exclusively
	f.justPressed[b] = false
	f.justReleased[b] = false
	f.pressed[b] = true
}

// release arms a primary release for the next Update: justReleased set,
// pressed + justPressed cleared.
func (f *fakeSource) release(b pointer.Button) { //nolint:unparam // test-only helper; drag uses ButtonPrimary exclusively
	f.justReleased[b] = true
	f.justPressed[b] = false
	f.pressed[b] = false
}

// fakeDraggable is a package-local recorder Draggable. Counters track every
// callback so tests assert callback semantics, not implementation detail.
type fakeDraggable struct {
	bounds       image.Rectangle
	starts       int
	drags        int
	drops        int
	lastAccepted bool
	lastX        int
	lastY        int
}

func newFakeDraggable(r image.Rectangle) *fakeDraggable {
	return &fakeDraggable{bounds: r}
}

func (d *fakeDraggable) Bounds() image.Rectangle { return d.bounds }

func (d *fakeDraggable) OnDragStart() { d.starts++ }

func (d *fakeDraggable) OnDrag(x, y int) {
	d.drags++
	d.lastX, d.lastY = x, y
}

func (d *fakeDraggable) OnDrop(x, y int, accepted bool) {
	d.drops++
	d.lastAccepted = accepted
	d.lastX, d.lastY = x, y
}

// fakeDropZone is a package-local recorder DropZone. `accepts` is the fixed
// return of Accepts. `overs` counts OnDropZone calls (per-tick "over" event).
type fakeDropZone struct {
	bounds  image.Rectangle
	accepts bool
	enters  int
	overs   int
	exits   int
	lastX   int
	lastY   int
}

func newFakeDropZone(r image.Rectangle, accepts bool) *fakeDropZone {
	return &fakeDropZone{bounds: r, accepts: accepts}
}

func (z *fakeDropZone) Bounds() image.Rectangle { return z.bounds }

func (z *fakeDropZone) Accepts(_ Draggable) bool { return z.accepts }

func (z *fakeDropZone) OnDropZoneEnter(_ Draggable) { z.enters++ }

func (z *fakeDropZone) OnDropZone(_ Draggable, x, y int) {
	z.overs++
	z.lastX, z.lastY = x, y
}

func (z *fakeDropZone) OnDropZoneExit(_ Draggable) { z.exits++ }

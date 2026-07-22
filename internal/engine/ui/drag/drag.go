// Package drag provides a reusable drag-and-drop controller for card-game
// style UI mechanics.
//
// A DragController wires pointer input (package input/pointer) to Draggable
// objects and DropZone hit-zones, performing front-to-back rect hit-testing
// (highest slice index = topmost) and firing per-tick callbacks for drag-move,
// hover transitions and drop resolution.
//
// The package is single-threaded (game-loop) and uses screen-pixel int
// coordinates; no fp16, no mutex, no kit/game imports.
package drag

import (
	"image"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// Draggable is the contract implemented by UI elements a DragController can
// pick up and drag.
//
// Bounds reports the on-screen rectangle used for hit-testing (rect
// half-open: a point at x==Max.X is outside).
// OnDragStart is called exactly once at the tick the drag begins.
// OnDrag is called every tick the primary button is held while a drag is
// active (including the press tick, see DragController.Update).
// OnDrop is called exactly once at the release tick with accepted==true
// when released over an accepting hovered DropZone, false otherwise.
type Draggable interface {
	Bounds() image.Rectangle
	OnDragStart()
	OnDrag(x, y int)
	OnDrop(x, y int, accepted bool)
}

// DropZone is the contract implemented by UI regions that can receive a
// dropped Draggable.
//
// Bounds reports the on-screen rect used for hit-testing.
// Accepts is queried before any hover callback; a zone returning false is
// skipped entirely (never receives OnDropZoneEnter, even when the pointer is
// inside its Bounds).
// OnDropZoneEnter / OnDropZoneExit bracket the hover; they fire only on zone
// identity transitions, deduped per tick.
// OnDropZone is the per-tick "over" callback (called each tick the zone stays
// hovered while the drag is active).
type DropZone interface {
	Bounds() image.Rectangle
	Accepts(Draggable) bool
	OnDropZoneEnter(Draggable)
	OnDropZone(_ Draggable, x, y int)
	OnDropZoneExit(Draggable)
}

// Option configures a DragController at construction time.
type Option func(*DragController)

// WithSource installs an explicit pointer.Source on the controller.
// Panics if s == nil.
func WithSource(s pointer.Source) Option {
	if s == nil {
		panic("drag: WithSource(nil)")
	}
	return func(c *DragController) {
		c.source = s
	}
}

// DragController drives a set of Draggables into a set of DropZones using a
// pointer.Source. A zero-value DragController is usable: source resolves to
// pointer.Current() at call time.
//
// Registration order is front-to-back with the highest slice index treated as
// visually topmost: pick / hover loops iterate from len-1 down to 0 and take
// the first hit (topmost wins).
//
// Single-threaded: no mutex.
type DragController struct {
	source     pointer.Source // nil → pointer.Current() at call time
	draggables []Draggable    // front-to-back; highest index = topmost
	dropZones  []DropZone     // front-to-back; highest index = topmost
	active     Draggable      // nil when idle
	hovered    DropZone       // nil when not over an accepting zone
}

// New builds a DragController applying the given options in order.
// A zero-value DragController is also usable; New is provided for the Option
// pattern.
func New(opts ...Option) *DragController {
	c := &DragController{}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Source returns the installed pointer.Source (may be nil for a zero-value
// controller; Update resolves to pointer.Current() at call time).
func (c *DragController) Source() pointer.Source { return c.source }

// Active returns the in-flight Draggable, or nil when idle.
func (c *DragController) Active() Draggable { return c.active }

// Hovered returns the DropZone currently accepting the active drag (or nil).
func (c *DragController) Hovered() DropZone { return c.hovered }

// Draggables returns the registered draggables in registration order
// (highest index = topmost).
func (c *DragController) Draggables() []Draggable { return c.draggables }

// DropZones returns the registered drop zones in registration order
// (highest index = topmost).
func (c *DragController) DropZones() []DropZone { return c.dropZones }

// RegisterDraggable appends d to the front-to-back slice; later registrants
// are topmost. Panics on nil.
func (c *DragController) RegisterDraggable(d Draggable) {
	if d == nil {
		panic("drag: RegisterDraggable(nil)")
	}
	c.draggables = append(c.draggables, d)
}

// RegisterDropZone appends z to the front-to-back slice; later registrants
// are topmost. Panics on nil.
func (c *DragController) RegisterDropZone(z DropZone) {
	if z == nil {
		panic("drag: RegisterDropZone(nil)")
	}
	c.dropZones = append(c.dropZones, z)
}

// UnregisterDraggable removes d by identity; no-op if absent. If d is the
// active draggable, active + hovered are cleared and no callbacks fire
// (caller owns cleanup).
func (c *DragController) UnregisterDraggable(d Draggable) {
	for i, dd := range c.draggables {
		if dd == d {
			c.draggables = append(c.draggables[:i], c.draggables[i+1:]...)
			if c.active == d {
				c.active, c.hovered = nil, nil
			}
			return
		}
	}
}

// UnregisterDropZone removes z by identity; no-op if absent. If z is the
// hovered zone, hovered is cleared and OnDropZoneExit is NOT auto-fired
// (caller removed it).
func (c *DragController) UnregisterDropZone(z DropZone) {
	for i, zz := range c.dropZones {
		if zz == z {
			c.dropZones = append(c.dropZones[:i], c.dropZones[i+1:]...)
			if c.hovered == z {
				c.hovered = nil
			}
			return
		}
	}
}

// Update advances the drag state machine one tick. Call once per game frame.
//
// Release path (AC-7) takes precedence over press (AC-5). The press path
// falls through to the move body so OnDragStart + OnDrag + hover resolution
// all fire in the same Update() call. Move path (AC-6) recomputes the hovered
// zone each tick, deduping transitions by zone identity, and fires
// OnDropZone once per tick a zone stays hovered.
func (c *DragController) Update() {
	source := c.source
	if source == nil {
		source = pointer.Current()
	}
	x, y := source.Position()

	switch {
	case source.IsButtonJustReleased(pointer.ButtonPrimary) && c.active != nil:
		// RELEASE PATH (AC-7) — release precedence over press in same tick.
		if c.hovered != nil && c.hovered.Accepts(c.active) {
			c.hovered.OnDropZone(c.active, x, y)
			c.hovered.OnDropZoneExit(c.active)
			c.active.OnDrop(x, y, true)
		} else {
			c.active.OnDrop(x, y, false)
		}
		c.active, c.hovered = nil, nil
		return

	case source.IsButtonJustPressed(pointer.ButtonPrimary) && c.active == nil:
		// PRESS PATH (AC-5) — topmost hit wins. Intentionally falls through
		// to the move body below so OnDrag + hover resolve in the same tick.
		for i := len(c.draggables) - 1; i >= 0; i-- {
			d := c.draggables[i]
			if pointInRect(x, y, d.Bounds()) {
				c.active = d
				d.OnDragStart()
				break
			}
		}
	}

	// MOVE PATH (AC-6) — runs whenever a drag is active and primary is held,
	// including the press tick via the §3 fallthrough. Skipped on release
	// (release returns early) and when idle.
	if c.active == nil || !source.IsButtonPressed(pointer.ButtonPrimary) {
		return
	}
	c.active.OnDrag(x, y)
	next := c.topmostAcceptingZone(x, y)
	if next != c.hovered {
		if c.hovered != nil {
			c.hovered.OnDropZoneExit(c.active)
		}
		if next != nil {
			next.OnDropZoneEnter(c.active)
		}
		c.hovered = next
	}
	if c.hovered != nil {
		c.hovered.OnDropZone(c.active, x, y)
	}
}

// topmostAcceptingZone returns the highest-index zone whose Bounds contains
// (x,y) and whose Accepts(active) is true, else nil.
func (c *DragController) topmostAcceptingZone(x, y int) DropZone {
	for i := len(c.dropZones) - 1; i >= 0; i-- {
		z := c.dropZones[i]
		if pointInRect(x, y, z.Bounds()) && z.Accepts(c.active) {
			return z
		}
	}
	return nil
}

// pointInRect reports whether (x,y) lies inside the half-open rect r
// (Max edges excluded), matching image.Rectangle.Contains semantics.
func pointInRect(x, y int, r image.Rectangle) bool {
	return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}

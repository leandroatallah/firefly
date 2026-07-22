package drag

import (
	"image"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// These tests are the Red Phase for the new internal/engine/ui/drag package
// (story 076). They target the behavior described in SPEC.md sections 1-6.
//
// Note on fallthrough: SPEC §3 algorithm, NOTES §3 and the T-D16 decision
// commit to the press tick falling through to the move body, so OnDragStart
// and OnDrag (plus the hover transition + OnDropZone) fire in the same
// Update() call that starts a drag. Some SPEC T-D3/T-D13 "post" tables predate
// that decision; where they conflict, these tests assert the algorithm-correct
// values so a faithful implementation of the pseudocode goes green.
//
// All tests run against a package-local fakeSource (no ebiten.RunGame, no
// time.Sleep); button edges are driven by map mutation between Update() calls.

// rect is a tiny helper for readable bounds construction.
func rect(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(x0, y0, x1, y1) }

// T-D1: topmost-wins pick [AC-5]
//
// Two draggables with identical overlapping bounds; d1 is registered second
// (higher index = topmost). A press inside the shared rect must start d1
// only.
func TestDrag_TopmostWinsPick(t *testing.T) {
	src := newFakeSource(5, 5)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 10, 10))
	d1 := newFakeDraggable(rect(0, 0, 10, 10))
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDraggable(d1)

	ctrl.Update()

	if d1.starts != 1 {
		t.Fatalf("d1.starts = %d, want 1 (topmost should win)", d1.starts)
	}
	if d0.starts != 0 {
		t.Fatalf("d0.starts = %d, want 0 (obscured draggable must not start)", d0.starts)
	}
	if ctrl.Active() == nil {
		t.Fatal("Active() = nil, want d1")
	}
	if ctrl.Active() != Draggable(d1) {
		t.Fatalf("Active() = %v, want d1", ctrl.Active())
	}
}

// T-D2: miss = no drag [AC-5, edge]
//
// A press outside every draggable bounds must start nothing and fire no
// callbacks.
func TestDrag_MissNoDrag(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 10, 10))
	ctrl.RegisterDraggable(d0)

	ctrl.Update()

	if d0.starts != 0 {
		t.Fatalf("d0.starts = %d, want 0 (press outside bounds must not start)", d0.starts)
	}
	if ctrl.Active() != nil {
		t.Fatalf("Active() = %v, want nil (no drag should start)", ctrl.Active())
	}
}

// T-D3: drag-move + enter/exit/over transitions [AC-6]
//
// Four ticks drive a drag into, out of, and back into a single accepting zone.
// Asserts transition dedup by identity and per-tick OnDropZone over events.
// With the §3 fallthrough, the press tick also fires OnDrag + OnDropZone, so
// cumulative counts are drags==4, overs==3 (algorithm-correct; SPEC's stated
// drags==3/overs==2 predate the fallthrough decision).
func TestDrag_DragMoveTransitions(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(40, 40, 60, 60), true)
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// t1: (50,50) press inside z0 → start + enter + OnDrag + OnDropZone.
	ctrl.Update()
	if d0.starts != 1 {
		t.Fatalf("t1: d0.starts = %d, want 1", d0.starts)
	}
	if z0.enters != 1 {
		t.Fatalf("t1: z0.enters = %d, want 1", z0.enters)
	}

	// t2: (45,45) held, inside z0 → OnDrag + OnDropZone, no transition.
	src.setPos(45, 45)
	src.hold(pointer.ButtonPrimary)
	ctrl.Update()

	// t3: (30,30) held, outside z0 → OnDrag + exit, no OnDropZone.
	src.setPos(30, 30)
	src.hold(pointer.ButtonPrimary)
	ctrl.Update()

	// t4: (50,50) held, inside z0 again → OnDrag + enter + OnDropZone.
	src.setPos(50, 50)
	src.hold(pointer.ButtonPrimary)
	ctrl.Update()

	if z0.enters != 2 {
		t.Fatalf("z0.enters = %d, want 2 (t1,t4)", z0.enters)
	}
	if z0.exits != 1 {
		t.Fatalf("z0.exits = %d, want 1 (t3)", z0.exits)
	}
	if z0.overs != 3 {
		t.Fatalf("z0.overs = %d, want 3 (t1,t2,t4 — press tick falls through)", z0.overs)
	}
	if d0.drags != 4 {
		t.Fatalf("d0.drags = %d, want 4 (every pressed tick including the press tick)", d0.drags)
	}
	if ctrl.Active() != Draggable(d0) {
		t.Fatalf("Active() = %v, want d0 (still dragging)", ctrl.Active())
	}
	if ctrl.Hovered() != DropZone(z0) {
		t.Fatalf("Hovered() = %v, want z0", ctrl.Hovered())
	}
}

// T-D4: drop-accepted [AC-7]
//
// After establishing an active drag over an accepting zone, the release tick
// must call OnDropZone followed by OnDropZoneExit on the zone and OnDrop with
// accepted==true on the draggable, then clear active + hovered. Asserted as
// release-tick deltas so the setup tick's callbacks do not pollute counts.
func TestDrag_DropAccepted(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(40, 40, 60, 60), true)
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// Setup: start drag and establish hover.
	ctrl.Update()

	// Capture pre-release counts to assert release-tick deltas in isolation.
	preOvers := z0.overs
	preExits := z0.exits
	preDrops := d0.drops

	// Release inside the accepting zone.
	src.setPos(50, 50)
	src.release(pointer.ButtonPrimary)
	ctrl.Update()

	if delta := z0.overs - preOvers; delta != 1 {
		t.Fatalf("release fired OnDropZone %d times, want 1", delta)
	}
	if delta := z0.exits - preExits; delta != 1 {
		t.Fatalf("release fired OnDropZoneExit %d times, want 1", delta)
	}
	if delta := d0.drops - preDrops; delta != 1 {
		t.Fatalf("release fired OnDrop %d times, want 1", delta)
	}
	if !d0.lastAccepted {
		t.Fatal("d0.lastAccepted = false, want true")
	}
	if d0.lastX != 50 || d0.lastY != 50 {
		t.Fatalf("d0 drop pos = (%d,%d), want (50,50)", d0.lastX, d0.lastY)
	}
	if ctrl.Active() != nil {
		t.Fatalf("Active() = %v, want nil after drop", ctrl.Active())
	}
	if ctrl.Hovered() != nil {
		t.Fatalf("Hovered() = %v, want nil after drop", ctrl.Hovered())
	}
}

// T-D5: drop-rejected (non-accepting zone) [AC-7, edge]
//
// A zone with Accepts==false is never entered even when the pointer is inside
// its bounds. Releasing over it must report OnDrop(accepted==false) and fire
// zero zone enter/over/exit callbacks.
func TestDrag_DropRejectedNonAcceptingZone(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(0, 0, 100, 100), false)
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// Setup: start drag inside the non-accepting zone. Hover stays nil because
	// topmostAcceptingZone skips z0 on Accepts==false.
	ctrl.Update()
	if ctrl.Hovered() != nil {
		t.Fatalf("setup: Hovered = %v, want nil (Accepts==false zone must be skipped)", ctrl.Hovered())
	}

	// Release inside z0's bounds but with no accepting zone hovered.
	preDrops := d0.drops
	src.setPos(50, 50)
	src.release(pointer.ButtonPrimary)
	ctrl.Update()

	if delta := d0.drops - preDrops; delta != 1 {
		t.Fatalf("release fired OnDrop %d times, want 1", delta)
	}
	if d0.lastAccepted {
		t.Fatal("d0.lastAccepted = true, want false (no accepting zone hovered)")
	}
	if z0.enters != 0 {
		t.Fatalf("z0.enters = %d, want 0 (Accepts==false must never enter)", z0.enters)
	}
	if z0.overs != 0 {
		t.Fatalf("z0.overs = %d, want 0", z0.overs)
	}
	if z0.exits != 0 {
		t.Fatalf("z0.exits = %d, want 0", z0.exits)
	}
}

// T-D6: drop outside any zone [AC-7]
//
// Releasing with the pointer outside every zone reports OnDrop(accepted==false)
// and clears the active drag.
func TestDrag_DropOutsideAnyZone(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(0, 0, 10, 10), true) // far from pointer
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// Setup: start drag with pointer outside z0.
	ctrl.Update()
	if ctrl.Hovered() != nil {
		t.Fatalf("setup: Hovered = %v, want nil (pointer outside every zone)", ctrl.Hovered())
	}

	preDrops := d0.drops
	src.setPos(50, 50)
	src.release(pointer.ButtonPrimary)
	ctrl.Update()

	if delta := d0.drops - preDrops; delta != 1 {
		t.Fatalf("release fired OnDrop %d times, want 1", delta)
	}
	if d0.lastAccepted {
		t.Fatal("d0.lastAccepted = true, want false (no zone hovered)")
	}
	if ctrl.Active() != nil {
		t.Fatalf("Active() = %v, want nil after drop", ctrl.Active())
	}
}

// T-D7: unregister-active mid-drag [AC-8, edge]
//
// Unregistering the active draggable clears active + hovered and fires no
// further callbacks for that drag. The follow-up release must not call OnDrop
// on the unregistered draggable nor auto-fire OnDropZoneExit on the zone.
func TestDrag_UnregisterActiveMidDrag(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(40, 40, 60, 60), true)
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// Setup: active drag over z0.
	ctrl.Update()
	if ctrl.Active() != Draggable(d0) {
		t.Fatalf("setup: Active = %v, want d0", ctrl.Active())
	}
	if ctrl.Hovered() != DropZone(z0) {
		t.Fatalf("setup: Hovered = %v, want z0", ctrl.Hovered())
	}

	preDrops := d0.drops
	preExits := z0.exits

	// Caller owns cleanup: removes the active draggable.
	ctrl.UnregisterDraggable(d0)
	if ctrl.Active() != nil {
		t.Fatalf("after UnregisterDraggable(active): Active = %v, want nil", ctrl.Active())
	}
	if ctrl.Hovered() != nil {
		t.Fatalf("after UnregisterDraggable(active): Hovered = %v, want nil", ctrl.Hovered())
	}

	// Subsequent release must not fire callbacks on the removed draggable/zone.
	src.setPos(50, 50)
	src.release(pointer.ButtonPrimary)
	ctrl.Update()

	if delta := d0.drops - preDrops; delta != 0 {
		t.Fatalf("release after unregister fired OnDrop %d times, want 0", delta)
	}
	if delta := z0.exits - preExits; delta != 0 {
		t.Fatalf("release after unregister fired OnDropZoneExit %d times, want 0", delta)
	}
}

// T-D8: unregister-hovered-zone mid-drag [AC-8, edge]
//
// Unregistering the hovered zone clears hovered and does NOT auto-fire
// OnDropZoneExit (caller removed it). The subsequent release reports
// OnDrop(accepted==false) because no zone is hovered.
func TestDrag_UnregisterHoveredZoneMidDrag(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(40, 40, 60, 60), true)
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// Setup: active drag over z0.
	ctrl.Update()
	if ctrl.Hovered() != DropZone(z0) {
		t.Fatalf("setup: Hovered = %v, want z0", ctrl.Hovered())
	}
	preExits := z0.exits
	preDrops := d0.drops

	// Caller removes the hovered zone.
	ctrl.UnregisterDropZone(z0)
	if ctrl.Hovered() != nil {
		t.Fatalf("after UnregisterDropZone(hovered): Hovered = %v, want nil", ctrl.Hovered())
	}

	// Release: no zone hovered → rejected drop.
	src.setPos(50, 50)
	src.release(pointer.ButtonPrimary)
	ctrl.Update()

	if delta := z0.exits - preExits; delta != 0 {
		t.Fatalf("release fired OnDropZoneExit %d times, want 0 (zone removed by caller)", delta)
	}
	if delta := d0.drops - preDrops; delta != 1 {
		t.Fatalf("release fired OnDrop %d times, want 1", delta)
	}
	if d0.lastAccepted {
		t.Fatal("d0.lastAccepted = true, want false (hovered zone was removed)")
	}
}

// T-D9: multi-zone z-order [AC-6, edge]
//
// Two fully overlapping accepting zones; the higher-index (topmost) one wins
// the hover and the lower never receives OnDropZoneEnter while obscured.
func TestDrag_MultiZoneZOrder(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(0, 0, 100, 100), true) // idx0
	z1 := newFakeDropZone(rect(0, 0, 100, 100), true) // idx1 = topmost
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)
	ctrl.RegisterDropZone(z1)

	// Press inside the overlap: press tick falls through and resolves hover to
	// the topmost accepting zone (z1).
	ctrl.Update()

	if z1.enters != 1 {
		t.Fatalf("z1.enters = %d, want 1 (topmost accepting zone should win)", z1.enters)
	}
	if z0.enters != 0 {
		t.Fatalf("z0.enters = %d, want 0 (obscured zone must not enter)", z0.enters)
	}
	if ctrl.Hovered() != DropZone(z1) {
		t.Fatalf("Hovered = %v, want z1", ctrl.Hovered())
	}
}

// T-D10: Accepts=false skip [AC-6, edge]
//
// A non-accepting zone at the lower index and an accepting zone at the higher
// index; the accepting zone wins. The non-accepting zone receives no enter
// even though it also contains the pointer. (The pick loop returns the
// topmost zone whose Bounds contains the pointer AND Accepts==true.)
func TestDrag_AcceptsFalseSkip(t *testing.T) {
	src := newFakeSource(50, 50)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 100, 100))
	z0 := newFakeDropZone(rect(0, 0, 100, 100), false) // idx0, non-accepting
	z1 := newFakeDropZone(rect(0, 0, 100, 100), true)  // idx1, accepting
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)
	ctrl.RegisterDropZone(z1)

	ctrl.Update()

	if z1.enters != 1 {
		t.Fatalf("z1.enters = %d, want 1 (accepting topmost zone wins)", z1.enters)
	}
	if z0.enters != 0 {
		t.Fatalf("z0.enters = %d, want 0 (Accepts==false zone must be skipped)", z0.enters)
	}
}

// T-D11: nil-register panics [AC-8]
//
// Registering a nil Draggable or DropZone must panic with a documented,
// grep-able message so silent no-ops cannot hide a wiring bug.
func TestDrag_NilRegisterPanics(t *testing.T) {
	t.Run("RegisterDraggable", func(t *testing.T) {
		ctrl := New()
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("RegisterDraggable(nil) did not panic")
			}
			if msg, ok := r.(string); !ok || msg != "drag: RegisterDraggable(nil)" {
				t.Fatalf("panic = %v, want %q", r, "drag: RegisterDraggable(nil)")
			}
		}()
		ctrl.RegisterDraggable(nil)
	})

	t.Run("RegisterDropZone", func(t *testing.T) {
		ctrl := New()
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("RegisterDropZone(nil) did not panic")
			}
			if msg, ok := r.(string); !ok || msg != "drag: RegisterDropZone(nil)" {
				t.Fatalf("panic = %v, want %q", r, "drag: RegisterDropZone(nil)")
			}
		}()
		ctrl.RegisterDropZone(nil)
	})
}

// T-D12: unregister-absent no-op [AC-8, edge]
//
// Unregistering an identity that was never registered (or already removed) is
// a no-op: no panic, slice contents unchanged.
func TestDrag_UnregisterAbsentNoOp(t *testing.T) {
	ctrl := New()
	d0 := newFakeDraggable(rect(0, 0, 10, 10))
	ctrl.RegisterDraggable(d0)

	absent := newFakeDraggable(rect(0, 0, 5, 5))
	ctrl.UnregisterDraggable(absent)
	ctrl.UnregisterDropZone(newFakeDropZone(rect(0, 0, 5, 5), true))

	draggables := ctrl.Draggables()
	if len(draggables) != 1 {
		t.Fatalf("len(Draggables()) = %d, want 1 after no-op unregister", len(draggables))
	}
	if draggables[0] != Draggable(d0) {
		t.Fatalf("Draggables()[0] = %v, want d0", draggables[0])
	}
	if zones := ctrl.DropZones(); len(zones) != 0 {
		t.Fatalf("len(DropZones()) = %d, want 0", len(zones))
	}
}

// T-D13: Update twice same tick — no double-start [AC-5, edge]
//
// Two Update() calls back-to-back on the same fake frame must not start a
// second drag. Between the calls, justPressed is cleared (input edge consumed)
// while pressed stays true (button still held). The second call routes to the
// move path. With §3 fallthrough the press tick fires OnDrag once (drags==1)
// and the move tick fires OnDrag again (drags==2).
func TestDrag_UpdateTwiceNoDoubleStart(t *testing.T) {
	src := newFakeSource(5, 5)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 10, 10))
	ctrl.RegisterDraggable(d0)

	// First call: press path → OnDragStart + fallthrough OnDrag (drags==1).
	ctrl.Update()
	if d0.starts != 1 {
		t.Fatalf("after first Update: d0.starts = %d, want 1", d0.starts)
	}
	if d0.drags != 1 {
		t.Fatalf("after first Update: d0.drags = %d, want 1 (press tick fallthrough)", d0.drags)
	}

	// Consume the press edge: held only on the second call.
	src.hold(pointer.ButtonPrimary)

	// Second call: justPressed already consumed → move path only.
	ctrl.Update()

	if d0.starts != 1 {
		t.Fatalf("after second Update: d0.starts = %d, want 1 (no double-start)", d0.starts)
	}
	if d0.drags != 2 {
		t.Fatalf("after second Update: d0.drags = %d, want 2 (move tick fires OnDrag again)", d0.drags)
	}
}

// T-D14: nil source falls back to pointer.Current() [AC-4]
//
// A controller constructed without WithSource resolves its Source lazily via
// pointer.Current() at call time, so installing a fake through the pointer
// package's swappable source drives the controller.
func TestDrag_NilSourceFallsBackToCurrent(t *testing.T) {
	// Isolate the pointer package global state from sibling tests.
	for i := 0; i < 8; i++ {
		pointer.RestoreSource()
	}
	t.Cleanup(func() {
		for i := 0; i < 8; i++ {
			pointer.RestoreSource()
		}
	})

	src := newFakeSource(5, 5)
	src.press(pointer.ButtonPrimary)
	pointer.SetSource(src)

	ctrl := New() // zero source → pointer.Current() at Update time.
	d0 := newFakeDraggable(rect(0, 0, 10, 10))
	ctrl.RegisterDraggable(d0)

	ctrl.Update()

	if d0.starts != 1 {
		t.Fatalf("d0.starts = %d, want 1 (controller should use pointer.Current())", d0.starts)
	}
	if ctrl.Active() != Draggable(d0) {
		t.Fatalf("Active() = %v, want d0", ctrl.Active())
	}
}

// T-D15: WithSource injects [AC-4]
//
// WithSource stores the provided Source on the controller and panics on nil.
func TestDrag_WithSourceInjects(t *testing.T) {
	src := newFakeSource(0, 0)
	ctrl := New(WithSource(src))

	if ctrl.Source() == nil {
		t.Fatal("Source() = nil, want the injected fake")
	}
	if ctrl.Source() != pointer.Source(src) {
		t.Fatalf("Source() = %v, want the injected fake", ctrl.Source())
	}

	t.Run("nil panics", func(t *testing.T) {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("WithSource(nil) did not panic")
			}
			if msg, ok := r.(string); !ok || msg != "drag: WithSource(nil)" {
				t.Fatalf("panic = %v, want %q", r, "drag: WithSource(nil)")
			}
		}()
		New(WithSource(nil))
	})
}

// T-D16: release-on-start-pixel no movement [edge]
//
// A two-tick simulation: press on a pixel inside an accepting zone, then
// release on the same pixel. Per §3 fallthrough the press tick fires
// OnDragStart + OnDrag + enter + OnDropZone; the release tick fires
// OnDropZone + OnDropZoneExit + OnDrop(accepted==true). The drag never
// "moves" but still produces the full callback sequence.
func TestDrag_ReleaseOnStartPixelNoMovement(t *testing.T) {
	src := newFakeSource(5, 5)
	src.press(pointer.ButtonPrimary)

	ctrl := New(WithSource(src))
	d0 := newFakeDraggable(rect(0, 0, 10, 10))
	z0 := newFakeDropZone(rect(0, 0, 10, 10), true)
	ctrl.RegisterDraggable(d0)
	ctrl.RegisterDropZone(z0)

	// t1: press inside z0 → start + OnDrag (fallthrough) + enter + OnDropZone.
	ctrl.Update()
	if d0.starts != 1 {
		t.Fatalf("t1: d0.starts = %d, want 1", d0.starts)
	}
	if d0.drags != 1 {
		t.Fatalf("t1: d0.drags = %d, want 1 (press tick fallthrough)", d0.drags)
	}
	if z0.enters != 1 {
		t.Fatalf("t1: z0.enters = %d, want 1", z0.enters)
	}

	// t2: release on same pixel → accepted drop.
	src.setPos(5, 5)
	src.release(pointer.ButtonPrimary)
	ctrl.Update()

	if d0.starts != 1 {
		t.Fatalf("t2: d0.starts = %d, want 1 (no new drag)", d0.starts)
	}
	if d0.drags != 1 {
		t.Fatalf("t2: d0.drags = %d, want 1 (no move tick; release path does not fire OnDrag)", d0.drags)
	}
	if d0.drops != 1 {
		t.Fatalf("t2: d0.drops = %d, want 1", d0.drops)
	}
	if !d0.lastAccepted {
		t.Fatal("d0.lastAccepted = false, want true (released over accepting zone)")
	}
	if z0.enters != 1 {
		t.Fatalf("t2: z0.enters = %d, want 1 (no re-enter on same pixel)", z0.enters)
	}
	if z0.exits != 1 {
		t.Fatalf("t2: z0.exits = %d, want 1 (release path exits the zone)", z0.exits)
	}
	if ctrl.Active() != nil {
		t.Fatalf("t2: Active() = %v, want nil", ctrl.Active())
	}
	if ctrl.Hovered() != nil {
		t.Fatalf("t2: Hovered() = %v, want nil", ctrl.Hovered())
	}
}

package qte

// Red-phase tests for SPEC §1.3 pointer.go (AC-5): PointerSource maps mouse
// buttons/clicks into slots — Held slots poll Pressed + JustPressed; Click
// slots are momentary (JustPressed only). A nil Src delegates to
// pointer.Current() at call time (button.go:148-151 convention). Triples
// P-1..P-5.

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// P-1 [AC-5]: Held binding with the button down → Pressed true.
func TestPointerSourceHeldPressed(t *testing.T) {
	fp := newFakePointer(10, 10)
	fp.press(pointer.ButtonPrimary)

	p := PointerSource{
		Src: fp,
		Bind: PointerBinding{
			Held: map[Slot]pointer.Button{SlotA: pointer.ButtonPrimary},
		},
	}
	if !p.Pressed(SlotA) {
		t.Fatal("Pressed(SlotA) = false, want true (Primary held)")
	}
}

// P-2 [AC-5]: Click binding is momentary — JustPressed true on the edge,
// Pressed false (Click slots never report held).
func TestPointerSourceClickJustPressed(t *testing.T) {
	fp := newFakePointer(10, 10)
	fp.press(pointer.ButtonPrimary)

	p := PointerSource{
		Src: fp,
		Bind: PointerBinding{
			Click: map[Slot]pointer.Button{SlotA: pointer.ButtonPrimary},
		},
	}
	if !p.JustPressed(SlotA) {
		t.Fatal("JustPressed(SlotA) = false, want true (Primary just pressed)")
	}
	if p.Pressed(SlotA) {
		t.Fatal("Pressed(SlotA) = true, want false (Click slot is momentary)")
	}
}

// P-3 [AC-5]: nil Src delegates to pointer.Current() — the input/pointer
// stack is the seam, driven here with a package-local fakePointer.
func TestPointerSourceNilSrcDelegatesCurrent(t *testing.T) {
	resetPointerSource(t)
	resetSource(t)

	fp := newFakePointer(3, 4)
	fp.press(pointer.ButtonPrimary)
	pointer.SetSource(fp)

	p := PointerSource{
		Bind: PointerBinding{
			Held: map[Slot]pointer.Button{SlotA: pointer.ButtonPrimary},
		},
	}
	if !p.Pressed(SlotA) {
		t.Fatal("Pressed(SlotA) = false via pointer.Current(), want true")
	}
	if !p.JustPressed(SlotA) {
		t.Fatal("JustPressed(SlotA) = false via pointer.Current(), want true")
	}
}

// P-4 [AC-5 edge]: empty/nil bindings and unknown slots poll safe-false; an
// explicit Src reports its position through Positioner (Behavioral Edge Case
// 1).
func TestPointerSourceEdgeSafeDefaultsAndPosition(t *testing.T) {
	t.Run("nil maps and unknown slot", func(t *testing.T) {
		fp := newFakePointer(0, 0)
		var p PointerSource // Bind zero-value: Held == nil, Click == nil
		p.Src = fp
		if p.Pressed(SlotA) {
			t.Fatal("Pressed(SlotA) = true with nil bindings, want false")
		}
		if p.JustPressed(SlotA) {
			t.Fatal("JustPressed(SlotA) = true with nil bindings, want false")
		}
		if p.Pressed(Slot(99)) {
			t.Fatal("Pressed(Slot(99)) = true, want false")
		}
		if p.JustPressed(Slot(99)) {
			t.Fatal("JustPressed(Slot(99)) = true, want false")
		}
	})

	t.Run("Position", func(t *testing.T) {
		fp := newFakePointer(17, 23)
		p := PointerSource{Src: fp}
		x, y := p.Position()
		if x != 17 || y != 23 {
			t.Fatalf("Position() = (%d,%d), want (17,23)", x, y)
		}
	})
}

// P-5 [AC-2]: PointerSource is a Positioner; KeyboardSource is not (compile
// asserts in mocks_test.go pin the positive side; this is the runtime check).
func TestPointerSourceIsPositionerOnly(t *testing.T) {
	p := PointerSource{}
	if _, ok := interface{}(p).(Positioner); !ok {
		t.Fatal("PointerSource does not implement Positioner, want it to")
	}
}

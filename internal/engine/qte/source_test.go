package qte

import "testing"

// Compose conformance: the composed source is a Source and (via the pointer
// wrapper) a Positioner, so a multi-input training can still expose the
// cursor.
var (
	_ Source     = Compose()
	_ Positioner = Compose(newFakeSource(), newFakeSource()).(Positioner)
)

// CG-1: an empty Compose is a non-nil zero KeyboardSource that polls false.
func TestCompose_Empty(t *testing.T) {
	src := Compose()
	if src == nil {
		t.Fatal("Compose() = nil, want a non-nil zero source")
	}
	if _, ok := src.(KeyboardSource); !ok {
		t.Fatalf("Compose() = %T, want KeyboardSource", src)
	}
	if src.Pressed(SlotA) || src.JustPressed(SlotA) {
		t.Error("empty Compose reported input, want every slot false")
	}
}

// CG-2: nil children are dropped; a single survivor is returned as-is.
func TestCompose_SingleSurvivor(t *testing.T) {
	fake := newFakeSource()
	src := Compose(nil, fake)
	if src != Source(fake) {
		t.Fatalf("Compose(nil, fake) = %T, want the fake unwrapped", src)
	}
	if Compose(nil, nil) == nil {
		t.Fatal("Compose(nil, nil) = nil, want the zero KeyboardSource")
	}
}

// CG-3: two children OR their edges — either one arms the slot.
func TestCompose_OrsChildren(t *testing.T) {
	a, b := newFakeSource(), newFakeSource()
	src := Compose(a, b)

	if src.Pressed(SlotA) || src.JustPressed(SlotA) {
		t.Fatal("slot A reported before any child press")
	}

	a.press(SlotA)
	if !src.Pressed(SlotA) || !src.JustPressed(SlotA) {
		t.Error("slot A not forwarded from the first child")
	}

	a.release(SlotA)
	b.press(SlotB)
	if src.Pressed(SlotA) || src.JustPressed(SlotA) {
		t.Error("slot A still armed after the first child released")
	}
	if !src.Pressed(SlotB) || !src.JustPressed(SlotB) {
		t.Error("slot B not forwarded from the second child")
	}
}

// CG-4: Position delegates to the first child Positioner; (0,0) without one.
func TestCompose_Position(t *testing.T) {
	plain := newFakeSource()
	pos := PointerSource{Src: newFakePointer(7, 9), Bind: PointerBinding{}}

	if x, y := Compose(plain, plain).(Positioner).Position(); x != 0 || y != 0 {
		t.Errorf("Position() = (%d,%d), want (0,0) with no Positioner child", x, y)
	}
	if x, y := Compose(plain, pos).(Positioner).Position(); x != 7 || y != 9 {
		t.Errorf("Position() = (%d,%d), want (7,9) from the Positioner child", x, y)
	}
}

// CG-5: the composed source stays comparable — a slice-backed value would
// panic here, and qte.SetSource callers (game tests) compare Current().
func TestCompose_Comparable(t *testing.T) {
	src := Compose(newFakeSource(), newFakeSource())
	other := src
	if src != other {
		t.Fatal("Compose() value is not comparable/identical")
	}
	SetSource(src)
	defer RestoreSource()
	if Current() != src {
		t.Fatal("Current() != installed composite, want identity")
	}
}

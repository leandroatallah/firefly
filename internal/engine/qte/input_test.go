package qte

// Red-phase tests for SPEC §1.1 input.go (AC-1, AC-2, AC-3) plus the
// Behavioral-Edge-Case triples S-1..S-7 from SPEC §5.1. The source stack
// (current/previous), Slot enum and Source/Positioner seams are package
// globals here — tests drain them via resetSource so no global state leaks
// between tests.
//
// Slot.Valid/Slot.String cover the AC-2 enum contract; S-* cover the
// SetSource/RestoreSource LIFO idiom cloned from input/pointer (pointer.go
// 87-117).

import (
	"reflect"
	"testing"
)

// S-enum [AC-2]: Slot bounds and naming.
func TestSlotValid(t *testing.T) {
	cases := []struct {
		name string
		s    Slot
		want bool
	}{
		{"SlotA first", SlotA, true},
		{"SlotH last", SlotH, true},
		{"SlotCount out", SlotCount, false},
		{"Slot99 out", Slot(99), false},
		{"negative out", Slot(-1), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.s.Valid(); got != c.want {
				t.Fatalf("Slot(%d).Valid() = %v, want %v", int(c.s), got, c.want)
			}
		})
	}
}

func TestSlotString(t *testing.T) {
	cases := []struct {
		name string
		s    Slot
		want string
	}{
		{"SlotA", SlotA, "A"},
		{"SlotB", SlotB, "B"},
		{"SlotH", SlotH, "H"},
		{"SlotCount out", SlotCount, "Slot(8)"},
		{"Slot99 out", Slot(99), "Slot(99)"},
		{"negative out", Slot(-1), "Slot(-1)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.s.String(); got != c.want {
				t.Fatalf("Slot(%d).String() = %q, want %q", int(c.s), got, c.want)
			}
		})
	}
}

// S-1 [AC-3]: default Current() is non-nil and is a KeyboardSource (zero
// bindings = all-false safe default).
func TestCurrentDefaultIsKeyboardSource(t *testing.T) {
	resetSource(t)
	c := Current()
	if c == nil {
		t.Fatal("Current() = nil, want non-nil")
	}
	if reflect.TypeOf(c) != reflect.TypeOf(KeyboardSource{}) {
		t.Fatalf("Current() = %T, want KeyboardSource", c)
	}
}

// S-2 [AC-3]: SetSource(nil) panics with the qte prefix; Current() stays
// non-nil and type-unchanged after the panic.
func TestSetSourceNilPanics(t *testing.T) {
	resetSource(t)
	before := Current()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("SetSource(nil) did not panic")
		}
		if msg, ok := r.(string); !ok || msg != "qte: SetSource(nil)" {
			t.Fatalf("panic = %v, want %q", r, "qte: SetSource(nil)")
		}
		if Current() == nil {
			t.Fatal("Current() = nil after panic, want non-nil")
		}
		if reflect.TypeOf(Current()) != reflect.TypeOf(before) {
			t.Fatalf("Current() type changed after panic: %T vs %T", Current(), before)
		}
	}()
	SetSource(nil)
}

// S-3 [AC-3]: SetSource(f1); SetSource(f2); Restore → f1; Restore →
// KeyboardSource (LIFO nesting, Behavioral Edge Case 2).
func TestSetSourceRestoreLIFO(t *testing.T) {
	resetSource(t)
	f1 := newFakeSource()
	f2 := newFakeSource()

	SetSource(f1)
	SetSource(f2)

	c2 := Current()
	if _, ok := c2.(*fakeSource); !ok {
		t.Fatalf("Current() = %T, want *fakeSource", c2)
	}

	RestoreSource()
	c1 := Current()
	if g, ok := c1.(*fakeSource); !ok || g != f1 {
		t.Fatalf("after first Restore Current() = %+v, want f1", c1)
	}

	RestoreSource()
	c0 := Current()
	if reflect.TypeOf(c0) != reflect.TypeOf(KeyboardSource{}) {
		t.Fatalf("after full drain Current() = %T, want KeyboardSource", c0)
	}
}

// S-4 [AC-3]: RestoreSource with no prior SetSource restores the package
// default — no panic, never nil.
func TestRestoreSourceNoPriorSetSource(t *testing.T) {
	resetSource(t)
	RestoreSource()
	c := Current()
	if c == nil {
		t.Fatal("Current() = nil, want non-nil")
	}
	if reflect.TypeOf(c) != reflect.TypeOf(KeyboardSource{}) {
		t.Fatalf("Current() = %T, want KeyboardSource", c)
	}
}

// S-5 [AC-2 edge]: unknown/out-of-range Slot polls safe-false through every
// adapter (fake, keyboard, pointer) — no panic (Behavioral Edge Case 1).
func TestOutOfRangeSlotPollsFalse(t *testing.T) {
	bad := Slot(99)

	t.Run("fakeSource", func(t *testing.T) {
		f := newFakeSource()
		if f.Pressed(bad) {
			t.Fatal("fakeSource.Pressed(Slot(99)) = true, want false")
		}
		if f.JustPressed(bad) {
			t.Fatal("fakeSource.JustPressed(Slot(99)) = true, want false")
		}
	})

	t.Run("KeyboardSource", func(t *testing.T) {
		k := KeyboardSource{}
		if k.Pressed(bad) {
			t.Fatal("KeyboardSource.Pressed(Slot(99)) = true, want false")
		}
		if k.JustPressed(bad) {
			t.Fatal("KeyboardSource.JustPressed(Slot(99)) = true, want false")
		}
	})

	t.Run("PointerSource", func(t *testing.T) {
		p := PointerSource{}
		if p.Pressed(bad) {
			t.Fatal("PointerSource.Pressed(Slot(99)) = true, want false")
		}
		if p.JustPressed(bad) {
			t.Fatal("PointerSource.JustPressed(Slot(99)) = true, want false")
		}
	})
}

// S-6 [edge]: mid-sequence SetSource affects the NEXT poll only. A source
// captured before the rebind keeps reading its own backing input; Current()
// after the rebind returns the new source (Behavioral Edge Case 9).
func TestMidSequenceRebindNextPoll(t *testing.T) {
	resetSource(t)
	f1 := newFakeSource()
	f1.press(SlotA)

	SetSource(f1)
	first := Current() // poll context captured before rebind
	f2 := newFakeSource()
	SetSource(f2) // mid-sequence rebind

	if cur := Current(); cur != Source(f2) {
		t.Fatalf("Current() after rebind = %+v, want f2", cur)
	}
	if !first.Pressed(SlotA) {
		t.Fatal("captured pre-rebind source lost its backing input: Pressed(A) = false want true")
	}
	if cur := Current(); cur.Pressed(SlotA) {
		t.Fatal("post-rebind Current() leaked old source state: Pressed(A) = true want false")
	}
}

// S-7 [AC-2 edge]: the plain Source fake is not a Positioner (pointer
// position is an upgrade only pointer-capable sources carry); the keyboard
// adapter is likewise honest. Same-tick JustPressed on the fake is
// idempotent (pure delegation, no state mutation).
func TestSourcePositionerAndPurity(t *testing.T) {
	f := newFakeSource()
	if _, ok := interface{}(f).(Positioner); ok {
		t.Fatal("*fakeSource implements Positioner, want false")
	}
	if _, ok := interface{}(KeyboardSource{}).(Positioner); ok {
		t.Fatal("KeyboardSource implements Positioner, want false")
	}

	f.press(SlotA)
	first := f.JustPressed(SlotA)
	second := f.JustPressed(SlotA)
	if first != second {
		t.Fatalf("same-tick JustPressed diverged: %v then %v", first, second)
	}
	if !first {
		t.Fatal("JustPressed(SlotA) = false, want true after press")
	}
}

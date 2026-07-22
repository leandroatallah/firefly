package pointer

import (
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// fakeSource is a package-local, in-memory Source used by T-P8 and T-P11.
// It implements all four Source methods from simple maps so tests can drive
// JustPressed/JustReleased transitions explicitly without frame counters.
type fakeSource struct {
	x, y         int
	pressed      map[Button]bool
	justPressed  map[Button]bool
	justReleased map[Button]bool
}

func (f fakeSource) Position() (int, int) { return f.x, f.y }

func (f fakeSource) IsButtonPressed(b Button) bool {
	return f.pressed[b]
}

func (f fakeSource) IsButtonJustPressed(b Button) bool {
	return f.justPressed[b]
}

func (f fakeSource) IsButtonJustReleased(b Button) bool {
	return f.justReleased[b]
}

// resetSource drains any leftover SetSource stack and reinstalls a clean
// package default, then schedules a cleanup so package globals never leak
// between tests. Mirrors the defer-restore discipline from SPEC §4.
func resetSource(t *testing.T) {
	t.Helper()
	for i := 0; i < 8; i++ {
		RestoreSource()
	}
	t.Cleanup(func() {
		for i := 0; i < 8; i++ {
			RestoreSource()
		}
	})
}

// T-P1: Button.ebitenMouseButton maps primary→Left, secondary→Right,
// unknown→Left (safe default, AC-3).
func TestButtonEbitenMouseButton(t *testing.T) {
	cases := []struct {
		name string
		b    Button
		want ebiten.MouseButton
	}{
		{"primary", ButtonPrimary, ebiten.MouseButtonLeft},
		{"secondary", ButtonSecondary, ebiten.MouseButtonRight},
		{"unknown", Button(99), ebiten.MouseButtonLeft},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.b.ebitenMouseButton(); got != c.want {
				t.Fatalf("%v.ebitenMouseButton() = %v, want %v", c.b, got, c.want)
			}
		})
	}
}

// T-P2: MouseSource.Position returns the swapped cursor position.
func TestMouseSourcePosition(t *testing.T) {
	orig := cursorPosition
	defer func() { cursorPosition = orig }()
	cursorPosition = func() (int, int) { return 10, 20 }

	s := MouseSource{}
	x, y := s.Position()
	if x != 10 || y != 20 {
		t.Fatalf("Position() = (%d,%d), want (10,20)", x, y)
	}
}

// T-P3: IsButtonPressed reflects the swapped var (true and false paths).
func TestMouseSourceIsButtonPressed(t *testing.T) {
	orig := isMouseButtonPressed
	defer func() { isMouseButtonPressed = orig }()

	s := MouseSource{}
	isMouseButtonPressed = func(ebiten.MouseButton) bool { return true }
	if !s.IsButtonPressed(ButtonPrimary) {
		t.Fatal("IsButtonPressed(true) = false, want true")
	}

	isMouseButtonPressed = func(ebiten.MouseButton) bool { return false }
	if s.IsButtonPressed(ButtonPrimary) {
		t.Fatal("IsButtonPressed(false) = true, want false")
	}
}

// T-P4: IsButtonJustPressed reflects the swapped var (true and false paths).
func TestMouseSourceIsButtonJustPressed(t *testing.T) {
	orig := isMouseButtonJustPressed
	defer func() { isMouseButtonJustPressed = orig }()

	s := MouseSource{}
	isMouseButtonJustPressed = func(ebiten.MouseButton) bool { return true }
	if !s.IsButtonJustPressed(ButtonSecondary) {
		t.Fatal("IsButtonJustPressed(true) = false, want true")
	}

	isMouseButtonJustPressed = func(ebiten.MouseButton) bool { return false }
	if s.IsButtonJustPressed(ButtonSecondary) {
		t.Fatal("IsButtonJustPressed(false) = true, want false")
	}
}

// T-P5: IsButtonJustReleased reflects the swapped var (true and false paths).
func TestMouseSourceIsButtonJustReleased(t *testing.T) {
	orig := isMouseButtonJustReleased
	defer func() { isMouseButtonJustReleased = orig }()

	s := MouseSource{}
	isMouseButtonJustReleased = func(ebiten.MouseButton) bool { return true }
	if !s.IsButtonJustReleased(ButtonPrimary) {
		t.Fatal("IsButtonJustReleased(true) = false, want true")
	}

	isMouseButtonJustReleased = func(ebiten.MouseButton) bool { return false }
	if s.IsButtonJustReleased(ButtonPrimary) {
		t.Fatal("IsButtonJustReleased(false) = true, want false")
	}
}

// T-P6: JustPressed is read-only delegation; two calls in the same tick with
// a stable var return identical values (no internal state mutation).
func TestMouseSourceJustPressedIdempotentSameTick(t *testing.T) {
	orig := isMouseButtonJustPressed
	defer func() { isMouseButtonJustPressed = orig }()

	isMouseButtonJustPressed = func(b ebiten.MouseButton) bool {
		return b == ebiten.MouseButtonLeft
	}
	s := MouseSource{}
	first := s.IsButtonJustPressed(ButtonPrimary)
	second := s.IsButtonJustPressed(ButtonPrimary)
	if first != second {
		t.Fatalf("same-tick JustPressed diverged: %v then %v", first, second)
	}
	if !first {
		t.Fatal("JustPressed(Left) = false, want true")
	}
}

// T-P7: Current() default is MouseSource.
func TestCurrentDefaultIsMouseSource(t *testing.T) {
	resetSource(t)
	if reflect.TypeOf(Current()) != reflect.TypeOf(MouseSource{}) {
		t.Fatalf("Current() = %T, want MouseSource", Current())
	}
	if Current() == nil {
		t.Fatal("Current() = nil, want non-nil")
	}
}

// T-P8: SetSource installs the fake; RestoreSource returns to MouseSource.
func TestSetSourceThenCurrent(t *testing.T) {
	resetSource(t)
	fake := fakeSource{x: 42, y: 7}
	SetSource(fake)
	c := Current()
	got, ok := c.(fakeSource)
	if !ok {
		t.Fatalf("Current() = %T, want fakeSource", c)
	}
	if got.x != 42 || got.y != 7 {
		t.Fatalf("Current() fake = (%d,%d), want (42,7)", got.x, got.y)
	}
	RestoreSource()
	if reflect.TypeOf(Current()) != reflect.TypeOf(MouseSource{}) {
		t.Fatalf("after restore Current() = %T, want MouseSource", Current())
	}
}

// T-P9: SetSource(nil) panics; Current() stays non-nil and unchanged.
func TestSetSourceNilPanics(t *testing.T) {
	resetSource(t)
	before := Current()
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("SetSource(nil) did not panic")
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

// T-P10: RestoreSource with no prior SetSource is a safe no-op; Current != nil.
func TestRestoreSourceNoPriorSetSource(t *testing.T) {
	resetSource(t)
	RestoreSource()
	c := Current()
	if c == nil {
		t.Fatal("Current() = nil, want non-nil")
	}
	if reflect.TypeOf(c) != reflect.TypeOf(MouseSource{}) {
		t.Fatalf("Current() = %T, want MouseSource", c)
	}
}

// T-P11: nested SetSource stack pops LIFO.
func TestSetSourceStackLIFO(t *testing.T) {
	resetSource(t)
	f1 := fakeSource{x: 1}
	f2 := fakeSource{x: 2}
	SetSource(f1)
	SetSource(f2)

	c2 := Current()
	if g, ok := c2.(fakeSource); !ok || g.x != 2 {
		t.Fatalf("Current() = %+v, want f2{x:2}", c2)
	}
	RestoreSource()
	c1 := Current()
	if g, ok := c1.(fakeSource); !ok || g.x != 1 {
		t.Fatalf("Current() = %+v, want f1{x:1}", c1)
	}
	RestoreSource()
	c0 := Current()
	if reflect.TypeOf(c0) != reflect.TypeOf(MouseSource{}) {
		t.Fatalf("Current() = %T, want MouseSource after full drain", c0)
	}
}

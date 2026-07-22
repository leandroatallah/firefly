package button

// These tests are the Red Phase for the new internal/engine/ui/button package
// (story 077). They target the behavior described in SPEC.md §1-§7 and the
// post-conditions enumerated in the §7 scenario table.
//
// State is driven by mutating the package-local fakeSource (mocks_test.go)
// between Update() calls — no ebiten.RunGame, no time.Sleep.
//
// Scenarios T-01..T-12 are transcribed verbatim from SPEC §7. T-12 prep also
// calls SetEnabled(true): per NOTES §3 a zero-value Button{} has
// enabled==false (Go zero bool), so usability requires either New or an
// explicit SetEnabled(true) first. The test still validates zero-value
// construction (no New, no WithSource) with pointer.Current() injection.
//
// Tests live in `package button` so they can assert the private `armed` flag
// exactly as SPEC §7 ("post: armed==true" / "armed==false") requires; the
// flag is observable behavior (it gates whether a release fires OnClick) and
// not directly exposed via an accessor by design.

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// boundsFixture returns the SPEC §7 bounds fixture: r := image.Rect(10,10,20,20).
// inside (15,15); outside (5,5); Max-edge (20,20) outside.
func boundsFixture() image.Rectangle { return image.Rect(10, 10, 20, 20) }

// newButton is a tiny constructor for the common case: a button at the SPEC
// bounds fixture with the provided counter wired into OnClick. Uses only the
// documented SPEC §1/§2 API: New + WithSource, then SetBounds + SetOnClick.
func newButton(src *fakeSource) (*Button, *int) {
	cnt := 0
	b := New(WithSource(src))
	b.SetBounds(boundsFixture())
	b.SetOnClick(func() { cnt++ })
	return b, &cnt
}

// mustState is a helper that fatals with both names when the state is wrong.
func mustState(t *testing.T, b *Button, want State) {
	t.Helper()
	if got := b.State(); got != want {
		t.Fatalf("State() = %v, want %v", got, want)
	}
}

// T-01: idle → hover → pressed → click → hover [AC-6, AC-7]
//
// Full canonical click cycle. Each phase must transition synchronously and
// the release-inside-while-armed must fire OnClick exactly once and land in
// Hover (pointer still over the widget).
func TestButton_FullClickCycle(t *testing.T) {
	src := newFakeSource(5, 5) // outside
	btn, clicks := newButton(src)

	btn.Update()
	mustState(t, btn, StateIdle)

	src.setPos(15, 15)
	btn.Update()
	mustState(t, btn, StateHover)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StatePressed)
	if !btn.armed {
		t.Fatal("armed = false, want true after press-inside")
	}
	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0 (press must not fire)", *clicks)
	}

	src.release(pointer.ButtonPrimary)
	btn.Update()
	if *clicks != 1 {
		t.Fatalf("clicks = %d, want 1 (release-inside-armed fires once)", *clicks)
	}
	mustState(t, btn, StateHover)
}

// T-02: press-outside-no-click [AC-6, edge]
//
// A press started outside the button and dragged inside while held must
// never arm and never fire. On release the button returns to Idle even
// though the pointer is inside — the press never belonged to this widget.
func TestButton_PressOutsideNoClick(t *testing.T) {
	src := newFakeSource(5, 5) // outside
	btn, clicks := newButton(src)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	if btn.armed {
		t.Fatal("armed = true, want false (press outside must not arm)")
	}

	src.hold(pointer.ButtonPrimary)
	src.setPos(15, 15)
	btn.Update()
	mustState(t, btn, StateHover) // drag-in while held
	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0", *clicks)
	}

	src.release(pointer.ButtonPrimary)
	btn.Update()
	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0 (release must not fire)", *clicks)
	}
	mustState(t, btn, StateIdle)
}

// T-03: press-inside-drag-out-release-out-no-click [AC-6, edge]
//
// Arming on press-inside then leaving the bounds while held disarms the
// button (armed=false). Releasing outside fires no click and lands Idle.
func TestButton_PressInsideDragOutReleaseOutNoClick(t *testing.T) {
	src := newFakeSource(15, 15)
	btn, clicks := newButton(src)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StatePressed)
	if !btn.armed {
		t.Fatal("armed = false, want true after press-inside")
	}

	src.hold(pointer.ButtonPrimary)
	src.setPos(5, 5)
	btn.Update()
	mustState(t, btn, StateIdle)
	if btn.armed {
		t.Fatal("armed = true, want false (leaving bounds while held disarms)")
	}

	src.release(pointer.ButtonPrimary)
	btn.Update()
	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0", *clicks)
	}
	mustState(t, btn, StateIdle)
}

// T-04: press-inside-drag-out-release-in-no-click [AC-6, edge]
//
// Once disarmed by leaving bounds while held, dragging back inside while
// still held must show Hover (no re-arm), and release must NOT fire a click.
// The press originated here, so release-inside lands back in Hover.
func TestButton_PressInsideDragOutReleaseInNoClick(t *testing.T) {
	src := newFakeSource(15, 15)
	btn, clicks := newButton(src)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StatePressed)

	src.hold(pointer.ButtonPrimary)
	src.setPos(5, 5)
	btn.Update() // disarmed Idle
	if btn.armed {
		t.Fatal("armed = true, want false after drag-out")
	}

	src.hold(pointer.ButtonPrimary)
	src.setPos(15, 15)
	btn.Update()
	mustState(t, btn, StateHover) // no re-arm
	if btn.armed {
		t.Fatal("armed = true, want false (no re-arm on re-enter)")
	}

	src.release(pointer.ButtonPrimary)
	btn.Update()
	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0 (release after disarm must not fire)", *clicks)
	}
	mustState(t, btn, StateHover)
}

// T-05: disabled-blocks-hover-press-click [AC-5]
//
// While disabled the button ignores all pointer input: no Hover, no Pressed,
// no OnClick. State stays StateDisabled.
func TestButton_DisabledBlocksAll(t *testing.T) {
	src := newFakeSource(15, 15) // inside
	btn, clicks := newButton(src)
	btn.SetEnabled(false)

	mustState(t, btn, StateDisabled)

	btn.Update()
	mustState(t, btn, StateDisabled)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	src.hold(pointer.ButtonPrimary)
	btn.Update()
	src.release(pointer.ButtonPrimary)
	btn.Update()

	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0 (disabled must not fire)", *clicks)
	}
	mustState(t, btn, StateDisabled)
	if btn.armed {
		t.Fatal("armed = true, want false while disabled")
	}
}

// T-06: disable-mid-press-clears-armed-no-click [AC-5, edge]
//
// Disabling an armed, mid-press button must clear armed and snap to
// Disabled. The subsequent release must NOT fire OnClick.
func TestButton_DisableMidPressClearsArmed(t *testing.T) {
	src := newFakeSource(15, 15)
	btn, clicks := newButton(src)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StatePressed)
	if !btn.armed {
		t.Fatal("armed = false, want true after press-inside")
	}

	btn.SetEnabled(false)
	if btn.Enabled() {
		t.Fatal("Enabled() = true, want false after SetEnabled(false)")
	}
	mustState(t, btn, StateDisabled)
	if btn.armed {
		t.Fatal("armed = true, want false (SetEnabled(false) must clear armed)")
	}

	src.release(pointer.ButtonPrimary)
	btn.Update()
	if *clicks != 0 {
		t.Fatalf("clicks = %d, want 0 (release after disable must not fire)", *clicks)
	}
	mustState(t, btn, StateDisabled)
}

// T-07: re-enable → Idle then Hover [AC-5, edge]
//
// SetEnabled(true) synchronously sets StateIdle (it must NOT read the
// pointer). The next Update recomputes Hover when the pointer is inside.
func TestButton_ReEnableIdleThenHover(t *testing.T) {
	src := newFakeSource(15, 15)
	btn, _ := newButton(src)

	btn.SetEnabled(false)
	mustState(t, btn, StateDisabled)
	btn.SetEnabled(true)
	if !btn.Enabled() {
		t.Fatal("Enabled() = false, want true after SetEnabled(false) round-trip")
	}
	mustState(t, btn, StateIdle) // SetEnabled must not read pointer

	btn.Update()
	mustState(t, btn, StateHover)
}

// T-08: OnClick fires once, no double-fire [AC-7, edge]
//
// Idempotency: a second Update() in the same release tick must not fire
// OnClick again. The release path clears armed before firing, so the second
// call routes through the not-armed body and produces no click.
func TestButton_OnClickFiresOnceNoDoubleFire(t *testing.T) {
	src := newFakeSource(15, 15)
	btn, clicks := newButton(src)

	src.press(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StatePressed)

	src.release(pointer.ButtonPrimary)
	btn.Update() // fires once
	if *clicks != 1 {
		t.Fatalf("clicks = %d after release, want 1", *clicks)
	}

	// Simulate a second Update() in the same frame (e.g. scene update + parent
	// container update). justR must still be considered consumed for click
	// purposes (armed cleared) → no second fire.
	btn.Update()
	if *clicks != 1 {
		t.Fatalf("clicks = %d after second Update same tick, want 1 (no double-fire)", *clicks)
	}
}

// T-09: bounds hit-test edge [AC-6, edge]
//
// half-open rect (Min inclusive, Max exclusive) — matches drag package
// pointInRect. Min corner is inside; Max corner is outside; one-before-Max
// is inside.
func TestButton_BoundsHitTestEdge(t *testing.T) {
	src := newFakeSource(10, 10) // Min corner inclusive
	btn, _ := newButton(src)

	btn.Update()
	mustState(t, btn, StateHover)

	src.setPos(20, 20) // Max corner exclusive
	btn.Update()
	mustState(t, btn, StateIdle)

	src.setPos(19, 19) // one-before-Max inclusive
	btn.Update()
	mustState(t, btn, StateHover)
}

// T-10: WithSource(nil) panics [AC-2]
func TestButton_WithSourceNilPanics(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("WithSource(nil) did not panic")
		}
		if msg, ok := r.(string); !ok || msg != "button: WithSource(nil)" {
			t.Fatalf("panic = %v, want %q", r, "button: WithSource(nil)")
		}
	}()
	New(WithSource(nil))
}

// T-11: OnClick nil no-panic [AC-7, edge]
//
// A button with OnClick==nil must complete a press→release-inside-armed
// cycle without panicking and land in Hover (release-inside-armed path).
func TestButton_OnClickNilNoPanic(t *testing.T) {
	src := newFakeSource(15, 15)
	btn := New(WithSource(src))
	btn.SetBounds(boundsFixture())
	// OnClick deliberately left nil

	src.press(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StatePressed)

	// Must not panic despite nil OnClick.
	src.release(pointer.ButtonPrimary)
	btn.Update()
	mustState(t, btn, StateHover)
}

// T-12: zero-value Button usable [AC-1, AC-2, AC-4]
//
// A Button constructed via `var b Button` (no New, no WithSource) plus
// SetEnabled(true) (per NOTES §3: zero-value has enabled==false) is driven
// through a full click cycle using pointer.Current() injection.
// Demonstrates the lazy-source contract: source==nil → pointer.Current().
func TestButton_ZeroValueUsable(t *testing.T) {
	// Isolate the pointer package global from sibling tests.
	for i := 0; i < 8; i++ {
		pointer.RestoreSource()
	}
	t.Cleanup(func() {
		for i := 0; i < 8; i++ {
			pointer.RestoreSource()
		}
	})

	src := newFakeSource(5, 5)
	pointer.SetSource(src)
	defer pointer.RestoreSource()

	var b Button
	b.SetBounds(boundsFixture())
	cnt := 0
	b.SetOnClick(func() { cnt++ })
	b.SetEnabled(true) // zero-value has enabled==false; explicit enable per NOTES §3

	b.Update()
	mustState(t, &b, StateIdle)

	src.setPos(15, 15)
	b.Update()
	mustState(t, &b, StateHover)

	src.press(pointer.ButtonPrimary)
	b.Update()
	mustState(t, &b, StatePressed)

	src.release(pointer.ButtonPrimary)
	b.Update()
	if cnt != 1 {
		t.Fatalf("cnt = %d, want 1 (full click cycle via pointer.Current())", cnt)
	}
	mustState(t, &b, StateHover)
}

// TestButton_DrawNoPanic: Draw must be safe per state and on zero-value [AC-9]
//
// SPEC §6: Draw reads state and fills the bounds without mutating button
// state. It must not panic for any state, including nil Style colors and a
// completely zero-value Button{}.
func TestButton_DrawNoPanic(t *testing.T) {
	dst := ebiten.NewImage(64, 64)

	states := []struct {
		name  string
		setup func(*Button)
	}{
		{"default/New", func(b *Button) {}},
		{"hover", func(b *Button) {
			src := newFakeSource(15, 15)
			b.source = src
			b.Update()
		}},
		{"pressed", func(b *Button) {
			src := newFakeSource(15, 15)
			b.source = src
			src.press(pointer.ButtonPrimary)
			b.Update()
		}},
		{"disabled", func(b *Button) { b.SetEnabled(false) }},
		{"with-style-and-border", func(b *Button) {
			b.SetStyle(Style{
				BgIdle:      color.NRGBA{R: 10, G: 20, B: 30, A: 255},
				BgHover:     color.NRGBA{R: 30, G: 40, B: 50, A: 255},
				BgPressed:   color.NRGBA{R: 50, G: 60, B: 70, A: 255},
				BgDisabled:  color.NRGBA{R: 70, G: 70, B: 70, A: 255},
				Border:      color.NRGBA{A: 255},
				BorderWidth: 2,
				Padding:     4,
			})
		}},
	}

	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			src := newFakeSource(5, 5)
			btn := New(WithSource(src))
			btn.SetBounds(boundsFixture())
			st.setup(btn)
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Draw panicked for %q: %v", st.name, r)
				}
			}()
			btn.Draw(dst)
		})
	}

	// Zero-value Button{} Draw must be safe (no New, no SetBounds, no
	// SetEnabled). Bounds is the zero image.Rectangle (Min==Max → no pixels)
	// and Style{} is nil colors — must not panic.
	t.Run("zero-value", func(t *testing.T) {
		var b Button
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Draw panicked on zero-value Button{}: %v", r)
			}
		}()
		b.Draw(dst)
	})
}

// TestButton_Accessors: getters/setters round-trip [AC-8]
//
// SPEC §2 accessors must reflect the values set by their mutators.
func TestButton_Accessors(t *testing.T) {
	src := newFakeSource(15, 15)
	f := func() {}
	btn := New(WithSource(src))
	btn.SetBounds(boundsFixture())
	btn.SetOnClick(f)

	if got := btn.Bounds(); got != boundsFixture() {
		t.Fatalf("Bounds() = %v, want %v", got, boundsFixture())
	}
	if btn.Source() != pointer.Source(src) {
		t.Fatalf("Source() = %v, want the injected fake", btn.Source())
	}
	if !btn.Enabled() {
		t.Fatal("Enabled() = false, want true on New")
	}

	r := image.Rect(0, 0, 40, 40)
	btn.SetBounds(r)
	if got := btn.Bounds(); got != r {
		t.Fatalf("after SetBounds: Bounds() = %v, want %v", got, r)
	}

	called := 0
	btn.SetOnClick(func() { called++ })
	if btn.OnClick == nil {
		t.Fatal("after SetOnClick: OnClick == nil")
	}
	btn.OnClick()
	if called != 1 {
		t.Fatalf("SetOnClick did not install a callable: called = %d", called)
	}

	btn.SetOnClick(nil)
	if btn.OnClick != nil {
		t.Fatal("after SetOnClick(nil): OnClick != nil")
	}

	s := Style{BorderWidth: 3, Padding: 5, Border: color.NRGBA{A: 255}}
	btn.SetStyle(s)
	if btn.Style.BorderWidth != 3 || btn.Style.Padding != 5 {
		t.Fatalf("after SetStyle: Style = %+v, want %+v", btn.Style, s)
	}

	btn.SetEnabled(false)
	if btn.Enabled() {
		t.Fatal("after SetEnabled(false): Enabled() = true")
	}
}

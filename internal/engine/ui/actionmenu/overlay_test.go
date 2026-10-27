package actionmenu

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// stubKeys returns a keyJustPressed func that reports true only for the keys
// passed in (one-shot). It allows simulating a single frame of input.
func stubKeys(keys ...ebiten.Key) func(ebiten.Key) bool {
	set := make(map[ebiten.Key]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	return func(k ebiten.Key) bool {
		return set[k]
	}
}

// stubMenu is a fixed two-row menu recording interactions.
type stubMenu struct {
	runs    []int
	adjusts []int
	fixed   bool
}

func (m *stubMenu) Title() string     { return "--- TEST ---" }
func (m *stubMenu) EmptyNote() string { return "empty" }
func (m *stubMenu) Actions() []Action {
	adjRow := Action{
		Text:   func() string { return "adjustable" },
		Adjust: func(d int) { m.adjusts = append(m.adjusts, d) },
		Run:    func() { m.runs = append(m.runs, 0) },
	}
	fixedRow := Action{
		Text: func() string { return "fixed" },
		Run:  func() { m.runs = append(m.runs, 1) },
	}
	if m.fixed {
		return []Action{fixedRow}
	}
	return []Action{adjRow, fixedRow}
}

type emptyMenu struct{}

func (m *emptyMenu) Title() string     { return "--- TEST ---" }
func (m *emptyMenu) EmptyNote() string { return "empty" }
func (m *emptyMenu) Actions() []Action { return nil }

func newTestOverlay(m Menu) (*Overlay, *stubMenu) {
	sm, _ := m.(*stubMenu)
	o := New(func() Menu { return m }, ebiten.KeyF7)
	o.Open()
	o.keyJustPressed = stubKeys()
	return o, sm
}

func TestActionMenuOverlay(t *testing.T) {
	t.Run("Update returns false when closed", func(t *testing.T) {
		o := New(func() Menu { return &emptyMenu{} }, ebiten.KeyF7)
		o.keyJustPressed = stubKeys()
		if got := o.Update(); got != false {
			t.Fatalf("Update() = %v, want false when closed", got)
		}
	})

	t.Run("close key closes the overlay", func(t *testing.T) {
		o, _ := newTestOverlay(&stubMenu{})
		o.keyJustPressed = stubKeys(ebiten.KeyF7)
		if got := o.Update(); got != false {
			t.Fatalf("Update() = %v, want false after close key", got)
		}
		if o.IsOpen() {
			t.Fatalf("IsOpen() = true after close key, want false")
		}
	})

	t.Run("Escape closes the overlay", func(t *testing.T) {
		o, _ := newTestOverlay(&stubMenu{})
		o.keyJustPressed = stubKeys(ebiten.KeyEscape)
		if got := o.Update(); got != false {
			t.Fatalf("Update() = %v, want false after Escape", got)
		}
	})

	t.Run("Up and Down wrap", func(t *testing.T) {
		o, _ := newTestOverlay(&stubMenu{})
		o.cursor = 0
		o.keyJustPressed = stubKeys(ebiten.KeyArrowUp)
		o.Update()
		if o.cursor != 1 {
			t.Fatalf("cursor = %d, want 1 (Up wraps)", o.cursor)
		}
		o.keyJustPressed = stubKeys(ebiten.KeyArrowDown)
		o.Update()
		if o.cursor != 0 {
			t.Fatalf("cursor = %d, want 0 (Down wraps)", o.cursor)
		}
	})

	t.Run("Left and Right call Adjust with delta", func(t *testing.T) {
		o, sm := newTestOverlay(&stubMenu{})
		o.cursor = 0
		o.keyJustPressed = stubKeys(ebiten.KeyArrowRight)
		o.Update()
		o.keyJustPressed = stubKeys(ebiten.KeyArrowLeft)
		o.Update()
		if len(sm.adjusts) != 2 || sm.adjusts[0] != 1 || sm.adjusts[1] != -1 {
			t.Fatalf("adjusts = %v, want [1 -1]", sm.adjusts)
		}
	})

	t.Run("nil Adjust is safe", func(t *testing.T) {
		o, _ := newTestOverlay(&stubMenu{fixed: true})
		o.cursor = 0
		o.keyJustPressed = stubKeys(ebiten.KeyArrowRight)
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Update() panicked on nil Adjust: %v", r)
			}
		}()
		if got := o.Update(); got != true {
			t.Fatalf("Update() = %v, want true (overlay stays open)", got)
		}
	})

	t.Run("Enter runs row and closes", func(t *testing.T) {
		o, sm := newTestOverlay(&stubMenu{})
		o.cursor = 1
		o.keyJustPressed = stubKeys(ebiten.KeyEnter)
		if got := o.Update(); got != false {
			t.Fatalf("Update() = %v, want false after Enter", got)
		}
		if o.IsOpen() {
			t.Fatalf("IsOpen() = true after Enter, want false")
		}
		if len(sm.runs) != 1 || sm.runs[0] != 1 {
			t.Fatalf("runs = %v, want [1]", sm.runs)
		}
	})

	t.Run("empty menu stays open on Enter", func(t *testing.T) {
		o := New(func() Menu { return &emptyMenu{} }, ebiten.KeyF7)
		o.Open()
		o.keyJustPressed = stubKeys(ebiten.KeyEnter)
		if got := o.Update(); got != true {
			t.Fatalf("Update() = %v, want true (nothing to run)", got)
		}
		if !o.IsOpen() {
			t.Fatalf("IsOpen() = false, want true (overlay stays open)")
		}
	})

	t.Run("nil menu Update is safe", func(t *testing.T) {
		o := New(func() Menu { return nil }, ebiten.KeyF7)
		o.Open()
		o.keyJustPressed = stubKeys(ebiten.KeyArrowDown)
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Update() panicked on nil menu: %v", r)
			}
		}()
		if got := o.Update(); got != true {
			t.Fatalf("Update() = %v, want true", got)
		}
	})

	t.Run("Draw smoke with rows, empty and nil menu", func(t *testing.T) {
		screen := ebiten.NewImage(64, 64)
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Draw() panicked: %v", r)
			}
		}()
		o, _ := newTestOverlay(&stubMenu{})
		o.Draw(screen)
		oe := New(func() Menu { return &emptyMenu{} }, ebiten.KeyF7)
		oe.Open()
		oe.Draw(screen)
		on := New(func() Menu { return nil }, ebiten.KeyF7)
		on.Open()
		on.Draw(screen)
	})
}

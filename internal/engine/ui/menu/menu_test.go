package menu

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/input"
)

// withCommands stubs input.CommandsReader for the duration of fn.
func withCommands(t *testing.T, cmds input.PlayerCommands, fn func()) {
	t.Helper()
	old := input.CommandsReader
	t.Cleanup(func() { input.CommandsReader = old })
	input.CommandsReader = func() input.PlayerCommands { return cmds }
	fn()
}

// TestMenu_OnAdjust_FiresOnlyOnEdge verifies left/right invokes the selected
// item's OnAdjust with the right delta, only on the press edge.
func TestMenu_OnAdjust_FiresOnlyOnEdge(t *testing.T) {
	var deltas []int
	m := NewMenu()
	m.SetVisible(true)
	m.AddItem("item", nil)
	m.SetItemAdjust(0, func(delta int) { deltas = append(deltas, delta) })

	press := func(left, right bool) {
		withCommands(t, input.PlayerCommands{Left: left, Right: right}, func() { m.Update() })
	}

	// Right press fires +1; holding fires nothing more.
	press(false, true)
	press(false, true)
	if len(deltas) != 1 || deltas[0] != 1 {
		t.Fatalf("deltas = %v, want [+1]", deltas)
	}

	// Release then left press fires -1.
	press(false, false)
	press(true, false)
	if len(deltas) != 2 || deltas[1] != -1 {
		t.Fatalf("deltas = %v, want [+1, -1]", deltas)
	}
}

// TestMenu_OnAdjust_NilHandlerIgnored verifies menus without adjust handlers
// are unaffected by left/right input (no panic, selection unchanged).
func TestMenu_OnAdjust_NilHandlerIgnored(t *testing.T) {
	m := NewMenu()
	m.SetVisible(true)
	m.AddItem("a", nil)
	m.AddItem("b", nil)

	withCommands(t, input.PlayerCommands{Left: true, Right: true}, func() { m.Update() })

	if m.SelectedIndex() != 0 {
		t.Errorf("SelectedIndex = %d, want 0 (left/right never navigates)", m.SelectedIndex())
	}
}

// TestMenu_OnAdjust_UnselectedItemSkipped verifies adjusting only applies to
// the selected item.
func TestMenu_OnAdjust_UnselectedItemSkipped(t *testing.T) {
	var adjusted []int
	m := NewMenu()
	m.SetVisible(true)
	m.AddItem("a", nil)
	m.AddItem("b", nil)
	m.SetItemAdjust(0, func(delta int) { adjusted = append(adjusted, delta) })
	m.SetItemAdjust(1, func(delta int) { adjusted = append(adjusted, delta) })

	withCommands(t, input.PlayerCommands{Down: true}, func() { m.Update() })
	withCommands(t, input.PlayerCommands{Right: true}, func() { m.Update() })

	if len(adjusted) != 1 || adjusted[0] != 1 {
		t.Fatalf("adjusted = %v, want only item 1 adjusted with +1", adjusted)
	}
}

// TestMenu_SetItemAdjust_OutOfRange verifies the setter is a safe no-op for
// invalid indexes.
func TestMenu_SetItemAdjust_OutOfRange(t *testing.T) {
	m := NewMenu()
	m.AddItem("a", nil)

	m.SetItemAdjust(-1, func(int) {})
	m.SetItemAdjust(5, func(int) {})

	if m.items[0].OnAdjust != nil {
		t.Error("out-of-range SetItemAdjust must not touch any item")
	}
}

// TestMenu_Select_InvokesCallback guards the existing select path so the
// adjust refactor cannot silently break it.
func TestMenu_Select_InvokesCallback(t *testing.T) {
	called := false
	m := NewMenu()
	m.SetVisible(true)
	m.AddItem("a", func() { called = true })

	withCommands(t, input.PlayerCommands{Confirm: true}, func() { m.Update() })

	if !called {
		t.Error("confirm did not invoke the item callback")
	}
}

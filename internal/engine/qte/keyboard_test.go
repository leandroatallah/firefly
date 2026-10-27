package qte

// Red-phase tests for SPEC §1.2 keyboard.go (AC-4): KeyboardSource delegates
// every poll through the swappable package-level func vars isKeyPressed /
// isKeyJustPressed — the only seam where ebiten/inpututil edges are reachable
// (SPEC §1.2). Tests override the vars per case and defer-restore, so no real
// Ebitengine input global is ever polled headlessly. Triples K-1..K-4.

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// swapKeyVars installs deterministic replacements for both keyboard seam
// func vars and restores the originals on cleanup.
func swapKeyVars(t *testing.T, pressed, justPressed func(ebiten.Key) bool) {
	t.Helper()
	origP := isKeyPressed
	origJ := isKeyJustPressed
	isKeyPressed = pressed
	isKeyJustPressed = justPressed
	t.Cleanup(func() {
		isKeyPressed = origP
		isKeyJustPressed = origJ
	})
}

// K-1 [AC-4]: with isKeyJustPressed swapped true, a bound slot reports the
// edge. KeyZ → SlotA via Keys map.
func TestKeyboardSourceJustPressedSwapped(t *testing.T) {
	swapKeyVars(t, func(ebiten.Key) bool { return false }, func(ebiten.Key) bool { return true })

	k := KeyboardSource{Keys: map[Slot]ebiten.Key{SlotA: ebiten.KeyZ}}
	if !k.JustPressed(SlotA) {
		t.Fatal("JustPressed(SlotA) = false, want true with Z edge")
	}
}

// K-2 [AC-4]: with isKeyPressed swapped false, the same binding reports not
// pressed.
func TestKeyboardSourcePressedSwapped(t *testing.T) {
	swapKeyVars(t, func(ebiten.Key) bool { return false }, func(ebiten.Key) bool { return false })

	k := KeyboardSource{Keys: map[Slot]ebiten.Key{SlotA: ebiten.KeyZ}}
	if k.Pressed(SlotA) {
		t.Fatal("Pressed(SlotA) = true, want false")
	}
}

// K-3 [AC-4 edge]: nil Keys map, unbound slot and unknown Slot all read
// safe-false — no panic (Behavioral Edge Case 1).
func TestKeyboardSourceUnboundNilKeysFalse(t *testing.T) {
	swapKeyVars(t, func(ebiten.Key) bool { return true }, func(ebiten.Key) bool { return true })

	t.Run("nil keys map", func(t *testing.T) {
		var k KeyboardSource // Keys == nil
		if k.Pressed(SlotA) {
			t.Fatal("Pressed(SlotA) = true on nil map, want false")
		}
		if k.JustPressed(SlotA) {
			t.Fatal("JustPressed(SlotA) = true on nil map, want false")
		}
	})

	t.Run("unbound slot", func(t *testing.T) {
		k := KeyboardSource{Keys: map[Slot]ebiten.Key{SlotA: ebiten.KeyZ}}
		if k.Pressed(SlotB) {
			t.Fatal("Pressed(SlotB) = true, want false (unbound)")
		}
		if k.JustPressed(SlotB) {
			t.Fatal("JustPressed(SlotB) = true, want false (unbound)")
		}
	})

	t.Run("unknown slot", func(t *testing.T) {
		k := KeyboardSource{Keys: map[Slot]ebiten.Key{SlotA: ebiten.KeyZ}}
		if k.Pressed(Slot(99)) {
			t.Fatal("Pressed(Slot(99)) = true, want false")
		}
		if k.JustPressed(Slot(99)) {
			t.Fatal("JustPressed(Slot(99)) = true, want false")
		}
	})
}

// K-4 [AC-4]: adapter delegation is read-only — two same-tick calls with a
// stable swapped var return identical values (no internal state mutation).
func TestKeyboardSourceSameTickIdempotent(t *testing.T) {
	swapKeyVars(t, func(ebiten.Key) bool { return false }, func(k ebiten.Key) bool {
		return k == ebiten.KeyZ
	})

	k := KeyboardSource{Keys: map[Slot]ebiten.Key{SlotA: ebiten.KeyZ}}
	first := k.JustPressed(SlotA)
	second := k.JustPressed(SlotA)
	if first != second {
		t.Fatalf("same-tick JustPressed diverged: %v then %v", first, second)
	}
	if !first {
		t.Fatal("JustPressed(SlotA) = false, want true for Z edge")
	}
}

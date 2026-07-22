// Package pointer provides a reusable, unit-testable pointer (mouse) input
// abstraction for UI mechanics such as drag-and-drop and buttons.
//
// Consumers depend on the Source interface rather than touching Ebitengine
// globals directly. MouseSource is the package default and delegates every
// call to swappable package-level function vars (mirrors the existing
// input.isKeyPressed idiom), so tests can drive it without ebiten.RunGame.
package pointer

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// Button enumerates the pointer buttons exposed by this package.
type Button int

const (
	// ButtonPrimary maps to ebiten.MouseButtonLeft.
	ButtonPrimary Button = iota
	// ButtonSecondary maps to ebiten.MouseButtonRight.
	ButtonSecondary
)

// ebitenMouseButton maps a Button to its underlying ebiten.MouseButton.
// Unknown values safe-default to MouseButtonLeft so a stray enum value can
// never crash the input layer.
func (b Button) ebitenMouseButton() ebiten.MouseButton {
	switch b {
	case ButtonPrimary:
		return ebiten.MouseButtonLeft
	case ButtonSecondary:
		return ebiten.MouseButtonRight
	default:
		return ebiten.MouseButtonLeft
	}
}

// Source is the pointer input boundary consumed by drag controllers, button
// widgets and other UI mechanics. Implementations must be pure: methods must
// not mutate the receiver and every call must re-read the underlying input
// state (no caching).
type Source interface {
	Position() (x, y int)
	IsButtonPressed(Button) bool
	IsButtonJustPressed(Button) bool
	IsButtonJustReleased(Button) bool
}

// MouseSource is the zero-value, stateless Source backed by Ebitengine
// globals. All Ebitengine access goes through the swappable vars below so
// tests can inject deterministic values without ebiten.RunGame.
type MouseSource struct{}

func (MouseSource) Position() (int, int) { return cursorPosition() }

func (MouseSource) IsButtonPressed(b Button) bool {
	return isMouseButtonPressed(b.ebitenMouseButton())
}

func (MouseSource) IsButtonJustPressed(b Button) bool {
	return isMouseButtonJustPressed(b.ebitenMouseButton())
}

func (MouseSource) IsButtonJustReleased(b Button) bool {
	return isMouseButtonJustReleased(b.ebitenMouseButton())
}

// Swappable function vars: the only testable seam for MouseSource. Tests
// override these per-test and defer-restore (see SPEC §3).
//
//nolint:gochecknoglobals
var (
	cursorPosition            = ebiten.CursorPosition
	isMouseButtonPressed      = ebiten.IsMouseButtonPressed
	isMouseButtonJustPressed  = inpututil.IsMouseButtonJustPressed
	isMouseButtonJustReleased = inpututil.IsMouseButtonJustReleased
)

// Package-level source state. current is never nil; previous is the LIFO
// stack used by SetSource/RestoreSource so that nested scopes (test helpers,
// modal UI, cutscenes) can each override the pointer source and restore the
// previous one in the correct order. Single-threaded game loop assumed
// (matches the rest of the engine), so no mutex guards these.
//
//nolint:gochecknoglobals
var (
	current  Source = MouseSource{}
	previous []Source
)

// Current returns the active pointer Source. It never returns nil; the
// package default is MouseSource.
func Current() Source { return current }

// SetSource pushes the current source onto a restore stack and installs s
// as the new active source. Panics if s is nil.
func SetSource(s Source) {
	if s == nil {
		panic("pointer: SetSource(nil)")
	}
	previous = append(previous, current)
	current = s
}

// RestoreSource pops the most recent SetSource. If there was no prior
// SetSource it restores the package default (MouseSource). It never panics
// and never leaves Current() nil.
func RestoreSource() {
	if len(previous) == 0 {
		current = MouseSource{}
		return
	}
	n := len(previous) - 1
	current = previous[n]
	previous = previous[:n]
}

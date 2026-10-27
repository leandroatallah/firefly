// Package qte provides the QTE (quick-time event) foundation: a slot-based
// input seam, bounded meters with threshold events, timing/quality judgement,
// and deterministic frame-budget travel interpolation.
package qte

import "fmt"

// Slot identifies a QTE input binding. Eight slots (A..H) cover keyboard keys
// and mouse buttons/clicks; the zero value SlotA is valid.
type Slot int

const (
	SlotA Slot = iota
	SlotB
	SlotC
	SlotD
	SlotE
	SlotF
	SlotG
	SlotH
	SlotCount
)

// Valid reports whether s is a real slot in [SlotA, SlotCount).
func (s Slot) Valid() bool { return s >= SlotA && s < SlotCount }

//nolint:gochecknoglobals
var slotNames = [...]string{"A", "B", "C", "D", "E", "F", "G", "H"}

// String returns the slot letter ("A".."H"); out-of-range slots format as
// "Slot(N)".
func (s Slot) String() string {
	if s.Valid() {
		return slotNames[s]
	}
	return fmt.Sprintf("Slot(%d)", int(s))
}

// Source is the QTE input boundary. Implementations must be pure: methods
// must not mutate the receiver and every call must re-read the underlying
// input state (no caching).
type Source interface {
	Pressed(Slot) bool
	JustPressed(Slot) bool
}

// Positioner is an optional extension for pointer-capable sources, reported
// through a type assertion by consumers that need cursor coordinates.
type Positioner interface {
	Position() (x, y int)
}

// Package-level source state. current is never nil; previous is the LIFO
// stack used by SetSource/RestoreSource so nested scopes can override the
// QTE source and restore the previous one in the correct order.
//
//nolint:gochecknoglobals
var (
	current  Source = KeyboardSource{}
	previous []Source
)

// Current returns the active QTE Source. It never returns nil; the package
// default is a zero KeyboardSource (all slots false).
func Current() Source { return current }

// SetSource pushes the current source onto a restore stack and installs s as
// the new active source. Panics if s is nil.
func SetSource(s Source) {
	if s == nil {
		panic("qte: SetSource(nil)")
	}
	previous = append(previous, current)
	current = s
}

// RestoreSource pops the most recent SetSource. If there was no prior
// SetSource it restores the package default (KeyboardSource). It never
// panics and never leaves Current() nil.
func RestoreSource() {
	if len(previous) == 0 {
		current = KeyboardSource{}
		return
	}
	n := len(previous) - 1
	current = previous[n]
	previous = previous[:n]
}

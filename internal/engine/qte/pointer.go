package qte

import (
	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// PointerBinding maps QTE slots to pointer buttons. Held slots report both
// Pressed and the JustPressed edge; Click slots are momentary (JustPressed
// only). Nil maps leave every slot unbound.
type PointerBinding struct {
	Held  map[Slot]pointer.Button
	Click map[Slot]pointer.Button
}

// PointerSource adapts a pointer.Source into QTE slots. A nil Src delegates
// to pointer.Current() at call time.
type PointerSource struct {
	Src  pointer.Source
	Bind PointerBinding
}

func (p PointerSource) source() pointer.Source {
	if p.Src != nil {
		return p.Src
	}
	return pointer.Current()
}

// Pressed reports held-button bindings only (Click slots never read held).
func (p PointerSource) Pressed(s Slot) bool {
	if !s.Valid() {
		return false
	}
	b, ok := p.Bind.Held[s]
	if !ok {
		return false
	}
	return p.source().IsButtonPressed(b)
}

// JustPressed reports Click bindings first, falling back to the Held edge.
func (p PointerSource) JustPressed(s Slot) bool {
	if !s.Valid() {
		return false
	}
	if b, ok := p.Bind.Click[s]; ok {
		return p.source().IsButtonJustPressed(b)
	}
	if b, ok := p.Bind.Held[s]; ok {
		return p.source().IsButtonJustPressed(b)
	}
	return false
}

// Position implements Positioner.
func (p PointerSource) Position() (int, int) { return p.source().Position() }

package qte

// compositeSource ORs several Sources into one slot view. It is a pointer
// type on purpose: interface values holding it stay comparable (tests compare
// Current() against an installed source), which a slice-backed value would
// break.
type compositeSource struct {
	sources []Source
}

// Pressed reports true when any child reports the slot held.
func (c *compositeSource) Pressed(s Slot) bool {
	for _, src := range c.sources {
		if src != nil && src.Pressed(s) {
			return true
		}
	}
	return false
}

// JustPressed reports true when any child reports the slot's press edge.
func (c *compositeSource) JustPressed(s Slot) bool {
	for _, src := range c.sources {
		if src != nil && src.JustPressed(s) {
			return true
		}
	}
	return false
}

// Position implements Positioner by delegating to the first child that
// implements it; (0,0) when none does.
func (c *compositeSource) Position() (int, int) {
	for _, src := range c.sources {
		if p, ok := src.(Positioner); ok {
			return p.Position()
		}
	}
	return 0, 0
}

// Compose ORs the given sources into a single Source: a slot reports an edge
// when any child does, so a training can accept two key maps (e.g. WASD and
// the arrow keys) or a keyboard plus a pointer. Nil children are dropped; a
// single remaining child is returned as-is (no wrapper allocation) and an
// empty list returns the zero KeyboardSource (every slot false, never nil).
func Compose(sources ...Source) Source {
	kept := make([]Source, 0, len(sources))
	for _, src := range sources {
		if src != nil {
			kept = append(kept, src)
		}
	}
	switch len(kept) {
	case 0:
		return KeyboardSource{}
	case 1:
		return kept[0]
	}
	return &compositeSource{sources: kept}
}

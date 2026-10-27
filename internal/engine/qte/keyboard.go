package qte

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// Swappable function vars: the only seam where Ebitengine/inpututil key edges
// are reachable. Controllers never call ebiten or inpututil directly.
//
//nolint:gochecknoglobals
var (
	isKeyPressed     = ebiten.IsKeyPressed
	isKeyJustPressed = inpututil.IsKeyJustPressed
)

// KeyboardSource maps QTE slots to Ebitengine keys. A nil Keys map, an
// unbound slot or an out-of-range slot all poll safe-false.
type KeyboardSource struct {
	Keys map[Slot]ebiten.Key
}

func (k KeyboardSource) key(s Slot) (ebiten.Key, bool) {
	if !s.Valid() {
		return 0, false
	}
	key, ok := k.Keys[s]
	return key, ok
}

// Pressed reports whether the key bound to s is currently held.
func (k KeyboardSource) Pressed(s Slot) bool {
	key, ok := k.key(s)
	if !ok {
		return false
	}
	return isKeyPressed(key)
}

// JustPressed reports whether the key bound to s was pressed this frame.
func (k KeyboardSource) JustPressed(s Slot) bool {
	key, ok := k.key(s)
	if !ok {
		return false
	}
	return isKeyJustPressed(key)
}

package dialogue

import "github.com/hajimehoshi/ebiten/v2"

// BackdropSlot identifies the deterministic screen slot used by a dialogue
// backdrop panel.
type BackdropSlot string

const (
	BackdropLeft       BackdropSlot = "left"
	BackdropCenter     BackdropSlot = "center"
	BackdropRight      BackdropSlot = "right"
	BackdropFullscreen BackdropSlot = "fullscreen"
)

// BackdropPanel describes one image panel requested by a sequence command.
type BackdropPanel struct {
	ImagePath  string
	Slot       BackdropSlot
	FadeFrames int
}

// BackdropHandle reports whether a requested panel has finished appearing.
type BackdropHandle interface {
	Done() bool
}

// BackdropManager owns the game-layer rendering and lifecycle of dialogue
// backdrop panels. The engine depends only on this contract.
type BackdropManager interface {
	Add(BackdropPanel) BackdropHandle
	Clear()
	Update()
	Draw(screen *ebiten.Image)
}

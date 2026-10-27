package screenutil

import (
	"image/color"

	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/hajimehoshi/ebiten/v2"
)

// flashTarget is the owner-local reusable flash target. It is invalidated
// when the viewport size changes and refilled before each reuse.
//
//nolint:gochecknoglobals
var (
	flashTarget *ebiten.Image
	flashW      int
	flashH      int
)

func DrawScreenFlash(screen *ebiten.Image) {
	cfg := config.Get()
	w, h := cfg.ScreenWidth, cfg.ScreenHeight
	if flashTarget == nil || flashW != w || flashH != h {
		flashTarget = ebiten.NewImage(w, h)
		flashW, flashH = w, h
	}
	flashTarget.Fill(color.RGBA{255, 255, 255, 255})
	screen.DrawImage(flashTarget, nil)
}

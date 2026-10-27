// Package overlayutil provides shared rendering helpers for in-game overlays.
package overlayutil

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Base holds the open/close state and reusable dimming target shared by overlays.
type Base struct {
	open     bool
	dimPanel *ebiten.Image
	dimW     int
	dimH     int
}

func (b *Base) Open()        { b.open = true }
func (b *Base) Close()       { b.open = false }
func (b *Base) IsOpen() bool { return b.open }

// DrawDimPanel draws the shared dimming layer, reallocating only when the
// viewport changes. The target is owned by the overlay, so unrelated overlays
// cannot invalidate one another's render resources.
func (b *Base) DrawDimPanel(screen *ebiten.Image) {
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	if b.dimPanel == nil || b.dimW != w || b.dimH != h {
		b.dimPanel = ebiten.NewImage(w, h)
		b.dimPanel.Fill(color.RGBA{0, 0, 0, 180})
		b.dimW, b.dimH = w, h
	}
	screen.DrawImage(b.dimPanel, nil)
}

// Close button geometry shared by dismissible overlays (browse card grids,
// pause menus): a small square pinned to the screen's top-right corner.
const (
	CloseSize = 12
	ClosePad  = 2
)

// CloseRect returns the dismiss-button rectangle for a screen of width w:
// a CloseSize square inset ClosePad from the top-right corner.
func CloseRect(w int) image.Rectangle {
	return image.Rect(w-ClosePad-CloseSize, ClosePad, w-ClosePad, ClosePad+CloseSize)
}

// DrawText draws s at (x, y) on screen using face and c.
func DrawText(screen *ebiten.Image, face *text.GoTextFace, s string, x, y float64, c color.Color) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, s, face, op)
}

// ScrollOffset returns the y-translation needed so that cursorY stays
// visible inside [padTop, screenHeight-padBot]. When the list is shorter
// than the viewport the offset is always zero.
func ScrollOffset(cursorY, screenHeight, padTop, padBot float64) float64 {
	viewport := screenHeight - padTop - padBot
	if viewport <= 0 {
		return 0
	}
	if cursorY < padTop {
		return padTop - cursorY
	}
	if cursorY > screenHeight-padBot {
		return screenHeight - padBot - cursorY
	}
	return 0
}

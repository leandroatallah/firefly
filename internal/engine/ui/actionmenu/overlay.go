// Package actionmenu provides a generic selectable-action overlay building
// block: a vertical list where each row shows dynamic text, optionally
// adjusts an argument with Left/Right, and runs on Enter (closing after).
// Game layers supply the Menu; the engine only renders it and routes input.
package actionmenu

import (
	"image/color"

	"github.com/boilerplate/ebiten-template/internal/engine/ui/overlayutil"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Action is one overlay row. Text renders the label; Adjust mutates the
// row's argument (nil = fixed row); Run executes the action.
type Action struct {
	Text   func() string
	Adjust func(delta int)
	Run    func()
}

// Menu supplies the overlay content. Actions returning nil/empty renders
// EmptyNote instead of the list.
type Menu interface {
	Title() string
	EmptyNote() string
	Actions() []Action
}

// Overlay is the generic action-menu overlay.
type Overlay struct {
	overlayutil.Base
	cursor         int
	scroll         float64
	face           *text.GoTextFace
	keyJustPressed func(ebiten.Key) bool
	closeKey       ebiten.Key
	source         func() Menu
}

// New creates an Overlay. source fetches the current menu (nil = none);
// closeKey toggles the overlay closed alongside Escape.
func New(source func() Menu, closeKey ebiten.Key) *Overlay {
	return &Overlay{
		keyJustPressed: func(k ebiten.Key) bool { return inpututil.IsKeyJustPressed(k) },
		closeKey:       closeKey,
		source:         source,
	}
}

// SetFont sets the font face used for drawing.
func (o *Overlay) SetFont(f *text.GoTextFace) { o.face = f }

// Open makes the overlay visible.
func (o *Overlay) Open() { o.Base.Open() }

// Close hides the overlay.
func (o *Overlay) Close() { o.Base.Close() }

// IsOpen reports whether the overlay is currently visible.
func (o *Overlay) IsOpen() bool { return o.Base.IsOpen() }

// Cursor exposes the selected row for tests.
func (o *Overlay) Cursor() int { return o.cursor }

// actions snapshots the current menu rows (nil when no menu).
func (o *Overlay) actions() []Action {
	m := o.source()
	if m == nil {
		return nil
	}
	return m.Actions()
}

// Update handles input. Returns true while the overlay is open.
func (o *Overlay) Update() bool {
	if !o.IsOpen() {
		return false
	}

	acts := o.actions()
	n := len(acts)

	if n > 0 {
		if o.keyJustPressed(ebiten.KeyArrowUp) {
			o.cursor = (o.cursor - 1 + n) % n
		}
		if o.keyJustPressed(ebiten.KeyArrowDown) {
			o.cursor = (o.cursor + 1) % n
		}
		if o.keyJustPressed(ebiten.KeyArrowLeft) {
			if adj := acts[o.cursor].Adjust; adj != nil {
				adj(-1)
			}
		}
		if o.keyJustPressed(ebiten.KeyArrowRight) {
			if adj := acts[o.cursor].Adjust; adj != nil {
				adj(1)
			}
		}
		if o.keyJustPressed(ebiten.KeyEnter) {
			acts[o.cursor].Run()
			o.Close()
			return false
		}
	} else {
		o.cursor = 0
	}

	if o.keyJustPressed(o.closeKey) || o.keyJustPressed(ebiten.KeyEscape) {
		o.Close()
		return false
	}

	if o.cursor >= n {
		o.cursor = 0
	}

	return true
}

// Draw renders the overlay. No-op when closed.
func (o *Overlay) Draw(screen *ebiten.Image) {
	if !o.IsOpen() {
		return
	}

	o.DrawDimPanel(screen)

	if o.face == nil {
		return
	}

	m := o.source()
	if m == nil {
		return
	}

	const (
		xPad   = 10
		yStart = 14
		lineH  = 14
	)
	y := float64(yStart)
	overlayutil.DrawText(screen, o.face, m.Title(), xPad, y, color.RGBA{180, 180, 180, 255})
	y += lineH

	acts := m.Actions()
	if len(acts) == 0 {
		overlayutil.DrawText(screen, o.face, m.EmptyNote(), xPad, y, color.RGBA{255, 120, 120, 255})
		return
	}

	// Compute cursor y to drive scroll offset.
	cursorY := float64(yStart) + lineH + float64(o.cursor)*lineH + lineH/2
	h := float64(screen.Bounds().Dy())
	o.scroll = overlayutil.ScrollOffset(cursorY, h, yStart, lineH+4)

	for i, a := range acts {
		c := color.Color(color.White)
		if i == o.cursor {
			c = color.RGBA{255, 255, 0, 255}
		}
		overlayutil.DrawText(screen, o.face, a.Text(), xPad, y+o.scroll, c)
		y += lineH
	}

	y += 4
	overlayutil.DrawText(screen, o.face, "Up/Down select  Left/Right adjust  Enter run", xPad, y+o.scroll, color.RGBA{180, 180, 180, 255})
}

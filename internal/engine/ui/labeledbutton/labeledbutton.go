// Package labeledbutton provides a thin engine-layer wrapper that composes a
// *button.Button (story 077) with a centered text label drawn from a
// font.FontText.
//
// LabeledButton embeds *button.Button by pointer so every accessor and the
// Update state machine promote unchanged; only Draw is overridden to layer a
// centered text label on top of the button background. The wrapped Button
// stays font-free (AC-1 of story 077 intact): font loading and text layout
// are this wrapper's responsibility, never the leaf widget's.
//
// Single-threaded: no mutex.
package labeledbutton

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/boilerplate/ebiten-template/internal/engine/assets/font"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/button"
)

type Style struct {
	TextColorIdle, TextColorHover, TextColorPressed, TextColorDisabled color.Color
}

// LabeledButton is a Button plus a centered text label. The embedded
// *button.Button is caller-owned (New does not copy it) and may be nil: a
// zero-value LabeledButton (or one built via New(nil, …)) Draw-s to nothing
// without panic. Calling promoted Update/State/Bounds on a nil-embedded
// zero-value panics (Go nil deref) — that is caller misuse, not a Draw
// concern.
//
// Text, TextColor and FontSize are exported so an i18n label swap or a
// recolor can update the label between frames without reconstructing the
// widget.
type LabeledButton struct {
	*button.Button // pointer embed; nil → Draw no-ops (guards keep it safe)

	Font      *font.FontText
	Style     Style
	Text      string
	FontSize  float64
	TextColor color.Color
	lastState button.State
}

// New builds a LabeledButton wiring the caller-owned Button, font, text and
// font size verbatim. New does NOT defensive-copy b; the caller retains
// ownership. New(nil, …) is permitted — Draw no-ops on it (guard 2).
//
// TextColor is left nil (the font's default color applies unless the caller
// sets it). FontSize==0 is forwarded to font.FontText.Draw as-is; the engine
// layer applies no size guard.
func New(b *button.Button, f *font.FontText, text string, size float64) *LabeledButton {
	return &LabeledButton{
		Button:   b,
		Font:     f,
		Text:     text,
		FontSize: size,
	}
}

// Contains reports whether (px, py) lies inside the wrapped button's
// hit-rectangle. Nil-safe: a nil wrapper or a nil embedded Button never
// contains a point (mirrors Draw's nil guards).
func (lb *LabeledButton) Contains(px, py int) bool {
	if lb == nil || lb.Button == nil {
		return false
	}
	return lb.Button.Contains(px, py)
}

func (lb *LabeledButton) Update() {
	lb.Button.Update()

	if lb.TextColor == nil || lb.State() != lb.lastState {
		lb.lastState = lb.State()
		lb.updateTextColor()
	}
}

// Draw renders the background + border via the embedded Button, then draws
// the Text centered inside lb.Bounds() (honoring Style.Padding as an inset)
// using lb.Font at lb.FontSize with lb.TextColor. Draw does not mutate
// Button state.
//
// Defensive guards order:
//  1. dst == nil             — return (caller error absorbed)
//  2. lb.Button == nil       — return (zero-value / New(nil, …))
//  3. lb.Font == nil         — skip text (background already drawn)
//  4. lb.Text == ""          — skip text
//
// Font.source==nil is handled internally by font.FontText.Draw (no-op); no
// extra guard is needed. TextColor==nil leaves the op's ColorScale at
// identity so the font default color shows through.
func (lb *LabeledButton) Draw(dst *ebiten.Image) {
	if dst == nil {
		return
	}
	if lb.Button == nil {
		return
	}

	lb.Button.Draw(dst)
	if lb.Font == nil || lb.Text == "" {
		return
	}
	box := insetRect(lb.Bounds(), lb.Button.Style.Padding)
	op := textOpForRect(box, lb.TextColor)
	lb.Font.Draw(dst, lb.Text, lb.FontSize, op)
}

// bgForState returns the configured text color for the current state,
// or nil when none is set (caller applies a per-state default).
func (b *LabeledButton) textColorForState() color.Color {
	switch b.State() {
	case button.StateHover:
		return b.Style.TextColorHover
	case button.StatePressed:
		return b.Style.TextColorPressed
	case button.StateDisabled:
		return b.Style.TextColorDisabled
	default:
		return b.Style.TextColorIdle
	}
}

func (lb *LabeledButton) updateTextColor() {
	color := lb.textColorForState()
	if color == nil {
		color = defaultColor(lb.State())
	}
	lb.TextColor = color
}

// insetRect shrinks r by pad on all four edges, clamping pad per-axis so the
// box never inverts: each inset = min(pad, dim/2); the collapsed result is
// Empty() (a zero-height/width center line is valid). pad < 0 is treated as
// 0 — Padding is an unsigned inset, never an expand.
func insetRect(r image.Rectangle, pad int) image.Rectangle {
	if pad < 0 {
		pad = 0
	}
	px := pad
	if px > r.Dx()/2 {
		px = r.Dx() / 2
	}
	py := pad
	if py > r.Dy()/2 {
		py = r.Dy() / 2
	}
	return image.Rect(r.Min.X+px, r.Min.Y+py, r.Max.X-px, r.Max.Y-py)
}

// textOpForRect builds a centered text.DrawOptions anchored on r's geometric
// center. PrimaryAlign and SecondaryAlign are both AlignCenter and the GeoM
// is translated to (cx, cy). When c != nil the ColorScale is scaled with it;
// a nil c leaves the scale at identity so the font's default color shows.
//
// Pure: no I/O, no face, no image. Centering mirrors
// render/screenutil.DrawCenteredText (AlignCenter×2 + GeoM.Translate) but is
// parametrized on an arbitrary rect — no config import.
func textOpForRect(r image.Rectangle, c color.Color) *text.DrawOptions {
	op := &text.DrawOptions{LayoutOptions: text.LayoutOptions{
		PrimaryAlign:   text.AlignCenter,
		SecondaryAlign: text.AlignCenter,
	}}
	op.GeoM.Translate(float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+r.Dy()/2))
	if c != nil {
		op.ColorScale.ScaleWithColor(c)
	}
	return op
}

// defaultColor returns a sane non-nil fallback for a state whose Style color
// is unset, so Draw never operates on a nil color.Color.
func defaultColor(s button.State) color.Color {
	switch s {
	case button.StateHover:
		return color.NRGBA{R: 200, G: 200, B: 220, A: 255}
	case button.StatePressed:
		return color.NRGBA{R: 150, G: 150, B: 180, A: 255}
	case button.StateDisabled:
		return color.NRGBA{R: 90, G: 90, B: 90, A: 255}
	default:
		return color.NRGBA{R: 230, G: 230, B: 230, A: 255}
	}
}

// Package button provides a reusable pointer-driven button widget.
//
// Button drives a four-state machine (Idle, Hover, Pressed, Disabled) from a
// pointer.Source using an armed-press model: a press originating inside the
// bounds arms the widget; releasing inside while armed fires OnClick exactly
// once. Leaving the bounds while held disarms the widget (no click on
// subsequent release-inside), matching the conventions of the sibling drag
// package (story 076).
//
// The package mirrors drag conventions: rect half-open hit-test
// (point at Max edge is outside), pointer.Source injection with nil →
// pointer.Current() at call time, screen-pixel int coordinates,
// single-threaded (no mutex).
package button

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// State enumerates the visual/input states a Button can be in.
type State int

const (
	// StateIdle is the resting state: enabled, pointer not over the bounds.
	StateIdle State = iota
	// StateHover is enabled with the pointer over the bounds but not armed.
	StateHover
	// StatePressed is armed with the pointer held inside the bounds.
	StatePressed
	// StateDisabled ignores all pointer input.
	StateDisabled
)

// Style carries the per-state background colors, border and padding used by
// Draw. A zero-value Style is usable: Draw applies per-state defaults for nil
// colors and skips the border when BorderWidth <= 0 or Border is nil. Padding
// is a reserved surface for the game-layer text/icon wrapper and is not
// rendered by the engine Draw.
type Style struct {
	BgIdle, BgHover, BgPressed, BgDisabled color.Color
	Border                                 color.Color
	BorderWidth, Padding                   int
}

// Button is a concrete leaf UI widget driven by a pointer.Source. A
// zero-value Button{} requires either New or an explicit SetEnabled(true)
// before it is interactive (Go zero-value enabled==false); see NOTES §3.
//
// Single-threaded: no mutex.
type Button struct {
	Rect     image.Rectangle // hit-rect; access via Bounds()/SetBounds() — SPEC §1 names the field Bounds, but a same-name field+method is illegal in Go, so it is renamed Rect (private accessor preserved).
	Style    Style
	OnClick  func()
	onUpdate func()

	source      pointer.Source // nil → pointer.Current() at call time
	state       State          // zero value == StateIdle
	armed       bool           // set on just-pressed-inside, cleared on leave/release/disable
	enabled     bool           // explicit; zero-value false until New/SetEnabled(true)
	pressedHere bool           // true if the current press originated inside; resolves release-inside Hover vs Idle
}

// Option configures a Button at construction time.
type Option func(*Button)

// WithSource installs an explicit pointer.Source on the button.
// Panics if s == nil.
func WithSource(s pointer.Source) Option {
	if s == nil {
		panic("button: WithSource(nil)")
	}
	return func(b *Button) {
		b.source = s
	}
}

// New builds a Button applying the given options in order. New sets
// enabled=true so the returned button is immediately interactive.
func New(opts ...Option) *Button {
	b := &Button{enabled: true}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// State returns the current button state.
func (b *Button) State() State { return b.state }

// Bounds returns the on-screen rectangle used for hit-testing (matches the
// exported Bounds field — half-open: a point at Max.X/Max.Y is outside).
func (b *Button) Bounds() image.Rectangle { return b.Rect }

// SetBounds updates the hit-rectangle.
func (b *Button) SetBounds(r image.Rectangle) { b.Rect = r }

// Contains reports whether (px, py) lies inside the button's hit-rectangle
// (half-open: a point at Max.X/Max.Y is outside). Nil-safe: a nil button
// never contains a point. Enabled state is ignored — callers decide whether
// a disabled button still suppresses the click (e.g. click-to-move guards
// check Enabled separately).
func (b *Button) Contains(px, py int) bool {
	if b == nil {
		return false
	}
	return pointInRect(px, py, b.Rect)
}

// SetOnClick installs the click callback. f may be nil.
func (b *Button) SetOnClick(f func()) { b.OnClick = f }

// SetStyle updates the visual Style.
func (b *Button) SetStyle(s Style) { b.Style = s }

// Enabled reports whether the button is interactive.
func (b *Button) Enabled() bool { return b.enabled }

// SetEnabled toggles interactivity. Disabling clears armed and snaps the
// state to StateDisabled; enabling sets the state to StateIdle (the next
// Update recomputes Hover — SetEnabled must not read the pointer).
func (b *Button) SetEnabled(on bool) {
	b.enabled = on
	if !on {
		b.armed = false
		b.pressedHere = false
		b.state = StateDisabled
		return
	}
	b.state = StateIdle
	// armed stays as-is (only disable clears it); typically false here.
}

// Source returns the installed pointer.Source (may be nil for a zero-value
// button; Update resolves to pointer.Current() at call time).
func (b *Button) Source() pointer.Source { return b.source }

// Update advances the button state machine one tick. Call once per game
// frame.
//
// Release path (AC-7) takes precedence over press (mirrors drag 076). The
// armed-press model arms on the just-pressed-inside edge; leaving the bounds
// while held disarms (clears armed) so a subsequent release-inside does not
// fire. pressedHere tracks whether the press originated inside, which lets a
// disarmed release-inside still land in Hover (the press belonged to this
// widget) while a press-originated-outside release-inside lands in Idle.
func (b *Button) Update() {
	if b.onUpdate != nil {
		b.onUpdate()
	}

	if !b.enabled {
		return
	}
	src := b.source
	if src == nil {
		src = pointer.Current()
	}
	x, y := src.Position()
	inside := pointInRect(x, y, b.Rect)
	held := src.IsButtonPressed(pointer.ButtonPrimary)
	justP := src.IsButtonJustPressed(pointer.ButtonPrimary)
	justR := src.IsButtonJustReleased(pointer.ButtonPrimary)

	// RELEASE PATH (armed) — precedence over press.
	if b.armed && justR {
		b.armed = false
		b.pressedHere = false
		if inside {
			if b.OnClick != nil {
				b.OnClick()
			}
			b.state = StateHover
		} else {
			b.state = StateIdle
		}
		return
	}

	// PRESS PATH: arm only on press-inside. Track press origin so the
	// not-armed release branch can distinguish a disarmed-this-button press
	// (release lands Hover) from a press-originated-outside (release lands
	// Idle).
	if justP && held {
		if inside {
			b.armed = true
			b.pressedHere = true
			b.state = StatePressed
			return
		}
		b.pressedHere = false
		// fall through to the held/hover body
	}

	// ARMED BODY — mid-press while held or stranded (held false without justR).
	if b.armed {
		if held {
			if !inside {
				// Disarm on leave: clear armed so re-enter shows Hover and
				// release-inside cannot fire. pressedHere stays true so a
				// subsequent release-inside still lands in Hover.
				b.armed = false
				b.state = StateIdle
			} else {
				b.state = StatePressed
			}
			return
		}
		// Edge: armed but not held and no justR this tick — treat as release.
		b.armed = false
		b.pressedHere = false
		if inside {
			b.state = StateHover
		} else {
			b.state = StateIdle
		}
		return
	}

	// NOT-ARMED RELEASE — distinguish press-originated-outside (Idle) from
	// disarmed-this-button press (Hover) per AC-6 edge cases.
	if justR {
		wasHere := b.pressedHere
		b.pressedHere = false
		if inside && wasHere {
			b.state = StateHover
		} else {
			b.state = StateIdle
		}
		return
	}

	// HELD / HOVER BODY (not armed).
	if held && inside && !justP {
		b.state = StateHover
		return
	}
	if inside {
		b.state = StateHover
		return
	}
	b.state = StateIdle
}

// pointInRect reports whether (x, y) lies inside the half-open rect r
// (Max edges excluded), matching image.Rectangle.Contains semantics and the
// drag package pointInRect.
func pointInRect(x, y int, r image.Rectangle) bool {
	return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}

// Draw renders the button background and border to dst without mutating any
// button state. Safe on a zero-value Button{} (Bounds == zero image.Rectangle
// ⇒ no pixels, Style{} ⇒ per-state defaults applied).
func (b *Button) Draw(dst *ebiten.Image) {
	if dst == nil {
		return
	}
	bg := b.bgForState()
	if bg == nil {
		bg = defaultColor(b.state)
	}
	fillRect(dst, b.Rect, bg)

	s := b.Style
	if s.BorderWidth > 0 && s.Border != nil {
		strokeRect(dst, b.Rect, s.Border, s.BorderWidth)
	}
}

// bgForState returns the configured background color for the current state,
// or nil when none is set (caller applies a per-state default).
func (b *Button) bgForState() color.Color {
	switch b.state {
	case StateHover:
		return b.Style.BgHover
	case StatePressed:
		return b.Style.BgPressed
	case StateDisabled:
		return b.Style.BgDisabled
	default:
		return b.Style.BgIdle
	}
}

func (b *Button) SetOnUpdate(fn func()) {
	b.onUpdate = fn
}

// defaultColor returns a sane non-nil fallback for a state whose Style color
// is unset, so Draw never operates on a nil color.Color.
func defaultColor(s State) color.Color {
	switch s {
	case StateHover:
		return color.NRGBA{R: 200, G: 200, B: 220, A: 255}
	case StatePressed:
		return color.NRGBA{R: 150, G: 150, B: 180, A: 255}
	case StateDisabled:
		return color.NRGBA{R: 90, G: 90, B: 90, A: 255}
	default:
		return color.NRGBA{R: 230, G: 230, B: 230, A: 255}
	}
}

// fillRect fills r (half-open) on dst with c using only ebiten's software
// vector draw path — headless-constructible, no GPU/RunGame required.
func fillRect(dst *ebiten.Image, r image.Rectangle, c color.Color) {
	if r.Empty() || c == nil {
		return
	}
	vector.FillRect(
		dst,
		float32(r.Min.X),
		float32(r.Min.Y),
		float32(r.Dx()),
		float32(r.Dy()),
		c,
		false,
	)
}

// strokeRect strokes r's four edges with width w and color c by filling four
// border rectangles (inset-outset so the border sits astride the edge).
func strokeRect(dst *ebiten.Image, r image.Rectangle, c color.Color, w int) {
	if r.Empty() || c == nil || w <= 0 {
		return
	}
	// Treat width as extending inward from the edge so the overall button
	// footprint stays the same.
	x0, y0 := r.Min.X, r.Min.Y
	x1, y1 := r.Max.X, r.Max.Y
	// Top + bottom spans (full width incl. the corners).
	fillRect(dst, image.Rect(x0, y0, x1, y0+w), c)
	fillRect(dst, image.Rect(x0, y1-w, x1, y1), c)
	// Left + right spans (only the remaining vertical band to avoid
	// double-painting the shared corner pixels).
	fillRect(dst, image.Rect(x0, y0+w, x0+w, y1-w), c)
	fillRect(dst, image.Rect(x1-w, y0+w, x1, y1-w), c)
}

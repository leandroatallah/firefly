// Package tooltip provides a reusable tooltip widget that frames arbitrary
// Content.
//
// Tooltip supports two trigger modes: manual (Show/Hide pin visibility and
// pause hover sampling) and hover-bound (registered Targets are hit-tested
// front-to-back each Update — highest index = topmost — and TooltipContent is
// fetched lazily on owner transition only, never cached, never re-fetched on
// same-owner ticks). Two position modes: PositionFixed (top-left == position)
// and PositionFollow (top-left == pointer + position offset, pointer re-read
// on every resolve so the tooltip tracks the mouse).
//
// The tooltip rect itself is NOT a Target (anti-flicker): pointer ticks
// inside it do not replace the hover owner; content interactivity is additive
// — the owner keeps its own hover state and the content reads the shared
// pointer.Source itself.
//
// The package mirrors button/drag conventions: rect half-open hit-test (a
// point at Max.X/Max.Y is outside), pointer.Source injection with nil →
// pointer.Current() at call time, screen-pixel int coordinates,
// single-threaded (no mutex).
package tooltip

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
)

// defaultBgColor returns the fallback background when Style.Bg is nil.
func defaultBgColor() color.Color {
	return color.NRGBA{R: 40, G: 40, B: 48, A: 255}
}

// PositionMode selects how the tooltip rect position is resolved.
type PositionMode int

const (
	// PositionFixed places the tooltip top-left at the configured position.
	PositionFixed PositionMode = iota
	// PositionFollow places the tooltip top-left at pointerPos + position
	// (position acts as an offset from the pointer, re-read each resolve).
	PositionFollow
)

// Content is arbitrary renderable/interactive payload the Tooltip frames.
// Mirrors the engine Button convention: Update/Draw are parameterless; bounds
// are owned via SetBounds. The engine ships NO concrete impl — kit/game
// compose (the leaf Button satisfies it).
type Content interface {
	SetBounds(image.Rectangle)
	Draw(*ebiten.Image)
	Update()
}

// Target is a hover-triggerable region. TooltipContent is called LAZILY on
// each hover-enter (owner transition) and never cached, so a target may
// return fresh content; it may return nil for a frame-only tooltip. Targets
// must be comparable — RemoveTarget uses interface equality (==).
type Target interface {
	Bounds() image.Rectangle // half-open hit-rect
	TooltipContent() Content // may return nil → frame-only
}

// Style carries the tooltip frame visuals. A zero-value Style is usable:
// Draw applies defaultBg for a nil Bg and skips the border when BorderWidth
// <= 0 or Border is nil. Padding insets all sides to form the inner content
// rect; padding larger than half the size yields an empty inner rect (stdlib
// Inset semantics) — the frame still draws, content is skipped.
type Style struct {
	Bg, Border  color.Color
	BorderWidth int
	Padding     int
}

// Tooltip is a concrete leaf UI widget framing a Content payload, driven
// manually (Show/Hide) or by hover over registered Targets. Visibility is
// opt-in: New does not auto-show. A zero-value Tooltip{} is usable after an
// explicit SetSize (zero Size → empty rect → frame not drawn, no panic).
//
// Single-threaded: no mutex. Add/RemoveTarget must happen on the game loop
// thread.
type Tooltip struct {
	Size  image.Point // exported; tooltip rect = (x, y, x+Size.X, y+Size.Y)
	Style Style

	mode     PositionMode
	position image.Point // Fixed: top-left; Follow: offset from pointer
	source   pointer.Source
	targets  []Target
	visible  bool
	pinned   bool    // manual wins; skips hover sampling
	content  Content // nil allowed → frame-only Draw
	owner    Target  // nil when pinned-manual or not hovering
}

// Option configures a Tooltip at construction time.
type Option func(*Tooltip)

// WithSource installs an explicit pointer.Source on the tooltip.
// Panics if s == nil.
func WithSource(s pointer.Source) Option {
	if s == nil {
		panic("tooltip: WithSource(nil)")
	}
	return func(t *Tooltip) {
		t.source = s
	}
}

// New builds a Tooltip applying the given options in order. Visibility
// starts false — Show or a hover-enter enables it.
func New(opts ...Option) *Tooltip {
	t := &Tooltip{}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// SetSource replaces the pointer.Source (nil allowed → pointer.Current() at
// call time).
func (t *Tooltip) SetSource(s pointer.Source) { t.source = s }

// SetMode selects the position resolve mode.
func (t *Tooltip) SetMode(m PositionMode) { t.mode = m }

// SetPosition sets the fixed top-left (PositionFixed) or the pointer offset
// (PositionFollow).
func (t *Tooltip) SetPosition(p image.Point) { t.position = p }

// SetSize sets the tooltip rect dimensions.
func (t *Tooltip) SetSize(s image.Point) { t.Size = s }

// SetStyle updates the visual Style.
func (t *Tooltip) SetStyle(s Style) { t.Style = s }

// AddTarget appends a hover target; the highest index is topmost in
// hit-testing.
func (t *Tooltip) AddTarget(tg Target) { t.targets = append(t.targets, tg) }

// RemoveTarget removes the first target equal (==) to tg. Removing the
// current owner makes the next Update re-sample (hide if no other hit).
func (t *Tooltip) RemoveTarget(tg Target) {
	for i, candidate := range t.targets {
		if candidate == tg {
			t.targets = append(t.targets[:i], t.targets[i+1:]...)
			return
		}
	}
}

// Show pins the tooltip visible with the given content (nil allowed →
// frame-only). Manual wins: hover sampling is skipped until Hide.
func (t *Tooltip) Show(c Content) {
	t.visible = true
	t.pinned = true
	t.owner = nil
	t.content = c
}

// Hide clears the manual pin and content (idempotent); the next Update
// resumes hover sampling.
func (t *Tooltip) Hide() {
	t.visible = false
	t.pinned = false
	t.content = nil
	t.owner = nil
}

// Visible reports whether the tooltip is currently shown (manual or hover).
func (t *Tooltip) Visible() bool { return t.visible }

// Rect returns the tooltip's current outer frame rectangle in screen pixels.
// It returns the zero rectangle when the tooltip is nil or hidden, so
// hit-testing callers (e.g. click-to-move guards) naturally miss.
func (t *Tooltip) Rect() image.Rectangle {
	if t == nil || !t.visible {
		return image.Rectangle{}
	}
	rect, _ := t.resolveRect()
	return rect
}

// Update advances the tooltip one tick. Call once per game frame.
//
// When not pinned, the pointer is sampled against the registered targets
// front-to-back. TooltipContent is fetched only on owner transition
// (nil→target or targetA→targetB); same-owner ticks keep the existing
// content stable. Hover exit hides and clears owner/content.
//
// The content lifecycle (SetBounds + Update) runs each tick the tooltip is
// visible with non-nil content, regardless of pinned, so manual Show content
// still tracks the current (possibly Follow) position. An inner rect emptied
// by over-large padding skips content (frame only).
func (t *Tooltip) Update() {
	if !t.pinned {
		x, y := t.pointerPos()
		hit := hitTest(t.targets, x, y)
		if hit != nil {
			if hit != t.owner {
				t.content = hit.TooltipContent() // lazy fetch; may be nil
				t.owner = hit
			}
			t.visible = true
		} else {
			t.visible = false
			t.content = nil
			t.owner = nil
		}
	}
	if t.visible && t.content != nil {
		_, inner := t.resolveRect()
		if !inner.Empty() {
			t.content.SetBounds(inner)
			t.content.Update()
		}
	}
}

// Draw renders the frame (background + optional border) and the content to
// dst without mutating tooltip state. No-op when hidden or dst == nil.
// Content is drawn only when non-nil and the inner rect is non-empty.
//
// Note: SetBounds is forwarded again here (after Update's forwarding) so the
// content renders at the freshly resolved rect — a Content impl rebuilding
// geometry in SetBounds does so twice per frame.
func (t *Tooltip) Draw(dst *ebiten.Image) {
	if !t.visible || dst == nil {
		return
	}
	rect, inner := t.resolveRect()
	bg := t.Style.Bg
	if bg == nil {
		bg = defaultBgColor()
	}
	fillRect(dst, rect, bg)
	if t.Style.BorderWidth > 0 && t.Style.Border != nil {
		strokeRect(dst, rect, t.Style.Border, t.Style.BorderWidth)
	}
	if t.content != nil && !inner.Empty() {
		t.content.SetBounds(inner)
		t.content.Draw(dst)
	}
}

// pointerPos returns the active pointer position: the installed source, or
// pointer.Current() when none is set.
func (t *Tooltip) pointerPos() (int, int) {
	src := t.source
	if src == nil {
		src = pointer.Current()
	}
	return src.Position()
}

// resolveRect computes the tooltip rect and the padded inner content rect
// from the current position mode. PositionFollow re-reads the pointer here
// so both hover and pinned-visible content track the mouse (single rect
// source-of-truth for Update and Draw).
func (t *Tooltip) resolveRect() (rect, inner image.Rectangle) {
	x, y := t.position.X, t.position.Y
	if t.mode == PositionFollow {
		px, py := t.pointerPos()
		x, y = px+t.position.X, py+t.position.Y
	}
	rect = image.Rect(x, y, x+t.Size.X, y+t.Size.Y)
	inner = rect.Inset(t.Style.Padding)
	return
}

// hitTest returns the topmost target (highest index first) whose bounds
// contain (x, y), or nil when nothing is hit.
func hitTest(targets []Target, x, y int) Target {
	for i := len(targets) - 1; i >= 0; i-- {
		if pointInRect(x, y, targets[i].Bounds()) {
			return targets[i]
		}
	}
	return nil
}

// pointInRect reports whether (x, y) lies inside the half-open rect r
// (Max edges excluded), matching image.Rectangle.Contains semantics and the
// button/drag packages.
func pointInRect(x, y int, r image.Rectangle) bool {
	return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}

// fillRect fills r (half-open) on dst with c using only ebiten's software
// vector draw path — headless-constructible, no GPU/RunGame required.
// Duplicated from button.go; extracting to overlayutil is parked (NOTES).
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
// border rectangles (width extends inward so the tooltip footprint stays the
// same). Duplicated from button.go; extracting to overlayutil is parked.
func strokeRect(dst *ebiten.Image, r image.Rectangle, c color.Color, w int) {
	if r.Empty() || c == nil || w <= 0 {
		return
	}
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

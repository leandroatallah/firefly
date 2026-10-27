package qte

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// AlternatingConfig configures an Alternating controller. The nested Meter
// config keeps Meter normalization (Max clamp, thresholds, IdleGrace) intact;
// the cadence fields mirror MashConfig exactly and reuse the GainMode consts
// from mash.go.
type AlternatingConfig struct {
	First, Second Slot        // invalid First → SlotA; invalid Second or Second==First → SlotB
	Meter         MeterConfig // Min/Max/Start/Gain/IdleMode/IdleGrace/Decay/Thresholds
	Mode          GainMode    // GainFlat (zero) | GainCadence
	Cadence       int         // optimal valid-press interval, frames; <=0 → cadence off
	Window        int         // bonus half-window; <0 → 0
	Bonus         float64     // cadence multiplier; <1 → 1
	Penalty       float64     // per-error drain; <=0 → no drain, errors still counted
}

// Alternating is a fill-bar controller that only fills while the two
// configured slots alternate: a press of the expected slot scores the meter
// gain and toggles the expectation; a press of the other configured slot is
// an error (counted, no gain, optional Penalty drain) and leaves the
// expectation unchanged. The cadence clock spans slots — the rhythm interval
// is the A→B→A valid-press spacing, so a single cross-slot clock on the owned
// Meter mirrors Mash.press exactly (first and post-Reset presses are base
// gain). Update polls both slots, decides valid/error, then advances the
// meter one frame; the meter owns decay and threshold events.
type Alternating struct {
	cfg         AlternatingConfig
	meter       *Meter
	enabled     bool
	frames      int
	expected    Slot
	lastPress   int
	everPressed bool
	errors      int
}

// NewAlternating normalizes the slot pair (invalid First → SlotA; invalid
// Second or Second==First → SlotB, keeping the pair distinct), Window<0 → 0,
// Bonus<1 → 1; the nested MeterConfig is normalized by NewMeter. No press has
// happened yet, so the first press (and every post-Reset press) scores base
// gain.
func NewAlternating(cfg AlternatingConfig) *Alternating {
	if !cfg.First.Valid() {
		cfg.First = SlotA
	}
	if !cfg.Second.Valid() || cfg.Second == cfg.First {
		cfg.Second = SlotB
	}
	if cfg.Window < 0 {
		cfg.Window = 0
	}
	if cfg.Bonus < 1 {
		cfg.Bonus = 1
	}
	return &Alternating{
		cfg:      cfg,
		meter:    NewMeter(cfg.Meter),
		enabled:  true,
		expected: cfg.First,
	}
}

// Update polls Current() and advances one frame. Each frame makes exactly one
// decision: if a configured slot's JustPressed edge is held and the pressed
// slot is the expected one, the press scores and the expectation toggles;
// otherwise any configured-slot press is an error (no gain, Errors()
// incremented, optional Penalty drain) and the expectation is unchanged.
// Unconfigured slots are ignored (only the pair is judged). When both slots
// are pressed in the same frame the expected slot wins and the other press is
// ignored — one decision per frame, lenient to two-handed double-press. The
// meter ticks after the decision (gain/drain first, then drain — matches 119
// meter semantics where grace 0 drains the frame a press lands).
func (a *Alternating) Update() {
	if !a.enabled {
		return
	}
	f := Current().JustPressed(a.cfg.First)
	s := Current().JustPressed(a.cfg.Second)
	switch {
	case (a.expected == a.cfg.First && f) || (a.expected == a.cfg.Second && s):
		a.press(a.frames)
		a.toggle()
	case f || s:
		a.errors++
		if a.cfg.Penalty > 0 {
			a.meter.Drain(a.cfg.Penalty)
		}
	}
	a.frames++
	a.meter.Tick()
}

// press scores one valid press landing at frame now and pushes it into the
// meter. Cadence scoring needs a previous valid press; first and post-Reset
// presses always take base gain (everPressed is false, so no bonus exploit on
// the opener). Errors never reach press, so they never touch the cadence
// clock.
func (a *Alternating) press(now int) {
	gain := a.cfg.Meter.Gain
	if a.cfg.Mode == GainCadence && a.cfg.Cadence > 0 && a.everPressed {
		dev := now - a.lastPress - a.cfg.Cadence
		if dev < 0 {
			dev = -dev
		}
		if dev <= a.cfg.Window {
			gain *= a.cfg.Bonus
		}
	}
	if gain > 0 {
		a.meter.AddAmount(gain)
	}
	a.everPressed = true
	a.lastPress = now
}

// toggle flips the expected slot to the other configured slot.
func (a *Alternating) toggle() {
	if a.expected == a.cfg.First {
		a.expected = a.cfg.Second
	} else {
		a.expected = a.cfg.First
	}
}

// Expected returns the slot the next valid press must hit (prompt read).
func (a *Alternating) Expected() Slot { return a.expected }

// Errors returns the count of wrong-slot presses since construction/Reset.
func (a *Alternating) Errors() int { return a.errors }

// Value returns the current meter value.
func (a *Alternating) Value() float64 { return a.meter.Value() }

// Ratio returns the fill ratio (value-Min)/(Max-Min).
func (a *Alternating) Ratio() float64 { return a.meter.Ratio() }

// Reset returns the meter to Start, clears errors, re-arms the expectation to
// the first slot and forgets the cadence clock; the next valid press scores
// base gain. Thresholds are re-armed by the Meter without firing.
func (a *Alternating) Reset() {
	a.meter.Reset()
	a.errors = 0
	a.expected = a.cfg.First
	a.everPressed = false
}

// SetEnabled freezes the whole controller when off: Update() early-returns,
// so no presses are processed, no error counted, no expectation toggled and
// frames stay frozen (stricter than Mash, which only freezes the meter).
// Re-enabling resumes exactly where it left off.
func (a *Alternating) SetEnabled(on bool) {
	a.enabled = on
	a.meter.SetEnabled(on)
}

// OnThreshold installs the meter's crossing handler; nil drops all events.
func (a *Alternating) OnThreshold(f ThresholdFunc) { a.meter.OnThreshold(f) }

// Draw fills the bar in r with the current fill ratio over a track.
func (a *Alternating) Draw(dst *ebiten.Image, r image.Rectangle, fill, track color.Color) {
	DrawBar(dst, r, a.meter.Ratio(), fill, track)
}

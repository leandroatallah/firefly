package qte

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// GainMode selects how Mash scores each press.
type GainMode int

const (
	// GainFlat adds Meter.Gain on every press (zero-value safe).
	GainFlat GainMode = iota
	// GainCadence scores presses by interval: spacing within Cadence±Window
	// adds Meter.Gain*Bonus; any other press (spam or off-beat) adds Meter.Gain.
	GainCadence
)

// MashConfig nests MeterConfig and adds cadence tuning. The nested Meter
// config keeps Meter normalization (Max clamp, thresholds, IdleGrace) intact.
type MashConfig struct {
	Slot    Slot        // zero SlotA default; invalid slot → SlotA
	Meter   MeterConfig // Min/Max/Start/Gain/IdleMode/IdleGrace/Decay/Thresholds
	Mode    GainMode    // GainFlat (zero) | GainCadence
	Cadence int         // optimal press interval, frames; <=0 → cadence off (always base)
	Window  int         // bonus half-window, frames; <0 → 0
	Bonus   float64     // cadence multiplier; <1 → 1 (neutral)
}

// Mash is a fill-bar controller: slot presses push an owned Meter toward Max.
// Each Update() polls the active Source for the configured slot's JustPressed
// edge, applies the scored gain, then advances the meter one frame (press →
// gain → meter.Tick()). The meter owns decay and threshold events; Mash only
// forwards and never interprets them.
type Mash struct {
	cfg         MashConfig
	meter       *Meter
	frames      int
	lastPress   int
	everPressed bool
}

// NewMash builds a Mash: invalid slot → SlotA, Window<0 → 0, Bonus<1 → 1;
// the nested MeterConfig is normalized by NewMeter. No press has happened
// yet, so the first press (and every post-Reset press) scores base gain.
func NewMash(cfg MashConfig) *Mash {
	if !cfg.Slot.Valid() {
		cfg.Slot = SlotA
	}
	if cfg.Window < 0 {
		cfg.Window = 0
	}
	if cfg.Bonus < 1 {
		cfg.Bonus = 1
	}
	return &Mash{cfg: cfg, meter: NewMeter(cfg.Meter)}
}

// Update polls Current() and advances one frame. Presses are single-frame
// edges read from JustPressed; a press scores at the current frame index and
// the meter ticks in the same frame (gain first, then drain — matches 118
// meter semantics where grace 0 drains the frame a press lands).
func (m *Mash) Update() {
	if Current().JustPressed(m.cfg.Slot) {
		m.press(m.frames)
	}
	m.frames++
	m.meter.Tick()
}

// press scores one press landing at frame now and pushes it into the meter.
// Cadence scoring needs a previous press; first and post-Reset presses always
// take base gain (everPressed is false, so no bonus exploit on the opener).
func (m *Mash) press(now int) {
	gain := m.cfg.Meter.Gain
	if m.cfg.Mode == GainCadence && m.cfg.Cadence > 0 && m.everPressed {
		dev := now - m.lastPress - m.cfg.Cadence
		if dev < 0 {
			dev = -dev
		}
		if dev <= m.cfg.Window {
			gain *= m.cfg.Bonus
		}
	}
	if gain > 0 {
		m.meter.AddAmount(gain)
	}
	m.everPressed = true
	m.lastPress = now
}

// Value returns the current meter value.
func (m *Mash) Value() float64 { return m.meter.Value() }

// Ratio returns the fill ratio (value-Min)/(Max-Min).
func (m *Mash) Ratio() float64 { return m.meter.Ratio() }

// Reset returns to Start and re-arms thresholds without firing; the next
// press scores base gain.
func (m *Mash) Reset() {
	m.meter.Reset()
	m.everPressed = false
}

// SetEnabled freezes the meter when off: presses, drain and events stop.
func (m *Mash) SetEnabled(on bool) { m.meter.SetEnabled(on) }

// OnThreshold installs the meter's crossing handler; nil drops all events.
func (m *Mash) OnThreshold(f ThresholdFunc) { m.meter.OnThreshold(f) }

// Draw fills the bar in r with the current fill ratio over a track.
func (m *Mash) Draw(dst *ebiten.Image, r image.Rectangle, fill, track color.Color) {
	DrawBar(dst, r, m.meter.Ratio(), fill, track)
}

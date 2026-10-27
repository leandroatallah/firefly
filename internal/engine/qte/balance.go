package qte

import (
	"image"
	"image/color"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
)

// BalanceStatus reports the run state of a Balance controller. The zero value
// BalanceRunning is the live state.
type BalanceStatus int

const (
	BalanceRunning BalanceStatus = iota
	BalanceWon
	BalanceLost
)

// BalanceConfig configures a Balance controller. The nested Meter config
// keeps Meter normalization (Max clamp, thresholds, IdleGrace) intact; drift,
// ramp and nudge fields are value-units per frame.
type BalanceConfig struct {
	Left, Right Slot        // steer slots; invalid Left → SlotA; invalid/dup Right → SlotB
	Meter       MeterConfig // Min/Max/Start/IdleMode/IdleGrace/Decay/Thresholds
	ZoneHalf    float64     // centre-zone half-width (value units); <0 → 0
	Drift       float64     // base outward push/frame; <0 → 0
	DriftRamp   float64     // extra outward push per extra centred frame; <0 → 0
	Nudge       float64     // |steer velocity| per held frame; <0 → 0
	Budget      int         // consecutive centred frames to win; <=0 → Won at construction
	LoseOnLeave bool        // true: leaving zone → Lost; false: leaving resets streak/ramp only

	// JoltEvery/JoltStrength/JoltSeed drive the "still until nudged"
	// meditation flavour: every JoltEvery frames a deterministic jolt pushes
	// the marker JoltStrength value units left or right, and the player
	// steers back. JoltEvery <= 0 (or JoltStrength < 0) disables jolts, so a
	// zero-value config keeps the pure-drift behaviour.
	JoltEvery    int     // frames between jolts; <=0 → no jolts
	JoltStrength float64 // value units per jolt; <0 → 0
	JoltSeed     int64   // deterministic jolt RNG seed (0 is a valid seed)
}

// Balance is a keep-in-the-zone controller over a shared Meter: drift pushes
// the marker outward from the zone centre (growing while it stays centred)
// and holding the Left/Right slots steers against it. The marker value is
// hard-set each frame through meter.Set (IdleHold semantics — the meter never
// Ticks). Win = Budget consecutive frames that start inside the centre zone;
// leaving the zone loses immediately (LoseOnLeave, default) or only resets
// the streak (tighten mode). The meter owns clamping and threshold events.
type Balance struct {
	cfg            BalanceConfig
	meter          *Meter
	enabled        bool
	mid            float64 // normalized (Min+Max)/2; drift origin
	zoneLo, zoneHi float64
	centred        int // consecutive centred frames (streak)
	frames         int // frames ticked since construction/Reset
	rng            *rand.Rand
	status         BalanceStatus
}

// NewBalance normalizes the config and returns a fresh, enabled Balance:
// invalid Left → SlotA; invalid Right or Right==Left → SlotB; negative
// ZoneHalf/Drift/DriftRamp/Nudge → 0. The centre zone is computed around the
// normalized mid after replicating NewMeter's Max<=Min → Max=Min+1 domain
// bump, so the zone and the meter agree. Budget<=0 → Won from construction
// (Done immediately, zero-value safe).
func NewBalance(cfg BalanceConfig) *Balance {
	if !cfg.Left.Valid() {
		cfg.Left = SlotA
	}
	if !cfg.Right.Valid() || cfg.Right == cfg.Left {
		cfg.Right = SlotB
	}
	if cfg.ZoneHalf < 0 {
		cfg.ZoneHalf = 0
	}
	if cfg.Drift < 0 {
		cfg.Drift = 0
	}
	if cfg.DriftRamp < 0 {
		cfg.DriftRamp = 0
	}
	if cfg.Nudge < 0 {
		cfg.Nudge = 0
	}
	if cfg.JoltStrength < 0 {
		cfg.JoltStrength = 0
	}
	min, max := cfg.Meter.Min, cfg.Meter.Max
	if max <= min {
		max = min + 1
	}
	mid := (min + max) / 2
	half := cfg.ZoneHalf
	b := &Balance{
		cfg:     cfg,
		meter:   NewMeter(cfg.Meter),
		enabled: true,
		mid:     mid,
		zoneLo:  clamp(mid-half, min, max),
		zoneHi:  clamp(mid+half, min, max),
		rng:     rand.New(rand.NewSource(cfg.JoltSeed)),
		status:  BalanceRunning,
	}
	if cfg.Budget <= 0 {
		b.status = BalanceWon
	}
	return b
}

// Update polls Current() and advances one frame. A frame is judged by the
// value it starts with: inside the zone extends the centred streak (Budget
// reached → Won, no motion that frame); outside loses immediately when
// LoseOnLeave or resets the streak/ramp otherwise. After the judgement the
// marker moves by dir*drift+steer and is hard-set through the meter (Set
// clamps into [Min,Max] and fires threshold side flips). Both steer slots
// held cancel to no steering; drift direction is outward from the mid and its
// magnitude starts at Drift and adds DriftRamp per extra centred frame.
func (b *Balance) Update() {
	if !b.enabled || b.status != BalanceRunning {
		return
	}
	v := b.meter.Value()
	if v >= b.zoneLo && v <= b.zoneHi {
		b.centred++
		if b.centred >= b.cfg.Budget {
			b.status = BalanceWon
			return
		}
	} else {
		if b.cfg.LoseOnLeave {
			b.status = BalanceLost
			return
		}
		b.centred = 0
	}
	d := b.cfg.Drift + b.cfg.DriftRamp*float64(b.centred-1)
	if d < b.cfg.Drift {
		d = b.cfg.Drift
	}
	dir := 1.0
	if v < b.mid {
		dir = -1
	}
	steer := 0.0
	if Current().Pressed(b.cfg.Left) {
		steer -= b.cfg.Nudge
	}
	if Current().Pressed(b.cfg.Right) {
		steer += b.cfg.Nudge
	}
	next := v + dir*d + steer

	// Jolt phase: the still-until-nudged flavour gets its motion entirely
	// from these deterministic impulses. The frame counter advances before
	// the jolt check so a fresh run never jolts on its very first frame.
	b.frames++
	if b.cfg.JoltEvery > 0 && b.cfg.JoltStrength > 0 && b.frames%b.cfg.JoltEvery == 0 {
		jolt := b.cfg.JoltStrength
		if b.rng.Intn(2) == 0 {
			jolt = -jolt
		}
		next += jolt
	}
	b.meter.Set(next)
}

// Value returns the current marker value.
func (b *Balance) Value() float64 { return b.meter.Value() }

// Ratio returns the marker position as (value-Min)/(Max-Min).
func (b *Balance) Ratio() float64 { return b.meter.Ratio() }

// Centred returns the current consecutive-centred-frame streak.
func (b *Balance) Centred() int { return b.centred }

// Budget returns the centred-frame target (<=0 when the config wins at
// construction).
func (b *Balance) Budget() int { return b.cfg.Budget }

// Progress returns the hold progress centred/Budget clamped to [0,1] — the
// value a timer bar renders. A Budget<=0 config is already done and reports 1.
func (b *Balance) Progress() float64 {
	if b.cfg.Budget <= 0 {
		return 1
	}
	p := float64(b.centred) / float64(b.cfg.Budget)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// Status returns the run state: Running | Won | Lost.
func (b *Balance) Status() BalanceStatus { return b.status }

// Done reports whether the run ended: status != Running.
func (b *Balance) Done() bool { return b.status != BalanceRunning }

// Reset returns the meter to Start, clears the streak and re-arms the run.
// A Budget<=0 config stays Won (Done remains true); otherwise the status
// returns to Running. Thresholds are re-armed by the Meter without firing.
func (b *Balance) Reset() {
	b.meter.Reset()
	b.centred = 0
	b.frames = 0
	b.rng = rand.New(rand.NewSource(b.cfg.JoltSeed))
	b.status = BalanceRunning
	if b.cfg.Budget <= 0 {
		b.status = BalanceWon
	}
}

// SetEnabled freezes the whole controller when off: Update() early-returns
// and the meter is frozen, so drift, steering and events all stop.
// Re-enabling resumes exactly where it left off.
func (b *Balance) SetEnabled(on bool) {
	b.enabled = on
	b.meter.SetEnabled(on)
}

// OnThreshold installs the meter's crossing handler; nil drops all events.
func (b *Balance) OnThreshold(f ThresholdFunc) { b.meter.OnThreshold(f) }

// Draw renders the balance bar into r using the controller's current value.
func (b *Balance) Draw(dst *ebiten.Image, r image.Rectangle, track, zone, marker color.Color) {
	b.DrawAt(dst, r, track, zone, marker, b.Value())
}

// DrawAt renders the balance bar with an explicit marker value. The host uses
// this to animate both player steering and game jolts consistently; gameplay
// state remains discrete and authoritative while the marker moves smoothly.
// Values outside the meter domain are clamped for drawing only.
func (b *Balance) DrawAt(dst *ebiten.Image, r image.Rectangle, track, zone, marker color.Color, value float64) {
	if dst == nil || r.Empty() {
		return
	}
	DrawLaneStrip(dst, r, track)
	min, span := b.meter.cfg.Min, b.meter.cfg.Max-b.meter.cfg.Min
	if zone != nil {
		scale := float64(r.Dx()) / span
		x0 := r.Min.X + int((b.zoneLo-min)*scale)
		x1 := r.Min.X + int((b.zoneHi-min)*scale)
		if x1 > x0 {
			DrawRectFilled(dst, image.Rect(x0, r.Min.Y, x1, r.Max.Y), zone)
		}
	}
	value = clamp(value, min, min+span)
	ratio := (value - min) / span
	x := float64(r.Min.X) + ratio*float64(r.Dx())
	DrawCircleFilled(dst, x, float64(r.Min.Y+r.Max.Y)/2, float64(r.Dy())/4, marker)
}

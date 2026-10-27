package qte

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// Span is a half-open frame window [From, To) over one sweep.
type Span struct {
	From, To int
}

// ZoneRegion identifies the region a pressed frame landed in, worst to best
// in occurrence precedence (Perfect > Zone > Overshoot > Miss). The zero
// value RegionMiss is the unmatched region.
type ZoneRegion int

const (
	RegionMiss ZoneRegion = iota
	RegionOvershoot
	RegionZone
	RegionPerfect
)

// ZoneResult reports one judged press, in occurrence order.
type ZoneResult struct {
	Region ZoneRegion
	Tier   int // TierPerfect/Good/Poor/Miss by region
	Frame  int // absolute run frame of the press
	Pass   int // 1-based ordinal of the pass this press scored; 0 = not a pass
}

// ZoneBarConfig configures a ZoneBar. Regions are frame windows over one
// sweep; Sweep <= 0 and out-of-range spans are normalized in NewZoneBar.
type ZoneBarConfig struct {
	Slot      Slot // press slot; invalid → SlotA
	Sweep     int  // frames per sweep pass (pos = frames % Sweep); <=0 → 1
	Zone      Span // accept window; a pass is scored iff the marker is inside
	Perfect   Span // perfect window, clipped into Zone
	Overshoot Span // trailing window after Zone; a press here aborts the sweep
	Required  int  // passes to succeed; <=0 → inert (Done immediately)
}

// ZoneBar is an Undertale-style sweep controller: a marker loops across a bar
// (pos = frames % Sweep) and each Update polls the active Source once. A press
// is judged by the region containing the current pos and every press is
// recorded, in order, for Results(). A press inside Perfect scores the top
// tier, inside Zone (but not Perfect) scores good — both are passes and count
// toward Required. A press inside the trailing Overshoot band scores the poor
// tier, is never a pass, and aborts the current sweep (the frame counter jumps
// to the next sweep boundary, wasting the rest of the shot). A press anywhere
// else is a miss: recorded, never a pass, never an abort. The controller is
// Done once Passes() reaches Required; Required <= 0 is inert from birth.
type ZoneBar struct {
	cfg        ZoneBarConfig
	frames     int
	passes     int
	overshoots int
	results    []ZoneResult
	enabled    bool
}

// clampSpan snaps s into [0, hi] and forces To >= From (empty allowed).
func clampSpan(s Span, hi int) Span {
	if s.From < 0 {
		s.From = 0
	}
	if s.To < 0 {
		s.To = 0
	}
	if s.From > hi {
		s.From = hi
	}
	if s.To > hi {
		s.To = hi
	}
	if s.To < s.From {
		s.To = s.From
	}
	return s
}

// NewZoneBar normalizes the config and returns a fresh, enabled ZoneBar:
// invalid slot → SlotA; Sweep <= 0 → 1; every span clamped into [0, Sweep]
// with To >= From; Perfect clipped into Zone (partially or wholly outside
// Zone becomes empty — perfect presses then impossible); Overshoot.From
// clamped up to Zone.To so the band never overlaps Zone. All-empty regions
// with Required > 0 sweep forever without ever passing.
func NewZoneBar(cfg ZoneBarConfig) *ZoneBar {
	if !cfg.Slot.Valid() {
		cfg.Slot = SlotA
	}
	if cfg.Sweep <= 0 {
		cfg.Sweep = 1
	}
	cfg.Zone = clampSpan(cfg.Zone, cfg.Sweep)
	cfg.Perfect = clampSpan(cfg.Perfect, cfg.Sweep)
	cfg.Overshoot = clampSpan(cfg.Overshoot, cfg.Sweep)
	if cfg.Perfect.From < cfg.Zone.From {
		cfg.Perfect.From = cfg.Zone.From
	}
	if cfg.Perfect.To > cfg.Zone.To {
		cfg.Perfect.To = cfg.Zone.To
	}
	if cfg.Perfect.To < cfg.Perfect.From {
		cfg.Perfect.To = cfg.Perfect.From
	}
	if cfg.Overshoot.From < cfg.Zone.To {
		cfg.Overshoot.From = cfg.Zone.To
	}
	if cfg.Overshoot.To < cfg.Overshoot.From {
		cfg.Overshoot.To = cfg.Overshoot.From
	}
	return &ZoneBar{cfg: cfg, enabled: true}
}

// region resolves pos to the region holding it. Precedence is fixed:
// Perfect > Zone > Overshoot > miss; normalization keeps regions disjoint, so
// exactly one region matches any pos.
func (z *ZoneBar) region(p int) ZoneRegion {
	switch {
	case p >= z.cfg.Perfect.From && p < z.cfg.Perfect.To:
		return RegionPerfect
	case p >= z.cfg.Zone.From && p < z.cfg.Zone.To:
		return RegionZone
	case p >= z.cfg.Overshoot.From && p < z.cfg.Overshoot.To:
		return RegionOvershoot
	default:
		return RegionMiss
	}
}

// tier maps a region to its fixed tier: Perfect → TierPerfect, Zone →
// TierGood, Overshoot → TierPoor, otherwise TierMiss. The engine reports the
// raw index; game layers map it to meaning.
func (z *ZoneBar) tier(r ZoneRegion) int {
	switch r {
	case RegionPerfect:
		return int(TierPerfect)
	case RegionZone:
		return int(TierGood)
	case RegionOvershoot:
		return int(TierPoor)
	default:
		return int(TierMiss)
	}
}

// Update advances one frame and judges any press on the configured slot at
// the pre-increment frame f: a Perfect or Zone press records a pass (and
// may complete the run), an Overshoot press records poor + aborts the sweep
// (frames jump to the next boundary, marker restarts), any other press is a
// recorded miss. Misses and passes advance the sweep one frame; the abort
// path returns without the normal increment. Disabled controllers, completed
// runs and inert (Required <= 0) configs early-return: no input, no sweep.
func (z *ZoneBar) Update() {
	if !z.enabled || z.Done() || z.cfg.Sweep <= 0 {
		return
	}
	f := z.frames
	if Current().JustPressed(z.cfg.Slot) {
		p := f % z.cfg.Sweep
		switch r := z.region(p); r {
		case RegionPerfect, RegionZone:
			z.passes++
			z.results = append(z.results, ZoneResult{Region: r, Tier: z.tier(r), Frame: f, Pass: z.passes})
		case RegionOvershoot:
			z.overshoots++
			z.results = append(z.results, ZoneResult{Region: r, Tier: z.tier(r), Frame: f, Pass: 0})
			z.frames = f + (z.cfg.Sweep - p)
			return
		default:
			z.results = append(z.results, ZoneResult{Region: r, Tier: z.tier(r), Frame: f, Pass: 0})
		}
	}
	z.frames++
}

// Position returns the current marker pos in sweep frames [0, Sweep).
func (z *ZoneBar) Position() int {
	if z.cfg.Sweep <= 0 {
		return 0
	}
	return z.frames % z.cfg.Sweep
}

// Passes returns the count of Zone-or-Perfect presses since construction or
// the last Reset.
func (z *ZoneBar) Passes() int { return z.passes }

// Overshoots returns the count of Overshoot presses (each also aborted a
// sweep) since construction or the last Reset.
func (z *ZoneBar) Overshoots() int { return z.overshoots }

// Done reports whether the run succeeded: Required <= 0 (inert) or Passes()
// reached Required.
func (z *ZoneBar) Done() bool { return z.cfg.Required <= 0 || z.passes >= z.cfg.Required }

// Results returns a copy of every judged press, in occurrence order.
func (z *ZoneBar) Results() []ZoneResult {
	return append([]ZoneResult(nil), z.results...)
}

// Reset clears results and counters and zeroes the frame counter (marker back
// to bar position 0). The enabled state is preserved (a disabled Reset stays
// frozen).
func (z *ZoneBar) Reset() {
	z.results = nil
	z.passes = 0
	z.overshoots = 0
	z.frames = 0
}

// SetEnabled freezes the whole simulation when off: Update() early-returns,
// so input AND the sweep stop. Re-enabling resumes exactly where it left off.
func (z *ZoneBar) SetEnabled(on bool) { z.enabled = on }

// Draw renders the sweep bar into r: a track strip, then the Zone band, the
// Perfect band over it and the trailing Overshoot band (all at the same
// frame→pixel scale), then a marker circle at the current pos. Colors are
// read-only params; nil dst, an empty rect and a zero-Sweep zero value are
// safe no-ops / track-only.
func (z *ZoneBar) Draw(dst *ebiten.Image, r image.Rectangle, track, zone, perfect, overshoot, marker color.Color) {
	if dst == nil || r.Empty() {
		return
	}
	DrawLaneStrip(dst, r, track)
	sweep := z.cfg.Sweep
	if sweep <= 0 {
		return
	}
	band := func(s Span, c color.Color) {
		if c == nil || s.From >= s.To {
			return
		}
		x0 := r.Min.X + int(float64(s.From)*float64(r.Dx())/float64(sweep))
		x1 := r.Min.X + int(float64(s.To)*float64(r.Dx())/float64(sweep))
		DrawRectFilled(dst, image.Rect(x0, r.Min.Y, x1, r.Max.Y), c)
	}
	band(z.cfg.Zone, zone)
	band(z.cfg.Perfect, perfect)
	band(z.cfg.Overshoot, overshoot)
	x := float64(r.Min.X) + float64(z.Position())*float64(r.Dx())/float64(sweep)
	DrawCircleFilled(dst, x, float64(r.Min.Y+r.Max.Y)/2, float64(r.Dy())/4, marker)
}

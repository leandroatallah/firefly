package qte

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// TapMode selects the TimingTap schedule flavour.
type TapMode int

const (
	// TapSweep is a single beat: the marker arrives at the hit line at frame
	// Travel (zero-value safe).
	TapSweep TapMode = iota
	// TapInterval repeats beats at Start + k*Spacing for every k < Count.
	TapInterval
)

// TapResult reports one judged press or auto-miss, in occurrence order.
type TapResult struct {
	Beat   int  // schedule index judged (0-based)
	Target int  // target frame of that beat
	Offset int  // signed frame offset: pressFrame - Target (auto-miss: +Late+1)
	Tier   int  // 0..4 via DefaultQualityModel; 0 = miss
	Auto   bool // true = auto-miss (no press)
}

// TapConfig configures a TimingTap. Quality comes as the four 118 radii
// (Perfect..Poor) rather than a QualityModel field: a zero-value QualityModel
// is indistinguishable from a configured one at construction, where an empty
// band set would silently resolve everything to miss.
type TapConfig struct {
	Slot                       Slot // press slot; invalid → SlotA
	Mode                       TapMode
	Perfect, Great, Good, Poor int // quality radii → DefaultQualityModel; negative → 0
	Travel                     int // sweep: target frame (marker arrival); <0 → 0
	Start                      int // interval: first beat frame; <0 → 0
	Spacing                    int // interval: frames between beats; <=0 → 1
	Count                      int // interval: beat count; <=0 → empty schedule (Done immediately)
	Late                       int // auto-miss edge frames past target; <0 → 0
}

// TimingTap judges presses against scheduled target frames: each Update polls
// the active Source once; a press is scored against the open beat by signed
// offset frames-target → tier via DefaultQualityModel, and a beat that stays
// open Late+1 frames past its target auto-misses. Results replay every judged
// press and auto-miss in order.
type TimingTap struct {
	cfg     TapConfig
	quality QualityModel
	targets []int
	open    int
	frames  int
	enabled bool
	results []TapResult
}

// NewTimingTap builds the beat schedule for the configured flavour (sweep:
// [Travel]; interval: Start + k*Spacing, k < Count) and normalizes config
// fields: invalid slot → SlotA; negative radii/travel/start/late → 0; spacing
// <= 0 → 1. Count <= 0 in interval mode is an empty schedule (Done at once).
func NewTimingTap(cfg TapConfig) *TimingTap {
	if !cfg.Slot.Valid() {
		cfg.Slot = SlotA
	}
	if cfg.Perfect < 0 {
		cfg.Perfect = 0
	}
	if cfg.Great < 0 {
		cfg.Great = 0
	}
	if cfg.Good < 0 {
		cfg.Good = 0
	}
	if cfg.Poor < 0 {
		cfg.Poor = 0
	}
	if cfg.Travel < 0 {
		cfg.Travel = 0
	}
	if cfg.Start < 0 {
		cfg.Start = 0
	}
	if cfg.Spacing <= 0 {
		cfg.Spacing = 1
	}
	if cfg.Late < 0 {
		cfg.Late = 0
	}

	var targets []int
	if cfg.Mode == TapInterval && cfg.Count > 0 {
		targets = make([]int, 0, cfg.Count)
		for k := 0; k < cfg.Count; k++ {
			targets = append(targets, cfg.Start+k*cfg.Spacing)
		}
	} else if cfg.Mode != TapInterval {
		targets = []int{cfg.Travel}
	}
	return &TimingTap{
		cfg:     cfg,
		quality: DefaultQualityModel(cfg.Perfect, cfg.Great, cfg.Good, cfg.Poor),
		targets: targets,
		enabled: true,
	}
}

// Update advances one frame. A press is judged first: JustPressed on the
// configured slot scores the open beat and consumes it iff tier > 0 (a tier-0
// press is recorded but leaves the beat open). Then an open beat whose frame
// is more than Late past its target auto-misses (recorded Auto, offset
// Late+1). Disabled controllers and completed runs early-return: no input, no
// auto-miss, no frame advance.
func (t *TimingTap) Update() {
	if !t.enabled || t.open >= len(t.targets) {
		return
	}
	f := t.frames
	if Current().JustPressed(t.cfg.Slot) {
		target := t.targets[t.open]
		off := f - target
		tier := t.quality.Tier(off)
		t.results = append(t.results, TapResult{Beat: t.open, Target: target, Offset: off, Tier: tier})
		if tier > 0 {
			t.open++
		}
	}
	if t.open < len(t.targets) && f-t.targets[t.open] > t.cfg.Late {
		target := t.targets[t.open]
		t.results = append(t.results, TapResult{Beat: t.open, Target: target, Offset: f - target, Auto: true})
		t.open++
	}
	t.frames++
}

// Done reports whether every beat is resolved (open reached the end of the
// schedule); an empty schedule is done immediately.
func (t *TimingTap) Done() bool { return t.open >= len(t.targets) }

// Open returns the open beat index, or -1 when done.
func (t *TimingTap) Open() int {
	if t.Done() {
		return -1
	}
	return t.open
}

// Target returns the target frame of beat i, or -1 out of range.
func (t *TimingTap) Target(i int) int {
	if i < 0 || i >= len(t.targets) {
		return -1
	}
	return t.targets[i]
}

// NextFrame returns the open beat's target frame, or -1 when done (prompt and
// hit-line reads).
func (t *TimingTap) NextFrame() int {
	if t.Done() {
		return -1
	}
	return t.targets[t.open]
}

// span returns the timeline length: last target + Late + 1, at least 1.
func (t *TimingTap) span() int {
	if len(t.targets) == 0 {
		return t.cfg.Late + 1
	}
	return t.targets[len(t.targets)-1] + t.cfg.Late + 1
}

// Progress returns the cursor ratio clamp(frames/span, 0, 1).
func (t *TimingTap) Progress() float64 {
	p := float64(t.frames) / float64(t.span())
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// Results returns a copy of every judged press and auto-miss, in order.
func (t *TimingTap) Results() []TapResult {
	return append([]TapResult(nil), t.results...)
}

// Reset clears results, re-arms beat 0 and zeroes the frame counter. The
// enabled state is preserved (a disabled Reset stays frozen).
func (t *TimingTap) Reset() {
	t.results = nil
	t.open = 0
	t.frames = 0
}

// SetEnabled freezes the whole simulation when off: input, auto-miss and the
// frame counter all stop (Update early-returns). Re-enabling resumes exactly
// where it left off.
func (t *TimingTap) SetEnabled(on bool) { t.enabled = on }

// Draw renders the run timeline into r: a track strip, a vertical hit line at
// the open beat's target frame and a filled marker circle (radius r.Dy()/4,
// vertically centered) at the cursor frames/span — the same scale, so the
// marker crosses the hit line exactly at the beat frame. Nil dst, an empty
// rect and an empty schedule (track only) are safe no-ops.
func (t *TimingTap) Draw(dst *ebiten.Image, r image.Rectangle, track, hit, marker color.Color) {
	if dst == nil || r.Empty() {
		return
	}
	DrawLaneStrip(dst, r, track)
	if len(t.targets) == 0 {
		return
	}
	span := t.span()
	if t.open < len(t.targets) {
		xf := float64(r.Min.X) + float64(t.targets[t.open])*float64(r.Dx())/float64(span)
		DrawVLine(dst, int(xf), r.Min.Y, r.Max.Y-1, hit)
	}
	x := float64(r.Min.X) + t.Progress()*float64(r.Dx())
	DrawCircleFilled(dst, x, float64(r.Min.Y+r.Max.Y)/2, float64(r.Dy())/4, marker)
}

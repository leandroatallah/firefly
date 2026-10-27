package qte

import (
	"image"
	"image/color"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
)

// TargetPath is an optional linear motion for a ClickTarget: the target
// centre travels From → To over Travel frames after the target's Start frame,
// then holds at To until Deadline. Travel <= 0 (or From == To) makes the
// target static at From.
type TargetPath struct {
	From, To image.Point // start/end centre
	Travel   int         // frames From→To after Start; <=0 → static at From
}

// ClickTarget is one chart entry. Hittable while Start <= f < Deadline.
type ClickTarget struct {
	Start    int // first hittable frame (path begins); <0 → 0
	Deadline int // first frame it auto-expires; < Start → Start
	Path     TargetPath
}

// ClickKind identifies how a target resolution happened. The zero value
// ClickHit is the click-consumed resolution.
type ClickKind int

const (
	ClickHit     ClickKind = iota // click consumed a target
	ClickExpired                  // target auto-expired (no hit)
	ClickMiss                     // empty click: no active target hit
)

// ClickResult records one click or expiry resolution, in occurrence order.
type ClickResult struct {
	Target int // sorted-chart index; -1 for ClickMiss
	Frame  int // click or expiry frame
	Kind   ClickKind
	Tier   int // quality tier on hit (1..4); 0 otherwise
	DistSq int // squared px distance to centre on hit; 0 otherwise
}

// ClickTargetsConfig configures a ClickTargets run. Targets are the chart; a
// click on Slot is hit-tested against every active target and quality comes
// from the squared click distance to the target centre against the four
// click-distance radii.
type ClickTargetsConfig struct {
	Slot                       Slot // click slot; invalid → SlotA
	Targets                    []ClickTarget
	Perfect, Great, Good, Poor int // click-distance radii px; negative → 0; then sorted
}

// ClickTargets is a click-on-objects QTE controller: each Update polls the
// active Source once for a press edge on the click slot and hit-tests the
// cursor (via a Positioner type assertion) against every unresolved ACTIVE
// target at that frame. A click at squared distance < Poor² resolves the
// nearest target centre (tie → lower chart index) with a tier from four
// squared-radius bands; a click hitting nothing records an empty-click miss
// that resolves nothing, and an unresolved target whose frame reaches its
// Deadline auto-expires exactly once. The controller is Done once every
// target is resolved; an empty chart is Done immediately.
type ClickTargets struct {
	cfg      ClickTargetsConfig // normalized copy; Targets sorted by Start
	bands    [4]int             // squared radii, ascending: perfect/great/good/poor
	poor     int                // loosest radius px (Draw marker radius)
	targets  []ClickTarget      // sorted by Start (stable)
	resolved []bool
	frames   int
	hits     int
	expired  int
	results  []ClickResult
	enabled  bool
}

// NewClickTargets normalizes the config and returns a fresh, enabled
// ClickTargets: invalid slot → SlotA; negative radii → 0, then the four
// values are sorted ascending and assigned tightest→loosest (Perfect is the
// smallest radius); each target's Start < 0 → 0, Deadline < Start → Start
// (the target expires at birth) and Travel < 0 → 0. The targets slice is
// copied and stably sorted by Start, so judgement/expiry/Draw iterate in
// Start order (original chart order breaks ties) and result Target indices
// are the sorted positions.
func NewClickTargets(cfg ClickTargetsConfig) *ClickTargets {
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
	r := []int{cfg.Perfect, cfg.Great, cfg.Good, cfg.Poor}
	sort.Ints(r)

	cfg.Targets = append([]ClickTarget(nil), cfg.Targets...)
	for i := range cfg.Targets {
		t := &cfg.Targets[i]
		if t.Start < 0 {
			t.Start = 0
		}
		if t.Deadline < t.Start {
			t.Deadline = t.Start
		}
		if t.Path.Travel < 0 {
			t.Path.Travel = 0
		}
	}
	sort.SliceStable(cfg.Targets, func(i, j int) bool {
		return cfg.Targets[i].Start < cfg.Targets[j].Start
	})

	return &ClickTargets{
		cfg:      cfg,
		bands:    [4]int{r[0] * r[0], r[1] * r[1], r[2] * r[2], r[3] * r[3]},
		poor:     r[3],
		targets:  cfg.Targets,
		resolved: make([]bool, len(cfg.Targets)),
		enabled:  true,
	}
}

// Update advances one frame. The click phase polls the configured slot's
// press edge first and hit-tests any click at the pre-increment frame; the
// expiry phase then auto-resolves every unresolved target whose Deadline has
// been reached. Disabled controllers and completed runs early-return: no
// input, no expiry, no frame advance.
func (c *ClickTargets) Update() {
	if !c.enabled || c.Done() {
		return
	}
	f := c.frames
	if Current().JustPressed(c.cfg.Slot) {
		if p, ok := Current().(Positioner); ok {
			x, y := p.Position()
			c.click(x, y, f)
		} else {
			c.results = append(c.results, ClickResult{Target: -1, Frame: f, Kind: ClickMiss})
		}
	}
	for i := range c.targets {
		if !c.resolved[i] && f >= c.targets[i].Deadline {
			c.resolved[i] = true
			c.expired++
			c.results = append(c.results, ClickResult{Target: i, Frame: f, Kind: ClickExpired})
		}
	}
	c.frames++
}

// click hit-tests the cursor (x,y) at frame f against every unresolved ACTIVE
// target. The nearest centre within Poor² of the click wins (equal distance →
// lower chart index, and the sorted scan already visits lower indices first);
// a click consumes at most one target. A click that hits no active target
// records an empty-click miss and resolves nothing.
func (c *ClickTargets) click(x, y, f int) {
	best, bestD2 := -1, int(^uint(0)>>1)
	for i := range c.targets {
		if c.resolved[i] || f < c.targets[i].Start || f >= c.targets[i].Deadline {
			continue
		}
		p := sampleTarget(c.targets[i], f)
		dx, dy := x-p.X, y-p.Y
		d2 := dx*dx + dy*dy
		if d2 < c.bands[3] && d2 < bestD2 {
			best, bestD2 = i, d2
		}
	}
	if best < 0 {
		c.results = append(c.results, ClickResult{Target: -1, Frame: f, Kind: ClickMiss})
		return
	}
	c.resolved[best] = true
	c.hits++
	c.results = append(c.results, ClickResult{
		Target: best,
		Frame:  f,
		Kind:   ClickHit,
		Tier:   c.classify(bestD2),
		DistSq: bestD2,
	})
}

// classify maps a squared click distance to its tier band. Bands are the
// ascending squared radii; the half-open compare puts an exact band edge on
// the next looser tier. The default is unreachable from click() (which gates
// on d2 < poor²) and is a clarity guard.
func (c *ClickTargets) classify(d2 int) int {
	switch {
	case d2 < c.bands[0]:
		return int(TierPerfect)
	case d2 < c.bands[1]:
		return int(TierGreat)
	case d2 < c.bands[2]:
		return int(TierGood)
	case d2 < c.bands[3]:
		return int(TierPoor)
	default:
		return int(TierMiss)
	}
}

// sampleTarget returns a target's centre at frame f: From before Start, a
// truncated integer lerp From → To over Travel frames after Start, then To
// for the remainder of the window. It is a pure function of the chart entry
// and the frame counter, so hit-testing and Draw always agree.
func sampleTarget(t ClickTarget, f int) image.Point {
	if t.Path.Travel <= 0 || f <= t.Start {
		return t.Path.From
	}
	e := f - t.Start
	if e >= t.Path.Travel {
		return t.Path.To
	}
	dx, dy := t.Path.To.X-t.Path.From.X, t.Path.To.Y-t.Path.From.Y
	ratio := float64(e) / float64(t.Path.Travel)
	return image.Pt(t.Path.From.X+int(ratio*float64(dx)), t.Path.From.Y+int(ratio*float64(dy)))
}

// Done reports whether every target is resolved (hit or expired); an empty
// chart is done immediately.
func (c *ClickTargets) Done() bool { return c.hits+c.expired == len(c.targets) }

// Frame returns the number of processed Update calls (frozen while disabled
// or done).
func (c *ClickTargets) Frame() int { return c.frames }

// Hits returns the count of clicks that consumed a target.
func (c *ClickTargets) Hits() int { return c.hits }

// Expired returns the count of targets that auto-expired without a hit.
func (c *ClickTargets) Expired() int { return c.expired }

// ActiveTargets returns a copy of the unresolved target indices that are
// hittable at the current frame (Start <= frames < Deadline), in sorted
// order.
func (c *ClickTargets) ActiveTargets() []int {
	var ids []int
	for i, t := range c.targets {
		if c.resolved[i] || c.frames < t.Start || c.frames >= t.Deadline {
			continue
		}
		ids = append(ids, i)
	}
	return ids
}

// Results returns a copy of every click and expiry record, in occurrence
// order.
func (c *ClickTargets) Results() []ClickResult {
	return append([]ClickResult(nil), c.results...)
}

// Reset clears results, resolution state and counters and zeroes the frame
// counter; the chart and enabled state are preserved (a disabled Reset stays
// frozen).
func (c *ClickTargets) Reset() {
	c.results = nil
	c.frames = 0
	c.hits = 0
	c.expired = 0
	for i := range c.resolved {
		c.resolved[i] = false
	}
}

// SetEnabled freezes the whole simulation when off: Update() early-returns,
// so no input, no expiry and no frame advance. Re-enabling resumes exactly
// where it left off.
func (c *ClickTargets) SetEnabled(on bool) { c.enabled = on }

// Draw renders the run into r: a filled circle (radius = the loosest Poor
// radius) per unresolved ACTIVE target at its sampled centre. r doubles as
// the clip/viewport bound — a target whose centre falls outside r is skipped.
// Reads state only, never mutates; colours are params. Nil dst, an empty
// rect, a nil receiver, a nil colour and an empty chart are safe no-ops.
func (c *ClickTargets) Draw(dst *ebiten.Image, r image.Rectangle, target color.Color) {
	if dst == nil || r.Empty() || c == nil || len(c.targets) == 0 {
		return
	}
	f := c.frames
	for i, t := range c.targets {
		if c.resolved[i] || f < t.Start || f >= t.Deadline {
			continue
		}
		p := sampleTarget(t, f)
		if p.X < r.Min.X || p.X >= r.Max.X || p.Y < r.Min.Y || p.Y >= r.Max.Y {
			continue
		}
		DrawCircleFilled(dst, float64(p.X), float64(p.Y), float64(c.poor), target)
	}
}

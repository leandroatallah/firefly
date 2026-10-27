package qte

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
)

// NoteLane is a scrolling-lanes QTE controller: notes travel down per-lane
// toward a hit line over each lane's travel budget, and a press on a lane's
// bound slot at frame F judges that lane's nearest ACTIVE (spawned,
// unresolved) note by signed offset F-Target through the 118 quality model.
// Tier > 0 consumes the note exactly once; a tier-0 press is an empty-press
// event (the note stays open) and an unresolved note whose late offset reaches
// cfg.Poor auto-misses exactly once. Two replayable streams are kept: Presses
// (every press edge incl. empties, occurrence order) and Results (per-note
// resolution, resolution order). NoteIDs are the (Target, Lane) sort
// positions assigned at construction.
type NoteLane struct {
	cfg         NoteLaneConfig // normalized copy; Lanes copied from cfg
	quality     QualityModel
	notes       []noteState // sorted by Target asc, then Lane asc
	presses     []NotePress
	results     []NoteLaneResult
	frames      int
	enabled     bool
	resolved    int // resolved note count
	greatOrHits int // consumed notes with tier >= TierGreat
	perfectHits int // consumed notes with tier == TierPerfect
}

// noteState is one chart note's mutable lifecycle. The internal slice index
// is the note's public ID (sorted position).
type noteState struct {
	lane, target, spawn int // spawn = target - lane travel
	resolved            bool
	auto                bool
	tier, offset        int // valid when resolved
}

// LaneBinding binds one lane: Slot is the press slot, Travel the approach
// duration in frames. A note spawns at Target-Travel and its marker reaches
// the hit line exactly at Target.
type LaneBinding struct {
	Slot   Slot // must be Valid(); unique across Lanes
	Travel int  // must be > 0
}

// NoteLaneConfig configures a NoteLane. Quality comes as the four 118 radii
// (Perfect..Poor), negatives clamped to 0, then validated non-decreasing with
// Poor >= 1. RequiredGreat/RequiredPerfect are consumed-note targets for the
// deterministic TargetsMet flag; negatives clamp to 0.
type NoteLaneConfig struct {
	Lanes                      []LaneBinding // len 0 → invalid; len = lane count
	Perfect, Great, Good, Poor int
	RequiredGreat              int
	RequiredPerfect            int
}

// ChartNote is one chart entry: the lane index plus the target frame at which
// the note reaches the hit line. Same target across different lanes is a
// valid chord; a duplicated (lane, target) is rejected.
type ChartNote struct {
	Lane   int
	Target int
}

// NoteLaneResult records one note resolution (press consumption or auto-miss)
// in resolution order. Tier > 0 means consumed by a press; Tier 0 (TierMiss)
// with Auto true means auto-missed. Offset is the press offset F-Target; an
// auto-miss records cfg.Poor exactly.
type NoteLaneResult struct {
	NoteID int
	Lane   int
	Tier   int
	Offset int
	Auto   bool
}

// NotePress records one press edge on a bound slot, in occurrence order.
// NoteID is the nearest ACTIVE note id; -1 when the lane held no active
// unresolved note. Consumed is true iff Tier > 0 (the press resolved the
// note); a tier-0 press reports the candidate but leaves it open.
type NotePress struct {
	Lane     int
	NoteID   int
	Offset   int
	Tier     int
	Consumed bool
}

// NoteView is one read-state row in Notes() (ID order = sorted Target, Lane).
// Tier/Offset/Auto are only meaningful when Resolved.
type NoteView struct {
	ID, Lane, Target, Travel, Spawn int
	Resolved                        bool
	Tier                            int
	Offset                          int
	Auto                            bool
}

var (
	ErrNoteLaneConfig = errors.New("qte: note-lane: invalid config")
	ErrNoteLaneChart  = errors.New("qte: note-lane: invalid chart")
)

// NewNoteLane validates cfg (ErrNoteLaneConfig) and chart (ErrNoteLaneChart)
// and returns a controller whose notes are sorted by (Target, Lane); the
// sorted position is each note's public ID. An empty chart is valid: the
// controller starts Done. Radii below 0 and negative required-hit counts are
// clamped to 0 before validation; Lanes and the chart are copied so later
// caller mutation never leaks in.
func NewNoteLane(cfg NoteLaneConfig, chart []ChartNote) (*NoteLane, error) {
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
	if cfg.RequiredGreat < 0 {
		cfg.RequiredGreat = 0
	}
	if cfg.RequiredPerfect < 0 {
		cfg.RequiredPerfect = 0
	}

	if len(cfg.Lanes) == 0 {
		return nil, fmt.Errorf("%w: no lanes", ErrNoteLaneConfig)
	}
	seen := make(map[Slot]int, len(cfg.Lanes))
	for i, lb := range cfg.Lanes {
		if !lb.Slot.Valid() {
			return nil, fmt.Errorf("%w: lane %d slot %v invalid", ErrNoteLaneConfig, i, lb.Slot)
		}
		if lb.Travel <= 0 {
			return nil, fmt.Errorf("%w: lane %d travel %d must be > 0", ErrNoteLaneConfig, i, lb.Travel)
		}
		if prev, dup := seen[lb.Slot]; dup {
			return nil, fmt.Errorf("%w: slot %v bound to lane %d and %d", ErrNoteLaneConfig, lb.Slot, prev, i)
		}
		seen[lb.Slot] = i
	}
	if cfg.Perfect > cfg.Great || cfg.Great > cfg.Good || cfg.Good > cfg.Poor {
		return nil, fmt.Errorf("%w: quality radii must be non-decreasing", ErrNoteLaneConfig)
	}
	if cfg.Poor < 1 {
		return nil, fmt.Errorf("%w: poor radius must be >= 1", ErrNoteLaneConfig)
	}
	cfg.Lanes = append([]LaneBinding(nil), cfg.Lanes...)

	sorted := append([]ChartNote(nil), chart...)
	dup := make(map[[2]int]struct{}, len(sorted))
	for i, cn := range sorted {
		if cn.Lane < 0 || cn.Lane >= len(cfg.Lanes) {
			return nil, fmt.Errorf("%w: note %d lane %d out of range", ErrNoteLaneChart, i, cn.Lane)
		}
		if cn.Target < cfg.Lanes[cn.Lane].Travel {
			return nil, fmt.Errorf("%w: note %d lane %d target %d starts before frame 0", ErrNoteLaneChart, i, cn.Lane, cn.Target)
		}
		key := [2]int{cn.Lane, cn.Target}
		if _, seen := dup[key]; seen {
			return nil, fmt.Errorf("%w: duplicate note lane %d target %d", ErrNoteLaneChart, cn.Lane, cn.Target)
		}
		dup[key] = struct{}{}
	}
	sort.Slice(sorted, func(a, b int) bool {
		if sorted[a].Target != sorted[b].Target {
			return sorted[a].Target < sorted[b].Target
		}
		return sorted[a].Lane < sorted[b].Lane
	})

	nl := &NoteLane{
		cfg:     cfg,
		quality: DefaultQualityModel(cfg.Perfect, cfg.Great, cfg.Good, cfg.Poor),
		notes:   make([]noteState, 0, len(sorted)),
		enabled: true,
	}
	for _, cn := range sorted {
		travel := cfg.Lanes[cn.Lane].Travel
		nl.notes = append(nl.notes, noteState{
			lane:   cn.Lane,
			target: cn.Target,
			spawn:  cn.Target - travel,
		})
	}
	return nl, nil
}

// Update advances one frame. Press phase first (lanes ascending, one poll per
// bound slot) judging the nearest ACTIVE note, then the auto-miss phase
// (lanes ascending; at most one note per lane per frame whose late offset
// reaches cfg.Poor auto-misses). Disabled controllers and completed runs
// early-return: no input, no auto-miss, no frame advance.
func (n *NoteLane) Update() {
	if !n.enabled || n.Done() {
		return
	}
	f := n.frames
	for i := range n.cfg.Lanes {
		if Current().JustPressed(n.cfg.Lanes[i].Slot) {
			n.judgePress(i, f)
		}
	}
	for i := range n.cfg.Lanes {
		for j := range n.notes {
			nt := &n.notes[j]
			if nt.lane != i || nt.resolved {
				continue
			}
			// First unresolved note of the lane in Target order: spawns rise
			// with targets (per-lane travel is fixed), so no later note can be
			// late while this one is not — break either way.
			if nt.spawn <= f && f-nt.target >= n.cfg.Poor {
				n.resolveAuto(j, f)
			}
			break
		}
	}
	n.frames++
}

// judgePress scores one press edge on lane at frame f against the lane's
// queue-head note: the earliest unresolved ACTIVE (spawned) note in Target
// order. Per-lane travel is fixed, so within a lane spawns rise with targets:
// while the head note is open no later note can be hit yet (a later note only
// becomes the lane's candidate after the earlier one resolves), and a press
// before the head has spawned always finds no candidate. No candidate →
// empty press (NoteID -1, offset 0, tier 0). A head note at tier 0 (offset
// beyond the outermost band) is an empty press that leaves it open; tier > 0
// consumes it exactly once.
func (n *NoteLane) judgePress(lane, f int) {
	cand := -1
	for j := range n.notes {
		nt := &n.notes[j]
		if nt.lane != lane || nt.resolved {
			continue
		}
		if nt.spawn <= f {
			cand = j
		}
		break
	}
	if cand < 0 {
		n.presses = append(n.presses, NotePress{Lane: lane, NoteID: -1, Offset: 0, Tier: int(TierMiss), Consumed: false})
		return
	}
	off := f - n.notes[cand].target
	tier := n.quality.Tier(off)
	if tier > 0 {
		n.resolvePress(cand, off, tier)
		n.presses = append(n.presses, NotePress{Lane: lane, NoteID: cand, Offset: off, Tier: tier, Consumed: true})
		return
	}
	n.presses = append(n.presses, NotePress{Lane: lane, NoteID: cand, Offset: off, Tier: int(TierMiss), Consumed: false})
}

// resolvePress marks note idx resolved by a qualifying press and records the
// result plus target counters.
func (n *NoteLane) resolvePress(idx, off, tier int) {
	nt := &n.notes[idx]
	nt.resolved = true
	nt.tier = tier
	nt.offset = off
	n.resolved++
	n.results = append(n.results, NoteLaneResult{NoteID: idx, Lane: nt.lane, Tier: tier, Offset: off})
	if tier >= int(TierGreat) {
		n.greatOrHits++
	}
	if tier == int(TierPerfect) {
		n.perfectHits++
	}
}

// resolveAuto marks note idx auto-missed at frame f (late offset == cfg.Poor).
// Auto-missed notes never count toward the target hits.
func (n *NoteLane) resolveAuto(idx, f int) {
	nt := &n.notes[idx]
	off := f - nt.target
	nt.resolved = true
	nt.auto = true
	nt.offset = off
	n.resolved++
	n.results = append(n.results, NoteLaneResult{NoteID: idx, Lane: nt.lane, Tier: int(TierMiss), Offset: off, Auto: true})
}

// Done reports whether every note is resolved (consumed or auto-missed); an
// empty chart is done immediately. Upcoming (NotSpawned) notes still block
// Done.
func (n *NoteLane) Done() bool { return n.resolved == len(n.notes) }

// Frame returns the number of processed Update calls (frozen while disabled
// or done).
func (n *NoteLane) Frame() int { return n.frames }

// Lanes returns a copy of the lane bindings.
func (n *NoteLane) Lanes() []LaneBinding {
	return append([]LaneBinding(nil), n.cfg.Lanes...)
}

// Notes returns a copy of the read-state rows in ID order (sorted Target,
// Lane).
func (n *NoteLane) Notes() []NoteView {
	views := make([]NoteView, len(n.notes))
	for i := range n.notes {
		nt := &n.notes[i]
		views[i] = NoteView{
			ID:       i,
			Lane:     nt.lane,
			Target:   nt.target,
			Travel:   n.cfg.Lanes[nt.lane].Travel,
			Spawn:    nt.spawn,
			Resolved: nt.resolved,
			Tier:     nt.tier,
			Offset:   nt.offset,
			Auto:     nt.auto,
		}
	}
	return views
}

// ActiveNotes returns the IDs of lane's unresolved AND spawned notes (Target
// asc); an invalid lane returns nil.
func (n *NoteLane) ActiveNotes(lane int) []int {
	if lane < 0 || lane >= len(n.cfg.Lanes) {
		return nil
	}
	var ids []int
	for j := range n.notes {
		nt := &n.notes[j]
		if nt.lane == lane && !nt.resolved && nt.spawn <= n.frames {
			ids = append(ids, j)
		}
	}
	return ids
}

// UpcomingNotes returns the IDs of lane's unresolved AND not-yet-spawned
// notes (Target asc); an invalid lane returns nil.
func (n *NoteLane) UpcomingNotes(lane int) []int {
	if lane < 0 || lane >= len(n.cfg.Lanes) {
		return nil
	}
	var ids []int
	for j := range n.notes {
		nt := &n.notes[j]
		if nt.lane == lane && !nt.resolved && nt.spawn > n.frames {
			ids = append(ids, j)
		}
	}
	return ids
}

// Results returns a copy of the per-note resolutions in resolution order.
func (n *NoteLane) Results() []NoteLaneResult {
	return append([]NoteLaneResult(nil), n.results...)
}

// Presses returns a copy of every press edge in occurrence order.
func (n *NoteLane) Presses() []NotePress {
	return append([]NotePress(nil), n.presses...)
}

// GreatOrBetterHits returns the count of consumed notes with tier >=
// TierGreat (perfect hits count here too).
func (n *NoteLane) GreatOrBetterHits() int { return n.greatOrHits }

// PerfectHits returns the count of consumed notes with tier == TierPerfect.
func (n *NoteLane) PerfectHits() int { return n.perfectHits }

// Progress returns the run cursor ratio over the chart timeline (last target
// plus the Poor window, i.e. the frame the final note auto-misses), clamped to
// [0,1]. An empty chart reports 1. The value is for timer bars: it freezes at
// the chart end because Update stops advancing frames once Done.
func (n *NoteLane) Progress() float64 {
	if len(n.notes) == 0 {
		return 1
	}
	span := n.cfg.Poor
	for i := range n.notes {
		if n.notes[i].target > span {
			span = n.notes[i].target
		}
	}
	if span <= 0 {
		return 1
	}
	p := float64(n.frames) / float64(span)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// windowHeight maps a lane's timing window (2*Poor frames) onto the lane's
// pixel travel so the drawn note rectangle and hit band cover exactly the
// frames that judge as a hit. Always at least 2px; span<=0 or travel<=0 → 2.
func (n *NoteLane) windowHeight(span, travel int) int {
	if span <= 0 || travel <= 0 {
		return 2
	}
	h := (2 * n.cfg.Poor * span) / travel
	if h < 2 {
		h = 2
	}
	return h
}

// TargetsMet reports whether the run is Done and both required-hit targets are
// met — a deterministic outcome flag, never a win/lose verdict.
func (n *NoteLane) TargetsMet() bool {
	return n.Done() && n.greatOrHits >= n.cfg.RequiredGreat && n.perfectHits >= n.cfg.RequiredPerfect
}

// Reset clears both event streams, note states, target counters and the frame
// counter; lanes, chart and enabled state are preserved (a disabled Reset
// stays frozen).
func (n *NoteLane) Reset() {
	n.presses = nil
	n.results = nil
	n.frames = 0
	n.resolved = 0
	n.greatOrHits = 0
	n.perfectHits = 0
	for i := range n.notes {
		n.notes[i].resolved = false
		n.notes[i].auto = false
		n.notes[i].tier = 0
		n.notes[i].offset = 0
	}
}

// SetEnabled freezes the whole controller when off: Update() early-returns,
// so no input, no auto-miss and no frame advance. Re-enabling resumes exactly
// where it left off.
func (n *NoteLane) SetEnabled(on bool) { n.enabled = on }

// Draw renders the run into r in the Guitar-Hero idiom: per-lane strips, a
// hit BAND (a rectangle, not a hairline) at the bottom whose height equals the
// lane's judgement window mapped to pixels, and a filled note RECTANGLE per
// ACTIVE (spawned, unresolved) note whose vertical position interpolates from
// the lane top at its spawn frame until its centre reaches the hit line at its
// target frame. Because a note's height is the same window mapping as the
// band, the two overlap exactly while the note is inside the hit window, so
// the player can see the timing by eye. Reads state only, never mutates;
// colours are params. Nil dst, nil receiver, an empty/too-narrow rect and an
// empty chart are safe no-ops.
func (n *NoteLane) Draw(dst *ebiten.Image, r image.Rectangle, track, hit, marker color.Color) {
	if dst == nil || r.Empty() || n == nil || len(n.cfg.Lanes) == 0 || r.Dx() < len(n.cfg.Lanes) {
		return
	}
	w := r.Dx() / len(n.cfg.Lanes)
	hitY := r.Max.Y - 1
	span := hitY - r.Min.Y
	for i := range n.cfg.Lanes {
		lr := image.Rect(r.Min.X+i*w, r.Min.Y, r.Min.X+(i+1)*w, r.Max.Y)
		DrawLaneStrip(dst, lr, track)
		bandH := n.windowHeight(span, n.cfg.Lanes[i].Travel)
		bandTop := hitY - bandH/2
		if bandTop < lr.Min.Y {
			bandTop = lr.Min.Y
		}
		DrawRectFilled(dst, image.Rect(lr.Min.X+1, bandTop, lr.Max.X-1, bandTop+bandH), hit)
		DrawHLine(dst, lr.Min.X, lr.Max.X-1, hitY, hit)
	}
	f := n.frames
	for j := range n.notes {
		nt := &n.notes[j]
		if nt.resolved || nt.spawn > f {
			continue
		}
		travel := n.cfg.Lanes[nt.lane].Travel
		p := float64(f-nt.spawn) / float64(travel)
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		y := r.Min.Y + int(p*float64(span))
		noteH := n.windowHeight(span, travel)
		minX := r.Min.X + nt.lane*w
		maxX := r.Min.X + (nt.lane+1)*w
		pad := w / 5
		DrawRectFilled(dst, image.Rect(minX+pad, y-noteH/2, maxX-pad, y-noteH/2+noteH), marker)
	}
}

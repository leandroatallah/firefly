package qte

// Red-phase tests for SPEC §1-§5 of story 122-qte-note-lane (note_lane.go,
// not yet implemented): the NoteLane scrolling-lanes controller over the 118
// primitives. Notes travel down per-lane toward a hit line; a press on a
// lane's bound slot at frame F judges that lane's nearest ACTIVE (spawned,
// unresolved) note by signed offset F - Target through DefaultQualityModel;
// tier > 0 consumes exactly once, a tier-0 press is an empty-press event
// (note stays open) and an unresolved note whose offset reaches cfg.Poor
// late-side auto-misses exactly once. Two streams: Presses() (every press
// edge incl. empties, occurrence order) and Results() (per-note resolution,
// replay order). NoteIDs are the internal (Target, Lane) sort positions.
// NewNoteLane validates cfg (ErrNoteLaneConfig) and chart (ErrNoteLaneChart)
// via errors.Is-comparable sentinels and returns (*NoteLane, error).
//
// Input arrives through fakeSource edges cleared between frames (press/
// release); the source stack is drained via resetSource. No real time — frame
// counts are Update() calls. Helpers follow the tap idiom: nlPressAt idles n
// Updates from the current position then lands one press (relative counts;
// comments give the absolute press frame). Radii shorthand p2/g4/b6/po10 →
// tiers: |off| 0-1 perfect, 2-3 great, 4-5 good, 6-9 poor, ≥10 miss; auto-miss
// edge = offset 10.
//
// Spec-fidelity notes (SPEC-internal slips resolved toward §1/§3 semantics):
//   - NL-11 second press (frame 26, offset -4) resolves Good, not Great: -4 is
//     in the 4-5 good band of the spec's own quality table.
//   - NL-13 re-press on a resolved lane reports offset 0 (NotePress contract:
//     "0 when NoteID == -1"); SPEC's printed "1" would break §1/§3.
//   - NL-8's early miss press is landed on a spawned note (per-lane Travel 15
//     → spawn 5) so it scores {0,0,-15,0,false} per §3's ACTIVE-candidate rule
//     (press candidates are spawned notes only; see NOTES §1).
//   - NL-20 pixel probes are no-panic headless smokes: ebiten.Image.At()
//     triggers a GPU ReadPixels flush that panics before ebiten.RunGame — the
//     same approved deviation as view_test.go / zone_test.go.

import (
	"errors"
	"image"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// nlCfg returns the SPEC §5 default config: lane0 SlotA Travel10, lane1 SlotB
// Travel10, radii 2/4/6/10 (auto-miss edge = offset 10); callers override.
func nlCfg() NoteLaneConfig {
	return NoteLaneConfig{
		Lanes: []LaneBinding{
			{Slot: SlotA, Travel: 10},
			{Slot: SlotB, Travel: 10},
		},
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
}

// nlHarness installs a fake source and returns a fresh NoteLane + source,
// failing the test when NewNoteLane rejects the config/chart.
func nlHarness(t *testing.T, cfg NoteLaneConfig, chart []ChartNote) (*NoteLane, *fakeSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeSource()
	SetSource(fs)
	nl, err := NewNoteLane(cfg, chart)
	if err != nil {
		t.Fatalf("NewNoteLane() unexpected error: %v", err)
	}
	return nl, fs
}

// laneSlot returns the bound Slot of lane index i (public Lanes read).
func laneSlot(nl *NoteLane, lane int) Slot {
	return nl.Lanes()[lane].Slot
}

// nlIdle advances n Updates with no press armed.
func nlIdle(nl *NoteLane, n int) {
	for i := 0; i < n; i++ {
		nl.Update()
	}
}

// nlPress arms a one-frame press edge on lane's slot, advances one Update and
// clears the edge (a real KeyboardSource reports JustPressed one frame only).
func nlPress(nl *NoteLane, fs *fakeSource, lane int) {
	s := laneSlot(nl, lane)
	fs.press(s)
	nl.Update()
	fs.release(s)
}

// nlPressAt idles n Updates from the current position, then lands one press on
// the frame the counter reached (tap idiom; absolute press frame in comments).
func nlPressAt(nl *NoteLane, fs *fakeSource, n, lane int) {
	nlIdle(nl, n)
	nlPress(nl, fs, lane)
}

// nlChordAt idles n Updates, then presses every lane's slot in lane order on
// the same Update (JustPressed edges all present in one frame).
func nlChordAt(nl *NoteLane, fs *fakeSource, n int, lanes []int) {
	nlIdle(nl, n)
	for _, l := range lanes {
		fs.press(laneSlot(nl, l))
	}
	nl.Update()
	for _, l := range lanes {
		fs.release(laneSlot(nl, l))
	}
}

// wantNLResults asserts the results stream exactly matches want (elementwise,
// so empty equals nil).
func wantNLResults(t *testing.T, got, want []NoteLaneResult) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Results() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Results() = %+v, want %+v", got, want)
		}
	}
}

// wantNLPresses asserts the press stream exactly matches want (elementwise).
func wantNLPresses(t *testing.T, got, want []NotePress) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Presses() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Presses() = %+v, want %+v", got, want)
		}
	}
}

// wantNLNotes asserts the read-state rows exactly match want (elementwise).
func wantNLNotes(t *testing.T, got, want []NoteView) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Notes() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Notes() = %+v, want %+v", got, want)
		}
	}
}

// wantNLIDs asserts an ID slice matches want (elementwise).
func wantNLIDs(t *testing.T, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// NL-1 [AC-2/3]: valid construction sorts the chart copy by (Target, Lane) and
// assigns NoteIDs from the sorted position regardless of input order.
func TestNoteLane_ValidConstruction(t *testing.T) {
	cfg := nlCfg()
	chart := []ChartNote{
		{Lane: 0, Target: 30}, // unsorted input: ids must follow the sort
		{Lane: 1, Target: 20},
		{Lane: 0, Target: 20},
	}
	nl, _ := nlHarness(t, cfg, chart)

	if got := nl.Frame(); got != 0 {
		t.Fatalf("Frame() = %v, want 0", got)
	}
	if nl.Done() {
		t.Fatal("Done() = true, want false (notes unresolved)")
	}
	wantNLNotes(t, nl.Notes(), []NoteView{
		{ID: 0, Lane: 0, Target: 20, Travel: 10, Spawn: 10},
		{ID: 1, Lane: 1, Target: 20, Travel: 10, Spawn: 10},
		{ID: 2, Lane: 0, Target: 30, Travel: 10, Spawn: 20},
	})
	if got := nl.Lanes(); len(got) != 2 || got[0] != (LaneBinding{Slot: SlotA, Travel: 10}) || got[1] != (LaneBinding{Slot: SlotB, Travel: 10}) {
		t.Fatalf("Lanes() = %+v, want the two configured bindings", got)
	}
	wantNLIDs(t, nl.ActiveNotes(0), []int{})       // nothing spawned at frame 0
	wantNLIDs(t, nl.UpcomingNotes(0), []int{0, 2}) // lane0 targets 20, 30 asc
	wantNLIDs(t, nl.UpcomingNotes(1), []int{1})
	wantNLPresses(t, nl.Presses(), nil)
	wantNLResults(t, nl.Results(), nil)
}

// NL-2 [AC-2]: invalid configs are rejected deterministically with an
// errors.Is(ErrNoteLaneConfig)-comparable error.
func TestNoteLane_ConfigRejects(t *testing.T) {
	cfg := nlCfg()
	cases := []struct {
		name string
		cfg  NoteLaneConfig
	}{
		{"no lanes", NoteLaneConfig{Perfect: 2, Great: 4, Good: 6, Poor: 10}},
		{"lane slot invalid", NoteLaneConfig{Lanes: []LaneBinding{{Slot: Slot(99), Travel: 10}}}},
		{"travel zero", NoteLaneConfig{Lanes: []LaneBinding{{Slot: SlotA, Travel: 0}}}},
		{"travel negative", NoteLaneConfig{Lanes: []LaneBinding{{Slot: SlotA, Travel: -1}}}},
		{"duplicate slot binding", NoteLaneConfig{Lanes: []LaneBinding{
			{Slot: SlotA, Travel: 10},
			{Slot: SlotA, Travel: 10},
		}}},
		{"radii not non-decreasing", func() NoteLaneConfig {
			c := cfg
			c.Good = 3 // 4 (Great) > 3 (Good) breaks Perfect<=Great<=Good<=Poor
			return c
		}()},
		{"poor below one", NoteLaneConfig{
			Lanes:   []LaneBinding{{Slot: SlotA, Travel: 10}},
			Perfect: 0, Great: 0, Good: 0, Poor: 0,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewNoteLane(c.cfg, nil)
			if !errors.Is(err, ErrNoteLaneConfig) {
				t.Fatalf("NewNoteLane() error = %v, want errors.Is(err, ErrNoteLaneConfig)", err)
			}
		})
	}
}

// NL-2 [AC-2] normalization: negative radii and negative required-hit counts
// clamp to 0 before the non-decreasing check; such configs construct.
func TestNoteLane_ConfigNormalization(t *testing.T) {
	cfg := nlCfg()
	cfg.Perfect = -1 // → 0, still non-decreasing 0<=4<=6<=10
	cfg.RequiredGreat = -2
	cfg.RequiredPerfect = -3
	nl, _ := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})
	if nl.Done() {
		t.Fatal("Done() = true, want false")
	}
	nlIdle(nl, 1) // enabled by default: a valid controller advances
	if got := nl.Frame(); got != 1 {
		t.Fatalf("Frame() after one Update = %v, want 1 (enabled default)", got)
	}
}

// NL-3 [AC-3]: invalid chart notes are rejected with an
// errors.Is(ErrNoteLaneChart)-comparable error.
func TestNoteLane_ChartRejects(t *testing.T) {
	cfg := nlCfg()
	cases := []struct {
		name  string
		chart []ChartNote
	}{
		{"lane negative", []ChartNote{{Lane: -1, Target: 20}}},
		{"lane out of range", []ChartNote{{Lane: 2, Target: 20}}},
		{"lane equals lane count", []ChartNote{{Lane: 2, Target: 30}}},
		{"target before spawn", []ChartNote{{Lane: 0, Target: 9}}}, // 9 < travel 10
		{"negative target", []ChartNote{{Lane: 0, Target: -5}}},
		{"duplicate lane target", []ChartNote{{Lane: 0, Target: 20}, {Lane: 0, Target: 20}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewNoteLane(cfg, c.chart)
			if !errors.Is(err, ErrNoteLaneChart) {
				t.Fatalf("NewNoteLane() error = %v, want errors.Is(err, ErrNoteLaneChart)", err)
			}
		})
	}
}

// NL-4 [AC-3 edge]: same target across different lanes is a valid chord; an
// empty chart is valid, immediately Done, and every subsequent Update/press is
// an inert no-op with Frame frozen at 0.
func TestNoteLane_ChordAndEmptyChartValid(t *testing.T) {
	t.Run("same target different lanes", func(t *testing.T) {
		cfg := nlCfg()
		nl, _ := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}})
		if nl.Done() {
			t.Fatal("Done() = true, want false")
		}
		if got := len(nl.Notes()); got != 2 {
			t.Fatalf("len(Notes()) = %v, want 2", got)
		}
	})

	t.Run("empty chart done inert", func(t *testing.T) {
		cfg := nlCfg()
		nl, fs := nlHarness(t, cfg, nil)
		if !nl.Done() {
			t.Fatal("Done() = false, want true for empty chart")
		}
		if got := nl.Frame(); got != 0 {
			t.Fatalf("Frame() = %v, want 0", got)
		}
		nlIdle(nl, 5)
		nlPress(nl, fs, 0)
		if got := nl.Frame(); got != 0 {
			t.Fatalf("Frame() after inert Updates = %v, want 0 (frozen at Done)", got)
		}
		wantNLPresses(t, nl.Presses(), nil)
		wantNLResults(t, nl.Results(), nil)
		wantNLIDs(t, nl.ActiveNotes(0), []int{})
		wantNLIDs(t, nl.UpcomingNotes(0), []int{})
	})
}

// NL-5 [AC-4/8]: deterministic per-frame advance with read-state splits: a
// note is Upcoming until its spawn frame (Target - Travel) and Active from
// spawn onward; idle Updates never resolve it.
func TestNoteLane_DeterministicAdvance(t *testing.T) {
	cfg := nlCfg()
	nl, _ := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}}) // spawn 10

	nlIdle(nl, 5)
	if got := nl.Frame(); got != 5 {
		t.Fatalf("Frame() = %v, want 5", got)
	}
	wantNLIDs(t, nl.ActiveNotes(0), []int{})    // spawn 10 > 5
	wantNLIDs(t, nl.UpcomingNotes(0), []int{0}) // still pre-spawn

	nlIdle(nl, 5)
	if got := nl.Frame(); got != 10 {
		t.Fatalf("Frame() = %v, want 10", got)
	}
	wantNLIDs(t, nl.ActiveNotes(0), []int{0}) // spawn 10 <= 10
	wantNLIDs(t, nl.UpcomingNotes(0), []int{})
	if nl.Done() {
		t.Fatal("Done() = true, want false (idle never resolves)")
	}
}

// NL-6 [AC-5]: an exact-target press consumes the note once with a perfect
// result, completes the run, and post-Done presses are frozen (no extra
// stream events, frame counter stops).
func TestNoteLane_ExactHitConsumesOnce(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})

	nlPressAt(nl, fs, 20, 0) // press at absolute frame 20
	if !nl.Done() {
		t.Fatal("Done() = false, want true after exact hit")
	}
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 0, Tier: int(TierPerfect), Consumed: true},
	})
	wantNLNotes(t, nl.Notes(), []NoteView{
		{ID: 0, Lane: 0, Target: 20, Travel: 10, Spawn: 10, Resolved: true, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})

	nlPressAt(nl, fs, 4, 0) // press "at frame 24": Done freezes the run
	if got := nl.Frame(); got != 21 {
		t.Fatalf("Frame() after post-Done press = %v, want 21 (frozen)", got)
	}
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 0, Tier: int(TierPerfect), Consumed: true},
	})
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})
}

// NL-7 [AC-5]: band offsets resolve the single note to the mapped tier and
// consume it; exact-radius offsets land on the next band outward (half-open).
// An early miss at the spawn boundary (offset -10) is a tier-0 empty press
// that never consumes and leaves the note open (auto-miss is late-only).
func TestNoteLane_BandOffsets(t *testing.T) {
	cases := []struct {
		name    string
		frame   int
		offset  int
		tier    int
		consume bool
		done    bool
	}{
		{"early miss at spawn", 10, -10, int(TierMiss), false, false},
		{"early great edge", 18, -2, int(TierGreat), true, true},
		{"perfect lower edge", 19, -1, int(TierPerfect), true, true},
		{"perfect exact", 20, 0, int(TierPerfect), true, true},
		{"perfect upper edge", 21, 1, int(TierPerfect), true, true},
		{"great lower edge exact", 22, 2, int(TierGreat), true, true},
		{"great upper edge", 23, 3, int(TierGreat), true, true},
		{"good lower edge exact", 24, 4, int(TierGood), true, true},
		{"good upper edge", 25, 5, int(TierGood), true, true},
		{"poor lower edge exact", 26, 6, int(TierPoor), true, true},
		{"poor upper edge", 29, 9, int(TierPoor), true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := nlCfg()
			nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})
			nlPressAt(nl, fs, c.frame, 0)

			wantNLPresses(t, nl.Presses(), []NotePress{
				{Lane: 0, NoteID: 0, Offset: c.offset, Tier: c.tier, Consumed: c.consume},
			})
			if c.consume {
				wantNLResults(t, nl.Results(), []NoteLaneResult{
					{NoteID: 0, Lane: 0, Tier: c.tier, Offset: c.offset, Auto: false},
				})
			} else {
				wantNLResults(t, nl.Results(), nil)
				wantNLIDs(t, nl.ActiveNotes(0), []int{0}) // note still open
			}
			if got := nl.Done(); got != c.done {
				t.Fatalf("Done() = %v, want %v", got, c.done)
			}
		})
	}
}

// NL-8 [AC-6]: a miss-tier press (offset beyond the outermost band) never
// consumes; the note survives and a later exact press yields exactly one
// resolution. Per-lane Travel 15 (spawn 5) keeps the frame-5 press on a
// spawned note so it reports the miss against NoteID 0 (ACTIVE-candidate rule).
func TestNoteLane_MissPressNeverConsumes(t *testing.T) {
	cfg := NoteLaneConfig{
		Lanes:   []LaneBinding{{Slot: SlotA, Travel: 15}},
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}}) // spawn 5

	nlPressAt(nl, fs, 5, 0) // press at frame 5: offset -15 → tier 0
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: -15, Tier: int(TierMiss), Consumed: false},
	})
	wantNLResults(t, nl.Results(), nil)
	if nl.Done() {
		t.Fatal("Done() = true after miss press, want false")
	}

	nlPressAt(nl, fs, 14, 0) // idle frames 6..19, press at frame 20: offset 0
	if !nl.Done() {
		t.Fatal("Done() = false, want true after exact press")
	}
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: -15, Tier: int(TierMiss), Consumed: false},
		{Lane: 0, NoteID: 0, Offset: 0, Tier: int(TierPerfect), Consumed: true},
	})
}

// NL-9 [AC-6]: a press on a lane that holds no notes at all is an empty-press
// event (NoteID -1, offset 0); other lanes' notes are untouched.
func TestNoteLane_EmptyPressNoActiveNote(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 1, Target: 40}}) // lane B only

	nlPressAt(nl, fs, 5, 0) // lane A slot: lane A has no notes
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: -1, Offset: 0, Tier: int(TierMiss), Consumed: false},
	})
	wantNLResults(t, nl.Results(), nil)
	if nl.Done() {
		t.Fatal("Done() = true, want false")
	}
	wantNLIDs(t, nl.UpcomingNotes(1), []int{0}) // lane B note untouched
}

// NL-10 [AC-6]: a wrong-lane slot press never consumes another lane's note —
// slots are unique per lane, so the other lane is judged empty.
func TestNoteLane_WrongLanePressNoConsume(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})

	nlPressAt(nl, fs, 20, 1) // lane B slot at frame 20: lane A note stays open
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 1, NoteID: -1, Offset: 0, Tier: int(TierMiss), Consumed: false},
	})
	wantNLResults(t, nl.Results(), nil)
	if nl.Done() {
		t.Fatal("Done() = true, want false")
	}
	wantNLIDs(t, nl.ActiveNotes(0), []int{0}) // lane A note still active
}

// NL-11 [AC-5 edge]: with two unresolved same-lane notes in-window the nearest
// by |offset| is judged; on a tie the earlier target wins, and the second note
// is judged by its own offset on a later press.
func TestNoteLane_NearestTieEarlierTarget(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 0, Target: 30}})

	nlPressAt(nl, fs, 25, 0) // frame 25: +5 (note 20) vs -5 (note 30) → tie → target 20
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierGood), Offset: 5, Auto: false},
	})
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 5, Tier: int(TierGood), Consumed: true},
	})
	wantNLIDs(t, nl.ActiveNotes(0), []int{1}) // note 30 remains

	nlPress(nl, fs, 0) // press at frame 26: remaining note target 30, offset -4
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierGood), Offset: 5, Auto: false},
		{NoteID: 1, Lane: 0, Tier: int(TierGood), Offset: -4, Auto: false},
	})
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 5, Tier: int(TierGood), Consumed: true},
		{Lane: 0, NoteID: 1, Offset: -4, Tier: int(TierGood), Consumed: true},
	})
	if !nl.Done() {
		t.Fatal("Done() = false, want true after both notes resolved")
	}
}

// NL-12 [AC-5/8]: chord notes at the same target frame in different lanes are
// judged independently when both slot edges arrive in the same Update, in lane
// ascending order.
func TestNoteLane_ChordIndependentJudgement(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}})

	nlChordAt(nl, fs, 20, []int{0, 1}) // both JustPressed at frame 20
	if !nl.Done() {
		t.Fatal("Done() = false, want true after chord hits")
	}
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
		{NoteID: 1, Lane: 1, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 0, Tier: int(TierPerfect), Consumed: true},
		{Lane: 1, NoteID: 1, Offset: 0, Tier: int(TierPerfect), Consumed: true},
	})
}

// NL-13 [AC-6 edge]: a re-press on a lane whose note is already resolved while
// the run is still active is a no-op on the note and reports an empty-press
// event (NoteID -1, offset 0 per §1).
func TestNoteLane_RepressResolvedEmptyPress(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}})

	nlPressAt(nl, fs, 20, 0) // lane A note consumed at frame 20
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})

	nlPress(nl, fs, 0) // press at frame 21: lane A holds no active note
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 0, Tier: int(TierPerfect), Consumed: true},
		{Lane: 0, NoteID: -1, Offset: 0, Tier: int(TierMiss), Consumed: false},
	})
	wantNLResults(t, nl.Results(), []NoteLaneResult{ // unchanged
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
	})
	if nl.Done() {
		t.Fatal("Done() = true, want false (lane B note unresolved)")
	}
}

// NL-14 [AC-7]: an unresolved note auto-misses exactly once when its late
// offset reaches cfg.Poor (recorded offset == Poor, tier 0, Auto); a later
// press never judges a resolved note and the frozen run adds nothing.
func TestNoteLane_AutoMissExactlyOnce(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})

	nlIdle(nl, 31) // updates process frames 0..30; auto fires at frame 30 (30-20 == 10)
	if !nl.Done() {
		t.Fatal("Done() = false, want true after auto-miss")
	}
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierMiss), Offset: cfg.Poor, Auto: true},
	})
	wantNLPresses(t, nl.Presses(), nil)
	wantNLIDs(t, nl.ActiveNotes(0), []int{})
	wantNLIDs(t, nl.UpcomingNotes(0), []int{})

	nlPressAt(nl, fs, 4, 0) // press "at frame 35": Done frozen, note resolved
	wantNLPresses(t, nl.Presses(), nil)
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierMiss), Offset: cfg.Poor, Auto: true},
	})
}

// NL-15 [AC-7/6]: press phase precedes the auto-miss phase in a frame, so an
// offset-Poor press is an empty press followed by the same-frame auto-miss.
func TestNoteLane_PoorBoundaryPressThenAuto(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})

	nlPressAt(nl, fs, 30, 0) // frame 30: offset +10 → tier 0 empty; auto same Update
	if !nl.Done() {
		t.Fatal("Done() = false, want true after auto-miss")
	}
	wantNLPresses(t, nl.Presses(), []NotePress{
		{Lane: 0, NoteID: 0, Offset: 10, Tier: int(TierMiss), Consumed: false},
	})
	wantNLResults(t, nl.Results(), []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierMiss), Offset: 10, Auto: true},
	})
}

// NL-16 [AC-8]: per-lane travel shapes the read state — ActiveNotes/
// UpcomingNotes/Notes reflect each lane's own spawn frame (Target - Travel).
func TestNoteLane_PerLaneTravelReads(t *testing.T) {
	cfg := NoteLaneConfig{
		Lanes: []LaneBinding{
			{Slot: SlotA, Travel: 10},
			{Slot: SlotB, Travel: 5},
		},
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
	nl, _ := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}})

	nlIdle(nl, 12)
	if got := nl.Frame(); got != 12 {
		t.Fatalf("Frame() = %v, want 12", got)
	}
	wantNLIDs(t, nl.ActiveNotes(0), []int{0}) // lane0 spawn 10 <= 12
	wantNLIDs(t, nl.UpcomingNotes(0), []int{})
	wantNLIDs(t, nl.ActiveNotes(1), []int{}) // lane1 spawn 15 > 12
	wantNLIDs(t, nl.UpcomingNotes(1), []int{1})
	wantNLNotes(t, nl.Notes(), []NoteView{
		{ID: 0, Lane: 0, Target: 20, Travel: 10, Spawn: 10},
		{ID: 1, Lane: 1, Target: 20, Travel: 5, Spawn: 15},
	})
	wantNLPresses(t, nl.Presses(), nil)
	wantNLResults(t, nl.Results(), nil)
}

// NL-17 [AC-9]: GreatOrBetterHits/PerfectHits are independent counters over
// consumed notes (perfect counts toward both) and TargetsMet is a
// deterministic flag evaluated at Done — satisfied counts never pre-empt the
// run, and unmet counts at Done never fake a win.
func TestNoteLane_TargetsMetFlag(t *testing.T) {
	t.Run("met at Done", func(t *testing.T) {
		cfg := nlCfg()
		cfg.RequiredGreat = 2
		cfg.RequiredPerfect = 1
		nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 0, Target: 30}, {Lane: 0, Target: 40}})

		nlPressAt(nl, fs, 20, 0) // note 0 perfect
		nlPressAt(nl, fs, 9, 0)  // idle frames 21..29, press at frame 30: perfect
		if got := nl.GreatOrBetterHits(); got != 2 {
			t.Fatalf("GreatOrBetterHits() = %v, want 2", got)
		}
		if got := nl.PerfectHits(); got != 2 {
			t.Fatalf("PerfectHits() = %v, want 2", got)
		}
		if nl.TargetsMet() {
			t.Fatal("TargetsMet() = true before Done, want false")
		}
		if nl.Done() {
			t.Fatal("Done() = true before last note, want false")
		}

		nlPressAt(nl, fs, 9, 0) // idle frames 31..39, press at frame 40: perfect → Done
		if !nl.Done() {
			t.Fatal("Done() = false, want true")
		}
		if got := nl.GreatOrBetterHits(); got != 3 {
			t.Fatalf("GreatOrBetterHits() = %v, want 3", got)
		}
		if got := nl.PerfectHits(); got != 3 {
			t.Fatalf("PerfectHits() = %v, want 3", got)
		}
		if !nl.TargetsMet() {
			t.Fatal("TargetsMet() = false at Done, want true")
		}
	})

	t.Run("unmet at Done is deterministic flag", func(t *testing.T) {
		cfg := nlCfg()
		cfg.RequiredGreat = 1
		cfg.RequiredPerfect = 0
		nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 0, Target: 30}})

		nlPressAt(nl, fs, 29, 0) // note 0: offset +9 → poor (below Great)
		wantNLResults(t, nl.Results(), []NoteLaneResult{
			{NoteID: 0, Lane: 0, Tier: int(TierPoor), Offset: 9, Auto: false},
		})

		nlIdle(nl, 11) // frames 30..40: note 1 auto-misses at frame 40
		if !nl.Done() {
			t.Fatal("Done() = false, want true after auto-miss")
		}
		wantNLResults(t, nl.Results(), []NoteLaneResult{
			{NoteID: 0, Lane: 0, Tier: int(TierPoor), Offset: 9, Auto: false},
			{NoteID: 1, Lane: 0, Tier: int(TierMiss), Offset: 10, Auto: true},
		})
		if got := nl.GreatOrBetterHits(); got != 0 {
			t.Fatalf("GreatOrBetterHits() = %v, want 0", got)
		}
		if got := nl.PerfectHits(); got != 0 {
			t.Fatalf("PerfectHits() = %v, want 0", got)
		}
		if nl.TargetsMet() {
			t.Fatal("TargetsMet() = true with zero Great-or-better hits, want false")
		}
	})
}

// NL-18 [AC-9]: two identical NoteLane instances driven by an identical input
// script replay identical Results/Presses/Notes (determinism); every auto-miss
// offset equals cfg.Poor.
func TestNoteLane_ReplayDeterminism(t *testing.T) {
	cfg := nlCfg()
	chart := []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}, {Lane: 0, Target: 30}, {Lane: 1, Target: 40}}

	run := func() (*NoteLane, []NoteLaneResult, []NotePress, []NoteView) {
		nl, fs := nlHarness(t, cfg, chart)
		nlPressAt(nl, fs, 20, 0) // lane A note 0 perfect
		nlPressAt(nl, fs, 4, 1)  // idle 21..24, press at frame 25: lane B note 1 +5 good
		nlPressAt(nl, fs, 4, 0)  // idle 26..29, press at frame 30: lane A note 2 perfect
		nlIdle(nl, 20)           // frames 31..50: lane B note 3 auto-misses at frame 50
		if !nl.Done() {
			t.Fatalf("Done() = false, want true after script")
		}
		return nl, nl.Results(), nl.Presses(), nl.Notes()
	}

	nlA, resA, pressesA, notesA := run()
	wantNLResults(t, resA, []NoteLaneResult{
		{NoteID: 0, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
		{NoteID: 1, Lane: 1, Tier: int(TierGood), Offset: 5, Auto: false},
		{NoteID: 2, Lane: 0, Tier: int(TierPerfect), Offset: 0, Auto: false},
		{NoteID: 3, Lane: 1, Tier: int(TierMiss), Offset: 10, Auto: true},
	})
	nlB, resB, pressesB, notesB := run()
	if !reflect.DeepEqual(resA, resB) {
		t.Fatalf("Results() replay mismatch:\nA %+v\nB %+v", resA, resB)
	}
	if !reflect.DeepEqual(pressesA, pressesB) {
		t.Fatalf("Presses() replay mismatch:\nA %+v\nB %+v", pressesA, pressesB)
	}
	if !reflect.DeepEqual(notesA, notesB) {
		t.Fatalf("Notes() replay mismatch:\nA %+v\nB %+v", notesA, notesB)
	}
	for _, r := range resA {
		if r.Auto && r.Offset != cfg.Poor {
			t.Fatalf("auto result %+v offset = %v, want cfg.Poor %v", r, r.Offset, cfg.Poor)
		}
	}
	if !nlA.Done() || !nlB.Done() {
		t.Fatal("Done() = false on a finished replay run, want true")
	}
}

// NL-19 [AC-4/11]: SetEnabled(false) freezes input, auto-miss and Frame;
// re-enabling resumes at the same frame; Reset() clears streams, note states
// and Frame and preserves enabled, so replaying the same script yields an
// identical run; a Reset while disabled stays frozen.
func TestNoteLane_DisableResetFreeze(t *testing.T) {
	t.Run("disable freeze resume replay", func(t *testing.T) {
		cfg := nlCfg()
		nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})

		script := func() []NoteLaneResult {
			nlIdle(nl, 15) // frame 15, note spawned and open
			nl.SetEnabled(false)
			nlPress(nl, fs, 0) // press ignored while disabled
			nlIdle(nl, 10)     // would auto-miss at frame 30 if running
			if got := nl.Frame(); got != 15 {
				t.Fatalf("Frame() while disabled = %v, want 15 (frozen)", got)
			}
			wantNLPresses(t, nl.Presses(), nil)
			if nl.Done() {
				t.Fatal("Done() = true while disabled, want false")
			}
			nl.SetEnabled(true)
			nlIdle(nl, 16) // frames 15..30: auto-miss fires at frame 30
			if !nl.Done() {
				t.Fatal("Done() = false after re-enable resume, want true")
			}
			if got := nl.Frame(); got != 31 {
				t.Fatalf("Frame() after auto-miss = %v, want 31", got)
			}
			return nl.Results()
		}

		first := script()
		wantNLResults(t, first, []NoteLaneResult{
			{NoteID: 0, Lane: 0, Tier: int(TierMiss), Offset: 10, Auto: true},
		})

		nl.Reset() // enabled preserved: replay must resolve again
		if nl.Done() {
			t.Fatal("Done() = true after Reset, want false")
		}
		if got := nl.Frame(); got != 0 {
			t.Fatalf("Frame() after Reset = %v, want 0", got)
		}
		wantNLPresses(t, nl.Presses(), nil)
		wantNLResults(t, nl.Results(), nil)
		wantNLNotes(t, nl.Notes(), []NoteView{
			{ID: 0, Lane: 0, Target: 20, Travel: 10, Spawn: 10},
		})

		second := script()
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("replay mismatch after Reset:\nfirst  %+v\nsecond %+v", first, second)
		}
	})

	t.Run("disabled reset stays frozen", func(t *testing.T) {
		cfg := nlCfg()
		nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})
		nl.SetEnabled(false)
		nl.Reset()
		nlPress(nl, fs, 0)
		nlIdle(nl, 5)
		if got := nl.Frame(); got != 0 {
			t.Fatalf("Frame() after disabled Reset+press = %v, want 0 (frozen)", got)
		}
		wantNLPresses(t, nl.Presses(), nil)
		wantNLResults(t, nl.Results(), nil)
		if nl.Done() {
			t.Fatal("Done() = true after disabled Reset, want false")
		}
	})
}

// Read guards: invalid lane indices return nil from ActiveNotes/UpcomingNotes.
func TestNoteLane_InvalidLaneReadsNil(t *testing.T) {
	cfg := nlCfg()
	nl, _ := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}})
	if got := nl.ActiveNotes(-1); got != nil {
		t.Fatalf("ActiveNotes(-1) = %v, want nil", got)
	}
	if got := nl.ActiveNotes(2); got != nil {
		t.Fatalf("ActiveNotes(2) = %v, want nil", got)
	}
	if got := nl.UpcomingNotes(-1); got != nil {
		t.Fatalf("UpcomingNotes(-1) = %v, want nil", got)
	}
	if got := nl.UpcomingNotes(99); got != nil {
		t.Fatalf("UpcomingNotes(99) = %v, want nil", got)
	}
}

// Read snapshots: Results/Presses/Notes/Lanes return copies — mutating a
// returned slice never changes controller state.
func TestNoteLane_StreamCopies(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}, {Lane: 1, Target: 20}})
	nlPressAt(nl, fs, 20, 0) // lane A note perfect
	nlPressAt(nl, fs, 0, 1)  // press at frame 21: lane B note offset +1 perfect
	if !nl.Done() {
		t.Fatal("Done() = false, want true")
	}

	res := nl.Results()
	res[0].NoteID = 99
	res[1].Tier = int(TierMiss)
	if got := nl.Results()[0].NoteID; got != 0 {
		t.Fatalf("Results() NoteID after mutating copy = %v, want 0", got)
	}

	presses := nl.Presses()
	presses[0].Consumed = false
	if got := nl.Presses()[0].Consumed; !got {
		t.Fatal("Presses() Consumed after mutating copy = false, want true")
	}

	notes := nl.Notes()
	notes[0].Lane = 99
	if got := nl.Notes()[0].Lane; got != 0 {
		t.Fatalf("Notes() Lane after mutating copy = %v, want 0", got)
	}
	_ = append(notes, NoteView{ID: 42})
	if got := len(nl.Notes()); got != 2 {
		t.Fatalf("len(Notes()) after appending to copy = %v, want 2", got)
	}

	lanes := nl.Lanes()
	lanes[0].Slot = SlotH
	if got := nl.Lanes()[0].Slot; got != SlotA {
		t.Fatalf("Lanes() Slot after mutating copy = %v, want SlotA", got)
	}
}

// NL-20 [AC-10]: Draw reads state only and never mutates. Pixel probes are
// unavailable headless (Image.At panics pre-RunGame — view_test.go §V note),
// so each state/guard is a no-panic smoke: pre-spawn, active mid-run, at the
// hit line, resolved/done, empty chart and the zero-value NoteLane{} plus nil
// dst, empty rect and too-narrow rect guards.
func TestNoteLane_DrawSmoke(t *testing.T) {
	cfg := nlCfg()
	nl, fs := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})
	img := ebiten.NewImage(200, 120)
	r := image.Rect(0, 0, 200, 120)
	empty := image.Rect(0, 0, 0, 0)
	narrow := image.Rect(0, 0, 1, 120) // Dx < len(Lanes) guard

	requireNoPanic(t, "Draw nil dst", func() {
		nl.Draw(nil, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw empty rect", func() {
		nl.Draw(img, empty, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw too-narrow rect", func() {
		nl.Draw(img, narrow, trackNRGBA, lineNRGBA, fillNRGBA)
	})

	requireNoPanic(t, "Draw pre-spawn (frame 0)", func() {
		nl.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	nlIdle(nl, 5) // frame 5: still pre-spawn
	requireNoPanic(t, "Draw pre-spawn (frame 5)", func() {
		nl.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	nlIdle(nl, 5) // frame 10: note spawned, marker at p=0
	requireNoPanic(t, "Draw active marker at top", func() {
		nl.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	nlIdle(nl, 10) // frame 20: marker at the hit line
	requireNoPanic(t, "Draw active marker at hit line", func() {
		nl.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})

	nlPress(nl, fs, 0) // consume the note at frame 20 → Done
	if !nl.Done() {
		t.Fatal("Done() = false, want true after draw-state press")
	}
	requireNoPanic(t, "Draw resolved/done (marker absent)", func() {
		nl.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})

	// Non-divisible rect exercises the leftover-pixel lane-width path.
	odd := image.Rect(0, 0, 201, 120)
	requireNoPanic(t, "Draw non-divisible width", func() {
		nl.Draw(img, odd, trackNRGBA, lineNRGBA, fillNRGBA)
	})

	emptyChart, _ := nlHarness(t, cfg, nil)
	requireNoPanic(t, "Draw empty chart (track only)", func() {
		emptyChart.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})

	var zero NoteLane
	requireNoPanic(t, "Draw zero-value NoteLane", func() {
		zero.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw zero-value nil dst", func() {
		zero.Draw(nil, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
}

// NL-21 [AC-10 edge]: an unresolved note past its target frame (before the
// auto-miss edge) clamps its draw progress to the hit line (p>1 branch). The
// mirrored p<0 clamp is unreachable by construction — Draw skips notes with
// spawn > f, so p >= 0 always — and stays as a defensive guard (same class as
// classify's default). Pixel probes are unavailable headless, so this is a
// no-panic smoke.
func TestNoteLane_DrawPastTargetClampsToHitLine(t *testing.T) {
	cfg := nlCfg()
	nl, _ := nlHarness(t, cfg, []ChartNote{{Lane: 0, Target: 20}})
	img := ebiten.NewImage(200, 120)
	r := image.Rect(0, 0, 200, 120)

	nlIdle(nl, 25) // frame 25: note open (auto-miss at 30), p = 15/10 → clamped to 1
	requireNoPanic(t, "Draw past target (p clamped to 1)", func() {
		nl.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
}

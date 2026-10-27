package qte

// Implementation tests for target.go: the ClickTargets click-on-objects
// controller (story 124). Clicks read the qte.Current() press edge on the
// click slot and hit-test the cursor — via a Positioner type assertion, the
// first consumer of 118's PointerSource/Positioner headroom — against every
// unresolved ACTIVE target (Start <= f < Deadline, half-open). A target's
// centre is a pure function of its chart entry and the frame counter: static
// at From for Travel <= 0, else a truncated integer lerp From → To over
// Travel frames after Start, then a hold at To. Quality is the squared click
// distance to the centre against four ascending squared radii (2/6/12/20 px →
// p²4/g²36/b²144/po²400: d<2 perfect, 2-5 great, 6-11 good, 12-19 poor,
// ≥20 miss); a click that hits nothing records an empty-click ClickMiss that
// never resolves anything, and an unresolved target whose frame reaches its
// Deadline auto-expires exactly once (click phase precedes expiry phase, so
// the Deadline frame is not clickable). Results() replays every record in
// order; Done() = every target resolved. SetEnabled(false) freezes input,
// expiry AND the frame counter; Reset() preserves enabled. Input arrives
// through fakeSource edges cleared between frames; the source stack is drained
// via resetSource. No real time — frame counts are Update() calls.
//
// Plan-fidelity notes (authoritative pseudocode wins over test-case prose):
//   - Radii are sorted ascending and assigned tightest→loosest regardless of
//     config field order (decision 5 mirrors 118), so the "Poor -1 → po² 0"
//     parenthetical only holds when every radius is <= 0; the all-negative
//     subtest covers that intent.
//   - Frame arithmetic follows the Update pseudocode (f := frames pre-inc):
//     an idle-only target with Deadline 5 records its expiry on the Update
//     that processes f == 5 — the sixth idle call.

import (
	"image"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/input/pointer"
	"github.com/hajimehoshi/ebiten/v2"
)

// fakeClickSource is a Source AND Positioner fake: it embeds *fakeSource for
// the promoted Pressed/JustPressed/press/release seam and adds cursor
// coordinates served through Position().
type fakeClickSource struct {
	*fakeSource
	x, y int
}

// Compile-time conformance: the fake satisfies both qte contracts the
// controller consumes (Source + optional Positioner).
var (
	_ Source     = (*fakeClickSource)(nil)
	_ Positioner = (*fakeClickSource)(nil)
)

func newFakeClickSource(x, y int) *fakeClickSource {
	return &fakeClickSource{fakeSource: newFakeSource(), x: x, y: y}
}

// Position implements Positioner.
func (f *fakeClickSource) Position() (int, int) { return f.x, f.y }

// move repositions the cursor without touching button state.
func (f *fakeClickSource) move(x, y int) { f.x, f.y = x, y }

// click repositions the cursor and arms a one-frame SlotA press edge.
func (f *fakeClickSource) click(x, y int) {
	f.move(x, y)
	f.press(SlotA)
}

// release clears the SlotA press edge so a later click arms a fresh edge.
func (f *fakeClickSource) release() { f.fakeSource.release(SlotA) }

// releaseSlot clears an arbitrary slot's press edge (SlotA's own release
// above shadows the promoted fakeSource.release).
func (f *fakeClickSource) releaseSlot(s Slot) { f.fakeSource.release(s) }

// targetCfg returns a config with the reference band radii; callers override
// Targets and fields.
func targetCfg() ClickTargetsConfig {
	return ClickTargetsConfig{
		Slot:    SlotA,
		Perfect: 2, Great: 6, Good: 12, Poor: 20,
	}
}

// staticTarget is shorthand for one fixed chart entry centred at p.
func staticTarget(p image.Point, start, deadline int) ClickTarget {
	return ClickTarget{Start: start, Deadline: deadline, Path: TargetPath{From: p}}
}

// targetHarness installs a pointer-capable fake source and returns a fresh
// ClickTargets + that source.
func targetHarness(t *testing.T, cfg ClickTargetsConfig) (*ClickTargets, *fakeClickSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeClickSource(0, 0)
	SetSource(fs)
	return NewClickTargets(cfg), fs
}

// targetClick clicks (x,y) on SlotA at the current frame and clears the edge.
func targetClick(ct *ClickTargets, fs *fakeClickSource, x, y int) {
	fs.click(x, y)
	ct.Update()
	fs.release()
}

// targetClickAt idles n Updates from the current position, then lands a click
// on the frame the counter reached (absolute press frame in comments).
func targetClickAt(ct *ClickTargets, fs *fakeClickSource, n, x, y int) {
	targetIdle(ct, n)
	targetClick(ct, fs, x, y)
}

// targetClickMiss lands a click-slot press through a non-Positioner source
// (plain fakeSource has no Position) at the current frame.
func targetClickMiss(ct *ClickTargets, fs *fakeSource) {
	fs.press(SlotA)
	ct.Update()
	fs.release(SlotA)
}

// targetIdle advances n Updates with no press armed.
func targetIdle(ct *ClickTargets, n int) {
	for i := 0; i < n; i++ {
		ct.Update()
	}
}

// wantTargetResults asserts the collected results exactly match want.
// Compared elementwise so an empty collected slice equals a nil want.
func wantTargetResults(t *testing.T, got, want []ClickResult) {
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

// TestClickTargets_StaticExactCentreHit: a click exactly on a static target's
// centre resolves it perfect at frame 0 and completes the run; post-Done
// clicks (and their idle) are ignored.
func TestClickTargets_StaticExactCentreHit(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 100)}
	ct, fs := targetHarness(t, cfg)

	targetClickAt(ct, fs, 0, 100, 100)
	if !ct.Done() {
		t.Fatalf("Done() = false, want true after exact-centre hit")
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
	})
	if got := ct.Hits(); got != 1 {
		t.Fatalf("Hits() = %v, want 1", got)
	}
	if got := ct.Expired(); got != 0 {
		t.Fatalf("Expired() = %v, want 0", got)
	}
	if got := ct.Frame(); got != 1 {
		t.Fatalf("Frame() = %v, want 1", got)
	}

	targetClickAt(ct, fs, 2, 0, 0) // post-Done click + idle ignored
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
	})
	if got := ct.Frame(); got != 1 {
		t.Fatalf("Frame() after done = %v, want frozen 1", got)
	}
}

// TestClickTargets_StaticRadiusBands: clicks at increasing centre distance
// land each squared-distance band; the exact Poor edge (d=20) is a ClickMiss
// that leaves the target open.
func TestClickTargets_StaticRadiusBands(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 100)}
	cases := []struct {
		name string
		d    int // click at (100+d, 100)
		tier int
	}{
		{"d1 perfect", 1, int(TierPerfect)},
		{"d2 great", 2, int(TierGreat)},
		{"d5 great", 5, int(TierGreat)},
		{"d6 good", 6, int(TierGood)},
		{"d11 good", 11, int(TierGood)},
		{"d12 poor", 12, int(TierPoor)},
		{"d19 poor", 19, int(TierPoor)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ct, fs := targetHarness(t, cfg)
			targetClickAt(ct, fs, 0, 100+c.d, 100)
			if !ct.Done() {
				t.Fatalf("Done() = false, want true after in-band hit at d=%d", c.d)
			}
			wantTargetResults(t, ct.Results(), []ClickResult{
				{Target: 0, Frame: 0, Kind: ClickHit, Tier: c.tier, DistSq: c.d * c.d},
			})
		})
	}

	t.Run("d20 miss leaves open", func(t *testing.T) {
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 0, 120, 100) // d² = 400, not < po² → miss
		if ct.Done() {
			t.Fatal("Done() = true after out-of-band click, want false")
		}
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: -1, Frame: 0, Kind: ClickMiss},
		})
		if got := ct.Hits(); got != 0 {
			t.Fatalf("Hits() = %v, want 0 (miss never consumes)", got)
		}
		if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 0 {
			t.Fatalf("ActiveTargets() = %v, want [0] (still open)", got)
		}
	})
}

// TestClickTargets_HitPrecedence: overlapping targets resolve to the nearest
// centre; an equal-distance tie goes to the lower chart index (stable sort
// order, so the listed-first target wins).
func TestClickTargets_HitPrecedence(t *testing.T) {
	t.Run("same centre tie goes to lower index", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{
			staticTarget(image.Pt(100, 100), 0, 100),
			staticTarget(image.Pt(100, 100), 0, 100),
		}
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 0, 100, 100)
		if ct.Done() {
			t.Fatal("Done() = true while the second target stays open, want false")
		}
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
		if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 1 {
			t.Fatalf("ActiveTargets() = %v, want [1] (index 0 consumed)", got)
		}
	})

	t.Run("nearest centre wins over lower index", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{
			staticTarget(image.Pt(100, 100), 0, 100),
			staticTarget(image.Pt(115, 100), 0, 100),
		}
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 0, 110, 100) // d0² = 100 (good), d1² = 25 (great)
		if ct.Done() {
			t.Fatal("Done() = true while the farther target stays open, want false")
		}
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 1, Frame: 0, Kind: ClickHit, Tier: int(TierGreat), DistSq: 25},
		})
		if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 0 {
			t.Fatalf("ActiveTargets() = %v, want [0] (index 1 consumed)", got)
		}
	})
}

// TestClickTargets_MovingPathSampling: a moving target's centre is the pure
// integer lerp From → To over Travel frames after Start, then a hold at To —
// verified by perfect hits at the sampled centre at frames 20 (ratio 1/2), 29
// (ratio 19/20) and 35 (held at To).
func TestClickTargets_MovingPathSampling(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{{
		Start:    10,
		Deadline: 60,
		Path:     TargetPath{From: image.Pt(0, 100), To: image.Pt(200, 100), Travel: 20},
	}}

	t.Run("halfway at frame 20", func(t *testing.T) {
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 20, 100, 100) // e=10, ratio .5 → (100,100)
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 20, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})

	t.Run("near-end at frame 29", func(t *testing.T) {
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 29, 190, 100) // e=19, ratio .95 → (190,100)
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 29, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})

	t.Run("hold at To from frame 30", func(t *testing.T) {
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 35, 200, 100) // e=25 >= Travel → (200,100)
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 35, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})
}

// TestClickTargets_FixedTargetVariants: Travel <= 0 is static at From (a far
// To is never reachable) and From == To with Travel > 0 never leaves From.
func TestClickTargets_FixedTargetVariants(t *testing.T) {
	t.Run("Travel 0 static at From", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{{
			Start:    0,
			Deadline: 100,
			Path:     TargetPath{From: image.Pt(50, 60), To: image.Pt(200, 60)},
		}}
		t.Run("From centre hits", func(t *testing.T) {
			ct, fs := targetHarness(t, cfg)
			targetClickAt(ct, fs, 5, 50, 60)
			wantTargetResults(t, ct.Results(), []ClickResult{
				{Target: 0, Frame: 5, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
			})
		})
		t.Run("To centre misses", func(t *testing.T) {
			ct, fs := targetHarness(t, cfg)
			targetClickAt(ct, fs, 5, 200, 60)
			wantTargetResults(t, ct.Results(), []ClickResult{
				{Target: -1, Frame: 5, Kind: ClickMiss},
			})
		})
	})

	t.Run("From == To with Travel > 0 is static", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{{
			Start:    0,
			Deadline: 100,
			Path:     TargetPath{From: image.Pt(60, 60), To: image.Pt(60, 60), Travel: 10},
		}}
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 5, 60, 60)
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 5, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})
}

// TestClickTargets_IdleExpiry: an unpressed target auto-expires on the Update
// that processes f == Deadline (recorded once), completes the run and freezes
// the frame counter.
func TestClickTargets_IdleExpiry(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 5)}
	ct, _ := targetHarness(t, cfg)

	for !ct.Done() {
		targetIdle(ct, 1) // expiry recorded when pre-increment f reaches 5
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 5, Kind: ClickExpired},
	})
	if got := ct.Expired(); got != 1 {
		t.Fatalf("Expired() = %v, want 1", got)
	}
	if got := ct.Hits(); got != 0 {
		t.Fatalf("Hits() = %v, want 0", got)
	}
	if got := ct.Frame(); got != 6 {
		t.Fatalf("Frame() = %v, want 6 (expiry processed at f=5)", got)
	}

	targetIdle(ct, 3) // frozen after done
	if got := ct.Frame(); got != 6 {
		t.Fatalf("Frame() after done = %v, want frozen 6", got)
	}
}

// TestClickTargets_ExpiryFrameNotClickable: the window is half-open, so a
// click on the Deadline frame records an empty miss first (click phase
// precedes expiry phase) and the target then auto-expires in the same Update.
func TestClickTargets_ExpiryFrameNotClickable(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 5)}
	ct, fs := targetHarness(t, cfg)

	targetClickAt(ct, fs, 5, 100, 100) // click judged at f=5 == Deadline
	if !ct.Done() {
		t.Fatalf("Done() = false, want true after deadline-frame click")
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: -1, Frame: 5, Kind: ClickMiss},
		{Target: 0, Frame: 5, Kind: ClickExpired},
	})
	if got := ct.Hits(); got != 0 {
		t.Fatalf("Hits() = %v, want 0", got)
	}
	if got := ct.Expired(); got != 1 {
		t.Fatalf("Expired() = %v, want 1", got)
	}
}

// TestClickTargets_ClickBeforeStartMisses: a click before a target's Start is
// an empty miss that leaves the target open and not yet Active; once the
// window opens the same target is hittable.
func TestClickTargets_ClickBeforeStartMisses(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 5, 50)}
	ct, fs := targetHarness(t, cfg)

	targetClickAt(ct, fs, 2, 100, 100) // click at f=2 < Start 5
	if ct.Done() {
		t.Fatal("Done() = true after pre-Start miss, want false")
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: -1, Frame: 2, Kind: ClickMiss},
	})
	if got := ct.ActiveTargets(); len(got) != 0 {
		t.Fatalf("ActiveTargets() at f=2 = %v, want empty (Start 5 not reached)", got)
	}

	targetIdle(ct, 2) // frames reach 5
	if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("ActiveTargets() at f=5 = %v, want [0]", got)
	}
	targetClick(ct, fs, 100, 100) // click at f=5: exact centre → perfect
	if !ct.Done() {
		t.Fatalf("Done() = false, want true after in-window hit")
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: -1, Frame: 2, Kind: ClickMiss},
		{Target: 0, Frame: 5, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
	})
}

// TestClickTargets_EmptyClickSpam: every click that hits no active target
// records a ClickMiss, none resolve anything, Hits stays 0 and Done is not
// reached while a future target waits.
func TestClickTargets_EmptyClickSpam(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 50, 100)}
	ct, fs := targetHarness(t, cfg)

	for i := 0; i < 4; i++ {
		targetClick(ct, fs, 999, 999) // empty clicks at frames 0..3
	}
	if ct.Done() {
		t.Fatal("Done() = true after empty-click spam, want false")
	}
	if got := ct.Hits(); got != 0 {
		t.Fatalf("Hits() = %v, want 0", got)
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: -1, Frame: 0, Kind: ClickMiss},
		{Target: -1, Frame: 1, Kind: ClickMiss},
		{Target: -1, Frame: 2, Kind: ClickMiss},
		{Target: -1, Frame: 3, Kind: ClickMiss},
	})
}

// TestClickTargets_NonPositionerSourceQuirk: a press edge from a source that
// does not implement Positioner has no coordinates, so it is recorded as an
// empty ClickMiss and consumes nothing.
func TestClickTargets_NonPositionerSourceQuirk(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 100)}
	resetSource(t)
	fs := newFakeSource() // Source only, no Positioner
	SetSource(fs)
	ct := NewClickTargets(cfg)

	targetClickMiss(ct, fs)
	if ct.Done() {
		t.Fatal("Done() = true after non-Positioner press, want false")
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: -1, Frame: 0, Kind: ClickMiss},
	})
	if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("ActiveTargets() = %v, want [0] (nothing consumed)", got)
	}
}

// TestClickTargets_Normalization: constructor clamping of slots, radii,
// Start/Deadline/Travel and the stable Start sort that defines result Target
// indices.
func TestClickTargets_Normalization(t *testing.T) {
	t.Run("negative Start clamps to 0", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), -3, 100)}
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 0, 100, 100)
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})

	t.Run("Deadline below Start clamps to Start (expires at birth)", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 5, 2)}
		ct, _ := targetHarness(t, cfg)
		for !ct.Done() {
			targetIdle(ct, 1) // empty window [5,5): expires when f reaches 5
		}
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 5, Kind: ClickExpired},
		})
	})

	t.Run("negative Travel clamps to 0 (static at From)", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{{
			Start:    0,
			Deadline: 100,
			Path:     TargetPath{From: image.Pt(10, 10), To: image.Pt(200, 200), Travel: -4},
		}}
		t.Run("From centre hits", func(t *testing.T) {
			ct, fs := targetHarness(t, cfg)
			targetClickAt(ct, fs, 2, 10, 10)
			wantTargetResults(t, ct.Results(), []ClickResult{
				{Target: 0, Frame: 2, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
			})
		})
		t.Run("To centre misses", func(t *testing.T) {
			ct, fs := targetHarness(t, cfg)
			targetClickAt(ct, fs, 2, 200, 200)
			wantTargetResults(t, ct.Results(), []ClickResult{
				{Target: -1, Frame: 2, Kind: ClickMiss},
			})
		})
	})

	t.Run("all-negative radii: po² 0, no click can ever hit", func(t *testing.T) {
		cfg := ClickTargetsConfig{
			Slot:    SlotA,
			Perfect: -2, Great: -1, Good: -3, Poor: -4,
			Targets: []ClickTarget{staticTarget(image.Pt(100, 100), 0, 100)},
		}
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 0, 100, 100) // d² = 0, not < 0 → miss
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: -1, Frame: 0, Kind: ClickMiss},
		})
		if got := ct.ActiveTargets(); len(got) != 1 {
			t.Fatalf("ActiveTargets() = %v, want [0] (never consumable)", got)
		}
	})

	t.Run("invalid slot normalizes to SlotA", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Slot = Slot(99)
		cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 100)}
		ct, fs := targetHarness(t, cfg)
		fs.press(SlotB) // SlotB is not the (normalized) click slot
		ct.Update()
		fs.releaseSlot(SlotB)
		if len(ct.Results()) != 0 || ct.Done() {
			t.Fatalf("SlotB press judged: Results()=%+v Done()=%v", ct.Results(), ct.Done())
		}
		targetClick(ct, fs, 100, 100) // frame 1: SlotA hits
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 1, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})

	t.Run("unsorted chart judged in Start order", func(t *testing.T) {
		cfg := targetCfg()
		cfg.Targets = []ClickTarget{
			staticTarget(image.Pt(100, 100), 10, 100), // sorted → index 1
			staticTarget(image.Pt(50, 50), 0, 100),    // sorted → index 0
		}
		ct, fs := targetHarness(t, cfg)
		targetClickAt(ct, fs, 0, 50, 50)   // idx0 centre at f=0
		targetClickAt(ct, fs, 9, 100, 100) // frames reach 10: idx1 at f=10
		if !ct.Done() {
			t.Fatalf("Done() = false, want true after both hits")
		}
		wantTargetResults(t, ct.Results(), []ClickResult{
			{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
			{Target: 1, Frame: 10, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		})
	})
}

// TestClickTargets_EmptyChart: no targets → Done immediately, Update is
// inert (no results, no frame advance) and Draw is track-safe.
func TestClickTargets_EmptyChart(t *testing.T) {
	ct, fs := targetHarness(t, targetCfg()) // Targets nil
	if !ct.Done() {
		t.Fatal("Done() = false on empty chart, want true")
	}
	targetClick(ct, fs, 100, 100)
	if got := ct.Frame(); got != 0 {
		t.Fatalf("Frame() after Update = %v, want 0 (inert)", got)
	}
	if len(ct.Results()) != 0 {
		t.Fatalf("Results() = %+v, want none", ct.Results())
	}
	img := ebiten.NewImage(100, 20)
	requireNoPanic(t, "Draw empty chart", func() {
		ct.Draw(img, image.Rect(0, 0, 100, 20), fillNRGBA)
	})
}

// TestClickTargets_DisabledFreeze: SetEnabled(false) freezes input, expiry
// AND the frame counter; re-enabling resumes with the same counter so the
// expiry fires on the same elapsed frame as if never disabled. Reset
// preserves the enabled state.
func TestClickTargets_DisabledFreeze(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 5)}
	ct, fs := targetHarness(t, cfg)

	targetIdle(ct, 2) // frames reach 2
	ct.SetEnabled(false)

	targetClick(ct, fs, 100, 100) // click ignored while disabled
	targetIdle(ct, 6)             // would expire at f=5 if running
	if len(ct.Results()) != 0 {
		t.Fatalf("Results() while disabled = %+v, want empty", ct.Results())
	}
	if got := ct.Frame(); got != 2 {
		t.Fatalf("Frame() while disabled = %v, want frozen 2", got)
	}

	ct.SetEnabled(true)
	targetIdle(ct, 4) // frames 3..5; expiry processed at f=5
	if !ct.Done() {
		t.Fatalf("Done() = false after re-enable resume, want true")
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 5, Kind: ClickExpired},
	})

	ct.SetEnabled(false)
	ct.Reset() // enabled state preserved: still frozen
	targetClick(ct, fs, 100, 100)
	if len(ct.Results()) != 0 {
		t.Fatalf("Results() after disabled Reset+press = %+v, want empty", ct.Results())
	}
	if got := ct.Frame(); got != 0 {
		t.Fatalf("Frame() after disabled Reset = %v, want 0", got)
	}
	ct.SetEnabled(true)
	for !ct.Done() {
		targetIdle(ct, 1) // fresh frame counter: expiry at f=5 again
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 5, Kind: ClickExpired},
	})
}

// TestClickTargets_Reset: Reset clears results, resolution state, counters
// and the frame counter; the chart survives and ActiveTargets returns the
// full chart again. The target list comes back hittable from frame 0.
func TestClickTargets_Reset(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{
		staticTarget(image.Pt(100, 100), 0, 5),
		staticTarget(image.Pt(200, 200), 0, 20),
	}
	ct, fs := targetHarness(t, cfg)

	targetClickAt(ct, fs, 0, 100, 100) // hit idx0 at f=0
	for !ct.Done() {
		targetIdle(ct, 1) // idx1 expires at f=20
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
		{Target: 1, Frame: 20, Kind: ClickExpired},
	})
	if got := ct.Hits(); got != 1 {
		t.Fatalf("Hits() before Reset = %v, want 1", got)
	}
	if got := ct.Expired(); got != 1 {
		t.Fatalf("Expired() before Reset = %v, want 1", got)
	}

	ct.Reset()
	if len(ct.Results()) != 0 {
		t.Fatalf("Results() after Reset = %+v, want empty", ct.Results())
	}
	if got := ct.Hits(); got != 0 {
		t.Fatalf("Hits() after Reset = %v, want 0", got)
	}
	if got := ct.Expired(); got != 0 {
		t.Fatalf("Expired() after Reset = %v, want 0", got)
	}
	if got := ct.Frame(); got != 0 {
		t.Fatalf("Frame() after Reset = %v, want 0", got)
	}
	if ct.Done() {
		t.Fatal("Done() after Reset = true, want false")
	}
	if got := ct.ActiveTargets(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("ActiveTargets() after Reset = %v, want [0 1]", got)
	}

	targetClickAt(ct, fs, 0, 200, 200) // idx1 centre from a fresh frame 0
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 1, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
	})
}

// TestClickTargets_ReadStateSmoke: Frame/Hits/Expired/ActiveTargets read over
// the Start/Deadline edges — ActiveTargets opens at Start, closes at Deadline
// (before the expiry Update resolves the target) and only the expiry Update
// flips Done.
func TestClickTargets_ReadStateSmoke(t *testing.T) {
	cfg := targetCfg()
	cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 3, 10)}
	ct, _ := targetHarness(t, cfg)

	if got := ct.Frame(); got != 0 {
		t.Fatalf("Frame() = %v, want 0", got)
	}
	if got := ct.ActiveTargets(); len(got) != 0 {
		t.Fatalf("ActiveTargets() at f=0 = %v, want empty (Start 3)", got)
	}

	targetIdle(ct, 2) // frames reach 2
	if got := ct.ActiveTargets(); len(got) != 0 {
		t.Fatalf("ActiveTargets() at f=2 = %v, want empty (Start 3)", got)
	}
	targetIdle(ct, 1) // frames reach 3
	if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("ActiveTargets() at f=3 = %v, want [0]", got)
	}
	targetIdle(ct, 6) // frames reach 9
	if got := ct.ActiveTargets(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("ActiveTargets() at f=9 = %v, want [0]", got)
	}
	if ct.Done() {
		t.Fatal("Done() = true before Deadline, want false")
	}

	targetIdle(ct, 1) // frames reach 10: window closed but not yet resolved
	if got := ct.ActiveTargets(); len(got) != 0 {
		t.Fatalf("ActiveTargets() at f=10 = %v, want empty (Deadline reached)", got)
	}
	if ct.Done() {
		t.Fatal("Done() = true at f=10 before the expiry Update, want false")
	}
	targetIdle(ct, 1) // expiry Update processes f=10
	if !ct.Done() {
		t.Fatal("Done() = false after expiry Update, want true")
	}
	if got := ct.Expired(); got != 1 {
		t.Fatalf("Expired() = %v, want 1", got)
	}
	if got := ct.Hits(); got != 0 {
		t.Fatalf("Hits() = %v, want 0", got)
	}
	wantTargetResults(t, ct.Results(), []ClickResult{
		{Target: 0, Frame: 10, Kind: ClickExpired},
	})
}

// TestClickTargets_DrawSmoke: ClickTargets.Draw renders filled circles for
// unresolved ACTIVE targets only; nil dst, empty rect, nil colour, empty
// chart, resolved/expired runs, out-of-rect centres and the zero value are
// safe no-panics. No pixel probes (Image.At panics headless).
func TestClickTargets_DrawSmoke(t *testing.T) {
	r := image.Rect(0, 0, 200, 120)
	img := ebiten.NewImage(200, 120)
	empty := image.Rect(0, 0, 0, 0)

	cfg := targetCfg()
	cfg.Targets = []ClickTarget{
		staticTarget(image.Pt(100, 100), 0, 50),  // inside r
		staticTarget(image.Pt(500, 500), 0, 50),  // outside r → skipped
		staticTarget(image.Pt(100, 100), 20, 50), // not yet active at f=0
	}
	ct, _ := targetHarness(t, cfg)

	requireNoPanic(t, "Draw nil dst", func() { ct.Draw(nil, r, fillNRGBA) })
	requireNoPanic(t, "Draw empty rect", func() { ct.Draw(img, empty, fillNRGBA) })
	requireNoPanic(t, "Draw nil colour", func() { ct.Draw(img, r, nil) })
	requireNoPanic(t, "Draw active markers", func() { ct.Draw(img, r, fillNRGBA) })
	targetIdle(ct, 20)
	requireNoPanic(t, "Draw third target active", func() { ct.Draw(img, r, fillNRGBA) })
	for !ct.Done() {
		targetIdle(ct, 1)
	}
	requireNoPanic(t, "Draw resolved/expired run", func() { ct.Draw(img, r, fillNRGBA) })

	var zero ClickTargets
	requireNoPanic(t, "Draw zero-value", func() { zero.Draw(img, r, fillNRGBA) })
	requireNoPanic(t, "Draw zero-value nil dst", func() { zero.Draw(nil, r, fillNRGBA) })

	requireNoPanic(t, "Draw zero-value over empty rect", func() { zero.Draw(img, empty, fillNRGBA) })
}

// TestClickTargets_PointerAdapterSmoke: integration through the shipped
// PointerSource adapter (118): pressing a bound pointer button with the cursor
// over a static target's centre resolves a perfect hit — the proof that
// ClickTargets consumes the PointerSource/Positioner headroom it was built
// for. Two button bindings are exercised (primary and secondary mapped to the
// same click slot), which also keeps fakePointer.press's button parameter
// varied across callers.
func TestClickTargets_PointerAdapterSmoke(t *testing.T) {
	for _, c := range []struct {
		btn  pointer.Button
		name string
	}{
		{pointer.ButtonPrimary, "primary"},
		{pointer.ButtonSecondary, "secondary"},
	} {
		t.Run(c.name, func(t *testing.T) {
			resetSource(t)
			resetPointerSource(t)

			fp := newFakePointer(100, 100)
			fp.press(c.btn)
			SetSource(PointerSource{
				Src: fp,
				Bind: PointerBinding{
					Click: map[Slot]pointer.Button{SlotA: c.btn},
				},
			})

			cfg := targetCfg()
			cfg.Targets = []ClickTarget{staticTarget(image.Pt(100, 100), 0, 100)}
			ct := NewClickTargets(cfg)
			ct.Update() // click edge at f=0; PointerSource serves the cursor position
			if !ct.Done() {
				t.Fatalf("Done() = false, want true after adapter click")
			}
			wantTargetResults(t, ct.Results(), []ClickResult{
				{Target: 0, Frame: 0, Kind: ClickHit, Tier: int(TierPerfect), DistSq: 0},
			})
		})
	}
}

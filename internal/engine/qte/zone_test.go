package qte

// Implementation tests for zone.go: the ZoneBar Undertale-style sweep
// controller. The marker loops across one sweep (pos = frames % Sweep) and
// each Update polls the current Source once; a press is judged by the region
// holding the current pos — Perfect (top tier, pass), Zone (good tier, pass),
// Overshoot (poor tier, Overshoots()++, never a pass, aborts the sweep:
// frames jump to the next boundary) or Miss (recorded, never aborts).
// Results() replays every judged press in order; SetEnabled(false) freezes
// input AND the sweep; Reset() clears state and preserves enabled. Input
// arrives through fakeSource edges cleared between frames; source stack
// drained via resetSource. No real time — frame counts are Update() calls.
//
// Reference geometry in most cases: Sweep 30, Zone [10,20), Perfect [14,16),
// Overshoot [20,25) → pos 10-13 zone (good), 14-15 perfect, 20-24 overshoot,
// everything else miss.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// zoneCfg returns the reference-geometry config with Required 1; callers
// override fields.
func zoneCfg() ZoneBarConfig {
	return ZoneBarConfig{
		Slot:      SlotA,
		Sweep:     30,
		Zone:      Span{From: 10, To: 20},
		Perfect:   Span{From: 14, To: 16},
		Overshoot: Span{From: 20, To: 25},
		Required:  1,
	}
}

// zoneHarness installs a fake source and returns a fresh ZoneBar + source.
func zoneHarness(t *testing.T, cfg ZoneBarConfig) (*ZoneBar, *fakeSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeSource()
	SetSource(fs)
	return NewZoneBar(cfg), fs
}

// zonePress arms a one-frame press edge on SlotA, advances one Update and
// clears the edge (a real KeyboardSource reports JustPressed one frame only).
func zonePress(z *ZoneBar, fs *fakeSource) {
	fs.press(SlotA)
	z.Update()
	fs.release(SlotA)
}

// zoneIdle advances n Updates with no press armed.
func zoneIdle(z *ZoneBar, n int) {
	for i := 0; i < n; i++ {
		z.Update()
	}
}

// zonePressAt idles n frames from the current run position, then lands one
// press on the frame the counter reached.
func zonePressAt(z *ZoneBar, fs *fakeSource, n int) {
	zoneIdle(z, n)
	zonePress(z, fs)
}

// wantZoneResults asserts the collected results exactly match want. Compared
// elementwise so an empty collected slice equals a nil want.
func wantZoneResults(t *testing.T, got, want []ZoneResult) {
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

// TestZoneBar_PerfectHit: a press at pos 14 (inside Perfect [14,16)) records
// the perfect tier, scores pass 1 and completes a Required-1 run; post-Done
// presses are ignored (no extra result, no extra pass).
func TestZoneBar_PerfectHit(t *testing.T) {
	z, fs := zoneHarness(t, zoneCfg())
	zonePressAt(z, fs, 14)
	if !z.Done() {
		t.Fatalf("Done() = false, want true after perfect hit")
	}
	if got := z.Passes(); got != 1 {
		t.Fatalf("Passes() = %d, want 1", got)
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 1},
	})

	zonePress(z, fs) // Done: frozen, ignored
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 1},
	})
	if got := z.Passes(); got != 1 {
		t.Fatalf("Passes() after post-Done press = %d, want 1", got)
	}
}

// TestZoneBar_ZoneHit: a press at pos 12 (Zone but not Perfect) records the
// good tier and counts as a pass.
func TestZoneBar_ZoneHit(t *testing.T) {
	z, fs := zoneHarness(t, zoneCfg())
	zonePressAt(z, fs, 12)
	if !z.Done() {
		t.Fatalf("Done() = false, want true after zone hit")
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionZone, Tier: int(TierGood), Frame: 12, Pass: 1},
	})
}

// TestZoneBar_HalfOpenEdges: every boundary frame of the reference geometry
// lands on exactly one region (half-open windows) and only pass regions
// advance Passes. Overshoot presses abort the sweep (Position back to 0);
// misses never abort.
func TestZoneBar_HalfOpenEdges(t *testing.T) {
	cases := []struct {
		name           string
		frame          int
		wantRegion     ZoneRegion
		wantTier       int
		wantPass       int
		wantPasses     int
		wantOvershoots int
		wantPos        int
		wantDone       bool
	}{
		{"before zone", 9, RegionMiss, int(TierMiss), 0, 0, 0, 10, false},
		{"zone From edge", 10, RegionZone, int(TierGood), 1, 1, 0, 11, true},
		{"zone mid", 13, RegionZone, int(TierGood), 1, 1, 0, 14, true},
		{"perfect From edge", 14, RegionPerfect, int(TierPerfect), 1, 1, 0, 15, true},
		{"perfect To-1", 15, RegionPerfect, int(TierPerfect), 1, 1, 0, 16, true},
		{"past perfect into zone", 16, RegionZone, int(TierGood), 1, 1, 0, 17, true},
		{"zone To-1", 19, RegionZone, int(TierGood), 1, 1, 0, 20, true},
		{"zone To is overshoot From", 20, RegionOvershoot, int(TierPoor), 0, 0, 1, 0, false},
		{"overshoot mid", 24, RegionOvershoot, int(TierPoor), 0, 0, 1, 0, false},
		{"overshoot To is miss", 25, RegionMiss, int(TierMiss), 0, 0, 0, 26, false},
		{"late miss", 27, RegionMiss, int(TierMiss), 0, 0, 0, 28, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			z, fs := zoneHarness(t, zoneCfg())
			zonePressAt(z, fs, c.frame)
			if got := z.Position(); got != c.wantPos {
				t.Fatalf("Position() after frame %d = %d, want %d", c.frame, got, c.wantPos)
			}
			if got := z.Passes(); got != c.wantPasses {
				t.Fatalf("Passes() = %d, want %d", got, c.wantPasses)
			}
			if got := z.Overshoots(); got != c.wantOvershoots {
				t.Fatalf("Overshoots() = %d, want %d", got, c.wantOvershoots)
			}
			if got := z.Done(); got != c.wantDone {
				t.Fatalf("Done() = %v, want %v", got, c.wantDone)
			}
			wantZoneResults(t, z.Results(), []ZoneResult{
				{Region: c.wantRegion, Tier: c.wantTier, Frame: c.frame, Pass: c.wantPass},
			})
		})
	}
}

// TestZoneBar_OvershootAbortsSweep: a press at pos 22 is a poor-tier,
// non-pass, non-Required-advancing Overshoot; it aborts the current sweep so
// the marker restarts at Position 0 immediately, and a later pass press still
// completes the run (the wasted shot cost a full sweep).
func TestZoneBar_OvershootAbortsSweep(t *testing.T) {
	z, fs := zoneHarness(t, zoneCfg())
	zonePressAt(z, fs, 22)
	if got := z.Overshoots(); got != 1 {
		t.Fatalf("Overshoots() = %d, want 1", got)
	}
	if got := z.Passes(); got != 0 {
		t.Fatalf("Passes() = %d, want 0 (overshoot is not a pass)", got)
	}
	if got := z.Position(); got != 0 {
		t.Fatalf("Position() after overshoot abort = %d, want 0 (sweep restarted)", got)
	}
	if z.Done() {
		t.Fatalf("Done() = true, want false (overshoot makes no progress)")
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionOvershoot, Tier: int(TierPoor), Frame: 22, Pass: 0},
	})

	// Next sweep: press again at pos 14 (run frame 44) → pass 1, Done.
	zonePressAt(z, fs, 14)
	if !z.Done() {
		t.Fatalf("Done() = false, want true after next-sweep perfect hit")
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionOvershoot, Tier: int(TierPoor), Frame: 22, Pass: 0},
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 44, Pass: 1},
	})
}

// TestZoneBar_OvershootDoesNotCountTowardRequired: with Required 2, one
// overshoot press followed by two real passes completes the run only after
// the second pass; the overshoot never advances Passes.
func TestZoneBar_OvershootDoesNotCountTowardRequired(t *testing.T) {
	cfg := zoneCfg()
	cfg.Required = 2
	z, fs := zoneHarness(t, cfg)

	zonePressAt(z, fs, 22) // overshoot → abort, frames jump 22 → 30
	if got := z.Overshoots(); got != 1 {
		t.Fatalf("Overshoots() = %d, want 1", got)
	}
	if got := z.Passes(); got != 0 {
		t.Fatalf("Passes() after overshoot = %d, want 0", got)
	}
	if z.Done() {
		t.Fatalf("Done() = true after only an overshoot")
	}

	zonePressAt(z, fs, 14) // frames 30+14 = 44 → perfect pass 1
	if got := z.Passes(); got != 1 {
		t.Fatalf("Passes() after first real pass = %d, want 1", got)
	}
	if z.Done() {
		t.Fatalf("Done() = true with 1 of 2 required passes")
	}

	zonePressAt(z, fs, 29) // frames 45+29 = 74 → pos 14 → perfect pass 2
	if got := z.Passes(); got != 2 {
		t.Fatalf("Passes() = %d, want 2", got)
	}
	if !z.Done() {
		t.Fatalf("Done() = false, want true after second real pass")
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionOvershoot, Tier: int(TierPoor), Frame: 22, Pass: 0},
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 44, Pass: 1},
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 74, Pass: 2},
	})
}

// TestZoneBar_MissNeverAborts: an early miss is recorded (miss tier, pass 0),
// does not abort the sweep (Position advances one frame) and repeated misses
// each record without ever completing the run.
func TestZoneBar_MissNeverAborts(t *testing.T) {
	z, fs := zoneHarness(t, zoneCfg())
	zonePressAt(z, fs, 3)
	if got := z.Position(); got != 4 {
		t.Fatalf("Position() after miss = %d, want 4 (sweep NOT aborted)", got)
	}
	if got := z.Passes(); got != 0 {
		t.Fatalf("Passes() = %d, want 0", got)
	}
	if z.Done() {
		t.Fatalf("Done() = true after a miss")
	}

	zonePress(z, fs) // immediate second press at pos 4 → second miss
	if got := z.Position(); got != 5 {
		t.Fatalf("Position() after second miss = %d, want 5", got)
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionMiss, Tier: int(TierMiss), Frame: 3, Pass: 0},
		{Region: RegionMiss, Tier: int(TierMiss), Frame: 4, Pass: 0},
	})
}

// TestZoneBar_MultiPassAcrossSweeps: Required 3 with presses at run frames 12
// (zone), 14 (perfect) and 44 (second sweep, same pos as 14) records three
// passes with ascending ordinals and completes the run.
func TestZoneBar_MultiPassAcrossSweeps(t *testing.T) {
	cfg := zoneCfg()
	cfg.Required = 3
	z, fs := zoneHarness(t, cfg)

	zonePressAt(z, fs, 12) // pos 12 → zone, pass 1 (frames → 13)
	zonePressAt(z, fs, 1)  // pos 14 → perfect, pass 2 (frames → 15)
	zonePressAt(z, fs, 29) // frames 15+29 = 44 → pos 14 → perfect, pass 3
	if !z.Done() {
		t.Fatalf("Done() = false, want true after 3 passes")
	}
	if got := z.Passes(); got != 3 {
		t.Fatalf("Passes() = %d, want 3", got)
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionZone, Tier: int(TierGood), Frame: 12, Pass: 1},
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 2},
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 44, Pass: 3},
	})
}

// TestZoneBar_LoopWrap: without any press the marker loops — after 30 idle
// Updates Position returns to 0 — and a press 14 frames into the second sweep
// (run frame 44) lands on the same pos as one 14 frames into the first.
func TestZoneBar_LoopWrap(t *testing.T) {
	z, fs := zoneHarness(t, zoneCfg())
	zoneIdle(z, 30)
	if got := z.Position(); got != 0 {
		t.Fatalf("Position() after one full sweep = %d, want 0 (loop wrap)", got)
	}
	if z.Done() {
		t.Fatalf("Done() = true with no press")
	}
	zonePressAt(z, fs, 14) // frames 30+14 = 44 → same pos as frame 14
	if !z.Done() {
		t.Fatalf("Done() = false, want true after second-sweep press")
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 44, Pass: 1},
	})
}

// TestZoneBar_MultiplePressesSameSweep: several presses inside one sweep each
// count as passes (quirk pinned: the game filters via its own acceptance when
// it wires up play).
func TestZoneBar_MultiplePressesSameSweep(t *testing.T) {
	cfg := zoneCfg()
	cfg.Required = 2
	z, fs := zoneHarness(t, cfg)

	zonePressAt(z, fs, 11) // pos 11 → zone, pass 1 (frames → 12)
	zonePressAt(z, fs, 0)  // immediate press at pos 12 → zone, pass 2
	if !z.Done() {
		t.Fatalf("Done() = false, want true after two same-sweep passes")
	}
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionZone, Tier: int(TierGood), Frame: 11, Pass: 1},
		{Region: RegionZone, Tier: int(TierGood), Frame: 12, Pass: 2},
	})
}

// TestZoneBar_Normalization: NewZoneBar clamps every span into [0, Sweep],
// clips Perfect into Zone, pushes Overshoot.From up to Zone.To, normalizes a
// non-positive Sweep to 1 and an invalid Slot to SlotA. Behavioural asserts:
// press outcomes must match the normalized geometry exactly.
func TestZoneBar_Normalization(t *testing.T) {
	t.Run("invalid slot normalizes to SlotA", func(t *testing.T) {
		cfg := zoneCfg()
		cfg.Slot = Slot(99)
		z, fs := zoneHarness(t, cfg)

		fs.press(SlotB) // unconfigured slot: silently ignored
		z.Update()
		fs.release(SlotB)
		wantZoneResults(t, z.Results(), nil)
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() after SlotB press = %d, want 0", got)
		}

		zonePressAt(z, fs, 13) // frames 1+13 = 14 → pos 14 → perfect, pass 1
		if !z.Done() {
			t.Fatalf("Done() = false, want true after normalized-SlotA press")
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 1},
		})
	})

	t.Run("Sweep <= 0 normalizes to 1", func(t *testing.T) {
		for _, sweep := range []int{0, -5} {
			cfg := ZoneBarConfig{Sweep: sweep, Zone: Span{From: 0, To: 1}, Required: 1}
			z, fs := zoneHarness(t, cfg)
			if got := z.Position(); got != 0 {
				t.Fatalf("Position() with sweep %d = %d, want 0", sweep, got)
			}
			zonePress(z, fs) // sweep 1 → pos always 0, inside Zone
			if !z.Done() {
				t.Fatalf("Done() with sweep %d = false, want true (pos 0 in zone)", sweep)
			}
		}
	})

	t.Run("all regions clamped empty sweep forever", func(t *testing.T) {
		cfg := ZoneBarConfig{
			Sweep:     10,
			Zone:      Span{From: 20, To: 30}, // clamps to [10,10) empty
			Perfect:   Span{From: 0, To: 30},  // clipped into empty Zone → empty
			Overshoot: Span{From: 0, To: 30},  // From pushed to Zone.To=10 → empty
			Required:  1,
		}
		z, fs := zoneHarness(t, cfg)
		zonePressAt(z, fs, 5) // pos 5: no region matches → miss
		if z.Done() {
			t.Fatalf("Done() = true with all-empty regions")
		}
		zoneIdle(z, 25)  // frames 6+25 = 31 → pos 1, second sweep
		zonePress(z, fs) // still miss
		if z.Done() {
			t.Fatalf("Done() = true with all-empty regions (second sweep)")
		}
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() = %d, want 0", got)
		}
	})

	t.Run("Perfect clips into Zone, not beyond it", func(t *testing.T) {
		cfg := ZoneBarConfig{
			Sweep:     30,
			Zone:      Span{From: 10, To: 20},
			Perfect:   Span{From: 0, To: 30}, // whole bar → clipped to [10,20)
			Overshoot: Span{From: 20, To: 25},
			Required:  2,
		}
		z, fs := zoneHarness(t, cfg)
		zonePressAt(z, fs, 22) // pos 22: unclipped Perfect would win → must be Overshoot
		if got := z.Overshoots(); got != 1 {
			t.Fatalf("Overshoots() = %d, want 1 (Perfect must not extend past Zone)", got)
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionOvershoot, Tier: int(TierPoor), Frame: 22, Pass: 0},
		})

		zonePressAt(z, fs, 14) // frames 30+14 = 44 → pos 14 inside clipped Perfect
		if got := z.Passes(); got != 1 {
			t.Fatalf("Passes() after in-zone press = %d, want 1", got)
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionOvershoot, Tier: int(TierPoor), Frame: 22, Pass: 0},
			{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 44, Pass: 1},
		})
	})

	t.Run("Overshoot.From clamps up to Zone.To", func(t *testing.T) {
		cfg := ZoneBarConfig{
			Sweep:     30,
			Zone:      Span{From: 10, To: 20},
			Overshoot: Span{From: 5, To: 25}, // From 5 → pushed to 20, band [20,25)
			Required:  1,
		}
		z, fs := zoneHarness(t, cfg)
		zonePressAt(z, fs, 5) // pos 5: unclamped Overshoot would abort → must be a miss
		if got := z.Overshoots(); got != 0 {
			t.Fatalf("Overshoots() at pos 5 = %d, want 0 (band starts at Zone.To)", got)
		}
		if got := z.Position(); got != 6 {
			t.Fatalf("Position() after pos-5 press = %d, want 6 (miss, no abort)", got)
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionMiss, Tier: int(TierMiss), Frame: 5, Pass: 0},
		})

		zonePressAt(z, fs, 16) // frames 6+16 = 22 → pos 22 in trailing band
		if got := z.Overshoots(); got != 1 {
			t.Fatalf("Overshoots() at pos 22 = %d, want 1 (trailing band intact)", got)
		}
		if got := z.Position(); got != 0 {
			t.Fatalf("Position() after overshoot = %d, want 0", got)
		}
	})

	t.Run("Perfect outside Zone clips empty", func(t *testing.T) {
		cfg := zoneCfg()
		cfg.Perfect = Span{From: 25, To: 30} // entirely outside Zone → empty
		z, fs := zoneHarness(t, cfg)
		zonePressAt(z, fs, 26) // pos 26 would be Perfect unclipped → must be a miss
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() = %d, want 0 (clipped-empty Perfect never matches)", got)
		}
		if z.Done() {
			t.Fatalf("Done() = true after clipped-empty-Perfect press")
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionMiss, Tier: int(TierMiss), Frame: 26, Pass: 0},
		})
	})

	t.Run("negative spans clamp to zero", func(t *testing.T) {
		cfg := ZoneBarConfig{
			Sweep: 10,
			Zone:  Span{From: -3, To: -2}, // From<0 and To<0 → both clamp to 0 → empty
		}
		cfg.Required = 1
		z, fs := zoneHarness(t, cfg)
		zonePress(z, fs) // pos 0 → no region matches → miss
		if z.Done() {
			t.Fatalf("Done() = true with clamped-empty negative Zone")
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionMiss, Tier: int(TierMiss), Frame: 0, Pass: 0},
		})
	})

	t.Run("inverted To below From clamps empty", func(t *testing.T) {
		cfg := ZoneBarConfig{
			Sweep: 10,
			Zone:  Span{From: 20, To: 5}, // From>hi → 10; To 5 stays; To<From → empty
		}
		cfg.Required = 1
		z, fs := zoneHarness(t, cfg)
		zonePressAt(z, fs, 3) // pos 3 → no region matches → miss
		if z.Done() {
			t.Fatalf("Done() = true with inverted clamped-empty Zone")
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionMiss, Tier: int(TierMiss), Frame: 3, Pass: 0},
		})
	})
}

// TestZoneBar_RequiredLeZeroInert: Required <= 0 makes the controller inert
// from birth — Done() is immediately true, Update() no-ops (no results, no
// sweep, presses ignored) even after Reset.
func TestZoneBar_RequiredLeZeroInert(t *testing.T) {
	for _, req := range []int{0, -4} {
		cfg := zoneCfg()
		cfg.Required = req
		z, fs := zoneHarness(t, cfg)
		if !z.Done() {
			t.Fatalf("Done() with Required %d = false, want true (inert)", req)
		}
		zoneIdle(z, 30)
		zonePress(z, fs)
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() with Required %d = %d, want 0", req, got)
		}
		if got := z.Position(); got != 0 {
			t.Fatalf("Position() with Required %d = %d, want 0 (sweep frozen)", req, got)
		}
		wantZoneResults(t, z.Results(), nil)
	}
}

// TestZoneBar_DisabledFreeze: SetEnabled(false) freezes input AND the sweep —
// pass presses, overshoot presses and idle Updates are all no-ops and the
// marker stays put; re-enabling resumes at the same pos so a pending press
// fires exactly as if never disabled.
func TestZoneBar_DisabledFreeze(t *testing.T) {
	t.Run("input and sweep freeze", func(t *testing.T) {
		z, fs := zoneHarness(t, zoneCfg())
		zoneIdle(z, 14) // pos 14, a perfect frame
		z.SetEnabled(false)
		zonePress(z, fs) // frozen: no judgement
		zoneIdle(z, 10)  // frozen: no sweep
		if got := z.Position(); got != 14 {
			t.Fatalf("Position() while disabled = %d, want 14 (sweep frozen)", got)
		}
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() while disabled = %d, want 0", got)
		}
		wantZoneResults(t, z.Results(), nil)

		z.SetEnabled(true)
		zonePress(z, fs) // resumes at pos 14 → perfect pass
		if !z.Done() {
			t.Fatalf("Done() = false after re-enable press")
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 1},
		})
	})

	t.Run("overshoot fires on same frame after re-enable", func(t *testing.T) {
		z, fs := zoneHarness(t, zoneCfg())
		zoneIdle(z, 20) // pos 20, an overshoot frame
		z.SetEnabled(false)
		zonePress(z, fs) // frozen: no overshoot, no abort
		if got := z.Overshoots(); got != 0 {
			t.Fatalf("Overshoots() while disabled = %d, want 0", got)
		}
		if got := z.Position(); got != 20 {
			t.Fatalf("Position() while disabled = %d, want 20", got)
		}

		z.SetEnabled(true)
		zonePress(z, fs) // same frame 20 → overshoot fires, sweep aborts
		if got := z.Overshoots(); got != 1 {
			t.Fatalf("Overshoots() after re-enable = %d, want 1", got)
		}
		if got := z.Position(); got != 0 {
			t.Fatalf("Position() after re-enable overshoot = %d, want 0 (aborted)", got)
		}
		wantZoneResults(t, z.Results(), []ZoneResult{
			{Region: RegionOvershoot, Tier: int(TierPoor), Frame: 20, Pass: 0},
		})
	})
}

// TestZoneBar_Reset: Reset clears results, counters and the frame counter;
// the run restarts from a clean state. A disabled Reset stays frozen (the
// enabled state is preserved).
func TestZoneBar_Reset(t *testing.T) {
	t.Run("clears all state and restarts", func(t *testing.T) {
		cfg := zoneCfg()
		cfg.Required = 2
		z, fs := zoneHarness(t, cfg)

		zonePressAt(z, fs, 14) // perfect pass 1 (frames → 15)
		zonePressAt(z, fs, 7)  // frames 22 → overshoot abort (frames → 30)
		zonePressAt(z, fs, 14) // frames 44 → perfect pass 2 (frames → 45)
		if got := z.Passes(); got != 2 {
			t.Fatalf("pre-Reset Passes() = %d, want 2", got)
		}
		if got := z.Overshoots(); got != 1 {
			t.Fatalf("pre-Reset Overshoots() = %d, want 1", got)
		}
		if !z.Done() {
			t.Fatalf("pre-Reset Done() = false, want true")
		}

		z.Reset()
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() after Reset = %d, want 0", got)
		}
		if got := z.Overshoots(); got != 0 {
			t.Fatalf("Overshoots() after Reset = %d, want 0", got)
		}
		if got := z.Position(); got != 0 {
			t.Fatalf("Position() after Reset = %d, want 0", got)
		}
		if z.Done() {
			t.Fatalf("Done() after Reset = true, want false (Required 2 not met)")
		}
		wantZoneResults(t, z.Results(), nil)

		zonePressAt(z, fs, 14) // clean restart: first pass works again
		if got := z.Passes(); got != 1 {
			t.Fatalf("Passes() after post-Reset press = %d, want 1", got)
		}
		if z.Done() {
			t.Fatalf("Done() = true with 1 of 2 required passes")
		}
	})

	t.Run("disabled Reset stays frozen", func(t *testing.T) {
		z, fs := zoneHarness(t, zoneCfg())
		zoneIdle(z, 5)
		z.SetEnabled(false)
		z.Reset()

		zonePress(z, fs) // still disabled: a pos-0 press would record a miss if live
		if got := z.Passes(); got != 0 {
			t.Fatalf("Passes() = %d, want 0", got)
		}
		wantZoneResults(t, z.Results(), nil)

		z.SetEnabled(true)
		zonePressAt(z, fs, 14) // resumes: perfect pass completes the run
		if !z.Done() {
			t.Fatalf("Done() = false after re-enable + press")
		}
	})
}

// TestZoneBar_ReadState: fresh Position is 0 and Done is false until Required
// passes land; Position always stays inside [0, Sweep). Uses the package
// default source (no presses needed, so no fake source is installed).
func TestZoneBar_ReadState(t *testing.T) {
	z := NewZoneBar(zoneCfg())
	if got := z.Position(); got != 0 {
		t.Fatalf("Position() at construction = %d, want 0", got)
	}
	if z.Done() {
		t.Fatalf("Done() at construction = true, want false")
	}
	zoneIdle(z, 7)
	if got := z.Position(); got != 7 {
		t.Fatalf("Position() after 7 frames = %d, want 7", got)
	}
	zoneIdle(z, 30) // wrap twice
	if got := z.Position(); got != 7 {
		t.Fatalf("Position() after wrap = %d, want 7 (37 %% 30)", got)
	}
	if got := z.Position(); got < 0 || got >= 30 {
		t.Fatalf("Position() = %d out of [0, 30)", got)
	}

	zero := ZoneBar{}
	if got := zero.Position(); got != 0 {
		t.Fatalf("zero-value Position() = %d, want 0 (no sweep)", got)
	}
}

// TestZoneBar_ResultsCopyIsolation: Results() returns a fresh slice each call,
// so mutating a returned slice never leaks into the controller.
func TestZoneBar_ResultsCopyIsolation(t *testing.T) {
	z, fs := zoneHarness(t, zoneCfg())
	zonePressAt(z, fs, 14)
	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 1},
	})

	r1 := z.Results()
	r1[0].Frame = 999
	r1[0].Pass = 42
	r1 = append(r1, ZoneResult{Region: RegionMiss, Tier: int(TierMiss), Frame: 999, Pass: 0})
	if len(r1) != 2 {
		t.Fatalf("appended copy len = %d, want 2 (mutation stayed local)", len(r1))
	}

	wantZoneResults(t, z.Results(), []ZoneResult{
		{Region: RegionPerfect, Tier: int(TierPerfect), Frame: 14, Pass: 1},
	})
	if got := z.Passes(); got != 1 {
		t.Fatalf("Passes() = %d, want 1 (internal state untouched)", got)
	}
}

// TestZoneBar_DrawSmoke: the sweep-bar Draw must be safe headless — nil dst
// and empty rect are no-ops, a full draw over ebiten.NewImage never panics,
// the inert (Required <= 0) and zero-value controllers draw track-only, and a
// nil marker color is handled. No pixel probes (Image.At panics headless).
func TestZoneBar_DrawSmoke(t *testing.T) {
	z := NewZoneBar(zoneCfg())
	img := ebiten.NewImage(120, 24)
	r := image.Rect(0, 0, 120, 24)
	empty := image.Rect(0, 0, 0, 0)
	zone, perfect, overshoot := fillNRGBA, lineNRGBA, trackNRGBA

	requireNoPanic(t, "Draw nil dst", func() {
		z.Draw(nil, r, trackNRGBA, zone, perfect, overshoot, fillNRGBA)
	})
	requireNoPanic(t, "Draw empty rect", func() {
		z.Draw(img, empty, trackNRGBA, zone, perfect, overshoot, fillNRGBA)
	})
	requireNoPanic(t, "Draw full bar at sweep start", func() {
		z.Draw(img, r, trackNRGBA, zone, perfect, overshoot, fillNRGBA)
	})
	zoneIdle(z, 14)
	requireNoPanic(t, "Draw full bar mid-sweep", func() {
		z.Draw(img, r, trackNRGBA, zone, perfect, overshoot, fillNRGBA)
	})
	requireNoPanic(t, "Draw nil band colors", func() {
		z.Draw(img, r, trackNRGBA, nil, nil, nil, nil)
	})

	zero := &ZoneBar{}
	requireNoPanic(t, "zero-value Draw", func() {
		zero.Draw(img, r, trackNRGBA, zone, perfect, overshoot, fillNRGBA)
	})

	inertCfg := zoneCfg()
	inertCfg.Required = 0
	requireNoPanic(t, "inert Draw (track only)", func() {
		NewZoneBar(inertCfg).Draw(img, r, trackNRGBA, zone, perfect, overshoot, fillNRGBA)
	})
}

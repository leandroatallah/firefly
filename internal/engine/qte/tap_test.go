package qte

// Implementation tests for tap.go: the TimingTap press-at-right-moment
// controller. TimingTap owns an ascending schedule of target frames (sweep =
// single beat at Travel; interval = Count beats at Start + k*Spacing) and
// judges a JustPressed edge against the open beat by signed offset
// frames-target → tier via DefaultQualityModel; a beat still open Late+1
// frames past its target auto-misses (recorded Auto, offset Late+1). Tier > 0
// consumes the beat; a tier-0 press is recorded but leaves the beat open.
// Results() replays every record in order; SetEnabled(false) freezes input,
// auto-miss AND the frame counter; Reset() preserves enabled. Input arrives
// through fakeSource edges cleared between frames; source stack drained via
// resetSource. No real time — frame counts are Update() calls. Radii shorthand
// p2/g4/b6/po10 = Perfect 2, Great 4, Good 6, Poor 10 → tiers: |off| 0-1
// perfect, 2-3 great, 4-5 good, 6-9 poor, ≥10 miss.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// tapCfg returns a sweep config with the standard band radii and a generous
// Late so presses land before any auto-miss; callers override fields.
func tapCfg() TapConfig {
	return TapConfig{
		Mode:    TapSweep,
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
		Late: 20,
	}
}

// tapHarness installs a fake source and returns a fresh TimingTap + that
// source.
func tapHarness(t *testing.T, cfg TapConfig) (*TimingTap, *fakeSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeSource()
	SetSource(fs)
	return NewTimingTap(cfg), fs
}

// tapPress arms a one-frame press edge on s, advances one Update and clears
// the edge (a real KeyboardSource reports JustPressed for one frame only).
func tapPress(tp *TimingTap, fs *fakeSource, s Slot) {
	fs.press(s)
	tp.Update()
	fs.release(s)
}

// tapIdle advances n Updates with no press armed.
func tapIdle(tp *TimingTap, n int) {
	for i := 0; i < n; i++ {
		tp.Update()
	}
}

// tapPressAt lands a press on s at frame n: n idle updates position the frame
// counter, then the press Update consumes it.
func tapPressAt(tp *TimingTap, fs *fakeSource, n int, s Slot) {
	tapIdle(tp, n)
	tapPress(tp, fs, s)
}

// wantTapResults asserts the collected results exactly match want. Compared
// elementwise so an empty collected slice equals a nil want.
func wantTapResults(t *testing.T, got, want []TapResult) {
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

// TestTap_SweepExactHit: a press on the exact target frame scores offset 0 →
// perfect, consumes the single beat, completes the run; later presses are
// ignored (no extra results).
func TestTap_SweepExactHit(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 8, SlotA)
	if !tp.Done() {
		t.Fatalf("Done() = false, want true after exact hit")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: 0, Tier: int(TierPerfect)},
	})
	if got := tp.Open(); got != -1 {
		t.Fatalf("Open() = %v, want -1 when done", got)
	}
	if got := tp.NextFrame(); got != -1 {
		t.Fatalf("NextFrame() = %v, want -1 when done", got)
	}

	tapPressAt(tp, fs, 4, SlotA) // post-Done presses ignored
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: 0, Tier: int(TierPerfect)},
	})
}

// TestTap_SweepEarlyLateBands: presses across the signed band radii each
// consume the single beat with the mapped tier (offset frames-Travel), and
// once consumed a later press adds no extra result.
func TestTap_SweepEarlyLateBands(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	cases := []struct {
		name string
		at   int // press frame
		want int // signed offset = at - Travel
		tier int
	}{
		{"early great", 6, -2, int(TierGreat)},
		{"late great", 10, 2, int(TierGreat)},
		{"late good", 13, 5, int(TierGood)},
		{"later poor", 14, 6, int(TierPoor)},
		{"late poor", 16, 8, int(TierPoor)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tp, fs := tapHarness(t, cfg)
			tapPressAt(tp, fs, c.at, SlotA)
			if !tp.Done() {
				t.Fatalf("Done() = false, want true after consuming press at %d", c.at)
			}
			wantTapResults(t, tp.Results(), []TapResult{
				{Beat: 0, Target: 8, Offset: c.want, Tier: c.tier},
			})
			tapPress(tp, fs, SlotA) // done: press ignored
			wantTapResults(t, tp.Results(), []TapResult{
				{Beat: 0, Target: 8, Offset: c.want, Tier: c.tier},
			})
		})
	}
}

// TestTap_SweepOutOfBandPressDoesNotConsume: a press far before the beat is
// recorded as a tier-0 miss (Auto false) but leaves the beat open; a later
// in-band press consumes the same beat.
func TestTap_SweepOutOfBandPressDoesNotConsume(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 20
	cfg.Late = 4
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 8, SlotA) // offset -12 → tier 0
	if got := tp.Open(); got != 0 {
		t.Fatalf("Open() after tier-0 press = %v, want 0 (not consumed)", got)
	}
	if tp.Done() {
		t.Fatal("Done() = true after tier-0 press, want false")
	}

	tapPressAt(tp, fs, 9, SlotA) // frames 9..17 idle, press at 18: offset -2 → great
	if !tp.Done() {
		t.Fatalf("Done() = false, want true after in-band press")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 20, Offset: -12, Tier: int(TierMiss)},
		{Beat: 0, Target: 20, Offset: -2, Tier: int(TierGreat)},
	})
}

// TestTap_SweepNoPressAutoMiss: an unpressed beat auto-misses at offset
// Late+1 (Auto true, tier 0); the run completes and frames freeze after.
func TestTap_SweepNoPressAutoMiss(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	cfg.Late = 4
	tp, _ := tapHarness(t, cfg)

	tapIdle(tp, 14) // frames 0..13; auto-miss fires at frame 13
	if !tp.Done() {
		t.Fatalf("Done() = false, want true after auto-miss")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: 5, Tier: int(TierMiss), Auto: true},
	})
	prog := tp.Progress()
	tapIdle(tp, 20) // frozen after done
	if got := tp.Progress(); got != prog {
		t.Fatalf("Progress() after done = %v, want frozen %v", got, prog)
	}
}

// TestTap_SweepPressOnAutoBoundaryWins: a press landing on the auto-miss
// boundary frame is judged first (offset +5 → good, consumes) and no auto
// record is added.
func TestTap_SweepPressOnAutoBoundaryWins(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	cfg.Late = 4
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 13, SlotA) // idle 0..12, press judged at frame 13
	if !tp.Done() {
		t.Fatalf("Done() = false, want true after boundary press")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: 5, Tier: int(TierGood)},
	})
}

// TestTap_IntervalFullClear: one perfect press per periodic beat completes the
// whole schedule with three perfect records.
func TestTap_IntervalFullClear(t *testing.T) {
	cfg := TapConfig{
		Mode: TapInterval, Start: 10, Spacing: 10, Count: 3, Late: 5,
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 10, SlotA)
	if got := tp.Open(); got != 1 {
		t.Fatalf("Open() after beat 0 = %v, want 1", got)
	}
	tapPressAt(tp, fs, 9, SlotA) // press at frame 20
	tapPressAt(tp, fs, 9, SlotA) // press at frame 30
	if !tp.Done() {
		t.Fatalf("Done() = false, want true after 3 perfect presses")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 10, Offset: 0, Tier: int(TierPerfect)},
		{Beat: 1, Target: 20, Offset: 0, Tier: int(TierPerfect)},
		{Beat: 2, Target: 30, Offset: 0, Tier: int(TierPerfect)},
	})
}

// TestTap_IntervalAutoMissCascade: with no presses each beat auto-misses at
// offset Late+1 in order; the run completes with only Auto records.
func TestTap_IntervalAutoMissCascade(t *testing.T) {
	cfg := TapConfig{
		Mode: TapInterval, Start: 10, Spacing: 10, Count: 3, Late: 5,
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
	tp, _ := tapHarness(t, cfg)

	for !tp.Done() {
		tapIdle(tp, 1)
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 10, Offset: 6, Tier: int(TierMiss), Auto: true},
		{Beat: 1, Target: 20, Offset: 6, Tier: int(TierMiss), Auto: true},
		{Beat: 2, Target: 30, Offset: 6, Tier: int(TierMiss), Auto: true},
	})
	if got := tp.Progress(); got != 1 {
		t.Fatalf("Progress() after full cascade = %v, want 1 (clamped)", got)
	}
}

// TestTap_IntervalEarlyPressJudgesOpenBeat: an early press is scored against
// the open beat and consumes it; the next open beat is the following target.
func TestTap_IntervalEarlyPressJudgesOpenBeat(t *testing.T) {
	cfg := TapConfig{
		Mode: TapInterval, Start: 10, Spacing: 10, Count: 3, Late: 20,
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 5, SlotA) // offset -5 → good, consumes beat 0
	if got := tp.Open(); got != 1 {
		t.Fatalf("Open() = %v, want 1", got)
	}
	if got := tp.NextFrame(); got != 20 {
		t.Fatalf("NextFrame() = %v, want 20", got)
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 10, Offset: -5, Tier: int(TierGood)},
	})
}

// TestTap_IntervalTier0SpamLeavesBeatOpen: tier-0 spam presses are recorded
// without consuming; an in-band press consumes beat 0, and Done only arrives
// after beat 1 resolves.
func TestTap_IntervalTier0SpamLeavesBeatOpen(t *testing.T) {
	cfg := TapConfig{
		Mode: TapInterval, Start: 20, Spacing: 10, Count: 2, Late: 5,
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	}
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 0, SlotA) // offset -20 → tier 0
	tapPressAt(tp, fs, 0, SlotA) // offset -19 → tier 0 (frame 1)
	tapPressAt(tp, fs, 0, SlotA) // offset -18 → tier 0 (frame 2)
	if got := tp.Open(); got != 0 {
		t.Fatalf("Open() after spam = %v, want 0 (beat open)", got)
	}
	if tp.Done() {
		t.Fatal("Done() = true after tier-0 spam, want false")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 20, Offset: -20, Tier: int(TierMiss)},
		{Beat: 0, Target: 20, Offset: -19, Tier: int(TierMiss)},
		{Beat: 0, Target: 20, Offset: -18, Tier: int(TierMiss)},
	})

	tapPressAt(tp, fs, 15, SlotA) // frames 3..17 idle, press at 18: offset -2 → great
	if got := tp.Open(); got != 1 {
		t.Fatalf("Open() after in-band press = %v, want 1", got)
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 20, Offset: -20, Tier: int(TierMiss)},
		{Beat: 0, Target: 20, Offset: -19, Tier: int(TierMiss)},
		{Beat: 0, Target: 20, Offset: -18, Tier: int(TierMiss)},
		{Beat: 0, Target: 20, Offset: -2, Tier: int(TierGreat)},
	})

	for !tp.Done() {
		tapIdle(tp, 1) // beat 1 auto-misses at frame 36
	}
	wantTapResults(t, tp.Results(), append(
		[]TapResult{
			{Beat: 0, Target: 20, Offset: -20, Tier: int(TierMiss)},
			{Beat: 0, Target: 20, Offset: -19, Tier: int(TierMiss)},
			{Beat: 0, Target: 20, Offset: -18, Tier: int(TierMiss)},
			{Beat: 0, Target: 20, Offset: -2, Tier: int(TierGreat)},
		},
		TapResult{Beat: 1, Target: 30, Offset: 6, Tier: int(TierMiss), Auto: true},
	))
}

// TestTap_SlotFiltering: zero-value Slot defaults to SlotA (other-slot presses
// ignored); an explicit slot is honored; an invalid slot normalizes to SlotA.
func TestTap_SlotFiltering(t *testing.T) {
	t.Run("default SlotA ignores other slots", func(t *testing.T) {
		cfg := tapCfg()
		cfg.Travel = 8
		tp, fs := tapHarness(t, cfg)
		tapPressAt(tp, fs, 8, SlotB)
		if tp.Done() || len(tp.Results()) != 0 {
			t.Fatalf("SlotB press judged: Done()=%v Results()=%+v", tp.Done(), tp.Results())
		}
		tapPressAt(tp, fs, 0, SlotA) // frame 9: offset +1 → perfect
		if !tp.Done() {
			t.Fatalf("Done() = false, want true after SlotA press")
		}
		wantTapResults(t, tp.Results(), []TapResult{
			{Beat: 0, Target: 8, Offset: 1, Tier: int(TierPerfect)},
		})
	})

	t.Run("custom slot honored", func(t *testing.T) {
		cfg := tapCfg()
		cfg.Slot = SlotC
		cfg.Travel = 8
		tp, fs := tapHarness(t, cfg)
		tapPressAt(tp, fs, 8, SlotA)
		if tp.Done() || len(tp.Results()) != 0 {
			t.Fatalf("SlotA press judged while slot C: Done()=%v Results()=%+v", tp.Done(), tp.Results())
		}
		tapPressAt(tp, fs, 0, SlotC) // frame 9: offset +1 → perfect
		if !tp.Done() {
			t.Fatalf("Done() = false, want true after SlotC press")
		}
		wantTapResults(t, tp.Results(), []TapResult{
			{Beat: 0, Target: 8, Offset: 1, Tier: int(TierPerfect)},
		})
	})

	t.Run("invalid slot normalizes to SlotA", func(t *testing.T) {
		cfg := tapCfg()
		cfg.Slot = Slot(99)
		cfg.Travel = 8
		tp, fs := tapHarness(t, cfg)
		tapPressAt(tp, fs, 8, SlotA) // offset 0 → perfect
		if !tp.Done() {
			t.Fatalf("Done() = false, want true (Slot(99) → SlotA)")
		}
		wantTapResults(t, tp.Results(), []TapResult{
			{Beat: 0, Target: 8, Offset: 0, Tier: int(TierPerfect)},
		})
	})
}

// TestTap_Normalization: Travel/Late < 0 → 0, negative radii → 0, Spacing <= 0
// → 1 and Count <= 0 → an immediately-done empty schedule with no results.
func TestTap_Normalization(t *testing.T) {
	t.Run("negative travel/late/radii normalize", func(t *testing.T) {
		tp, fs := tapHarness(t, TapConfig{
			Mode: TapSweep, Travel: -3, Late: -2,
			Perfect: -1, Great: 0, Good: 0, Poor: 0,
		})
		if got := tp.Target(0); got != 0 {
			t.Fatalf("Target(0) = %v, want 0 (Travel -3 → 0)", got)
		}
		tapPressAt(tp, fs, 0, SlotA) // offset 0 but all radii 0 → tier 0, not consumed
		if got := tp.Open(); got != 0 {
			t.Fatalf("Open() = %v, want 0 (all-miss radii do not consume)", got)
		}
		for !tp.Done() {
			tapIdle(tp, 1) // auto-miss at frame 1 (Late 0)
		}
		wantTapResults(t, tp.Results(), []TapResult{
			{Beat: 0, Target: 0, Offset: 0, Tier: int(TierMiss)},
			{Beat: 0, Target: 0, Offset: 1, Tier: int(TierMiss), Auto: true},
		})
	})

	t.Run("non-positive spacing normalizes to 1", func(t *testing.T) {
		cases := []struct {
			name    string
			spacing int
		}{
			{"zero", 0},
			{"negative", -2},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				cfg := TapConfig{
					Mode: TapInterval, Start: 10, Spacing: c.spacing, Count: 2,
					Perfect: 2, Great: 4, Good: 6, Poor: 10,
				}
				tp, fs := tapHarness(t, cfg)
				if got := tp.Target(1); got != 11 {
					t.Fatalf("Target(1) = %v, want 11 (Spacing → 1)", got)
				}
				tapPressAt(tp, fs, 10, SlotA) // beat 0 exact
				tapPressAt(tp, fs, 0, SlotA)  // frame 11: beat 1 exact
				if !tp.Done() {
					t.Fatalf("Done() = false, want true after both beats")
				}
				wantTapResults(t, tp.Results(), []TapResult{
					{Beat: 0, Target: 10, Offset: 0, Tier: int(TierPerfect)},
					{Beat: 1, Target: 11, Offset: 0, Tier: int(TierPerfect)},
				})
			})
		}
	})

	t.Run("non-positive count is empty schedule", func(t *testing.T) {
		for _, count := range []int{0, -3} {
			tp, fs := tapHarness(t, TapConfig{
				Mode: TapInterval, Start: 10, Spacing: 10, Count: count,
				Perfect: 2, Great: 4, Good: 6, Poor: 10,
			})
			if !tp.Done() {
				t.Fatalf("Done() = false for Count %d, want true", count)
			}
			if got := tp.Open(); got != -1 {
				t.Fatalf("Open() = %v, want -1", got)
			}
			if got := tp.NextFrame(); got != -1 {
				t.Fatalf("NextFrame() = %v, want -1", got)
			}
			if got := tp.Target(0); got != -1 {
				t.Fatalf("Target(0) = %v, want -1", got)
			}
			if got := tp.Progress(); got != 0 {
				t.Fatalf("Progress() = %v, want 0", got)
			}
			tapPress(tp, fs, SlotA) // Updates are inert on the empty schedule
			if len(tp.Results()) != 0 {
				t.Fatalf("Results() = %+v, want none", tp.Results())
			}
		}
	})
}

// TestTap_Reset: Reset clears results, re-arms beat 0 and zeroes frames so the
// next press is judged from frame 0 again.
func TestTap_Reset(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	tp, fs := tapHarness(t, cfg)

	tapPressAt(tp, fs, 6, SlotA) // offset -2 → great, consumes
	if !tp.Done() {
		t.Fatalf("Done() = false, want true before Reset")
	}
	tp.Reset()
	if len(tp.Results()) != 0 {
		t.Fatalf("Results() after Reset = %+v, want empty", tp.Results())
	}
	if got := tp.Open(); got != 0 {
		t.Fatalf("Open() after Reset = %v, want 0", got)
	}
	if tp.Done() {
		t.Fatal("Done() after Reset = true, want false")
	}
	if got := tp.Progress(); got != 0 {
		t.Fatalf("Progress() after Reset = %v, want 0", got)
	}

	tapPressAt(tp, fs, 0, SlotA) // frame 0 again: offset -8 → poor, consumes
	if !tp.Done() {
		t.Fatalf("Done() = false, want true after post-Reset press")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: -8, Tier: int(TierPoor)},
	})
}

// TestTap_DisabledFreeze: SetEnabled(false) freezes input, auto-miss and the
// frame counter; re-enabling resumes with the same frame counter, so the
// auto-miss fires on the same elapsed frame as if never disabled. Reset
// preserves the enabled state.
func TestTap_DisabledFreeze(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	cfg.Late = 4
	tp, fs := tapHarness(t, cfg)

	tapIdle(tp, 6) // frames 6
	prog := tp.Progress()
	tp.SetEnabled(false)

	tapPressAt(tp, fs, 0, SlotA) // press at frame 6 → ignored
	tapIdle(tp, 10)              // would auto-miss at frame 13 if running
	if len(tp.Results()) != 0 {
		t.Fatalf("Results() while disabled = %+v, want empty", tp.Results())
	}
	if got := tp.Open(); got != 0 {
		t.Fatalf("Open() while disabled = %v, want 0", got)
	}
	if got := tp.Progress(); got != prog {
		t.Fatalf("Progress() while disabled = %v, want frozen %v", got, prog)
	}

	tp.SetEnabled(true)
	tapIdle(tp, 8) // frames 7..13; auto-miss at frame 13 (6 + 8 = 14 frames from start)
	if !tp.Done() {
		t.Fatalf("Done() = false after re-enable resume, want true")
	}
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: 5, Tier: int(TierMiss), Auto: true},
	})

	tp.SetEnabled(false)
	tp.Reset() // enabled state preserved: still frozen
	tapPress(tp, fs, SlotA)
	if len(tp.Results()) != 0 {
		t.Fatalf("Results() after disabled Reset+press = %+v, want empty", tp.Results())
	}
	if got := tp.Progress(); got != 0 {
		t.Fatalf("Progress() after disabled Reset = %v, want 0", got)
	}
	tp.SetEnabled(true)
	tapIdle(tp, 14) // frame 13 auto-miss from a fresh frame counter
	wantTapResults(t, tp.Results(), []TapResult{
		{Beat: 0, Target: 8, Offset: 5, Tier: int(TierMiss), Auto: true},
	})
}

// TestTap_ReadStateSmoke: Target/NextFrame/Open reads over the schedule
// lifecycle, Open() == -1 and NextFrame() == -1 when done, Progress clamped at
// 1 after an over-running finish and 0 on the empty schedule.
func TestTap_ReadStateSmoke(t *testing.T) {
	t.Run("schedule reads over lifecycle", func(t *testing.T) {
		cfg := tapCfg()
		cfg.Travel = 8
		tp, _ := tapHarness(t, cfg)
		if got := tp.Target(0); got != 8 {
			t.Fatalf("Target(0) = %v, want 8", got)
		}
		if got := tp.Target(1); got != -1 {
			t.Fatalf("Target(1) = %v, want -1 (out of range)", got)
		}
		if got := tp.Target(-1); got != -1 {
			t.Fatalf("Target(-1) = %v, want -1 (out of range)", got)
		}
		if got := tp.NextFrame(); got != 8 {
			t.Fatalf("NextFrame() = %v, want 8", got)
		}
		if got := tp.Open(); got != 0 {
			t.Fatalf("Open() = %v, want 0", got)
		}
		for !tp.Done() {
			tapIdle(tp, 1)
		}
		if got := tp.Open(); got != -1 {
			t.Fatalf("Open() when done = %v, want -1", got)
		}
		if got := tp.NextFrame(); got != -1 {
			t.Fatalf("NextFrame() when done = %v, want -1", got)
		}
		if got := tp.Progress(); got != 1 {
			t.Fatalf("Progress() when done = %v, want 1 (clamped)", got)
		}
	})

	t.Run("empty schedule progress zero", func(t *testing.T) {
		tp, _ := tapHarness(t, TapConfig{
			Mode: TapInterval, Start: 10, Count: 0,
			Perfect: 2, Great: 4, Good: 6, Poor: 10,
		})
		if got := tp.Progress(); got != 0 {
			t.Fatalf("Progress() on empty schedule = %v, want 0", got)
		}
		if got := tp.Target(0); got != -1 {
			t.Fatalf("Target(0) on empty schedule = %v, want -1", got)
		}
	})
}

// TestTap_DrawSmoke: TimingTap.Draw renders track + hit line + marker over a
// headless image at open, mid-run and done states; nil dst and empty rect are
// safe no-ops; the empty schedule draws the track only.
func TestTap_DrawSmoke(t *testing.T) {
	cfg := tapCfg()
	cfg.Travel = 8
	tp, _ := tapHarness(t, cfg)
	r := image.Rect(0, 0, 100, 20)
	img := ebiten.NewImage(100, 20)
	empty := image.Rect(0, 0, 0, 0)

	requireNoPanic(t, "Draw nil dst", func() {
		tp.Draw(nil, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw empty rect", func() {
		tp.Draw(img, empty, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw at open beat", func() {
		tp.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	tapIdle(tp, 5)
	requireNoPanic(t, "Draw mid-run", func() {
		tp.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
	for !tp.Done() {
		tapIdle(tp, 1)
	}
	requireNoPanic(t, "Draw when done", func() {
		tp.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})

	emptyTP, _ := tapHarness(t, TapConfig{
		Mode: TapInterval, Start: 10, Count: 0,
		Perfect: 2, Great: 4, Good: 6, Poor: 10,
	})
	requireNoPanic(t, "Draw empty schedule", func() {
		emptyTP.Draw(img, r, trackNRGBA, lineNRGBA, fillNRGBA)
	})
}

// TestTap_NormalizationIndividualRadii: each negative radius clamps to 0
// independently, and a sweep with a mixed degenerate set still constructs,
// judges through the sorted DefaultQualityModel and auto-misses on schedule
// (covers the Perfect/Great/Good clamp branches the all-zero case collapses).
func TestTap_NormalizationIndividualRadii(t *testing.T) {
	cases := []struct {
		name           string
		perfect, great int
		good, poor     int
		hitOffset      int
		wantHitTier    int
		wantHitConsume bool
	}{
		{"only perfect negative", -5, 4, 6, 10, -2, int(TierGreat), true},
		{"only great negative", 2, -5, 6, 10, -2, int(TierGood), true}, // radii clamp → {0,2,6,10}: offset -2 in good band [-5,-1)
		{"only good negative", 2, 4, -5, 10, -5, int(TierPoor), true},  // radii clamp → {0,2,4,10}: offset -5 in poor band [-9,-3)
		{"only poor negative", 2, 4, 6, -5, 0, int(TierGreat), true},   // radii clamp → {0,2,4,6}: offset 0 in great band [-1,1)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tp, fs := tapHarness(t, TapConfig{
				Mode: TapSweep, Travel: 20, Late: 3,
				Perfect: c.perfect, Great: c.great, Good: c.good, Poor: c.poor,
			})
			tapPressAt(tp, fs, 20+c.hitOffset, SlotA)
			results := tp.Results()
			if len(results) != 1 || results[0].Tier != c.wantHitTier || results[0].Auto {
				t.Fatalf("Results() = %+v, want one press at offset %d tier %d", results, c.hitOffset, c.wantHitTier)
			}
			if got := tp.Open(); (got == -1) != c.wantHitConsume {
				t.Fatalf("Open() = %v, want consumed=%v", got, c.wantHitConsume)
			}
			for !tp.Done() {
				tapIdle(tp, 1) // surviving degenerate band lets the beat auto-miss
			}
		})
	}
}

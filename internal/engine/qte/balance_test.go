package qte

// Implementation tests for balance.go: the Balance keep-in-the-zone
// controller over the 118 Meter. Balance polls qte.Current() for the two
// steer slots' continuous Pressed state each Update (hold to steer — the
// first qte sibling that does not use JustPressed), moves the marker
// outward from the zone mid by a per-frame drift that ramps with the centred
// streak, then hard-sets the value through meter.Set (IdleHold semantics; no
// meter Tick, no Add/Drain). Win = Budget consecutive frames that start
// inside the centre zone; LoseOnLeave makes any exit a Lost, otherwise exits
// only reset the streak/ramp. Input arrives through fakeSource held/released
// between frames; source stack drained via resetSource. No real time — frame
// counts are Update() calls.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// hold arms continuous steering on s: Pressed true, JustPressed cleared (a
// real KeyboardSource reports JustPressed for one frame only; Balance reads
// only Pressed).
func hold(fs *fakeSource, s Slot) {
	fs.justPressed[s] = false
	fs.pressed[s] = true
}

// release clears s's held state.
func release(fs *fakeSource, s Slot) { fs.release(s) }

// balanceHarness installs a fake source and returns a fresh Balance + source.
func balanceHarness(t *testing.T, cfg BalanceConfig) (*Balance, *fakeSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeSource()
	SetSource(fs)
	return NewBalance(cfg), fs
}

// frame advances one Update with no steer armed on either configured slot.
func frame(b *Balance, fs *fakeSource) {
	release(fs, b.cfg.Left)
	release(fs, b.cfg.Right)
	b.Update()
}

// frames advances n no-input frames.
func frames(b *Balance, fs *fakeSource, n int) {
	for i := 0; i < n; i++ {
		frame(b, fs)
	}
}

// steerFrame holds s for n consecutive frames (continuous Pressed steering).
func steerFrame(b *Balance, fs *fakeSource, s Slot, n int) {
	for i := 0; i < n; i++ {
		hold(fs, s)
		b.Update()
	}
	release(fs, s)
}

// B-1: a zero BalanceConfig wins immediately at construction (Budget 0), is
// Done, and stays Won across Reset — zero-value safe without touching input.
func TestBalance_ZeroValueWonImmediately(t *testing.T) {
	b := NewBalance(BalanceConfig{})
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() = %v, want BalanceWon", got)
	}
	if !b.Done() {
		t.Fatal("Done() = false, want true")
	}
	if got := b.Value(); got != 0 {
		t.Fatalf("Value() = %v, want 0", got)
	}
	if got := b.Ratio(); got != 0 {
		t.Fatalf("Ratio() = %v, want 0", got)
	}

	b.Reset()
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() after Reset = %v, want BalanceWon (Budget<=0 stays Won)", got)
	}
	if !b.Done() {
		t.Fatal("Done() after Reset = false, want true")
	}
}

// B-2: the slot pair normalizes to two distinct slots (invalid Left → SlotA;
// invalid Right or Right==Left → SlotB). Behavior probe: holding the
// normalized right slot moves the marker toward Max, holding the normalized
// left slot moves it toward Min.
func TestBalance_SlotNormalization(t *testing.T) {
	base := func(pair func(*BalanceConfig)) BalanceConfig {
		cfg := BalanceConfig{
			Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
			ZoneHalf: 50, // whole bar inside → no exit
			Nudge:    2,
			Budget:   100,
		}
		pair(&cfg)
		return cfg
	}
	cases := []struct {
		name  string
		cfg   BalanceConfig
		left  Slot // normalized left input
		right Slot // normalized right input
	}{
		{"invalid left to SlotA", base(func(c *BalanceConfig) { c.Left = Slot(99); c.Right = SlotC }), SlotA, SlotC},
		{"invalid right to SlotB", base(func(c *BalanceConfig) { c.Left = SlotC; c.Right = Slot(99) }), SlotC, SlotB},
		{"right equals left to SlotB", base(func(c *BalanceConfig) { c.Left = SlotD; c.Right = SlotD }), SlotD, SlotB},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, fs := balanceHarness(t, c.cfg)
			steerFrame(b, fs, c.right, 1) // Start 50, dir +1 at mid, steer +2
			if got := b.Value(); got != 52 {
				t.Fatalf("Value() after right steer = %v, want 52 (toward Max)", got)
			}
			b.Reset()
			steerFrame(b, fs, c.left, 1) // steer -2
			if got := b.Value(); got != 48 {
				t.Fatalf("Value() after left steer = %v, want 48 (toward Min)", got)
			}
		})
	}
}

// B-3: negative ZoneHalf/Drift/DriftRamp/Nudge normalize to 0 — the zone
// collapses onto mid, drift and steer are inert, and no input panics or moves
// the marker even with a slot held.
func TestBalance_NegativeTunablesClamped(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: -1, Drift: -1, DriftRamp: -1, Nudge: -1,
		Budget: 1000, LoseOnLeave: true,
	})
	frames(b, fs, 5)
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 (no drift)", got)
	}
	if got := b.Centred(); got != 5 {
		t.Fatalf("Centred() = %v, want 5 (point zone contains Start)", got)
	}
	steerFrame(b, fs, SlotA, 3) // Nudge clamped → no steer even while held
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() after steer = %v, want 50 (no nudge)", got)
	}
	if got := b.Status(); got != BalanceRunning {
		t.Fatalf("Status() = %v, want BalanceRunning", got)
	}
}

// B-4: with all motion zeroed, a Start inside the zone accumulates Budget
// frames and wins on the Budget-th Update; the marker never moves.
func TestBalance_WinOnEmptyFrames(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 20, // zone [30,70]
		Budget:   5, LoseOnLeave: true,
	})
	frames(b, fs, 5)
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() = %v, want BalanceWon", got)
	}
	if got := b.Centred(); got != 5 {
		t.Fatalf("Centred() = %v, want 5", got)
	}
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 (never moved)", got)
	}
}

// B-5: Budget 1 wins on the first frame a centred Start sees — checked before
// that frame's motion.
func TestBalance_BudgetOneWinsImmediately(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 20,
		Budget:   1,
	})
	frame(b, fs)
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() = %v, want BalanceWon", got)
	}
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 (no motion on the winning frame)", got)
	}
}

// B-6: outward drift with a ramp pushes a centred Start out of a narrow zone
// and LoseOnLeave loses the run — after 3 centred frames the marker has moved
// 2+7+12 units (ramp proven), and the frame after it leaves is Lost with the
// streak well below Budget.
func TestBalance_DriftRampLosesOnLeave(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 10, // zone [40,60]
		Drift:    2, DriftRamp: 5,
		Budget: 100, LoseOnLeave: true,
	})
	frames(b, fs, 3)
	if got := b.Value(); got != 71 {
		t.Fatalf("Value() after 3 centred frames = %v, want 71 (drift 2+7+12)", got)
	}
	if got := b.Centred(); got != 3 {
		t.Fatalf("Centred() = %v, want 3", got)
	}
	if got := b.Status(); got != BalanceRunning {
		t.Fatalf("Status() = %v, want BalanceRunning before the exit frame", got)
	}

	frame(b, fs) // starts at 71 > zoneHi 60 → Lost
	if got := b.Status(); got != BalanceLost {
		t.Fatalf("Status() = %v, want BalanceLost", got)
	}
	if !b.Done() {
		t.Fatal("Done() = false, want true (Lost is terminal)")
	}
	if got := b.Centred(); got != 3 {
		t.Fatalf("Centred() after Lost = %v, want 3 (streak frozen below Budget 100)", got)
	}
}

// B-7: LoseOnLeave=false turns an exit into a streak/ramp reset — the marker
// keeps drifting out, clamps at Max, never loses and the streak stays 0 once
// outside.
func TestBalance_LoseOnLeaveFalseRecovers(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 10, Drift: 2, DriftRamp: 5,
		Budget: 100, LoseOnLeave: false,
	})
	frames(b, fs, 3) // v=71, centred 3
	if got := b.Value(); got != 71 {
		t.Fatalf("Value() after 3 frames = %v, want 71", got)
	}
	frame(b, fs) // exit frame: streak resets, marker continues outward
	if got := b.Centred(); got != 0 {
		t.Fatalf("Centred() after exit = %v, want 0 (streak reset)", got)
	}
	if got := b.Status(); got != BalanceRunning {
		t.Fatalf("Status() after exit = %v, want BalanceRunning", got)
	}
	if got := b.Value(); got != 73 {
		t.Fatalf("Value() after exit = %v, want 73 (base drift restored)", got)
	}

	frames(b, fs, 100) // drift clamps at Max, still Running
	if got := b.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100 (clamped at Max)", got)
	}
	if got := b.Centred(); got != 0 {
		t.Fatalf("Centred() = %v, want 0 (outside zone)", got)
	}
	if got := b.Status(); got != BalanceRunning {
		t.Fatalf("Status() = %v, want BalanceRunning (never Lost)", got)
	}
}

// B-8: holding the Left slot continuously steers against rightward drift
// (Nudge > Drift) until the marker crosses back below mid; releasing leaves
// it left of centre. The Right slot is the mirror on the left side.
func TestBalance_SteeringCountersDrift(t *testing.T) {
	cfg := BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 30, // zone [20,80] → no exit during the probe
		Drift:    1, Nudge: 2,
		Budget: 100,
	}

	t.Run("left slot counters rightward drift", func(t *testing.T) {
		b, fs := balanceHarness(t, cfg)
		frames(b, fs, 2) // 50 → 51 → 52 (drift right)
		steerFrame(b, fs, SlotA, 3)
		// 52 → 51 → 50 → 49 (each frame net -1 while v >= mid)
		if got := b.Value(); got != 49 {
			t.Fatalf("Value() after left hold = %v, want 49 (crossed below mid)", got)
		}
		frame(b, fs) // released: drift now pushes left, marker stays left of centre
		if got := b.Value(); got != 48 {
			t.Fatalf("Value() after release = %v, want 48 (left of centre)", got)
		}
	})

	t.Run("right slot counters leftward drift", func(t *testing.T) {
		b, fs := balanceHarness(t, cfg)
		frame(b, fs)                // 50 → 51
		steerFrame(b, fs, SlotA, 2) // push left across mid: 51 → 50 → 49
		steerFrame(b, fs, SlotB, 3) // right steer against leftward drift
		// 49 (dir -1, drift -1 +2 → +1) → 50 → 53 → 56 (dir flips at mid)
		if got := b.Value(); got != 56 {
			t.Fatalf("Value() after right hold = %v, want 56 (crossed above mid)", got)
		}
	})
}

// B-9: a deterministic hold-Left/release pulse schedule keeps the marker
// inside the zone long enough to reach Budget against constant drift — the
// run wins on the exact precomputed frame.
func TestBalance_DeterministicPulseWin(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 5, // zone [45,55]
		Drift:    1, Nudge: 2,
		Budget: 8, LoseOnLeave: false,
	})
	// Frame values: 51,52,53,54, 53(hold L),54,55, win(hold L) at frame 8.
	schedule := []bool{false, false, false, false, true, false, false, true} // true = hold Left
	for i, holdLeft := range schedule {
		if holdLeft {
			hold(fs, SlotA)
		} else {
			release(fs, SlotA)
		}
		b.Update()
		release(fs, SlotA)
		wantRunning := i+1 < len(schedule)
		if got := (b.Status() == BalanceRunning); got != wantRunning {
			t.Fatalf("frame %d running = %v, want %v", i+1, got, wantRunning)
		}
	}
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() = %v, want BalanceWon", got)
	}
	if got := b.Centred(); got != 8 {
		t.Fatalf("Centred() = %v, want 8", got)
	}
	if got := b.Value(); got != 55 {
		t.Fatalf("Value() = %v, want 55 (winning frame does not move)", got)
	}
}

// B-10: Update() no-ops once the run is Won or the controller is disabled —
// armed steer input moves neither the value nor the status. Re-enabling
// resumes exactly where it froze.
func TestBalance_NoopWhenDoneOrDisabled(t *testing.T) {
	t.Run("won freezes motion", func(t *testing.T) {
		b, fs := balanceHarness(t, BalanceConfig{
			Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
			ZoneHalf: 10, Nudge: 2,
			Budget: 3,
		})
		frames(b, fs, 3) // centred 3 → Won, no motion (drift 0)
		if got := b.Status(); got != BalanceWon {
			t.Fatalf("Status() = %v, want BalanceWon", got)
		}
		steerFrame(b, fs, SlotB, 3) // would push +2/frame while Running
		if got := b.Value(); got != 50 {
			t.Fatalf("Value() after Won steer = %v, want 50 (frozen)", got)
		}
		if got := b.Status(); got != BalanceWon {
			t.Fatalf("Status() = %v, want BalanceWon (unchanged)", got)
		}
	})

	t.Run("disabled freezes mid-run", func(t *testing.T) {
		b, fs := balanceHarness(t, BalanceConfig{
			Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
			ZoneHalf: 10, Nudge: 2,
			Budget: 100,
		})
		steerFrame(b, fs, SlotB, 3) // 50 → 52 → 54 → 56
		if got := b.Value(); got != 56 {
			t.Fatalf("Value() = %v, want 56", got)
		}

		b.SetEnabled(false)
		steerFrame(b, fs, SlotB, 3)
		if got := b.Value(); got != 56 {
			t.Fatalf("Value() while disabled = %v, want 56 (frozen)", got)
		}
		if got := b.Status(); got != BalanceRunning {
			t.Fatalf("Status() while disabled = %v, want BalanceRunning", got)
		}

		b.SetEnabled(true)
		steerFrame(b, fs, SlotB, 2) // 56 → 58 → 60
		if got := b.Value(); got != 60 {
			t.Fatalf("Value() after re-enable = %v, want 60", got)
		}
	})
}

// B-11: Reset re-arms a finished run — meter back to Start, streak cleared,
// status Running — and the same config wins again from a clean slate.
func TestBalance_ResetRearms(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 10,
		Budget:   3,
	})
	frames(b, fs, 3)
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() = %v, want BalanceWon", got)
	}

	b.Reset()
	if got := b.Status(); got != BalanceRunning {
		t.Fatalf("Status() after Reset = %v, want BalanceRunning", got)
	}
	if got := b.Centred(); got != 0 {
		t.Fatalf("Centred() after Reset = %v, want 0", got)
	}
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() after Reset = %v, want 50 (Start)", got)
	}

	frames(b, fs, 3)
	if got := b.Status(); got != BalanceWon {
		t.Fatalf("Status() after second run = %v, want BalanceWon", got)
	}
}

// B-12: threshold events fire through meter.Set on the drift path — once per
// direction, exactly like the meter contract (no retroactive fire at Start).
func TestBalance_ThresholdsFireOncePerDirection(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50, Thresholds: []float64{60}},
		ZoneHalf: 50, // whole bar inside
		Drift:    5, Nudge: 8,
		Budget: 100,
	})
	events := collectMeterEvents(t, b.meter)

	frames(b, fs, 3) // 50 → 55 (c1) → 60 up(60) (c2) → 65 (c3)
	if got := b.Value(); got != 65 {
		t.Fatalf("Value() = %v, want 65", got)
	}
	wantEvents(t, *events, []ThresholdEvent{up(60)})

	steerFrame(b, fs, SlotA, 2) // 65 → 62 → 59 down(60)
	if got := b.Value(); got != 59 {
		t.Fatalf("Value() after steer = %v, want 59", got)
	}
	wantEvents(t, *events, []ThresholdEvent{up(60), down(60)})
}

// B-13: Draw guards — nil dst, empty rect and nil zone/marker colors are safe
// no-ops; a normal draw over a headless image does not panic.
func TestBalance_DrawGuards(t *testing.T) {
	b, _ := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50},
		ZoneHalf: 10,
		Budget:   5,
	})
	r := image.Rect(0, 0, 64, 8)
	requireNoPanic(t, "Draw nil dst", func() {
		b.Draw(nil, r, trackNRGBA, fillNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw empty rect", func() {
		b.Draw(ebiten.NewImage(64, 8), image.Rectangle{}, trackNRGBA, fillNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw nil zone and marker colors", func() {
		b.Draw(ebiten.NewImage(64, 8), r, trackNRGBA, nil, nil)
	})
	requireNoPanic(t, "Draw normal", func() {
		b.Draw(ebiten.NewImage(64, 8), r, trackNRGBA, fillNRGBA, fillNRGBA)
	})
	requireNoPanic(t, "Draw zero value", func() {
		NewBalance(BalanceConfig{}).Draw(ebiten.NewImage(64, 8), r, trackNRGBA, fillNRGBA, fillNRGBA)
	})
}

// B-14: OnThreshold delegates the meter's crossing handler — a spy installed
// through the controller's OnThreshold receives exactly the events meter.Set
// fires on the steer path (B-12 covers the up-crossing; this pins the
// down-crossing through the delegate).
func TestBalance_OnThresholdDelegates(t *testing.T) {
	b, fs := balanceHarness(t, BalanceConfig{
		Meter:    MeterConfig{Min: 0, Max: 100, Start: 50, Thresholds: []float64{40}},
		ZoneHalf: 50, // whole bar inside → steer freely
		Nudge:    5,
		Budget:   100,
	})
	var events []ThresholdEvent
	b.OnThreshold(func(ev ThresholdEvent) { events = append(events, ev) })
	steerFrame(b, fs, SlotA, 3) // 50 → 45 → 40 → 35 crossing 40 down
	if got := b.Value(); got != 35 {
		t.Fatalf("Value() = %v, want 35", got)
	}
	wantEvents(t, events, []ThresholdEvent{down(40)})
}

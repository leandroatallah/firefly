package qte

import "testing"

// joltConfig is the still-until-nudged baseline used by the BJ-* tests: the
// marker does not drift, so every value change comes from a jolt.
func joltConfig() BalanceConfig {
	return BalanceConfig{
		Left:  SlotA,
		Right: SlotB,
		Meter: MeterConfig{
			Min: 0, Max: 100, Start: 50,
			IdleMode: IdleHold,
		},
		ZoneHalf:     20,
		Drift:        0,
		DriftRamp:    0,
		Nudge:        2,
		Budget:       600,
		LoseOnLeave:  true,
		JoltEvery:    10,
		JoltStrength: 5,
		JoltSeed:     7,
	}
}

// BJ-1: with jolts off (the zero-value config) and no drift the marker never
// moves — the pre-jolt behaviour is strictly preserved.
func TestBalance_NoJoltKeepsStill(t *testing.T) {
	cfg := joltConfig()
	cfg.JoltEvery = 0
	cfg.JoltStrength = 0
	resetSource(t)
	SetSource(newFakeSource())

	b := NewBalance(cfg)
	for i := 0; i < 120; i++ {
		b.Update()
	}
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 (still marker)", got)
	}
	if b.Status() != BalanceWon {
		t.Log("still marker never left the zone; status legitimately moved to Won")
	}
}

// BJ-2: every JoltEvery frames the marker takes exactly one JoltStrength
// impulse (sign from the seeded RNG) and nothing else.
func TestBalance_JoltEveryFrames(t *testing.T) {
	resetSource(t)
	SetSource(newFakeSource())
	b := NewBalance(joltConfig())

	for i := 1; i <= 9; i++ {
		b.Update()
		if got := b.Value(); got != 50 {
			t.Fatalf("frame %d: Value() = %v, want 50 before the first jolt", i, got)
		}
	}
	b.Update() // frame 10 → first jolt
	got := b.Value()
	if got != 45 && got != 55 {
		t.Fatalf("Value() = %v after first jolt, want 45 or 55", got)
	}
}

// BJ-3: negative JoltStrength normalizes to 0, so no jolt ever lands.
func TestBalance_NegativeJoltStrengthClamps(t *testing.T) {
	cfg := joltConfig()
	cfg.JoltStrength = -5
	resetSource(t)
	SetSource(newFakeSource())

	b := NewBalance(cfg)
	for i := 0; i < 50; i++ {
		b.Update()
	}
	if got := b.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 with a clamped jolt strength", got)
	}
}

// BJ-4: the jolt sequence is deterministic per seed, before and after Reset.
func TestBalance_JoltDeterminism(t *testing.T) {
	resetSource(t)
	SetSource(newFakeSource())

	first := NewBalance(joltConfig())
	second := NewBalance(joltConfig())
	for i := 0; i < 60; i++ {
		first.Update()
		second.Update()
		if first.Value() != second.Value() {
			t.Fatalf("frame %d: same-seed runs diverged (%v vs %v)", i, first.Value(), second.Value())
		}
	}

	third := NewBalance(joltConfig())
	for i := 0; i < 30; i++ {
		third.Update()
	}
	first.Reset()
	for i := 0; i < 30; i++ {
		first.Update()
	}
	if first.Value() != third.Value() {
		t.Fatalf("after Reset Value() = %v, want %v (fresh 30-frame run)", first.Value(), third.Value())
	}
}

// BJ-5: Budget/Progress report the hold readout: 0 at the start, 0.5 halfway,
// 1 once won, and 1 for a config that wins at construction.
func TestBalance_Progress(t *testing.T) {
	cfg := joltConfig()
	cfg.Budget = 120
	cfg.JoltEvery = 0
	resetSource(t)
	SetSource(newFakeSource())

	b := NewBalance(cfg)
	if b.Budget() != 120 {
		t.Fatalf("Budget() = %d, want 120", b.Budget())
	}
	if got := b.Progress(); got != 0 {
		t.Fatalf("Progress() = %v before any centred frame, want 0", got)
	}
	for i := 0; i < 60; i++ {
		b.Update()
	}
	if got := b.Progress(); got != 0.5 {
		t.Fatalf("Progress() = %v at half the budget, want 0.5", got)
	}
	for i := 0; i < 60 && b.Status() == BalanceRunning; i++ {
		b.Update()
	}
	if b.Status() != BalanceWon {
		t.Fatalf("Status() = %v, want BalanceWon", b.Status())
	}
	if got := b.Progress(); got != 1 {
		t.Fatalf("Progress() = %v after winning, want 1", got)
	}

	free := NewBalance(BalanceConfig{Meter: MeterConfig{Min: 0, Max: 100, Start: 50}, Budget: 0})
	if got := free.Progress(); got != 1 {
		t.Errorf("Progress() = %v for an already-won config, want 1", got)
	}
}

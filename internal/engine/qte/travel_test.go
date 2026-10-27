package qte

// Red-phase tests for SPEC §3.2 travel.go (AC-9): Travel interpolates from
// start toward end over a frame budget; elapsed caps at budget; budget<=0 is
// the deterministic instant-complete case (no division-by-zero/NaN —
// Behavioral Edge Case 7). Triples T-1..T-4.

import (
	"math"
	"testing"
)

// tick advances the travel n frames.
func tick(t *testing.T, tr *Travel, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		tr.Tick()
	}
}

// T-1 [AC-9]: forward sweep over a 10-frame budget: halfway at 5 Ticks,
// complete at 10.
func TestTravel_ForwardSweep(t *testing.T) {
	tr := NewTravel(0, 100, 10)

	if tr.Done() {
		t.Fatal("Done() = true at start, want false")
	}
	tick(t, tr, 5)
	if got := tr.Elapsed(); got != 5 {
		t.Fatalf("Elapsed() = %d, want 5", got)
	}
	if got := tr.Progress(); got != 0.5 {
		t.Fatalf("Progress() = %v, want 0.5", got)
	}
	if got := tr.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50", got)
	}
	if tr.Done() {
		t.Fatal("Done() = true at 5 Ticks, want false")
	}

	tick(t, tr, 5)
	if !tr.Done() {
		t.Fatal("Done() = false at 10 Ticks, want true")
	}
	if got := tr.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100", got)
	}
	if got := tr.Progress(); got != 1 {
		t.Fatalf("Progress() = %v, want 1", got)
	}

	tick(t, tr, 5) // past the budget
	if got := tr.Elapsed(); got != 10 {
		t.Fatalf("Elapsed() after overshoot = %d, want 10 (capped)", got)
	}
	if got := tr.Value(); got != 100 {
		t.Fatalf("Value() after overshoot = %v, want 100", got)
	}
}

// T-2 [AC-9 edge]: zero budget is instant-complete and stays put across
// Ticks — Progress 1, Value == end, no NaN.
func TestTravel_ZeroBudget(t *testing.T) {
	tr := NewTravel(0, 100, 0)

	if got := tr.Progress(); got != 1 {
		t.Fatalf("Progress() = %v, want 1", got)
	}
	if got := tr.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100", got)
	}
	if !tr.Done() {
		t.Fatal("Done() = false, want true")
	}

	tick(t, tr, 3)
	if math.IsNaN(tr.Progress()) {
		t.Fatal("Progress() = NaN after Ticks")
	}
	if got := tr.Progress(); got != 1 {
		t.Fatalf("Progress() = %v, want 1 (unchanged)", got)
	}
	if got := tr.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100 (unchanged)", got)
	}
	if got := tr.Elapsed(); got != 0 {
		t.Fatalf("Elapsed() = %d, want 0", got)
	}
}

// T-3 [AC-9 edge]: negative budget behaves exactly like budget 0 — a
// deterministic instant jump (Behavioral Edge Case 7).
func TestTravel_NegativeBudget(t *testing.T) {
	tr := NewTravel(0, 100, -5)

	if got := tr.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100 (end)", got)
	}
	if !tr.Done() {
		t.Fatal("Done() = false, want true")
	}
	if math.IsNaN(tr.Progress()) {
		t.Fatal("Progress() = NaN, want 1")
	}
	if got := tr.Progress(); got != 1 {
		t.Fatalf("Progress() = %v, want 1", got)
	}
	tick(t, tr, 2)
	if got := tr.Value(); got != 100 {
		t.Fatalf("Value() after Ticks = %v, want 100 (unchanged)", got)
	}
}

// T-4 [AC-9]: end<start sweep interpolates downward to end.
func TestTravel_ReverseSweep(t *testing.T) {
	tr := NewTravel(100, 0, 10)

	tick(t, tr, 5)
	if got := tr.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50", got)
	}
	tick(t, tr, 5)
	if got := tr.Value(); got != 0 {
		t.Fatalf("Value() = %v, want 0", got)
	}
	if got := tr.Progress(); got != 1 {
		t.Fatalf("Progress() = %v, want 1", got)
	}
	if math.IsNaN(tr.Value()) {
		t.Fatal("Value() = NaN, want 0")
	}
}

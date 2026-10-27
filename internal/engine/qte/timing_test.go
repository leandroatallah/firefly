package qte

// Red-phase tests for SPEC §3.1 timing.go (AC-8): Tier vocabulary, the
// symmetric |offset|-radius DefaultQualityModel, and the half-open band
// lookup in NewQualityModel. Exact-radius offsets land on the next-worse
// band (half-open [lo,hi)), so "on the band edge" is pinned numerically.
// Triples Q-1..Q-4.

import "testing"

// Q-4 [AC-8]: tier string vocabulary uses the default names; out-of-range
// tiers format as tier(N).
func TestTierString(t *testing.T) {
	cases := []struct {
		name string
		t    Tier
		want string
	}{
		{"miss", TierMiss, "miss"},
		{"poor", TierPoor, "poor"},
		{"good", TierGood, "good"},
		{"great", TierGreat, "great"},
		{"perfect", TierPerfect, "perfect"},
		{"out of range high", Tier(99), "tier(99)"},
		{"out of range low", Tier(-1), "tier(-1)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.t.String(); got != c.want {
				t.Fatalf("Tier(%d).String() = %q, want %q", int(c.t), got, c.want)
			}
		})
	}
}

// Q-4b [AC-8]: the exported default tier-name table stays in worst→best
// order (index == tier).
func TestDefaultTierNames(t *testing.T) {
	want := [...]string{"miss", "poor", "good", "great", "perfect"}
	if DefaultTierNames != want {
		t.Fatalf("DefaultTierNames = %v, want %v", DefaultTierNames, want)
	}
}

// Q-1 [AC-8]: DefaultQualityModel(2,4,6,10) symmetric bands. Exact-edge rule:
// |offset| == radius → next band outward (e.g. ±2 → great, never perfect);
// |offset| >= poor radius → miss (0).
func TestDefaultQualityModel(t *testing.T) {
	m := DefaultQualityModel(2, 4, 6, 10)
	cases := []struct {
		name   string
		offset int
		want   int
	}{
		{"dead center", 0, int(TierPerfect)},
		{"perfect edge inner", 1, int(TierPerfect)},
		{"perfect edge inner neg", -1, int(TierPerfect)},
		{"great exact radius", 2, int(TierGreat)},
		{"great exact radius neg", -2, int(TierGreat)},
		{"great inner", 3, int(TierGreat)},
		{"good inner", 4, int(TierGood)},
		{"good radius exact", 5, int(TierGood)},
		{"good radius exact neg", -5, int(TierGood)},
		{"poor inner", 6, int(TierPoor)},
		{"poor radius exact", 9, int(TierPoor)},
		{"poor radius exact neg", -9, int(TierPoor)},
		{"miss at poor radius", 10, int(TierMiss)},
		{"miss at poor radius neg", -10, int(TierMiss)},
		{"miss far positive", 999, int(TierMiss)},
		{"miss far negative", -999, int(TierMiss)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := m.Tier(c.offset); got != c.want {
				t.Fatalf("Tier(%d) = %d, want %d", c.offset, got, c.want)
			}
		})
	}
}

// Q-2 [AC-8 edge]: duplicate radii create empty windows that are skipped
// without panicking — perfect==great leaves Tier(±2) to land on good.
func TestDefaultQualityModelDuplicateRadius(t *testing.T) {
	m := DefaultQualityModel(2, 2, 6, 10)
	cases := []struct {
		offset int
		want   int
	}{
		{0, int(TierPerfect)},
		{1, int(TierPerfect)},
		{2, int(TierGood)}, // great window empty → good
		{-2, int(TierGood)},
		{9, int(TierPoor)},
		{10, int(TierMiss)},
	}
	for _, c := range cases {
		if got := m.Tier(c.offset); got != c.want {
			t.Fatalf("Tier(%d) = %d, want %d", c.offset, got, c.want)
		}
	}
}

// Q-3 [AC-8]: NewQualityModel bands are half-open [From,To) sorted by From;
// offsets in no band resolve to the worst tier 0 (Behavioral Edge Case 6).
func TestQualityModelHalfOpen(t *testing.T) {
	m := NewQualityModel(
		QualityBand{From: -10, To: 5, Tier: 2},
		QualityBand{From: 5, To: 8, Tier: 3},
	)
	cases := []struct {
		name   string
		offset int
		want   int
	}{
		{"first band From inclusive", -10, 2},
		{"inside first band", -3, 2},
		{"inside first band near To", 4, 2},
		{"To exclusive then second From", 5, 3},
		{"inside second band", 7, 3},
		{"second band To exclusive", 8, 0},
		{"below first From", -11, 0},
		{"far above", 99, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := m.Tier(c.offset); got != c.want {
				t.Fatalf("Tier(%d) = %d, want %d", c.offset, got, c.want)
			}
		})
	}

	if got := (QualityModel{}).Tier(5); got != 0 {
		t.Fatalf("empty QualityModel Tier(5) = %d, want 0", got)
	}
}

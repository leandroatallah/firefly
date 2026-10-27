package deckbuilder

import (
	"testing"
)

// testItem is the minimal Item: a stable offer identity.
type testItem struct{ id string }

func (t testItem) OfferID() string { return t.id }

// fixedRNG replays a canned sequence so offer draws stay deterministic.
// Values are reduced mod n, so any int sequence drives any pool size.
type fixedRNG struct {
	seq []int
	pos int
}

func (f *fixedRNG) Intn(n int) int {
	v := f.seq[f.pos%len(f.seq)]
	f.pos++
	return v % n
}

func idsOf(items []testItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.OfferID())
	}
	return out
}

func inPool(id string, pool []testItem) bool {
	for _, it := range pool {
		if it.OfferID() == id {
			return true
		}
	}
	return false
}

// T-A5 [AC-5]: a 5-pool drafts exactly 3 distinct offers drawn from the pool.
func TestOffer3_ThreeDistinctFromPool(t *testing.T) {
	pool := []testItem{{"a"}, {"b"}, {"c"}, {"d"}, {"e"}}
	rng := &fixedRNG{seq: []int{0, 1, 2, 3, 4}}

	got := Offer3(pool, rng)

	if len(got) != 3 {
		t.Fatalf("len(Offer3) = %d, want 3", len(got))
	}
	seen := map[string]struct{}{}
	for _, id := range idsOf(got) {
		if _, dup := seen[id]; dup {
			t.Errorf("Offer3 = %v, want 3 distinct IDs", idsOf(got))
			break
		}
		seen[id] = struct{}{}
		if !inPool(id, pool) {
			t.Errorf("Offer3 id %q not in pool %v", id, idsOf(pool))
		}
	}
}

// Duplicate RNG draws must not surface duplicate offers — sampling uses a
// shuffled unique candidate list rather than a retry budget.
func TestOffer3_DuplicateDrawsDeduped(t *testing.T) {
	pool := []testItem{{"a"}, {"b"}, {"c"}, {"d"}, {"e"}}
	rng := &fixedRNG{seq: []int{1, 1, 1, 2, 0}}

	got := Offer3(pool, rng)

	if len(got) != 3 {
		t.Fatalf("len(Offer3) = %d, want 3", len(got))
	}
	seen := map[string]struct{}{}
	for _, it := range got {
		if _, dup := seen[it.OfferID()]; dup {
			t.Fatalf("Offer3 = %v, want no duplicates", idsOf(got))
		}
		seen[it.OfferID()] = struct{}{}
	}
}

// Small pools fall back to a shuffled copy — every unique member is offered
// exactly once.
func TestOffer3_SmallPoolReturnsShuffledCopy(t *testing.T) {
	tests := []struct {
		name string
		pool []testItem
	}{
		{"two cards", []testItem{{"a"}, {"b"}}},
		{"exactly three", []testItem{{"a"}, {"b"}, {"c"}}},
		{"single card", []testItem{{"a"}}},
		{"duplicate IDs", []testItem{{"a"}, {"a"}, {"b"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rng := &fixedRNG{seq: []int{2, 0, 1}}

			got := Offer3(tt.pool, rng)

			wantLen := len(tt.pool)
			if tt.name == "duplicate IDs" {
				wantLen = 2
			}
			if len(got) != wantLen {
				t.Fatalf("len(Offer3) = %d, want %d (unique pool)", len(got), wantLen)
			}
			seen := map[string]struct{}{}
			for _, it := range got {
				seen[it.OfferID()] = struct{}{}
			}
			if len(seen) != wantLen {
				t.Errorf("Offer3 = %v, want each unique pool member exactly once", idsOf(got))
			}
		})
	}
}

func TestOffer3_LargePoolWithDuplicateIDsStillReturnsThree(t *testing.T) {
	pool := []testItem{{"a"}, {"a"}, {"b"}, {"c"}, {"c"}, {"d"}}

	got := Offer3(pool, &fixedRNG{seq: []int{0, 0, 0, 0, 0}})

	if len(got) != 3 {
		t.Fatalf("len(Offer3) = %d, want 3 despite repeated RNG values", len(got))
	}
	seen := map[string]struct{}{}
	for _, item := range got {
		seen[item.OfferID()] = struct{}{}
	}
	if len(seen) != 3 {
		t.Fatalf("Offer3 = %v, want three unique IDs", idsOf(got))
	}
}

// RNG is injectable: the same seed replays the same offer, so run determinism
// depends only on the passed source.
func TestOffer3_DeterministicForSameRNG(t *testing.T) {
	pool := []testItem{{"a"}, {"b"}, {"c"}, {"d"}, {"e"}}

	first := Offer3(pool, &fixedRNG{seq: []int{3, 0, 4, 1, 2}})
	second := Offer3(pool, &fixedRNG{seq: []int{3, 0, 4, 1, 2}})

	if len(first) != 3 || len(second) != 3 {
		t.Fatalf("Offer3 lengths = %d/%d, want 3/3", len(first), len(second))
	}
	for i := range first {
		if first[i].OfferID() != second[i].OfferID() {
			t.Fatalf("Offer3 not deterministic: %v vs %v", idsOf(first), idsOf(second))
		}
	}
}

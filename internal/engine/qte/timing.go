package qte

import (
	"fmt"
	"sort"
)

// Tier ranks QTE timing quality, worst to best. The zero value TierMiss is
// the unmatched/fallback tier.
type Tier int

const (
	TierMiss Tier = iota
	TierPoor
	TierGood
	TierGreat
	TierPerfect
)

// DefaultTierNames maps tier index → display name (worst→best order).
//
//nolint:gochecknoglobals
var DefaultTierNames = [...]string{"miss", "poor", "good", "great", "perfect"}

// String returns the tier's default name; out-of-range tiers format as
// "tier(N)".
func (t Tier) String() string {
	if t >= TierMiss && t <= TierPerfect {
		return DefaultTierNames[t]
	}
	return fmt.Sprintf("tier(%d)", int(t))
}

// QualityBand scores a signed half-open frame-offset window [From, To).
type QualityBand struct {
	From, To int // signed frame offsets, half-open [From, To)
	Tier     int
}

// QualityModel resolves an offset to a tier via its bands.
type QualityModel struct {
	bands []QualityBand
}

// NewQualityModel sorts bands by From; offsets in no band resolve to 0 (the
// worst tier).
func NewQualityModel(bands ...QualityBand) QualityModel {
	sorted := append([]QualityBand(nil), bands...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].From < sorted[j].From })
	return QualityModel{bands: sorted}
}

// Tier returns the first band containing offset, else 0.
func (m QualityModel) Tier(offset int) int {
	for _, b := range m.bands {
		if offset >= b.From && offset < b.To {
			return b.Tier
		}
	}
	return 0
}

// DefaultQualityModel builds symmetric 5-tier windows from |offset| radii.
// Radii are sorted; r[0] is the tightest (perfect). Exact-edge offsets land
// on the next band outward. Duplicate radii leave empty windows that are
// skipped harmlessly.
func DefaultQualityModel(perfect, great, good, poor int) QualityModel {
	r := []int{perfect, great, good, poor}
	sort.Ints(r)
	p, g, b, po := r[0], r[1], r[2], r[3]

	band := func(lo, hi, tier int) QualityBand {
		return QualityBand{From: lo, To: hi, Tier: tier}
	}
	return NewQualityModel(
		band(-(p)+1, p, int(TierPerfect)),
		band(-(g)+1, -(p)+1, int(TierGreat)),
		band(p, g, int(TierGreat)),
		band(-(b)+1, -(g)+1, int(TierGood)),
		band(g, b, int(TierGood)),
		band(-(po)+1, -(b)+1, int(TierPoor)),
		band(b, po, int(TierPoor)),
	)
}

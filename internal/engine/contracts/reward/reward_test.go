package reward

import (
	"testing"
)

// T-C1: engine holds only generic string-ID reward primitives — no card or
// passive knowledge leaks into the contract layer.
func TestRewardKind_Values(t *testing.T) {
	tests := []struct {
		name string
		kind RewardKind
		want string
	}{
		{"none kind", RewardNone, "none"},
		{"card kind", RewardCard, "card"},
		{"passive kind", RewardPassive, "passive"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.kind) != tt.want {
				t.Errorf("RewardKind = %q, want %q", string(tt.kind), tt.want)
			}
		})
	}
}

// T-C2: RewardOffer carries string IDs only — the trigger boundary maps typed
// game rewards into this generic shape.
func TestRewardOffer_StringIDsOnly(t *testing.T) {
	offer := RewardOffer{Kind: RewardCard, IDs: []string{"punch", "kick", "block"}}

	if offer.Kind != RewardCard {
		t.Errorf("Offer.Kind = %q, want %q", offer.Kind, RewardCard)
	}
	if len(offer.IDs) != 3 {
		t.Fatalf("len(Offer.IDs) = %d, want 3", len(offer.IDs))
	}
	for i, id := range offer.IDs {
		if id == "" {
			t.Errorf("Offer.IDs[%d] is empty, want string ID", i)
		}
	}
}

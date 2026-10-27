package reward

type RewardKind string

const (
	RewardNone    RewardKind = "none"
	RewardCard    RewardKind = "card"
	RewardPassive RewardKind = "passive"
)

type RewardOffer struct {
	Kind RewardKind
	IDs  []string
}

package deckbuilder

type Item interface {
	OfferID() string
}

type RNG interface {
	Intn(n int) int
}

func Offer3[T Item](pool []T, rng RNG) []T {
	// Deduplicate before sampling so repeated IDs cannot consume the draw
	// budget or produce fewer offers because an RNG keeps selecting one entry.
	unique := make([]T, 0, len(pool))
	seen := make(map[string]struct{}, len(pool))
	for _, item := range pool {
		if _, exists := seen[item.OfferID()]; exists {
			continue
		}
		seen[item.OfferID()] = struct{}{}
		unique = append(unique, item)
	}

	shuffled := shuffledCopy(unique, rng)
	if len(shuffled) > 3 {
		return shuffled[:3]
	}
	return shuffled
}

func shuffledCopy[T Item](pool []T, rng RNG) []T {
	out := make([]T, len(pool))
	copy(out, pool)
	for i := len(out) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

package qte

// Travel interpolates from start toward end over a fixed frame budget.
// Budget <= 0 is the deterministic instant-complete case.
type Travel struct {
	start, end      float64
	budget, elapsed int
}

// NewTravel returns a travel over budget frames. A negative budget is
// normalized to 0 (instant jump).
func NewTravel(start, end float64, budget int) *Travel {
	if budget < 0 {
		budget = 0
	}
	return &Travel{start: start, end: end, budget: budget}
}

// Tick advances one frame, capped at the budget.
func (t *Travel) Tick() {
	if t.budget > 0 && t.elapsed < t.budget {
		t.elapsed++
	}
}

// Elapsed returns the number of Ticks consumed, capped at the budget.
func (t *Travel) Elapsed() int { return t.elapsed }

// Progress returns clamp(elapsed/budget, 0, 1); budget<=0 → 1.
func (t *Travel) Progress() float64 {
	if t.budget <= 0 || t.elapsed >= t.budget {
		return 1
	}
	return float64(t.elapsed) / float64(t.budget)
}

// Value returns start+(end-start)*Progress(); budget<=0 → end.
func (t *Travel) Value() float64 {
	if t.budget <= 0 {
		return t.end
	}
	return t.start + (t.end-t.start)*t.Progress()
}

// Done reports whether the travel reached the end of its budget.
func (t *Travel) Done() bool { return t.budget <= 0 || t.elapsed >= t.budget }

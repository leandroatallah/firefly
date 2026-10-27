package combat

import "github.com/boilerplate/ebiten-template/internal/engine/contracts/navigation"

// CombatRequest is the engine-layer transport for a game combat handoff.
// Purpose is an opaque game-defined integer; engine code only carries it.
type CombatRequest struct {
	EncounterID int
	Purpose     int
	ReturnTo    navigation.SceneType
	AdvanceRun  bool
	// Debug marks a direct developer-launched encounter. Debug combats use
	// their explicit return target and never trigger authored cycle routing.
	Debug bool
}

// CombatResult is the engine-layer transport for a completed combat.
type CombatResult struct {
	EncounterID int
	Purpose     int
	Won         bool
}

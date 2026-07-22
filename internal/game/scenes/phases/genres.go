package gamescenephases

import "github.com/boilerplate/ebiten-template/internal/engine/scene/phases"

// Game-specific phase genres live here, not in kit. Kit owns only generic,
// widely-reusable genres (platformer, beat-em-up) with values <100; game-owned
// genres must use values >=100 so the two sets never collide. Add new genres
// here without editing kit or engine.
const (
	// GenreShepherd identifies a shepherd phase (platformer + rescue-sheep goal).
	GenreShepherd phases.Genre = 100
)

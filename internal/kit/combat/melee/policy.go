package melee

import (
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
)

// ComboInterrupter polls whether the combo should be reset this frame.
// Typical use: platformer dash/jump pressed during combo window.
// Nil means no interrupt mechanic.
type ComboInterrupter func() bool

// MeleePolicy owns all genre-specific melee decisions. A nil MeleePolicy
// means the actor has no genre mechanics — pure melee core (e.g. beat-em-up).
//
// Nil interface methods default to "allow / no-abort / grounded-return".
type MeleePolicy interface {
	// HandleInput hooks:

	// AllowBuffer gates buffering a re-press mid-swing.
	AllowBuffer() bool
	// AllowFire gates firing this frame (e.g. not ducking).
	AllowFire() bool
	// AllowBufferReplay gates firing from the buffer (e.g. grounded).
	AllowBufferReplay() bool
	// AdvanceCombo gates combo advance vs restart from step 0 (e.g. grounded).
	AdvanceCombo() bool

	// State.OnStart hooks:

	// AbortSwing reports whether the swing should be aborted before firing
	// (no weapon Fire, no VFX). Typical use: ducking.
	AbortSwing() bool
	// ReturnState picks the state to transition to when the swing finishes.
	ReturnState(grounded, falling actors.ActorStateEnum) actors.ActorStateEnum
}

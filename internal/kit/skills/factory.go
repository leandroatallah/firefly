package kitskills

import (
	"log"
	"time"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/body"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/combat"
	"github.com/boilerplate/ebiten-template/internal/engine/data/schemas"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/engine/event"
	"github.com/boilerplate/ebiten-template/internal/engine/skill"
	"github.com/boilerplate/ebiten-template/internal/engine/utils/fp16"
	"github.com/boilerplate/ebiten-template/internal/engine/utils/timing"
)

// SkillHook lets the game layer append game-specific skills after the kit
// factory builds the generic ones. The hook receives the character being wired
// and returns additional skills (nil/empty slice is a no-op). Kit stays
// agnostic of game skill types; the game owns disconnect/reconnect wiring.
type SkillHook = func(char *actors.Character) []skill.Skill

// SkillDeps contains all dependencies required to instantiate skills from config.
type SkillDeps struct {
	Inventory         combat.Inventory
	ProjectileManager combat.ProjectileManager
	OnJump            func(interface{})
	EventManager      interface{ Publish(event.Event) }
	GameSkills        SkillHook
}

// FromConfig instantiates skills from a SkillsConfig.
// Returns an empty slice if cfg is nil.
// Skips skills with nil sub-config or Enabled == false.
// Skips shooting skill if Inventory is nil.
// Game-specific skills are appended via deps.GameSkills when non-nil.
func FromConfig(char *actors.Character, cfg *schemas.SkillsConfig, deps SkillDeps) []skill.Skill {
	if cfg == nil {
		return []skill.Skill{}
	}

	var skills []skill.Skill

	// Movement skill
	if cfg.Movement != nil && isEnabled(cfg.Movement.Enabled) {
		switch cfg.Movement.Mode {
		case "", schemas.MovementModeHorizontal:
			skills = append(skills, NewHorizontalMovementSkill())
		case schemas.MovementModeEightDir:
			skills = append(skills, NewEightDirectionalMovementSkill())
		default:
			log.Printf("unknown movement mode: %q; falling back to horizontal", cfg.Movement.Mode)
			skills = append(skills, NewHorizontalMovementSkill())
		}
	}

	// Jump skill
	if cfg.Jump != nil && isEnabled(cfg.Jump.Enabled) {
		isBeatEmUp := cfg.Movement != nil && cfg.Movement.Mode == schemas.MovementModeEightDir
		if isBeatEmUp {
			js := NewBeatEmUpJumpSkill()
			if cfg.Jump.JumpCutMultiplier > 0 {
				js.SetJumpCutMultiplier(cfg.Jump.JumpCutMultiplier)
			}
			if deps.OnJump != nil {
				js.OnJump = func(b body.MovableCollidable) { deps.OnJump(b) }
			}
			skills = append(skills, js)
		} else {
			jumpSkill := NewJumpSkill()
			if cfg.Jump.JumpCutMultiplier > 0 {
				jumpSkill.SetJumpCutMultiplier(cfg.Jump.JumpCutMultiplier)
			}
			if deps.OnJump != nil {
				jumpSkill.OnJump = func(b body.MovableCollidable) {
					deps.OnJump(b)
				}
			}
			skills = append(skills, jumpSkill)
		}
	}

	// Dash skill
	if cfg.Dash != nil && isEnabled(cfg.Dash.Enabled) {
		dashSkill := NewDashSkill()
		if cfg.Dash.DurationMs > 0 {
			dashSkill.SetDuration(timing.FromDuration(time.Duration(cfg.Dash.DurationMs) * time.Millisecond))
		}
		if cfg.Dash.CooldownMs > 0 {
			dashSkill.SetCooldown(timing.FromDuration(time.Duration(cfg.Dash.CooldownMs) * time.Millisecond))
		}
		if cfg.Dash.Speed > 0 {
			dashSkill.SetSpeed(fp16.To16(cfg.Dash.Speed))
		}
		if cfg.Dash.CanAirDash != nil {
			dashSkill.canAirDash = *cfg.Dash.CanAirDash
		}
		skills = append(skills, dashSkill)
	}

	// Shooting skill
	if cfg.Shooting != nil && isEnabled(cfg.Shooting.Enabled) && deps.Inventory != nil {
		shootingSkill := NewShootingSkill(deps.Inventory)
		skills = append(skills, shootingSkill)
	}

	// Click-to-move skill. Reads a world target set by the scene; the factory
	// only wires mode and arrival tolerance.
	if cfg.ClickMove != nil && isEnabled(cfg.ClickMove.Enabled) {
		clickMove := NewClickToMoveSkill()
		clickMove.SetMode(cfg.ClickMove.Mode)
		clickMove.SetTolerance(cfg.ClickMove.Tolerance)
		skills = append(skills, clickMove)
	}

	// Game-specific skills (e.g. disconnect/reconnect) are wired by the game
	// layer via the GameSkills hook. Kit stays agnostic of game skill types.
	if deps.GameSkills != nil {
		skills = append(skills, deps.GameSkills(char)...)
	}

	return skills
}

// isEnabled returns true if the pointer is nil or points to true.
func isEnabled(enabled *bool) bool {
	return enabled == nil || *enabled
}

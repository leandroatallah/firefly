package gameplayer

import (
	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/animation"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/body"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/vfx"
	"github.com/boilerplate/ebiten-template/internal/engine/data/schemas"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors/builder"
	"github.com/boilerplate/ebiten-template/internal/engine/input"
	kitactors "github.com/boilerplate/ebiten-template/internal/kit/actors"
	"github.com/boilerplate/ebiten-template/internal/kit/actors/platformer"
	meleeengine "github.com/boilerplate/ebiten-template/internal/kit/combat/melee"
	"github.com/boilerplate/ebiten-template/internal/kit/combat/weapon"
	kitstates "github.com/boilerplate/ebiten-template/internal/kit/states"
)

type ClimberPlayer struct {
	*platformer.PlatformerCharacter
	baseSpeed  int
	spriteData *schemas.SpriteData
	inventory  interface{}

	*kitactors.MeleeCharacter
	*kitactors.PlayerDeathBehavior
}

// NewClimberPlayer creates a new climber player.
func NewClimberPlayer(ctx *app.AppContext) (platformer.PlatformerActorEntity, error) {
	character, spriteData, statData, stateMap, err := platformer.PreparePlatformer(ctx, "assets/entities/player/climber.json")
	if err != nil {
		return nil, err
	}

	player := &ClimberPlayer{
		PlatformerCharacter: character,
		MeleeCharacter:      kitactors.NewMeleeCharacter(),
	}
	// Set the owner on the embedded character so LastOwner() works correctly
	player.SetOwner(player)
	// Ensure the original character pointer (referenced by physics bodies) also points to the player
	character.SetOwner(player)

	if err = builder.ConfigureCharacter(player, spriteData, statData, stateMap, "player"); err != nil {
		return nil, err
	}
	player.baseSpeed = player.Speed()

	if err = builder.ApplyPlatformerPhysics(player, player); err != nil {
		return nil, err
	}

	character.RefreshCollisions()
	player.PlayerDeathBehavior = kitactors.NewPlayerDeathBehavior(player)

	// Store spriteData for later skill configuration
	player.spriteData = &spriteData

	return player, nil
}

func (p *ClimberPlayer) Update(space body.BodiesSpace) error {
	cmds := input.CommandsReader()
	isGrounded := !p.IsFalling() && !p.IsGoingUp()

	melee := p.MeleeController()
	if melee != nil {
		melee.SetSpace(space)
		melee.Tick(p.GetCharacter())

		if melee.HandleInput(cmds.Melee) {
			melee.EnterAttackState(p.GetCharacter())
		}
	}

	// Check for ducking input
	duckHeld := cmds.Down
	p.SetDucking(duckHeld && !p.IsFalling() && !p.IsGoingUp())

	isMeleeActive := melee != nil && melee.IsBlockingMovement() && !p.IsFalling() && !p.IsGoingUp()
	isGroundedShooting := isGrounded && (p.State() == actors.IdleShooting || p.State() == actors.WalkingShooting)

	// When ducking, mid-melee, or shooting on ground: lock horizontal movement but allow facing change
	if p.IsDucking() || isMeleeActive || isGroundedShooting {
		p.SetSpeed(0)
		p.SetHorizontalInertia(0)

		if cmds.Left {
			p.SetFaceDirection(animation.FaceDirectionLeft)
		} else if cmds.Right {
			p.SetFaceDirection(animation.FaceDirectionRight)
		}
	} else {
		p.SetHorizontalInertia(-1.0)
		p.SetSpeed(p.baseSpeed)
	}

	p.SetJumpForceMultiplier(1.0)

	return p.Character.Update(space)
}

func (p *ClimberPlayer) GetCharacter() *actors.Character {
	return p.Character
}

func (p *ClimberPlayer) GetSpriteData() *schemas.SpriteData {
	return p.spriteData
}

func (p *ClimberPlayer) Hurt(_ int) {
	melee := p.MeleeController()
	if melee != nil {
		melee.OnInterrupt()
	}

	if p.State() == actors.Dying || p.State() == actors.Dead {
		return
	}

	p.SetNewStateFatal(actors.Dying)
}

func (p *ClimberPlayer) OnTouch(_ body.Collidable) {
	// Standard player touch behavior
}

func (p *ClimberPlayer) OnBlock(_ body.Collidable) {
	// Required to implement body.Touchable to avoid recursion if we rely on embedded CollidableBody.OnBlock
}

func (p *ClimberPlayer) SetInventory(inv interface{}) {
	p.inventory = inv
}

func (p *ClimberPlayer) Inventory() interface{} {
	return p.inventory
}

// SetMelee wires the player's melee weapon and VFX manager. The owner is set
// on the weapon so the faction gate in ApplyHitbox resolves against
// Character.Faction(). A MeleeController is installed on the character,
// making it the sole owner of the swing lifecycle and state machine hooks.
func (p *ClimberPlayer) SetMelee(w *weapon.MeleeWeapon, vfxMgr vfx.Manager) {
	if w == nil {
		return
	}
	w.SetOwner(p)

	char := p.GetCharacter()
	stepStates := kitstates.MeleeAttackStepStates(len(w.Steps()))

	policy := climberMeleePolicy{p: p}
	interrupter := meleeengine.ComboInterrupter(func() bool {
		c := input.CommandsReader()
		return c.Dash || c.Jump
	})

	st := meleeengine.InstallState(char, p, w, vfxMgr, kitstates.StateMeleeAttack, kitstates.StateGrounded, actors.Falling, stepStates, policy)

	controller := meleeengine.New(w, st, kitstates.StateMeleeAttack, stepStates, p.meleeStepAnimDuration, interrupter, policy)
	p.SetMeleeController(controller)
	controller.Install(char)
}

// climberMeleePolicy implements melee.MeleePolicy for the platformer genre.
type climberMeleePolicy struct {
	p *ClimberPlayer
}

func (c climberMeleePolicy) grounded() bool { return !c.p.IsFalling() && !c.p.IsGoingUp() }

func (c climberMeleePolicy) AllowBuffer() bool       { return c.grounded() }
func (c climberMeleePolicy) AllowBufferReplay() bool { return c.grounded() }
func (c climberMeleePolicy) AdvanceCombo() bool      { return c.grounded() }
func (c climberMeleePolicy) AllowFire() bool         { return !c.p.IsDucking() }
func (c climberMeleePolicy) AbortSwing() bool        { return c.p.IsDucking() }
func (c climberMeleePolicy) ReturnState(g, f actors.ActorStateEnum) actors.ActorStateEnum {
	if c.grounded() {
		return g
	}
	return f
}

// meleeStepAnimDuration returns the total game-frames for the sprite animation
// of the given combo step, derived from the sprite sheet width and frame rate.
func (p *ClimberPlayer) meleeStepAnimDuration(stepIdx int) int {
	melee := p.MeleeController()
	if melee == nil {
		return 0
	}
	char := p.GetCharacter()
	stepStates := kitstates.MeleeAttackStepStates(melee.StepCount())
	if stepIdx < 0 || stepIdx >= len(stepStates) {
		return 0
	}
	sprite := char.GetSpriteByState(stepStates[stepIdx])
	if sprite == nil || sprite.Image == nil {
		return 0
	}
	rect := char.Position()
	if rect.Dx() == 0 {
		return 0
	}
	frameCount := sprite.Image.Bounds().Dx() / rect.Dx()
	frameRate := char.FrameRate()
	if frameRate == 0 {
		frameRate = 1
	}
	return frameCount * frameRate
}

package platformer

import (
	"image"
	"io/fs"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/animation"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/context"
	"github.com/boilerplate/ebiten-template/internal/engine/data/schemas"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors/builder"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors/events"
	bodyphysics "github.com/boilerplate/ebiten-template/internal/engine/physics/body"
	physicsmovement "github.com/boilerplate/ebiten-template/internal/engine/physics/movement"
	"github.com/boilerplate/ebiten-template/internal/engine/render/sprites"
	"github.com/boilerplate/ebiten-template/internal/engine/skill"
)

type AlivePlayer interface {
	Hurt(damage int)
}

type PlatformerActorEntity interface {
	actors.ActorEntity
	context.ContextProvider

	OnDie()
	OnJump()
	OnLand()
	OnFall()
	SetOnJump(func(image.Point))
	SetOnFall(func(image.Point))
	SetOnLand(func(image.Point))
}

type PlatformerCharacter struct {
	*actors.Character
	app.AppContextHolder

	coinCount        int
	movementBlockers int

	jumpHandler func(image.Point)
	landHandler func(image.Point)
	fallHandler func(image.Point)
}

func (p *PlatformerCharacter) SetOnJump(f func(image.Point)) {
	p.jumpHandler = f
}

func (p *PlatformerCharacter) SetOnFall(f func(image.Point)) {
	p.fallHandler = f
}

func (p *PlatformerCharacter) SetOnLand(f func(image.Point)) {
	p.landHandler = f
}

func (p *PlatformerCharacter) OnJump() {
	if p.jumpHandler != nil {
		rect := p.Position()
		// Bottom center
		pos := image.Point{X: rect.Min.X + rect.Dx()/2, Y: rect.Max.Y}
		p.jumpHandler(pos)
	}
}

func (p *PlatformerCharacter) OnFall() {
	if p.fallHandler != nil {
		rect := p.Position()
		// Bottom center
		pos := image.Point{X: rect.Min.X + rect.Dx()/2, Y: rect.Max.Y}
		p.fallHandler(pos)
	}
}

func (p *PlatformerCharacter) OnLand() {
	if p.landHandler != nil {
		rect := p.Position()
		// Bottom center
		pos := image.Point{X: rect.Min.X + rect.Dx()/2, Y: rect.Max.Y}
		p.landHandler(pos)
	}
}

func (p *PlatformerCharacter) SetGravityEnabled(enabled bool) {
	if model, ok := p.MovementModel().(*physicsmovement.PlatformMovementModel); ok {
		model.SetGravityEnabled(enabled)
	}
}

func (p *PlatformerCharacter) AddSkill(s skill.Skill) {
	p.Character.AddSkill(s)
}

func NewPlatformerCharacter(ctx *app.AppContext, fsys fs.FS, stateMap map[string]animation.SpriteState, spriteData schemas.SpriteData, bodyRect *bodyphysics.Rect) (*PlatformerCharacter, error) {
	s, err := sprites.GetSpritesFromAssets(fsys, spriteData.Assets, stateMap)
	if err != nil {
		return nil, err
	}
	c := actors.NewCharacter(ctx, s, bodyRect)
	builder.ApplyRenderOffsets(c, spriteData, stateMap)
	pf := &PlatformerCharacter{
		Character: c,
	}

	// Note: Jump event is now published directly from JumpSkill.OnJump callback
	// to ensure it fires for all jump types including coyote jumps
	// Land event is still handled here via state machine
	pf.SetOnLand(func(pos image.Point) {
		if pf.TypedAppContext() != nil {
			pf.TypedAppContext().EventManager.Publish(&events.ActorLandedEvent{
				X: float64(pos.X),
				Y: float64(pos.Y),
			})
		}
	})

	c.SetFaceDirection(spriteData.FacingDirection)
	c.SetFrameRate(spriteData.FrameRate)
	c.SetOwner(pf)
	c.SetMovementTransitionHandler(platformerMovementTransitions)

	return pf, nil
}

func platformerMovementTransitions(c *actors.Character) {
	onGround := true
	if g, ok := c.MovementModel().(physicsmovement.Grounded); ok {
		onGround = g.OnGround()
	}
	state := c.State()
	set := func(s actors.ActorStateEnum) { c.SetNewStateFatal(s) }

	switch {
	case state == actors.Landing:
		if c.IsWalking() && onGround {
			set(actors.Walking)
		} else if c.IsAnimationFinished() {
			set(actors.Idle)
		}
	case state == actors.Jumping:
		if c.IsFalling() {
			set(actors.Falling)
			return
		}
		if c.IsAnimationFinished() && onGround {
			set(actors.Idle)
		}
	case state == actors.Falling && !c.IsFalling() && onGround:
		set(actors.Landing)
	case c.IsGoingUp():
		set(actors.Jumping)
	case state != actors.Falling && c.IsFalling():
		set(actors.Falling)
	case state == actors.Ducking && !c.IsDucking():
		set(actors.Idle)
	case state != actors.Ducking && c.IsDucking():
		set(actors.Ducking)
	case state != actors.Walking && c.IsWalking() && onGround:
		set(actors.Walking)
	case state != actors.Idle && c.IsIdle() && onGround:
		set(actors.Idle)
	}
}

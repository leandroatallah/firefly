package kitskills

import (
	"image"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/body"
	"github.com/boilerplate/ebiten-template/internal/engine/data/schemas"
	"github.com/boilerplate/ebiten-template/internal/engine/input"
	physicsmovement "github.com/boilerplate/ebiten-template/internal/engine/physics/movement"
	"github.com/boilerplate/ebiten-template/internal/engine/skill"
	"github.com/hajimehoshi/ebiten/v2"
)

// defaultClickTolerance is the arrival distance in pixels when the config does
// not set a tolerance.
const defaultClickTolerance = 2

// ClickToMoveSkill drives a character toward a target point until it arrives
// or the player takes manual control. Genre-agnostic: Mode reuses the movement
// mode enum. Horizontal mode compares X only (Y ignored) and drives
// OnMoveLeft/Right; eight_dir mode compares X+Y and drives OnMoveUp/Down too.
// Click reading stays OUT of the skill — the scene computes the world target
// and calls SetTarget.
type ClickToMoveSkill struct {
	skill.SkillBase
	activationKey ebiten.Key
	mode          string
	targetX       int
	targetY       int
	hasTarget     bool
	tolerance     int
}

// NewClickToMoveSkill creates a click-to-move skill defaulting to horizontal
// mode.
func NewClickToMoveSkill() *ClickToMoveSkill {
	s := &ClickToMoveSkill{
		mode:      schemas.MovementModeHorizontal,
		tolerance: defaultClickTolerance,
	}
	s.SetState(skill.StateReady)
	return s
}

// Update is a no-op for click-to-move (movement handled in HandleInput).
func (s *ClickToMoveSkill) Update(b body.MovableCollidable, model physicsmovement.MovementModel) {
	s.SkillBase.Update(b, model)
}

// ActivationKey returns the activation key (unused for click-to-move).
func (s *ClickToMoveSkill) ActivationKey() ebiten.Key {
	return s.activationKey
}

// SetMode sets the movement mode. Empty or unknown modes normalize to
// horizontal so old/new configs behave predictably.
func (s *ClickToMoveSkill) SetMode(mode string) {
	switch mode {
	case schemas.MovementModeEightDir:
		s.mode = schemas.MovementModeEightDir
	default:
		s.mode = schemas.MovementModeHorizontal
	}
}

// Mode returns the active movement mode.
func (s *ClickToMoveSkill) Mode() string {
	return s.mode
}

// SetTolerance sets the arrival distance in pixels. Values <= 0 reset to the
// default tolerance.
func (s *ClickToMoveSkill) SetTolerance(t int) {
	if t <= 0 {
		t = defaultClickTolerance
	}
	s.tolerance = t
}

// SetTarget sets the world-space destination. In horizontal mode only X is
// compared; Y is stored but ignored.
func (s *ClickToMoveSkill) SetTarget(x, y int) {
	s.targetX = x
	s.targetY = y
	s.hasTarget = true
}

// ClearTarget cancels the current path. The player stops being steered.
func (s *ClickToMoveSkill) ClearTarget() {
	s.hasTarget = false
}

// HasTarget reports whether a click-to-move path is currently active.
func (s *ClickToMoveSkill) HasTarget() bool {
	return s.hasTarget
}

// HandleInput steers the body toward the target, unless manual movement input
// (which always wins) cancels the path, the body is immobile/input-blocked, or
// an obstructive body blocks the way ahead (the body then stops steering but
// keeps the target so it resumes once the path clears).
func (s *ClickToMoveSkill) HandleInput(b body.MovableCollidable, model physicsmovement.MovementModel, space body.BodiesSpace) {
	if blocker, ok := model.(physicsmovement.InputBlocker); ok && blocker.IsInputBlocked() {
		return
	}
	if b.Immobile() {
		return
	}

	cmds := input.CommandsReader()
	manual := cmds.Left || cmds.Right
	if s.mode == schemas.MovementModeEightDir {
		manual = manual || cmds.Up || cmds.Down
	}
	if manual {
		s.ClearTarget()
		return
	}
	if !s.hasTarget {
		return
	}

	x, y := b.GetPositionMin()
	speed := b.Speed()

	if s.mode == schemas.MovementModeEightDir {
		dx := s.targetX - x
		dy := s.targetY - y
		if absInt(dx) <= s.tolerance && absInt(dy) <= s.tolerance {
			s.ClearTarget()
			return
		}
		if absInt(dx) > s.tolerance {
			if dx > 0 {
				if !pathBlocked(b, space, 1, 0) {
					b.OnMoveRight(speed)
				}
			} else if !pathBlocked(b, space, -1, 0) {
				b.OnMoveLeft(speed)
			}
		}
		if absInt(dy) > s.tolerance {
			if dy > 0 {
				if !pathBlocked(b, space, 0, 1) {
					b.OnMoveDown(speed)
				}
			} else if !pathBlocked(b, space, 0, -1) {
				b.OnMoveUp(speed)
			}
		}
		return
	}

	dx := s.targetX - x
	if absInt(dx) <= s.tolerance {
		s.ClearTarget()
		return
	}
	if dx > 0 {
		if !pathBlocked(b, space, 1, 0) {
			b.OnMoveRight(speed)
		}
	} else if !pathBlocked(b, space, -1, 0) {
		b.OnMoveLeft(speed)
	}
}

// pathBlocked reports whether an obstructive body overlaps the probe rectangle
// one step ahead of b in the given direction. The skill uses it to stop
// steering toward a target the body cannot reach.
func pathBlocked(b body.MovableCollidable, space body.BodiesSpace, dirX, dirY int) bool {
	if space == nil {
		return false
	}
	step := b.Speed()
	if step <= 0 {
		step = 1
	}
	rects := b.CollisionPosition()
	if len(rects) == 0 {
		rects = []image.Rectangle{b.Position()}
	}
	offset := image.Point{X: dirX * (step + 1), Y: dirY * (step + 1)}
	for _, r := range rects {
		for _, c := range space.Query(r.Add(offset)) {
			if c.ID() == b.ID() {
				continue
			}
			if c.IsObstructive() {
				return true
			}
		}
	}
	return false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

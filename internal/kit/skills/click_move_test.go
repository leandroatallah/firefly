package kitskills

import (
	"image"
	"testing"

	contractsbody "github.com/boilerplate/ebiten-template/internal/engine/contracts/body"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/tilemaplayer"
	"github.com/boilerplate/ebiten-template/internal/engine/data/schemas"
	"github.com/boilerplate/ebiten-template/internal/engine/input"
	bodyphysics "github.com/boilerplate/ebiten-template/internal/engine/physics/body"
	"github.com/boilerplate/ebiten-template/internal/engine/physics/movement"
	"github.com/boilerplate/ebiten-template/internal/engine/skill"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestClickToMoveSkill_NewDefaults(t *testing.T) {
	s := NewClickToMoveSkill()
	if s == nil {
		t.Fatal("NewClickToMoveSkill returned nil")
	}
	if s.Mode() != schemas.MovementModeHorizontal {
		t.Errorf("default mode = %q, want %q", s.Mode(), schemas.MovementModeHorizontal)
	}
	if s.tolerance != defaultClickTolerance {
		t.Errorf("default tolerance = %d, want %d", s.tolerance, defaultClickTolerance)
	}
	if s.HasTarget() {
		t.Error("expected HasTarget false on a fresh skill")
	}
	if s.State() != skill.StateReady {
		t.Errorf("state = %s, want ready", s.State())
	}
	if s.ActivationKey() != ebiten.Key(0) {
		t.Errorf("ActivationKey = %v, want zero key", s.ActivationKey())
	}
}

func TestClickToMoveSkill_SetMode(t *testing.T) {
	s := NewClickToMoveSkill()
	tests := []struct {
		name string
		mode string
		want string
	}{
		{"horizontal", schemas.MovementModeHorizontal, schemas.MovementModeHorizontal},
		{"eight_dir", schemas.MovementModeEightDir, schemas.MovementModeEightDir},
		{"empty defaults to horizontal", "", schemas.MovementModeHorizontal},
		{"unknown falls back to horizontal", "jetpack", schemas.MovementModeHorizontal},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s.SetMode(tc.mode)
			if s.Mode() != tc.want {
				t.Errorf("SetMode(%q) mode = %q, want %q", tc.mode, s.Mode(), tc.want)
			}
		})
	}
}

func TestClickToMoveSkill_SetTolerance(t *testing.T) {
	s := NewClickToMoveSkill()
	tests := []struct {
		name    string
		tol     int
		wantTol int
	}{
		{"zero resets to default", 0, defaultClickTolerance},
		{"negative resets to default", -3, defaultClickTolerance},
		{"positive kept", 7, 7},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s.SetTolerance(tc.tol)
			if s.tolerance != tc.wantTol {
				t.Errorf("SetTolerance(%d) tolerance = %d, want %d", tc.tol, s.tolerance, tc.wantTol)
			}
		})
	}
}

func TestClickToMoveSkill_SetTargetClearHasTarget(t *testing.T) {
	s := NewClickToMoveSkill()
	s.SetTarget(100, 50)
	if !s.HasTarget() {
		t.Fatal("expected HasTarget true after SetTarget")
	}
	if s.targetX != 100 || s.targetY != 50 {
		t.Errorf("target = (%d, %d), want (100, 50)", s.targetX, s.targetY)
	}
	s.ClearTarget()
	if s.HasTarget() {
		t.Error("expected HasTarget false after ClearTarget")
	}
}

func TestClickToMoveSkill_Update_NoOp(t *testing.T) {
	s := NewClickToMoveSkill()
	s.Update(newMockMovableCollidable(), movement.NewPlatformMovementModel(nil))
}

func TestClickToMoveSkill_HandleInput_Horizontal(t *testing.T) {
	const speed = 2

	tests := []struct {
		name          string
		bodyX         int
		targetX       int
		wantLeft      bool
		wantRight     bool
		wantHasTarget bool
	}{
		{"target to the right drives OnMoveRight", 10, 40, false, true, true},
		{"target to the left drives OnMoveLeft", 40, 10, true, false, true},
		{"arrival within tolerance clears target", 40, 41, false, false, false},
		{"no target does not move", 10, 0, false, false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := newMockEightDirBody()
			body.SetPosition(tc.bodyX, 0)
			body.SetSpeed(speed)

			s := NewClickToMoveSkill()
			if tc.wantHasTarget || tc.targetX != 0 {
				s.SetTarget(tc.targetX, 0)
			}

			orig := input.CommandsReader
			defer func() { input.CommandsReader = orig }()
			input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }

			s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)

			if got := body.onMoveLeftCalls > 0; got != tc.wantLeft {
				t.Errorf("OnMoveLeft called = %v, want %v", got, tc.wantLeft)
			}
			if got := body.onMoveRightCalls > 0; got != tc.wantRight {
				t.Errorf("OnMoveRight called = %v, want %v", got, tc.wantRight)
			}
			if s.HasTarget() != tc.wantHasTarget {
				t.Errorf("HasTarget = %v, want %v", s.HasTarget(), tc.wantHasTarget)
			}
		})
	}
}

func TestClickToMoveSkill_HandleInput_Horizontal_ManualCancel(t *testing.T) {
	body := newMockEightDirBody()
	body.SetPosition(10, 0)

	s := NewClickToMoveSkill()
	s.SetTarget(100, 0)

	orig := input.CommandsReader
	defer func() { input.CommandsReader = orig }()

	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{Left: true} }
	s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)
	if s.HasTarget() {
		t.Error("expected Left to cancel the path")
	}
	if body.onMoveLeftCalls > 0 || body.onMoveRightCalls > 0 {
		t.Error("manual input must not steer the body")
	}

	s.SetTarget(100, 0)
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{Right: true} }
	s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)
	if s.HasTarget() {
		t.Error("expected Right to cancel the path")
	}
}

func TestClickToMoveSkill_HandleInput_EightDir(t *testing.T) {
	const speed = 2

	tests := []struct {
		name                                  string
		bodyX, bodyY                          int
		targetX, targetY                      int
		wantLeft, wantRight, wantUp, wantDown bool
		wantHasTarget                         bool
	}{
		{"target down-right", 10, 10, 40, 40, false, true, false, true, true},
		{"target up-left", 40, 40, 10, 10, true, false, true, false, true},
		{"vertical only when X within tolerance", 40, 10, 41, 40, false, false, false, true, true},
		{"horizontal only when Y within tolerance", 10, 40, 40, 41, false, true, false, false, true},
		{"arrival on both axes clears target", 40, 40, 41, 39, false, false, false, false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := newMockEightDirBody()
			body.SetPosition(tc.bodyX, tc.bodyY)
			body.SetSpeed(speed)

			s := NewClickToMoveSkill()
			s.SetMode(schemas.MovementModeEightDir)
			s.SetTarget(tc.targetX, tc.targetY)

			orig := input.CommandsReader
			defer func() { input.CommandsReader = orig }()
			input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }

			s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)

			if got := body.onMoveLeftCalls > 0; got != tc.wantLeft {
				t.Errorf("OnMoveLeft called = %v, want %v", got, tc.wantLeft)
			}
			if got := body.onMoveRightCalls > 0; got != tc.wantRight {
				t.Errorf("OnMoveRight called = %v, want %v", got, tc.wantRight)
			}
			if got := body.onMoveUpCalls > 0; got != tc.wantUp {
				t.Errorf("OnMoveUp called = %v, want %v", got, tc.wantUp)
			}
			if got := body.onMoveDownCalls > 0; got != tc.wantDown {
				t.Errorf("OnMoveDown called = %v, want %v", got, tc.wantDown)
			}
			if s.HasTarget() != tc.wantHasTarget {
				t.Errorf("HasTarget = %v, want %v", s.HasTarget(), tc.wantHasTarget)
			}
		})
	}
}

func TestClickToMoveSkill_HandleInput_EightDir_ManualCancel(t *testing.T) {
	body := newMockEightDirBody()
	body.SetPosition(10, 10)

	s := NewClickToMoveSkill()
	s.SetMode(schemas.MovementModeEightDir)
	s.SetTarget(100, 100)

	orig := input.CommandsReader
	defer func() { input.CommandsReader = orig }()
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{Up: true} }
	s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)
	if s.HasTarget() {
		t.Error("expected Up to cancel the path in eight_dir mode")
	}
}

func TestClickToMoveSkill_HandleInput_GatesRetainTarget(t *testing.T) {
	body := newMockEightDirBody()
	body.SetPosition(10, 0)

	s := NewClickToMoveSkill()
	s.SetTarget(100, 0)

	orig := input.CommandsReader
	defer func() { input.CommandsReader = orig }()
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }

	t.Run("immobile retains target and does not move", func(t *testing.T) {
		body.SetImmobile(true)
		defer body.SetImmobile(false)
		s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)
		if !s.HasTarget() {
			t.Error("expected target retained while immobile")
		}
		if body.onMoveLeftCalls > 0 || body.onMoveRightCalls > 0 {
			t.Error("immobile body must not be steered")
		}
	})

	t.Run("input blocked retains target and does not move", func(t *testing.T) {
		blocker := &mockPlayerMovementBlocker{blocked: true}
		s.HandleInput(body, movement.NewPlatformMovementModel(blocker), nil)
		if !s.HasTarget() {
			t.Error("expected target retained while input blocked")
		}
		if body.onMoveLeftCalls > 0 || body.onMoveRightCalls > 0 {
			t.Error("input-blocked body must not be steered")
		}
	})
}

func TestFromConfig_ClickMove(t *testing.T) {
	t.Run("enabled appends ClickToMoveSkill with mode and tolerance", func(t *testing.T) {
		cfg := &schemas.SkillsConfig{
			ClickMove: &schemas.ClickMoveConfig{
				Enabled:   ptrBool(true),
				Mode:      schemas.MovementModeEightDir,
				Tolerance: 9,
			},
		}
		skills := FromConfig(nil, cfg, SkillDeps{})
		if len(skills) != 1 {
			t.Fatalf("expected 1 skill, got %d", len(skills))
		}
		cs, ok := skills[0].(*ClickToMoveSkill)
		if !ok {
			t.Fatalf("expected *ClickToMoveSkill, got %T", skills[0])
		}
		if cs.Mode() != schemas.MovementModeEightDir {
			t.Errorf("mode = %q, want eight_dir", cs.Mode())
		}
		if cs.tolerance != 9 {
			t.Errorf("tolerance = %d, want 9", cs.tolerance)
		}
	})

	t.Run("default mode horizontal when unset", func(t *testing.T) {
		cfg := &schemas.SkillsConfig{
			ClickMove: &schemas.ClickMoveConfig{Enabled: ptrBool(true)},
		}
		skills := FromConfig(nil, cfg, SkillDeps{})
		cs := skills[0].(*ClickToMoveSkill)
		if cs.Mode() != schemas.MovementModeHorizontal {
			t.Errorf("mode = %q, want horizontal", cs.Mode())
		}
	})

	t.Run("disabled appends nothing", func(t *testing.T) {
		cfg := &schemas.SkillsConfig{
			ClickMove: &schemas.ClickMoveConfig{Enabled: ptrBool(false)},
		}
		skills := FromConfig(nil, cfg, SkillDeps{})
		if len(skills) != 0 {
			t.Fatalf("expected 0 skills, got %d", len(skills))
		}
	})
}

func TestClickToMoveSkill_HandleInput_Horizontal_ObstacleStops(t *testing.T) {
	orig := input.CommandsReader
	defer func() { input.CommandsReader = orig }()
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }

	t.Run("obstructive body ahead stops steering but retains target", func(t *testing.T) {
		body := newMockEightDirBody()
		body.SetPosition(10, 0)
		body.SetSpeed(2)

		space := newClickMoveTestSpace()
		space.AddBody(newObstructiveTestBody(20, 0, 5, 10, true))

		s := NewClickToMoveSkill()
		s.SetTarget(40, 0)

		s.HandleInput(body, movement.NewPlatformMovementModel(nil), space)

		if body.onMoveRightCalls > 0 {
			t.Error("OnMoveRight must not be called when the path is blocked")
		}
		if !s.HasTarget() {
			t.Error("expected target retained while blocked by an obstacle")
		}
	})

	t.Run("non-obstructive body ahead does not stop steering", func(t *testing.T) {
		body := newMockEightDirBody()
		body.SetPosition(10, 0)
		body.SetSpeed(2)

		space := newClickMoveTestSpace()
		space.AddBody(newObstructiveTestBody(20, 0, 5, 10, false))

		s := NewClickToMoveSkill()
		s.SetTarget(40, 0)

		s.HandleInput(body, movement.NewPlatformMovementModel(nil), space)

		if body.onMoveRightCalls == 0 {
			t.Error("OnMoveRight should still steer past a non-obstructive body")
		}
	})

	t.Run("blocked obstacle behind does not affect rightward steering", func(t *testing.T) {
		body := newMockEightDirBody()
		body.SetPosition(30, 0)
		body.SetSpeed(2)

		space := newClickMoveTestSpace()
		space.AddBody(newObstructiveTestBody(5, 0, 5, 10, true))

		s := NewClickToMoveSkill()
		s.SetTarget(60, 0)

		s.HandleInput(body, movement.NewPlatformMovementModel(nil), space)

		if body.onMoveRightCalls == 0 {
			t.Error("OnMoveRight should steer when the obstacle is behind the body")
		}
	})
}

func TestClickToMoveSkill_HandleInput_EightDir_ObstacleStops(t *testing.T) {
	orig := input.CommandsReader
	defer func() { input.CommandsReader = orig }()
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }

	body := newMockEightDirBody()
	body.SetPosition(0, 10)
	body.SetSpeed(2)

	space := newClickMoveTestSpace()
	space.AddBody(newObstructiveTestBody(0, 22, 10, 5, true))

	s := NewClickToMoveSkill()
	s.SetMode(schemas.MovementModeEightDir)
	s.SetTarget(0, 40)

	s.HandleInput(body, movement.NewPlatformMovementModel(nil), space)

	if body.onMoveDownCalls > 0 {
		t.Error("OnMoveDown must not be called when the vertical path is blocked")
	}
	if !s.HasTarget() {
		t.Error("expected target retained while blocked by an obstacle")
	}
}

func TestClickToMoveSkill_HandleInput_ClearsOnArrival(t *testing.T) {
	const speed = 2

	body := newMockEightDirBody()
	body.SetPosition(40, 0)
	body.SetSpeed(speed)

	s := NewClickToMoveSkill()
	s.SetTarget(40, 0) // arrival within tolerance

	orig := input.CommandsReader
	defer func() { input.CommandsReader = orig }()
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }

	s.HandleInput(body, movement.NewPlatformMovementModel(nil), nil)
	if s.HasTarget() {
		t.Error("expected target cleared on arrival")
	}
}

// clickMoveTestSpace is a minimal BodiesSpace that answers Query() by rect
// overlap so skill tests can simulate obstacles ahead of the body.
type clickMoveTestSpace struct {
	bodies []contractsbody.Collidable
}

func newClickMoveTestSpace() *clickMoveTestSpace { return &clickMoveTestSpace{} }

func (m *clickMoveTestSpace) AddBody(b contractsbody.Collidable)         { m.bodies = append(m.bodies, b) }
func (m *clickMoveTestSpace) Bodies() []contractsbody.Collidable         { return m.bodies }
func (m *clickMoveTestSpace) RemoveBody(_ contractsbody.Collidable)      {}
func (m *clickMoveTestSpace) QueueForRemoval(_ contractsbody.Collidable) {}
func (m *clickMoveTestSpace) ProcessRemovals()                           {}
func (m *clickMoveTestSpace) Clear()                                     {}
func (m *clickMoveTestSpace) ResolveCollisions(_ contractsbody.Collidable) (bool, bool) {
	return false, false
}
func (m *clickMoveTestSpace) SetTilemapDimensionsProvider(_ tilemaplayer.TilemapDimensionsProvider) {}
func (m *clickMoveTestSpace) GetTilemapDimensionsProvider() tilemaplayer.TilemapDimensionsProvider {
	return nil
}
func (m *clickMoveTestSpace) Find(_ string) contractsbody.Collidable { return nil }
func (m *clickMoveTestSpace) Query(rect image.Rectangle) []contractsbody.Collidable {
	var out []contractsbody.Collidable
	for _, b := range m.bodies {
		if b.Position().Overlaps(rect) {
			out = append(out, b)
		}
	}
	return out
}

func newObstructiveTestBody(x, y, w, h int, obstructive bool) contractsbody.Collidable {
	rect := bodyphysics.NewObstacleRect(bodyphysics.NewRect(x, y, w, h))
	rect.SetID("test_obstacle")
	rect.SetPosition(x, y)
	rect.AddCollisionBodies()
	rect.SetIsObstructive(obstructive)
	return rect
}

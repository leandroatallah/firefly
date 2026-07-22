package melee_test

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/animation"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/body"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/kit/combat/melee"
	"github.com/boilerplate/ebiten-template/internal/kit/combat/weapon"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

//nolint:gochecknoglobals
var (
	stepState0 = actors.RegisterState("test_melee_step_0", func(b actors.BaseState) actors.ActorState {
		return &actors.IdleState{BaseState: b}
	})
	stepState1 = actors.RegisterState("test_melee_step_1", func(b actors.BaseState) actors.ActorState {
		return &actors.IdleState{BaseState: b}
	})
	stepState2 = actors.RegisterState("test_melee_step_2", func(b actors.BaseState) actors.ActorState {
		return &actors.IdleState{BaseState: b}
	})
	meleeAttackEnum = actors.RegisterState("test_melee_attack", func(b actors.BaseState) actors.ActorState {
		return &actors.IdleState{BaseState: b}
	})
)

func threeStepWeapon() *weapon.MeleeWeapon {
	steps := []weapon.ComboStep{
		{Damage: 1, StartupFrames: 0, ActiveFrames: [2]int{0, 3}, HitboxW16: 16 * 16, HitboxH16: 16 * 16},
		{Damage: 1, StartupFrames: 0, ActiveFrames: [2]int{0, 3}, HitboxW16: 16 * 16, HitboxH16: 16 * 16},
		{Damage: 1, StartupFrames: 0, ActiveFrames: [2]int{0, 3}, HitboxW16: 16 * 16, HitboxH16: 16 * 16},
	}
	return weapon.NewMeleeWeapon("ctrl_test", 0, 15, steps)
}

func stepStates() []actors.ActorStateEnum {
	return []actors.ActorStateEnum{stepState0, stepState1, stepState2}
}

func newController(w *weapon.MeleeWeapon) *melee.Controller {
	return melee.New(w, nil, meleeAttackEnum, stepStates(), nil, nil, nil)
}

func newControllerWith(w *weapon.MeleeWeapon, interrupter melee.ComboInterrupter, policy melee.MeleePolicy) *melee.Controller {
	return melee.New(w, nil, meleeAttackEnum, stepStates(), nil, interrupter, policy)
}

// ---------------------------------------------------------------------------
// Test doubles
// ---------------------------------------------------------------------------

// stubInterrupter is a controllable ComboInterrupter for tests.
type stubInterrupter struct {
	trigger bool
}

func (s *stubInterrupter) fire() bool { return s.trigger }

// stubPolicy is a controllable MeleePolicy for tests. All fields default to
// "allow" (true) when zero-valued, matching the nil-policy default behavior.
type stubPolicy struct {
	allowBuffer       bool
	allowFire         bool
	allowBufferReplay bool
	advanceCombo      bool
	abortSwing        bool
	returnState       actors.ActorStateEnum
}

func newStubPolicy() *stubPolicy {
	return &stubPolicy{
		allowBuffer:       true,
		allowFire:         true,
		allowBufferReplay: true,
		advanceCombo:      true,
	}
}

func (s *stubPolicy) AllowBuffer() bool       { return s.allowBuffer }
func (s *stubPolicy) AllowFire() bool         { return s.allowFire }
func (s *stubPolicy) AllowBufferReplay() bool { return s.allowBufferReplay }
func (s *stubPolicy) AdvanceCombo() bool      { return s.advanceCombo }
func (s *stubPolicy) AbortSwing() bool        { return s.abortSwing }
func (s *stubPolicy) ReturnState(g, _ actors.ActorStateEnum) actors.ActorStateEnum {
	if s.returnState != 0 {
		return s.returnState
	}
	return g
}

// ---------------------------------------------------------------------------
// ContributeState
// ---------------------------------------------------------------------------

func TestController_ContributeState_NotSwinging_Defers(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	got, ok := c.ContributeState(actors.Idle)
	if ok {
		t.Errorf("not swinging: ContributeState returned ok=true (state=%v), want false", got)
	}
}

func TestController_ContributeState_SwingingStep0_ReturnsStep0State(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	got, ok := c.ContributeState(actors.Idle)
	if !ok {
		t.Fatalf("swinging step 0: ContributeState returned ok=false, want true")
	}
	if got != stepState0 {
		t.Errorf("swinging step 0: state = %v, want %v", got, stepState0)
	}
}

// ---------------------------------------------------------------------------
// HandleInput — edge detection and buffer
// ---------------------------------------------------------------------------

func TestController_HandleInput_EdgeDetect_FiresOnce(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	entered := c.HandleInput(true)
	if !entered {
		t.Error("frame 1 (first press): HandleInput returned false, want true")
	}

	entered = c.HandleInput(true)
	if entered {
		t.Error("frame 2 (still held): HandleInput returned true (should not re-fire while held)")
	}

	_ = c.HandleInput(false)
}

func TestController_HandleInput_Buffer_FiredWhileSwinging(t *testing.T) {
	const animFrames = 8
	w := threeStepWeapon()
	c := melee.New(w, nil, meleeAttackEnum, stepStates(), func(_ int) int { return animFrames }, nil, nil)

	entered := c.HandleInput(true)
	if !entered {
		t.Fatal("precondition: first press must trigger entry")
	}
	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	_ = c.HandleInput(false)
	c.HandleInput(true)

	for w.IsSwinging() {
		w.Update()
	}

	for i := 0; i < animFrames+2; i++ {
		entered = c.HandleInput(false)
		if entered {
			break
		}
	}
	if !entered {
		t.Error("buffered press should fire once animWait clears and combo window is open")
	}
}

func TestController_HandleInput_Interrupter_ResetsCombo(t *testing.T) {
	const animFrames = 8
	w := threeStepWeapon()
	interrupter := &stubInterrupter{}
	c := newControllerWith(w, interrupter.fire, nil)

	c.HandleInput(true)
	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	for w.IsSwinging() {
		w.Update()
	}
	if w.ComboWindowRemaining() == 0 {
		t.Fatal("precondition: combo window must be open after step-0 swing")
	}

	if !w.AdvanceCombo() {
		t.Fatal("precondition: AdvanceCombo must succeed while window is open")
	}
	if w.StepIndex() != 1 {
		t.Fatalf("precondition: StepIndex = %d, want 1", w.StepIndex())
	}

	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)
	for w.IsSwinging() {
		w.Update()
	}

	interrupter.trigger = true
	c.HandleInput(false)

	if w.StepIndex() != 0 {
		t.Errorf("after interrupt: StepIndex = %d, want 0", w.StepIndex())
	}
}

func TestController_OnInterrupt_ResetsAllState(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	c.HandleInput(true)

	c.OnInterrupt()

	if c.IsBlockingMovement() {
		t.Error("after OnInterrupt: IsBlockingMovement() = true, want false")
	}
}

// ---------------------------------------------------------------------------
// HandleInput — MeleePolicy gating
// ---------------------------------------------------------------------------

func TestController_HandleInput_NilPolicy_AllowsFire(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	if !c.HandleInput(true) {
		t.Error("nil policy: HandleInput should allow fire by default")
	}
}

func TestController_HandleInput_PolicyAllowFire_False_BlocksFire(t *testing.T) {
	w := threeStepWeapon()
	policy := newStubPolicy()
	policy.allowFire = false
	c := newControllerWith(w, nil, policy)

	if c.HandleInput(true) {
		t.Error("AllowFire=false: HandleInput should block fire")
	}
}

func TestController_HandleInput_PolicyAllowBuffer_False_BlocksBuffer(t *testing.T) {
	const animFrames = 8
	w := threeStepWeapon()
	policy := newStubPolicy()
	policy.allowBuffer = false
	c := melee.New(w, nil, meleeAttackEnum, stepStates(), func(_ int) int { return animFrames }, nil, policy)

	entered := c.HandleInput(true)
	if !entered {
		t.Fatal("precondition: first press must trigger entry")
	}
	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	_ = c.HandleInput(false)
	_ = c.HandleInput(true)

	for w.IsSwinging() {
		w.Update()
	}

	for i := 0; i < animFrames+2; i++ {
		if c.HandleInput(false) {
			t.Error("AllowBuffer=false: buffered press should not fire")
			return
		}
	}
}

func TestController_HandleInput_PolicyAllowBufferReplay_False_BlocksBufferedFire(t *testing.T) {
	const animFrames = 8
	w := threeStepWeapon()
	policy := newStubPolicy()
	policy.allowBufferReplay = false
	c := melee.New(w, nil, meleeAttackEnum, stepStates(), func(_ int) int { return animFrames }, nil, policy)

	entered := c.HandleInput(true)
	if !entered {
		t.Fatal("precondition: first press must trigger entry")
	}
	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	_ = c.HandleInput(false)
	_ = c.HandleInput(true)

	for w.IsSwinging() {
		w.Update()
	}

	for i := 0; i < animFrames+2; i++ {
		if c.HandleInput(false) {
			t.Error("AllowBufferReplay=false: buffered press should not fire")
			return
		}
	}
}

func TestController_HandleInput_PolicyAdvanceCombo_False_RestartsStep0(t *testing.T) {
	w := threeStepWeapon()
	policy := newStubPolicy()
	policy.advanceCombo = false
	c := newControllerWith(w, nil, policy)

	if !c.HandleInput(true) {
		t.Fatal("precondition: first press must trigger entry")
	}
	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	for w.IsSwinging() {
		w.Update()
	}

	if c.HandleInput(true) {
		t.Error("AdvanceCombo=false: second press should not advance combo")
	}
	if w.StepIndex() != 0 {
		t.Errorf("AdvanceCombo=false: StepIndex = %d, want 0 (restart)", w.StepIndex())
	}
}

// ---------------------------------------------------------------------------
// IsBlockingMovement
// ---------------------------------------------------------------------------

func TestController_IsBlockingMovement_FalseWhenIdle(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	if c.IsBlockingMovement() {
		t.Error("fresh controller: IsBlockingMovement() = true, want false")
	}
}

func TestController_IsBlockingMovement_TrueWhileSwinging(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	w.Fire(0, 0, animation.FaceDirectionRight, body.ShootDirectionStraight, 0)

	if !c.IsBlockingMovement() {
		t.Error("while swinging: IsBlockingMovement() = false, want true")
	}
}

// ---------------------------------------------------------------------------
// StepCount
// ---------------------------------------------------------------------------

func TestController_StepCount(t *testing.T) {
	w := threeStepWeapon()
	c := newController(w)

	if got := c.StepCount(); got != 3 {
		t.Errorf("StepCount() = %d, want 3", got)
	}
}

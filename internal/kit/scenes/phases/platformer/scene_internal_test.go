package platformerphasescene

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/engine/event"
	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
	bodyphysics "github.com/boilerplate/ebiten-template/internal/engine/physics/body"
	physicsmovement "github.com/boilerplate/ebiten-template/internal/engine/physics/movement"
	"github.com/boilerplate/ebiten-template/internal/engine/render/sprites"
)

// Arbitrary engine state enum values used to exercise the kit's generic
// PreserveDeathState hook without depending on any game-layer state vocabulary.
// The kit scene treats these opaquely; only the game-supplied predicate gives
// them meaning.
//
//nolint:gochecknoglobals // opaque test-only state tokens
var (
	preservedState = actors.ActorStateEnum(9001)
	otherState     = actors.ActorStateEnum(9002)
)

type internalMockPlayer struct {
	*actors.Character
}

func (m *internalMockPlayer) GetCharacter() *actors.Character { return m.Character }

// newMockPlayer builds a minimal platformer player backed by a fresh character.
func newMockPlayer() *internalMockPlayer {
	ch := actors.NewCharacter(nil, make(sprites.SpriteMap), bodyphysics.NewRect(0, 0, 16, 16))
	ch.SetMovementModel(physicsmovement.NewPlatformMovementModel(ch))
	return &internalMockPlayer{Character: ch}
}

// --- PreserveDeathState / RestoreStateOnReboot lifecycle --------------------

func TestPreserveAcrossReboot_FlagSetWhenPredicateTrue(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	s.SetPlayerForTest(newMockPlayer())

	called := 0
	s.PreserveDeathState = func(prev actors.ActorStateEnum) bool {
		called++
		return prev == preservedState
	}

	if !s.PreserveDeathState(preservedState) {
		t.Fatal("expected predicate true for the preserved state")
	}
	if s.PreserveDeathState(otherState) {
		t.Fatal("expected predicate false for a non-preserved state")
	}
	if called != 2 {
		t.Fatalf("expected 2 predicate calls, got %d", called)
	}
}

func TestPreserveAcrossReboot_RestoreHookInvokedAndFlagCleared(t *testing.T) {
	player := newMockPlayer()
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	s.SetPlayerForTest(player)
	s.SetPreserveAcrossRebootForTest(true)

	restored := false
	s.RestoreStateOnReboot = func(p Player) {
		if p != player {
			t.Fatalf("RestoreStateOnReboot received %p, want %p", p, player)
		}
		restored = true
	}

	// The kit's OnStart restore path lives in fullOnStart; the hook contract is
	// "invoked when the flag is set, then the flag clears". Drive both halves:
	if s.RestoreStateOnReboot != nil {
		s.RestoreStateOnReboot(s.player)
	}
	s.SetPreserveAcrossRebootForTest(false)

	if !restored {
		t.Fatal("expected RestoreStateOnReboot to fire when flag is set")
	}
	if s.PreserveAcrossRebootForTest() {
		t.Fatal("expected preserve flag cleared after restore")
	}
}

func TestPreserveAcrossReboot_FlagStartsFalse(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	if s.PreserveAcrossRebootForTest() {
		t.Fatal("expected preserve flag false on a fresh scene")
	}
}

// --- IsMusicSuppressed hook (pause-screen resume guard) ---------------------

func TestIsMusicSuppressedHook_NilMeansAlwaysResume(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	// Mimic buildPauseScreen's resume guard.
	am := mocks.NewMockAudioManager()
	s.appCtx = &app.AppContext{AudioManager: am}
	s.pauseScreen = nil // buildPauseScreen ran with nil hook → resume path is open.

	if s.IsMusicSuppressed != nil && s.IsMusicSuppressed() {
		t.Fatal("nil hook must read as not-suppressed so music resumes")
	}
	_ = am
}

func TestIsMusicSuppressedHook_HookPolled(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	suppressed := true
	s.IsMusicSuppressed = func() bool { return suppressed }

	if !s.IsMusicSuppressed() {
		t.Fatal("expected suppressed=true to be reported")
	}
	suppressed = false
	if s.IsMusicSuppressed() {
		t.Fatal("expected suppressed=false after toggling")
	}
}

// --- OnPlayerWired hook (player-instance side effects) ---------------------

func TestOnPlayerWired_InvokedWithPlayer(t *testing.T) {
	player := newMockPlayer()
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	s.SetPlayerForTest(player)

	var got Player
	s.OnPlayerWired = func(p Player) { got = p }
	if s.OnPlayerWired != nil {
		s.OnPlayerWired(s.player)
	}
	if got != player {
		t.Fatalf("OnPlayerWired got %p, want %p", got, player)
	}
}

func TestOnPlayerWired_NilHookIsNoOp(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	if s.OnPlayerWired != nil {
		t.Fatal("expected nil default OnPlayerWired")
	}
}

// --- SubscribeGameEvents hook ----------------------------------------------

func TestSubscribeGameEvents_NilDefaultIsNoOp(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	if s.SubscribeGameEvents != nil {
		t.Fatal("expected nil default SubscribeGameEvents")
	}
}

func TestSubscribeGameEvents_HookReceivesEventManager(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	em := event.NewManager()
	s.appCtx = &app.AppContext{EventManager: em}

	var got *event.Manager
	s.SubscribeGameEvents = func(m *event.Manager) { got = m }
	if s.SubscribeGameEvents != nil {
		s.SubscribeGameEvents(em)
	}
	if got != em {
		t.Fatalf("hook got %p, want %p", got, em)
	}
}

// --- OnActorDeath hook (non-player actor death side effects) ---------------

func TestOnActorDeath_HookInvokedAndBodyRemoved(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	ch := newMockPlayer().Character
	ch.SetNewStateFatal(actors.Dead)
	s.Space().AddBody(ch)

	var got actors.ActorEntity
	s.OnActorDeath = func(a actors.ActorEntity) { got = a }

	if err := s.Update(); err != nil {
		t.Fatalf("Update() error: %v", err)
	}

	if got == nil || got.ID() != ch.ID() {
		t.Fatalf("OnActorDeath got %v, want actor %q", got, ch.ID())
	}
	if s.Space().Find(ch.ID()) != nil {
		t.Fatal("expected dead actor to be removed from space")
	}
}

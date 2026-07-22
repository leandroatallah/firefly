package beatemupphasescene

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	bodyphysics "github.com/boilerplate/ebiten-template/internal/engine/physics/body"
	"github.com/boilerplate/ebiten-template/internal/engine/render/sprites"
)

// --- OnActorDeath hook (non-player actor death side effects) ---------------

func TestOnActorDeath_HookInvokedAndBodyRemoved(t *testing.T) {
	s := NewForTest(TestOptions{ScreenWidth: 320, ScreenHeight: 200})
	ch := actors.NewCharacter(nil, make(sprites.SpriteMap), bodyphysics.NewRect(0, 0, 16, 16))
	ch.SetNewStateFatal(actors.Dead)
	s.space.AddBody(ch)

	var got actors.ActorEntity
	s.OnActorDeath = func(a actors.ActorEntity) { got = a }

	if err := s.Update(); err != nil {
		t.Fatalf("Update() error: %v", err)
	}

	if got == nil || got.ID() != ch.ID() {
		t.Fatalf("OnActorDeath got %v, want actor %q", got, ch.ID())
	}
	if s.space.Find(ch.ID()) != nil {
		t.Fatal("expected dead actor to be removed from space")
	}
}

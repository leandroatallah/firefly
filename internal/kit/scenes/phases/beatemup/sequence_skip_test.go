package beatemupphasescene

import (
	"testing"
	"testing/fstest"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/navigation"
	"github.com/boilerplate/ebiten-template/internal/engine/scene/phases"
)

const skipDelaySequence = `{"commands": [{"command": "delay", "frames": 2}]}`

// skipTestScene wires a headless scene whose phase carries a sequence.
func skipTestScene(t *testing.T) (*BeatemupPhaseScene, *app.AppContext) {
	t.Helper()
	pm := phases.NewManager()
	pm.AddPhase(phases.Phase{ID: 1, SceneType: navigation.SceneType(1), NextPhaseID: 2, SequencePath: "cut.json", GoalType: phases.SequenceGoalType})
	pm.AddPhase(phases.Phase{ID: 2, SceneType: navigation.SceneType(2)})
	if err := pm.SetCurrentPhase(1); err != nil {
		t.Fatalf("SetCurrentPhase: %v", err)
	}
	ctx := &app.AppContext{
		PhaseManager: pm,
		Assets:       fstest.MapFS{"cut.json": {Data: []byte(skipDelaySequence)}},
	}
	s := NewForTest(TestOptions{})
	s.appCtx = ctx
	return s, ctx
}

// buildSequencePlayer registers a live stopper; skip completes the scene
// goal; OnFinish clears the slot (stale-safe).
func TestBeatemupSkipSequence_Wiring(t *testing.T) {
	s, ctx := skipTestScene(t)
	s.buildSequencePlayer()
	s.initGoal()

	if s.SequencePlayer() == nil {
		t.Fatal("SequencePlayer() = nil after buildSequencePlayer, want non-nil getter")
	}
	if ctx.SequenceSkipper == nil {
		t.Fatal("SequenceSkipper = nil after buildSequencePlayer, want registered stopper")
	}
	if !ctx.SequenceSkipper.HasSkippableSequence() {
		t.Error("HasSkippableSequence = false, want true while intro plays")
	}

	ctx.SequenceSkipper.SkipSequence()
	goal, ok := s.goal.(*phases.SequenceGoal)
	if !ok {
		t.Fatalf("goal = %T, want *phases.SequenceGoal", s.goal)
	}
	if !goal.IsCompleted() {
		t.Error("SequenceGoal not completed after skip, want true")
	}

	s.OnFinish()
	if ctx.SequenceSkipper != nil {
		t.Error("SequenceSkipper != nil after OnFinish, want nil")
	}
}

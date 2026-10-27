package platformerphasescene

import (
	"testing"
	"testing/fstest"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/navigation"
	sequencestypes "github.com/boilerplate/ebiten-template/internal/engine/contracts/sequences"
	"github.com/boilerplate/ebiten-template/internal/engine/scene/phases"
	"github.com/hajimehoshi/ebiten/v2"
)

// stubSkipPlayer is a package-local fake for PlayerSkipper.Player and the
// contracts sequence player behind SequenceGoal.
type stubSkipPlayer struct {
	playing   bool
	stopCalls int
}

func (p *stubSkipPlayer) IsPlaying() bool                { return p.playing }
func (p *stubSkipPlayer) IsOver() bool                   { return !p.playing }
func (p *stubSkipPlayer) IsDebugPaused() bool            { return false }
func (p *stubSkipPlayer) Play(_ sequencestypes.Sequence) { p.playing = true }
func (p *stubSkipPlayer) PlaySequence(_ string)          { p.playing = true }
func (p *stubSkipPlayer) Update()                        {}
func (p *stubSkipPlayer) Draw(_ *ebiten.Image)           {}
func (p *stubSkipPlayer) DrawOver(_ *ebiten.Image)       {}
func (p *stubSkipPlayer) Stop() {
	p.stopCalls++
	p.playing = false
}

const skipDelaySequence = `{"commands": [{"command": "delay", "frames": 2}]}`

// skipTestScene wires a headless scene whose phase carries a sequence.
func skipTestScene(t *testing.T) (*PlatformerPhaseScene, *app.AppContext) {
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

// T-C7: skip flips the stub player idle so the SequenceGoal completes.
func TestSequenceGoal_CompletesAfterSkip(t *testing.T) {
	p := &stubSkipPlayer{playing: true}
	goal := &phases.SequenceGoal{Player: p}
	skipper := &app.PlayerSkipper{Player: p}

	if goal.IsCompleted() {
		t.Fatal("goal completed while playing, want incomplete")
	}
	skipper.SkipSequence()
	if p.stopCalls != 1 {
		t.Errorf("Stop calls = %d, want exactly 1", p.stopCalls)
	}
	if !goal.IsCompleted() {
		t.Error("goal not completed after skip, want completed (abort converges the tail)")
	}
}

// buildSequencePlayer registers a live stopper; skip completes the scene
// goal; OnFinish clears the slot (stale-safe).
func TestPlatformerSkipSequence_Wiring(t *testing.T) {
	s, ctx := skipTestScene(t)
	s.buildSequencePlayer()
	s.initGoal()

	player := s.SequencePlayer()
	if player == nil {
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

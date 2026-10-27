package platformerphasescene

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
)

// TestCanPause_DialogueGate pins the pause suppression added for in-scene
// dialogue bubbles (story 112): the pause key (Enter) advances the bubble, so
// the pause menu must not open while the manager is speaking, nor on the frame
// whose Enter the manager consumed to close the final line (the dialogue
// manager runs one engine pass before this scene each frame).
func TestCanPause_DialogueGate(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	s.allowPause = true

	dm := &mocks.MockDialogueManager{}
	s.appCtx = &app.AppContext{DialogueManager: dm}

	// While the manager speaks the pause key is suppressed.
	dm.IsSpeakingValue = true
	if s.canPause() {
		t.Error("canPause() = true while dialogue is speaking, want false")
	}

	// The dialogue manager consumed the closing Enter at the top of this
	// frame: IsSpeaking is already false but the previous frame's sample (the
	// lag) must still suppress the toggle.
	dm.IsSpeakingValue = false
	s.prevDialogueSpeaking = true
	if s.canPause() {
		t.Error("canPause() = true on the lag frame after the dialogue closed, want false")
	}

	// No dialogue anywhere → pause is allowed again.
	s.prevDialogueSpeaking = false
	if !s.canPause() {
		t.Error("canPause() = false without dialogue, want true")
	}
}

package platformerphasescene

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
)

// TestCanPause_OverlayBlocker pins the game-layer overlay gate: while a hub
// overlay (dialogue bubble, card browser, deck viewer, reward/replace) owns
// the input, Escape/Enter must not open the pause menu.
func TestCanPause_OverlayBlocker(t *testing.T) {
	s := NewForTest(TestOptions{DyingState: actors.Dying, DeadState: actors.Dead})
	s.allowPause = true
	s.appCtx = &app.AppContext{}

	if !s.canPause() {
		t.Fatal("canPause() = false without blocker, want true")
	}
	s.IsPauseBlocked = func() bool { return true }
	if s.canPause() {
		t.Error("canPause() = true while overlay blocked, want false")
	}
	s.IsPauseBlocked = func() bool { return false }
	if !s.canPause() {
		t.Error("canPause() = false after overlay closed, want true")
	}
}

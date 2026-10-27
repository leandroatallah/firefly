package app

import (
	"os"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
	"github.com/hajimehoshi/ebiten/v2"
)

// TestMain defaults the focus seam to focused: headless ebiten reports
// unfocused with no window, which would minimalize every Draw in the suite.
// Per-test overrides via setFocused still apply.
func TestMain(m *testing.M) {
	isWindowFocused = func() bool { return true }
	os.Exit(m.Run())
}

// mockBackdrop counts Update/Draw calls for focus-guard tests.
type mockBackdrop struct {
	updateCalls int
	drawCalls   int
}

func (m *mockBackdrop) Add(dialogue.BackdropPanel) dialogue.BackdropHandle { return nil }
func (m *mockBackdrop) Clear()                                             {}
func (m *mockBackdrop) Update()                                            { m.updateCalls++ }
func (m *mockBackdrop) Draw(*ebiten.Image)                                 { m.drawCalls++ }

func focusTestGame() (*Game, *AppContext, *mocks.MockSceneManager, *mocks.MockDialogueManager, *mockBackdrop) {
	cfg := &config.AppConfig{ScreenWidth: 320, ScreenHeight: 240}
	sm := &mocks.MockSceneManager{}
	dm := &mocks.MockDialogueManager{}
	bd := &mockBackdrop{}
	ctx := &AppContext{
		Config:           cfg,
		SceneManager:     sm,
		DialogueManager:  dm,
		DialogueBackdrop: bd,
	}
	return NewGame(ctx), ctx, sm, dm, bd
}

func setFocused(focused bool) func() {
	prev := isWindowFocused
	isWindowFocused = func() bool { return focused }
	return func() { isWindowFocused = prev }
}

// Unfocused Update must keep the sim running: FrameCount, scene, dialogue
// and backdrop all advance.
func TestGameUpdateUnfocusedKeepsSimRunning(t *testing.T) {
	defer setFocused(false)()
	game, ctx, sm, dm, bd := focusTestGame()

	for i := 0; i < 3; i++ {
		if err := game.Update(); err != nil {
			t.Fatalf("Update %d: unexpected error: %v", i, err)
		}
	}

	if ctx.FrameCount != 3 {
		t.Errorf("FrameCount = %d, want 3 (sim advances while unfocused)", ctx.FrameCount)
	}
	if !sm.UpdateCalled {
		t.Error("SceneManager.Update not called while unfocused, want called")
	}
	if dm.UpdateCalls != 3 {
		t.Errorf("DialogueManager.Update calls = %d, want 3", dm.UpdateCalls)
	}
	if bd.updateCalls != 3 {
		t.Errorf("Backdrop.Update calls = %d, want 3", bd.updateCalls)
	}
}

// Draw is minimalized while unfocused: one flat fill, no scene/dialogue/
// backdrop/overlay draws. Focused Draw calls through normally.
func TestGameDrawFocusGuard(t *testing.T) {
	tests := []struct {
		name          string
		focused       bool
		wantSceneDraw bool
		wantDlgDraw   bool
	}{
		{"focused draws scene", true, true, true},
		{"unfocused skips scene", false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer setFocused(tt.focused)()
			game, _, sm, dm, bd := focusTestGame()
			screen := ebiten.NewImage(320, 240)

			game.Draw(screen)

			if sm.DrawCalled != tt.wantSceneDraw {
				t.Errorf("SceneManager.Draw called = %v, want %v", sm.DrawCalled, tt.wantSceneDraw)
			}
			if sm.DrawOverCalled != tt.wantSceneDraw {
				t.Errorf("SceneManager.DrawOver called = %v, want %v", sm.DrawOverCalled, tt.wantSceneDraw)
			}
			if (dm.DrawCalls > 0) != tt.wantDlgDraw {
				t.Errorf("DialogueManager.Draw calls = %d, want drawn=%v", dm.DrawCalls, tt.wantDlgDraw)
			}
			if (bd.drawCalls > 0) != tt.wantSceneDraw {
				t.Errorf("Backdrop.Draw calls = %d, want drawn=%v", bd.drawCalls, tt.wantSceneDraw)
			}
		})
	}
}

// Refocus after background ticks resumes normal Draw on the advanced state
// (jump expected, not a freeze).
func TestGameRefocusResumesOnAdvancedState(t *testing.T) {
	defer setFocused(false)()
	game, ctx, sm, _, _ := focusTestGame()

	for i := 0; i < 5; i++ {
		if err := game.Update(); err != nil {
			t.Fatalf("Update: %v", err)
		}
	}
	if ctx.FrameCount != 5 {
		t.Fatalf("FrameCount = %d, want 5", ctx.FrameCount)
	}

	unfocused := ebiten.NewImage(320, 240)
	game.Draw(unfocused)
	if sm.DrawCalled {
		t.Fatal("scene drawn while unfocused, want skipped")
	}

	restore := setFocused(true)
	defer restore()
	focused := ebiten.NewImage(320, 240)
	game.Draw(focused)
	if !sm.DrawCalled {
		t.Error("scene not drawn after refocus, want resumed")
	}
	if ctx.FrameCount != 5 {
		t.Errorf("FrameCount = %d after refocus Draw, want 5 (Draw never advances frames)", ctx.FrameCount)
	}
}

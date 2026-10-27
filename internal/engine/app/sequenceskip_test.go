package app

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/ui/actionmenu"
)

// stubSkipPlayer is a package-local fake for PlayerSkipper.Player: it reports
// scripted playing/over state and counts Stop calls (abort semantics).
type stubSkipPlayer struct {
	playing   bool
	over      bool
	stopCalls int
}

func (p *stubSkipPlayer) IsPlaying() bool { return p.playing }
func (p *stubSkipPlayer) IsOver() bool    { return p.over }
func (p *stubSkipPlayer) Stop() {
	p.stopCalls++
	p.playing = false
	p.over = true
}

// stubSceneMenu is a 2-row scene menu standing in for per-scene debug menus.
type stubSceneMenu struct{}

func (m *stubSceneMenu) Title() string     { return "--- SCENE ---" }
func (m *stubSceneMenu) EmptyNote() string { return "nothing to do" }
func (m *stubSceneMenu) Actions() []actionmenu.Action {
	return []actionmenu.Action{
		{Text: func() string { return "scene row A" }, Run: func() {}},
		{Text: func() string { return "scene row B" }, Run: func() {}},
	}
}

func skipCtxWithMenu(p *stubSkipPlayer) *AppContext {
	ctx := &AppContext{ActionMenu: &stubSceneMenu{}}
	if p != nil {
		ctx.SequenceSkipper = &PlayerSkipper{Player: p}
	}
	return ctx
}

// T-C1/T-C2/T-C8: Skip row visible iff the stopper reports a live sequence.
func TestCompositeMenu_SkipRowVisibility(t *testing.T) {
	tests := []struct {
		name       string
		player     *stubSkipPlayer
		wantRows   int
		wantSkipAt int // -1 = no Skip row expected
	}{
		{"T-C1 no skipper hides row", nil, 2, -1},
		{"T-C1 idle player hides row", &stubSkipPlayer{playing: false, over: true}, 2, -1},
		{"T-C2 playing player prepends row", &stubSkipPlayer{playing: true}, 3, 0},
		{"T-C8 consumed player hides row", &stubSkipPlayer{playing: false, over: true, stopCalls: 1}, 2, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := compositeMenu(skipCtxWithMenu(tt.player)).Actions()
			if len(rows) != tt.wantRows {
				t.Fatalf("rows = %d, want %d", len(rows), tt.wantRows)
			}
			for i, r := range rows {
				if r.Text() == "Skip sequence" && i != tt.wantSkipAt {
					t.Errorf("Skip row at index %d, want %d", i, tt.wantSkipAt)
				}
			}
			if tt.wantSkipAt >= 0 && rows[tt.wantSkipAt].Text() != "Skip sequence" {
				t.Errorf("rows[%d] = %q, want %q", tt.wantSkipAt, rows[tt.wantSkipAt].Text(), "Skip sequence")
			}
		})
	}
}

// T-C3: running the Skip row aborts the player (Stop, no fast-forward).
func TestCompositeMenu_SkipRunAbortsPlayer(t *testing.T) {
	p := &stubSkipPlayer{playing: true}
	rows := compositeMenu(skipCtxWithMenu(p)).Actions()
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3 (skip + 2 scene rows)", len(rows))
	}
	rows[0].Run()
	if p.stopCalls != 1 {
		t.Errorf("Stop calls = %d, want exactly 1", p.stopCalls)
	}
	if p.IsPlaying() {
		t.Error("IsPlaying = true after Skip Run, want false (abort)")
	}
}

// PlayerSkipper gate + hook contract (abort once, OnSkip once, stale no-op).
func TestPlayerSkipper_SkipSequence(t *testing.T) {
	t.Run("playing aborts and fires OnSkip once", func(t *testing.T) {
		p := &stubSkipPlayer{playing: true}
		skipped := 0
		s := &PlayerSkipper{Player: p, OnSkip: func() { skipped++ }}
		if !s.HasSkippableSequence() {
			t.Fatal("HasSkippableSequence = false while playing, want true")
		}
		s.SkipSequence()
		s.SkipSequence()
		if p.stopCalls != 1 {
			t.Errorf("Stop calls = %d, want exactly 1 (second skip is a no-op)", p.stopCalls)
		}
		if skipped != 1 {
			t.Errorf("OnSkip calls = %d, want exactly 1", skipped)
		}
	})
	tests := []struct {
		name    string
		skipper *PlayerSkipper
	}{
		{"nil skipper safe", nil},
		{"nil player safe", &PlayerSkipper{}},
		{"idle player no-op", &PlayerSkipper{Player: &stubSkipPlayer{playing: false, over: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("SkipSequence panicked: %v", r)
				}
			}()
			if tt.skipper.HasSkippableSequence() {
				t.Error("HasSkippableSequence = true, want false")
			}
			tt.skipper.SkipSequence()
		})
	}
}

// T-C8: nav/OnFinish clears the stopper slot; clearing is nil-safe.
func TestClearSequenceSkipper(t *testing.T) {
	ctx := skipCtxWithMenu(&stubSkipPlayer{playing: true})
	if ctx.SequenceSkipper == nil {
		t.Fatal("setup: SequenceSkipper nil, want registered stopper")
	}
	ClearSequenceSkipper(ctx)
	if ctx.SequenceSkipper != nil {
		t.Error("SequenceSkipper != nil after Clear, want nil")
	}
	ClearSequenceSkipper(ctx)
	ClearSequenceSkipper(nil)
}

// ResetTransientState must drop the stopper and the stale action menu.
func TestResetTransientState_ClearsSkipperAndMenu(t *testing.T) {
	ctx := skipCtxWithMenu(&stubSkipPlayer{playing: true})
	ctx.ResetTransientState()
	if ctx.SequenceSkipper != nil {
		t.Error("SequenceSkipper != nil after ResetTransientState, want nil")
	}
	if ctx.ActionMenu != nil {
		t.Error("ActionMenu != nil after ResetTransientState, want nil (stale-menu bugfix)")
	}
}

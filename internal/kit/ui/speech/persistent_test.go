package speech

import (
	"testing"
)

// Enabling the persistent bubble while idle opens the empty box at once;
// ending a dialogue then leaves the box open (no Hide) until the hold is
// dropped, and a follow-up dialogue reuses the open box.
func TestManager_PersistentBubble_HoldsBoxOpenAcrossDialogue(t *testing.T) {
	s := &mockSpeech{id: "test"}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	m.SetPersistentBubble(true)
	if !s.visible {
		t.Fatal("expected empty box to open when enabling persistent bubble while idle")
	}
	if m.IsSpeaking() {
		t.Fatal("expected IsSpeaking to stay false for the idle held-open box")
	}
	if s.showCalled != 1 {
		t.Fatalf("expected 1 Show call on enable, got %d", s.showCalled)
	}

	// Idle Draw renders the held-open empty box.
	m.Draw(nil)
	if s.drawCalled != 1 {
		t.Fatalf("expected idle Draw to render the held-open box, got %d draws", s.drawCalled)
	}

	m.ShowMessages([]string{"only"}, "bottom", 0)
	s.spellingComplete = true
	if err := m.Update(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.InjectConfirm()
	if err := m.Update(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.IsSpeaking() {
		t.Fatal("expected dialogue to end after confirm on final line")
	}
	if !s.visible {
		t.Fatal("expected box to stay open after dialogue end with persistent bubble")
	}
	if s.hideCalled != 0 {
		t.Fatalf("expected no Hide across dialogue end, got %d", s.hideCalled)
	}

	// A follow-up dialogue reuses the open box: no Hide, no second Show (no
	// replayed open animation).
	shows := s.showCalled
	m.ShowMessages([]string{"again"}, "bottom", 0)
	if s.showCalled != shows {
		t.Fatalf("expected no second Show on reused box, got %d calls", s.showCalled)
	}
	if !s.visible {
		t.Fatal("expected box to stay visible for follow-up dialogue")
	}
	if s.hideCalled != 0 {
		t.Fatalf("expected still no Hide, got %d", s.hideCalled)
	}
	if !m.IsSpeaking() {
		t.Fatal("expected follow-up dialogue to be speaking")
	}

	// Disabling while idle closes the held-open box. End the dialogue first.
	s.spellingComplete = true
	if err := m.Update(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.InjectConfirm()
	if err := m.Update(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m.SetPersistentBubble(false)
	if s.visible {
		t.Fatal("expected box to close when dropping the persistent hold while idle")
	}
	if s.hideCalled != 1 {
		t.Fatalf("expected 1 Hide on disable, got %d", s.hideCalled)
	}

	// Without the hold, idle Draw renders nothing again.
	draws := s.drawCalled
	m.Draw(nil)
	if s.drawCalled != draws {
		t.Fatal("expected no Draw after the hold is dropped")
	}
}

// Choice confirmation must not hide the box while the hold is active.
func TestManager_PersistentBubble_ChoiceKeepsBoxOpen(t *testing.T) {
	s := &mockSpeech{id: "test"}
	m := NewManager(s)
	m.SetActiveSpeech("test")
	m.SetPersistentBubble(true)

	m.ShowChoice("pick", []string{"a", "b"}, "bottom", 0)
	s.spellingComplete = true
	m.InjectConfirm()
	if err := m.Update(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.IsSpeaking() {
		t.Fatal("expected choice to be confirmed")
	}
	if m.SelectedOption() != 0 {
		t.Fatalf("expected selected option 0, got %d", m.SelectedOption())
	}
	if !s.visible {
		t.Fatal("expected box to stay open after choice confirm with persistent bubble")
	}
	if s.hideCalled != 0 {
		t.Fatalf("expected no Hide on choice confirm, got %d", s.hideCalled)
	}
}

// Stop drops the hold so no empty box leaks past a scene jump.
func TestManager_Stop_ClearsPersistentBubble(t *testing.T) {
	s := &mockSpeech{id: "test"}
	m := NewManager(s)
	m.SetActiveSpeech("test")
	m.SetPersistentBubble(true)

	m.Stop()

	m.Draw(nil)
	if s.drawCalled != 0 {
		t.Fatal("expected no Draw after Stop dropped the persistent hold")
	}
	if s.visible {
		t.Fatal("expected box hidden after Stop")
	}
}

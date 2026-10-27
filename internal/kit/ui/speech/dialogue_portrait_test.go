package speech

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
)

// portraitSpeechFake is a mockSpeech that also supports per-line portraits.
type portraitSpeechFake struct {
	mockSpeech
	lastSpeaker string
	lastMood    string
	lastSide    string
	calls       int
}

func (m *portraitSpeechFake) SetDialoguePortrait(speaker, mood, side string) {
	m.lastSpeaker, m.lastMood, m.lastSide = speaker, mood, side
	m.calls++
}

func TestManager_ShowLines_AppliesPortraitPerLine(t *testing.T) {
	s := &portraitSpeechFake{mockSpeech: mockSpeech{id: "test"}}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	m.ShowLines([]dialogue.DialogueLine{
		{Text: "Hello", Speaker: "master", Mood: "neutral", Side: "right"},
		{Text: "Hi", Speaker: "player", Mood: "angry"},
	}, "bottom", 4)

	if s.calls != 1 {
		t.Fatalf("SetDialoguePortrait calls = %d, want 1 (first line)", s.calls)
	}
	if s.lastSpeaker != "master" || s.lastMood != "neutral" || s.lastSide != "right" {
		t.Errorf("portrait = %q/%q/%q, want master/neutral/right", s.lastSpeaker, s.lastMood, s.lastSide)
	}

	// Advance to line 2: the portrait must follow the line.
	s.spellingComplete = true
	m.waitingForInput = true
	m.InjectConfirm()
	if err := m.Update(); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if s.lastSpeaker != "player" || s.lastMood != "angry" {
		t.Errorf("portrait after advance = %q/%q, want player/angry", s.lastSpeaker, s.lastMood)
	}
}

func TestManager_ShowLines_EmptySpeakerClears(t *testing.T) {
	s := &portraitSpeechFake{mockSpeech: mockSpeech{id: "test"}}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	m.ShowLines([]dialogue.DialogueLine{{Text: "Hello"}}, "bottom", 4)
	if s.lastSpeaker != "" {
		t.Errorf("speaker = %q, want empty (cleared)", s.lastSpeaker)
	}
}

func TestManager_ShowMessages_ClearsPortrait(t *testing.T) {
	s := &portraitSpeechFake{mockSpeech: mockSpeech{id: "test"}}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	m.ShowLines([]dialogue.DialogueLine{{Text: "Hi", Speaker: "master"}}, "bottom", 4)
	m.ShowMessages([]string{"Plain"}, "bottom", 4)
	if s.lastSpeaker != "" {
		t.Errorf("speaker after legacy ShowMessages = %q, want empty", s.lastSpeaker)
	}
}

func TestManager_ShowChoiceWithSpeaker_SpeakerOnly(t *testing.T) {
	s := &portraitSpeechFake{mockSpeech: mockSpeech{id: "test"}}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	m.ShowChoiceWithSpeaker("Pick?", []string{"Yes", "No"}, "bottom", 4, "master", "sad", "right")
	if s.lastSpeaker != "master" || s.lastMood != "sad" || s.lastSide != "right" {
		t.Errorf("choice portrait = %q/%q/%q, want master/sad/right", s.lastSpeaker, s.lastMood, s.lastSide)
	}
}

func TestManager_Stop_ClearsPortrait(t *testing.T) {
	s := &portraitSpeechFake{mockSpeech: mockSpeech{id: "test"}}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	m.ShowLines([]dialogue.DialogueLine{{Text: "Hi", Speaker: "master"}}, "bottom", 4)
	m.Stop()
	if s.lastSpeaker != "" {
		t.Errorf("speaker after Stop = %q, want empty", s.lastSpeaker)
	}
}

func TestManager_PortraitIgnoredWithoutCapability(t *testing.T) {
	s := &mockSpeech{id: "test"}
	m := NewManager(s)
	m.SetActiveSpeech("test")

	// Must not panic when the speech has no portrait support.
	m.ShowLines([]dialogue.DialogueLine{{Text: "Hi", Speaker: "master"}}, "bottom", 4)
	m.Stop()
}

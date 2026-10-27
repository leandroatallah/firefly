package sequences

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
)

func TestInferSpeaker(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"dialogue.master.intro_1", "master"},
		{"dialogue.creed.half", "creed"},
		{"dialogue.drago.intro_3", "drago"},
		{"dialogue.npc.greeting", "npc"},
		{"dialogue.player.intro_1", "player"},
		{"dialogue.room.shop.greeting", "shop"},
		{"Hello", ""},
		{"dialogue.master", ""},
		{"dialogue.room", ""},
		{"other.master.intro_1", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := InferSpeaker(tt.key); got != tt.want {
				t.Errorf("InferSpeaker(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestDialogueCommand_Init_RoutesToShowLinesWithSpeakers(t *testing.T) {
	ctx := setupTestAppContext()
	dm := &mocks.MockDialogueManager{IsSpeakingValue: true}
	ctx.DialogueManager = dm

	cmd := &DialogueCommand{
		Lines:    []string{"dialogue.master.intro_1", "dialogue.player.reply_1"},
		Speakers: []string{"", "player"},
		Moods:    []string{"neutral", "angry"},
		Position: "bottom",
		Speed:    4,
	}
	cmd.Init(ctx)

	if dm.ShowLinesCalls != 1 {
		t.Fatalf("ShowLines called %d times, want 1", dm.ShowLinesCalls)
	}
	if dm.ShowMessagesCalls != 0 {
		t.Fatalf("ShowMessages called %d times, want 0 (portrait path)", dm.ShowMessagesCalls)
	}
	if len(dm.LastDialogueLines) != 2 {
		t.Fatalf("len(LastDialogueLines) = %d, want 2", len(dm.LastDialogueLines))
	}
	// Empty explicit speaker falls back to key inference.
	if got := dm.LastDialogueLines[0].Speaker; got != "master" {
		t.Errorf("line 0 speaker = %q, want %q (inferred)", got, "master")
	}
	if got := dm.LastDialogueLines[1].Speaker; got != "player" {
		t.Errorf("line 1 speaker = %q, want %q (explicit)", got, "player")
	}
	if got := dm.LastDialogueLines[1].Mood; got != "angry" {
		t.Errorf("line 1 mood = %q, want %q", got, "angry")
	}
}

func TestDialogueCommand_Init_LegacyPathWithoutMetadata(t *testing.T) {
	ctx := setupTestAppContext()
	dm := &mocks.MockDialogueManager{IsSpeakingValue: true}
	ctx.DialogueManager = dm

	cmd := &DialogueCommand{Lines: []string{"Hello", "World"}}
	cmd.Init(ctx)

	if dm.ShowMessagesCalls != 1 {
		t.Fatalf("ShowMessages called %d times, want 1 (legacy path)", dm.ShowMessagesCalls)
	}
	if dm.ShowLinesCalls != 0 {
		t.Fatalf("ShowLines called %d times, want 0", dm.ShowLinesCalls)
	}
}

func TestDialogueCommand_ToDialogueLines_ShortArraysDefault(t *testing.T) {
	cmd := &DialogueCommand{
		Lines:    []string{"dialogue.creed.intro_1", "dialogue.creed.intro_2"},
		Speakers: []string{"creed"},
	}
	lines := cmd.toDialogueLines()
	if len(lines) != 2 {
		t.Fatalf("len(lines) = %d, want 2", len(lines))
	}
	if lines[1].Speaker != "creed" {
		t.Errorf("line 1 speaker = %q, want inferred %q", lines[1].Speaker, "creed")
	}
	var _ = lines[0]
}

func TestChoiceCommand_Init_RoutesToSpeakerPath(t *testing.T) {
	ctx := setupTestAppContext()
	dm := &mocks.MockDialogueManager{IsSpeakingValue: true}
	ctx.DialogueManager = dm

	cmd := &ChoiceCommand{
		Message: "dialogue.master.choice_prompt",
		Options: []string{"dialogue.master.choice_fight"},
		Mood:    "neutral",
		Side:    dialogue.PortraitRight,
	}
	cmd.Init(ctx)

	if dm.ShowChoiceWithSpeakerCalls != 1 {
		t.Fatalf("ShowChoiceWithSpeaker called %d times, want 1", dm.ShowChoiceWithSpeakerCalls)
	}
	if dm.ShowChoiceCalls != 0 {
		t.Fatalf("ShowChoice called %d times, want 0", dm.ShowChoiceCalls)
	}
	if dm.LastChoiceSpeaker != "master" {
		t.Errorf("speaker = %q, want inferred %q", dm.LastChoiceSpeaker, "master")
	}
}

func TestChoiceCommand_Init_LegacyPathWithoutSpeaker(t *testing.T) {
	ctx := setupTestAppContext()
	dm := &mocks.MockDialogueManager{IsSpeakingValue: true}
	ctx.DialogueManager = dm

	cmd := &ChoiceCommand{Message: "Pick one", Options: []string{"Yes"}}
	cmd.Init(ctx)

	if dm.ShowChoiceCalls != 1 {
		t.Fatalf("ShowChoice called %d times, want 1 (legacy path)", dm.ShowChoiceCalls)
	}
	if dm.ShowChoiceWithSpeakerCalls != 0 {
		t.Fatalf("ShowChoiceWithSpeaker called %d times, want 0", dm.ShowChoiceWithSpeakerCalls)
	}
}

func TestCommandData_ToCommand_CarriesPortraitFields(t *testing.T) {
	cd := CommandData{
		Type:     "dialogue",
		Lines:    []string{"dialogue.drago.intro_1"},
		Speakers: []string{"drago"},
		Moods:    []string{"angry"},
		Sides:    []string{"right"},
	}
	cmd, ok := cd.ToCommand().(*DialogueCommand)
	if !ok {
		t.Fatalf("ToCommand type = %T, want *DialogueCommand", cd.ToCommand())
	}
	if len(cmd.Speakers) != 1 || cmd.Speakers[0] != "drago" {
		t.Errorf("Speakers = %v, want [drago]", cmd.Speakers)
	}
	if len(cmd.Moods) != 1 || cmd.Moods[0] != "angry" {
		t.Errorf("Moods = %v, want [angry]", cmd.Moods)
	}
	if len(cmd.Sides) != 1 || cmd.Sides[0] != "right" {
		t.Errorf("Sides = %v, want [right]", cmd.Sides)
	}

	choice := CommandData{Type: "choice", Message: "m", Speaker: "master", Mood: "sad", Side: "right"}
	ccmd, ok := choice.ToCommand().(*ChoiceCommand)
	if !ok {
		t.Fatalf("ToCommand type = %T, want *ChoiceCommand", choice.ToCommand())
	}
	if ccmd.Speaker != "master" || ccmd.Mood != "sad" || ccmd.Side != "right" {
		t.Errorf("choice portrait fields = %q/%q/%q, want master/sad/right", ccmd.Speaker, ccmd.Mood, ccmd.Side)
	}
}

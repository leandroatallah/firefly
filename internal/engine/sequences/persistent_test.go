package sequences

import (
	"testing"
	"testing/fstest"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	contractseq "github.com/boilerplate/ebiten-template/internal/engine/contracts/sequences"
	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
)

func TestSequence_KeepBubbleOpen_JSON(t *testing.T) {
	tests := []struct {
		name string
		json string
		want bool
	}{
		{
			name: "enabled",
			json: `{"commands": [{"command": "delay", "frames": 1}], "keep_bubble_open": true}`,
			want: true,
		},
		{
			name: "absent defaults to false",
			json: `{"commands": [{"command": "delay", "frames": 1}]}`,
			want: false,
		},
		{
			name: "explicit false",
			json: `{"commands": [{"command": "delay", "frames": 1}], "keep_bubble_open": false}`,
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{"seq.json": &fstest.MapFile{Data: []byte(tt.json)}}
			seq, err := NewSequenceFromFS(fsys, "seq.json")
			if err != nil {
				t.Fatalf("NewSequenceFromFS: %v", err)
			}
			if seq.KeepBubbleOpen != tt.want {
				t.Errorf("KeepBubbleOpen = %v, want %v", seq.KeepBubbleOpen, tt.want)
			}
		})
	}
}

func newKeepBubbleSequence() *Sequence {
	return &Sequence{
		commands:           []contractseq.Command{&DelayCommand{Frames: 1}},
		blockSequenceFlags: []bool{true},
		KeepBubbleOpen:     true,
		interruptible:      true,
		Path:               "test-keep-bubble",
	}
}

// Play enables the hold up front; running to completion drops it again.
func TestPlayer_KeepBubbleOpen_SetsAndClearsFlag(t *testing.T) {
	dm := &mocks.MockDialogueManager{}
	ctx := &app.AppContext{DialogueManager: dm}
	p := NewSequencePlayer(ctx)

	p.Play(newKeepBubbleSequence())

	if dm.SetPersistentBubbleCalls != 1 || !dm.PersistentBubble {
		t.Fatalf("expected persistent hold enabled on Play, calls=%d value=%v",
			dm.SetPersistentBubbleCalls, dm.PersistentBubble)
	}

	p.Update()
	if p.IsPlaying() {
		t.Fatal("expected sequence to finish after its single delay command")
	}
	if dm.PersistentBubble {
		t.Fatal("expected persistent hold dropped after sequence end")
	}
	if dm.SetPersistentBubbleCalls != 2 {
		t.Fatalf("expected hold disabled on end, calls=%d", dm.SetPersistentBubbleCalls)
	}
}

// Sequences without the flag never touch the hold (default behavior).
func TestPlayer_KeepBubbleOpen_DefaultOff(t *testing.T) {
	dm := &mocks.MockDialogueManager{}
	ctx := &app.AppContext{DialogueManager: dm}
	p := NewSequencePlayer(ctx)

	seq := &Sequence{
		commands:           []contractseq.Command{&DelayCommand{Frames: 1}},
		blockSequenceFlags: []bool{true},
		interruptible:      true,
		Path:               "test-default",
	}
	p.Play(seq)
	p.Update()

	if dm.SetPersistentBubbleCalls != 0 {
		t.Fatalf("expected no persistent-bubble calls for default sequence, got %d",
			dm.SetPersistentBubbleCalls)
	}
}

// Stopping a persistent sequence mid-run drops the hold and cleans dialogue.
func TestPlayer_KeepBubbleOpen_StopClearsHold(t *testing.T) {
	dm := &mocks.MockDialogueManager{}
	ctx := &app.AppContext{DialogueManager: dm}
	p := NewSequencePlayer(ctx)

	seq := newKeepBubbleSequence()
	seq.commands = []contractseq.Command{&DelayCommand{Frames: 100}}
	seq.blockSequenceFlags = []bool{true}
	p.Play(seq)
	p.Stop()

	if dm.PersistentBubble {
		t.Fatal("expected persistent hold dropped after Stop")
	}
	if dm.StopCalls != 1 {
		t.Fatalf("expected dialogue Stop on persistent Stop, got %d", dm.StopCalls)
	}
}

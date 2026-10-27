package sequences

import (
	"testing"
	"testing/fstest"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
	"github.com/hajimehoshi/ebiten/v2"
)

type backdropTestHandle struct{ done bool }

func (h *backdropTestHandle) Done() bool { return h.done }

type backdropTestManager struct {
	added   []dialogue.BackdropPanel
	handle  dialogue.BackdropHandle
	cleared int
}

func (m *backdropTestManager) Add(panel dialogue.BackdropPanel) dialogue.BackdropHandle {
	m.added = append(m.added, panel)
	return m.handle
}
func (m *backdropTestManager) Clear()               { m.cleared++ }
func (m *backdropTestManager) Update()              {}
func (m *backdropTestManager) Draw(_ *ebiten.Image) {}

var _ dialogue.BackdropManager = (*backdropTestManager)(nil)

func TestCommandDataToCommand_BackdropCommands(t *testing.T) {
	tests := []struct {
		name string
		data CommandData
	}{
		{name: "add", data: CommandData{Type: "dialogue_backdrop", ImagePath: "panel.png", Slot: "left", FadeFrames: 3}},
		{name: "clear", data: CommandData{Type: "clear_dialogue_backdrops"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.data.ToCommand()
			switch tt.name {
			case "add":
				actual, ok := got.(*DialogueBackdropCommand)
				if !ok {
					t.Fatalf("ToCommand() type = %T, want *DialogueBackdropCommand", got)
				}
				if actual.ImagePath != tt.data.ImagePath || actual.Slot != tt.data.Slot || actual.FadeFrames != tt.data.FadeFrames {
					t.Fatalf("ToCommand() = %#v, want image/slot/fade from %#v", actual, tt.data)
				}
			case "clear":
				if _, ok := got.(*ClearDialogueBackdropsCommand); !ok {
					t.Fatalf("ToCommand() type = %T, want *ClearDialogueBackdropsCommand", got)
				}
			}
		})
	}
}

func TestDialogueBackdropCommandLifecycle(t *testing.T) {
	manager := &backdropTestManager{handle: &backdropTestHandle{done: false}}
	ctx := &app.AppContext{DialogueBackdrop: manager}
	cmd := &DialogueBackdropCommand{ImagePath: "panel.png", Slot: "unknown", FadeFrames: 2}

	if !cmd.Update() {
		t.Fatal("Update before Init should complete an uninitialized command")
	}
	cmd.Init(ctx)
	if len(manager.added) != 1 {
		t.Fatalf("Add calls = %d, want 1", len(manager.added))
	}
	if manager.added[0].Slot != dialogue.BackdropCenter {
		t.Fatalf("slot = %q, want center", manager.added[0].Slot)
	}
	if cmd.Update() {
		t.Fatal("Update should remain false while the panel is pending")
	}
	manager.handle.(*backdropTestHandle).done = true
	if !cmd.Update() {
		t.Fatal("Update should return true after the panel completes")
	}
}

func TestDialogueBackdropCommand_NilManagerCompletes(t *testing.T) {
	cmd := &DialogueBackdropCommand{ImagePath: "missing.png"}
	cmd.Init(&app.AppContext{})
	if !cmd.Update() {
		t.Fatal("nil manager should complete as a no-op")
	}
}

func TestClearDialogueBackdropsCommand_ClearsImmediately(t *testing.T) {
	manager := &backdropTestManager{}
	ctx := &app.AppContext{DialogueBackdrop: manager}
	cmd := &ClearDialogueBackdropsCommand{}
	cmd.Init(ctx)
	if manager.cleared != 1 {
		t.Fatalf("Clear calls = %d, want 1", manager.cleared)
	}
	if !cmd.Update() {
		t.Fatal("clear command should complete immediately")
	}
}

func TestSequenceBackdropBlockFlags(t *testing.T) {
	sequence, err := NewSequenceFromFS(fstest.MapFS{
		"sequence.json": &fstest.MapFile{Data: []byte(`{
			"commands": [
				{"command":"dialogue_backdrop", "image":"a.png"},
				{"command":"dialogue_backdrop", "image":"b.png", "block_sequence":false}
			]
		}`)},
	}, "sequence.json")
	if err != nil {
		t.Fatalf("NewSequenceFromFS() error = %v", err)
	}
	if len(sequence.blockSequenceFlags) != 2 || !sequence.blockSequenceFlags[0] || sequence.blockSequenceFlags[1] {
		t.Fatalf("block flags = %#v, want [true false]", sequence.blockSequenceFlags)
	}
	if _, ok := sequence.Commands()[0].(*DialogueBackdropCommand); !ok {
		t.Fatalf("command 0 type = %T, want *DialogueBackdropCommand", sequence.Commands()[0])
	}
}

package sequences

import (
	"encoding/json"
	"image"
	"testing"
	"testing/fstest"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/render/camera"
	"github.com/boilerplate/ebiten-template/internal/engine/scene"
)

// newMasterPanTestCtx wires a scene carrying the given camera so
// CameraPanRightCommand.Init can resolve it via the Camera() interface.
func newMasterPanTestCtx(cam *camera.Controller) *app.AppContext {
	appContext := &app.AppContext{}
	sceneManager := scene.NewSceneManager()
	sceneManager.SetAppContext(appContext)
	appContext.SceneManager = sceneManager
	mockScene := &mockSceneWithCamera{cam: cam}
	mockScene.SetAppContext(appContext)
	appContext.SceneManager.SwitchTo(mockScene)
	return appContext
}

// withMasterPanConfig pins the viewport size for deterministic pan targets and
// restores the previous config afterwards.
func withMasterPanConfig(t *testing.T) {
	t.Helper()
	original := config.Get()
	t.Cleanup(func() { config.Set(original) })
	config.Set(&config.AppConfig{ScreenWidth: 640, ScreenHeight: 540})
}

// newBoundedMasterCamera builds a camera with the SPEC T-C1 geometry:
// bounds=(0,0,960,540), Width=640, center=(320,270).
func newBoundedMasterCamera() *camera.Controller {
	cam := camera.NewController(0, 0)
	cam.SetBounds(&image.Rectangle{Min: image.Pt(0, 0), Max: image.Pt(960, 540)})
	cam.SetCenter(320, 270)
	return cam
}

// T-C1: pan reaches right clamp. Target derives from Bounds at Init:
// targetX = Max.X - Width/2 = 960 - 320 = 640. Y stays frozen.
func TestCameraPanRightCommand_PanReachesRightClamp(t *testing.T) {
	tests := []struct {
		name     string
		duration int
	}{
		{"spec duration", 4},
		{"json duration", 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withMasterPanConfig(t)
			cam := newBoundedMasterCamera()
			ctx := newMasterPanTestCtx(cam)

			cmd := &CameraPanRightCommand{Duration: tt.duration}
			cmd.Init(ctx)

			var done bool
			for i := 0; i < tt.duration; i++ {
				done = cmd.Update()
				if i < tt.duration-1 && done {
					t.Fatalf("Update %d/%d finished early, want completion on final frame", i+1, tt.duration)
				}
			}
			if !done {
				t.Fatalf("Update did not finish after %d frames", tt.duration)
			}
			x, y := cam.GetActualCenter()
			if x != 640 || y != 270 {
				t.Fatalf("center = (%v,%v), want (640,270)", x, y)
			}
		})
	}
}

// T-C2: nil camera/bounds no-op — Init + Update return true without panic.
func TestCameraPanRightCommand_NilCameraAndNilBoundsNoOp(t *testing.T) {
	tests := []struct {
		name       string
		withCam    bool
		withBounds bool
	}{
		{"nil camera", false, false},
		{"nil bounds", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withMasterPanConfig(t)
			var ctx *app.AppContext
			if tt.withCam {
				cam := camera.NewController(0, 0)
				cam.SetCenter(320, 270)
				ctx = newMasterPanTestCtx(cam)
			} else {
				ctx = &app.AppContext{}
				sm := scene.NewSceneManager()
				sm.SetAppContext(ctx)
				ctx.SceneManager = sm
			}

			cmd := &CameraPanRightCommand{Duration: 4}
			cmd.Init(ctx)
			if done := cmd.Update(); !done {
				t.Error("Update with nil camera/bounds should finish immediately")
			}
		})
	}
}

// T-C3: already at right border — completes on schedule, center unchanged.
func TestCameraPanRightCommand_AlreadyAtRightBorder(t *testing.T) {
	withMasterPanConfig(t)
	cam := camera.NewController(0, 0)
	cam.SetBounds(&image.Rectangle{Min: image.Pt(0, 0), Max: image.Pt(960, 540)})
	cam.SetCenter(640, 270)
	ctx := newMasterPanTestCtx(cam)

	cmd := &CameraPanRightCommand{Duration: 4}
	cmd.Init(ctx)

	var done bool
	for i := 0; i < 4; i++ {
		done = cmd.Update()
	}
	if !done {
		t.Fatal("command at target should complete after Duration frames")
	}
	x, y := cam.GetActualCenter()
	if x != 640 || y != 270 {
		t.Fatalf("center = (%v,%v), want (640,270)", x, y)
	}
}

// Duration<=0 pans instantly: a single Update lands on target and finishes.
func TestCameraPanRightCommand_InstantWhenDurationNonPositive(t *testing.T) {
	tests := []struct {
		name     string
		duration int
	}{
		{"zero", 0},
		{"negative", -1},
		{"very negative", -30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withMasterPanConfig(t)
			cam := newBoundedMasterCamera()
			ctx := newMasterPanTestCtx(cam)

			cmd := &CameraPanRightCommand{Duration: tt.duration}
			cmd.Init(ctx)
			if done := cmd.Update(); !done {
				t.Fatalf("Duration=%d should complete instantly", tt.duration)
			}
			x, y := cam.GetActualCenter()
			if x != 640 || y != 270 {
				t.Fatalf("center = (%v,%v), want (640,270)", x, y)
			}
		})
	}
}

// camera_pan_right maps through ToCommand reusing the duration field.
func TestCameraPanRightCommand_ToCommandMapping(t *testing.T) {
	cd := CommandData{Type: "camera_pan_right", Duration: 60}
	cmd := cd.ToCommand()
	pan, ok := cmd.(*CameraPanRightCommand)
	if !ok {
		t.Fatalf("ToCommand type = %T, want *CameraPanRightCommand", cmd)
	}
	if pan.Duration != 60 {
		t.Fatalf("Duration = %d, want 60", pan.Duration)
	}
}

// T-J1: a generic sequence fixture loads to three blocking commands: pan +
// dialogue + choice publishing an application event. The engine test owns its
// fixture so it does not depend on the Karate Boomer asset tree.
func TestSequence_JSONLoadsThreeBlockingCommands(t *testing.T) {
	fixture := map[string]any{
		"commands": []map[string]any{
			{"command": "camera_pan_right", "duration": 60, "block_sequence": true},
			{"command": "dialogue", "lines": []string{"dialogue.master.intro", "dialogue.player.reply"}, "speakers": []string{"master", "player"}, "moods": []string{"neutral", "angry"}},
			{"command": "choice", "message": "dialogue.choice_prompt", "options": []string{"dialogue.choice_yes", "dialogue.choice_no"}, "options_event": "sequence.choice"},
		},
		"block_player_movement": true,
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	fsys := fstest.MapFS{"sequences/generic.json": &fstest.MapFile{Data: data}}
	seq, err := NewSequenceFromFS(fsys, "sequences/generic.json")
	if err != nil {
		t.Fatalf("NewSequenceFromFS(generic.json): %v", err)
	}
	if !seq.BlockPlayerMovement {
		t.Error("BlockPlayerMovement = false, want true")
	}
	cmds := seq.Commands()
	if len(cmds) != 3 {
		t.Fatalf("len(Commands) = %d, want 3 (pan + dialogue + choice)", len(cmds))
	}
	if _, ok := cmds[0].(*CameraPanRightCommand); !ok {
		t.Fatalf("commands[0] type = %T, want *CameraPanRightCommand", cmds[0])
	}
	dialogueCmd, ok := cmds[1].(*DialogueCommand)
	if !ok {
		t.Fatalf("commands[1] type = %T, want *DialogueCommand", cmds[1])
	}
	wantLines := []string{"dialogue.master.intro", "dialogue.player.reply"}
	if len(dialogueCmd.Lines) != len(wantLines) {
		t.Fatalf("dialogue lines = %v, want %v", dialogueCmd.Lines, wantLines)
	}
	for i, want := range wantLines {
		if dialogueCmd.Lines[i] != want {
			t.Fatalf("dialogue lines = %v, want %v", dialogueCmd.Lines, wantLines)
		}
	}
	wantSpeakers := []string{"master", "player"}
	for i, want := range wantSpeakers {
		if dialogueCmd.Speakers[i] != want {
			t.Fatalf("dialogue speakers = %v, want %v", dialogueCmd.Speakers, wantSpeakers)
		}
	}
	wantMoods := []string{"neutral", "angry"}
	for i, want := range wantMoods {
		if dialogueCmd.Moods[i] != want {
			t.Fatalf("dialogue moods = %v, want %v", dialogueCmd.Moods, wantMoods)
		}
	}
	choiceCmd, ok := cmds[2].(*ChoiceCommand)
	if !ok {
		t.Fatalf("commands[2] type = %T, want *ChoiceCommand", cmds[2])
	}
	if choiceCmd.Message != "dialogue.choice_prompt" {
		t.Errorf("choice message = %q, want dialogue.choice_prompt", choiceCmd.Message)
	}
	wantOptions := []string{"dialogue.choice_yes", "dialogue.choice_no"}
	if len(choiceCmd.Options) != len(wantOptions) {
		t.Fatalf("choice options = %v, want %v", choiceCmd.Options, wantOptions)
	}
	for i, want := range wantOptions {
		if choiceCmd.Options[i] != want {
			t.Fatalf("choice options = %v, want %v", choiceCmd.Options, wantOptions)
		}
	}
	if choiceCmd.OptionsEvent != "sequence.choice" {
		t.Errorf("OptionsEvent = %q, want sequence.choice", choiceCmd.OptionsEvent)
	}
}

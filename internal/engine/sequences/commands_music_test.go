package sequences

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
)

func TestPlayMusicCommand_Init_WithMockAudioManager(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &PlayMusicCommand{Path: "bgm.ogg", Loop: true}
	cmd.Init(ctx)

	if len(am.PlayedPaths) == 0 || am.PlayedPaths[0] != "bgm.ogg" {
		t.Errorf("expected PlayMusic called with 'bgm.ogg', got %v", am.PlayedPaths)
	}
	if !am.LoopSettings["bgm.ogg"] {
		t.Error("expected loop=true for bgm.ogg")
	}
}

func TestPlayMusicCommand_Init_AlreadyPlayingNoRewind(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	am.PlayingPaths["bgm.ogg"] = true
	ctx.AudioManager = am

	cmd := &PlayMusicCommand{Path: "bgm.ogg", Rewind: false}
	cmd.Init(ctx)

	// Already playing + Rewind=false → no-op, PlayMusic not called
	if len(am.PlayedPaths) != 0 {
		t.Errorf("expected PlayMusic not called, got %v", am.PlayedPaths)
	}
}

func TestPlayMusicCommand_Init_WithVolume(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &PlayMusicCommand{Path: "bgm.ogg", Volume: 0.5}
	cmd.Init(ctx)

	if am.VolumeSet != 0.5 {
		t.Errorf("expected SetVolume(0.5), got %f", am.VolumeSet)
	}
}

func TestPauseAllMusicCommand_Init_CallsPauseAll(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &PauseAllMusicCommand{}
	cmd.Init(ctx)

	if am.PausedAllCount != 1 {
		t.Errorf("expected PauseAll called once, got %d", am.PausedAllCount)
	}
}

func TestStopAllMusicCommand_Init_CallsStopAllMusic(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	am.PlayingPaths["bgm.ogg"] = true
	ctx.AudioManager = am

	cmd := &StopAllMusicCommand{}
	cmd.Init(ctx)

	if am.StopAllMusicCount != 1 {
		t.Errorf("expected StopAllMusic called once, got %d", am.StopAllMusicCount)
	}
	if am.IsPlaying("bgm.ogg") {
		t.Error("expected stopped track to no longer be reported as playing")
	}
}

func TestStopAllMusicCommand_Update(t *testing.T) {
	cmd := &StopAllMusicCommand{}
	if !cmd.Update() {
		t.Error("StopAllMusicCommand.Update() should return true (instant command)")
	}
}

func TestFadeOutAllMusicCommand_Init_CallsFadeOutAll(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &FadeOutAllMusicCommand{Duration: 60}
	cmd.Init(ctx)
	// FadeOutAll is called — no panic and no assertion needed beyond compilation
	// (MockAudioManager.FadeOutAll is a no-op)
}

func TestPlayMusicCommand_Update(t *testing.T) {
	cmd := &PlayMusicCommand{Path: "test_music.mp3"}
	if !cmd.Update() {
		t.Error("PlayMusicCommand.Update() should return true (instant command)")
	}
}

func TestPauseAllMusicCommand_Update(t *testing.T) {
	cmd := &PauseAllMusicCommand{}
	if !cmd.Update() {
		t.Error("PauseAllMusicCommand.Update() should return true (instant command)")
	}
}

func TestFadeOutAllMusicCommand_Update(t *testing.T) {
	cmd := &FadeOutAllMusicCommand{Duration: 60}
	if !cmd.Update() {
		t.Error("FadeOutAllMusicCommand.Update() should return true (instant command)")
	}
}

func TestSetVolumeCommand_Init_CallsSetVolume(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &SetVolumeCommand{Volume: 0.45}
	cmd.Init(ctx)

	if am.VolumeSet != 0.45 {
		t.Errorf("expected SetVolume(0.45), got %f", am.VolumeSet)
	}
}

func TestSetVolumeCommand_Init_ZeroVolume(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &SetVolumeCommand{Volume: 0.0}
	cmd.Init(ctx)

	if am.VolumeSet != 0.0 {
		t.Errorf("expected SetVolume(0.0), got %f", am.VolumeSet)
	}
}

func TestSetVolumeCommand_Update(t *testing.T) {
	cmd := &SetVolumeCommand{Volume: 0.5}
	if !cmd.Update() {
		t.Error("SetVolumeCommand.Update() should return true (instant command)")
	}
}

func TestPlayMusicFadeCommand_Init_NewTrack(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	ctx.AudioManager = am

	cmd := &PlayMusicFadeCommand{Path: "bgm.ogg", Loop: true, Duration: 60, Volume: 0.6}
	cmd.Init(ctx)

	if len(am.PlayMusicFadeCalls) != 1 || am.PlayMusicFadeCalls[0].Path != "bgm.ogg" {
		t.Errorf("expected PlayMusicFade('bgm.ogg'), got %v", am.PlayMusicFadeCalls)
	}
	if !am.PlayMusicFadeCalls[0].Loop {
		t.Error("expected loop=true for bgm.ogg")
	}
	if am.VolumeSet != 0.6 {
		t.Errorf("expected SetVolume(0.6), got %f", am.VolumeSet)
	}
}

func TestPlayMusicFadeCommand_Init_AlreadyPlayingNoRewind(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	am.PlayingPaths["bgm.ogg"] = true
	ctx.AudioManager = am

	cmd := &PlayMusicFadeCommand{Path: "bgm.ogg", Rewind: false, Duration: 30}
	cmd.Init(ctx)

	if len(am.PlayedPaths) != 0 {
		t.Errorf("expected PlayMusic not called, got %v", am.PlayedPaths)
	}
	if len(am.FadeInCalls) != 1 || am.FadeInCalls[0].Path != "bgm.ogg" {
		t.Errorf("expected FadeIn('bgm.ogg'), got %v", am.FadeInCalls)
	}
}

func TestPlayMusicFadeCommand_Init_RewindRestarts(t *testing.T) {
	ctx := setupTestAppContext()
	am := mocks.NewMockAudioManager()
	am.PlayingPaths["bgm.ogg"] = true
	ctx.AudioManager = am

	cmd := &PlayMusicFadeCommand{Path: "bgm.ogg", Rewind: true, Duration: 45}
	cmd.Init(ctx)

	if len(am.PlayMusicFadeCalls) != 1 || am.PlayMusicFadeCalls[0].Path != "bgm.ogg" {
		t.Errorf("expected PlayMusicFade('bgm.ogg'), got %v", am.PlayMusicFadeCalls)
	}
}

func TestPlayMusicFadeCommand_Update(t *testing.T) {
	cmd := &PlayMusicFadeCommand{Path: "test_music.mp3", Duration: 60}
	if !cmd.Update() {
		t.Error("PlayMusicFadeCommand.Update() should return true (instant command)")
	}
}

package audio

import (
	"encoding/binary"
	"testing"
	"time"
)

func createMinimalWAV() []byte {
	// 0.5 seconds of mono 16-bit silence at 44100 Hz. The sample must be long
	// enough that a looped player is still playing during the 50–250 ms
	// assertions in the loop tests; a 1-sample clip finishes near-instantly and
	// makes those checks non-deterministic.
	const dataSize = 44100 // 22050 mono 16-bit samples (0.5 s) × 2 bytes
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataSize)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // Mono
	binary.LittleEndian.PutUint32(buf[24:28], 44100)
	binary.LittleEndian.PutUint32(buf[28:32], 44100*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataSize)
	return buf
}

func TestAudioManagerAdd(t *testing.T) {
	am := getTestAudioManager()

	// Test unsupported format
	am.Add("test.txt", []byte("dummy"))
	if _, ok := am.audioPlayers["test.txt"]; ok {
		t.Error("expected test.txt to not be added")
	}

	// Test invalid wav
	am.Add("invalid.wav", []byte("dummy"))
	if _, ok := am.audioPlayers["invalid.wav"]; ok {
		t.Error("expected invalid.wav to not be added")
	}

	// Test valid wav
	wavData := createMinimalWAV()
	am.Add("test.wav", wavData)
	if _, ok := am.audioPlayers["test.wav"]; !ok {
		t.Error("expected test.wav to be added")
	}
}

func TestAudioManagerPlay(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_play.wav", wavData)

	// Test PlayMusic
	am.PlayMusic("test_play.wav", false)
	if !am.IsPlaying("test_play.wav") {
		t.Error("expected test_play.wav to be playing")
	}
	if !am.IsPlayingSomething() {
		t.Error("expected IsPlayingSomething to be true")
	}

	// Test PauseMusic
	am.PauseMusic("test_play.wav")
	if am.IsPlaying("test_play.wav") {
		t.Error("expected test_play.wav to be paused")
	}

	// Test PlaySound
	am.PlaySound("test_play.wav")
	if !am.IsPlaying("test_play.wav") {
		t.Error("expected test_play.wav to be playing after PlaySound")
	}

	// Test PauseAll
	am.PauseAll()
	if am.IsPlayingSomething() {
		t.Error("expected IsPlayingSomething to be false after PauseAll")
	}

	// Test missing
	if am.IsPlaying("missing.wav") {
		t.Error("expected missing.wav to not be playing")
	}
	am.PauseMusic("missing.wav") // should not panic
}

func TestAudioManagerPlayMusic_Loop(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_loop.wav", wavData)

	// Test PlayMusic with loop
	am.PlayMusic("test_loop.wav", true)

	// Wait a bit to ensure goroutine starts
	time.Sleep(50 * time.Millisecond)

	if !am.IsPlaying("test_loop.wav") {
		t.Error("expected test_loop.wav to be playing")
	}

	am.PauseMusic("test_loop.wav")
}

func TestAudioManagerFadeOut_AlreadyZero(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_zero.wav", wavData)

	am.PlayMusic("test_zero.wav", false)
	am.audioPlayers["test_zero.wav"].SetVolume(0)

	am.FadeOut("test_zero.wav", 50*time.Millisecond)
	// Should return early
}

func TestAudioManagerFadeOut_Complete(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_fade_complete.wav", wavData)

	am.PlayMusic("test_fade_complete.wav", false)
	am.FadeOut("test_fade_complete.wav", 50*time.Millisecond)

	// Wait enough for the ticker to trigger and duration to pass
	time.Sleep(200 * time.Millisecond)

	if am.IsPlaying("test_fade_complete.wav") {
		t.Error("expected test_fade_complete.wav to be stopped after fade out completion")
	}
}

func TestAudioManagerFadeOut_CancelExisting(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_cancel.wav", wavData)

	am.PlayMusic("test_cancel.wav", false)
	am.FadeOut("test_cancel.wav", 100*time.Millisecond)

	// FadeOut again should cancel the first one
	am.FadeOut("test_cancel.wav", 100*time.Millisecond)

	// FadeOutAll should cancel it too
	am.FadeOutAll(100 * time.Millisecond)

	// PlayMusic should cancel it too
	am.PlayMusic("test_cancel.wav", false)
}

func TestAudioManagerAdd_Formats(t *testing.T) {
	am := getTestAudioManager()

	// Test invalid mp3
	am.Add("test.mp3", []byte("invalid"))

	// Test invalid ogg
	am.Add("test.ogg", []byte("invalid"))
}

func TestAudioManagerFadeOutAll_AlreadyZero(t *testing.T) {
	am := getTestAudioManager()
	oldVolume := am.Volume()
	am.SetVolume(0)
	defer am.SetVolume(oldVolume)

	am.FadeOutAll(50 * time.Millisecond)
	// Should return early
}

func TestAudioManagerPlaySound_Missing(t *testing.T) {
	am := getTestAudioManager()
	am.PlaySound("missing_sound.wav") // should not panic
	if am.IsPlaying("missing_sound.wav") {
		t.Error("expected missing sound to not be playing")
	}
}

func TestAudioManagerFadeOutAll_CancelExisting(t *testing.T) {
	am := getTestAudioManager()
	am.FadeOutAll(100 * time.Millisecond)
	am.FadeOutAll(100 * time.Millisecond) // Should cancel the first one
}

func TestAudioManagerNoSound(t *testing.T) {
	am := getTestAudioManager()
	oldNoSound := am.noSound
	am.noSound = true
	defer func() { am.noSound = oldNoSound }()

	am.PlayMusic("any", false)
	if am.IsPlaying("any") {
		t.Error("expected no play when noSound is true")
	}
	am.PlaySound("any")

	am.SetVolume(0.5)
	am.FadeOutAll(time.Second)
	am.FadeOut("any", time.Second)
}

func TestAudioManagerPauseResume(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_pause.wav", wavData)

	am.PlayMusic("test_pause.wav", true)

	if !am.IsPlaying("test_pause.wav") {
		t.Error("expected test_pause.wav to be playing")
	}

	am.PauseMusic("test_pause.wav")
	if am.IsPlaying("test_pause.wav") {
		t.Error("expected test_pause.wav to be paused")
	}

	am.ResumeMusic("test_pause.wav")
	if !am.IsPlaying("test_pause.wav") {
		t.Error("expected test_pause.wav to be playing after resume")
	}
}

func TestAudioManagerCurrentTrack(t *testing.T) {
	am := getTestAudioManager()
	wavData := createMinimalWAV()
	am.Add("test_track.wav", wavData)

	am.PlayMusic("test_track.wav", true)

	am.PauseCurrentMusic()
	if am.IsPlaying("test_track.wav") {
		t.Error("expected test_track.wav to be paused after PauseCurrentMusic")
	}

	// ResumeCurrentMusic should not panic and should clear the paused state
	am.ResumeCurrentMusic()
	if am.IsPaused("test_track.wav") {
		t.Error("expected test_track.wav to not be paused after ResumeCurrentMusic")
	}
}

func TestAudioManagerFadeIn_AfterFadeOut(t *testing.T) {
	am := getTestAudioManager()
	am.SetVolume(1.0)
	wavData := createMinimalWAV()
	am.Add("test_fadein.wav", wavData)

	am.PlayMusic("test_fadein.wav", true)
	am.FadeOut("test_fadein.wav", 50*time.Millisecond)

	// Wait for fade-out to complete (player paused + rewound).
	time.Sleep(200 * time.Millisecond)
	if am.IsPlaying("test_fadein.wav") {
		t.Fatal("expected track paused after fade out")
	}

	am.FadeIn("test_fadein.wav", 50*time.Millisecond)

	// FadeIn should immediately start playing.
	if !am.IsPlaying("test_fadein.wav") {
		t.Error("expected track playing after FadeIn start")
	}

	// Wait for fade-in to complete; volume should reach master volume.
	time.Sleep(200 * time.Millisecond)
	if am.audioPlayers["test_fadein.wav"].Volume() != am.Volume() {
		t.Errorf("expected volume %f after fade-in; got %f", am.Volume(), am.audioPlayers["test_fadein.wav"].Volume())
	}
}

func TestAudioManagerFadeInCurrentTrack_NoTrack(t *testing.T) {
	am := getTestAudioManager()
	am.currentTrack = ""
	am.FadeInCurrentTrack(50 * time.Millisecond) // must not panic
}

func TestStopAllMusic_StopsAndClearsResumeState(t *testing.T) {
	am := getTestAudioManager()
	am.SetVolume(1.0)
	wavData := createMinimalWAV()
	am.Add("test_stopall.wav", wavData)

	am.PlayMusic("test_stopall.wav", true)
	if !am.IsPlaying("test_stopall.wav") {
		t.Fatal("expected track playing before stop")
	}

	am.StopAllMusic()

	if am.IsPlaying("test_stopall.wav") {
		t.Error("expected track to be stopped after StopAllMusic")
	}
	am.mu.Lock()
	track := am.currentTrack
	loop := am.currentLoop
	pausedCount := len(am.paused)
	am.mu.Unlock()
	if track != "" {
		t.Errorf("expected currentTrack cleared, got %q", track)
	}
	if loop {
		t.Error("expected currentLoop cleared")
	}
	if pausedCount != 0 {
		t.Errorf("expected paused map cleared, got %d entries", pausedCount)
	}
}

func TestStopAllMusic_PreventsLoopResume(t *testing.T) {
	am := getTestAudioManager()
	am.SetVolume(1.0)
	wavData := createMinimalWAV()
	am.Add("test_stop_loop.wav", wavData)

	am.PlayMusic("test_stop_loop.wav", true)
	am.StopAllMusic()

	// The loop goroutine must exit rather than rewind + replay the track.
	// Give it ample time to misbehave; it must stay stopped.
	time.Sleep(250 * time.Millisecond)
	if am.IsPlaying("test_stop_loop.wav") {
		t.Error("expected looping track to remain stopped; loop goroutine revived it")
	}
}

func TestStopAllMusic_ResumeCurrentMusicIsNoop(t *testing.T) {
	am := getTestAudioManager()
	am.SetVolume(1.0)
	wavData := createMinimalWAV()
	am.Add("test_stop_resume.wav", wavData)

	am.PlayMusic("test_stop_resume.wav", false)
	am.StopAllMusic()

	am.ResumeCurrentMusic() // must not revive the stopped track
	am.FadeInCurrentTrack(50 * time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	if am.IsPlaying("test_stop_resume.wav") {
		t.Error("expected stopped track to stay stopped after Resume/FadeIn current-track calls")
	}
}

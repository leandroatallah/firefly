package audio

import "testing"

func TestAudioManager_PlayMusicLoopAdvancesGeneration(t *testing.T) {
	am := getTestAudioManager()
	am.Add("loop-generation.wav", createMinimalWAV())

	am.PlayMusic("loop-generation.wav", true)
	am.mu.Lock()
	first := am.loopGeneration["loop-generation.wav"]
	am.mu.Unlock()

	am.PlayMusic("loop-generation.wav", true)
	am.mu.Lock()
	second := am.loopGeneration["loop-generation.wav"]
	am.mu.Unlock()

	if second <= first {
		t.Fatalf("loop generation = %d after restart, want greater than %d", second, first)
	}
	am.StopAllMusic()
}

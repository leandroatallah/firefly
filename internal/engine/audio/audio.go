package audio

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

const (
	sampleRate = 44100
)

// Manager defines the interface for audio management.
type Manager interface {
	PlayMusic(name string, loop bool)
	PlaySound(name string)
	PlaySoundAtVolume(name string, volume float64)
	IsPlaying(name string) bool
	IsPaused(name string) bool
	SetVolume(volume float64)
	// Volume returns the current master volume (0.0 to 1.0).
	Volume() float64
	PauseAll()
	PauseCurrentMusic()
	ResumeCurrentMusic()
	FadeOutAll(duration time.Duration)
	FadeOutCurrentTrack(duration time.Duration)
	FadeIn(name string, duration time.Duration)
	FadeInCurrentTrack(duration time.Duration)
	PlayMusicFade(name string, loop bool, duration time.Duration)
	Stop(path string)
	StopAll()
	// StopAllMusic stops every track and clears resume state so no source
	// (loop goroutine, ResumeCurrentMusic, FadeInCurrentTrack) can revive a
	// stopped track. A track can only be heard again via an explicit
	// PlayMusic / PlayMusicFade / FadeIn.
	StopAllMusic()
}

type AudioItem struct {
	name string
	data []byte
}

func (a *AudioItem) Name() string {
	return a.name
}
func (a *AudioItem) Data() []byte {
	return a.data
}

type AudioManager struct {
	audioContext   *audio.Context
	audioPlayers   map[string]*audio.Player
	volume         float64
	noSound        bool
	fadeCancel     map[string]context.CancelFunc
	paused         map[string]bool
	currentTrack   string
	currentLoop    bool
	loopGeneration map[string]uint64

	// mu guards the concurrent fields above (fadeCancel, paused, audioPlayers,
	// currentTrack, currentLoop). Background fade / loop goroutines read these
	// maps while public methods mutate them, so every access takes the lock.
	// Player methods (Play/Pause/Rewind/SetVolume/IsPlaying/Volume) are
	// goroutine-safe and are called OUTSIDE the lock to avoid holding it
	// during long audio operations.
	mu sync.Mutex
}

func NewAudioManager() *AudioManager {
	initialVolume := 1.0
	noSound := config.Get().NoSound
	if noSound {
		initialVolume = 0.0
	}
	return &AudioManager{
		audioContext:   audio.NewContext(sampleRate),
		audioPlayers:   make(map[string]*audio.Player),
		volume:         initialVolume,
		noSound:        noSound,
		fadeCancel:     make(map[string]context.CancelFunc),
		paused:         make(map[string]bool),
		loopGeneration: make(map[string]uint64),
	}
}

func (am *AudioManager) Load(path string) (*AudioItem, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}
	bs := make([]byte, stat.Size())
	_, err = io.ReadFull(f, bs)
	if err != nil {
		return nil, err
	}

	return &AudioItem{path, bs}, nil
}

func (am *AudioManager) LoadFromFS(fs fs.FS, path string) (*AudioItem, error) {
	f, err := fs.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}
	bs := make([]byte, stat.Size())
	_, err = io.ReadFull(f, bs)
	if err != nil {
		return nil, err
	}

	return &AudioItem{path, bs}, nil
}

func (am *AudioManager) Add(name string, data []byte) {
	var s io.ReadSeeker
	var err error

	switch {
	case strings.HasSuffix(name, ".mp3"):
		s, err = mp3.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
		if err != nil {
			log.Printf("failed to decode mp3 file: %v", err)
			return
		}
	case strings.HasSuffix(name, ".ogg"):
		s, err = vorbis.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
		if err != nil {
			log.Printf("failed to decode ogg file: %v", err)
			return
		}
	case strings.HasSuffix(name, ".wav"):
		s, err = wav.DecodeWithSampleRate(sampleRate, bytes.NewReader(data))
		if err != nil {
			log.Printf("failed to decode wav file: %v", err)
			return
		}
	default:
		log.Printf("unsupported audio format: %s", name)
		return
	}

	p, err := am.audioContext.NewPlayer(s)
	if err != nil {
		log.Printf("failed to create audio player: %v", err)
		return
	}
	am.mu.Lock()
	am.audioPlayers[name] = p
	am.mu.Unlock()
}

func (am *AudioManager) PlayMusic(name string, loop bool) {
	if am.noSound {
		return
	}

	am.mu.Lock()
	if cancel, ok := am.fadeCancel[name]; ok {
		cancel()
		delete(am.fadeCancel, name)
	}
	if cancel, ok := am.fadeCancel["_all"]; ok {
		cancel()
		delete(am.fadeCancel, "_all")
	}

	player, ok := am.audioPlayers[name]
	if !ok {
		am.mu.Unlock()
		log.Printf("audio player not found: %s", name)
		return
	}

	delete(am.paused, name)
	am.loopGeneration[name]++
	am.currentTrack = name
	am.currentLoop = loop
	vol := am.volume
	am.mu.Unlock()

	player.SetVolume(vol)
	player.Rewind()
	player.Play()

	if loop {
		am.startLoopGoroutine(name)
	}
}

// PlayMusicFade plays background music with a fade-in effect from silence.
// The track is started at volume 0 and ramped up to the master volume over duration.
func (am *AudioManager) PlayMusicFade(name string, loop bool, duration time.Duration) {
	if am.noSound {
		return
	}

	am.mu.Lock()
	if cancel, ok := am.fadeCancel[name]; ok {
		cancel()
		delete(am.fadeCancel, name)
	}
	if cancel, ok := am.fadeCancel["_all"]; ok {
		cancel()
		delete(am.fadeCancel, "_all")
	}

	player, ok := am.audioPlayers[name]
	if !ok {
		am.mu.Unlock()
		log.Printf("audio player not found: %s", name)
		return
	}

	delete(am.paused, name)
	am.currentTrack = name
	am.currentLoop = loop
	am.mu.Unlock()

	player.Rewind()
	player.SetVolume(0)
	player.Play()

	am.FadeIn(name, duration)
}

// startLoopGoroutine launches a background goroutine that rewinds and replays
// the named track when it finishes. The goroutine exits when a fade is started
// for this track (via fadeCancel[name]) or the "_all" key, or when the track
// is paused and then a fade cancels it.
func (am *AudioManager) startLoopGoroutine(name string) {
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	am.loopGeneration[name]++
	token := am.loopGeneration[name]
	am.mu.Unlock()
	if !ok {
		return
	}
	go func() {
		for {
			am.mu.Lock()
			current := am.loopGeneration[name] == token
			am.mu.Unlock()
			if !current {
				return
			}
			for player.IsPlaying() {
				time.Sleep(100 * time.Millisecond)
				am.mu.Lock()
				stop := am.loopGeneration[name] != token || am.fadeCancel[name] != nil || am.fadeCancel["_all"] != nil
				am.mu.Unlock()
				if stop {
					return
				}
			}
			am.mu.Lock()
			paused := am.paused[name]
			am.mu.Unlock()
			if paused {
				for {
					time.Sleep(100 * time.Millisecond)
					am.mu.Lock()
					if am.loopGeneration[name] != token || am.fadeCancel[name] != nil {
						delete(am.paused, name)
						am.mu.Unlock()
						return
					}
					stillPaused := am.paused[name]
					am.mu.Unlock()
					if !stillPaused {
						break
					}
				}
				player.Play()
				continue
			}
			// A stop (StopAllMusic) or fade leaves a sentinel under "_all" or this
			// track's key; if present, exit instead of reviving the track.
			am.mu.Lock()
			stop := am.loopGeneration[name] != token || am.fadeCancel["_all"] != nil || am.fadeCancel[name] != nil
			am.mu.Unlock()
			if stop {
				return
			}
			player.Rewind()
			player.Play()
		}
	}()
}

func (am *AudioManager) PauseMusic(name string) {
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	if !ok {
		am.mu.Unlock()
		log.Printf("audio player not found: %s", name)
		return
	}
	am.paused[name] = true
	am.mu.Unlock()
	player.Pause()
}

func (am *AudioManager) ResumeMusic(name string) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	if !ok {
		am.mu.Unlock()
		log.Printf("audio player not found: %s", name)
		return
	}
	delete(am.paused, name)
	vol := am.volume
	am.mu.Unlock()
	player.SetVolume(vol)
	player.Play()
}

// PauseCurrentMusic pauses the currently playing music track.
func (am *AudioManager) PauseCurrentMusic() {
	am.mu.Lock()
	track := am.currentTrack
	am.mu.Unlock()
	if track == "" {
		return
	}
	am.PauseMusic(track)
}

// ResumeCurrentMusic resumes the currently paused music track.
func (am *AudioManager) ResumeCurrentMusic() {
	am.mu.Lock()
	track := am.currentTrack
	am.mu.Unlock()
	if track == "" {
		return
	}
	am.ResumeMusic(track)
}

// FadeOutCurrentTrack fades out the currently playing music track.
func (am *AudioManager) FadeOutCurrentTrack(duration time.Duration) {
	am.mu.Lock()
	track := am.currentTrack
	am.mu.Unlock()
	if track == "" {
		return
	}
	am.FadeOut(track, duration)
}

// FadeIn ramps the volume of the named track from its current level up to the
// master volume. If the player is paused (e.g. after a FadeOut), it is
// unpaused from volume 0 and ramped up. When the fade completes, the loop
// goroutine is restarted if the current track was originally looping.
func (am *AudioManager) FadeIn(name string, duration time.Duration) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	if !ok {
		am.mu.Unlock()
		log.Printf("audio player not found: %s", name)
		return
	}

	if cancel, ok := am.fadeCancel[name]; ok {
		cancel()
		delete(am.fadeCancel, name)
	}
	if cancel, ok := am.fadeCancel["_all"]; ok {
		cancel()
		delete(am.fadeCancel, "_all")
	}

	am.currentTrack = name
	delete(am.paused, name)
	targetVolume := am.volume
	am.mu.Unlock()

	initialVolume := player.Volume()

	if !player.IsPlaying() {
		initialVolume = 0
		player.SetVolume(0)
		player.Play()
	}

	if initialVolume >= targetVolume || duration <= 0 {
		player.SetVolume(targetVolume)
		am.mu.Lock()
		restart := am.currentLoop && name == am.currentTrack
		am.mu.Unlock()
		if restart {
			am.startLoopGoroutine(name)
		}
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	am.mu.Lock()
	am.fadeCancel[name] = cancel
	am.mu.Unlock()

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		startTime := time.Now()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				elapsed := time.Since(startTime)
				if elapsed >= duration {
					player.SetVolume(targetVolume)
					am.mu.Lock()
					delete(am.fadeCancel, name)
					restart := am.currentLoop && name == am.currentTrack
					am.mu.Unlock()
					if restart {
						am.startLoopGoroutine(name)
					}
					return
				}

				progress := float64(elapsed) / float64(duration)
				newVolume := initialVolume + (targetVolume-initialVolume)*progress
				if newVolume > targetVolume {
					newVolume = targetVolume
				}
				player.SetVolume(newVolume)
			}
		}
	}()
}

// FadeInCurrentTrack fades in the currently playing music track.
func (am *AudioManager) FadeInCurrentTrack(duration time.Duration) {
	am.mu.Lock()
	track := am.currentTrack
	am.mu.Unlock()
	if track == "" {
		return
	}
	am.FadeIn(track, duration)
}

func (am *AudioManager) PlaySound(name string) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	vol := am.volume
	am.mu.Unlock()
	if !ok {
		log.Printf("audio player not found: %s", name)
		return
	}
	player.SetVolume(vol)
	// Always rewind to ensure sound can replay from the beginning
	player.Rewind()
	player.Play()
}

// PlaySoundAtVolume plays a sound effect at a specific volume (0.0 to 1.0).
func (am *AudioManager) PlaySoundAtVolume(name string, volume float64) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	am.mu.Unlock()
	if !ok {
		log.Printf("audio player not found: %s", name)
		return
	}
	player.SetVolume(volume)
	// Always rewind to ensure sound can replay from the beginning
	player.Rewind()
	player.Play()
}

func (am *AudioManager) SetVolume(volume float64) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	am.volume = volume
	players := make([]*audio.Player, 0, len(am.audioPlayers))
	for _, player := range am.audioPlayers {
		players = append(players, player)
	}
	am.mu.Unlock()
	for _, player := range players {
		player.SetVolume(volume)
	}
}

func (am *AudioManager) Volume() float64 {
	am.mu.Lock()
	defer am.mu.Unlock()
	return am.volume
}

func (am *AudioManager) PauseAll() {
	am.mu.Lock()
	players := make([]*audio.Player, 0, len(am.audioPlayers))
	for _, p := range am.audioPlayers {
		players = append(players, p)
	}
	am.mu.Unlock()
	for _, p := range players {
		p.Pause()
	}
}

func (am *AudioManager) FadeOutAll(duration time.Duration) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	currentVolume := am.volume
	if currentVolume == 0 {
		am.mu.Unlock()
		return
	}

	if am.fadeCancel["_all"] != nil {
		am.fadeCancel["_all"]()
	}

	ctx, cancel := context.WithCancel(context.Background())
	am.fadeCancel["_all"] = cancel
	players := make([]*audio.Player, 0, len(am.audioPlayers))
	for _, p := range am.audioPlayers {
		players = append(players, p)
	}
	am.mu.Unlock()

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		startTime := time.Now()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				elapsed := time.Since(startTime)
				if elapsed >= duration {
					for _, p := range players {
						p.SetVolume(currentVolume)
						p.Rewind()
						p.Pause()
					}
					am.mu.Lock()
					delete(am.fadeCancel, "_all")
					am.mu.Unlock()
					return
				}

				progress := float64(elapsed) / float64(duration)
				newVolume := currentVolume * (1 - progress)
				if newVolume < 0 {
					newVolume = 0
				}
				for _, p := range players {
					p.SetVolume(newVolume)
				}
			}
		}
	}()
}

func (am *AudioManager) FadeOut(name string, duration time.Duration) {
	if am.noSound {
		return
	}
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	if !ok {
		am.mu.Unlock()
		log.Printf("audio player not found: %s", name)
		return
	}

	initialVolume := player.Volume()
	if initialVolume == 0 {
		am.mu.Unlock()
		return
	}

	if cancel, ok := am.fadeCancel[name]; ok {
		cancel()
		delete(am.fadeCancel, name)
	}
	if cancel, ok := am.fadeCancel["_all"]; ok {
		cancel()
		delete(am.fadeCancel, "_all")
	}

	ctx, cancel := context.WithCancel(context.Background())
	am.fadeCancel[name] = cancel
	masterVolume := am.volume
	am.mu.Unlock()

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		startTime := time.Now()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				elapsed := time.Since(startTime)
				if elapsed >= duration {
					player.SetVolume(masterVolume)
					player.Rewind()
					player.Pause()
					am.mu.Lock()
					delete(am.fadeCancel, name)
					am.mu.Unlock()
					return
				}

				progress := float64(elapsed) / float64(duration)
				newVolume := initialVolume * (1 - progress)
				if newVolume < 0 {
					newVolume = 0
				}
				player.SetVolume(newVolume)
			}
		}
	}()
}

func (am *AudioManager) Stop(name string) {
	am.mu.Lock()
	player, ok := am.audioPlayers[name]
	if ok {
		am.loopGeneration[name]++
	}
	am.mu.Unlock()
	if !ok {
		return
	}
	player.Pause()
	player.Rewind()
}

func (am *AudioManager) StopAll() {
	am.mu.Lock()
	for name := range am.audioPlayers {
		am.loopGeneration[name]++
	}
	players := make([]*audio.Player, 0, len(am.audioPlayers))
	for _, p := range am.audioPlayers {
		players = append(players, p)
	}
	am.mu.Unlock()
	for _, p := range players {
		p.Pause()
		p.Rewind()
	}
}

// StopAllMusic stops every track and clears all resume state so no source can
// revive a stopped track until it is explicitly played again.
//
// It cancels every active fade goroutine, pauses + rewinds all players, drops
// per-track paused flags, and clears the current track. A sentinel cancel is
// planted under the shared "_all" key so any live loop goroutine exits instead
// of rewinding + replaying its watched track; PlayMusic / PlayMusicFade /
// FadeIn delete that sentinel before (re)starting, so an explicit play still
// works after a stop.
func (am *AudioManager) StopAllMusic() {
	am.mu.Lock()
	// Cancel every active fade goroutine so it stops touching players.
	for key, cancel := range am.fadeCancel {
		cancel()
		delete(am.fadeCancel, key)
	}

	// Sentinel marker: a no-op cancel keeps the "_all" entry present so live
	// loop goroutines see it and exit instead of reviving their track. The
	// play paths delete this entry before (re)starting, so an explicit play
	// still works after a stop.
	if am.fadeCancel == nil {
		am.fadeCancel = make(map[string]context.CancelFunc)
	}
	am.fadeCancel["_all"] = func() {}

	players := make([]*audio.Player, 0, len(am.audioPlayers))
	for _, p := range am.audioPlayers {
		players = append(players, p)
	}

	// Drop paused flags so ResumeMusic's branch and the loop goroutine's
	// paused-wait branch both treat every track as not-paused.
	for k := range am.paused {
		delete(am.paused, k)
	}
	for k := range am.audioPlayers {
		am.loopGeneration[k]++
	}

	// Clear the current track so ResumeCurrentMusic / FadeInCurrentTrack become
	// no-ops until a new track is explicitly started.
	am.currentTrack = ""
	am.currentLoop = false
	am.mu.Unlock()

	for _, p := range players {
		p.Pause()
		p.Rewind()
	}
}

func (am *AudioManager) IsPlayingSomething() bool {
	am.mu.Lock()
	players := make([]*audio.Player, 0, len(am.audioPlayers))
	for _, player := range am.audioPlayers {
		players = append(players, player)
	}
	am.mu.Unlock()
	for _, player := range players {
		if player.IsPlaying() {
			return true
		}
	}
	return false
}

func (am *AudioManager) IsPlaying(name string) bool {
	am.mu.Lock()
	audio, ok := am.audioPlayers[name]
	am.mu.Unlock()
	if !ok {
		return false
	}
	return audio.IsPlaying()
}

func (am *AudioManager) IsPaused(name string) bool {
	am.mu.Lock()
	defer am.mu.Unlock()
	return am.paused[name]
}

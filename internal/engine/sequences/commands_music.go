package sequences

import (
	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/utils/timing"
)

// PlayMusicCommand plays background music.
// If music is already playing and Rewind=false, does nothing (continues from current position).
// If Rewind=true, restarts music from the beginning.
type PlayMusicCommand struct {
	Path   string  `json:"path"`
	Rewind bool    `json:"rewind"`
	Volume float64 `json:"volume"`
	Loop   bool    `json:"loop"`
}

func (c *PlayMusicCommand) Init(appContext any) {
	am := appContext.(*app.AppContext).AudioManager

	// If already playing and not rewinding, do nothing
	if !c.Rewind && am.IsPlaying(c.Path) {
		return
	}

	if c.Volume > 0 {
		am.SetVolume(c.Volume)
	}
	am.PlayMusic(c.Path, c.Loop)
}

func (c *PlayMusicCommand) Update() bool {
	return true // instant command
}

// PlayMusicFadeCommand plays background music with a fade-in effect.
// If music is already playing and Rewind=false, only the fade-in is triggered.
type PlayMusicFadeCommand struct {
	Path     string  `json:"path"`
	Rewind   bool    `json:"rewind"`
	Volume   float64 `json:"volume"`
	Loop     bool    `json:"loop"`
	Duration int     `json:"duration"`
}

func (c *PlayMusicFadeCommand) Init(appContext any) {
	am := appContext.(*app.AppContext).AudioManager

	if !c.Rewind && am.IsPlaying(c.Path) {
		am.FadeIn(c.Path, timing.ToDuration(c.Duration))
		return
	}

	if c.Volume > 0 {
		am.SetVolume(c.Volume)
	}
	am.PlayMusicFade(c.Path, c.Loop, timing.ToDuration(c.Duration))
}

func (c *PlayMusicFadeCommand) Update() bool {
	return true // instant command
}

// PauseAllMusicCommand pauses all currently playing music.
// Useful for dramatic moments or transitions.
type PauseAllMusicCommand struct{}

func (c *PauseAllMusicCommand) Init(appContext any) {
	appContext.(*app.AppContext).AudioManager.PauseAll()
}

func (c *PauseAllMusicCommand) Update() bool {
	return true // instant command
}

// StopAllMusicCommand stops all currently playing music and clears resume
// state so no source (loop goroutine, ResumeCurrentMusic, FadeInCurrentTrack)
// can revive the stopped tracks until they are explicitly played again. Use
// this instead of PauseAllMusicCommand when the music must not be resumable.
type StopAllMusicCommand struct{}

func (c *StopAllMusicCommand) Init(appContext any) {
	appContext.(*app.AppContext).AudioManager.StopAllMusic()
}

func (c *StopAllMusicCommand) Update() bool {
	return true // instant command
}

type FadeOutAllMusicCommand struct {
	Duration int
}

func (c *FadeOutAllMusicCommand) Init(appContext any) {
	appContext.(*app.AppContext).AudioManager.FadeOutAll(timing.ToDuration(c.Duration))
}

func (c *FadeOutAllMusicCommand) Update() bool {
	return true
}

// SetVolumeCommand sets the global audio volume.
// Volume is a float64 typically in the range [0.0, 1.0].
type SetVolumeCommand struct {
	Volume float64 `json:"volume"`
}

func (c *SetVolumeCommand) Init(appContext any) {
	appContext.(*app.AppContext).AudioManager.SetVolume(c.Volume)
}

func (c *SetVolumeCommand) Update() bool {
	return true // instant command
}

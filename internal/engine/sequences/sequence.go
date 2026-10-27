package sequences

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/sequences"
)

type Sequence struct {
	commands            []sequences.Command
	BlockPlayerMovement bool
	// KeepBubbleOpen holds the dialogue bubble open for the whole sequence:
	// it opens at sequence start and stays (empty while no dialogue is
	// active) until the sequence ends. Opt-in, off by default.
	KeepBubbleOpen     bool
	interruptible      bool
	oneTime            bool
	Path               string
	blockSequenceFlags []bool
}

func (s *Sequence) Commands() []sequences.Command {
	return s.commands
}

// Interruptible returns whether this sequence can be interrupted by other sequences.
func (s *Sequence) Interruptible() bool {
	return s.interruptible
}

// OneTime returns whether this sequence can only be played once.
func (s *Sequence) OneTime() bool {
	return s.oneTime
}

// GetPath returns the path of this sequence.
func (s *Sequence) GetPath() string {
	return s.Path
}

// CommandData is a wrapper used for parsing commands from JSON.
// It holds the data for all possible command types.
type CommandData struct {
	Type string `json:"command"`

	// Fields for "dialogue"
	Lines               []string `json:"lines,omitempty"`
	Speakers            []string `json:"speakers,omitempty"`
	Moods               []string `json:"moods,omitempty"`
	Sides               []string `json:"sides,omitempty"`
	Position            string   `json:"position,omitempty"`
	SpeechSpeed         int      `json:"speech_speed,omitempty"`
	SpeechID            string   `json:"speech_id,omitempty"`
	SpeechAudio         []string `json:"speech_audio,omitempty"`
	EnableSpeechSkip    *bool    `json:"enable_speech_skip,omitempty"`
	EnablePlayerAdvance *bool    `json:"enable_player_advance,omitempty"`
	Accumulative        *bool    `json:"accumulative,omitempty"`
	HideIndicator       *bool    `json:"hide_indicator,omitempty"`

	// Fields for "choice"
	Message      string   `json:"message,omitempty"`
	Options      []string `json:"options,omitempty"`
	OptionsEvent string   `json:"options_event,omitempty"`
	Speaker      string   `json:"speaker,omitempty"`
	Mood         string   `json:"mood,omitempty"`
	Side         string   `json:"side,omitempty"`

	// Fields for "delay" and dialogue backdrop fades
	Frames     int    `json:"frames,omitempty"`
	ImagePath  string `json:"image,omitempty"`
	Slot       string `json:"slot,omitempty"`
	FadeFrames int    `json:"fade_frames,omitempty"`

	// Fields for "move_actor"
	TargetID string  `json:"target_id,omitempty"`
	EndX     float64 `json:"end_x,omitempty"`
	Speed    float64 `json:"speed,omitempty"`

	// Fields for "follow_player" / "follow_actor"
	StayOnPlatform bool   `json:"stay_on_platform,omitempty"`
	SubjectID      string `json:"subject_id,omitempty"`

	// Per-command control over whether this command blocks the sequence timeline.
	// If omitted, commands are treated as blocking (current default behavior).
	BlockSequence *bool `json:"block_sequence,omitempty"`

	// Fields for "event"
	EventType string                 `json:"event_type,omitempty"`
	Payload   map[string]interface{} `json:"payload,omitempty"`

	// Fields for "camera_zoom"
	Zoom        float64 `json:"zoom,omitempty"`
	Duration    int     `json:"duration,omitempty"`
	Delay       int     `json:"delay,omitempty"`
	OutDuration int     `json:"out_duration,omitempty"`

	// Fields for "camera_move"
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Smooth bool    `json:"smooth,omitempty"`

	// Fields for "camera_reset"
	DefaultZoom float64 `json:"default_zoom,omitempty"`

	// Fields for "call_sequence" and "play_music"
	Path string `json:"path,omitempty"`

	// Fields for "play_music"
	MusicRewind bool    `json:"rewind,omitempty"`
	Volume      float64 `json:"volume,omitempty"`
	Loop        bool    `json:"loop,omitempty"`

	// Fields for "spawn_text"
	Text     string `json:"text,omitempty"`
	TextType string `json:"type,omitempty"` // For spawn_text: "overhead" or "screen"

	// Fields for "set_player_state"
	State string `json:"state,omitempty"`

	// Fields for "camera_shake"
	Trauma float64 `json:"trauma,omitempty"`

	// Fields for "vignette_radius"
	InitialRadius float64 `json:"initial_radius,omitempty"`
	FinalRadius   float64 `json:"final_radius,omitempty"`

	// Fields for vfx
	Color color.RGBA `json:"color,omitempty"`
}

// SequenceData is a wrapper used for parsing a full sequence from JSON.
type SequenceData struct {
	Commands            []CommandData `json:"commands"`
	BlockPlayerMovement bool          `json:"block_player_movement,omitempty"`
	KeepBubbleOpen      bool          `json:"keep_bubble_open,omitempty"`
	Interruptible       *bool         `json:"interruptible,omitempty"`
	OneTime             *bool         `json:"one_time,omitempty"`
}

// ToCommand converts the generic CommandData into a specific Command implementation.
func (cd *CommandData) ToCommand() sequences.Command {
	switch cd.Type {
	case "dialogue":
		speed := cd.SpeechSpeed
		if speed == 0 && cd.Speed > 0 {
			speed = int(cd.Speed)
		}
		return &DialogueCommand{Lines: cd.Lines, Speakers: cd.Speakers, Moods: cd.Moods, Sides: cd.Sides, Position: cd.Position, Speed: speed, SpeechID: cd.SpeechID, SpeechAudio: cd.SpeechAudio, EnableSpeechSkip: cd.EnableSpeechSkip, EnablePlayerAdvance: cd.EnablePlayerAdvance, Accumulative: cd.Accumulative, HideIndicator: cd.HideIndicator}
	case "choice":
		speed := cd.SpeechSpeed
		if speed == 0 && cd.Speed > 0 {
			speed = int(cd.Speed)
		}
		return &ChoiceCommand{Message: cd.Message, Options: cd.Options, Position: cd.Position, Speed: speed, OptionsEvent: cd.OptionsEvent, SpeechID: cd.SpeechID, Speaker: cd.Speaker, Mood: cd.Mood, Side: cd.Side}
	case "dialogue_reset":
		return &DialogueResetCommand{}
	case "dialogue_backdrop":
		return &DialogueBackdropCommand{ImagePath: cd.ImagePath, Slot: cd.Slot, FadeFrames: cd.FadeFrames}
	case "clear_dialogue_backdrops":
		return &ClearDialogueBackdropsCommand{}
	case "delay":
		return &DelayCommand{Frames: cd.Frames}
	case "fade_out":
		return &FadeOutCommand{Frames: cd.Frames, Color: cd.Color}
	case "fade_in":
		return &FadeInCommand{Frames: cd.Frames, Color: cd.Color}
	case "solid_color":
		return &SolidColorCommand{Frames: cd.Frames, Color: cd.Color}
	case "move_actor":
		return &MoveActorCommand{
			TargetID: cd.TargetID,
			EndX:     cd.EndX,
			Speed:    cd.Speed,
		}
	case "set_speed":
		return &SetSpeedCommand{TargetID: cd.TargetID, Speed: cd.Speed}
	case "follow_player":
		return &FollowPlayerCommand{
			TargetID:       cd.TargetID,
			StayOnPlatform: cd.StayOnPlatform,
		}
	case "follow_actor":
		return &FollowActorCommand{
			TargetID:       cd.TargetID,
			SubjectID:      cd.SubjectID,
			StayOnPlatform: cd.StayOnPlatform,
		}
	case "stop_following":
		return &StopFollowingCommand{
			TargetID: cd.TargetID,
		}
	case "remove_actor":
		return &RemoveActorCommand{
			TargetID: cd.TargetID,
		}
	case "event":
		return &EventCommand{
			EventType: cd.EventType,
			Payload:   cd.Payload,
		}
	case "camera_zoom":
		return &CameraZoomCommand{
			Zoom:        cd.Zoom,
			Duration:    cd.Duration,
			Delay:       cd.Delay,
			OutDuration: cd.OutDuration,
			TargetID:    cd.TargetID,
		}
	case "camera_move":
		return &CameraMoveCommand{
			X:        cd.X,
			Y:        cd.Y,
			Duration: cd.Duration,
			Smooth:   cd.Smooth,
		}
	case "camera_reset":
		return &CameraResetCommand{
			DefaultZoom: cd.DefaultZoom,
			Duration:    cd.Duration,
		}
	case "camera_set_target":
		return &CameraSetTargetCommand{
			TargetID: cd.TargetID,
			Duration: cd.Duration,
		}
	case "camera_pan_right":
		return &CameraPanRightCommand{
			Duration: cd.Duration,
		}
	case "camera_shake":
		return &CameraShakeCommand{
			Trauma: cd.Trauma,
		}
	case "vignette_radius":
		return &VignetteRadiusCommand{
			InitialRadius: cd.InitialRadius,
			FinalRadius:   cd.FinalRadius,
			Duration:      cd.Duration,
		}
	case "quake":
		return &QuakeCommand{
			Trauma:   cd.Trauma,
			Duration: cd.Duration,
		}
	case "call_sequence":
		return &CallSequenceCommand{
			Path: cd.Path,
		}
	case "play_music":
		return &PlayMusicCommand{
			Path:   cd.Path,
			Rewind: cd.MusicRewind,
			Volume: cd.Volume,
			Loop:   cd.Loop,
		}
	case "play_music_fade_in":
		return &PlayMusicFadeCommand{
			Path:     cd.Path,
			Rewind:   cd.MusicRewind,
			Volume:   cd.Volume,
			Loop:     cd.Loop,
			Duration: cd.Duration,
		}
	case "pause_all_music":
		return &PauseAllMusicCommand{}
	case "stop_all_music":
		return &StopAllMusicCommand{}
	case "fadeout_all_music":
		return &FadeOutAllMusicCommand{
			Duration: cd.Duration,
		}
	case "set_volume":
		return &SetVolumeCommand{
			Volume: cd.Volume,
		}
	case "spawn_text":
		return &SpawnTextCommand{
			TargetID: cd.TargetID,
			Text:     cd.Text,
			Duration: cd.Duration,
			Type:     cd.TextType,
			X:        cd.X,
			Y:        cd.Y,
		}
	case "set_player_state":
		return &SetPlayerStateCommand{State: cd.State}
	}
	return nil
}

// InferSpeaker derives the speaking character from a dialogue i18n key of
// the form "dialogue.<speaker>.<line>" (e.g. "dialogue.master.intro_1" ->
// "master"). Namespaced keys like "dialogue.room.shop.greeting" resolve to
// the segment after the namespace ("shop"). Anything else yields "" (no
// portrait), keeping unprefixed or free-text lines on the legacy path.
func InferSpeaker(key string) string {
	seg := strings.Split(key, ".")
	if len(seg) < 3 || seg[0] != "dialogue" {
		return ""
	}
	if seg[1] == "room" {
		if len(seg) < 4 {
			return ""
		}
		return seg[2]
	}
	if seg[1] == "opening" {
		// The opening encounter groups its localized lines under one story
		// namespace, so the namespace itself is not the portrait speaker.
		line := seg[len(seg)-1]
		switch {
		case strings.HasPrefix(line, "intro_1"), strings.HasPrefix(line, "intro_3"),
			strings.HasPrefix(line, "player_"), strings.HasPrefix(line, "defeat_2"):
			return "belmont"
		case strings.HasPrefix(line, "intro_2"), strings.HasPrefix(line, "intro_4"),
			strings.HasPrefix(line, "enemy_"), strings.HasPrefix(line, "defeat_1"),
			strings.HasPrefix(line, "defeat_3"):
			return "dirty_fighter"
		}
		return ""
	}
	return seg[1]
}

// NewSequenceFromJSON loads a sequence from an absolute file path on the OS filesystem.
func NewSequenceFromJSON(filePath string) (*Sequence, error) {
	dir, file := filepath.Split(filePath)
	return NewSequenceFromFS(os.DirFS(dir), file, filePath)
}

// NewSequenceFromFS loads a sequence from a file within an fs.FS.
func NewSequenceFromFS(fsys fs.FS, filePath string, fullPath ...string) (*Sequence, error) {
	if fsys == nil {
		return &Sequence{}, fmt.Errorf("NewSequenceFromFS: nil fs.FS for path %q", filePath)
	}
	data, err := fs.ReadFile(fsys, filePath)
	if err != nil {
		return &Sequence{}, err
	}

	var sequenceData SequenceData
	if err := json.Unmarshal(data, &sequenceData); err != nil {
		return &Sequence{}, err
	}

	var commands []sequences.Command
	var flags []bool
	for _, cd := range sequenceData.Commands {
		cmd := cd.ToCommand()
		if cmd != nil {
			commands = append(commands, cmd)
			block := true
			if cd.BlockSequence != nil {
				block = *cd.BlockSequence
			}
			flags = append(flags, block)
		}
	}

	// Default values for optional fields
	interruptible := true
	if sequenceData.Interruptible != nil {
		interruptible = *sequenceData.Interruptible
	}
	oneTime := false
	if sequenceData.OneTime != nil {
		oneTime = *sequenceData.OneTime
	}

	// Use the full path if provided (for os-based callers), otherwise use filePath
	storedPath := filePath
	if len(fullPath) > 0 {
		storedPath = fullPath[0]
	}

	return &Sequence{
		commands:            commands,
		BlockPlayerMovement: sequenceData.BlockPlayerMovement,
		KeepBubbleOpen:      sequenceData.KeepBubbleOpen,
		interruptible:       interruptible,
		oneTime:             oneTime,
		Path:                storedPath,
		blockSequenceFlags:  flags,
	}, nil
}

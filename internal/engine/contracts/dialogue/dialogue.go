package dialogue

import (
	"github.com/boilerplate/ebiten-template/internal/engine/audio"
	"github.com/boilerplate/ebiten-template/internal/engine/event"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/speech"
	"github.com/hajimehoshi/ebiten/v2"
)

// Manager is the engine-facing contract for a dialogue orchestrator.
// Concrete implementation lives in internal/kit/ui/speech.
type Manager interface {
	// Lifecycle / per-frame
	Update() error
	Draw(screen *ebiten.Image)
	IsSpeaking() bool
	// Stop immediately ends any active dialogue and clears queued speech audio.
	Stop()

	// Speech registry
	AddSpeech(s speech.Speech)
	SetSpeech(id string)
	SetActiveSpeech(id string)
	GetActiveSpeech() speech.Speech

	// Audio wiring
	SetAudioManager(m *audio.AudioManager)
	SetTypingSound(path string)
	SetTypingSounds(paths []string)
	SetSpeechAudioQueue(paths []string)
	ClearSpeechAudioQueue()
	SetDefaultSpeechAudio(paths []string)
	ApplyDefaultSpeechAudio(lineCount int)

	// Behaviour flags
	SetSpeechSkipEnabled(enabled bool)
	SetPlayerAdvanceEnabled(enabled bool)

	// SetPersistentBubble keeps the active speech visible for the whole
	// sequence when enabled: dialogue end leaves an empty box open instead
	// of hiding it, and Draw renders the empty box while idle. Disabled by
	// default; disabling while idle hides the held-open box.
	SetPersistentBubble(enabled bool)

	// Display
	ShowMessages(lines []string, position string, speed int)

	// Display with per-line portrait metadata. Implementations that drive a
	// portrait-capable speech push each line's Speaker/Mood/Side to it as
	// lines advance; lines without metadata render like ShowMessages.
	ShowLines(lines []DialogueLine, position string, speed int)

	// Multi-choice dialogue
	// ShowChoice displays a message with selectable options; navigation and
	// confirmation are handled by the manager's Update loop. SelectedOption
	// returns the index the player confirmed (-1 until a selection is made).
	// SetEventManager wires the event bus used to publish the selection
	// outcome (see kit/ui/speech.Manager.SetOptionsEvent).
	ShowChoice(message string, options []string, position string, speed int)
	// ShowChoiceWithSpeaker is ShowChoice plus the portrait metadata of the
	// choice message's speaker (portrait shows the speaker only; options
	// never carry portraits).
	ShowChoiceWithSpeaker(message string, options []string, position string, speed int, speaker, mood, side string)
	SelectedOption() int
	SetEventManager(m *event.Manager)
}

const (
	BubbleSpeechID = "bubble"
	StorySpeechID  = "story"
)

// PortraitSides name the horizontal slot a portrait occupies inside the
// dialogue box. Empty string means "decided by the game layer" (the engine
// stays side-agnostic).
const (
	PortraitLeft  = "left"
	PortraitRight = "right"
)

// DialogueLine is one dialogue message plus optional portrait metadata.
// Speaker names the speaking character (e.g. "player", "master"); Mood
// selects the portrait variation (e.g. "neutral", "angry"); Side pins the
// portrait slot ("left"/"right", "" = game default). All three are optional:
// an empty line renders exactly like the legacy plain-text path.
type DialogueLine struct {
	Text    string
	Speaker string
	Mood    string
	Side    string
}

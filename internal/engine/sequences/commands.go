package sequences

import (
	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/event"
)

// EventCommand publishes an event to the global event manager.
type EventCommand struct {
	EventType string
	Payload   map[string]interface{}

	eventManager *event.Manager
}

func (c *EventCommand) Init(appContext any) {
	c.eventManager = appContext.(*app.AppContext).EventManager
	if c.eventManager != nil {
		evt := event.GenericEvent{
			EventType: c.EventType,
			Payload:   c.Payload,
		}
		c.eventManager.Publish(evt)
	}
}

func (c *EventCommand) Update() bool {
	return true
}

// DialogueCommand displays one or more lines of text and waits for player input.
type DialogueCommand struct {
	Lines               []string
	Speakers            []string
	Moods               []string
	Sides               []string
	Position            string
	Speed               int
	SpeechID            string
	SpeechAudio         []string
	EnableSpeechSkip    *bool
	EnablePlayerAdvance *bool
	Accumulative        *bool
	HideIndicator       *bool
	dialogueManager     dialogue.Manager
}

// toDialogueLines pairs each message with its optional portrait metadata.
// Explicit Speakers/Moods/Sides entries win; a blank speaker falls back to
// InferSpeaker on the message key; short arrays default to "".
func (c *DialogueCommand) toDialogueLines() []dialogue.DialogueLine {
	out := make([]dialogue.DialogueLine, 0, len(c.Lines))
	for i, text := range c.Lines {
		var speaker, mood, side string
		if i < len(c.Speakers) {
			speaker = c.Speakers[i]
		}
		if speaker == "" {
			speaker = InferSpeaker(text)
		}
		if i < len(c.Moods) {
			mood = c.Moods[i]
		}
		if i < len(c.Sides) {
			side = c.Sides[i]
		}
		out = append(out, dialogue.DialogueLine{Text: text, Speaker: speaker, Mood: mood, Side: side})
	}
	return out
}

// hasPortraits reports whether any line carries portrait metadata, i.e.
// whether the command must take the ShowLines path instead of the legacy
// ShowMessages path.
func (c *DialogueCommand) hasPortraits(lines []dialogue.DialogueLine) bool {
	for _, l := range lines {
		if l.Speaker != "" || l.Mood != "" || l.Side != "" {
			return true
		}
	}
	return false
}

func (c *DialogueCommand) Init(appContext any) {
	// SkipSequences hides dialogue lines without touching the
	// dialogue manager, so no bubble opens and no input is required.
	if config.Get().SkipSequences {
		return
	}
	ctx := appContext.(*app.AppContext)
	c.dialogueManager = ctx.DialogueManager
	speechID := c.SpeechID
	if speechID == "" {
		speechID = dialogue.BubbleSpeechID
	}
	c.dialogueManager.SetActiveSpeech(speechID)

	s := c.dialogueManager.GetActiveSpeech()

	skipEnabled := c.EnableSpeechSkip != nil && *c.EnableSpeechSkip
	c.dialogueManager.SetSpeechSkipEnabled(skipEnabled)
	playerAdvance := c.EnablePlayerAdvance == nil || *c.EnablePlayerAdvance
	c.dialogueManager.SetPlayerAdvanceEnabled(playerAdvance)
	if len(c.SpeechAudio) > 0 {
		c.dialogueManager.SetSpeechAudioQueue(c.SpeechAudio)
	} else {
		c.dialogueManager.ApplyDefaultSpeechAudio(len(c.Lines))
	}

	if c.Accumulative != nil {
		s.SetAccumulative(*c.Accumulative)
	}

	if c.HideIndicator != nil && *c.HideIndicator {
		s.SetIndicator(nil)
	}

	if lines := c.toDialogueLines(); c.hasPortraits(lines) {
		c.dialogueManager.ShowLines(lines, c.Position, c.Speed)
	} else {
		c.dialogueManager.ShowMessages(c.Lines, c.Position, c.Speed)
	}
}

func (c *DialogueCommand) Update() bool {
	// Skipped dialogues complete on the first tick.
	if config.Get().SkipSequences {
		return true
	}
	// The command is done when the dialogue manager is no longer speaking.
	return !c.dialogueManager.IsSpeaking()
}

// ChoiceCommand displays a message with selectable options and waits until the
// player confirms a choice. The selected index is published on the configured
// options event (payload keys: "index" int, "option" string) so downstream
// sequence logic can react to the player's decision.
type ChoiceCommand struct {
	Message      string
	Options      []string
	Position     string
	Speed        int
	SpeechID     string
	OptionsEvent string
	Speaker      string
	Mood         string
	Side         string

	dialogueManager dialogue.Manager
}

func (c *ChoiceCommand) Init(appContext any) {
	// SkipSequences auto-resolves the choice with the first option so
	// downstream options-event logic proceeds without player input.
	// Payload keys mirror the dialogue manager's confirmChoice event.
	if config.Get().SkipSequences {
		if c.OptionsEvent != "" {
			if ctx, ok := appContext.(*app.AppContext); ok && ctx != nil && ctx.EventManager != nil {
				option := ""
				if len(c.Options) > 0 {
					option = c.Options[0]
				}
				ctx.EventManager.Publish(event.GenericEvent{
					EventType: c.OptionsEvent,
					Payload:   map[string]interface{}{"index": 0, "option": option},
				})
			}
		}
		return
	}
	ctx := appContext.(*app.AppContext)
	c.dialogueManager = ctx.DialogueManager
	speechID := c.SpeechID
	if speechID == "" {
		speechID = dialogue.BubbleSpeechID
	}
	c.dialogueManager.SetActiveSpeech(speechID)

	if em := ctx.EventManager; em != nil {
		c.dialogueManager.SetEventManager(em)
	}
	if c.OptionsEvent != "" {
		if kitManager, ok := c.dialogueManager.(interface{ SetOptionsEvent(string) }); ok {
			kitManager.SetOptionsEvent(c.OptionsEvent)
		}
	}

	speaker := c.Speaker
	if speaker == "" {
		speaker = InferSpeaker(c.Message)
	}
	if speaker != "" || c.Mood != "" || c.Side != "" {
		c.dialogueManager.ShowChoiceWithSpeaker(c.Message, c.Options, c.Position, c.Speed, speaker, c.Mood, c.Side)
	} else {
		c.dialogueManager.ShowChoice(c.Message, c.Options, c.Position, c.Speed)
	}
}

func (c *ChoiceCommand) Update() bool {
	// Skipped choices resolve on the first tick.
	if config.Get().SkipSequences {
		return true
	}
	// Done once the manager stops speaking, i.e. the player confirmed a choice.
	return !c.dialogueManager.IsSpeaking()
}

type DialogueResetCommand struct {
}

func (c *DialogueResetCommand) Init(appContext any) {
	ctx := appContext.(*app.AppContext)
	if ctx.DialogueBackdrop != nil {
		ctx.DialogueBackdrop.Clear()
	}
	ctx.DialogueManager.ClearSpeechAudioQueue()
	ctx.DialogueManager.Stop()
}

func (c *DialogueResetCommand) Update() bool {
	return true
}

// DelayCommand waits for a specified number of frames.
type DelayCommand struct {
	Frames int
	timer  int
}

func (c *DelayCommand) Init(appContext any) {
	c.timer = 0
}

func (c *DelayCommand) Update() bool {
	// Skipped sequences ignore delays.
	if config.Get().SkipSequences {
		return true
	}
	c.timer++
	return c.timer >= c.Frames
}

package speech

import (
	"strings"

	"github.com/boilerplate/ebiten-template/internal/engine/audio"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/event"
	"github.com/boilerplate/ebiten-template/internal/engine/input"
	enginespeech "github.com/boilerplate/ebiten-template/internal/engine/ui/speech"
	"github.com/hajimehoshi/ebiten/v2"
)

// Compile-time assertion that Manager satisfies the engine-facing contract.
var _ dialogue.Manager = (*Manager)(nil)

// ID constant aliases so callers that import kit/ui/speech keep working.
const (
	BubbleSpeechID = dialogue.BubbleSpeechID
	StorySpeechID  = dialogue.StorySpeechID
)

// Manager handles the display of dialogue and speech bubbles.
type Manager struct {
	speeches        map[string]enginespeech.Speech
	activeSpeech    string
	isSpeaking      bool
	currentText     string
	lines           []string
	currentLine     int
	waitingForInput bool

	config                *config.AppConfig
	audioManager          *audio.AudioManager
	typingSounds          []string
	typingSoundIndex      int
	typingSoundLastCount  int
	typingSoundCooldown   int
	speechAudioByLine     []string
	speechAudioPlayingKey string
	defaultSpeechAudio    []string
	defaultSpeechIndex    int
	dialogueSkipEnabled   bool
	playerAdvanceEnabled  bool
	persistentBubble      bool
	prevConfirm           bool
	externalConfirm       bool

	// Multi-choice state. options is non-empty while a ShowChoice prompt is
	// active; selectedIndex mirrors the highlighted option (kept in sync with
	// the active speech so the view layer renders the highlight);
	// confirmedOption is the index the player finalized (-1 until then);
	// optionsEvent/eventManager drive event publishing on selection.
	options         []string
	selectedIndex   int
	confirmedOption int
	optionsEvent    string
	eventManager    *event.Manager
	prevUp          bool
	prevDown        bool

	// Per-line portrait metadata parallel to lines (empty entries = no
	// portrait). choicePortrait carries the speaker of an open choice
	// prompt (choices show the speaker's portrait only).
	portraitLines  []dialogue.DialogueLine
	choicePortrait *dialogue.DialogueLine
}

// portraitSpeech is the optional view capability a Speech may expose to
// render per-line portraits. Speeches without it (e.g. story text) simply
// ignore portrait metadata. An empty speaker clears any shown portrait.
type portraitSpeech interface {
	SetDialoguePortrait(speaker, mood, side string)
}

type typingSoundPolicy interface {
	TypingSoundEnabled() bool
}

// NewManager creates a new dialogue manager.
func NewManager(s ...enginespeech.Speech) *Manager {
	m := &Manager{
		speeches:             make(map[string]enginespeech.Speech),
		config:               config.Get(),
		playerAdvanceEnabled: true,
		// Skip-typing is on by default so any dialogue driven through the
		// manager (gameplay bubbles, result lines) reveals the full text when
		// the action button is pressed mid-typewriter. Sequence commands
		// override it explicitly per dialogue via EnableSpeechSkip.
		dialogueSkipEnabled: true,
	}
	for _, s := range s {
		m.AddSpeech(s)
	}
	m.confirmedOption = -1
	return m
}

func (m *Manager) AddSpeech(s enginespeech.Speech) {
	m.speeches[s.ID()] = s
}

func (m *Manager) SetSpeech(id string) {
	if _, ok := m.speeches[id]; ok {
		m.activeSpeech = id
	}
}

func (m *Manager) GetActiveSpeech() enginespeech.Speech {
	return m.speeches[m.activeSpeech]
}

func (m *Manager) SetActiveSpeech(id string) {
	m.SetSpeech(id)
}

func (m *Manager) SetAudioManager(manager *audio.AudioManager) {
	m.audioManager = manager
}

func (m *Manager) SetTypingSound(path string) {
	if path == "" {
		m.typingSounds = nil
		m.typingSoundIndex = 0
		return
	}
	m.typingSounds = []string{path}
	m.typingSoundIndex = 0
}

func (m *Manager) SetTypingSounds(paths []string) {
	m.typingSounds = append([]string{}, paths...)
	m.typingSoundIndex = 0
}

func (m *Manager) SetSpeechAudioQueue(paths []string) {
	m.speechAudioByLine = append([]string{}, paths...)
	m.speechAudioPlayingKey = ""
}

func (m *Manager) ClearSpeechAudioQueue() {
	m.speechAudioByLine = nil
	m.speechAudioPlayingKey = ""
}

func (m *Manager) SetDefaultSpeechAudio(paths []string) {
	m.defaultSpeechAudio = append([]string{}, paths...)
	m.defaultSpeechIndex = 0
}

func (m *Manager) ApplyDefaultSpeechAudio(lineCount int) {
	if len(m.defaultSpeechAudio) == 0 || lineCount <= 0 {
		m.ClearSpeechAudioQueue()
		return
	}
	queue := make([]string, 0, lineCount)
	for i := 0; i < lineCount; i++ {
		queue = append(queue, m.defaultSpeechAudio[m.defaultSpeechIndex])
		m.defaultSpeechIndex = (m.defaultSpeechIndex + 1) % len(m.defaultSpeechAudio)
	}
	m.SetSpeechAudioQueue(queue)
}

func (m *Manager) SetSpeechSkipEnabled(enabled bool) {
	m.dialogueSkipEnabled = enabled
}

func (m *Manager) SetPlayerAdvanceEnabled(enabled bool) {
	m.playerAdvanceEnabled = enabled
}

// SetPersistentBubble keeps the active speech visible across dialogues.
// Enabling while idle opens the empty box at once; dialogue end then leaves
// the empty box open instead of hiding it. Disabling while idle hides the
// held-open box. No-op on a nil active speech besides storing the flag.
func (m *Manager) SetPersistentBubble(enabled bool) {
	m.persistentBubble = enabled
	s := m.GetActiveSpeech()
	if s == nil || m.isSpeaking {
		return
	}
	if enabled {
		m.clearPortrait()
		s.Show()
		return
	}
	s.Hide()
	m.clearPortrait()
}

// InjectConfirm queues a single Confirm press edge, consumed by the next
// Update. Callers use it to advance dialogue with a source other than the
// keyboard (e.g. clicking the speech bubble).
func (m *Manager) InjectConfirm() {
	m.externalConfirm = true
}

func (m *Manager) consumeExternalConfirm() bool {
	if m.externalConfirm {
		m.externalConfirm = false
		return true
	}
	return false
}

// ShowMessages displays a list of messages.
func (m *Manager) ShowMessages(lines []string, position string, speed int) {
	if len(lines) == 0 {
		return
	}
	m.showTextLines(lines, nil, position, speed)
}

// ShowLines displays messages with per-line portrait metadata. Entries
// without Speaker/Mood/Side render exactly like ShowMessages.
func (m *Manager) ShowLines(lines []dialogue.DialogueLine, position string, speed int) {
	if len(lines) == 0 {
		return
	}
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	m.showTextLines(texts, lines, position, speed)
}

func (m *Manager) showTextLines(lines []string, portraits []dialogue.DialogueLine, position string, speed int) {
	s := m.GetActiveSpeech()
	m.clearOptions(s)
	m.lines = lines
	m.portraitLines = portraits
	m.choicePortrait = nil
	m.currentLine = 0
	m.isSpeaking = true
	m.waitingForInput = false
	m.currentText = ""
	m.typingSoundLastCount = 0
	m.typingSoundCooldown = 0
	s.ResetText()
	s.SetPosition(position)
	if speed > 0 {
		s.SetSpeed(speed)
	} else {
		// Default speed if not specified
		s.SetSpeed(4)
	}
	// A persistent bubble reuses the held-open box instead of replaying the
	// open animation per dialogue (ResetText above already restarted the
	// typewriter for the new lines).
	if !m.persistentBubble || !s.Visible() {
		s.Show()
	}
	m.applyPortrait()
	m.startSpeechAudioIfNeeded()
}

// SetEventManager wires the event bus used to publish choice selections.
// Without it (or without an event name via SetOptionsEvent) a confirmed choice
// only sets SelectedOption.
func (m *Manager) SetEventManager(manager *event.Manager) {
	m.eventManager = manager
}

// SetOptionsEvent configures the event type published when the player
// confirms a choice. The published GenericEvent payload carries the selected
// "index" (int) and "option" (string). Empty string disables publishing.
func (m *Manager) SetOptionsEvent(eventName string) {
	m.optionsEvent = eventName
}

// SelectedOption returns the index of the option the player confirmed, or -1
// while the choice is still open (or when no choice has been made since the
// last Reset/ShowMessages).
func (m *Manager) SelectedOption() int {
	return m.confirmedOption
}

// ShowChoice displays a message with selectable options. Navigation (Up/Down)
// and confirmation are handled by Update; once confirmed, the selection is
// readable via SelectedOption and published on the configured options event.
func (m *Manager) ShowChoice(message string, options []string, position string, speed int) {
	if len(options) == 0 {
		return
	}
	m.showChoice(message, options, nil, position, speed)
}

// ShowChoiceWithSpeaker is ShowChoice plus the choice message speaker's
// portrait metadata. Only the speaker gets a portrait; options never do.
func (m *Manager) ShowChoiceWithSpeaker(message string, options []string, position string, speed int, speaker, mood, side string) {
	if len(options) == 0 {
		return
	}
	m.showChoice(message, options, &dialogue.DialogueLine{Text: message, Speaker: speaker, Mood: mood, Side: side}, position, speed)
}

func (m *Manager) showChoice(message string, options []string, portrait *dialogue.DialogueLine, position string, speed int) {
	s := m.GetActiveSpeech()
	m.lines = []string{message}
	m.portraitLines = nil
	m.choicePortrait = portrait
	m.currentLine = 0
	m.isSpeaking = true
	m.waitingForInput = false
	m.currentText = ""
	m.typingSoundLastCount = 0
	m.typingSoundCooldown = 0
	m.confirmedOption = -1
	m.options = append([]string{}, options...)
	m.selectedIndex = 0
	s.ResetText()
	s.SetPosition(position)
	if speed > 0 {
		s.SetSpeed(speed)
	} else {
		// Default speed if not specified
		s.SetSpeed(4)
	}
	s.SetOptions(options)
	s.SetSelectedIndex(0)
	// Like showTextLines: a persistent bubble reuses the held-open box.
	if !m.persistentBubble || !s.Visible() {
		s.Show()
	}
	m.applyPortrait()
	m.startSpeechAudioIfNeeded()
}

// IsSpeaking returns true if the dialogue manager is currently displaying a message.
func (m *Manager) IsSpeaking() bool {
	return m.isSpeaking
}

// Stop immediately ends any active dialogue, hides the active speech, and clears
// queued speech audio. Used to force a clean slate when jumping scenes mid-line.
// It also drops the persistent-bubble hold so no empty box leaks past the stop.
func (m *Manager) Stop() {
	m.persistentBubble = false
	s := m.GetActiveSpeech()
	if s != nil {
		s.Hide()
		s.ResetText()
	}
	m.stopSpeechAudio(true)
	m.isSpeaking = false
	m.waitingForInput = false
	m.currentText = ""
	m.lines = nil
	m.portraitLines = nil
	m.choicePortrait = nil
	m.currentLine = 0
	m.typingSoundLastCount = 0
	m.typingSoundCooldown = 0
	m.prevConfirm = false
	m.externalConfirm = false
	m.clearOptions(s)
	m.clearPortrait()
}

// clearOptions resets the multi-choice state on both the manager and the
// active speech component.
func (m *Manager) clearOptions(s enginespeech.Speech) {
	m.options = nil
	m.selectedIndex = 0
	m.confirmedOption = -1
	m.prevUp = false
	m.prevDown = false
	if s != nil {
		s.SetOptions(nil)
		s.SetSelectedIndex(0)
	}
}

// Update updates the dialogue state. It handles input for proceeding.
func (m *Manager) Update() error {
	if !m.isSpeaking {
		return nil
	}

	s := m.GetActiveSpeech()
	if err := s.Update(); err != nil {
		return err
	}

	m.updateTypingSound(s)
	m.updateSpeechAudio()

	// Edge-detect Confirm once per frame. Both skip-typing and line advance must
	// trigger only on the press edge: Confirm is a held (level) signal, so the
	// same keypress that advances a line would otherwise immediately skip the
	// next line's typing while the key is still down (typing only ran on line 1).
	cmds := input.CommandsReader()
	confirmJustPressed := (cmds.Confirm && !m.prevConfirm) || m.consumeExternalConfirm()
	m.prevConfirm = cmds.Confirm

	// Multi-choice mode: navigation and confirmation take over the normal
	// line-advance behaviour while a choice prompt is active.
	if len(m.options) > 0 {
		m.updateChoiceNavigation(s, cmds, confirmJustPressed)
		return nil
	}

	if !m.waitingForInput && !s.IsSpellingComplete() && m.shouldSkipTyping(confirmJustPressed) {
		s.CompleteSpelling()
		m.stopSpeechAudio(false)
		m.waitingForInput = true
		return nil
	}

	if s.IsSpellingComplete() && !m.waitingForInput {
		m.waitingForInput = true
		m.stopSpeechAudio(false)
	}

	if m.waitingForInput {
		if confirmJustPressed && m.playerAdvanceEnabled {
			m.currentLine++
			if m.currentLine >= len(m.lines) {
				if m.persistentBubble {
					// Keep the box open but empty: portrait drops, Hide
					// skipped so the next dialogue reuses the open box.
					m.clearPortrait()
				} else {
					s.Hide()
				}
				m.isSpeaking = false
				m.stopSpeechAudio(true)
			} else {
				if !s.IsAccumulative() {
					s.ResetText()
					m.currentText = ""
					m.typingSoundLastCount = 0
					m.typingSoundCooldown = 0
				}
				m.waitingForInput = false
				m.startSpeechAudioIfNeeded()
				m.applyPortrait()
			}
		}
	}
	return nil
}

// updateChoiceNavigation drives an active choice prompt. While the message is
// still typing, input only skip-completes the reveal (choice skip enabled by
// default): navigation and confirmation require the text to be fully shown —
// that is also when the bubble starts rendering the options.
func (m *Manager) updateChoiceNavigation(s enginespeech.Speech, cmds input.PlayerCommands, confirmJustPressed bool) {
	if !m.waitingForInput && !s.IsSpellingComplete() {
		if m.shouldSkipTyping(confirmJustPressed) {
			s.CompleteSpelling()
			m.stopSpeechAudio(false)
			m.waitingForInput = true
			return
		}
		return
	}

	if s.IsSpellingComplete() && !m.waitingForInput {
		m.waitingForInput = true
		m.stopSpeechAudio(false)
	}

	// Up/Down navigation with edge detection, mirrored onto the active speech
	// so the view layer (e.g. the speech bubble) renders the highlight.
	downPressed := cmds.Down && !m.prevDown
	upPressed := cmds.Up && !m.prevUp
	m.prevUp = cmds.Up
	m.prevDown = cmds.Down

	if downPressed {
		m.selectedIndex = min(m.selectedIndex+1, len(m.options)-1)
	} else if upPressed {
		m.selectedIndex = max(m.selectedIndex-1, 0)
	}
	s.SetSelectedIndex(m.selectedIndex)

	if confirmJustPressed && m.waitingForInput && m.playerAdvanceEnabled {
		m.confirmChoice(s)
	}
}

// confirmChoice ends the speech, stores the chosen option and publishes the
// configured options event. The speech is torn down BEFORE the event fires so
// subscribers (e.g. game-layer follow-up dialogue) can safely start a new
// ShowChoice/ShowMessages from inside their listener.
func (m *Manager) confirmChoice(s enginespeech.Speech) {
	optionText := ""
	if m.selectedIndex >= 0 && m.selectedIndex < len(m.options) {
		optionText = m.options[m.selectedIndex]
	}
	m.confirmedOption = m.selectedIndex

	if !m.persistentBubble {
		s.Hide()
	}
	m.stopSpeechAudio(true)
	m.isSpeaking = false
	m.waitingForInput = false
	m.currentText = ""
	m.lines = nil
	m.portraitLines = nil
	m.choicePortrait = nil
	m.currentLine = 0
	m.clearPortrait()

	if m.optionsEvent != "" && m.eventManager != nil {
		m.eventManager.Publish(event.GenericEvent{
			EventType: m.optionsEvent,
			Payload: map[string]interface{}{
				"index":  m.selectedIndex,
				"option": optionText,
			},
		})
	}
}

// Draw draws the speech bubble if it's active. With a persistent bubble it
// also draws the held-open empty box while no dialogue is active.
func (m *Manager) Draw(screen *ebiten.Image) {
	if !m.isSpeaking {
		if m.persistentBubble {
			if s := m.GetActiveSpeech(); s != nil && s.Visible() {
				s.Draw(screen, "")
			}
		}
		return
	}

	s := m.GetActiveSpeech()
	if m.currentLine < len(m.lines) {
		s.Draw(screen, m.getCurrentMessage())
	}
}

func (m *Manager) getCurrentMessage() string {
	s := m.GetActiveSpeech()
	if s.IsAccumulative() {
		return strings.Join(m.lines[:m.currentLine+1], "\n\n")
	}
	return m.lines[m.currentLine]
}

// applyPortrait pushes the current line's portrait metadata to the active
// speech when it supports portraits. Speeches without the capability and
// lines without a speaker are no-ops (the view keeps its current state,
// which the show paths reset per dialogue).
func (m *Manager) applyPortrait() {
	s, ok := m.GetActiveSpeech().(portraitSpeech)
	if !ok {
		return
	}
	if m.choicePortrait != nil {
		s.SetDialoguePortrait(m.choicePortrait.Speaker, m.choicePortrait.Mood, m.choicePortrait.Side)
		return
	}
	if m.currentLine >= 0 && m.currentLine < len(m.portraitLines) {
		l := m.portraitLines[m.currentLine]
		s.SetDialoguePortrait(l.Speaker, l.Mood, l.Side)
		return
	}
	s.SetDialoguePortrait("", "", "")
}

// clearPortrait drops any shown portrait from the active speech, tolerating
// speeches without portrait support.
func (m *Manager) clearPortrait() {
	if s, ok := m.GetActiveSpeech().(portraitSpeech); ok {
		s.SetDialoguePortrait("", "", "")
	}
}

func (m *Manager) shouldSkipTyping(confirmJustPressed bool) bool {
	if !m.dialogueSkipEnabled {
		return false
	}
	return confirmJustPressed
}

func (m *Manager) startSpeechAudioIfNeeded() {
	if m.audioManager == nil || m.speechAudioPlayingKey != "" {
		return
	}
	if m.currentLine < 0 || m.currentLine >= len(m.speechAudioByLine) {
		return
	}
	key := m.speechAudioByLine[m.currentLine]
	if key == "" {
		return
	}
	// Check typing sound policy - if disabled, skip speech audio as well
	s := m.GetActiveSpeech()
	if policy, ok := s.(typingSoundPolicy); ok && !policy.TypingSoundEnabled() {
		return
	}
	m.speechAudioPlayingKey = key
	m.audioManager.PlaySound(m.speechAudioPlayingKey)
}

func (m *Manager) updateSpeechAudio() {
	if m.audioManager == nil || m.speechAudioPlayingKey == "" {
		return
	}
	if !m.audioManager.IsPlaying(m.speechAudioPlayingKey) {
		m.speechAudioPlayingKey = ""
	}
}

func (m *Manager) stopSpeechAudio(clearQueue bool) {
	if m.audioManager == nil {
		if clearQueue {
			m.speechAudioByLine = nil
		}
		m.speechAudioPlayingKey = ""
		return
	}
	if m.speechAudioPlayingKey != "" {
		m.audioManager.PauseMusic(m.speechAudioPlayingKey)
	}
	if clearQueue {
		m.speechAudioByLine = nil
	}
	m.speechAudioPlayingKey = ""
}

func (m *Manager) updateTypingSound(s enginespeech.Speech) {
	cfg := m.config
	if cfg == nil || !cfg.EnableTypingSounds || m.audioManager == nil || len(m.typingSounds) == 0 {
		return
	}
	if policy, ok := s.(typingSoundPolicy); ok && !policy.TypingSoundEnabled() {
		return
	}
	if s.IsSpellingComplete() {
		return
	}
	if m.currentLine >= len(m.lines) {
		return
	}
	if m.typingSoundCooldown > 0 {
		m.typingSoundCooldown--
		return
	}

	text := s.Text(m.getCurrentMessage())
	currentCount := len(text)
	if currentCount > m.typingSoundLastCount {
		if len(m.typingSounds) > 0 {
			path := m.typingSounds[m.typingSoundIndex%len(m.typingSounds)]
			if !m.audioManager.IsPlaying(path) {
				m.audioManager.PlaySoundAtVolume(path, m.audioManager.Volume()*cfg.TypingSoundVolume)
			}
			m.typingSoundIndex = (m.typingSoundIndex + 1) % len(m.typingSounds)
		}
		m.typingSoundLastCount = currentCount
		cooldown := cfg.TypingSoundCooldownFrames
		if cooldown <= 0 {
			cooldown = 1
		}
		m.typingSoundCooldown = cooldown
	}
}

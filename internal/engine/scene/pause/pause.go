package pause

import (
	"time"

	"github.com/boilerplate/ebiten-template/internal/engine/assets/font"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/menu"
	"github.com/boilerplate/ebiten-template/internal/engine/utils/timing"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type PauseScreen struct {
	isPaused            bool
	disable             bool
	count               int
	key                 ebiten.Key
	extraKey            ebiten.Key
	hasExtra            bool
	disableFor          time.Duration
	inputDisabledFrames int

	menu *menu.Menu
	font *font.FontText

	onStart  func(p *PauseScreen)
	onFinish func(p *PauseScreen)
}

func NewPauseScreen(key ebiten.Key, disableFor time.Duration) *PauseScreen {
	return &PauseScreen{
		key:        key,
		disableFor: disableFor,
	}
}

// SetExtraKey installs a second toggle key (e.g. Escape alongside Enter).
// The pause toggles when either key is just pressed.
func (p *PauseScreen) SetExtraKey(key ebiten.Key) {
	p.extraKey = key
	p.hasExtra = true
}

func (p *PauseScreen) Update() {
	if p.inputDisabledFrames > 0 {
		p.inputDisabledFrames--
	} else {
		p.handlePause()
	}

	if p.isPaused {
		p.count++
		if p.menu != nil {
			p.menu.SetVisible(true)
			p.menu.Update()
		}
	} else if p.menu != nil {
		p.menu.SetVisible(false)
	}
}

func (p *PauseScreen) handlePause() {
	if p.disable && p.disableFor > 0 && p.count > timing.FromDuration(p.disableFor) {
		p.disable = false
	}

	// Don't toggle pause with the pause key when menu is active
	// Menu handles Enter/Escape for selection/cancel
	if p.menu != nil && p.menu.Visible() {
		return
	}

	if inpututil.IsKeyJustPressed(p.key) {
		p.Toggle()
		return
	}
	if p.hasExtra && inpututil.IsKeyJustPressed(p.extraKey) {
		p.Toggle()
	}
}

func (p *PauseScreen) Toggle() {
	if p.disable {
		return
	}

	p.isPaused = !p.isPaused
	p.count = 0

	if p.isPaused {
		if p.disableFor > 0 {
			p.disable = true
		}
		if p.onStart != nil {
			p.onStart(p)
		}
	} else {
		if p.onFinish != nil {
			p.onFinish(p)
		}
	}
}

// DisableInputFor prevents the pause toggle from consuming input during the
// initial frames of a newly-entered scene. This avoids a confirm key press
// carried over from the previous scene opening pause accidentally.
func (p *PauseScreen) DisableInputFor(duration time.Duration) {
	p.inputDisabledFrames = timing.FromDuration(duration)
}

// InputDisabledForTest reports the remaining post-scene input guard frames.
func (p *PauseScreen) InputDisabledForTest() int {
	return p.inputDisabledFrames
}

func (p *PauseScreen) IsPaused() bool {
	return p.isPaused
}

func (p *PauseScreen) Count() int {
	return p.count
}

func (p *PauseScreen) SetOnStart(fn func(p *PauseScreen)) {
	p.onStart = fn
}

func (p *PauseScreen) SetOnFinish(fn func(p *PauseScreen)) {
	p.onFinish = fn
}

// SetMenu attaches a menu to the pause screen.
func (p *PauseScreen) SetMenu(menu *menu.Menu) {
	p.menu = menu
}

// Menu returns the attached menu.
func (p *PauseScreen) Menu() *menu.Menu {
	return p.menu
}

// SetFont sets the font for the menu rendering.
func (p *PauseScreen) SetFont(font *font.FontText) {
	p.font = font
}

// Font returns the font for menu rendering.
func (p *PauseScreen) Font() *font.FontText {
	return p.font
}

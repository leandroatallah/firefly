// Package pausemenu builds the shared pause-menu options (language,
// fullscreen, resolution, volume, main menu) on top of the engine menu widget. Kit phase
// scenes and the game combat scene attach the same item set so every pause
// screen offers identical options.
//
// The menu widget supports left/right adjust (volume stepping) via
// menu.MenuItem.OnAdjust; this package owns the step table and labels. The
// owning scene keeps responsibility for its pause overlay, dismiss button and
// navigation callbacks — Apply only fills the menu.
package pausemenu

import (
	"fmt"

	"github.com/boilerplate/ebiten-template/internal/engine/audio"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/data/i18n"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/menu"
	"github.com/boilerplate/ebiten-template/internal/engine/window"
	"github.com/hajimehoshi/ebiten/v2"
)

// volumeSteps are the master-volume positions cycled by the volume item.
// Index 0 is mute; the label shows the rounded percentage.
var volumeSteps = [...]float64{0, 0.25, 0.5, 0.75, 1} //nolint:gochecknoglobals // immutable step table

// Options carries the collaborators Apply needs. Audio may be nil (headless
// tests): the volume item is then still built and its label still renders,
// but adjusting it does nothing. I18n is required.
type Options struct {
	I18n  *i18n.I18nManager
	Audio audio.Manager

	// GoToMainMenu navigates to the main menu scene. Callers toggle their
	// pause overlay off and freeze/stop audio before navigating, matching
	// the existing kit exit-item behaviour.
	GoToMainMenu func()
}

// Apply attaches the shared options items to a menu. The menu's font size
// and callbacks (navigate/select/cancel) are untouched; any existing items
// are replaced so callers can pass a fresh or partially built menu. After
// Apply the item layout is:
//
//	0: Resume             (toggleResume)
//	1: Language: EN/PT-BR (confirm cycles)
//	2: Fullscreen: ON/OFF (confirm toggles)
//	3: Resolution: WxH    (confirm cycles integer windowed presets)
//	4: Volume: N%         (left/right steps, clamped at ends; confirm no-op)
//	5: Main Menu          (Options.GoToMainMenu)
//
// toggleResume is invoked by the Resume item; it should toggle the owning
// scene's pause overlay. A nil I18n is tolerated for headless test contexts:
// labels fall back to the raw keys instead of panicking.
func Apply(m *menu.Menu, opts Options, toggleResume func()) {
	m.SetItems([]menu.MenuItem{{
		Label:    opts.tr("menu.resume"),
		OnSelect: toggleResume,
	}})

	// Volume state lives in Apply's scope for the left/right adjust,
	// seeded from the manager's current master volume. Confirm (Enter)
	// is intentionally a no-op so volume changes only via arrows / A D.
	volIdx := nearestVolumeIndex(volume(opts))
	applyVolume := func(idx int) {
		if opts.Audio != nil {
			opts.Audio.SetVolume(volumeSteps[idx])
		}
		refreshLabels(m, opts)
	}

	m.AddItem(opts.tr("options.language"), func() {
		cycleLanguage(opts)
		refreshLabels(m, opts)
	})
	m.AddItem(opts.tr("options.fullscreen_off"), func() {
		toggleFullscreen()
		refreshLabels(m, opts)
	})
	m.AddItem(windowLabel(opts), func() {
		window.CycleScale()
		refreshLabels(m, opts)
	})
	m.AddItem(opts.tr("options.volume"), nil)
	m.AddItem(opts.tr("menu.main_menu"), opts.GoToMainMenu)

	// Left/right steps the volume item through the table, clamped at ends.
	m.SetItemAdjust(4, func(delta int) {
		volIdx += delta
		if volIdx < 0 {
			volIdx = 0
		}
		if volIdx >= len(volumeSteps) {
			volIdx = len(volumeSteps) - 1
		}
		applyVolume(volIdx)
	})

	refreshLabels(m, opts)
}

// volume safely reads the manager's current master volume.
func volume(opts Options) float64 {
	if opts.Audio == nil {
		return 0
	}
	return opts.Audio.Volume()
}

// nearestVolumeIndex returns the table index closest to v (used on attach so
// the label reflects the manager's current master volume).
func nearestVolumeIndex(v float64) int {
	best := 0
	for i, step := range volumeSteps {
		if absF(v-step) < absF(v-volumeSteps[best]) {
			best = i
		}
	}
	return best
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// cycleLanguage flips en <-> pt-br and reloads the translations. A nil i18n
// only flips the config flag (test contexts without a manager).
func cycleLanguage(opts Options) {
	cfg := config.Get()
	if cfg.Language == "en" {
		cfg.Language = "pt-br"
	} else {
		cfg.Language = "en"
	}
	if opts.I18n != nil {
		_ = opts.I18n.Load(cfg.Language)
	}
}

// toggleFullscreen flips the config flag and applies it to the window.
func toggleFullscreen() {
	cfg := config.Get()
	cfg.Fullscreen = !cfg.Fullscreen
	ebiten.SetFullscreen(cfg.Fullscreen)
}

// tr translates through the Options' i18n manager, falling back to the raw
// key when i18n is nil (headless test contexts).
func (o Options) tr(key string) string {
	if o.I18n == nil {
		return key
	}
	return o.I18n.T(key)
}

// refreshLabels rewrites every item label from the current config/i18n state.
func refreshLabels(m *menu.Menu, opts Options) {
	cfg := config.Get()

	m.UpdateItemLabel(0, opts.tr("menu.resume"))
	m.UpdateItemLabel(1, fmt.Sprintf("%s: %s", opts.tr("options.language"), languageShort(cfg.Language)))
	m.UpdateItemLabel(2, fullscreenLabel(opts, cfg.Fullscreen))
	m.UpdateItemLabel(3, windowLabel(opts))
	m.UpdateItemLabel(4, fmt.Sprintf("%s: %d%%", opts.tr("options.volume"), int(volume(opts)*100+0.5)))
	m.UpdateItemLabel(5, opts.tr("menu.main_menu"))
}

// windowLabel renders the Resolution row: translated head + current preset.
func windowLabel(opts Options) string {
	return fmt.Sprintf("%s: %s", opts.tr("options.resolution"), window.SizeLabel())
}

// languageShort maps the config language code to its label token.
func languageShort(lang string) string {
	if lang == "pt-br" {
		return "PT-BR"
	}
	return "EN"
}

// fullscreenLabel picks the on/off i18n key for the current flag.
func fullscreenLabel(opts Options, on bool) string {
	if on {
		return opts.tr("options.fullscreen_on")
	}
	return opts.tr("options.fullscreen_off")
}

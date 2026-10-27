package pausemenu

import (
	"testing"
	"testing/fstest"

	"github.com/boilerplate/ebiten-template/internal/engine/audio"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/data/i18n"
	"github.com/boilerplate/ebiten-template/internal/engine/input"
	"github.com/boilerplate/ebiten-template/internal/engine/mocks"
	"github.com/boilerplate/ebiten-template/internal/engine/ui/menu"
	"github.com/boilerplate/ebiten-template/internal/engine/window"
)

// testLangs builds an i18n manager over a minimal en/pt-br pair covering the
// pause-menu keys.
func testLangs(t *testing.T) *i18n.I18nManager {
	t.Helper()
	fs := fstest.MapFS{
		"assets/lang/en.json": &fstest.MapFile{Data: []byte(`{
			"menu.resume": "Resume",
			"menu.main_menu": "Main Menu",
			"options.language": "Language",
			"options.volume": "Volume",
			"options.fullscreen_on": "Fullscreen: ON",
			"options.fullscreen_off": "Fullscreen: OFF",
			"options.resolution": "Resolution"
		}`)},
		"assets/lang/pt-br.json": &fstest.MapFile{Data: []byte(`{
			"menu.resume": "Continuar",
			"menu.main_menu": "Menu Principal",
			"options.language": "Idioma",
			"options.volume": "Volume",
			"options.fullscreen_on": "Tela Cheia: LIGADO",
			"options.fullscreen_off": "Tela Cheia: DESLIGADO",
			"options.resolution": "Resolução"
		}`)},
	}
	m := i18n.NewI18nManager(&fs)
	if err := m.Load("en"); err != nil {
		t.Fatalf("i18n Load: %v", err)
	}
	return m
}

// pauseMenuSetup builds a menu with Apply over the test i18n and config,
// restoring the global config state afterwards.
func pauseMenuSetup(t *testing.T, am audio.Manager) (*menu.Menu, *int) {
	t.Helper()
	oldCfg := *config.Get()
	t.Cleanup(func() { config.Set(&oldCfg) })
	cfg := config.Get()
	cfg.Language = "en"

	mainMenuCalls := 0
	m := menu.NewMenu()
	opts := Options{I18n: testLangs(t), Audio: am, GoToMainMenu: func() { mainMenuCalls++ }}
	Apply(m, opts, func() {})
	return m, &mainMenuCalls
}

// P-1: Apply produces the exact 6-item layout (SPEC §3: resolution sits
// after fullscreen, shifting volume/main-menu up one row).
func TestApply_ItemLayout(t *testing.T) {
	m, _ := pauseMenuSetup(t, nil)

	if got := m.Len(); got != 6 {
		t.Fatalf("menu items = %d, want 6", got)
	}
	for _, i := range []int{0, 1, 2, 3, 4, 5} {
		if label := itemLabel(m, i); label == "" {
			t.Errorf("item %d has empty label", i)
		}
	}
}

// P-2: Resume invokes the toggle callback.
func TestApply_ResumeToggles(t *testing.T) {
	toggled := false
	old := *config.Get()
	t.Cleanup(func() { config.Set(&old) })

	m := menu.NewMenu()
	Apply(m, Options{I18n: testLangs(t)}, func() { toggled = true })

	selectItem(m, 0)
	if !toggled {
		t.Error("resume item did not invoke toggleResume")
	}
}

// P-3: language confirm cycles en -> pt-br -> en and updates the label.
func TestApply_LanguageCycles(t *testing.T) {
	m, _ := pauseMenuSetup(t, nil)

	selectItem(m, 1)
	if config.Get().Language != "pt-br" {
		t.Fatalf("language = %q, want pt-br after first cycle", config.Get().Language)
	}
	// Labels re-render in the newly loaded language, mirroring the main
	// menu's refresh behaviour.
	if got := itemLabel(m, 1); got != "Idioma: PT-BR" {
		t.Errorf("label = %q, want \"Idioma: PT-BR\"", got)
	}

	selectItem(m, 1)
	if config.Get().Language != "en" {
		t.Fatalf("language = %q, want en after second cycle", config.Get().Language)
	}
}

// P-4: volume confirm (Enter) is a no-op; volume changes only via left/right.
func TestApply_VolumeConfirmNoop(t *testing.T) {
	am := mocks.NewMockAudioManager()
	m, _ := pauseMenuSetup(t, am)
	before := itemLabel(m, 4)

	selectItem(m, 4) // Enter must not cycle volume
	if am.Volume() != 0 {
		t.Fatalf("volume = %v, want 0 (confirm must not change volume)", am.Volume())
	}
	if got := itemLabel(m, 4); got != before {
		t.Errorf("label = %q, want %q (confirm must not change label)", got, before)
	}
}

// P-4b: volume left/right steps one slot and clamps at 0% / 100% (no wrap).
func TestApply_VolumeAdjustClamps(t *testing.T) {
	am := mocks.NewMockAudioManager()
	m, _ := pauseMenuSetup(t, am)
	m.SetSelected(4)

	stepAdjust(m, true, false) // left at 0 stays 0
	if am.Volume() != 0 {
		t.Fatalf("volume = %v, want 0 after left at min", am.Volume())
	}

	for _, want := range []float64{0.25, 0.5, 0.75, 1} {
		stepAdjust(m, false, true)
		if am.Volume() != want {
			t.Fatalf("volume = %v, want %v after right", am.Volume(), want)
		}
	}

	stepAdjust(m, false, true) // right at max stays 1
	if am.Volume() != 1 {
		t.Fatalf("volume = %v, want 1 after right at max", am.Volume())
	}
	if got := itemLabel(m, 4); got != "Volume: 100%" {
		t.Errorf("label = %q, want \"Volume: 100%%\"", got)
	}

	stepAdjust(m, true, false) // 1 -> 0.75
	if am.Volume() != 0.75 {
		t.Fatalf("volume = %v, want 0.75 after left", am.Volume())
	}
}

// P-5: nil audio never panics; volume label stays 0%.
func TestApply_NilAudioNoPanic(t *testing.T) {
	m, _ := pauseMenuSetup(t, nil)

	selectItem(m, 4) // must not panic
	if got := itemLabel(m, 4); got != "Volume: 0%" {
		t.Errorf("label = %q, want \"Volume: 0%%\"", got)
	}
}

// P-6: main menu item fires the injected navigation.
func TestApply_MainMenuNavigates(t *testing.T) {
	m, calls := pauseMenuSetup(t, nil)

	selectItem(m, 5)
	if *calls != 1 {
		t.Fatalf("GoToMainMenu calls = %d, want 1", *calls)
	}
}

// P-7: Apply replaces pre-existing items instead of appending.
func TestApply_ReplacesExistingItems(t *testing.T) {
	old := *config.Get()
	t.Cleanup(func() { config.Set(&old) })

	m := menu.NewMenu()
	m.AddItem("stale", nil)
	m.AddItem("stale2", nil)
	Apply(m, Options{I18n: testLangs(t)}, nil)

	if m.Len() != 6 {
		t.Fatalf("menu items = %d, want 6 after Apply replaced stale items", m.Len())
	}
}

// P-9: SPEC §3 — the Resolution item cycles integer presets of the base
// canvas, applies the windowed size through the window seam, and rewrites
// its label ("Resolution: WxH").
func TestApply_ResolutionCyclesPreset(t *testing.T) {
	oldCfg := *config.Get()
	t.Cleanup(func() { config.Set(&oldCfg) })
	cfg := config.Get()
	cfg.Language = "en"
	cfg.ScreenWidth = 320
	cfg.ScreenHeight = 180
	cfg.ResolutionN = 1

	oldMon := window.MonitorSize
	window.MonitorSize = func() (int, int) { return 1920, 1080 }
	t.Cleanup(func() { window.MonitorSize = oldMon })

	gotW, gotH := 0, 0
	oldSet := window.SetSize
	window.SetSize = func(w, h int) { gotW, gotH = w, h }
	t.Cleanup(func() { window.SetSize = oldSet })

	m, _ := pauseMenuSetup(t, nil)
	if got := itemLabel(m, 3); got != "Resolution: 320x180" {
		t.Fatalf("initial resolution label = %q, want %q", got, "Resolution: 320x180")
	}

	selectItem(m, 3)
	selectItem(m, 3)

	if cfg.ResolutionN != 3 {
		t.Errorf("ResolutionN = %d, want 3 after two presses", cfg.ResolutionN)
	}
	if got := itemLabel(m, 3); got != "Resolution: 960x540" {
		t.Errorf("resolution label = %q, want %q", got, "Resolution: 960x540")
	}
	if gotW != 960 || gotH != 540 {
		t.Errorf("SetSize = (%d,%d), want (960,540)", gotW, gotH)
	}
}

// P-8: nearestVolumeIndex snaps to the closest step.
func TestNearestVolumeIndex(t *testing.T) {
	cases := []struct {
		v    float64
		want int
	}{
		{0, 0}, {0.1, 0}, {0.26, 1}, {0.5, 2}, {0.62, 2}, {0.9, 4}, {1, 4},
	}
	for _, tc := range cases {
		if got := nearestVolumeIndex(tc.v); got != tc.want {
			t.Errorf("nearestVolumeIndex(%v) = %d, want %d", tc.v, got, tc.want)
		}
	}
}

// --- helpers ---------------------------------------------------------------

func itemLabel(m *menu.Menu, i int) string {
	return m.Label(i)
}

func selectItem(m *menu.Menu, i int) {
	m.SetSelected(i)
	m.Select()
}

// stepAdjust drives one left/right edge through menu.Update (arrows and A/D
// both map to Left/Right in input.PlayerCommands), releasing the keys after
// so the next step registers a fresh edge.
func stepAdjust(m *menu.Menu, left, right bool) {
	old := input.CommandsReader
	m.SetVisible(true)
	input.CommandsReader = func() input.PlayerCommands {
		return input.PlayerCommands{Left: left, Right: right}
	}
	m.Update()
	input.CommandsReader = func() input.PlayerCommands { return input.PlayerCommands{} }
	m.Update()
	input.CommandsReader = old
}

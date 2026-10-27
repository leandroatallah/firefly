// Package window owns the windowed-resolution preset policy (story 162,
// SPEC §3): windowed mode offers integer multiples of the base canvas, the
// maximum preset is bounded by the primary monitor, and cycling applies the
// new size immediately. Fullscreen presentation (integer scaling + letterbox)
// lives in engine/app's FinalScreenDrawer instead.
package window

import (
	"fmt"

	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/hajimehoshi/ebiten/v2"
)

// MonitorSize reports the primary monitor size in pixels. It is a var so
// tests can substitute a deterministic monitor without touching the windowing
// system (ebiten.Monitor() is nil before RunGame).
//
//nolint:gochecknoglobals // test seam
var MonitorSize = defaultMonitorSize

// SetSize applies a windowed size. It is a var so tests can capture calls
// headlessly (ebiten.SetWindowSize before RunGame is platform-dependent).
//
//nolint:gochecknoglobals // test seam
var SetSize = ebiten.SetWindowSize

// defaultMonitorSize queries the primary monitor, falling back to a 1080p
// reference when no monitor is available yet (headless/test contexts).
func defaultMonitorSize() (int, int) {
	m := ebiten.Monitor()
	if m == nil {
		return 1920, 1080
	}
	w, h := m.Size()
	if w <= 0 || h <= 0 {
		return 1920, 1080
	}
	return w, h
}

// MaxScale returns the largest preset N whose window (base×N) still fits the
// primary monitor, with a floor of 1.
func MaxScale() int {
	cfg := config.Get()
	monW, monH := MonitorSize()
	if monW <= 0 || monH <= 0 {
		// Unknown monitor: assume a 1080p reference desktop. Never query
		// ebiten.Monitor() here — it initializes GLFW, which is unsafe in
		// headless tests (the MonitorSize seam's default already wraps it).
		monW, monH = 1920, 1080
	}
	if cfg.ScreenWidth <= 0 || cfg.ScreenHeight <= 0 {
		return 1
	}
	n := min(monW/cfg.ScreenWidth, monH/cfg.ScreenHeight)
	if n < 1 {
		n = 1
	}
	return n
}

// ScaleN returns the current preset, floored at 1 (zero-value configs are
// treated as native resolution).
func ScaleN() int {
	if n := config.Get().ResolutionN; n >= 1 {
		return n
	}
	return 1
}

// SizeForScale returns the windowed pixel size for preset n (n floored at 1).
func SizeForScale(n int) (int, int) {
	if n < 1 {
		n = 1
	}
	return config.Get().ScreenWidth * n, config.Get().ScreenHeight * n
}

// CycleScale advances the preset (N = N%Nmax + 1), stores it on the config
// and applies the new window size. Returns the new preset.
func CycleScale() int {
	cfg := config.Get()
	n := ScaleN()
	n = (n % MaxScale()) + 1
	cfg.ResolutionN = n
	w, h := SizeForScale(n)
	SetSize(w, h)
	return n
}

// SizeLabel renders the current preset as "WxH" for menu labels.
func SizeLabel() string {
	w, h := SizeForScale(ScaleN())
	return fmt.Sprintf("%dx%d", w, h)
}

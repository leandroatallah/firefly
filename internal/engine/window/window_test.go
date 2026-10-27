package window

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
)

// withWindowEnv pins the config and both seams, restoring them afterwards.
func withWindowEnv(t *testing.T, cfg *config.AppConfig, monW, monH int) *[]int {
	t.Helper()
	original := config.Get()
	t.Cleanup(func() { config.Set(original) })
	config.Set(cfg)

	oldMon := MonitorSize
	MonitorSize = func() (int, int) { return monW, monH }
	t.Cleanup(func() { MonitorSize = oldMon })

	sizes := &[]int{}
	oldSet := SetSize
	SetSize = func(w, h int) { *sizes = append(*sizes, w, h) }
	t.Cleanup(func() { SetSize = oldSet })
	return sizes
}

func TestMaxScale_MonitorBounded(t *testing.T) {
	tests := []struct {
		name       string
		monW, monH int
		want       int
	}{
		{"1080p fits 6x", 1920, 1080, 6},
		{"720p fits 4x", 1280, 720, 4},
		{"small monitor floors to 1x", 300, 200, 1},
		{"odd 1366x768 fits 4x", 1366, 768, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withWindowEnv(t, &config.AppConfig{ScreenWidth: 320, ScreenHeight: 180}, tt.monW, tt.monH)
			if got := MaxScale(); got != tt.want {
				t.Errorf("MaxScale() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMaxScale_UnknownMonitorFallsBack(t *testing.T) {
	withWindowEnv(t, &config.AppConfig{ScreenWidth: 320, ScreenHeight: 180}, 0, 0)
	if got := MaxScale(); got < 1 {
		t.Errorf("MaxScale() = %d, want >= 1 with unknown monitor size", got)
	}
}

func TestCycleScale_AdvancesAndWraps(t *testing.T) {
	sizes := withWindowEnv(t, &config.AppConfig{
		ScreenWidth: 320, ScreenHeight: 180, ResolutionN: 1,
	}, 1920, 1080) // Nmax = 6
	cfg := config.Get()

	if got := CycleScale(); got != 2 {
		t.Fatalf("first CycleScale() = %d, want 2", got)
	}
	if cfg.ResolutionN != 2 {
		t.Errorf("ResolutionN = %d, want 2", cfg.ResolutionN)
	}

	// Wrap: from Nmax the next scale is 1 again.
	cfg.ResolutionN = 6
	if got := CycleScale(); got != 1 {
		t.Errorf("CycleScale() at Nmax = %d, want wrap to 1", got)
	}

	if len(*sizes) != 4 {
		t.Fatalf("SetSize calls = %d, want 4 (one per cycle)", len(*sizes))
	}
	if (*sizes)[0] != 640 || (*sizes)[1] != 360 {
		t.Errorf("first SetSize = (%d,%d), want (640,360)", (*sizes)[0], (*sizes)[1])
	}
	if (*sizes)[2] != 320 || (*sizes)[3] != 180 {
		t.Errorf("wrap SetSize = (%d,%d), want (320,180)", (*sizes)[2], (*sizes)[3])
	}
}

func TestSizeForScale_NormalizesBelowOne(t *testing.T) {
	w, h := SizeForScale(0)
	if w != 320 || h != 180 {
		t.Errorf("SizeForScale(0) = (%d,%d), want (320,180) (floor at 1x)", w, h)
	}
	w, h = SizeForScale(3)
	if w != 960 || h != 540 {
		t.Errorf("SizeForScale(3) = (%d,%d), want (960,540)", w, h)
	}
}

func TestSizeLabel_FormatsCurrentPreset(t *testing.T) {
	withWindowEnv(t, &config.AppConfig{
		ScreenWidth: 320, ScreenHeight: 180, ResolutionN: 2,
	}, 1920, 1080)
	if got := SizeLabel(); got != "640x360" {
		t.Errorf("SizeLabel() = %q, want %q", got, "640x360")
	}
}

package shadow

import (
	"image/color"
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/render/camera"
	"github.com/hajimehoshi/ebiten/v2"
)

func resetOvalCache() {
	ovalCacheImg = nil
	ovalCacheW, ovalCacheH = 0, 0
	ovalCacheR, ovalCacheG, ovalCacheB, ovalCacheA = 0, 0, 0, 0
	ovalCacheHasEntry = false
}

func TestDrawOvalReusesTargetUntilKeyChange(t *testing.T) {
	original := config.Get()
	t.Cleanup(func() { config.Set(original) })
	config.Set(&config.AppConfig{ScreenWidth: 320, ScreenHeight: 240})
	resetOvalCache()
	t.Cleanup(resetOvalCache)

	screen := ebiten.NewImage(64, 64)
	cam := camera.NewController(0, 0)
	base := Bounds{CenterX: 10, CenterY: 10, Width: 12, Height: 6}

	drawOval(screen, cam, base, ShadowColor)
	first := ovalCacheImg
	if first == nil {
		t.Fatal("oval cache empty after first draw")
	}

	drawOval(screen, cam, base, ShadowColor)
	if ovalCacheImg != first {
		t.Fatal("expected oval target reuse on same (w,h,color)")
	}

	changed := base
	changed.Width = 20
	drawOval(screen, cam, changed, ShadowColor)
	if ovalCacheImg == first {
		t.Fatal("expected oval target replacement after width change")
	}
	second := ovalCacheImg
	drawOval(screen, cam, changed, ShadowColor)
	if ovalCacheImg != second {
		t.Fatal("expected exactly one realloc after key change")
	}

	tests := []struct {
		name  string
		b     Bounds
		c     color.Color
		reuse bool
	}{
		{"same key reuses", changed, ShadowColor, true},
		{"height change recreates", Bounds{CenterX: 10, CenterY: 10, Width: 20, Height: 9}, ShadowColor, false},
		{"color change recreates", changed, color.RGBA{R: 255, A: 255}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := ovalCacheImg
			// Normalize to the changed key first for color/height cases.
			if !tt.reuse {
				drawOval(screen, cam, changed, ShadowColor)
				before = ovalCacheImg
			}
			drawOval(screen, cam, tt.b, tt.c)
			if tt.reuse && ovalCacheImg != before {
				t.Error("expected reuse, got realloc")
			}
			if !tt.reuse && ovalCacheImg == before {
				t.Error("expected realloc, got reuse")
			}
		})
	}
}

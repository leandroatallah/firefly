package screenutil

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestDrawScreenFlashReusesTargetUntilResize(t *testing.T) {
	original := config.Get()
	t.Cleanup(func() { config.Set(original) })
	flashTarget = nil
	flashW, flashH = 0, 0

	config.Set(&config.AppConfig{ScreenWidth: 320, ScreenHeight: 240})
	screen := ebiten.NewImage(320, 240)
	DrawScreenFlash(screen)
	first := flashTarget
	if first == nil {
		t.Fatal("flashTarget nil after first draw")
	}
	if got := first.Bounds().Dx(); got != 320 {
		t.Errorf("flash width = %d, want 320", got)
	}

	DrawScreenFlash(screen)
	if flashTarget != first {
		t.Fatal("expected flash target reuse on same viewport")
	}

	config.Set(&config.AppConfig{ScreenWidth: 640, ScreenHeight: 480})
	big := ebiten.NewImage(640, 480)
	DrawScreenFlash(big)
	if flashTarget == first {
		t.Fatal("expected flash target replacement after viewport change")
	}
	second := flashTarget
	DrawScreenFlash(big)
	if flashTarget != second {
		t.Fatal("expected flash target reuse after resize (exactly one realloc)")
	}
	if got := flashTarget.Bounds().Dx(); got != 640 {
		t.Errorf("flash width = %d, want 640", got)
	}
}

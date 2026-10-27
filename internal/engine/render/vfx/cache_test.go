package vfx

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestFadeOverlay_ReusesTargetForStableViewport(t *testing.T) {
	f := NewFadeOverlay()
	f.FadeOut(10)
	f.Update()
	screen := ebiten.NewImage(32, 24)
	f.Draw(screen)
	first := f.target
	f.Draw(screen)
	if first == nil || f.target != first {
		t.Fatal("expected fade target to be reused")
	}
}

func TestSolidColor_ReusesTargetForStableViewport(t *testing.T) {
	f := NewSolidColor()
	f.FadeOut(10)
	f.Update()
	screen := ebiten.NewImage(32, 24)
	f.Draw(screen)
	first := f.target
	f.Draw(screen)
	if first == nil || f.target != first {
		t.Fatal("expected solid-color target to be reused")
	}
}

func TestFadeOverlay_RecreatesTargetWhenViewportChanges(t *testing.T) {
	f := NewFadeOverlay()
	f.FadeOut(10)
	f.Update()
	f.Draw(ebiten.NewImage(32, 24))
	first := f.target
	f.Draw(ebiten.NewImage(40, 24))
	if first == f.target {
		t.Fatal("expected fade target to change after viewport resize")
	}
	if got := f.target.Bounds(); got.Dx() != 40 || got.Dy() != 24 {
		t.Fatalf("target bounds = %v, want 40x24", got)
	}
}

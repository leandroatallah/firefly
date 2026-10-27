package overlayutil

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestBaseDrawDimPanelReusesTargetUntilResize(t *testing.T) {
	base := Base{}
	screen := ebiten.NewImage(32, 24)
	base.DrawDimPanel(screen)
	first := base.dimPanel
	base.DrawDimPanel(screen)
	if base.dimPanel != first {
		t.Fatal("expected dim panel target to be reused")
	}

	resized := ebiten.NewImage(64, 24)
	base.DrawDimPanel(resized)
	if base.dimPanel == first {
		t.Fatal("expected dim panel target to be replaced after resize")
	}
}

func TestScrollOffset(t *testing.T) {
	tests := []struct {
		name    string
		cursorY float64
		screenH float64
		padTop  float64
		padBot  float64
		want    float64
	}{
		{
			name:    "cursor in viewport, no scroll needed",
			cursorY: 50, screenH: 240, padTop: 14, padBot: 14, want: 0,
		},
		{
			name:    "cursor above viewport scrolls down",
			cursorY: 5, screenH: 240, padTop: 14, padBot: 14, want: 9,
		},
		{
			name:    "cursor below viewport scrolls up",
			cursorY: 230, screenH: 240, padTop: 14, padBot: 14, want: -4,
		},
		{
			name:    "cursor at top boundary, no scroll",
			cursorY: 14, screenH: 240, padTop: 14, padBot: 14, want: 0,
		},
		{
			name:    "cursor at bottom boundary, no scroll",
			cursorY: 226, screenH: 240, padTop: 14, padBot: 14, want: 0,
		},
		{
			name:    "viewport too small returns 0",
			cursorY: 50, screenH: 20, padTop: 14, padBot: 14, want: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ScrollOffset(tt.cursorY, tt.screenH, tt.padTop, tt.padBot)
			if got != tt.want {
				t.Errorf("ScrollOffset(%v, %v, %v, %v) = %v, want %v",
					tt.cursorY, tt.screenH, tt.padTop, tt.padBot, got, tt.want)
			}
		})
	}
}

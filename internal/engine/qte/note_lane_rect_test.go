package qte

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// rectLane builds a small two-lane controller (travel 60, Poor 12) for the
// rectangle/band and progress assertions.
func rectLane(t *testing.T) *NoteLane {
	t.Helper()
	nl, err := NewNoteLane(
		NoteLaneConfig{
			Lanes: []LaneBinding{
				{Slot: SlotA, Travel: 60},
				{Slot: SlotB, Travel: 60},
			},
			Perfect: 2, Great: 5, Good: 8, Poor: 12,
			RequiredGreat: 1,
		},
		[]ChartNote{{Lane: 0, Target: 70}, {Lane: 1, Target: 130}},
	)
	if err != nil {
		t.Fatalf("NewNoteLane() error = %v", err)
	}
	return nl
}

// NL-1: Progress spans the chart timeline (last target + Poor) and clamps.
func TestNoteLane_Progress(t *testing.T) {
	resetSource(t)
	SetSource(newFakeSource())
	nl := rectLane(t)

	if got := nl.Progress(); got != 0 {
		t.Fatalf("Progress() = %v at frame 0, want 0", got)
	}
	for i := 0; i < 71; i++ { // span = 130 + 12 = 142
		nl.Update()
	}
	if got := nl.Progress(); got <= 0 || got >= 1 {
		t.Fatalf("Progress() = %v mid-run, want strictly inside (0,1)", got)
	}
	for i := 0; i < 200 && !nl.Done(); i++ {
		nl.Update()
	}
	if got := nl.Progress(); got != 1 {
		t.Fatalf("Progress() = %v once Done, want 1", got)
	}

	empty, err := NewNoteLane(NoteLaneConfig{Lanes: []LaneBinding{{Slot: SlotA, Travel: 10}}, Perfect: 1, Great: 2, Good: 3, Poor: 4}, nil)
	if err != nil {
		t.Fatalf("NewNoteLane(empty) error = %v", err)
	}
	if got := empty.Progress(); got != 1 {
		t.Errorf("Progress() = %v for an empty chart, want 1", got)
	}
}

// NL-2: the drawn note/window height maps the timing window onto the lane
// travel, never collapsing below 2px.
func TestNoteLane_WindowHeight(t *testing.T) {
	nl := rectLane(t)
	cases := []struct {
		name         string
		span, travel int
		want         int
	}{
		{"half-scaled", 60, 120, 12}, // 2*12*60/120
		{"tiny travel", 60, 1000, 2},
		{"zero travel", 60, 0, 2},
		{"zero span", 0, 60, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := nl.windowHeight(c.span, c.travel); got != c.want {
				t.Errorf("windowHeight(%d,%d) = %d, want %d", c.span, c.travel, got, c.want)
			}
		})
	}
}

// NL-3: the Guitar-Hero draw path stays a smoke-safe no-op across guards
// (nil dst, empty/narrow rects, empty chart) and paints a live run.
func TestNoteLane_DrawRectBand(t *testing.T) {
	resetSource(t)
	SetSource(newFakeSource())
	nl := rectLane(t)
	img := ebiten.NewImage(80, 60)
	r := image.Rect(0, 0, 80, 60)

	nl.Draw(nil, r, nil, nil, nil)
	nl.Draw(img, image.Rectangle{}, nil, nil, nil)
	nl.Draw(img, image.Rect(0, 0, 1, 60), nil, nil, nil)

	nl.Update() // first note spawned → a rectangle is painted
	nl.Draw(img, r, nil, nil, nil)
}

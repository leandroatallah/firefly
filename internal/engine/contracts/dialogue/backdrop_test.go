package dialogue

import "testing"

func TestBackdropSlots(t *testing.T) {
	tests := []struct {
		name string
		got  BackdropSlot
		want BackdropSlot
	}{
		{name: "left", got: BackdropLeft, want: "left"},
		{name: "center", got: BackdropCenter, want: "center"},
		{name: "right", got: BackdropRight, want: "right"},
		{name: "fullscreen", got: BackdropFullscreen, want: "fullscreen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("slot = %q, want %q", tt.got, tt.want)
			}
		})
	}
}

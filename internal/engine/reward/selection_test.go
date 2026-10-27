package reward

import (
	"reflect"
	"testing"
)

// T-A6 [AC-6]: confirm with no selection grants nothing and leaves the
// controller open — selection alone is never enough.
func TestSelection_ConfirmGatedOnSelection(t *testing.T) {
	tests := []struct {
		name    string
		options []string
	}{
		{"three options", []string{"a", "b", "c"}},
		{"nil options", nil},
		{"empty options", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewSelection(tt.options)

			got, ok := s.Confirm()

			if ok {
				t.Errorf("Confirm() ok = true, want false (no selection yet)")
			}
			if got != "" {
				t.Errorf("Confirm() value = %q, want empty (no selection yet)", got)
			}
			if s.Done() {
				t.Error("Done() = true, want false (confirm gated, still open)")
			}
		})
	}
}

// T-A6b [AC-5, AC-6]: select then confirm returns the picked option and closes
// the controller — the player must pick exactly 1.
func TestSelection_SelectThenConfirm(t *testing.T) {
	s := NewSelection([]string{"a", "b", "c"})

	if !s.Select(1) {
		t.Fatal("Select(1) = false, want true")
	}
	v, ok := s.Confirm()

	if !ok {
		t.Fatal("Confirm() ok = false, want true after selection")
	}
	if v != "b" {
		t.Errorf("Confirm() value = %q, want %q", v, "b")
	}
	if !s.Done() {
		t.Error("Done() = false, want true after confirm")
	}
	if sel, ok := s.Selected(); !ok || sel != "b" {
		t.Errorf("Selected() = (%q, %v), want (%q, true)", sel, ok, "b")
	}
}

// Select rejects out-of-range indices and keeps the prior selection.
func TestSelection_SelectOutOfRangeKeepsPrior(t *testing.T) {
	tests := []struct {
		name  string
		index int
	}{
		{"negative index", -1},
		{"index equals length", 3},
		{"index far past length", 99},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewSelection([]string{"a", "b", "c"})

			if s.Select(tt.index) {
				t.Errorf("Select(%d) = true, want false (out of range)", tt.index)
			}
			if _, ok := s.Selected(); ok {
				t.Errorf("Selected() ok = true after Select(%d), want false", tt.index)
			}
			if _, ok := s.Confirm(); ok {
				t.Errorf("Confirm() ok = true after Select(%d), want false", tt.index)
			}
		})
	}
}

// Reselecting moves the selection; the latest pick is what confirm grants.
func TestSelection_ReselectMovesSelection(t *testing.T) {
	s := NewSelection([]string{"a", "b", "c"})

	if !s.Select(0) {
		t.Fatal("Select(0) = false, want true")
	}
	if !s.Select(2) {
		t.Fatal("Select(2) = false, want true")
	}

	v, ok := s.Confirm()
	if !ok || v != "c" {
		t.Errorf("Confirm() = (%q, %v), want (%q, true)", v, ok, "c")
	}
}

// Reset reopens the controller on a fresh option set — prior done state and
// selection must not leak into the next reward.
func TestSelection_ResetReopensOnNewOptions(t *testing.T) {
	s := NewSelection([]string{"a", "b", "c"})
	if !s.Select(1) {
		t.Fatal("setup: Select(1) = false, want true")
	}
	if _, ok := s.Confirm(); !ok {
		t.Fatal("setup: Confirm() ok = false, want true")
	}

	s.Reset([]string{"x", "y"})

	if s.Done() {
		t.Error("Done() = true after Reset, want false (reopened)")
	}
	if _, ok := s.Selected(); ok {
		t.Error("Selected() ok = true after Reset, want false (selection cleared)")
	}
	if _, ok := s.Confirm(); ok {
		t.Error("Confirm() ok = true after Reset, want false (needs fresh pick)")
	}
	if !s.Select(0) {
		t.Fatal("Select(0) after Reset = false, want true")
	}
	if v, ok := s.Confirm(); !ok || v != "x" {
		t.Errorf("Confirm() after Reset = (%q, %v), want (%q, true)", v, ok, "x")
	}
}

// No-skip invariant [AC-5]: the reward must be claimed — the public method set
// exposes no Skip or Cancel escape hatch.
func TestSelection_NoSkipMethodExists(t *testing.T) {
	typ := reflect.TypeOf(&SelectionController{})
	for _, method := range []string{"Skip", "Cancel"} {
		if _, found := typ.MethodByName(method); found {
			t.Errorf("SelectionController has %s method, want none (no-skip invariant)", method)
		}
	}
}

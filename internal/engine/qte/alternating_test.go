package qte

// Implementation tests for alternating.go: the Alternating fill-bar
// controller over the 118 Meter and 119 mash cadence core. Alternating polls
// the current Source for two slots' JustPressed edges each Update (poll →
// decide valid/error → frames++ → meter.Tick): a press of the expected slot
// scores (flat or cadence gain) and toggles the expectation; a press of the
// other configured slot is an error (no gain, Errors()++, optional Penalty
// drain, expectation unchanged). The cadence clock is cross-slot: the rhythm
// interval is valid A→B→A spacing, so one shared lastPress mirrors
// Mash.press. Input arrives through fakeSource edges cleared between frames;
// source stack drained via resetSource. No real time — frame counts are
// Update() calls.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// altHarness installs a fake source and returns a fresh Alternating + source.
func altHarness(t *testing.T, cfg AlternatingConfig) (*Alternating, *fakeSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeSource()
	SetSource(fs)
	return NewAlternating(cfg), fs
}

// altPressSlot arms a one-frame press edge on s, advances one Update and
// clears the edge (a real KeyboardSource reports JustPressed one frame only).
func altPressSlot(a *Alternating, fs *fakeSource, s Slot) {
	fs.press(s)
	a.Update()
	fs.release(s)
}

// altIdle advances n Updates with no press armed.
func altIdle(a *Alternating, fs *fakeSource, n int) {
	for i := 0; i < n; i++ {
		fs.release(SlotA)
		fs.release(SlotB)
		a.Update()
	}
}

// altPressSpaced lands a press on s spacing frames after the previous one:
// idle updates position the frame counter, then the press Update consumes it.
func altPressSpaced(a *Alternating, fs *fakeSource, spacing int, s Slot) {
	altIdle(a, fs, spacing-1)
	altPressSlot(a, fs, s)
}

// TestAlternating_FlatAlternationFills: alternating A,B,A,B presses add
// Meter.Gain each and clamp at Max; every valid press toggles the expected
// slot.
func TestAlternating_FlatAlternationFills(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 30, Start: 0, Gain: 10},
	})
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() = %v, want SlotA", got)
	}
	for i, slot := range []Slot{SlotA, SlotB, SlotA, SlotB} {
		want := float64((i + 1) * 10)
		if want > 30 {
			want = 30
		}
		altPressSlot(a, fs, slot)
		if got := a.Value(); got != want {
			t.Fatalf("Value() after %d presses = %v, want %v", i+1, got, want)
		}
	}
	if got := a.Value(); got != 30 {
		t.Fatalf("Value() = %v, want 30 (clamped, not 40)", got)
	}
	if got := a.Ratio(); got != 1 {
		t.Fatalf("Ratio() = %v, want 1 at Max", got)
	}
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() after 4 valid presses = %v, want SlotA", got)
	}
}

// TestAlternating_SameKeyRepeatError: repeating the same key is an error —
// no gain, Errors() increments, the expectation does NOT toggle — and the
// following alternation press is valid again.
func TestAlternating_SameKeyRepeatError(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
	})
	altPressSlot(a, fs, SlotA) // valid → 10, expected B
	if got := a.Value(); got != 10 {
		t.Fatalf("Value() after valid A = %v, want 10", got)
	}
	if got := a.Expected(); got != SlotB {
		t.Fatalf("Expected() after valid A = %v, want SlotB", got)
	}

	altPressSlot(a, fs, SlotA) // repeat A while expected B → error
	if got := a.Errors(); got != 1 {
		t.Fatalf("Errors() after repeat = %v, want 1", got)
	}
	if got := a.Value(); got != 10 {
		t.Fatalf("Value() after repeat = %v, want 10 (no gain)", got)
	}
	if got := a.Expected(); got != SlotB {
		t.Fatalf("Expected() after repeat = %v, want SlotB (error does not toggle)", got)
	}

	altPressSlot(a, fs, SlotB) // next alternation valid → 20
	if got := a.Value(); got != 20 {
		t.Fatalf("Value() after valid B = %v, want 20", got)
	}
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() after valid B = %v, want SlotA", got)
	}
}

// TestAlternating_ErrorPenaltyDrain: with Penalty set, each wrong-slot press
// drains the meter by Penalty; the drain clamps at Min; a non-positive
// Penalty still counts errors but never drains.
func TestAlternating_ErrorPenaltyDrain(t *testing.T) {
	t.Run("repeat drains penalty", func(t *testing.T) {
		a, fs := altHarness(t, AlternatingConfig{
			Penalty: 5,
			Meter:   MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		altPressSlot(a, fs, SlotA) // valid → 10, expected B
		altPressSlot(a, fs, SlotA) // repeat → error, drain 5 → 5
		if got := a.Errors(); got != 1 {
			t.Fatalf("Errors() = %v, want 1", got)
		}
		if got := a.Value(); got != 5 {
			t.Fatalf("Value() after penalty = %v, want 5", got)
		}
		if got := a.Expected(); got != SlotB {
			t.Fatalf("Expected() = %v, want SlotB (error does not toggle)", got)
		}
		altPressSlot(a, fs, SlotB) // valid → 15
		if got := a.Value(); got != 15 {
			t.Fatalf("Value() after valid B = %v, want 15", got)
		}
	})

	t.Run("drain clamps at Min", func(t *testing.T) {
		a, fs := altHarness(t, AlternatingConfig{
			Penalty: 200,
			Meter:   MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		altPressSlot(a, fs, SlotA) // → 10
		altPressSlot(a, fs, SlotA) // error, drain 200 → clamp 0
		if got := a.Value(); got != 0 {
			t.Fatalf("Value() = %v, want 0 (clamped at Min)", got)
		}
	})

	t.Run("non-positive penalty counts but never drains", func(t *testing.T) {
		cases := []struct {
			name    string
			penalty float64
		}{
			{"zero", 0},
			{"negative", -5},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				a, fs := altHarness(t, AlternatingConfig{
					Penalty: c.penalty,
					Meter:   MeterConfig{Min: 0, Max: 100, Start: 50, Gain: 10},
				})
				altPressSlot(a, fs, SlotA) // valid → 60
				altPressSlot(a, fs, SlotA) // repeat → error, no drain
				if got := a.Errors(); got != 1 {
					t.Fatalf("Errors() = %v, want 1", got)
				}
				if got := a.Value(); got != 60 {
					t.Fatalf("Value() = %v, want 60 (no drain)", got)
				}
			})
		}
	})
}

// TestAlternating_CadenceCrossSlotBand: cadence bonus measures the spacing
// between VALID presses across slot changes (the A→B rhythm), so the clock is
// shared, not per-slot. Cadence 4, Window 1 → bonus band [3,5]; valid A then
// B spaced 3/4/5 earns Gain*Bonus, spacing 1/2/6 earns base gain. First and
// post-Reset valid presses are always base.
func TestAlternating_CadenceCrossSlotBand(t *testing.T) {
	cfg := AlternatingConfig{
		Mode: GainCadence, Cadence: 4, Window: 1, Bonus: 3,
		Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
	}
	cases := []struct {
		name    string
		spacing int
		want    float64 // value after first A (base 10) + spaced valid B
	}{
		{"exact cadence", 4, 40},
		{"lower window edge", 3, 40},
		{"upper window edge", 5, 40},
		{"past lower edge spam", 2, 20},
		{"past upper edge slow", 6, 20},
		{"consecutive-frame alternating spam", 1, 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, fs := altHarness(t, cfg)
			altPressSlot(a, fs, SlotA) // first valid press: always base → 10
			if got := a.Value(); got != 10 {
				t.Fatalf("first press Value() = %v, want 10 (base, no bonus)", got)
			}
			altPressSpaced(a, fs, c.spacing, SlotB)
			if got := a.Value(); got != c.want {
				t.Fatalf("spacing %d Value() = %v, want %v", c.spacing, got, c.want)
			}
		})
	}

	t.Run("post-Reset valid press is base", func(t *testing.T) {
		a, fs := altHarness(t, cfg)
		altPressSlot(a, fs, SlotA) // → 10
		a.Reset()
		if got := a.Expected(); got != SlotA {
			t.Fatalf("Expected() after Reset = %v, want SlotA", got)
		}
		altPressSpaced(a, fs, 4, SlotA) // exact cadence but post-Reset → base
		if got := a.Value(); got != 10 {
			t.Fatalf("post-Reset Value() = %v, want 10 (base)", got)
		}
	})
}

// TestAlternating_CadenceDisabledMeansFlat: GainCadence with Cadence<=0 falls
// back to flat (every valid press base gain), as does GainFlat even when
// cadence fields are populated.
func TestAlternating_CadenceDisabledMeansFlat(t *testing.T) {
	cases := []struct {
		name string
		cfg  AlternatingConfig
	}{
		{"cadence zero", AlternatingConfig{
			Mode: GainCadence, Cadence: 0, Window: 1, Bonus: 3,
			Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
		}},
		{"cadence negative", AlternatingConfig{
			Mode: GainCadence, Cadence: -4, Window: 1, Bonus: 3,
			Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
		}},
		{"mode zero flat", AlternatingConfig{
			Mode: GainFlat, Cadence: 4, Window: 1, Bonus: 3,
			Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, fs := altHarness(t, c.cfg)
			altPressSlot(a, fs, SlotA)
			altPressSpaced(a, fs, 4, SlotB) // would bonus if cadence active
			if got := a.Value(); got != 20 {
				t.Fatalf("Value() = %v, want 20 (flat: 2 × base gain)", got)
			}
		})
	}
}

// TestAlternating_NegativeWindowClampsToZero: Window < 0 normalizes to 0 —
// the cadence mode stays active but only exact-cadence spacing (dev 0 ≤ 0)
// earns the bonus; off-by-one spacing falls back to base gain.
func TestAlternating_NegativeWindowClampsToZero(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Mode: GainCadence, Cadence: 4, Window: -3, Bonus: 3,
		Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
	})
	altPressSlot(a, fs, SlotA)      // opener: base 10
	altPressSpaced(a, fs, 4, SlotB) // dev 0 <= 0 → bonus: 10 + 30 = 40
	if got := a.Value(); got != 40 {
		t.Fatalf("Value() after exact-cadence press = %v, want 40 (Window -3→0 still bonuses dev 0)", got)
	}
	altPressSpaced(a, fs, 5, SlotA) // dev 1 > 0 → base: 40 + 10 = 50
	if got := a.Value(); got != 50 {
		t.Fatalf("Value() after off-by-one press = %v, want 50 (dev 1 outside window 0)", got)
	}
}

// TestAlternating_BothSlotsSameFrame: when both configured slots are pressed
// in one frame the expected slot wins (counts as a valid press, toggles once)
// and the other press is ignored — one decision per frame, lenient to
// two-handed double-press.
func TestAlternating_BothSlotsSameFrame(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
	})
	fs.press(SlotA)
	fs.press(SlotB)
	a.Update() // expected A wins → valid once
	fs.release(SlotA)
	fs.release(SlotB)
	if got := a.Value(); got != 10 {
		t.Fatalf("Value() = %v, want 10 (single valid press)", got)
	}
	if got := a.Errors(); got != 0 {
		t.Fatalf("Errors() = %v, want 0 (other press ignored)", got)
	}
	if got := a.Expected(); got != SlotB {
		t.Fatalf("Expected() = %v, want SlotB (toggled once)", got)
	}

	altPressSlot(a, fs, SlotB) // next valid alternation → 20
	if got := a.Value(); got != 20 {
		t.Fatalf("Value() after valid B = %v, want 20", got)
	}
}

// TestAlternating_SlotNormalization: invalid First/Second normalize to A/B; a
// custom pair (C,D) alternates correctly and only pair slots are judged —
// pressing a configured slot that is not expected is an error, pressing an
// unconfigured slot is a silent no-op.
func TestAlternating_SlotNormalization(t *testing.T) {
	t.Run("invalid First/Second normalize to A/B", func(t *testing.T) {
		a, fs := altHarness(t, AlternatingConfig{
			First: Slot(99), Second: Slot(99),
			Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		if got := a.Expected(); got != SlotA {
			t.Fatalf("Expected() = %v, want SlotA (invalid → A)", got)
		}
		altPressSlot(a, fs, SlotB) // B while expected A → error
		if got := a.Errors(); got != 1 {
			t.Fatalf("Errors() = %v, want 1", got)
		}
		altPressSlot(a, fs, SlotA) // valid → 10
		if got := a.Value(); got != 10 {
			t.Fatalf("Value() = %v, want 10", got)
		}
	})

	t.Run("custom pair C/D alternates", func(t *testing.T) {
		a, fs := altHarness(t, AlternatingConfig{
			First: SlotC, Second: SlotD,
			Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		if got := a.Expected(); got != SlotC {
			t.Fatalf("Expected() = %v, want SlotC", got)
		}
		altPressSlot(a, fs, SlotC) // valid → 10
		if got := a.Expected(); got != SlotD {
			t.Fatalf("Expected() after C = %v, want SlotD", got)
		}
		altPressSlot(a, fs, SlotD) // valid → 20
		if got := a.Value(); got != 20 {
			t.Fatalf("Value() = %v, want 20", got)
		}
		if got := a.Expected(); got != SlotC {
			t.Fatalf("Expected() after D = %v, want SlotC", got)
		}
	})

	t.Run("wrong configured slot is error", func(t *testing.T) {
		a, fs := altHarness(t, AlternatingConfig{
			First: SlotC, Second: SlotD,
			Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		altPressSlot(a, fs, SlotC) // valid → 10, expected D
		altPressSlot(a, fs, SlotD) // valid → 20, expected C
		altPressSlot(a, fs, SlotD) // D while expected C → error
		if got := a.Errors(); got != 1 {
			t.Fatalf("Errors() = %v, want 1", got)
		}
		if got := a.Value(); got != 20 {
			t.Fatalf("Value() = %v, want 20 (no gain)", got)
		}
	})

	t.Run("unconfigured slot is silent no-op", func(t *testing.T) {
		a, fs := altHarness(t, AlternatingConfig{
			First: SlotC, Second: SlotD,
			Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		altPressSlot(a, fs, SlotA) // A not in the (C,D) pair → ignored
		if got := a.Errors(); got != 0 {
			t.Fatalf("Errors() = %v, want 0 (unconfigured slot ignored)", got)
		}
		if got := a.Value(); got != 0 {
			t.Fatalf("Value() = %v, want 0 (no gain)", got)
		}
		if got := a.Expected(); got != SlotC {
			t.Fatalf("Expected() = %v, want SlotC (unchanged)", got)
		}
	})
}

// TestAlternating_Thresholds75And100OncePerCrossing: absolute thresholds 75
// and 100 fire once on the way up, stay silent while clamped at Max, and
// re-fire after Reset re-arms them. Reset's first press is base gain.
func TestAlternating_Thresholds75And100OncePerCrossing(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10, Thresholds: []float64{75, 100}},
	})
	events := collectMeterEvents(t, a.meter)

	slots := []Slot{SlotA, SlotB}
	for i := 0; i < 12; i++ { // 10 valid presses reach 100, 2 more stay clamped
		altPressSlot(a, fs, slots[i%2])
	}
	wantEvents(t, *events, []ThresholdEvent{up(75), up(100)})
	if got := a.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100", got)
	}

	a.Reset()
	if got := a.Value(); got != 0 {
		t.Fatalf("Value() after Reset = %v, want 0", got)
	}
	if got := a.Errors(); got != 0 {
		t.Fatalf("Errors() after Reset = %v, want 0", got)
	}
	wantEvents(t, *events, []ThresholdEvent{up(75), up(100)}) // Reset fires nothing

	for i := 0; i < 10; i++ { // second climb re-crosses both thresholds once
		altPressSlot(a, fs, slots[i%2])
	}
	wantEvents(t, *events, []ThresholdEvent{up(75), up(100), up(75), up(100)})
}

// TestAlternating_Reset: Reset returns the meter to Start, clears errors,
// restores the expectation to First and drops the cadence clock.
func TestAlternating_Reset(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 40, Gain: 10},
	})
	altPressSlot(a, fs, SlotA) // → 50, expected B
	altPressSlot(a, fs, SlotA) // repeat → error
	if got := a.Errors(); got != 1 {
		t.Fatalf("pre-Reset Errors() = %v, want 1", got)
	}

	a.Reset()
	if got := a.Value(); got != 40 {
		t.Fatalf("Value() after Reset = %v, want 40 (Start)", got)
	}
	if got := a.Errors(); got != 0 {
		t.Fatalf("Errors() after Reset = %v, want 0", got)
	}
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() after Reset = %v, want SlotA (First)", got)
	}

	altPressSlot(a, fs, SlotA) // post-Reset first valid press → base 10
	if got := a.Value(); got != 50 {
		t.Fatalf("Value() after post-Reset press = %v, want 50", got)
	}
}

// TestAlternating_DisabledFreeze: SetEnabled(false) freezes the whole
// controller — valid and wrong presses are both no-ops (no gain, no error, no
// toggle, no value change, no drain); re-enabling resumes normally.
func TestAlternating_DisabledFreeze(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Penalty: 5,
		Meter:   MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
	})
	a.SetEnabled(false)
	altPressSlot(a, fs, SlotA) // valid at expected A → frozen
	altPressSlot(a, fs, SlotB) // wrong slot → frozen
	if got := a.Value(); got != 0 {
		t.Fatalf("Value() while disabled = %v, want 0 (frozen)", got)
	}
	if got := a.Errors(); got != 0 {
		t.Fatalf("Errors() while disabled = %v, want 0", got)
	}
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() while disabled = %v, want SlotA (no toggle)", got)
	}

	a.SetEnabled(true)
	altPressSlot(a, fs, SlotA) // resumes: valid → 10, expected B
	if got := a.Value(); got != 10 {
		t.Fatalf("Value() after re-enable = %v, want 10", got)
	}
	if got := a.Expected(); got != SlotB {
		t.Fatalf("Expected() after re-enable = %v, want SlotB", got)
	}
}

// TestAlternating_ReadState: Value/Ratio delegate to the owned Meter built
// from the nested MeterConfig; Expected reads the normalized first slot.
func TestAlternating_ReadState(t *testing.T) {
	a, _ := altHarness(t, AlternatingConfig{
		First: Slot(99), // normalizes to A
		Meter: MeterConfig{Min: 0, Max: 100, Start: 50},
	})
	if got := a.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 (Start)", got)
	}
	if got := a.Ratio(); got != 0.5 {
		t.Fatalf("Ratio() = %v, want 0.5", got)
	}
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() = %v, want SlotA (normalized First)", got)
	}
	if got := a.Errors(); got != 0 {
		t.Fatalf("Errors() = %v, want 0 at construction", got)
	}

	a.Reset()
	if got := a.Expected(); got != SlotA {
		t.Fatalf("Expected() after Reset = %v, want SlotA", got)
	}
}

// TestAlternating_DrawSmoke: Alternating.Draw delegates to DrawBar(ratio) —
// nil dst is a safe no-op and a half-filled bar over a headless image does
// not panic.
func TestAlternating_DrawSmoke(t *testing.T) {
	a, _ := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 50},
	})
	r := image.Rect(0, 0, 100, 20)
	requireNoPanic(t, "Draw nil dst", func() {
		a.Draw(nil, r, fillNRGBA, trackNRGBA)
	})
	requireNoPanic(t, "Draw half-fill", func() {
		a.Draw(ebiten.NewImage(100, 20), r, fillNRGBA, trackNRGBA)
	})
}

// TestAlternating_OnThresholdDelegates: Alternating forwards the meter's
// crossing handler — a spy installed through the controller's OnThreshold sees
// the valid presses' rising edge exactly once (delegate parity with the M-8
// meter contract; error presses never gain and never fire).
func TestAlternating_OnThresholdDelegates(t *testing.T) {
	a, fs := altHarness(t, AlternatingConfig{
		Meter: MeterConfig{Min: 0, Max: 30, Start: 0, Gain: 10, Thresholds: []float64{25}},
	})
	var events []ThresholdEvent
	a.OnThreshold(func(ev ThresholdEvent) { events = append(events, ev) })
	altPressSlot(a, fs, SlotA) // 10 (valid, expect B)
	altPressSlot(a, fs, SlotA) // error: no gain, threshold untouched
	altPressSlot(a, fs, SlotB) // 20 (valid, expect A)
	altPressSlot(a, fs, SlotA) // 30, crosses 25 once
	wantEvents(t, events, []ThresholdEvent{up(25)})
}

package qte

// Implementation tests for mash.go: the Mash fill-bar controller over the 118
// Meter. Mash polls qte.Current() for a slot's JustPressed edge each Update
// (press → gain → meter.Tick), scores flat or cadence gain, and delegates
// value/decay/thresholds to the owned Meter. Cadence scoring is the step
// model: a press spaced Cadence±Window frames from the previous press earns
// Meter.Gain*Bonus; any other spacing (spam, off-beat) earns Meter.Gain.
// First and post-Reset presses are always base gain. Input arrives through
// fakeSource edges cleared between frames (release); source stack drained via
// resetSource. No real time — frame counts are Update() calls.

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// mashHarness installs a fake source and returns a fresh Mash + that source.
func mashHarness(t *testing.T, cfg MashConfig) (*Mash, *fakeSource) {
	t.Helper()
	resetSource(t)
	fs := newFakeSource()
	SetSource(fs)
	return NewMash(cfg), fs
}

// pressSlot arms a one-frame press edge, advances one Update and clears the
// edge (a real KeyboardSource reports JustPressed for one frame only).
func pressSlot(m *Mash, fs *fakeSource, s Slot) {
	fs.press(s)
	m.Update()
	fs.release(s)
}

// idleFrames advances n Updates with no press armed.
func idleFrames(m *Mash, fs *fakeSource, n int) {
	for i := 0; i < n; i++ {
		fs.release(SlotA)
		m.Update()
	}
}

// pressSpaced lands the next press spacing frames after the previous one:
// idle updates position the frame counter, then the press Update consumes it.
func pressSpaced(m *Mash, fs *fakeSource, spacing int) {
	idleFrames(m, fs, spacing-1)
	pressSlot(m, fs, SlotA)
}

// TestMash_FlatFillClampDrain: flat mode fills Meter.Gain per press, clamps
// at Max, drains only after IdleGrace idle frames, and a press resets the
// drain.
func TestMash_FlatFillClampDrain(t *testing.T) {
	m, fs := mashHarness(t, MashConfig{
		Meter: MeterConfig{Min: 0, Max: 30, Start: 0, Gain: 10, IdleMode: IdleDrain, IdleGrace: 2, Decay: 10},
	})
	for i := 0; i < 4; i++ {
		pressSlot(m, fs, SlotA) // 10, 20, 30, clamp 30
	}
	if got := m.Value(); got != 30 {
		t.Fatalf("Value() after 4 presses = %v, want 30 (clamped, not 40)", got)
	}
	if got := m.Ratio(); got != 1 {
		t.Fatalf("Ratio() = %v, want 1 at Max", got)
	}

	idleFrames(m, fs, 2) // idleFrames 2 then 3; drain starts when > grace 2
	if got := m.Value(); got != 20 {
		t.Fatalf("Value() after 2 idle frames = %v, want 20", got)
	}

	pressSlot(m, fs, SlotA) // press resets idle counter → back to Max
	if got := m.Value(); got != 30 {
		t.Fatalf("Value() after press = %v, want 30 (press resets drain)", got)
	}
}

// TestMash_CadenceScoring: second-press gain depends on spacing from the
// first press. Cadence 4, Window 1 → bonus band [3,5]; spacing 3/4/5 is
// Gain*Bonus, spacing 1/2/6 is base gain (spam and off-beat miss).
func TestMash_CadenceScoring(t *testing.T) {
	cfg := MashConfig{
		Mode: GainCadence, Cadence: 4, Window: 1, Bonus: 3,
		Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
	}
	cases := []struct {
		name    string
		spacing int
		want    float64 // value after first (base 10) + spaced press
	}{
		{"exact cadence", 4, 40},
		{"lower window edge", 3, 40},
		{"upper window edge", 5, 40},
		{"past lower edge spam", 2, 20},
		{"past upper edge slow", 6, 20},
		{"consecutive-frame spam", 1, 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, fs := mashHarness(t, cfg)
			pressSlot(m, fs, SlotA) // first press: always base → 10
			if got := m.Value(); got != 10 {
				t.Fatalf("first press Value() = %v, want 10 (base, no bonus)", got)
			}
			pressSpaced(m, fs, c.spacing)
			if got := m.Value(); got != c.want {
				t.Fatalf("spacing %d Value() = %v, want %v", c.spacing, got, c.want)
			}
		})
	}
}

// TestMash_CadenceWindowZeroExactOnly: Window 0 narrows the band to exactly
// Cadence; spacing Cadence+1 falls to base.
func TestMash_CadenceWindowZeroExactOnly(t *testing.T) {
	cfg := MashConfig{
		Mode: GainCadence, Cadence: 4, Window: 0, Bonus: 3,
		Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
	}
	t.Run("exact cadence bonuses", func(t *testing.T) {
		m, fs := mashHarness(t, cfg)
		pressSlot(m, fs, SlotA)
		pressSpaced(m, fs, 4)
		if got := m.Value(); got != 40 {
			t.Fatalf("Value() = %v, want 40 (exact cadence, Gain*Bonus)", got)
		}
	})
	t.Run("one frame off is base", func(t *testing.T) {
		m, fs := mashHarness(t, cfg)
		pressSlot(m, fs, SlotA)
		pressSpaced(m, fs, 5)
		if got := m.Value(); got != 20 {
			t.Fatalf("Value() = %v, want 20 (off-cadence base)", got)
		}
	})
}

// TestMash_CadenceNormalization: negative Window and sub-1 Bonus normalize
// (Window→0 exact-only, Bonus→1 neutral); post-Reset and post-first presses
// are base gain even at exact cadence.
func TestMash_CadenceNormalization(t *testing.T) {
	cfg := MashConfig{
		Mode: GainCadence, Cadence: 4, Window: -2, Bonus: 0.5,
		Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
	}
	m, fs := mashHarness(t, cfg)
	pressSlot(m, fs, SlotA) // base 10
	m.Reset()
	if got := m.Value(); got != 0 {
		t.Fatalf("Value() after Reset = %v, want 0 (Start)", got)
	}
	pressSpaced(m, fs, 4) // exact cadence but post-Reset → base
	if got := m.Value(); got != 10 {
		t.Fatalf("post-Reset Value() = %v, want 10 (base; Window -2→0, Bonus 0.5→1)", got)
	}
}

// TestMash_CadenceDisabledMeansFlat: GainCadence with Cadence<=0 falls back
// to flat (every press base gain), as does the zero-value GainFlat mode even
// when cadence fields are populated.
func TestMash_CadenceDisabledMeansFlat(t *testing.T) {
	cases := []struct {
		name string
		cfg  MashConfig
	}{
		{"cadence zero", MashConfig{
			Mode: GainCadence, Cadence: 0, Window: 1, Bonus: 3,
			Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
		}},
		{"cadence negative", MashConfig{
			Mode: GainCadence, Cadence: -4, Window: 1, Bonus: 3,
			Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
		}},
		{"mode zero flat", MashConfig{
			Mode: GainFlat, Cadence: 4, Window: 1, Bonus: 3,
			Meter: MeterConfig{Min: 0, Max: 1000, Start: 0, Gain: 10},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, fs := mashHarness(t, c.cfg)
			pressSlot(m, fs, SlotA)
			pressSpaced(m, fs, 4) // would bonus if cadence active
			if got := m.Value(); got != 20 {
				t.Fatalf("Value() = %v, want 20 (flat: 2 × base gain)", got)
			}
		})
	}
}

// TestMash_Thresholds75And100OncePerCrossing: absolute thresholds 75 and 100
// fire once on the way up, stay silent while clamped at Max, and re-fire
// after Reset re-arms them. Reset's first press is base gain.
func TestMash_Thresholds75And100OncePerCrossing(t *testing.T) {
	m, fs := mashHarness(t, MashConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10, Thresholds: []float64{75, 100}},
	})
	events := collectMeterEvents(t, m.meter)

	for i := 0; i < 12; i++ { // 10 presses reach 100, 2 more stay clamped
		pressSlot(m, fs, SlotA)
	}
	wantEvents(t, *events, []ThresholdEvent{up(75), up(100)})
	if got := m.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100", got)
	}

	m.Reset()
	if got := m.Value(); got != 0 {
		t.Fatalf("Value() after Reset = %v, want 0", got)
	}
	wantEvents(t, *events, []ThresholdEvent{up(75), up(100)}) // Reset fires nothing

	pressSlot(m, fs, SlotA)
	if got := m.Value(); got != 10 {
		t.Fatalf("post-Reset press Value() = %v, want 10 (base)", got)
	}
	for i := 0; i < 9; i++ { // 9 more → 100: both thresholds re-cross once
		pressSlot(m, fs, SlotA)
	}
	wantEvents(t, *events, []ThresholdEvent{up(75), up(100), up(75), up(100)})
}

// TestMash_SlotFiltering: zero-value Slot defaults to SlotA (SlotB presses
// ignored); an explicit slot in config is honored; an invalid slot normalizes
// to SlotA.
func TestMash_SlotFiltering(t *testing.T) {
	t.Run("default SlotA ignores SlotB", func(t *testing.T) {
		m, fs := mashHarness(t, MashConfig{
			Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		pressSlot(m, fs, SlotB)
		if got := m.Value(); got != 0 {
			t.Fatalf("Value() after SlotB press = %v, want 0", got)
		}
		pressSlot(m, fs, SlotA)
		if got := m.Value(); got != 10 {
			t.Fatalf("Value() after SlotA press = %v, want 10", got)
		}
	})

	t.Run("custom slot honored", func(t *testing.T) {
		m, fs := mashHarness(t, MashConfig{
			Slot: SlotC, Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		pressSlot(m, fs, SlotA)
		if got := m.Value(); got != 0 {
			t.Fatalf("Value() after SlotA press = %v, want 0 (slot is C)", got)
		}
		pressSlot(m, fs, SlotC)
		if got := m.Value(); got != 10 {
			t.Fatalf("Value() after SlotC press = %v, want 10", got)
		}
	})

	t.Run("invalid slot normalizes to SlotA", func(t *testing.T) {
		m, fs := mashHarness(t, MashConfig{
			Slot: Slot(99), Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
		})
		pressSlot(m, fs, SlotA)
		if got := m.Value(); got != 10 {
			t.Fatalf("Value() after SlotA press = %v, want 10 (Slot(99)→SlotA)", got)
		}
	})
}

// TestMash_DisabledFreezes: SetEnabled(false) makes presses no-ops (value
// frozen, no drain/events); re-enabling resumes normal gain.
func TestMash_DisabledFreezes(t *testing.T) {
	m, fs := mashHarness(t, MashConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 10},
	})
	m.SetEnabled(false)
	pressSlot(m, fs, SlotA)
	pressSlot(m, fs, SlotA)
	if got := m.Value(); got != 0 {
		t.Fatalf("Value() while disabled = %v, want 0 (frozen)", got)
	}
	m.SetEnabled(true)
	pressSlot(m, fs, SlotA)
	if got := m.Value(); got != 10 {
		t.Fatalf("Value() after re-enable = %v, want 10", got)
	}
}

// TestMash_ValueRatioForward: Value/Ratio delegate to the owned Meter built
// from the nested MeterConfig.
func TestMash_ValueRatioForward(t *testing.T) {
	m, _ := mashHarness(t, MashConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 50},
	})
	if got := m.Value(); got != 50 {
		t.Fatalf("Value() = %v, want 50 (Start)", got)
	}
	if got := m.Ratio(); got != 0.5 {
		t.Fatalf("Ratio() = %v, want 0.5", got)
	}
}

// TestMash_DrawSmoke: Mash.Draw delegates to DrawBar(ratio) — nil dst is a
// safe no-op and a half-filled bar over a headless image does not panic.
func TestMash_DrawSmoke(t *testing.T) {
	m, _ := mashHarness(t, MashConfig{
		Meter: MeterConfig{Min: 0, Max: 100, Start: 50},
	})
	r := image.Rect(0, 0, 100, 20)
	requireNoPanic(t, "Draw nil dst", func() {
		m.Draw(nil, r, fillNRGBA, trackNRGBA)
	})
	requireNoPanic(t, "Draw half-fill", func() {
		m.Draw(ebiten.NewImage(100, 20), r, fillNRGBA, trackNRGBA)
	})
}

// TestMash_OnThresholdDelegates: Mash forwards the meter's crossing handler —
// a spy installed through the controller's OnThreshold sees Add's rising edge
// exactly once (delegate parity with the M-8 meter contract).
func TestMash_OnThresholdDelegates(t *testing.T) {
	m, fs := mashHarness(t, MashConfig{
		Meter: MeterConfig{Min: 0, Max: 30, Start: 0, Gain: 10, Thresholds: []float64{25}},
	})
	var events []ThresholdEvent
	m.OnThreshold(func(ev ThresholdEvent) { events = append(events, ev) })
	pressSlot(m, fs, SlotA) // 10
	pressSlot(m, fs, SlotA) // 20
	pressSlot(m, fs, SlotA) // 30, crosses 25 once
	wantEvents(t, events, []ThresholdEvent{up(25)})
}

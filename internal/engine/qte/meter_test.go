package qte

// Red-phase tests for SPEC §2 meter.go (AC-6, AC-7). Meter is a bounded
// [Min,Max] value mutated only through the frame-quantized API (Add/Tick/
// Set/Reset); thresholds fire exactly once per side flip via an armed-above
// map (no retroactive fires). Triples M-1..M-11 plus the Behavioral-Edge-Case
// coverage: clamp at bounds, hold-vs-drain idle modes, IdleGrace delay,
// disabled freeze, Set() hard-set, nil OnThreshold, negative IdleGrace
// normalization, Ratio().

import (
	"testing"
)

// collectMeterEvents wires m.OnThreshold to a growing slice and returns it.
func collectMeterEvents(t *testing.T, m *Meter) *[]ThresholdEvent {
	t.Helper()
	events := &[]ThresholdEvent{}
	m.OnThreshold(func(ev ThresholdEvent) {
		*events = append(*events, ev)
	})
	return events
}

// wantEvents asserts the collected threshold events exactly match want.
// Compared elementwise so an empty collected slice equals a nil want (both
// mean "no events fired").
func wantEvents(t *testing.T, got, want []ThresholdEvent) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %+v, want %+v", got, want)
		}
	}
}

func up(v float64) ThresholdEvent   { return ThresholdEvent{Value: v, Direction: ThresholdUp} }
func down(v float64) ThresholdEvent { return ThresholdEvent{Value: v, Direction: ThresholdDown} }

// M-1 [AC-6]: Add overshoots Max → clamps to 100, not 120. Ratio reflects the
// clamped value.
func TestMeter_AddClampsAtMax(t *testing.T) {
	m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 30})
	for i := 0; i < 4; i++ {
		m.Add()
	}
	if got := m.Value(); got != 100 {
		t.Fatalf("Value() = %v, want 100 (clamped, not 120)", got)
	}
	if got := m.Ratio(); got != 1 {
		t.Fatalf("Ratio() = %v, want 1 at Max", got)
	}
}

// M-2 [AC-6 edge]: Add with Gain<=0 is a no-op — value unchanged AND the
// idle counter is not reset (IsIdle stays true across the Add).
func TestMeter_AddNonPositiveGainNoop(t *testing.T) {
	cases := []struct {
		name string
		gain float64
	}{
		{"gain zero", 0},
		{"gain negative", -5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := NewMeter(MeterConfig{
				Min: 0, Max: 100, Start: 50, Gain: c.gain,
				IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
			})
			m.Tick() // idleFrames=1 > grace 0 → drain to 40
			if got := m.Value(); got != 40 {
				t.Fatalf("pre-Add Value() = %v, want 40", got)
			}
			if !m.IsIdle() {
				t.Fatal("pre-Add IsIdle() = false, want true")
			}
			m.Add()
			if got := m.Value(); got != 40 {
				t.Fatalf("post-Add Value() = %v, want 40 (no-op)", got)
			}
			if !m.IsIdle() {
				t.Fatal("post-Add IsIdle() = false, want true (idleFrames must not reset)")
			}
		})
	}
}

// M-3 [AC-6 edge]: Tick never drains when Decay<=0 (IdleDrain) or when the
// mode is IdleHold. Also pins IsIdle at construction: IdleDrain + grace 0
// starts idleFrames=0 → not idle.
func TestMeter_TickNoDecayOrIdleHold(t *testing.T) {
	t.Run("decay zero IdleDrain", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 60, IdleMode: IdleDrain, Decay: 0})
		for i := 0; i < 5; i++ {
			m.Tick()
		}
		if got := m.Value(); got != 60 {
			t.Fatalf("Value() = %v, want 60 (Decay 0 never drains)", got)
		}
	})

	t.Run("IdleHold with decay", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 60, IdleMode: IdleHold, Decay: 10})
		if m.IsIdle() {
			t.Fatal("IsIdle() = true at construction, want false")
		}
		for i := 0; i < 5; i++ {
			m.Tick()
		}
		if got := m.Value(); got != 60 {
			t.Fatalf("Value() = %v, want 60 (IdleHold never drains)", got)
		}
	})
}

// M-4 [AC-7]: rising and falling edges both fire, exactly once per flip.
// Start 0 < th 50; Add → 60 fires Up; drain 60 → 40 fires Down; further
// drain below 50 fires nothing.
func TestMeter_ThresholdCrossingUpDown(t *testing.T) {
	m := NewMeter(MeterConfig{
		Min: 0, Max: 100, Start: 0, Gain: 60,
		IdleMode: IdleDrain, IdleGrace: 0, Decay: 20,
		Thresholds: []float64{50},
	})
	events := collectMeterEvents(t, m)

	m.Add()
	wantEvents(t, *events, []ThresholdEvent{up(50)})

	m.Tick() // 60 → 40: Down once
	wantEvents(t, *events, []ThresholdEvent{up(50), down(50)})

	m.Tick() // 40 → 20: already below, nothing
	m.Tick() // 20 → 0 clamp
	wantEvents(t, *events, []ThresholdEvent{up(50), down(50)})
}

// M-5 [AC-7 edge]: threshold at Max with an overshooting Add fires Up once;
// further Adds while clamped at Max stay silent (Behavioral Edge Case 3).
func TestMeter_ThresholdAtMaxOnce(t *testing.T) {
	m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 200, Thresholds: []float64{100}})
	events := collectMeterEvents(t, m)

	m.Add()
	wantEvents(t, *events, []ThresholdEvent{up(100)})

	m.Add() // still clamped at 100, above side still armed
	m.Add()
	wantEvents(t, *events, []ThresholdEvent{up(100)})
}

// M-6 [AC-7 edge]: a threshold the start value already passed is armed
// WITHOUT firing (no retroactive events); the falling edge fires later
// (Behavioral Edge Case 5).
func TestMeter_NoRetroactiveEvent(t *testing.T) {
	m := NewMeter(MeterConfig{
		Min: 0, Max: 100, Start: 80,
		IdleMode: IdleDrain, IdleGrace: 0, Decay: 20,
		Thresholds: []float64{50},
	})
	events := collectMeterEvents(t, m)

	wantEvents(t, *events, nil) // construction fires nothing

	m.Tick() // 80 → 60
	m.Tick() // 60 → 40: Down once
	wantEvents(t, *events, []ThresholdEvent{down(50)})
}

// M-7 [AC-6 edge]: drain clamps at Min — value reaches 0, stays 0, and no
// event fires below Min (Behavioral Edge Case 4).
func TestMeter_DrainClampsAtMin(t *testing.T) {
	m := NewMeter(MeterConfig{
		Min: 0, Max: 100, Start: 40,
		IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
		Thresholds: []float64{50},
	})
	events := collectMeterEvents(t, m)

	for i := 0; i < 5; i++ {
		m.Tick()
	}
	if got := m.Value(); got != 0 {
		t.Fatalf("Value() = %v, want 0 (clamped at Min)", got)
	}
	m.Tick()
	if got := m.Value(); got != 0 {
		t.Fatalf("Value() = %v after extra Tick, want 0 (stays at Min)", got)
	}
	wantEvents(t, *events, nil)
}

// M-8 [AC-6 edge]: disabled Meter freezes — Tick/Set/Add are no-ops, no
// events, no drain, value frozen (Behavioral Edge Case 4; SetEnabled(false)
// freezes Set() too per SPEC §2).
func TestMeter_DisabledFreezes(t *testing.T) {
	m := NewMeter(MeterConfig{
		Min: 0, Max: 100, Start: 75, Gain: 20,
		IdleMode: IdleDrain, IdleGrace: 0, Decay: 20,
		Thresholds: []float64{50},
	})
	events := collectMeterEvents(t, m)

	m.SetEnabled(false)
	m.Tick() // would drain toward/cross 50
	m.Tick()
	m.Set(10) // no-op while disabled
	m.Add()   // no-op while disabled

	if got := m.Value(); got != 75 {
		t.Fatalf("Value() = %v, want 75 (frozen)", got)
	}
	if m.IsIdle() {
		t.Fatal("IsIdle() = true while disabled, want false (Tick no-op)")
	}
	wantEvents(t, *events, nil)

	// Re-enable resumes the drain path.
	m.SetEnabled(true)
	m.Tick() // idleFrames=1 > grace 0 → 75-20 = 55
	if got := m.Value(); got != 55 {
		t.Fatalf("after re-enable Value() = %v, want 55", got)
	}
}

// M-9 [AC-7 edge]: IdleHold with Decay>0 never drains and never fires
// (Behavioral Edge Case 4, hold mode).
func TestMeter_IdleHoldNeverDrains(t *testing.T) {
	m := NewMeter(MeterConfig{
		Min: 0, Max: 100, Start: 60,
		IdleMode: IdleHold, IdleGrace: 0, Decay: 10,
		Thresholds: []float64{50},
	})
	events := collectMeterEvents(t, m)

	for i := 0; i < 5; i++ {
		m.Tick()
	}
	if got := m.Value(); got != 60 {
		t.Fatalf("Value() = %v, want 60 (IdleHold)", got)
	}
	wantEvents(t, *events, nil)
}

// M-10 [AC-6]: IdleGrace 3 defers drain until idleFrames exceeds the grace;
// Add resets the idle counter.
func TestMeter_IdleGraceDrainDelay(t *testing.T) {
	t.Run("no drain inside grace, drains on 4th tick", func(t *testing.T) {
		m := NewMeter(MeterConfig{
			Min: 0, Max: 100, Start: 100,
			IdleMode: IdleDrain, IdleGrace: 3, Decay: 10,
		})
		for i := 0; i < 3; i++ {
			m.Tick()
		}
		if got := m.Value(); got != 100 {
			t.Fatalf("Value() after 3 Ticks = %v, want 100 (within grace)", got)
		}
		if m.IsIdle() {
			t.Fatal("IsIdle() after 3 Ticks = true, want false (idleFrames == grace)")
		}
		m.Tick() // idleFrames=4 > 3 → drains once
		if got := m.Value(); got != 90 {
			t.Fatalf("Value() after 4th Tick = %v, want 90", got)
		}
	})

	t.Run("Add resets idle counter", func(t *testing.T) {
		m := NewMeter(MeterConfig{
			Min: 0, Max: 100, Start: 100, Gain: 10,
			IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
		})
		m.Tick() // drain → 90
		if got := m.Value(); got != 90 {
			t.Fatalf("Value() after Tick = %v, want 90", got)
		}
		if !m.IsIdle() {
			t.Fatal("IsIdle() = false before Add, want true")
		}
		m.Add() // resets idleFrames, value clamped back to 100
		if got := m.Value(); got != 100 {
			t.Fatalf("Value() after Add = %v, want 100", got)
		}
		if m.IsIdle() {
			t.Fatal("IsIdle() = true after Add, want false (idle reset)")
		}
		m.Tick() // idleFrames=1 > 0 → drains again
		if got := m.Value(); got != 90 {
			t.Fatalf("Value() after post-Add Tick = %v, want 90", got)
		}
	})
}

// M-11 [AC-7]: two thresholds crossed in one Add fire ascending, each once;
// Reset re-arms without firing and drops back to Start.
func TestMeter_TwoThresholdsAscendingResetQuiet(t *testing.T) {
	m := NewMeter(MeterConfig{
		Min: 0, Max: 100, Start: 0, Gain: 200,
		Thresholds: []float64{30, 70},
	})
	events := collectMeterEvents(t, m)

	m.Add()
	wantEvents(t, *events, []ThresholdEvent{up(30), up(70)})

	m.Reset()
	if got := m.Value(); got != 0 {
		t.Fatalf("Value() after Reset = %v, want 0 (Start)", got)
	}
	wantEvents(t, *events, []ThresholdEvent{up(30), up(70)}) // Reset fires nothing

	m.Add() // second climb fires again
	wantEvents(t, *events, []ThresholdEvent{up(30), up(70), up(30), up(70)})
}

// Extra edge coverage for the exported Meter surface beyond the compact
// triples: Ratio midpoint, Set() clamp + idle reset, nil OnThreshold drops
// events, negative IdleGrace normalizes to 0, Max<=Min normalization.
func TestMeter_ExtraExportedSurface(t *testing.T) {
	t.Run("Ratio midpoint", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 50, Max: 100, Start: 75})
		if got := m.Ratio(); got != 0.5 {
			t.Fatalf("Ratio() = %v, want 0.5", got)
		}
	})

	t.Run("Set clamps and resets idle", func(t *testing.T) {
		m := NewMeter(MeterConfig{
			Min: 0, Max: 100, Start: 50,
			IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
		})
		m.Tick() // → 40, idleFrames=1
		if !m.IsIdle() {
			t.Fatal("IsIdle() = false before Set, want true")
		}
		m.Set(150) // hard-set above Max clamps
		if got := m.Value(); got != 100 {
			t.Fatalf("Value() after Set(150) = %v, want 100", got)
		}
		if m.IsIdle() {
			t.Fatal("IsIdle() = true after Set, want false (idle reset)")
		}
		m.Set(-5) // hard-set below Min clamps
		if got := m.Value(); got != 0 {
			t.Fatalf("Value() after Set(-5) = %v, want 0", got)
		}
	})

	t.Run("OnThreshold nil drops events", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 0, Gain: 60, Thresholds: []float64{50}})
		m.OnThreshold(nil)
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Add with nil OnThreshold panicked: %v", r)
			}
		}()
		m.Add()
		if got := m.Value(); got != 60 {
			t.Fatalf("Value() = %v, want 60", got)
		}
	})

	t.Run("negative IdleGrace normalizes to zero", func(t *testing.T) {
		m := NewMeter(MeterConfig{
			Min: 0, Max: 100, Start: 60,
			IdleMode: IdleDrain, IdleGrace: -1, Decay: 10,
		})
		if m.IsIdle() {
			t.Fatal("IsIdle() = true at rest with IdleGrace -1, want false (normalized to 0)")
		}
		m.Tick() // idleFrames=1 > 0 → drains immediately
		if got := m.Value(); got != 50 {
			t.Fatalf("Value() after Tick = %v, want 50", got)
		}
	})

	t.Run("Max<=Min normalizes to Max=Min+1", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 10, Max: 10, Start: 5, Gain: 100})
		if got := m.Value(); got != 10 {
			t.Fatalf("Start clamped Value() = %v, want 10", got)
		}
		m.Add() // 10 + 100 → clamp at Max=Min+1=11
		if got := m.Value(); got != 11 {
			t.Fatalf("Value() after Add = %v, want 11 (Max normalized to Min+1)", got)
		}
	})
}

// AddAmount cases (119 mash cadence seam): additive gain with clamp via
// mutate; v<=0 no-op WITHOUT idle reset (mirrors Add's M-2 Gain<=0
// guarantee); disabled freeze; valid add resets the idle counter.
func TestMeter_AddAmount(t *testing.T) {
	t.Run("clamps at Max", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 0})
		for i := 0; i < 4; i++ {
			m.AddAmount(30)
		}
		if got := m.Value(); got != 100 {
			t.Fatalf("Value() = %v, want 100 (clamped, not 120)", got)
		}
	})

	t.Run("non-positive v no-op and keeps idle", func(t *testing.T) {
		cases := []struct {
			name string
			v    float64
		}{
			{"zero", 0},
			{"negative", -5},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				m := NewMeter(MeterConfig{
					Min: 0, Max: 100, Start: 50,
					IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
				})
				m.Tick() // drain to 40, idleFrames=1 > grace 0
				if !m.IsIdle() {
					t.Fatal("pre-add IsIdle() = false, want true")
				}
				m.AddAmount(c.v)
				if got := m.Value(); got != 40 {
					t.Fatalf("post-add Value() = %v, want 40 (no-op)", got)
				}
				if !m.IsIdle() {
					t.Fatal("post-add IsIdle() = false, want true (idleFrames must not reset)")
				}
			})
		}
	})

	t.Run("disabled freezes", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 0})
		m.SetEnabled(false)
		m.AddAmount(10)
		if got := m.Value(); got != 0 {
			t.Fatalf("Value() while disabled = %v, want 0 (frozen)", got)
		}
	})

	t.Run("valid add resets idle", func(t *testing.T) {
		m := NewMeter(MeterConfig{
			Min: 0, Max: 100, Start: 50,
			IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
		})
		m.Tick() // → 40, idle
		m.AddAmount(20)
		if got := m.Value(); got != 60 {
			t.Fatalf("Value() = %v, want 60", got)
		}
		if m.IsIdle() {
			t.Fatal("IsIdle() = true after AddAmount, want false (idle reset)")
		}
	})

	t.Run("fires threshold crossings via mutate", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 0, Thresholds: []float64{50}})
		events := collectMeterEvents(t, m)
		m.AddAmount(60) // crosses 50 up, clamps none
		wantEvents(t, *events, []ThresholdEvent{up(50)})
		m.AddAmount(-60) // no-op, stays above
		wantEvents(t, *events, []ThresholdEvent{up(50)})
	})
}

// Drain cases (123 alternating-mash penalty seam): symmetric subtractive
// counterpart to AddAmount — subtracts v through mutate with the same guards;
// no-op while disabled or when v<=0 WITHOUT idle reset (mirrors AddAmount's
// v<=0 guarantee); a valid drain resets the idle counter; clamps at Min.
func TestMeter_Drain(t *testing.T) {
	t.Run("subtracts amount", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 50})
		m.Drain(30)
		if got := m.Value(); got != 20 {
			t.Fatalf("Value() = %v, want 20", got)
		}
	})

	t.Run("clamps at Min", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 40})
		m.Drain(100) // would underflow → clamp at Min 0
		if got := m.Value(); got != 0 {
			t.Fatalf("Value() = %v, want 0 (clamped, not -60)", got)
		}
		m.Drain(10) // stays clamped at Min
		if got := m.Value(); got != 0 {
			t.Fatalf("Value() after extra Drain = %v, want 0 (stays at Min)", got)
		}
	})

	t.Run("non-positive v no-op and keeps idle", func(t *testing.T) {
		cases := []struct {
			name string
			v    float64
		}{
			{"zero", 0},
			{"negative", -5},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				m := NewMeter(MeterConfig{
					Min: 0, Max: 100, Start: 50,
					IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
				})
				m.Tick() // drain to 40, idleFrames=1 > grace 0
				if !m.IsIdle() {
					t.Fatal("pre-drain IsIdle() = false, want true")
				}
				m.Drain(c.v)
				if got := m.Value(); got != 40 {
					t.Fatalf("post-drain Value() = %v, want 40 (no-op)", got)
				}
				if !m.IsIdle() {
					t.Fatal("post-drain IsIdle() = false, want true (idleFrames must not reset)")
				}
			})
		}
	})

	t.Run("disabled freezes", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 50})
		m.SetEnabled(false)
		m.Drain(10)
		if got := m.Value(); got != 50 {
			t.Fatalf("Value() while disabled = %v, want 50 (frozen)", got)
		}
	})

	t.Run("valid drain resets idle", func(t *testing.T) {
		m := NewMeter(MeterConfig{
			Min: 0, Max: 100, Start: 50,
			IdleMode: IdleDrain, IdleGrace: 0, Decay: 10,
		})
		m.Tick() // → 40, idle
		if !m.IsIdle() {
			t.Fatal("pre-drain IsIdle() = false, want true")
		}
		m.Drain(10)
		if got := m.Value(); got != 30 {
			t.Fatalf("Value() = %v, want 30", got)
		}
		if m.IsIdle() {
			t.Fatal("IsIdle() = true after Drain, want false (idle reset)")
		}
	})

	t.Run("fires threshold crossings via mutate", func(t *testing.T) {
		m := NewMeter(MeterConfig{Min: 0, Max: 100, Start: 60, Thresholds: []float64{50}})
		events := collectMeterEvents(t, m)
		m.Drain(20) // crosses 50 down
		wantEvents(t, *events, []ThresholdEvent{{Value: 50, Direction: ThresholdDown}})
		m.Drain(0) // no-op, stays below
		wantEvents(t, *events, []ThresholdEvent{{Value: 50, Direction: ThresholdDown}})
	})
}

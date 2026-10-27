package qte

import "sort"

// IdleMode controls whether a Meter drains while idle.
type IdleMode int

const (
	// IdleHold never drains (zero-value safe).
	IdleHold IdleMode = iota
	// IdleDrain drains Decay per frame after IdleGrace idle frames.
	IdleDrain
)

// ThresholdDir is the direction of a threshold crossing.
type ThresholdDir int

const (
	ThresholdUp ThresholdDir = iota
	ThresholdDown
)

// ThresholdEvent reports a single threshold crossing. Value is the threshold
// itself, clamped into [Min,Max] at construction.
type ThresholdEvent struct {
	Value     float64
	Direction ThresholdDir
}

// ThresholdFunc receives threshold crossings as they happen.
type ThresholdFunc func(ThresholdEvent)

// MeterConfig normalizes into a bounded [Min,Max] value meter.
type MeterConfig struct {
	Min, Max   float64
	Start      float64
	Gain       float64 // per Add(); <=0 → Add no-op
	IdleMode   IdleMode
	IdleGrace  int     // idle frames before drain; <0 → 0
	Decay      float64 // per-frame drain; <=0 → never drains
	Thresholds []float64
}

// Meter is a bounded, frame-quantized value that fires threshold events
// exactly once per side flip.
type Meter struct {
	cfg        MeterConfig
	value      float64
	idleFrames int
	enabled    bool
	above      map[float64]bool
	h          ThresholdFunc
}

// NewMeter builds a normalized meter: Max<=Min → Max=Min+1; Start clamped to
// [Min,Max]; thresholds deduped, ascending and clamped into [Min,Max]; each
// threshold's initial side is armed without firing (no retroactive events).
func NewMeter(cfg MeterConfig) *Meter {
	if cfg.IdleGrace < 0 {
		cfg.IdleGrace = 0
	}
	if cfg.Max <= cfg.Min {
		cfg.Max = cfg.Min + 1
	}
	cfg.Thresholds = normalizeThresholds(cfg.Thresholds, cfg.Min, cfg.Max)

	m := &Meter{
		cfg:     cfg,
		enabled: true,
		above:   make(map[float64]bool, len(cfg.Thresholds)),
	}
	m.value = clamp(cfg.Start, cfg.Min, cfg.Max)
	for _, th := range cfg.Thresholds {
		m.above[th] = m.value >= th
	}
	return m
}

// Value returns the current bounded value.
func (m *Meter) Value() float64 { return m.value }

// Ratio returns (value-Min)/(Max-Min).
func (m *Meter) Ratio() float64 {
	return (m.value - m.cfg.Min) / (m.cfg.Max - m.cfg.Min)
}

// Add applies Gain. No-op while disabled or when Gain<=0; resets the idle
// counter.
func (m *Meter) Add() {
	if !m.enabled || m.cfg.Gain <= 0 {
		return
	}
	m.idleFrames = 0
	m.mutate(m.value + m.cfg.Gain)
}

// AddAmount adds v to the value. No-op while disabled or when v<=0 (idle
// counter NOT reset — mirrors Add's Gain<=0 guarantee). Resets idle otherwise.
func (m *Meter) AddAmount(v float64) {
	if !m.enabled || v <= 0 {
		return
	}
	m.idleFrames = 0
	m.mutate(m.value + v)
}

// Drain subtracts v from the value. No-op while disabled or when v<=0 (idle
// counter NOT reset — mirrors AddAmount's v<=0 guarantee). A valid drain
// resets idle and clamps at Min through mutate.
func (m *Meter) Drain(v float64) {
	if !m.enabled || v <= 0 {
		return
	}
	m.idleFrames = 0
	m.mutate(m.value - v)
}

// Tick advances one frame: increments the idle counter and drains once when
// IdleDrain, Decay>0 and idleFrames exceeds IdleGrace.
func (m *Meter) Tick() {
	if !m.enabled {
		return
	}
	m.idleFrames++
	if m.cfg.IdleMode == IdleDrain && m.cfg.Decay > 0 && m.idleFrames > m.cfg.IdleGrace {
		m.mutate(m.value - m.cfg.Decay)
	}
}

// Set hard-sets the value. No-op while disabled; resets the idle counter.
func (m *Meter) Set(v float64) {
	if !m.enabled {
		return
	}
	m.idleFrames = 0
	m.mutate(v)
}

// Reset returns to Start and re-arms every threshold side without firing.
func (m *Meter) Reset() {
	m.idleFrames = 0
	m.value = clamp(m.cfg.Start, m.cfg.Min, m.cfg.Max)
	for _, th := range m.cfg.Thresholds {
		m.above[th] = m.value >= th
	}
}

// SetEnabled freezes the meter when off: Add/Tick/Set become no-ops, no
// drain, no events, value frozen.
func (m *Meter) SetEnabled(on bool) { m.enabled = on }

// IsIdle reports whether idleFrames exceeds IdleGrace (drain currently active
// iff IdleDrain).
func (m *Meter) IsIdle() bool { return m.idleFrames > m.cfg.IdleGrace }

// OnThreshold installs the crossing handler; nil drops all events.
func (m *Meter) OnThreshold(f ThresholdFunc) { m.h = f }

// mutate clamps v into [Min,Max] and fires one event per threshold side flip.
func (m *Meter) mutate(v float64) {
	m.value = clamp(v, m.cfg.Min, m.cfg.Max)
	for _, th := range m.cfg.Thresholds {
		nowAbove := m.value >= th
		if nowAbove == m.above[th] {
			continue
		}
		m.above[th] = nowAbove
		if m.h == nil {
			continue
		}
		dir := ThresholdDown
		if nowAbove {
			dir = ThresholdUp
		}
		m.h(ThresholdEvent{Value: th, Direction: dir})
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// normalizeThresholds sorts ascending, clamps into [Min,Max] and removes
// adjacent duplicates.
func normalizeThresholds(in []float64, min, max float64) []float64 {
	if len(in) == 0 {
		return nil
	}
	sorted := append([]float64(nil), in...)
	sort.Float64s(sorted)
	out := sorted[:0]
	for _, th := range sorted {
		c := clamp(th, min, max)
		if len(out) == 0 || c != out[len(out)-1] {
			out = append(out, c)
		}
	}
	return out
}

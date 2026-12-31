package sim

import "math"

// PulseSource drives HighVolts for the first half of each cycle and zero
// for the second. Changing Hertz between steps preserves the current phase.
type PulseSource struct {
	Base
	HighVolts, Hertz float64
	phase, carry     float64
}

func NewPulseSource(id, plus, minus string, highVolts, hertz float64) *PulseSource {
	return &PulseSource{Base: series(id, plus, minus), HighVolts: highVolts, Hertz: hertz}
}

func (v *PulseSource) Validate() error {
	if !finite(v.HighVolts) {
		return ErrNonFinite
	}
	return positive(v.Hertz)
}

func (v *PulseSource) next(dt float64) (float64, float64) {
	// Carry the rounding error into the next addition so an edge on a
	// timestep boundary does not slip a sample after many small increments.
	step := dt*v.Hertz + v.carry
	sum := v.phase + step
	return sum - math.Floor(sum), step - (sum - v.phase)
}

func (v *PulseSource) Stamp(s *Stamp) {
	volts := 0.0
	if phase, _ := v.next(s.DT); phase < .5 {
		volts = v.HighVolts
	}
	s.Series(0, 1, 0, volts, 0)
}

func (v *PulseSource) Commit(s *Stamp) { v.phase, v.carry = v.next(s.DT) }
func (v *PulseSource) Reset()          { v.phase, v.carry = 0, 0 }

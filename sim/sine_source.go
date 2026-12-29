package sim

import "math"

// SineSource is a zero-offset voltage source. Frequency changes between
// steps preserve phase, and retries always start from the last accepted phase.
type SineSource struct {
	Base
	PeakVolts, Hertz float64
	phase            float64 // cycles
}

func NewSineSource(id, plus, minus string, peakVolts, hertz float64) *SineSource {
	return &SineSource{Base: series(id, plus, minus), PeakVolts: peakVolts, Hertz: hertz}
}

func (v *SineSource) Validate() error {
	if !finite(v.PeakVolts) {
		return ErrNonFinite
	}
	return positive(v.Hertz)
}

func (v *SineSource) next(dt float64) float64 {
	cycles := v.phase + dt*v.Hertz
	return cycles - math.Floor(cycles)
}

func (v *SineSource) Stamp(s *Stamp) {
	s.Series(0, 1, 0, v.PeakVolts*math.Sin(2*math.Pi*v.next(s.DT)), 0)
}

func (v *SineSource) Commit(s *Stamp) { v.phase = v.next(s.DT) }
func (v *SineSource) Reset()          { v.phase = 0 }

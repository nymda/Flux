package sim

// VoltageSource enforces V(plus)-V(minus). A non-nil Waveform overrides
// Volts and must be a pure function of simulated time in seconds.
type VoltageSource struct {
	Base
	Volts    float64
	Waveform func(seconds float64) float64
}

func NewVoltageSource(id, plus, minus string, volts float64) *VoltageSource {
	return &VoltageSource{Base: series(id, plus, minus), Volts: volts}
}
func (v *VoltageSource) Validate() error {
	if v.Waveform == nil && !finite(v.Volts) {
		return ErrNonFinite
	}
	return nil
}
func (v *VoltageSource) Stamp(s *Stamp) {
	value := v.Volts
	if v.Waveform != nil {
		value = v.Waveform(s.Time)
	}
	s.Series(0, 1, 0, value, 0)
}

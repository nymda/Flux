package sim

import "errors"

// Comparator drives its output high when the non-inverting input exceeds
// the inverting input. Hysteresis is the total width of the dead band in V.
type Comparator struct {
	Base
	HighVolts, OutputOhms, Hysteresis float64
	high                              bool
}

func NewComparator(id, plus, minus, out string) *Comparator {
	return &Comparator{Base: amplifier(id, plus, minus, out), HighVolts: 5, OutputOhms: 25}
}
func (c *Comparator) Validate() error {
	if c.Hysteresis < 0 || !finite(c.Hysteresis) {
		return errors.New("invalid comparator hysteresis")
	}
	return positive(c.HighVolts, c.OutputOhms)
}
func (c *Comparator) level(s *Stamp) bool {
	if c.high && c.Hysteresis > 0 {
		return s.logicVoltage(1, 2) > -c.Hysteresis/2
	}
	return s.logicVoltage(1, 2) > c.Hysteresis/2
}
func (c *Comparator) Stamp(s *Stamp) {
	s.Conductance(1, 3, 1e-9)
	s.Conductance(2, 3, 1e-9)
	driveLogic(s, 3, c.level(s), c.HighVolts, c.OutputOhms)
}
func (c *Comparator) Commit(s *Stamp) { c.high = c.level(s) }
func (c *Comparator) Reset()          { c.high = false }

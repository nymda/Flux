package sim

type Capacitor struct {
	Base
	Farads float64
}

func NewCapacitor(id, a, b string, farads float64) *Capacitor {
	return &Capacitor{pair(id, a, b), farads}
}
func (c *Capacitor) Validate() error { return positive(c.Farads) }
func (c *Capacitor) Stamp(s *Stamp) {
	// i = C dv/dt
	gain, offset := s.VoltageDerivative(0, 1)
	s.Conductance(0, 1, c.Farads*gain)
	s.Current(0, 1, c.Farads*offset)
}

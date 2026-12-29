package sim

type Resistor struct {
	Base
	Ohms float64
}

func NewResistor(id, a, b string, ohms float64) *Resistor {
	return &Resistor{pair(id, a, b), ohms}
}
func (r *Resistor) Validate() error { return positive(r.Ohms) }
func (r *Resistor) Stamp(s *Stamp)  { s.Conductance(0, 1, 1/r.Ohms) }

package sim

type Inductor struct {
	Base
	Henries float64
}

func NewInductor(id, a, b string, henries float64) *Inductor {
	return &Inductor{series(id, a, b), henries}
}
func (l *Inductor) Validate() error { return positive(l.Henries) }
func (l *Inductor) Stamp(s *Stamp) {
	// v = L di/dt
	gain, offset := s.BranchDerivative(0)
	s.Series(0, 1, 0, l.Henries*offset, l.Henries*gain)
}

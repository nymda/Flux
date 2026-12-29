package sim

// Zener adds an exponential reverse breakdown knee to a silicon diode.
// BreakdownVolts and BreakdownAmps are both positive magnitudes.
type Zener struct {
	Diode
	BreakdownVolts, BreakdownAmps, BreakdownIdeality float64
}

func NewZener(id, anode, cathode string, breakdownVolts float64) *Zener {
	return &Zener{NewRectifier(id, anode, cathode, 0.7).Diode, breakdownVolts, 0.005, 1.5}
}

func (z *Zener) Validate() error {
	if err := z.Diode.Validate(); err != nil {
		return err
	}
	return positive(z.BreakdownVolts, z.BreakdownAmps, z.BreakdownIdeality)
}

func (z *Zener) Stamp(s *Stamp) {
	z.Diode.Stamp(s)
	ratedJunction(s, 1, 0, z.BreakdownVolts, z.BreakdownAmps, z.BreakdownIdeality)
}

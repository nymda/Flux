package sim

import "math"

// Diode is a Shockley junction calibrated by a point on the forward I-V
// curve. Pin 0 is the anode; pin 1 is the cathode.
type Diode struct {
	Base
	ForwardVolts, ReferenceAmps, Ideality float64
}

func (d *Diode) Validate() error {
	return positive(d.ForwardVolts, d.ReferenceAmps, d.Ideality)
}

func (d *Diode) Stamp(s *Stamp) {
	ratedJunction(s, 0, 1, d.ForwardVolts, d.ReferenceAmps, d.Ideality)
	s.Conductance(0, 1, 1e-12)
}

// Shift the exponential by the rated voltage so even a high breakdown
// voltage can be represented without computing exp(ratedVolts / vt).
func ratedJunction(s *Stamp, a, b int, ratedVolts, ratedAmps, ideality float64) {
	vt := thermal * ideality
	v := s.V(a, b)
	x := (v - ratedVolts) / vt
	ref := ratedAmps / -math.Expm1(-ratedVolts/vt)
	exp := math.Exp(math.Min(x, 40))
	g := ref * exp / vt
	i := ref * (exp - math.Exp(-ratedVolts/vt))
	if x > 40 {
		i += g * vt * (x - 40)
	}
	s.Conductance(a, b, g)
	s.Current(a, b, i-g*v)
	if x < 40 {
		s.LimitForward(a, b, ratedVolts-4*vt, 4*vt)
	}
}

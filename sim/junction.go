package sim

import "math"

const thermal = 0.025852 // thermal voltage in volts at 300 K

// junction linearizes the current Is * expm1(Vpn / vt) from a to b.
// Extend the exponential along its tangent at high bias to avoid overflow.
func junction(s *Stamp, a, b, p, n int, is, vt float64) {
	v := s.V(p, n)
	x := v / vt
	g := is * math.Exp(math.Min(x, 40)) / vt
	i := is * math.Expm1(math.Min(x, 40))
	if x > 40 {
		i += g * vt * (x - 40)
	}
	s.Transconductance(a, b, p, n, g)
	s.Current(a, b, i-g*v)
	if x < 40 {
		s.LimitForward(p, n, math.Min(36, math.Log1p(1e-5/is))*vt, 4*vt)
	}
}

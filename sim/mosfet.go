package sim

import "errors"

// MOSFET is a three-terminal enhancement model with bulk tied to source.
// Threshold is a positive magnitude, K is in A/V^2 and Lambda in 1/V.
type MOSFET struct {
	Base
	Threshold, K, Lambda float64
	// SampleGate holds the previous accepted gate-source drive for one
	// step. Useful for an explicit propagation delay in regenerative loops.
	SampleGate bool
}

func mos(id, d, g, src string) MOSFET {
	return MOSFET{Base: triple(id, d, g, src), Threshold: 1.5, K: 0.02, Lambda: 0.01}
}
func (m *MOSFET) Validate() error {
	if !finite(m.Lambda) || m.Lambda < 0 {
		return errors.New("invalid channel length modulation")
	}
	return positive(m.Threshold, m.K)
}
func (m *MOSFET) stamp(s *Stamp, sign float64) {
	d, g, src := 0, 1, 2
	if sign > 0 {
		junction(s, src, d, src, d, 1e-14, thermal)
	} else {
		junction(s, d, src, d, src, 1e-14, thermal)
	}
	s.Conductance(d, src, 1e-12)
	if sign*s.V(d, src) < 0 {
		d, src = src, d
	}
	vds := sign * s.V(d, src)
	vgs := s.V(g, src)
	if m.SampleGate {
		vgs = s.OldV(g, 2) + s.V(2, src)
	}
	over := sign*vgs - m.Threshold
	if over <= 0 {
		return
	}
	// Square law, with analytical partial derivatives for Newton iteration.
	id, gm, gd := m.K*over*over/2, m.K*over, 0.0
	if vds < over {
		id = m.K * vds * (over - vds/2)
		gm = m.K * vds
		gd = m.K * (over - vds)
	}
	f := 1 + m.Lambda*vds
	gd = gd*f + id*m.Lambda
	gm *= f
	if m.SampleGate {
		// Keep the channel and body diode live. In reverse operation
		// the sampled gate potential still follows the physical source.
		g = 2
	}
	s.Conductance(d, src, gd)
	s.Transconductance(d, src, g, src, gm)
	s.Current(d, src, sign*id*f-gd*s.V(d, src)-gm*s.V(g, src))
}

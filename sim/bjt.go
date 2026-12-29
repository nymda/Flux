package sim

// BJT implements a reciprocal Ebers-Moll pair. SaturationAmps is the
// transport saturation current, not the emitter junction saturation current.
type BJT struct {
	Base
	SaturationAmps, BetaForward, BetaReverse float64
}

func bipolar(id, c, b, e string) BJT {
	return BJT{triple(id, c, b, e), 1e-14, 100, 1}
}
func (q *BJT) Validate() error { return positive(q.SaturationAmps, q.BetaForward, q.BetaReverse) }
func (q *BJT) stamp(s *Stamp, pnp bool) {
	c, b, e := 0, 1, 2
	// Transport is the difference of the BE and BC junction currents.
	// Reverse both control and output polarities for PNP.
	flow := func(a, z, p, n int, is float64) {
		if pnp {
			a, z, p, n = z, a, n, p
		}
		junction(s, a, z, p, n, is, thermal)
	}
	is := q.SaturationAmps
	flow(c, e, b, e, is)
	flow(e, c, b, c, is)
	flow(b, e, b, e, is/q.BetaForward)
	flow(b, c, b, c, is/q.BetaReverse)
}

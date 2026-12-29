package sim

type PNP struct{ BJT }

func NewPNP(id, collector, base, emitter string) *PNP {
	return &PNP{bipolar(id, collector, base, emitter)}
}
func (q *PNP) Stamp(s *Stamp) { q.stamp(s, true) }

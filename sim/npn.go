package sim

type NPN struct{ BJT }

func NewNPN(id, collector, base, emitter string) *NPN {
	return &NPN{bipolar(id, collector, base, emitter)}
}
func (q *NPN) Stamp(s *Stamp) { q.stamp(s, false) }

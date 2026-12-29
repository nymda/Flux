package sim

type NMOS struct{ MOSFET }

func NewNMOS(id, drain, gate, source string) *NMOS {
	return &NMOS{mos(id, drain, gate, source)}
}
func (m *NMOS) Stamp(s *Stamp) { m.stamp(s, 1) }

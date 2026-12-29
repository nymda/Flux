package sim

type PMOS struct{ MOSFET }

func NewPMOS(id, drain, gate, source string) *PMOS {
	return &PMOS{mos(id, drain, gate, source)}
}
func (m *PMOS) Stamp(s *Stamp) { m.stamp(s, -1) }

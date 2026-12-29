package sim

// Switch uses finite contact resistance and off-state leakage.
type Switch struct {
	Base
	Closed          bool
	OnOhms, OffOhms float64
}

func NewSwitch(id, a, b string, closed bool) *Switch {
	return &Switch{pair(id, a, b), closed, 0.01, 1e12}
}
func (sw *Switch) Validate() error { return positive(sw.OnOhms, sw.OffOhms) }
func (sw *Switch) Stamp(s *Stamp) {
	contact(s, sw.Closed, sw.OnOhms, sw.OffOhms)
}
func contact(s *Stamp, closed bool, on, off float64) {
	if closed {
		s.Conductance(0, 1, 1/on)
	} else {
		s.Conductance(0, 1, 1/off)
	}
}

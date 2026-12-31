package sim

import "math"

// Lamp models a tungsten filament. Heat is the temperature rise above
// ambient, normalized to the rise at rated power. Cold resistance is
// one twelfth of hot resistance. Either current direction produces heat.
type Lamp struct {
	Base
	RatedVolts, RatedWatts float64
	heat                   float64
}

func NewLamp(id, a, b string, volts, watts float64) *Lamp {
	return &Lamp{Base: pair(id, a, b), RatedVolts: volts, RatedWatts: watts}
}
func (l *Lamp) Validate() error { return positive(l.RatedVolts, l.RatedWatts) }
func (l *Lamp) Resistance() float64 {
	return l.RatedVolts * l.RatedVolts / l.RatedWatts * (1 + 11*l.heat) / 12
}
func (l *Lamp) Stamp(s *Stamp) { s.Conductance(0, 1, 1/l.Resistance()) }
func (l *Lamp) Commit(s *Stamp) {
	v := s.V(0, 1)
	p := v * v / l.Resistance() / l.RatedWatts
	// Thermal inertia, with conductive and fourth-power radiative losses.
	d := s.DT / .04
	h := l.heat
	l.heat = min(3, (h+d*p)/(1+d*(.2+.8*h*h*h)))
}
func (l *Lamp) Reset() { l.heat = 0 }
func (l *Lamp) Brightness() float64 {
	return math.Pow(max(0, min(1, (l.heat-.2)/.8)), 3)
}

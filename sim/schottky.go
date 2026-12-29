package sim

// Schottky models a low forward drop barrier diode rated at 10 mA.
type Schottky struct{ Diode }

func NewSchottky(id, anode, cathode string, forwardVolts float64) *Schottky {
	return &Schottky{Diode{pair(id, anode, cathode), forwardVolts, 0.01, 1.08}}
}

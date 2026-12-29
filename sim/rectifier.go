package sim

// Rectifier models a silicon rectifying diode, rated at 10 mA.
type Rectifier struct{ Diode }

func NewRectifier(id, anode, cathode string, forwardVolts float64) *Rectifier {
	return &Rectifier{Diode{pair(id, anode, cathode), forwardVolts, 0.01, 1.5}}
}

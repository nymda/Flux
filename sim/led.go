package sim

// LED uses a Shockley junction calibrated at ForwardVolts and ReferenceAmps.
type LED Diode

func NewLED(id, anode, cathode string, forwardVolts float64) *LED {
	return &LED{pair(id, anode, cathode), forwardVolts, 0.01, 2}
}
func (l *LED) Validate() error { return (*Diode)(l).Validate() }
func (l *LED) Stamp(s *Stamp)  { (*Diode)(l).Stamp(s) }

// Brightness approximates relative luminous flux from the forward current.
// The rated current is full scale. Display saturation never limits the
// current in the electrical model.
func (l *LED) Brightness(amps float64) float64 {
	if amps <= 0 || l.ReferenceAmps <= 0 {
		return 0
	}
	return min(1, amps/l.ReferenceAmps)
}

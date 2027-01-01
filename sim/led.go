package sim

import "errors"

// LED uses a Shockley junction calibrated at ForwardVolts and ReferenceAmps.
type LED Diode

const ledRatedAmps = .01

func NewLED(id, anode, cathode string, forwardVolts float64) *LED {
	return &LED{pair(id, anode, cathode), forwardVolts, ledRatedAmps, 2}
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

// SevenSegment has anodes a through g and one common cathode, with the
// same forward characteristic and brightness scale as individual LEDs.
type SevenSegment struct {
	Base
	ForwardVolts float64
}

func NewSevenSegment(id string, nodes []string, forwardVolts float64) *SevenSegment {
	return &SevenSegment{Base: Base{ID: id, Nodes: nodes, expectedPins: 8}, ForwardVolts: forwardVolts}
}

func (d *SevenSegment) Validate() error {
	if len(d.Nodes) != 8 {
		return errors.New("seven-segment display requires eight pins")
	}
	return positive(d.ForwardVolts)
}
func (d *SevenSegment) Stamp(s *Stamp) {
	for i := range 7 {
		ratedJunction(s, i, 7, d.ForwardVolts, ledRatedAmps, 2)
		s.Conductance(i, 7, 1e-12)
	}
}

func (d *SevenSegment) Brightness(amps float64) float64 {
	return min(1, max(0, amps/ledRatedAmps))
}

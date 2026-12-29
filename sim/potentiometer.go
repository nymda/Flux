package sim

import "errors"

// Potentiometer has a linear track between A and B. Position runs from
// 0 (A) to 1 (B). The wiper connects to the tap through a finite contact.
type Potentiometer struct {
	Base
	Ohms, Position, ContactOhms float64
}

func NewPotentiometer(id, a, wiper, b string, ohms, position float64) *Potentiometer {
	return &Potentiometer{triple(id, a, wiper, b), ohms, position, 0.01}
}

func (p *Potentiometer) Validate() error {
	if !(p.Position >= 0 && p.Position <= 1) {
		return errors.New("wiper position must be between 0 and 1")
	}
	return positive(p.Ohms, p.ContactOhms)
}

func (p *Potentiometer) Stamp(s *Stamp) {
	// Eliminate the internal tap with a star-to-delta transform. This
	// keeps the unloaded track resistance exact and works at both stops,
	// even when the wiper is wired directly to an end terminal.
	x := p.Position
	r := p.ContactOhms + x*(1-x)*p.Ohms
	s.Conductance(0, 1, (1-x)/r)
	s.Conductance(1, 2, x/r)
	s.Conductance(0, 2, (p.ContactOhms/r)/p.Ohms)
}

package sim

import (
	"errors"
	"math"
)

// Photoresistor follows the usual approximate inverse power law. The
// dark limit avoids an infinite resistance at zero illumination.
type Photoresistor struct {
	Base
	OhmsAt10Lux, Lux float64
}

func NewPhotoresistor(id, a, b string, ohmsAt10Lux, lux float64) *Photoresistor {
	return &Photoresistor{pair(id, a, b), ohmsAt10Lux, lux}
}

func (r *Photoresistor) Validate() error {
	if !finite(r.Lux) || r.Lux < 0 {
		return errors.New("invalid illumination")
	}
	return positive(r.OhmsAt10Lux)
}
func (r *Photoresistor) Resistance() float64 {
	return r.OhmsAt10Lux * math.Pow(10/max(.01, r.Lux), .75)
}
func (r *Photoresistor) Stamp(s *Stamp) { s.Conductance(0, 1, 1/r.Resistance()) }

// Photodiode has a light-generated current from cathode to anode in
// parallel with its silicon junction. It can generate open-circuit voltage.
type Photodiode struct {
	Base
	AmpsAt1000Lux, Lux float64
}

func NewPhotodiode(id, anode, cathode string, ampsAt1000Lux, lux float64) *Photodiode {
	return &Photodiode{pair(id, anode, cathode), ampsAt1000Lux, lux}
}
func (d *Photodiode) Validate() error {
	if !finite(d.Lux) || d.Lux < 0 {
		return errors.New("invalid illumination")
	}
	return positive(d.AmpsAt1000Lux)
}
func (d *Photodiode) Stamp(s *Stamp) {
	ratedJunction(s, 0, 1, .7, .01, 1.35)
	s.Conductance(0, 1, 1e-10)
	s.Current(1, 0, d.AmpsAt1000Lux*(d.Lux/1000))
}

// Thermistor is an externally heated NTC, using the beta equation.
type Thermistor struct {
	Base
	OhmsAt25C, Celsius, Beta float64
}

func NewThermistor(id, a, b string, ohmsAt25C, celsius float64) *Thermistor {
	return &Thermistor{pair(id, a, b), ohmsAt25C, celsius, 3950}
}
func (r *Thermistor) Validate() error {
	if !finite(r.Celsius) || r.Celsius < -50 || r.Celsius > 150 {
		return errors.New("temperature outside -50 to 150 C")
	}
	return positive(r.OhmsAt25C, r.Beta)
}
func (r *Thermistor) Resistance() float64 {
	return r.OhmsAt25C * math.Exp(r.Beta*(25-r.Celsius)/((r.Celsius+273.15)*298.15))
}
func (r *Thermistor) Stamp(s *Stamp) { s.Conductance(0, 1, 1/r.Resistance()) }

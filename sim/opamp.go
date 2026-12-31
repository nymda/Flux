package sim

import "math"

// The ideal amplifier and comparator use a ground-referenced output.
func amplifier(id, plus, minus, out string) Base {
	return Base{ID: id, Nodes: []string{out, plus, minus, Ground}, expectedPins: 4}
}

// IdealOpAmp is a nullor. The inputs draw no current and the output can
// source any current required to enforce equal input potentials.
type IdealOpAmp struct{ Base }

func NewIdealOpAmp(id, plus, minus, out string) *IdealOpAmp {
	b := amplifier(id, plus, minus, out)
	b.Branches, b.expectedBranches = 1, 1
	return &IdealOpAmp{b}
}

func (o *IdealOpAmp) Stamp(s *Stamp) {
	if s.idle || s.pins[1] == s.pins[2] {
		// Open or shorted inputs do not determine the ideal output.
		// Account for the weak reference in reported pin currents too.
		s.Conductance(0, 3, 1e-12)
		if s.matrix != nil {
			s.add(s.first, s.first, 1)
		}
		return
	}
	if s.matrix == nil {
		s.flow(0, 3, s.Branch(0))
		return
	}
	// Unlike a voltage source, the branch equation constrains the two
	// input pins. Its unknown current flows between OUT and ground.
	k := s.first
	s.add(s.pins[0], k, 1)
	s.add(s.pins[3], k, -1)
	s.add(k, s.pins[1], 1)
	s.add(k, s.pins[2], -1)
}

// OpAmp is a compensated five-terminal amplifier. Pin order is OUT,
// non-inverting, inverting, positive supply, negative supply. The drive
// voltage is stored relative to the supply midpoint.
type OpAmp struct {
	Base
	Gain, GainBandwidth, SlewRate     float64
	InputOhms, OutputOhms, SupplyOhms float64
	drive                             float64
}

func NewOpAmp(id, plus, minus, out, vPos, vNeg string) *OpAmp {
	b := Base{ID: id, Nodes: []string{out, plus, minus, vPos, vNeg}, expectedPins: 5}
	return &OpAmp{Base: b, Gain: 1e5, GainBandwidth: 1e6, SlewRate: 5e5,
		InputOhms: 2e6, OutputOhms: 50, SupplyOhms: 24000}
}

func (o *OpAmp) Validate() error {
	return positive(o.Gain, o.GainBandwidth, o.SlewRate, o.SupplyOhms, o.InputOhms, o.OutputOhms)
}

const minSupply = 1.0
const startupSpan = 0.2

// Backward Euler on the dominant pole: tau*dD/dt + D = gain*(V+ - V-).
// The internal output relative to VS- is slope*Vdiff + bias + fraction*span.
// Keep the rail dependence in the matrix, including during clipping.
func (o *OpAmp) response(s *Stamp) (slope, bias, fraction float64) {
	k := 2 * math.Pi * o.GainBandwidth * s.DT
	slope = k / (1 + k/o.Gain)
	bias = o.drive / (1 + k/o.Gain)
	// Start each step with the linear solution. This lets a feedback loop
	// leave saturation. At power-up the first solve establishes the rails.
	if s.matrix != nil && (s.iteration == 0 || s.iteration == 1 && s.OldV(3, 4) < minSupply) {
		return slope, bias, .5
	}
	v := slope*s.V(1, 2) + bias
	delta := o.SlewRate * s.DT
	limited := max(o.drive-delta, min(o.drive+delta, v))
	half := s.V(3, 4) / 2
	if limited >= half {
		return 0, 0, 1
	}
	if limited <= -half {
		return 0, 0, 0
	}
	if v != limited {
		return 0, limited, .5
	}
	return slope, bias, .5
}

func (o *OpAmp) Stamp(s *Stamp) {
	s.Conductance(1, 2, 1/o.InputOhms)
	s.Conductance(3, 4, 1/o.SupplyOhms)
	for pin := 1; pin <= 2; pin++ {
		s.Conductance(pin, 3, 0.5e-9)
		s.Conductance(pin, 4, 0.5e-9)
	}
	span := s.V(3, 4)
	if span <= minSupply {
		// Powered down or reversed: only output leakage remains.
		s.Conductance(0, 4, 1e-12)
		return
	}
	slope, bias, fraction := o.response(s)
	g := 1 / o.OutputOhms
	errorVolts := s.V(0, 4) - slope*s.V(1, 2) - bias - fraction*span
	// A sourcing output draws from VS+; a sinking output returns to VS-.
	rail := 4
	if errorVolts < 0 {
		rail = 3
	}
	// A hard on/off boundary has no solution if enabling the driver
	// pulls a weak rail below the threshold. Ramp its conductance over
	// the next 200 mV and include dI/dSpan in the Newton equations.
	if span < minSupply+startupSpan {
		dg := g / startupSpan
		g = dg * (span - minSupply)
		if s.matrix != nil {
			s.Transconductance(0, rail, 3, 4, dg*errorVolts)
			s.Current(0, rail, -span*dg*errorVolts)
		}
	}
	s.Transconductance(0, rail, 0, 4, g)
	s.Transconductance(0, rail, 3, 4, -fraction*g)
	s.Transconductance(0, rail, 1, 2, -slope*g)
	s.Current(0, rail, -bias*g)
}
func (o *OpAmp) Commit(s *Stamp) {
	if s.V(3, 4) <= minSupply {
		o.Reset()
		return
	}
	slope, bias, fraction := o.response(s)
	o.drive = slope*s.V(1, 2) + bias + (fraction-.5)*s.V(3, 4)
}
func (o *OpAmp) Reset() { o.drive = 0 }

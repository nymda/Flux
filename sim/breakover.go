package sim

import "math"

// A latched path conducts in the direction in which it fired. Test the
// available current with the path switched on before accepting the step.
type latchingDevice interface {
	polarity() float64
	trigger(*Stamp) (fire bool, holding float64)
}

type latchedPath struct {
	direction float64
}

func (p *latchedPath) Reset()            { p.direction = 0 }
func (p *latchedPath) Conducting() bool  { return p.direction != 0 }
func (p *latchedPath) polarity() float64 { return p.direction }
func (p *latchedPath) Commit(s *Stamp)   { p.direction = s.pathDirection }

// A piecewise linear junction with series resistance.
func knee(s *Stamp, a, b int, drop, ohms float64) {
	if s.V(a, b) > drop {
		s.Conductance(a, b, 1/ohms)
		s.Current(a, b, -drop/ohms)
	}
}

func (p *latchedPath) stamp(s *Stamp, drop, ohms, leakage float64) {
	s.Conductance(0, 1, leakage)
	if s.pathDirection > 0 {
		knee(s, 0, 1, drop, ohms)
	} else if s.pathDirection < 0 {
		knee(s, 1, 0, drop, ohms)
	}
}

// Voltage or gate drive permits a trial. An unsustainable path is
// rejected for this polarity for the rest of this step. Each direction
// can be tried at most once, even if opening restores the full voltage.
func (c *Circuit) updatePaths() bool {
	s := &c.s
	s.matrix = nil
	changed := false
	for _, d := range c.paths {
		s.bind(d)
		clear(d.trial)
		d.model.Stamp(s)
		fire, hold := d.model.(latchingDevice).trigger(s)
		if d.pathDirection != 0 {
			if d.pathDirection*d.trial[0] >= hold {
				continue
			}
			d.rejected |= directionBit(d.pathDirection)
			d.pathDirection = 0
			changed = true
		} else if fire && d.rejected&directionBit(s.V(0, 1)) == 0 {
			d.pathDirection = math.Copysign(1, s.V(0, 1))
			changed = true
		}
	}
	return changed
}

func directionBit(v float64) uint8 {
	if v < 0 {
		return 2
	}
	return 1
}

// Thyristor is a positive-gate SCR. The gate junction returns to K.
type Thyristor struct {
	Base
	latchedPath
	TriggerAmps float64
}

func NewThyristor(id, anode, cathode, gate string, triggerAmps float64) *Thyristor {
	return &Thyristor{Base: triple(id, anode, cathode, gate), TriggerAmps: triggerAmps}
}
func (d *Thyristor) Validate() error { return positive(d.TriggerAmps) }
func (d *Thyristor) Stamp(s *Stamp) {
	d.stamp(s, .85, .2, 1e-12)
	s.Conductance(2, 1, 1e-10)
	knee(s, 2, 1, .6, 25)
}
func (d *Thyristor) trigger(s *Stamp) (bool, float64) {
	// A maintained gate drive can build current in an inductive load.
	// Holding current is required once the drive is removed.
	if s.V(0, 1) > .85 && s.currents[2] >= d.TriggerAmps {
		return true, 0
	}
	return false, .005
}

// TRIAC supports both gate polarities relative to MT1.
type TRIAC struct {
	Base
	latchedPath
	TriggerAmps float64
}

func NewTRIAC(id, mt2, mt1, gate string, triggerAmps float64) *TRIAC {
	return &TRIAC{Base: triple(id, mt2, mt1, gate), TriggerAmps: triggerAmps}
}
func (d *TRIAC) Validate() error { return positive(d.TriggerAmps) }
func (d *TRIAC) Stamp(s *Stamp) {
	d.stamp(s, 1, .25, 1e-12)
	s.Conductance(2, 1, 1e-10)
	knee(s, 2, 1, .65, 25)
	knee(s, 1, 2, .65, 25)
}
func (d *TRIAC) trigger(s *Stamp) (bool, float64) {
	if math.Abs(s.V(0, 1)) > 1 && math.Abs(s.currents[2]) >= d.TriggerAmps {
		return true, 0
	}
	return false, .01
}

// DIAC breaks over symmetrically and snaps back to a lower on voltage.
type DIAC struct {
	Base
	latchedPath
	BreakoverVolts float64
}

func NewDIAC(id, a, b string, volts float64) *DIAC {
	return &DIAC{Base: pair(id, a, b), BreakoverVolts: volts}
}
func (d *DIAC) Validate() error { return positive(d.BreakoverVolts) }
func (d *DIAC) Stamp(s *Stamp)  { d.stamp(s, min(5, .35*d.BreakoverVolts), 5, 1e-12) }
func (d *DIAC) trigger(s *Stamp) (bool, float64) {
	return math.Abs(s.V(0, 1)) >= d.BreakoverVolts, .002
}

// SparkGap sustains an arc at a lower voltage until the current dies away.
type SparkGap struct {
	Base
	latchedPath
	BreakdownVolts float64
}

func NewSparkGap(id, a, b string, volts float64) *SparkGap {
	return &SparkGap{Base: pair(id, a, b), BreakdownVolts: volts}
}
func (g *SparkGap) Validate() error { return positive(g.BreakdownVolts) }

// 10 POhm dry-gap insulation keeps leakage below 10.1 pA over the
// slider range. The finite resistance also references a floating gap.
func (g *SparkGap) Stamp(s *Stamp) { g.stamp(s, min(15, .15*g.BreakdownVolts), 1, 1e-16) }
func (g *SparkGap) trigger(s *Stamp) (bool, float64) {
	return math.Abs(s.V(0, 1)) >= g.BreakdownVolts, .001
}

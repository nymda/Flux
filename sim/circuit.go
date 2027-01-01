package sim

import (
	"errors"
	"fmt"
	"math"
	"reflect"
)

var (
	ErrSingular    = errors.New("singular circuit: check ideal voltage loops and amplifier feedback")
	ErrConvergence = errors.New("Newton iteration did not converge")
	ErrNonFinite   = errors.New("non-finite circuit equation or result")
	ErrOverflow    = ErrConvergence // Compatibility name for exhausted Newton iterations.
)

type device struct {
	model                    Component
	state                    Stateful
	pins                     []int
	first                    int
	trial, currents          []float64
	idle, delayed, switching bool
	pathDirection            float64
	rejected                 uint8
}

type levelDevice interface{ level(*Stamp) bool }

type Circuit struct {
	dt      float64
	epoch   float64 // elapsed time before the current run of equal steps
	method  Method
	steps   uint64
	nodes   map[string]int
	parts   []device
	active  []*device
	linear  bool
	amps    []*device
	digital []*device
	paths   []*device
	mcus    []*MCU
	ids     map[string]int
	matrix  [][]float64
	wide    [][]wide
	s       Stamp
}

// Method selects the formula used for energy-storage elements.
type Method int

const (
	// BackwardEuler is first-order and strongly damps high-frequency modes.
	BackwardEuler Method = iota
	// BDF2 is second-order after an initial backward Euler step.
	BDF2
)

// New compiles the netlist and starts at t=0 with zero stored energy.
// dt is the simulated time in seconds per successful backward Euler step.
func New(dt float64, parts ...Component) (*Circuit, error) {
	return NewWithMethod(dt, BackwardEuler, parts...)
}

// NewWithMethod is like New with an explicit integration method.
func NewWithMethod(dt float64, method Method, parts ...Component) (*Circuit, error) {
	if method != BackwardEuler && method != BDF2 {
		return nil, errors.New("unknown integration method")
	}
	if err := positive(dt); err != nil {
		return nil, fmt.Errorf("time step: %w", err)
	}
	c := &Circuit{dt: dt, method: method, nodes: map[string]int{Ground: 0}, ids: make(map[string]int, len(parts)), linear: true, parts: make([]device, len(parts))}
	// Contract ideal wires before allocating equations, including wire loops.
	parent := map[string]string{}
	root := func(n string) string {
		for parent[n] != "" {
			if next := parent[parent[n]]; next != "" {
				parent[n] = next
			}
			n = parent[n]
		}
		return n
	}
	for i, p := range parts {
		if p == nil || (reflect.ValueOf(p).Kind() == reflect.Pointer && reflect.ValueOf(p).IsNil()) {
			return nil, fmt.Errorf("nil component at %d", i)
		}
		b := p.Definition()
		if b.ID == "" || len(b.Nodes) == 0 || b.Branches < 0 {
			return nil, fmt.Errorf("invalid component definition at %d", i)
		}
		if b.expectedPins != 0 && (len(b.Nodes) != b.expectedPins || b.Branches != b.expectedBranches) {
			return nil, fmt.Errorf("%s: invalid pin or branch count", b.ID)
		}
		if _, ok := c.ids[b.ID]; ok {
			return nil, fmt.Errorf("duplicate component %q", b.ID)
		}
		c.ids[b.ID] = i
		for _, n := range b.Nodes {
			if n == "" {
				return nil, fmt.Errorf("%s: empty node", b.ID)
			}
		}
		if err := p.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", b.ID, err)
		}
		if _, ok := p.(*Wire); ok {
			if len(b.Nodes) != 2 {
				return nil, fmt.Errorf("%s: wire requires two nodes", b.ID)
			}
			a, z := root(b.Nodes[0]), root(b.Nodes[1])
			if a == Ground {
				a, z = z, a
			}
			if a != z {
				parent[a] = z
			}
		}
	}
	c.references(parts, root, parent)
	// Index 0 is ground. Its KCL row and voltage column are never solved.
	size := 1
	for i, p := range parts {
		b := p.Definition()
		d := &c.parts[i]
		d.model, d.pins = p, make([]int, len(b.Nodes))
		for j, name := range b.Nodes {
			n := root(name)
			idx, ok := c.nodes[n]
			if !ok {
				idx = size
				size++
				c.nodes[n] = idx
			}
			c.nodes[name] = idx
			d.pins[j] = idx
		}
		d.first = size
		size += b.Branches
		switch p.(type) {
		case *Wire:
			// Wire connectivity is already resolved. No equations or history.
			continue
		case *MCU:
			c.mcus = append(c.mcus, p.(*MCU))
		case *VoltageSource, *SineSource, *PulseSource, *Resistor, *Potentiometer, *Capacitor, *Inductor, *Switch, *Button, *IdealOpAmp,
			*Photoresistor, *Thermistor, *Relay, *Lamp, *HC:
			// The Jacobian is independent of the trial solution for these.
		default:
			// Unknown extensions conservatively get full Newton iteration.
			c.linear = false
			if _, ok := p.(*OpAmp); ok {
				c.amps = append(c.amps, d)
			}
			if _, ok := p.(levelDevice); ok {
				c.digital = append(c.digital, d)
			}
			if _, ok := p.(latchingDevice); ok {
				c.paths = append(c.paths, d)
			}
		}
		d.state, _ = p.(Stateful)
		currents := make([]float64, 2*len(d.pins))
		d.trial, d.currents = currents[:len(d.pins)], currents[len(d.pins):]
		c.active = append(c.active, d)
	}
	c.matrix = make([][]float64, size)
	values := make([]float64, size*(size+1))
	for i := range c.matrix {
		c.matrix[i], values = values[:size+1], values[size+1:]
	}
	c.s = Stamp{DT: dt, old: make([]float64, size), older: make([]float64, size), x: make([]float64, size), next: make([]float64, size)}
	c.Reset()
	return c, nil
}

func (c *Circuit) Time() float64 { return c.epoch + float64(c.steps)*c.dt }
func (c *Circuit) DT() float64   { return c.dt }

// SetDT changes the interval for subsequent steps without changing elapsed
// time, device state or the last solution. Call only between steps. BDF2
// restarts with one backward Euler step to establish equally spaced history.
func (c *Circuit) SetDT(step float64) error {
	if err := positive(step); err != nil {
		return err
	}
	if step != c.dt {
		c.epoch, c.steps = c.Time(), 0
		c.dt, c.s.DT = step, step
	}
	return nil
}

// Voltage returns a node potential relative to ground.
func (c *Circuit) Voltage(node string) (float64, bool) {
	i, ok := c.nodes[node]
	return c.s.old[i], ok
}

// PinVoltage returns a pin potential relative to ground, even for ideal wires.
func (c *Circuit) PinVoltage(id string, pin int) (float64, bool) {
	i, ok := c.ids[id]
	if !ok || pin < 0 || pin >= len(c.parts[i].pins) {
		return 0, false
	}
	return c.s.old[c.parts[i].pins[pin]], true
}

// Power is instantaneous absorbed power in watts, including all terminals.
// A source delivering power has negative power. An ideal wire dissipates none.
func (c *Circuit) Power(id string) (float64, bool) {
	i, ok := c.ids[id]
	if !ok {
		return 0, false
	}
	d := &c.parts[i]
	if d.currents == nil { // Ideal wire.
		return 0, true
	}
	ref := c.s.old[d.pins[len(d.pins)-1]]
	var watts float64
	for j, n := range d.pins {
		watts += (c.s.old[n] - ref) * d.currents[j]
	}
	return watts, true
}

// Current returns the current entering a pin. An ideal wire's individual
// current is indeterminate in general; it and unknown pins return false.
func (c *Circuit) Current(id string, pin int) (float64, bool) {
	i, ok := c.ids[id]
	if !ok {
		return 0, false
	}
	d := &c.parts[i]
	if pin < 0 || pin >= len(d.currents) {
		return 0, false
	}
	return d.currents[pin], true
}

// Reset clears history and measurements, retaining the current input settings.
func (c *Circuit) Reset() {
	c.epoch = 0
	c.steps = 0
	clear(c.s.old)
	clear(c.s.older)
	for _, d := range c.active {
		clear(d.currents)
		if d.state != nil {
			d.state.Reset()
		}
	}
}

func (s *Stamp) bind(d *device) {
	s.pins, s.first, s.currents = d.pins, d.first, d.trial
	s.idle, s.delayed = d.idle, d.delayed
	s.pathDirection = d.pathDirection
}

// Step advances every component together by DT. Only a converged, finite
// solution updates the clock, measurements and device history.
func (c *Circuit) Step() error {
	s := &c.s
	s.secondOrder = c.method == BDF2 && c.steps > 0
	s.Time = c.epoch + float64(c.steps+1)*c.dt
	if !finite(s.Time) {
		return ErrNonFinite
	}
	for _, d := range c.active {
		if err := d.model.Validate(); err != nil {
			return fmt.Errorf("%s: %w", d.model.Definition().ID, err)
		}
	}
	for _, d := range c.paths {
		d.pathDirection = d.model.(latchingDevice).polarity()
		d.rejected = 0
	}
	for {
		if err := c.solveStep(); err != nil {
			return err
		}
		if len(c.paths) == 0 || !c.updatePaths() {
			return c.accept()
		}
	}
}

// Re-solving a switching event uses the same history and proposed time.
// Only the final consistent solution reaches accept.
func (c *Circuit) solveStep() error {
	s := &c.s
	for _, d := range c.digital {
		d.delayed, d.switching = false, false
	}
	copy(s.x, s.old)
	err := c.iterate(0, 1)
	if err == ErrConvergence && len(c.digital) > 0 {
		// Inverting feedback may have no zero-delay fixed point. Retry
		// with a propagation delay of one step, including measurements.
		retry := false
		for _, d := range c.digital {
			d.delayed = d.switching
			retry = retry || d.delayed
		}
		if retry {
			copy(s.x, s.old)
			err = c.iterate(0, 1)
		}
	}
	if err == ErrConvergence {
		// Use a damped Newton solve, then conductance continuation. Only
		// the original, unshunted equations can commit a timestep.
		copy(s.x, s.old)
		err = c.iterate(0, .5)
		if err == ErrConvergence {
			copy(s.x, s.old)
			for _, g := range []float64{1e-3, 1e-5, 1e-7, 1e-9, 1e-11, 0} {
				if err = c.iterate(g, 1); err != nil {
					break
				}
			}
		}
	}
	return err
}

func (c *Circuit) assemble(shunt float64) {
	s := &c.s
	s.limits = s.limits[:0]
	for _, d := range c.active {
		s.bind(d)
		d.model.Stamp(s)
	}
	if shunt > 0 {
		for _, d := range c.active {
			for _, i := range d.pins {
				s.add(i, i, shunt)
			}
		}
	}
}

func (c *Circuit) iterate(shunt, damping float64) error {
	s := &c.s
	s.matrix = c.matrix
	useWide := false
	for iteration := 0; iteration < 480; iteration++ {
		s.iteration = iteration
		if !useWide {
			for _, row := range c.matrix {
				clear(row)
			}
			c.assemble(shunt)
			err := solve(c.matrix, s.next)
			if err == errWeakPivot {
				useWide = true
			} else if err != nil {
				return err
			}
		}
		if useWide {
			if err := c.solveWide(shunt); err != nil {
				return err
			}
		}
		if c.linear {
			s.x, s.next = s.next, s.x
			return nil
		}
		scale := 1.0
		// If iterates jump across the whole startup interval, sample
		// the sloped part of the driver curve before proceeding.
		if iteration >= 2 {
			for _, d := range c.amps {
				i, j := d.pins[3], d.pins[4]
				now, next := s.x[i]-s.x[j], s.next[i]-s.next[j]
				if min(now, next) <= minSupply && max(now, next) >= minSupply+startupSpan {
					scale = min(scale, (minSupply+startupSpan/2-now)/(next-now))
				}
			}
		}
		for _, l := range s.limits {
			v := s.x[l.a] - s.x[l.b]
			delta := s.next[l.a] - s.next[l.b] - v
			maxRise := math.Max(l.knee-v, l.step)
			if delta > maxRise {
				scale = math.Min(scale, maxRise/delta)
			}
		}
		// The amplifier's first powered iteration uses a linear estimate;
		// at startup the preceding iteration establishes the rail voltages.
		done := scale == 1 && (len(c.amps) == 0 || iteration >= 2)
		// A tiny voltage change can cross a logic threshold even inside
		// Newton's numerical tolerance. Re-stamp any changed driver.
		for _, d := range c.digital {
			if d.delayed {
				continue
			}
			s.bind(d)
			driver := d.model.(levelDevice)
			old := driver.level(s)
			s.x, s.next = s.next, s.x
			level := driver.level(s)
			s.x, s.next = s.next, s.x
			if old != level {
				done = false
				if iteration >= 112 {
					d.switching = true
				}
			}
		}
		// Near zero volts the absolute tolerance can be tighter than
		// the pivot estimate suggests. If unrestricted Newton updates
		// still haven't settled, finish the solve at higher precision.
		if iteration >= 12 && done {
			useWide = true
		}
		scale = min(scale, damping)
		for i, v := range s.next {
			diff := v - s.x[i]
			if math.Abs(diff) > 1e-11+1e-8*math.Max(math.Abs(v), math.Abs(s.x[i])) {
				done = false
			}
			if scale == 1 {
				s.x[i] = v
			} else {
				s.x[i] += diff * scale
			}
		}
		if done {
			return nil
		}
	}
	return ErrConvergence
}

func (c *Circuit) accept() error {
	s := &c.s
	// Re-evaluate pin currents at the final solution, without building a matrix.
	s.matrix = nil
	for _, d := range c.active {
		s.bind(d)
		clear(d.trial)
		d.model.Stamp(s)
		for _, v := range d.trial {
			if !finite(v) {
				return ErrNonFinite
			}
		}
	}
	for _, d := range c.active {
		if d.state != nil {
			s.bind(d)
			d.state.Commit(s)
		}
		d.currents, d.trial = d.trial, d.currents
	}
	s.older, s.old, s.x = s.old, s.x, s.older
	for _, m := range c.mcus {
		m.finish()
	}
	c.steps++
	return nil
}

// Close releases suspended firmware when a circuit is discarded. Call
// between steps, under the same ownership rules as Reset.
func (c *Circuit) Close() {
	for _, m := range c.mcus {
		m.Reset()
	}
}

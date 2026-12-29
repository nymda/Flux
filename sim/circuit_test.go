package sim_test

import (
	"errors"
	"math"
	"testing"

	"flux/sim"
)

const g = sim.Ground

func circuit(t *testing.T, dt float64, parts ...sim.Component) *sim.Circuit {
	t.Helper()
	c, err := sim.New(dt, parts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func run(t *testing.T, c *sim.Circuit, n int) {
	t.Helper()
	for range n {
		if err := c.Step(); err != nil {
			t.Fatalf("t=%g: %v", c.Time(), err)
		}
	}
}
func voltage(t *testing.T, c *sim.Circuit, node string) float64 {
	t.Helper()
	v, ok := c.Voltage(node)
	if !ok {
		t.Fatal("unknown node", node)
	}
	return v
}
func amps(t *testing.T, c *sim.Circuit, id string, pin int) float64 {
	t.Helper()
	i, ok := c.Current(id, pin)
	if !ok {
		t.Fatal("unknown current", id, pin)
	}
	return i
}
func near(t *testing.T, got, want, tol float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tol) {
		t.Errorf("got %.12g, want %.12g +/- %g", got, want, tol)
	}
}

func TestDividerWithWireLoop(t *testing.T) {
	c := circuit(t, 1e-4, sim.NewVoltageSource("v", "a", g, 9), sim.NewResistor("r1", "a", "b", 2000),
		sim.NewWire("w1", "b", "c"), sim.NewWire("w2", "c", "d"), sim.NewWire("w3", "d", "b"),
		sim.NewResistor("r2", "d", "e", 1000), sim.NewWire("w4", g, "e"))
	run(t, c, 1)
	for _, n := range []string{"b", "c", "d"} {
		near(t, voltage(t, c, n), 3, 1e-12)
	}
	near(t, amps(t, c, "v", 0), -0.003, 1e-12)
	power, _ := c.Power("v")
	near(t, power, -0.027, 1e-12)
	pin, _ := c.PinVoltage("w1", 1)
	near(t, pin, 3, 1e-12)
	if _, ok := c.Current("w2", 0); ok {
		t.Error("ambiguous wire current")
	}
	if _, ok := c.Voltage("bad"); ok {
		t.Error("invented node")
	}
}

// A custom component selects the general Newton path, even when its
// equations happen to be linear.
type wrappedResistor struct{ *sim.Resistor }

func TestLinearAndNewtonAgreement(t *testing.T) {
	for _, method := range []sim.Method{sim.BackwardEuler, sim.BDF2} {
		build := func(wrap bool) *sim.Circuit {
			r := sim.NewResistor("R", "a", "b", 100)
			var part sim.Component = r
			if wrap {
				part = wrappedResistor{r}
			}
			source := sim.NewVoltageSource("V", "a", g, 5)
			source.Waveform = func(t float64) float64 { return 5 * math.Sin(10000*t) }
			c, err := sim.NewWithMethod(1e-6, method, source, part,
				sim.NewInductor("L", "b", "out", 0.01), sim.NewCapacitor("C", "out", g, 1e-6))
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		fast, reference := build(false), build(true)
		for range 1000 {
			run(t, fast, 1)
			run(t, reference, 1)
			near(t, voltage(t, fast, "out"), voltage(t, reference, "out"), 1e-10)
			near(t, amps(t, fast, "L", 0), amps(t, reference, "L", 0), 1e-12)
		}
	}
}

func TestTimeConstants(t *testing.T) {
	for _, rc := range []bool{true, false} {
		var part sim.Component = sim.NewInductor("x", "b", g, 1)
		if rc {
			part = sim.NewCapacitor("x", "b", g, 1e-6)
		}
		c := circuit(t, 1e-6, sim.NewVoltageSource("v", "a", g, 5), sim.NewResistor("r", "a", "b", 1000), part)
		run(t, c, 1000)
		fraction := amps(t, c, "x", 0) / 0.005
		if rc {
			fraction = voltage(t, c, "b") / 5
		}
		near(t, fraction, 1-math.Exp(-1), 0.0002)
		near(t, fraction, 1-math.Pow(1.001, -1000), 1e-12)
		near(t, c.Time(), 0.001, 1e-14)
		c.Reset()
		near(t, amps(t, c, "x", 0), 0, 0)
		run(t, c, 1)
		near(t, c.Time(), 1e-6, 0)
	}
}

func TestContactsAndLED(t *testing.T) {
	sw := sim.NewSwitch("s", "in", "x", false)
	btn := sim.NewButton("b", "in", "x")
	c := circuit(t, 1e-5, sim.NewVoltageSource("v", "in", g, 5), sw, btn,
		sim.NewResistor("r", "x", "y", 180), sim.NewLED("led", "y", g, 3.2))
	for _, state := range []int{0, 1, 0, 2, 0} {
		sw.Closed, btn.Pressed = state == 1, state == 2
		run(t, c, 1)
		if state == 0 {
			near(t, amps(t, c, "led", 0), 0, 1e-10)
		} else {
			near(t, amps(t, c, "led", 0), 0.01, 1e-6)
			near(t, voltage(t, c, "y"), 3.2, 1e-4)
		}
	}
}

func TestBipolar(t *testing.T) {
	for _, sign := range []float64{1, -1} {
		var q sim.Component = sim.NewNPN("q", "c", "b", g)
		if sign < 0 {
			q = sim.NewPNP("q", "c", "b", g)
		}
		drive := sim.NewVoltageSource("drive", "in", g, sign*1.7)
		c := circuit(t, 1e-6, q, drive, sim.NewVoltageSource("v", "a", g, sign*5),
			sim.NewResistor("rb", "in", "b", 1e5), sim.NewResistor("rc", "a", "c", 1e3))
		run(t, c, 1)
		ic, ib := amps(t, c, "q", 0), amps(t, c, "q", 1)
		near(t, ic, 100*ib, 2e-11)
		near(t, ic, sign*0.00105, 0.00002)
		near(t, ic+ib+amps(t, c, "q", 2), 0, 1e-12)
		var total float64
		for _, id := range []string{"drive", "v", "rb", "rc", "q"} {
			value, ok := c.Power(id)
			if !ok {
				t.Fatal("missing power", id)
			}
			total += value
		}
		near(t, total, 0, 1e-12)
		drive.Volts = sign * 12
		run(t, c, 1)
		near(t, voltage(t, c, "c"), 0, 0.15)
		drive.Volts = 0
		run(t, c, 1)
		near(t, amps(t, c, "q", 0), 0, 1e-10)
	}
}

func TestMOS(t *testing.T) {
	for _, sign := range []float64{1, -1} {
		var m sim.Component = sim.NewNMOS("m", "d", "g", g)
		if sign < 0 {
			m = sim.NewPMOS("m", "d", "g", g)
		}
		gate := sim.NewVoltageSource("gate", "g", g, 0)
		c := circuit(t, 1e-6, m, gate, sim.NewVoltageSource("v", "a", g, sign*5), sim.NewResistor("r", "a", "d", 1e3))
		for _, v := range []float64{0, 5, 2, 0} {
			gate.Volts = sign * v
			run(t, c, 1)
			vd := sign * voltage(t, c, "d")
			near(t, amps(t, c, "m", 1), 0, 0)
			near(t, amps(t, c, "m", 0), sign*(5-vd)/1000, 1e-11)
			switch v {
			case 0:
				near(t, vd, 5, 1e-7)
			case 5:
				near(t, vd, 0.071, 0.002)
			case 2:
				near(t, vd, 2.5/1.025, 1e-7)
			}
		}
	}
}

func TestErrors(t *testing.T) {
	r := sim.NewResistor("r", "p", "q", 1)
	if _, err := sim.New(0, r); err == nil {
		t.Error("accepted zero time step")
	}
	if _, err := sim.New(1, r, r); err == nil {
		t.Error("accepted duplicate ID")
	}
	if _, err := sim.New(1, sim.NewCapacitor("c", "p", g, -1)); err == nil {
		t.Error("accepted negative capacitor")
	}
	run(t, circuit(t, 1, r), 1)
	c := circuit(t, 1, sim.NewVoltageSource("v", "x", g, 3), sim.NewWire("w", "x", g))
	if !errors.Is(c.Step(), sim.ErrSingular) {
		t.Error("expected singular circuit")
	}
}

// A device defined outside the package, with once-per-step private state.
type counter struct {
	sim.Base
	count int
}

func (p *counter) Stamp(s *sim.Stamp)  { s.Current(0, 1, float64(p.count)) }
func (p *counter) Commit(s *sim.Stamp) { p.count++ }
func (p *counter) Reset()              { p.count = 0 }

func TestAtomicStep(t *testing.T) {
	p := &counter{Base: sim.Base{ID: "i", Nodes: []string{"a", g}}}
	v := sim.NewVoltageSource("v", "a", g, 1)
	c := circuit(t, 0.01, v, p, sim.NewCapacitor("c", "a", g, 1))
	run(t, c, 2)
	before := amps(t, c, "v", 0)
	near(t, before, -1, 1e-12)
	v.Waveform = func(float64) float64 { return math.NaN() }
	if !errors.Is(c.Step(), sim.ErrNonFinite) {
		t.Error("expected non-finite error")
	}
	near(t, c.Time(), 0.02, 0)
	near(t, voltage(t, c, "a"), 1, 0)
	near(t, amps(t, c, "v", 0), before, 0)
	if p.count != 2 {
		t.Fatal("bad commit count", p.count)
	}
	v.Waveform = func(t float64) float64 { return t * 100 }
	run(t, c, 1)
	near(t, amps(t, c, "c", 0), 200, 1e-10)
	c.Reset()
	if p.count != 0 {
		t.Fatal("failed to reset")
	}
}

func TestBDF2Resonance(t *testing.T) {
	// Ideal LC driven by a step: vC = 1-cos(t/sqrt(LC)), iL = sqrt(C/L)*sin(...).
	const l, c, dt = 1e-3, 1e-6, 1e-7
	src := sim.NewVoltageSource("v", "in", g, 1)
	net, err := sim.NewWithMethod(dt, sim.BDF2, src, sim.NewInductor("l", "in", "out", l), sim.NewCapacitor("c", "out", g, c))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		run(t, net, 1000)
		src.Volts = math.NaN()
		if net.Step() == nil {
			t.Fatal("expected failure")
		}
		src.Volts = 1
		run(t, net, 3500)
		angle := net.Time() / math.Sqrt(l*c)
		near(t, voltage(t, net, "out"), 1-math.Cos(angle), 0.00006)
		near(t, amps(t, net, "l", 0), math.Sqrt(c/l)*math.Sin(angle), 0.000002)
		net.Reset()
	}
}

func TestCMOSInverter(t *testing.T) {
	input := sim.NewVoltageSource("vin", "in", g, 0)
	c := circuit(t, 1e-8, sim.NewVoltageSource("vdd", "rail", g, 5), input,
		sim.NewNMOS("n", "out", "in", g), sim.NewPMOS("p", "out", "in", "rail"))
	for _, v := range []float64{0, 2.5, 5, 0, 5} {
		input.Volts = v
		run(t, c, 1)
		near(t, voltage(t, c, "out"), 5-v, 1e-8)
		near(t, amps(t, c, "n", 0)+amps(t, c, "p", 0), 0, 1e-11)
	}
}

func TestDisconnectedIsland(t *testing.T) {
	c := circuit(t, 1e-5, sim.NewVoltageSource("v", "rail", g, 5),
		sim.NewResistor("r1", "a", "b", 321), sim.NewResistor("r2", "b", "c", 492),
		sim.NewResistor("r3", "c", "a", 680))
	run(t, c, 10)
	near(t, voltage(t, c, "rail"), 5, 0)
	near(t, amps(t, c, "r1", 0), 0, 0)
}

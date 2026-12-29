package sim_test

import (
	"errors"
	"math"
	"testing"

	"flux/sim"
)

func TestIdealAmplifier(t *testing.T) {
	// Inverting gain -3, beyond the realistic model's default rails.
	source := sim.NewVoltageSource("V", "in", g, 6)
	op := sim.NewIdealOpAmp("U", g, "fb", "out")
	c := circuit(t, 1e-5, source, op, sim.NewResistor("in", "in", "fb", 1000), sim.NewResistor("f", "out", "fb", 3000))
	run(t, c, 1)
	near(t, voltage(t, c, "out"), -18, 1e-12)
	near(t, voltage(t, c, "fb"), 0, 1e-12)
	near(t, amps(t, c, "U", 0), .006, 1e-12)
	near(t, amps(t, c, "U", 1), 0, 0)
	near(t, amps(t, c, "U", 2), 0, 0)
	open := circuit(t, 1e-5, source, sim.NewIdealOpAmp("U", "in", g, "out"))
	if !errors.Is(open.Step(), sim.ErrSingular) {
		t.Error("unconstrained ideal output should fail")
	}
}

func TestOpAmpDynamics(t *testing.T) {
	source := sim.NewVoltageSource("V", "in", g, 20)
	o := sim.NewOpAmp("U", "in", "out", "out", "hi", "lo")
	c := circuit(t, 1e-6, source, o, sim.NewVoltageSource("P", "hi", g, 12), sim.NewVoltageSource("N", "lo", g, -12))
	run(t, c, 1)
	near(t, voltage(t, c, "out"), .5, 1e-3)
	run(t, c, 50)
	near(t, voltage(t, c, "out"), 12, 1e-3)
	source.Volts = -20
	run(t, c, 60)
	near(t, voltage(t, c, "out"), -12, 1e-3)
	source.Volts = 1
	run(t, c, 60)
	near(t, voltage(t, c, "out"), o.Gain/(1+o.Gain), 1e-8)
	c.Reset()
	run(t, c, 1)
	near(t, voltage(t, c, "out"), .5, 1e-3)
	o.GainBandwidth = 0
	if c.Step() == nil {
		t.Error("invalid bandwidth accepted")
	}
	o.GainBandwidth = 1e6
	run(t, c, 1)
	near(t, voltage(t, c, "out"), .5+.5*2*math.Pi/(1+2*math.Pi), 1e-4)
}

func TestOpAmpLoading(t *testing.T) {
	o := sim.NewOpAmp("U", "in", g, "out", "hi", "lo")
	o.Gain = 100
	c := circuit(t, 1e-5, o, sim.NewVoltageSource("V", "in", g, .04), sim.NewResistor("load", "out", g, 50),
		sim.NewVoltageSource("P", "hi", g, 12), sim.NewVoltageSource("N", "lo", g, -12))
	run(t, c, 100)
	near(t, voltage(t, c, "out"), 2, 1e-10)
	near(t, amps(t, c, "U", 0), -.04, 1e-10)
	near(t, amps(t, c, "U", 1), .04*(1/2e6+1e-9), 1e-12)
}

func TestOpAmpSupplies(t *testing.T) {
	pos := sim.NewVoltageSource("P", "hi", g, 5)
	neg := sim.NewVoltageSource("N", "lo", g, -3)
	in := sim.NewVoltageSource("V", "in", g, 8)
	o := sim.NewOpAmp("U", "in", g, "out", "hi", "lo")
	c := circuit(t, 1e-5, pos, neg, in, o, sim.NewResistor("R", "out", g, 950))
	for _, tc := range []struct{ hi, lo, input, target float64 }{
		{5, -3, 8, 5}, {5, -3, -8, -3}, {3.3, 0, 8, 3.3}, {3.3, 0, -8, 0},
		{0, 0, 8, 0}, {-3, 5, 8, 0}, {7, -4, 8, 7},
	} {
		pos.Volts, neg.Volts, in.Volts = tc.hi, tc.lo, tc.input
		run(t, c, 8)
		near(t, voltage(t, c, "out"), tc.target*.95, 1e-7)
		// Output current must actually pass through the appropriate supply.
		load := tc.target / 1000
		standby := (tc.hi - tc.lo) / o.SupplyOhms
		near(t, amps(t, c, "P", 0), -standby-math.Max(load, 0), 2e-8)
		near(t, amps(t, c, "N", 0), standby-math.Min(load, 0), 2e-8)
		var total float64
		for i := range 5 {
			total += amps(t, c, "U", i)
		}
		near(t, total, 0, 1e-12)
		power, _ := c.Power("U")
		if power < -1e-9 {
			t.Errorf("op-amp generated %g W", -power)
		}
	}
}

func TestOpAmpResistiveSupply(t *testing.T) {
	// The rail, output and load are solved together. An ideal 5 V supply
	// behind 100 ohms sags under both standby and output current.
	o := sim.NewOpAmp("U", "supply", g, "out", "hi", g)
	c := circuit(t, 1e-5, o, sim.NewVoltageSource("P", "supply", g, 5),
		sim.NewResistor("series", "supply", "hi", 100), sim.NewResistor("load", "out", g, 950))
	run(t, c, 10)
	rail := 5 / (1 + 100/o.SupplyOhms + 100.0/1000)
	near(t, voltage(t, c, "hi"), rail, 1e-6)
	near(t, voltage(t, c, "out"), .95*rail, 1e-6)
}

func TestComparator(t *testing.T) {
	source := sim.NewVoltageSource("V", "in", g, 0)
	part := sim.NewComparator("U", "in", "ref", "out")
	part.HighVolts = 3.3
	c := circuit(t, 1e-5, part, source, sim.NewVoltageSource("R", "ref", g, 1))
	for _, pair := range [][2]float64{{0, 0}, {1, 0}, {1 + 1e-10, 3.3}, {1, 0}} {
		source.Volts = pair[0]
		run(t, c, 1)
		near(t, voltage(t, c, "out"), pair[1], 1e-10)
	}
	part.Hysteresis = .2
	for _, pair := range [][2]float64{{1.05, 0}, {1.2, 3.3}, {.95, 3.3}, {.8, 0}, {1.2, 3.3}} {
		source.Volts = pair[0]
		run(t, c, 1)
		near(t, voltage(t, c, "out"), pair[1], 1e-10)
	}
	c.Reset()
	source.Volts = 1.01
	run(t, c, 1)
	near(t, voltage(t, c, "out"), 0, 0)
	part.Hysteresis = -1
	if c.Step() == nil {
		t.Error("negative hysteresis accepted")
	}
}

func TestLogicTruthTables(t *testing.T) {
	for k, table := range map[sim.GateKind]string{
		sim.Buffer: "0011", sim.NOT: "1100", sim.AND: "0001", sim.NAND: "1110", sim.OR: "0111", sim.NOR: "1000", sim.XOR: "0110", sim.XNOR: "1001",
	} {
		t.Run(string(k), func(t *testing.T) {
			a, b := sim.NewVoltageSource("A", "a", g, 0), sim.NewVoltageSource("B", "b", g, 0)
			inputs := []string{"a", "b"}
			part := sim.NewLogicGate("U", k, "out", inputs[:k.Inputs()]...)
			part.HighVolts = 3.3
			c := circuit(t, 1e-5, a, b, part)
			for i, want := range table {
				a.Volts, b.Volts = float64(i/2)*1.66, float64(i%2)*1.66
				run(t, c, 1)
				near(t, voltage(t, c, "out"), float64(want-'0')*3.3, 1e-12)
			}
		})
	}
	for _, gate := range []*sim.LogicGate{sim.NewLogicGate("U", sim.AND, "y", "a"), sim.NewLogicGate("U", "BAD", "y")} {
		if _, err := sim.New(1e-5, gate); err == nil {
			t.Error("invalid gate accepted")
		}
	}
}

func TestLogicCascadeAndLoop(t *testing.T) {
	v := sim.NewVoltageSource("V", "a", g, 0)
	c := circuit(t, 1e-5, v, sim.NewLogicGate("U1", sim.NOT, "b", "a"), sim.NewLogicGate("U2", sim.NOT, "y", "b"), sim.NewResistor("load", "y", g, 100))
	run(t, c, 1)
	near(t, voltage(t, c, "y"), 0, 1e-12)
	v.Volts = 5
	run(t, c, 1)
	near(t, voltage(t, c, "y"), 4, 1e-12)
	near(t, amps(t, c, "U2", 0), -.04, 1e-12)
	loop := circuit(t, 1e-5, sim.NewLogicGate("U", sim.NOT, "y", "y"))
	for _, want := range []float64{5, 0, 5, 0} {
		run(t, loop, 1)
		near(t, voltage(t, loop, "y"), want, 2e-7)
	}
}

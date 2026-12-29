package sim_test

import (
	"errors"
	"flux/sim"
	"math"
	"testing"
)

func TestFloatingNetworks(t *testing.T) {
	c := circuit(t, 1e-5,
		sim.NewVoltageSource("A", "plus", "minus", 9),
		sim.NewResistor("load", "plus", "minus", 300),
		sim.NewVoltageSource("B", "b", "ref", 3),
		sim.NewResistor("top", "b", "mid", 100),
		sim.NewResistor("bottom", "mid", "ref", 200),
		sim.NewWire("unused", "open", "end"),
		sim.NewNMOS("mos", "plus", "gate", "minus"),
		sim.NewLED("led", "mid", "floating", 2))
	run(t, c, 5)
	near(t, voltage(t, c, "mid"), 2, 1e-12)
	near(t, amps(t, c, "load", 0), .03, 1e-12)
	near(t, amps(t, c, "led", 0), 0, 1e-12)
	near(t, voltage(t, c, "floating"), 2, 1e-12)
}

func TestSupplyDropout(t *testing.T) {
	o := sim.NewOpAmp("amp", "in", g, "out", "rail", g)
	c := circuit(t, 1e-5, o, sim.NewVoltageSource("v", "in", g, 5), sim.NewResistor("feed", "in", "rail", 1000), sim.NewResistor("load", "out", g, 100))
	run(t, c, 20)
	rail, out := voltage(t, c, "rail"), voltage(t, c, "out")
	if rail <= 1 || rail >= 1.2 {
		t.Fatalf("expected partial startup, got %g V", rail)
	}
	near(t, amps(t, c, "amp", 0), -out/100, 1e-10)
	near(t, amps(t, c, "amp", 3), (5-rail)/1000, 1e-10)
}

func TestLocalFeedbackDelay(t *testing.T) {
	c := circuit(t, 1e-5, sim.NewVoltageSource("in", "i", g, 5), sim.NewLogicGate("loop", sim.NOT, "y", "y"),
		sim.NewLogicGate("buf", sim.Buffer, "o", "i"), sim.NewIdealOpAmp("unused", "i", "floating", "unloaded"))
	run(t, c, 1)
	near(t, voltage(t, c, "o"), 5, 1e-10)
	near(t, voltage(t, c, "y"), 5, 2e-7)
}

func TestHighForwardBias(t *testing.T) {
	c := circuit(t, 1e-5, sim.NewVoltageSource("s", "in", g, 48), sim.NewLED("led", "in", g, 2))
	run(t, c, 2)
	near(t, voltage(t, c, "in"), 48, 1e-10)
}

func TestWeakReturnPrecision(t *testing.T) {
	// 1 pS can be rounded away entirely next to a 10 uOhm shunt.
	// The two returns still fix the rail voltages at +4 V and -2 V.
	src := sim.NewVoltageSource("v", "p", "n", 6)
	net := circuit(t, 1e-5, src, sim.NewResistor("r", "p", "n", 1e-5),
		sim.NewResistor("rp", "p", g, 2e12), sim.NewResistor("rn", "n", g, 1e12))
	run(t, net, 1)
	near(t, voltage(t, net, "p"), 4, 1e-11)
	near(t, voltage(t, net, "n"), -2, 1e-11)
	near(t, amps(t, net, "rp", 0), 2e-12, 1e-22)
	src.Waveform = func(float64) float64 { return math.NaN() }
	if !errors.Is(net.Step(), sim.ErrNonFinite) || net.Time() != net.DT() {
		t.Fatal("failed solve committed state")
	}
	near(t, voltage(t, net, "n"), -2, 1e-11)
	src.Waveform = nil
	src.Volts = 3
	run(t, net, 1)
	near(t, voltage(t, net, "n"), -1, 1e-11)
}

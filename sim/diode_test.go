package sim_test

import (
	"math"
	"testing"

	"flux/sim"
)

func TestDiodeCurves(t *testing.T) {
	for _, d := range []struct {
		model       sim.Component
		vf, maxLeak float64
	}{
		{sim.NewRectifier("D", "a", g, 0.7), 0.7, 1e-9},
		{sim.NewSchottky("D", "a", g, 0.3), 0.3, 1e-6},
		{sim.NewZener("D", "a", g, 5.1), 0.7, 1e-9},
	} {
		source := sim.NewVoltageSource("v", "in", g, 10+d.vf)
		c := circuit(t, 1e-5, source, sim.NewResistor("r", "in", "a", 1000), d.model)
		run(t, c, 1)
		near(t, voltage(t, c, "a"), d.vf, 1e-8)
		near(t, amps(t, c, "D", 0), 0.01, 1e-10)
		source.Volts = -3
		run(t, c, 1)
		leak := amps(t, c, "D", 0)
		if leak >= 0 || math.Abs(leak) > d.maxLeak {
			t.Fatalf("%T: unexpected leakage %g", d.model, leak)
		}
		near(t, amps(t, c, "D", 1), -leak, 1e-14)
		source.Volts = 0
		run(t, c, 1)
		near(t, amps(t, c, "D", 0), 0, 1e-12)
	}
}

func TestZenerBreakdown(t *testing.T) {
	z := sim.NewZener("z", g, "out", 5.1)
	v := sim.NewVoltageSource("v", "in", g, 0)
	c := circuit(t, 1e-6, z, v, sim.NewResistor("r", "in", "out", 1000))
	for _, vz := range []float64{5.1, 12, 3.3} {
		z.BreakdownVolts = vz
		v.Volts = vz + 5
		run(t, c, 1)
		near(t, voltage(t, c, "out"), vz, 1e-6)
		near(t, amps(t, c, "z", 0), -0.005, 1e-9)
		v.Volts = vz - 1
		run(t, c, 1)
		near(t, voltage(t, c, "out"), v.Volts, 1e-6)
	}
	z.BreakdownVolts = -1
	if c.Step() == nil {
		t.Fatal("negative breakdown magnitude accepted")
	}
}

func TestLEDBrightness(t *testing.T) {
	led := sim.NewLED("D", "a", g, 2)
	for _, pair := range [][2]float64{{-0.001, 0}, {0, 0}, {0.001, 0.1}, {0.005, 0.5}, {0.01, 1}, {0.02, 1}} {
		near(t, led.Brightness(pair[0]), pair[1], 1e-12)
	}
	led.ReferenceAmps = 0.02
	near(t, led.Brightness(0.005), 0.25, 1e-12)
}

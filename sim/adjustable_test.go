package sim_test

import (
	"math"
	"testing"

	"flux/sim"
)

func TestSineFrequencyChanges(t *testing.T) {
	src := sim.NewSineSource("v", "p", "n", 4, 50)
	net := circuit(t, 1e-5, src, sim.NewResistor("r", "p", "n", 1000))
	run(t, net, 500)
	near(t, voltage(t, net, "p"), 4, 1e-12)
	near(t, amps(t, net, "v", 0), -.004, 1e-14)
	src.Hertz = 0
	if net.Step() == nil || net.Time() != .005 {
		t.Fatal("invalid frequency advanced time")
	}
	src.Hertz = 100
	src.PeakVolts = 2
	run(t, net, 250)
	near(t, voltage(t, net, "p"), 0, 1e-12)
	run(t, net, 250)
	near(t, voltage(t, net, "p"), -2, 1e-12)
	net.Reset()
	run(t, net, 250)
	near(t, voltage(t, net, "p"), 2, 1e-12)
}

func TestPotentiometer(t *testing.T) {
	p := sim.NewPotentiometer("pot", "a", "w", g, 10000, .5)
	v := sim.NewVoltageSource("v", "a", g, 5)
	// With the wiper open, the full track must remain in circuit.
	net := circuit(t, 1e-5, v, p)
	for i := range 101 {
		p.Position = float64(i) / 100
		run(t, net, 1)
		near(t, voltage(t, net, "w"), 5*(1-p.Position), 1e-11)
		near(t, amps(t, net, "pot", 0), .0005, 1e-12)
		near(t, amps(t, net, "pot", 1), 0, 1e-12)
	}
	// With a load, the tap's Thevenin resistance is the parallel
	// combination of the two track sections plus the wiper contact.
	net = circuit(t, 1e-5, v, p, sim.NewResistor("load", "w", g, 1000))
	for _, x := range []float64{0, .25, .5, .75, 1, 0} {
		p.Position = x
		run(t, net, 1)
		want := 5 * (1 - x) * 1000 / (1000 + p.ContactOhms + x*(1-x)*p.Ohms)
		near(t, voltage(t, net, "w"), want, 1e-11)
		near(t, amps(t, net, "pot", 1), -want/1000, 1e-12)
		near(t, amps(t, net, "pot", 0)+amps(t, net, "pot", 1)+amps(t, net, "pot", 2), 0, 1e-12)
		pw, _ := net.Power("pot")
		near(t, pw, -5*amps(t, net, "v", 0)-want*want/1000, 1e-11)
	}
	// Using the pot as a rheostat with B tied to the wiper must also
	// remain solvable when the wiper reaches the tied end.
	net = circuit(t, 1e-5, v, p, sim.NewWire("link", "w", g))
	for _, x := range []float64{0, .5, 1} {
		p.Position = x
		run(t, net, 1)
		b := (1 - x) * p.Ohms
		near(t, amps(t, net, "pot", 0), 5/(x*p.Ohms+b*p.ContactOhms/(b+p.ContactOhms)), 1e-10)
	}
	for _, bad := range []float64{-.01, 1.01, math.NaN()} {
		p.Position = bad
		if net.Step() == nil {
			t.Fatalf("invalid position %g accepted", bad)
		}
	}
}

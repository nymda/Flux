package sim_test

import (
	"math"
	"testing"

	"flux/sim"
)

func TestSetDT(t *testing.T) {
	for _, method := range []sim.Method{sim.BackwardEuler, sim.BDF2} {
		c, err := sim.NewWithMethod(1e-5, method, sim.NewVoltageSource("V", "in", sim.Ground, 5), sim.NewResistor("R", "in", "out", 1000), sim.NewCapacitor("C", "out", sim.Ground, 1e-6))
		if err != nil {
			t.Fatal(err)
		}
		for range 20 {
			if err = c.Step(); err != nil {
				t.Fatal(err)
			}
		}
		before, _ := c.Voltage("out")
		elapsed := c.Time()
		for _, bad := range []float64{0, -1, math.Inf(1), math.NaN()} {
			if c.SetDT(bad) == nil || c.DT() != 1e-5 {
				t.Fatal("bad step", bad)
			}
		}
		if err = c.SetDT(.0001); err != nil || c.Time() != elapsed {
			t.Fatal(c.Time(), err)
		}
		if err = c.Step(); err != nil {
			t.Fatal(err)
		}
		want := (before + .1*5) / 1.1
		if v, _ := c.Voltage("out"); math.Abs(v-want) > 1e-10 || c.Time() != elapsed+.0001 {
			t.Fatal(v, want, c.Time())
		}
		c.Reset()
		if c.Time() != 0 || c.DT() != .0001 {
			t.Fatal(c.Time(), c.DT())
		}
	}
}

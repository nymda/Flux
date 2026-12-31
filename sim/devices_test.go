package sim

import (
	"math"
	"testing"
)

func deviceCircuit(t *testing.T, parts ...Component) *Circuit {
	t.Helper()
	c, err := New(10e-6, parts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func deviceSteps(t *testing.T, c *Circuit, n int) {
	t.Helper()
	for range n {
		if err := c.Step(); err != nil {
			t.Fatalf("at %g s: %v", c.Time(), err)
		}
	}
}

func TestEnvironmentalDevices(t *testing.T) {
	r := NewPhotoresistor("LDR", "v", Ground, 10000, 10)
	ntc := NewThermistor("RT", "v", Ground, 10000, 25)
	pd := NewPhotodiode("PD", Ground, "v", 50e-6, 1000)
	cell := NewPhotodiode("PV", "open", Ground, 50e-6, 1000)
	c := deviceCircuit(t, NewVoltageSource("V", "v", Ground, 5), r, ntc, pd, cell)
	deviceSteps(t, c, 1)
	v, _ := c.Voltage("open")
	i, _ := c.Current("PD", 0)
	if r.Resistance() != 1e4 || ntc.Resistance() != 1e4 || math.Abs(i+50e-6) > 1e-9 || v < .4 || v > .6 {
		t.Fatal(r.Resistance(), ntc.Resistance(), i, v)
	}
	r.Lux, ntc.Celsius, pd.Lux, cell.Lux = 1000, 75, 0, 0
	deviceSteps(t, c, 1)
	v, _ = c.Voltage("open")
	i, _ = c.Current("PD", 0)
	if r.Resistance() > 400 || ntc.Resistance() > 2000 || math.Abs(i) > 1e-9 || math.Abs(v) > 1e-6 {
		t.Fatal(r.Resistance(), ntc.Resistance(), i, v)
	}
}

func TestSwitchingDevices(t *testing.T) {
	for _, d := range []Component{
		NewThyristor("D", "a", Ground, "g", .002),
		NewTRIAC("D", "a", Ground, "g", .005),
		NewDIAC("D", "a", Ground, 32),
		NewSparkGap("D", "a", Ground, 32),
	} {
		supply := NewVoltageSource("V", "v", Ground, 10)
		gate := NewVoltageSource("G", "g", Ground, 0)
		c := deviceCircuit(t, supply, gate, d, NewResistor("R", "v", "a", 100))
		check := func(want int) {
			t.Helper()
			deviceSteps(t, c, 3)
			i, _ := c.Current("D", 0)
			if want == 0 && math.Abs(i) > 1e-8 || want != 0 && i*float64(want) < .02 {
				t.Fatalf("%T at %g V, gate %g: %g A; want sign %d", d, supply.Volts, gate.Volts, i, want)
			}
		}
		check(0)
		supply.Volts, gate.Volts = 40, 1
		check(1)
		supply.Volts, gate.Volts = 10, 0
		check(1)
		supply.Volts = 0
		check(0)
		supply.Volts, gate.Volts = -40, -1
		if _, scr := d.(*Thyristor); scr {
			check(0)
		} else {
			check(-1)
		}
		c.Reset()
		supply.Volts, gate.Volts = 10, 0
		check(0)
	}
}

func TestIsolatedDevices(t *testing.T) {
	xf := NewTransformer("T", "p", Ground, "s1", "s2", 500, 250)
	c := deviceCircuit(t, NewSineSource("V", "p", Ground, 10, 50), xf)
	deviceSteps(t, c, 500)
	v1, _ := c.Voltage("s1")
	v2, _ := c.Voltage("s2")
	if math.Abs(v1-v2-5) > .01 {
		t.Fatal("open winding", v1, v2)
	}
	c = deviceCircuit(t, NewSineSource("V", "p", Ground, 10, 50), xf, NewResistor("R", "s1", "s2", 1000))
	deviceSteps(t, c, 500)
	pri, _ := c.Current("T", 0)
	sec, _ := c.Current("T", 2)
	if math.Abs(sec+.005) > .00005 || pri < .0024 {
		t.Fatal("loaded winding", pri, sec)
	}
	coil := NewVoltageSource("V", "coil", Ground, 5)
	r := NewRelay("K", "coil", Ground, "common", "nc", "no", 5)
	c = deviceCircuit(t, coil, r, NewVoltageSource("Vs", "common", "return", 12),
		NewResistor("R1", "nc", "return", 100), NewResistor("R2", "no", "return", 100))
	for _, picked := range []bool{false, true, false} {
		deviceSteps(t, c, 400)
		nc, _ := c.Current("R1", 0)
		no, _ := c.Current("R2", 0)
		if r.Picked() != picked || (no > .1) != picked || (nc > .1) == picked {
			t.Fatal("relay", picked, nc, no)
		}
		if picked {
			coil.Volts = 0
		}
	}
}

func TestLampThermalResponse(t *testing.T) {
	v := NewVoltageSource("V", "v", Ground, -5)
	l := NewLamp("L", "v", Ground, 5, 1)
	c := deviceCircuit(t, v, l)
	deviceSteps(t, c, 1)
	i, _ := c.Current("L", 0)
	if math.Abs(i+2.4) > 1e-9 || l.Brightness() != 0 {
		t.Fatal("cold", i, l.Brightness())
	}
	deviceSteps(t, c, 8000)
	i, _ = c.Current("L", 0)
	if math.Abs(i+.2) > .001 || l.Brightness() < .99 {
		t.Fatal("hot", i, l.Brightness())
	}
	v.Volts = 0
	deviceSteps(t, c, 1)
	if l.Brightness() < .9 {
		t.Fatal("no afterglow")
	}
	deviceSteps(t, c, 8000)
	if l.Brightness() > .1 {
		t.Fatal("did not cool", l.Brightness())
	}
	c.Reset()
	if l.Brightness() != 0 {
		t.Fatal("reset")
	}
}

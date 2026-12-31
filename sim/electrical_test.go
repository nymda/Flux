package sim

import (
	"math"
	"testing"
)

func TestTransformerAC(t *testing.T) {
	// Compare a full cycle to the low-loss turns ratio and to the
	// reflected load. Start at the voltage crest so initial flux is near
	// the periodic solution, avoiding a long decaying magnetization bias.
	for _, reverse := range []bool{false, true} {
		p, q := 500., 250.
		if reverse {
			p, q = q, p
		}
		xf := NewTransformer("T", "p", Ground, "s1", "s2", p, q)
		src := NewVoltageSource("V", "p", Ground, 0)
		src.Waveform = func(t float64) float64 { return 4 * math.Cos(100*math.Pi*t) }
		c := deviceCircuit(t, src, xf, NewResistor("R", "s1", "s2", 500))
		var sum, mean, pin, pout float64
		for j := range 4000 {
			deviceSteps(t, c, 1)
			if j < 2000 {
				continue
			}
			v, _ := c.Voltage("p")
			a, _ := c.Voltage("s1")
			b, _ := c.Voltage("s2")
			vin, _ := c.Power("V")
			load, _ := c.Power("R")
			xp, _ := c.Power("T")
			if math.Abs(vin+load+xp) > 1e-9 || math.Abs(a-b-v*q/p) > .02*4*q/p {
				t.Fatalf("power or dot polarity at %d: %g %g %g", j, v, a-b, xp)
			}
			mean += a - b
			sum += (a - b) * (a - b)
			pin -= vin
			pout += load
		}
		rms := math.Sqrt(sum / 2000)
		t.Logf("%.0f:%.0f secondary RMS %.6g V, average %.6g V, in %.6g W out %.6g W", p, q, rms, mean/2000, pin/2000, pout/2000)
		if math.Abs(mean/2000) > .005 || math.Abs(rms/(4/math.Sqrt2*q/p)-1) > .015 || pin < pout || pin > pout*1.1 {
			t.Fatal("loaded AC transfer")
		}
	}
}

func TestTransformerBridge(t *testing.T) {
	// A floating secondary feeds two forward drops in each half-cycle.
	// The reservoir should charge above 3 V, never above the 5 V peak.
	c := deviceCircuit(t, NewSineSource("V", "p", Ground, 10, 50),
		NewTransformer("T", "p", Ground, "a", "b", 500, 250),
		NewRectifier("D1", "a", "out", .7), NewRectifier("D2", "b", "out", .7),
		NewRectifier("D3", "ret", "a", .7), NewRectifier("D4", "ret", "b", .7),
		NewCapacitor("C", "out", "ret", 100e-6), NewResistor("load", "out", "ret", 1000))
	var peaks [2]float64
	for j := range 6000 {
		deviceSteps(t, c, 1)
		i, _ := c.Current("load", 0)
		if i < -1e-9 || i > .005 {
			t.Fatal("rectified load", i)
		}
		if j >= 4000 {
			for n, id := range []string{"D1", "D2"} {
				di, _ := c.Current(id, 0)
				peaks[n] = max(peaks[n], di)
			}
			if i < .003 {
				t.Fatal("reservoir", i)
			}
		}
	}
	if peaks[0] < .01 || peaks[1] < .01 {
		t.Fatal("missing half-cycle", peaks)
	}
}

func TestBreakoverHoldingAndPolarity(t *testing.T) {
	for _, sign := range []float64{-1, 1} {
		d := NewDIAC("D", "a", Ground, 32)
		src := NewVoltageSource("V", "v", Ground, sign*40)
		r := NewResistor("R", "v", "a", 100000)
		c := deviceCircuit(t, src, r, d)
		deviceSteps(t, c, 4)
		if d.Conducting() {
			t.Fatal("insufficient holding current")
		}
		r.Ohms = 1000
		deviceSteps(t, c, 1)
		i, _ := c.Current("D", 0)
		if !d.Conducting() || math.Abs(sign*i-35./1005) > 1e-9 {
			t.Fatal("snapback", i)
		}
		src.Volts = sign * 6
		deviceSteps(t, c, 1)
		if d.Conducting() {
			t.Fatal("failed to release")
		}
	}
}

func TestArcFailurePreservesState(t *testing.T) {
	g := NewSparkGap("gap", "a", Ground, 1000)
	src := NewVoltageSource("V", "v", Ground, 1200)
	c := deviceCircuit(t, src, NewResistor("R", "v", "a", 10000), g)
	deviceSteps(t, c, 1)
	src.Waveform = func(float64) float64 { return math.NaN() }
	if c.Step() == nil || !g.Conducting() || c.Time() != c.DT() {
		t.Fatal("failed step changed arc")
	}
	src.Waveform = nil
	src.Volts = 100
	deviceSteps(t, c, 1)
	if !g.Conducting() {
		t.Fatal("lost holding state")
	}
	c.Reset()
	deviceSteps(t, c, 1)
	if g.Conducting() {
		t.Fatal("reset failed to clear arc")
	}
}

func TestRelayContactTiming(t *testing.T) {
	coil := NewVoltageSource("V", "coil", Ground, 5)
	k := NewRelay("K", "coil", Ground, "common", "nc", "no", 5)
	c := deviceCircuit(t, coil, k, NewVoltageSource("Vs", "common", "return", 12),
		NewResistor("R1", "nc", "return", 100), NewResistor("R2", "no", "return", 100))
	for j := range 1500 {
		if j == 750 {
			coil.Volts = 2.5
		} // between pickup and release
		if j == 950 {
			coil.Volts = 0
		}
		deviceSteps(t, c, 1)
		i, _ := c.Current("K", 0)
		nc, _ := c.Current("R1", 0)
		no, _ := c.Current("R2", 0)
		if j == 99 && math.Abs(i-.05*(1-math.Exp(-1))) > .0001 {
			t.Fatal("RL response", i)
		}
		if k.Picked() != (no > .1) || k.Picked() == (nc > .1) || (j == 500 && k.Picked()) || (j == 949 && !k.Picked()) || (j == 1499 && k.Picked()) {
			t.Fatalf("step %d picked=%v nc=%g no=%g", j, k.Picked(), nc, no)
		}
	}
}

func TestMOSBodyDiodes(t *testing.T) {
	for _, sign := range []float64{1, -1} {
		var m Component = NewNMOS("M", "d", Ground, Ground)
		if sign < 0 {
			m = NewPMOS("M", "d", Ground, Ground)
		}
		c := deviceCircuit(t, m, NewVoltageSource("V", "v", Ground, -sign*5), NewResistor("R", "v", "d", 1000))
		deviceSteps(t, c, 1)
		d, _ := c.Voltage("d")
		i, _ := c.Current("M", 0)
		g, _ := c.Current("M", 1)
		if -d*sign < .6 || -d*sign > .8 || -i*sign < .004 || g != 0 {
			t.Fatal("body diode", sign, d, i, g)
		}
	}
}

func TestPhotodiodePowerAndSensors(t *testing.T) {
	pd := NewPhotodiode("PD", "a", Ground, 50e-6, 1000)
	r := NewPhotoresistor("R", "v", Ground, 1e4, 0)
	ntc := NewThermistor("NTC", "v", Ground, 1e4, -50)
	c := deviceCircuit(t, pd, NewResistor("load", "a", Ground, 1000), NewVoltageSource("V", "v", Ground, 1), r, ntc)
	var lastLight, lastHeat float64
	for j, lux := range []float64{0, 1, 10, 1000, 100000} {
		r.Lux = lux
		ntc.Celsius = float64(j*50 - 50)
		deviceSteps(t, c, 1)
		ir, _ := c.Current("R", 0)
		it, _ := c.Current("NTC", 0)
		p, _ := c.Power("PD")
		v, _ := c.Voltage("a")
		if !(ir > lastLight && it > lastHeat && p < 0 && math.Abs(v-.05) < 1e-6) {
			t.Fatal("sensor response", ir, it, p, v)
		}
		lastLight, lastHeat = ir, it
	}
}

func TestArcRequiresCurrent(t *testing.T) {
	v := NewVoltageSource("V", "v", Ground, 1200)
	r := NewResistor("R", "v", "a", 10e6)
	g := NewSparkGap("gap", "a", Ground, 1000)
	c := deviceCircuit(t, v, r, g)
	check := func(on bool) {
		t.Helper()
		deviceSteps(t, c, 1)
		i, _ := c.Current("gap", 0)
		if g.Conducting() != on || (on && math.Abs(i) < .001) || (!on && math.Abs(i) >= 1e-10) {
			t.Fatalf("t=%g s, conducting=%v current=%g A, want arc=%v", c.Time(), g.Conducting(), i, on)
		}
	}
	for range 6 {
		check(false)
	} // enough voltage, at most 120 uA
	r.Ohms = 10000
	check(true)
	v.Volts = 30
	check(true) // 1.5 mA below the firing voltage
	v.Volts = 20
	check(false)
	v.Volts = -1200
	check(true)
	v.Volts = 1200
	check(true)
	r.Ohms = 1e12
	for range 6 {
		check(false)
	}
	v.Volts = 0
	check(false)
}

func TestGateDriveWithInductiveLoad(t *testing.T) {
	for _, sw := range []Component{NewThyristor("D", "a", Ground, "g", .002), NewTRIAC("D", "a", Ground, "g", .005)} {
		gate := NewVoltageSource("G", "g", Ground, 1)
		c := deviceCircuit(t, sw, gate, NewVoltageSource("V", "v", Ground, 5), NewInductor("L", "v", "a", .1))
		// In 10 us the coil can only reach about 0.4 mA. The gate must
		// keep driving the device until the main current can hold it.
		deviceSteps(t, c, 40)
		gate.Volts = 0
		deviceSteps(t, c, 10)
		i, _ := c.Current("D", 0)
		if i < .019 || i > .022 {
			t.Fatalf("%T: %g A", sw, i)
		}
	}
}

func TestCapacitorDischargeGap(t *testing.T) {
	src := NewVoltageSource("V", "v", Ground, 1200)
	g := NewSparkGap("D", "a", Ground, 1000)
	c := deviceCircuit(t, src, g, NewResistor("R", "v", "a", 5e6), NewCapacitor("C", "a", Ground, 1e-9))
	flashes := 0
	for range 3000 {
		deviceSteps(t, c, 1)
		i, _ := c.Current("D", 0)
		if g.Conducting() {
			if i < .09 || i > .11 {
				t.Fatal("charge discharge current", i)
			}
			flashes++
		} else if math.Abs(i) > 1e-10 {
			t.Fatal("gap leakage", i)
		}
	}
	if flashes != 3 {
		t.Fatal("expected three discharges in 30 ms", flashes)
	}
}

func TestIdleIdealDriverCurrent(t *testing.T) {
	c := deviceCircuit(t, NewIdealOpAmp("U", Ground, Ground, "y"), NewVoltageSource("V", "y", Ground, 10))
	deviceSteps(t, c, 1)
	i, _ := c.Current("U", 0)
	j, _ := c.Current("V", 0)
	if math.Abs(i+j) > 1e-15 {
		t.Fatal("idle output KCL", i, j)
	}
}

func TestTransformerDC(t *testing.T) {
	for _, method := range []Method{BackwardEuler, BDF2} {
		for _, load := range []float64{0, 100} {
			src := NewVoltageSource("V", "p", Ground, 5)
			xf := NewTransformer("T", "p", Ground, "s1", "s2", 500, 250)
			parts := []Component{src, xf}
			if load > 0 {
				parts = append(parts, NewResistor("R", "s1", "s2", load))
			}
			c, err := NewWithMethod(10e-6, method, parts...)
			if err != nil {
				t.Fatal(err)
			}
			secondary := func() float64 {
				a, _ := c.Voltage("s1")
				b, _ := c.Voltage("s2")
				return a - b
			}
			for _, v := range []float64{5, 0, -5, 5} {
				src.Volts = v
				deviceSteps(t, c, 100)
				pulse := secondary()
				deviceSteps(t, c, 9900)
				ip, _ := c.Current("T", 0)
				is, _ := c.Current("T", 2)
				t.Logf("method=%d load=%g Vin=%g Vs(1ms)=%g Vs(100ms)=%g Ip=%g Is=%g", method, load, v, pulse, secondary(), ip, is)
				if v == 0 {
					// Setting the drive to zero shorts the primary. Its residual
					// magnetizing current decays with the unsaturated L/R time.
					if pulse >= -.1 || secondary() >= 0 || math.Abs(secondary()) > .006 || ip <= 0 || ip > .012 {
						t.Fatal("turn-off decay")
					}
					continue
				}
				if pulse*v <= 0 || math.Abs(pulse) < .1 || math.Abs(secondary()) > 1e-7 || math.Abs(ip-v) > 1e-6 || math.Abs(is) > 1e-9 {
					t.Fatal("DC response must settle to copper loss only")
				}
			}
			c.Reset()
			deviceSteps(t, c, 100)
			if math.Abs(secondary()-2.5) > .04 {
				t.Fatal("reset", secondary())
			}
		}
	}
}

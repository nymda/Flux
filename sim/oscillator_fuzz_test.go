package sim_test

import (
	"math"
	"slices"
	"testing"

	"flux/sim"
)

// Each run includes two make/break transitions. Keep the parameters in
// physical ranges while allowing the fuzzer to mutate them independently.
type tank struct {
	dt, volts, l, c, r, loss float64
	on                       int
	button                   *sim.Button
	parts                    []sim.Component
}

func oscillator(data []byte) tank {
	x := tank{
		dt: float64(1+data[0]%50) * 1e-6, volts: float64(2 + data[1]%11),
		l: math.Pow10(int(data[2]%4) - 3), c: float64(1+data[3]%100) * 1e-6,
		r: float64(10 + 5*int(data[4])), loss: float64(1 + data[5]%100),
		on: 8 + int(data[6]), button: sim.NewButton("sw", "p", "h"),
	}
	x.parts = []sim.Component{
		sim.NewVoltageSource("v", "p", "n", x.volts), x.button,
		sim.NewInductor("l", "h", "b", x.l), sim.NewResistor("r", "b", "n", x.r),
		sim.NewCapacitor("c", "b", "tap", x.c), sim.NewResistor("loss", "tap", "h", x.loss),
	}
	return x
}

func (x tank) exercise(t *testing.T, mode byte, check func(*sim.Circuit)) {
	if mode&128 != 0 {
		slices.Reverse(x.parts)
	}
	net := circuit(t, x.dt, x.parts...)
	for i := range 4 * x.on {
		x.button.Pressed = i/x.on%2 == 0
		if err := net.Step(); err != nil {
			t.Fatalf("step %d, pressed=%v: %v", i, x.button.Pressed, err)
		}
		if net.Time() != float64(i+1)*x.dt {
			t.Fatal("step skipped")
		}
		check(net)
	}
}

func seedOscillators(f *testing.F) {
	for _, mode := range []byte{0, 1, 2, 3, 128, 129, 130, 131} {
		f.Add([]byte{9, 3, 3, 14, 18, 9, 92, mode, 6})
	}
}

func FuzzOpenOscillator(f *testing.F) {
	seedOscillators(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 9 {
			return
		}
		x := oscillator(data)
		mode := data[7]
		x.parts = append(x.parts, sim.NewSchottky("d", "tap", "gate", .3),
			sim.NewLED("led", "out", "load", 2), sim.NewResistor("load", "load", g, 100))
		switch mode % 4 {
		case 0:
			x.parts = append(x.parts, sim.NewNMOS("m", "n", "gate", "out"))
		case 1:
			x.parts = append(x.parts, sim.NewPMOS("m", "out", "gate", "n"))
		case 2:
			x.parts = append(x.parts, sim.NewNMOS("m", "out", "gate", "p"))
		case 3:
			x.parts = append(x.parts, sim.NewWire("link", "gate", "out"))
		}
		// Independent backward Euler reference: the inductor is in
		// parallel with a series RC path. Solve for their shared drop.
		il, vc := 0., 0.
		x.exercise(t, mode, func(net *sim.Circuit) {
			rs := x.button.OffOhms
			if x.button.Pressed {
				rs = x.button.OnOhms
			}
			feed := 1 / (rs + x.r)
			rc := 1 / (x.loss + x.dt/x.c)
			v := (feed*x.volts - il - rc*vc) / (feed + x.dt/x.l + rc)
			il += v * x.dt / x.l
			vc -= (v + vc) * rc * x.dt / x.c
			got := voltage(t, net, "b") - voltage(t, net, "tap")
			if !(math.Abs(got-vc) < 1e-7 && math.Abs(amps(t, net, "l", 0)-il) < 1e-8 && math.Abs(amps(t, net, "led", 0)) < 1e-12) {
				t.Fatalf("t=%g: capacitor %g want %g, inductor %g want %g", net.Time(), got, vc, amps(t, net, "l", 0), il)
			}
		})
	})
}

func FuzzLoadedOscillator(f *testing.F) {
	seedOscillators(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 9 {
			return
		}
		x := oscillator(data)
		mode := data[7]
		x.parts = append(x.parts, sim.NewWire("ground", "n", g),
			sim.NewSchottky("d", "tap", "gate", .3), sim.NewResistor("pull", "gate", g, math.Pow10(3+int(data[8]%5))),
			sim.NewLED("led", "out", "load", 2), sim.NewResistor("load", "load", g, 50+float64(data[8])))
		if mode&1 == 0 {
			x.parts = append(x.parts, sim.NewNMOS("m", "p", "gate", "out"))
		} else {
			x.parts = append(x.parts, sim.NewPMOS("m", "out", "gate", "p"))
		}
		x.exercise(t, mode, func(net *sim.Circuit) {
			i := amps(t, net, "load", 0)
			md := amps(t, net, "m", 0)
			if mode&1 != 0 {
				md = -md
			}
			if !(math.Abs(i-amps(t, net, "led", 0)) < 1e-9 && math.Abs(md-i) < 1e-9 && math.Abs(amps(t, net, "pull", 0)-amps(t, net, "d", 0)) < 1e-9) {
				t.Fatalf("KCL at t=%g: load=%g MOS=%g LED=%g", net.Time(), i, md, amps(t, net, "led", 0))
			}
		})
	})
}

func FuzzWeakReturnOscillator(f *testing.F) {
	seedOscillators(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 9 {
			return
		}
		x := oscillator(data)
		// Two high-impedance paths fix the common-mode voltage. Neither
		// can be removed, even though their currents may be picoamps.
		k := float64(1 + data[7]%4)
		r := math.Pow10(6 + int(data[8]%7))
		x.parts = append(x.parts, sim.NewResistor("rp", "p", g, r*k), sim.NewResistor("rn", "n", g, r))
		x.exercise(t, data[7], func(net *sim.Circuit) {
			got, want := voltage(t, net, "n"), -x.volts/(1+k)
			if !(math.Abs(got-want) < 1e-7) {
				t.Fatalf("t=%g: negative rail %g V want %g V", net.Time(), got, want)
			}
		})
	})
}

func FuzzMOSReturnOscillator(f *testing.F) {
	seedOscillators(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 9 {
			return
		}
		x := oscillator(data)
		mode := data[7]
		// Add a second path around the transistor in the reported
		// circuit. Now the solver must actually solve the MOS/LED branch.
		r := math.Pow10(3 + int(data[8]%10))
		x.parts = append(x.parts, sim.NewSchottky("d", "tap", "gate", .3),
			sim.NewLED("led", "out", "load", 2), sim.NewResistor("load", "load", g, 100))
		if mode&1 == 0 {
			x.parts = append(x.parts, sim.NewNMOS("m", "n", "gate", "out"))
		} else {
			x.parts = append(x.parts, sim.NewPMOS("m", "n", "gate", "out"))
		}
		if mode&2 == 0 {
			x.parts = append(x.parts, sim.NewResistor("return", "n", "out", r))
		} else {
			x.parts = append(x.parts, sim.NewResistor("return", "p", g, r))
		}
		x.exercise(t, mode, func(net *sim.Circuit) {
			i := amps(t, net, "m", 0)
			ir := amps(t, net, "return", 0)
			led := amps(t, net, "led", 0)
			if !(math.Abs(i+ir) < 1e-10 && math.Abs(led-amps(t, net, "load", 0)) < 1e-10) {
				t.Fatalf("return KCL t=%g MOS=%g resistor=%g LED=%g", net.Time(), i, ir, led)
			}
			if mode&2 == 0 {
				if !(math.Abs(voltage(t, net, "n")) < 1e-7 && math.Abs(led) < 1e-12) {
					t.Fatalf("floating return: n=%g LED=%g", voltage(t, net, "n"), led)
				}
			} else if !(math.Abs(i-led) < 1e-10) {
				t.Fatalf("load KCL: MOS=%g LED=%g", i, led)
			}
		})
	})
}

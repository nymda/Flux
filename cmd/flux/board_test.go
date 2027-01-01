package main

import (
	"encoding/json"
	"flux/examples"
	"math"
	"testing"
)

func example(i int) board {
	if i == 3 {
		return blank()
	}
	name := []string{startupExample, "RC low-pass.flx", "NPN driver.flx", "", "Op-amp gain x2.flx", "XOR & LED.flx", "Sine divider.flx", "Nested divider.flx", "CMOS NAND.flx", "Relay lamps.flx", "555 astable.flx"}[i]
	b, err := readExample(examples.Files, name)
	if err != nil {
		panic(err)
	}
	return b
}

// The editable startup example may have different resistor values. The
// voltage and LED brightness regressions require this specific load.
func loadedRC() board {
	b := example(0)
	b.Parts[b.index("R1")].Value = 1000
	b.Parts[b.index("R2")].Value = 680
	return b
}

// Regression: an older save with a button, resistor and reversed horizontal
// LED makes a complete loop without an explicit ground or colour metadata.
func TestSavedButtonLoop(t *testing.T) {
	var b board
	b.add(part{Kind: kindDCSource, At: point{-6, 0}, Turn: 1, Value: 5})
	b.add(part{Kind: "button", At: point{0, -2}})
	b.add(part{Kind: kindResistor, At: point{3, 2}, Value: 1000})
	b.add(part{Kind: "LED", At: point{-3, 2}, Turn: 2, Value: 2})
	b.add(part{Kind: "wire", At: point{-6, -2}, End: point{-2, -2}})
	b.add(part{Kind: "wire", At: point{2, -2}, End: point{5, 2}})
	b.add(part{Kind: "wire", At: point{1, 2}, End: point{-1, 2}})
	b.add(part{Kind: "wire", At: point{-5, 2}, End: point{-6, 2}})
	data, _ := json.Marshal(b)
	var saved board
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	a := &app{}
	a.open(saved)
	for _, pressed := range []bool{false, true, false} {
		if pressed {
			a.operate(a.index("B1"))
		} else if a.held != "" {
			a.release()
		}
		a.once()
		if a.fault != nil {
			t.Fatal(a.fault)
		}
		i, ok := a.sim.Current("D1", 0)
		if !ok || (pressed && math.Abs(i-0.003061) > 1e-6) || (!pressed && math.Abs(i) > 1e-9) {
			t.Fatalf("pressed %t: current %g", pressed, i)
		}
	}
	after, _ := json.Marshal(a.board)
	if string(after) != string(data) {
		t.Fatal("solving changed the save")
	}
	a.selected = a.index("D1")
	if a.Parts[a.selected].ledColor() != defaultLEDColor {
		t.Fatal("missing colour fallback")
	}
	clock := a.sim.Time()
	a.edit, a.buffer = "color", "07afce"
	if !a.commitEdit() || clock != a.sim.Time() {
		t.Fatal("colour edit failed or reset simulation")
	}
	data, _ = json.Marshal(a.board)
	if err := json.Unmarshal(data, &saved); err != nil || saved.Parts[a.selected].ledColor() != "#07AFCE" {
		t.Fatal("colour not saved")
	}
	a.restore(false)
	if a.Parts[a.index("D1")].ledColor() != defaultLEDColor {
		t.Fatal("colour undo failed")
	}
	for _, bad := range []string{"GG0000", "ffff", "1234567", "#-12345"} {
		if _, valid := parseColor(bad); valid {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestVoltageReference(t *testing.T) {
	var b board
	b.add(part{Kind: "pulse", At: point{0, -2}, Turn: 1, Value: 5})
	b.add(part{Kind: kindDCSource, At: point{0, 2}, Turn: 1, Value: 3})
	check := func(want float64, ref string) {
		t.Helper()
		net, err := b.build()
		if err != nil {
			t.Fatal(err)
		}
		if err = net.Step(); err != nil {
			t.Fatal(err)
		}
		v, _ := net.PinVoltage("V2", 1)
		if math.Abs(v-want) > 1e-9 || net.autoRef != ref {
			t.Fatalf("V2 negative: %g, reference %q", v, net.autoRef)
		}
	}
	check(-3, "V1")
	b.add(part{Kind: "ground", At: point{0, -4}})
	check(-8, "")
	b.add(part{Kind: kindResistor, At: point{10, 5}, Value: 1000})
	net, err := b.build()
	if err != nil || net.Step() != nil || net.volts("R1") != 0 {
		t.Fatal("disconnected island should run with zero current")
	}
}

func TestPaletteDiodes(t *testing.T) {
	for _, kind := range []string{"rectifier", "schottky", "zener"} {
		b := example(0)
		i := b.index("D1")
		b.Parts[i].Kind = kind
		b.Parts[i].Value = library[kind].initial
		net, err := b.build()
		if err != nil {
			t.Fatal(err)
		}
		for range 1100 {
			if err := net.Step(); err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
		}
		if v := net.volts("D1"); v <= 0 || v > 0.8 {
			t.Fatalf("%s: %g V", kind, v)
		}
	}
}

func TestExamples(t *testing.T) {
	a := newApp()
	if a.fault != nil || a.filled != samples {
		t.Fatal(a.fault)
	}
	for i := range 3 {
		b := example(i)
		if i == 0 {
			b = loadedRC()
		}
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		var copy board
		if err = json.Unmarshal(data, &copy); err != nil {
			t.Fatal(err)
		}
		a.open(copy)
		for j := range 2500 {
			if i == 2 && j == 5 {
				a.operate(a.index("B1"))
			}
			if i == 2 && j == 999 {
				a.release()
			}
			a.once()
			if a.fault != nil {
				t.Fatalf("%s step %d: %v", b.Title, j, a.fault)
			}
			if j == 950 {
				switch i {
				case 0:
					if v := a.sim.volts("C1"); v < 3 || v > 3.4 {
						t.Fatalf("loaded RC: %g", v)
					}
					a.operate(a.index("S1"))
				case 1:
					if v := a.sim.volts("C1"); math.Abs(v-4.93) > 0.01 {
						t.Fatalf("RC: %g", v)
					}
				case 2:
					if v := a.sim.volts("Q1"); v > 0.2 {
						t.Fatalf("transistor on: %g", v)
					}
				}
			}
			if i == 2 && j == 1000 && a.sim.volts("Q1") < 3 {
				t.Error("transistor did not turn off")
			}
		}
	}
}

func TestEditor(t *testing.T) {
	a := newApp()
	a.Layout(1360, 840)
	a.open(example(3))
	click := func(p point) {
		pos := a.screen(p)
		a.mx, a.my = pos.X, pos.Y
		a.canvasClick(false)
	}
	a.choose(kindDCSource)
	click(point{-5, 0})
	a.choose(kindResistor)
	a.rotate()
	click(point{5, 0})
	a.choose("ground")
	click(point{0, 2})
	click(point{-5, -2})
	click(point{5, -2})
	click(point{-5, 2})
	click(point{5, 2})
	a.once()
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	if v := a.sim.volts("R1"); math.Abs(v-5) > 1e-10 {
		t.Fatalf("resistor voltage %g", v)
	}
	a.selected = a.index("R1")
	a.edit = "value"
	a.buffer = "2.2k"
	if !a.commitEdit() || a.Parts[a.selected].Value != 2200 {
		t.Fatal("failed edit")
	}
	a.remove()
	a.restore(false)
	if a.index("R1") < 0 {
		t.Fatal("failed undo")
	}
	a.restore(true)
	if a.index("R1") >= 0 {
		t.Fatal("failed redo")
	}
}

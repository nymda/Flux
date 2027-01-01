package main

import (
	"flux/sim"
	"math"
	"path/filepath"
	"reflect"
	"testing"
)

func logicFixture(t *testing.T, kind string, drive map[string]float64, load string, pull float64) (simulation, map[string]*sim.VoltageSource, map[string]string) {
	t.Helper()
	a := &app{}
	a.choose("CMOS " + kind)
	b := blank()
	p := a.previewPart(point{})
	b.add(p)
	sources := map[string]string{}
	ports := map[string]string{}
	for i, port := range p.Chip.ports() {
		name := port.Text
		q := p.pins()[i]
		ports[name] = "X1/" + port.ID
		if v, ok := drive[name]; ok {
			b.add(part{Kind: "power", At: q, Value: v})
			sources[name] = b.Parts[len(b.Parts)-1].ID
		}
		if name == load {
			d := 1
			if q.X < 0 {
				d = -1
			}
			b.add(part{Kind: kindResistor, At: q.add(point{2 * d, 0}), Value: 10000})
			b.add(part{Kind: "power", At: q.add(point{4 * d, 0}), Value: pull})
			sources["pull"] = b.Parts[len(b.Parts)-1].ID
		}
	}
	s, err := b.build()
	if err != nil {
		t.Fatal(err)
	}
	src := map[string]*sim.VoltageSource{}
	for name, id := range sources {
		src[name] = s.models[id].(*sim.VoltageSource)
	}
	return s, src, ports
}

func TestLogicBlockPlacement(t *testing.T) {
	for kind := range blockNames {
		t.Run(kind, func(t *testing.T) {
			a := &app{}
			a.Layout(1360, 840)
			a.open(blank())
			a.choose("CMOS " + kind)
			atGrid(a, point{})
			a.canvasClick(false)
			a.submit(3)
			if a.fault != nil || !a.Parts[0].Chip.fixedPins() {
				t.Fatal(a.fault)
			}
			path := filepath.Join(t.TempDir(), kind+".flx")
			if err := a.saveTo(path); err != nil {
				t.Fatal(err)
			}
			b, err := loadFrom(path)
			if err != nil || !reflect.DeepEqual(a.Parts, b.Parts) {
				t.Fatal("round trip", err)
			}
			for _, m := range a.sim.models {
				switch m.(type) {
				case *sim.NMOS, *sim.PMOS, *sim.Wire, *sim.Resistor:
				default:
					t.Fatalf("unexpected primitive %T", m)
				}
			}
		})
	}
}

func TestLogicStorage(t *testing.T) {
	for _, kind := range []string{"SR", "DFF", "JK"} {
		t.Run(kind, func(t *testing.T) {
			for _, v := range []float64{5, 3.3} {
				s, src, ports := logicFixture(t, kind, map[string]float64{"VDD": v, "VSS": 0, "S": 0, "R": 0, "CLK": 0, "D": 0, "J": 0, "K": 0}, "Q", 0)
				check := func(bits string, want int) {
					t.Helper()
					for i, key := range map[string][]string{"SR": {"S", "R"}, "DFF": {"D", "CLK"}, "JK": {"J", "CLK", "K"}}[kind] {
						src[key].Volts = v * float64(bits[i]-'0')
					}
					for step := range 3 {
						timerAdvance(t, s, 1)
						q, nq := s.volts("X1"), s.volts(ports["/Q"])
						// The second NOR sees the previous Q on the feedback path.
						settled := kind != "SR" || step > 0 || bits != "01"
						if math.Abs(q-v*float64(want)) > .08 || settled && math.Abs(nq-v*float64(1-want)) > .08 {
							t.Fatalf("%gV at %g, %s: Q=%g /Q=%g want %d", v, s.Time(), bits, q, nq, want)
						}
					}
				}
				switch kind {
				case "SR":
					check("01", 0)
					check("00", 0)
					check("10", 1)
					check("00", 1)
					check("01", 0)
				case "DFF":
					check("00", 0)
					check("10", 0)
					check("11", 1)
					check("01", 1)
					check("00", 1)
					check("01", 0)
				case "JK":
					check("000", 0)
					check("100", 0)
					check("110", 1)
					check("000", 1)
					check("010", 1)
					check("001", 1)
					check("011", 0)
					check("101", 0)
					check("111", 1)
					check("101", 1)
					check("111", 0)
				}
			}
		})
	}
}

func TestClockDivider(t *testing.T) {
	for _, kind := range []string{"DFF", "JK"} {
		g := gateLayout{board: blank()}
		p := part{Kind: "chip", Chip: cmosGate(kind)}
		g.add(p)
		pins := map[string]point{}
		for i, port := range p.Chip.ports() {
			pins[port.Text] = p.pins()[i]
		}
		g.add(part{Kind: "ground", At: pins["VSS"]})
		g.add(part{Kind: "power", At: pins["VDD"], Value: 5})
		g.add(part{Kind: "power", At: pins["CLK"]})
		if kind == "DFF" {
			g.wire(4, 1, 7, 1, 7, -8, -7, -8, -7, -1, -4, -1)
		} else {
			for _, k := range []string{"J", "K"} {
				g.add(part{Kind: "power", At: pins[k], Value: 5})
			}
		}
		s := timerNet(t, g)
		for i := range 120 {
			s.models["P2"].(*sim.VoltageSource).Volts = float64(i%2) * 5
			timerAdvance(t, s, 1)
			if (s.volts("X1") > 2.5) != ((i+1)/2%2 == 1) {
				t.Fatalf("%s step %d: %g", kind, i, s.volts("X1"))
			}
		}
	}
}

func TestCMOSSwitches(t *testing.T) {
	for _, kind := range []string{"TG", "TRI"} {
		t.Run(kind, func(t *testing.T) {
			for _, reverse := range []bool{false, true} {
				in, out := "A", "Y"
				if kind == "TG" {
					out = "B"
				}
				if reverse {
					if kind == "TRI" {
						continue
					}
					in, out = out, in
				}
				s, src, ports := logicFixture(t, kind, map[string]float64{"VDD": 5, "VSS": 0, in: 0, "EN": 0}, out, 5)
				for _, v := range []float64{0, 5, 2.5, 1, 4} {
					if kind == "TRI" && v != 0 && v != 5 {
						continue
					}
					src[in].Volts = v
					src["pull"].Volts = 5 - v
					for _, en := range []float64{0, 5, 0} {
						src["EN"].Volts = en
						timerAdvance(t, s, 2)
						want, tol := v, .05
						if en == 0 {
							want, tol = 5-v, 1e-5
						}
						if got := s.volts(ports[out]); math.Abs(got-want) > tol {
							t.Fatalf("%s=%g EN=%g, %s=%g want %g", in, v, en, out, got, want)
						}
					}
				}
			}
		})
	}
}

func TestSchmittSweep(t *testing.T) {
	for _, v := range []float64{5, 3.3} {
		s, src, _ := logicFixture(t, "Schmitt", map[string]float64{"VDD": v, "VSS": 0, "A": 0}, "Y", 0)
		var edges []float64
		high := false
		for i := range 401 {
			u := v * float64(min(i, 400-i)) / 200
			src["A"].Volts = u
			timerAdvance(t, s, 4)
			if now := s.volts("X1") > v/2; now != high {
				edges = append(edges, u)
				high = now
			}
		}
		t.Log(v, edges)
		if len(edges) != 2 || math.Abs(edges[0]/v-2./3) > .02 || math.Abs(edges[1]/v-1./3) > .02 {
			t.Fatal("missing hysteresis")
		}
	}
}

func TestLogicBlockRails(t *testing.T) {
	for kind := range blockNames {
		t.Run(kind, func(t *testing.T) {
			// Shift the supply and leave the output unloaded. There must be
			// no internal reference to the editor's global ground.
			s, src, ports := logicFixture(t, kind, map[string]float64{"VDD": 1.65, "VSS": -1.65, "A": 1.65, "EN": 1.65, "S": 1.65, "R": -1.65, "J": 1.65, "K": -1.65, "CLK": -1.65, "D": 1.65}, "", 0)
			timerAdvance(t, s, 6)
			if clk := src["CLK"]; clk != nil {
				clk.Volts = 1.65
			}
			timerAdvance(t, s, 6)
			if math.Abs(s.volts("X1")-1.65) > .01 {
				t.Fatal("shifted output", s.volts("X1"), ports)
			}
		})
	}
}

func TestSRBothAsserted(t *testing.T) {
	s, src, ports := logicFixture(t, "SR", map[string]float64{"VDD": 5, "VSS": 0, "S": 5, "R": 5}, "", 0)
	timerAdvance(t, s, 3)
	if s.volts("X1") > .01 || s.volts(ports["/Q"]) > .01 {
		t.Fatal("both NOR outputs should be low")
	}
	src["R"].Volts = 0
	timerAdvance(t, s, 3)
	if s.volts("X1") < 4.99 {
		t.Fatal("release reset while set is high")
	}
	src["S"].Volts = 0
	src["R"].Volts = 5
	timerAdvance(t, s, 1)
	if s.volts("X1") > .01 || s.volts(ports["/Q"]) > .01 {
		t.Fatal("reset propagation")
	}
	timerAdvance(t, s, 1)
	if s.volts(ports["/Q"]) < 4.99 {
		t.Fatal("feedback failed to settle")
	}
}

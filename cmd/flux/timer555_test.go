package main

import (
	"cmp"
	"flux/sim"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func astable555() board {
	a := &app{}
	a.choose(timer555)
	g := gateLayout{board: board{Title: "555 astable", StepsPerDiv: 200}}
	g.add(a.previewPart(point{-2, 0}))
	g.add(part{Kind: "ground", At: point{-8, -3}, Turn: 1})
	g.add(part{Kind: "power", At: point{3, -5}, Value: 5})
	g.wire(4, -3, 6, -3, 6, -5, 3, -5)
	g.wire(-8, 3, -9, 3, -9, 5)
	g.add(part{Kind: "power", At: point{-9, 5}, Turn: 2, Value: 5})
	g.add(part{Kind: kindResistor, At: point{8, -5}, Value: 10000})
	g.add(part{Kind: kindResistor, At: point{12, -1}, Value: 22000})
	g.wire(10, -5, 10, -1, 4, -1)
	g.wire(14, -1, 16, -1, 16, 1, 4, 1)
	g.wire(-8, -1, -16, -1, -16, 7, 16, 7, 16, 1)
	g.add(part{Kind: kindCapacitor, At: point{12, 3}, Turn: 1, Value: 220e-9})
	g.add(part{Kind: "ground", At: point{12, 5}, Turn: 1})
	g.wire(4, 3, 5, 3, 5, 5)
	g.add(part{Kind: kindCapacitor, At: point{7, 5}, Value: 10e-9})
	g.add(part{Kind: "ground", At: point{9, 5}, Turn: 3})
	g.add(part{Kind: kindResistor, At: point{-10, 1}, Value: 1000})
	g.wire(-12, 1, -13, 1)
	g.add(part{Kind: "LED", At: point{-13, 3}, Turn: 1, Value: 2, LEDColor: "#FFBF69"})
	g.add(part{Kind: "ground", At: point{-13, 5}, Turn: 1})
	g.Channels = channels{"X1", "C1"}
	g.normalizeWires(nil, -1)
	return g.board
}

// Older examples split their wires on load. Compare the same physical
// segments without depending on the order or IDs of unprobed wires.
func timerLayout(b board) []part {
	for i := range b.Parts {
		p := &b.Parts[i]
		if p.Chip != nil {
			p.Chip.Parts = timerLayout(*p.Chip)
		}
		if p.Kind == "wire" && !slices.Contains(b.Channels[:], p.ID) {
			p.ID = ""
			if p.At.X > p.End.X || p.At.Y > p.End.Y {
				p.At, p.End = p.End, p.At
			}
		}
	}
	slices.SortFunc(b.Parts, func(p, q part) int {
		return cmp.Or(cmp.Compare(p.ID, q.ID), cmp.Compare(p.At.X, q.At.X), cmp.Compare(p.At.Y, q.At.Y), cmp.Compare(p.End.X, q.End.X), cmp.Compare(p.End.Y, q.End.Y))
	})
	return b.Parts
}

func Test555Astable(t *testing.T) {
	b := example(10)
	if !reflect.DeepEqual(timerLayout(b.clone()), timerLayout(astable555())) {
		t.Fatal("shipped example differs from the tested circuit")
	}
	path := filepath.Join(t.TempDir(), "555.flx")
	if err := b.saveTo(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadFrom(path)
	if err != nil || !reflect.DeepEqual(b.Parts, loaded.Parts) {
		t.Fatal("timer round trip", err)
	}
	s, err := loaded.build()
	if err != nil {
		t.Fatal(err)
	}
	var edges []int
	var high bool
	for i := range 6000 {
		timerAdvance(t, s, 1)
		now := s.volts("X1") > 2.5
		if now != high {
			edges = append(edges, i)
			if len(edges) > 2 {
				want := 10. / 3
				if now {
					want = 5. / 3
				}
				if math.Abs(s.volts("C1")-want) > .03 {
					t.Fatalf("edge %d: %g V want %g", i, s.volts("C1"), want)
				}
			}
			high = now
		}
	}
	if len(edges) < 12 {
		t.Fatal("missing cycles", edges, s.volts("C1"), s.volts("X1"))
	}
	for i := 3; i < len(edges); i++ {
		r := 22000.
		if i%2 == 1 {
			r += 10000
		}
		want := math.Ln2 * r * 220e-9
		got := float64(edges[i]-edges[i-1]) * dt
		if i < 5 {
			t.Logf("high=%v measured %.6f s, expected %.6f s", i%2 == 1, got, want)
		}
		if math.Abs(got/want-1) > .02 {
			t.Fatalf("interval %d: %g want %g", i, got, want)
		}
	}
}

func Test555Package(t *testing.T) {
	a := &app{}
	a.Layout(1360, 840)
	a.open(blank())
	a.choose(timer555)
	atGrid(a, point{})
	a.canvasClick(false)
	a.submit(3)
	if a.fault != nil || len(a.Parts) != 1 || !a.Parts[0].is555() || !a.Parts[0].Chip.fixedPins() {
		t.Fatal("floating placement", a.fault)
	}
	p := a.Parts[0]
	for i, q := range p.pins() {
		want := point{-6, -3 + 2*i}
		if i >= 4 {
			want = point{6, 11 - 2*i}
		}
		if q != want {
			t.Fatal("DIP pin", i+1, q)
		}
	}
	mos := 0
	for _, model := range a.sim.models {
		switch model.(type) {
		case *sim.NMOS, *sim.PMOS:
			mos++
		case *sim.Resistor, *sim.Wire:
		default:
			t.Fatalf("unexpected timer primitive %T", model)
		}
	}
	if mos != 63 {
		t.Fatal("MOS count", mos)
	}
	a.open(astable555())
	a.submit(20)
	r := a.readings[a.index("X1")]
	if a.fault != nil || !r.hasCurrent || r.positive != 5 || r.negative != 0 || r.volts < 4.8 || r.amps >= -.002 || r.power <= 0 {
		t.Fatal("timer output measurement", r, a.fault)
	}
	a.enterChip(a.index("X1"))
	a.enterChip(a.index("X3"))
	if a.Title != "SR latch" || a.fault != nil {
		t.Fatal("latch navigation", a.fault)
	}
}

func Test555Control(t *testing.T) {
	g := timerFixture(5)
	g.add(part{Kind: "power", At: point{-6, -1}, Value: 1.3})
	g.add(part{Kind: "power", At: point{6, 1}, Value: 2.6})
	g.add(part{Kind: "power", At: point{6, 3}, Value: 2.5})
	s := timerNet(t, g)
	for _, x := range []struct {
		trig, thr float64
		set       bool
	}{{1.3, 2.6, false}, {1.2, 2.4, true}, {1.3, 2.4, true}, {1.3, 2.6, false}} {
		s.models["P3"].(*sim.VoltageSource).Volts = x.trig
		s.models["P4"].(*sim.VoltageSource).Volts = x.thr
		timerAdvance(t, s, 4)
		if (s.volts("X1") > 2.5) != x.set {
			t.Fatal("control threshold", x, s.volts("X1"))
		}
	}
}

func timerFixture(v float64) gateLayout {
	a := &app{}
	a.choose(timer555)
	g := gateLayout{board: blank()}
	g.add(a.previewPart(point{}))
	g.add(part{Kind: "ground", At: point{-6, -3}})
	g.add(part{Kind: "power", At: point{6, -3}, Value: v})
	g.add(part{Kind: "power", At: point{-6, 3}, Value: v})
	return g
}

func timerNet(t *testing.T, g gateLayout) simulation {
	t.Helper()
	s, err := g.build()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func timerAdvance(t *testing.T, s simulation, n int) {
	t.Helper()
	for range n {
		if err := s.Step(); err != nil {
			t.Fatalf("at %g: %v", s.Time(), err)
		}
	}
}

func Test555Logic(t *testing.T) {
	for _, v := range []float64{5, 3.3, 12} {
		g := timerFixture(v)
		g.add(part{Kind: "power", At: point{-6, -1}, Value: v})
		g.add(part{Kind: "power", At: point{6, 1}, Value: v})
		g.add(part{Kind: kindResistor, At: point{8, -1}, Value: 10000})
		g.add(part{Kind: "power", At: point{10, -1}, Value: v})
		s := timerNet(t, g)
		for i, x := range []struct {
			trig, thr, rst float64
			high           bool
		}{
			{1, 1, 1, false}, {.34, .5, 1, false}, {.32, .5, 1, true}, {1, .66, 1, true},
			{1, .68, 1, false}, {0, 1, 1, true}, {0, 0, 0, false}, {0, 0, 1, true}, {1, 0, 1, true}, {1, 0, 0, false},
		} {
			s.models["P2"].(*sim.VoltageSource).Volts = x.rst * v
			s.models["P3"].(*sim.VoltageSource).Volts = x.trig * v
			s.models["P4"].(*sim.VoltageSource).Volts = x.thr * v
			timerAdvance(t, s, 4)
			cv, out, dis := s.volts("X1/PORT5"), s.volts("X1"), s.volts("X1/PORT7")
			want := 0.
			if x.high {
				want = v
			}
			if math.Abs(cv-2*v/3) > 1e-5 || math.Abs(out-want) > .05 || math.Abs(dis-want) > .05 {
				t.Fatalf("%g V case %d want %g V, CTRL=%g OUT=%g DIS=%g R=%g S=%g /Q=%g", v, i, want, cv, out, dis, s.volts("X1/X1"), s.volts("X1/X2"), s.volts("X1/X3/PORT4"))
			}
		}
	}
}

func Test555Monostable(t *testing.T) {
	g := timerFixture(5)
	g.add(part{Kind: "power", At: point{-6, -1}, Value: 5})
	g.wire(6, -1, 9, -1, 9, 1, 6, 1)
	g.add(part{Kind: kindResistor, At: point{11, -1}, Value: 10000})
	g.add(part{Kind: "power", At: point{13, -1}, Value: 5})
	g.add(part{Kind: kindCapacitor, At: point{11, 1}, Value: 1e-6})
	g.add(part{Kind: "ground", At: point{13, 1}})
	s := timerNet(t, g)
	timerAdvance(t, s, 20)
	if s.volts("X1") > .1 {
		t.Fatal("high before trigger")
	}
	trigger := s.models["P3"].(*sim.VoltageSource)
	trigger.Volts = 0
	width := 0
	for j := range 1300 {
		if j == 10 {
			trigger.Volts = 5
		}
		timerAdvance(t, s, 1)
		if s.volts("X1") > 2.5 {
			width++
		}
	}
	want := math.Log(3) * 1e4 * 1e-6
	t.Logf("pulse %.6f s, expected %.6f s", float64(width)*dt, want)
	if math.Abs(float64(width)*dt/want-1) > .01 || s.volts("C1") > .05 {
		t.Fatal("one-shot timing or discharge")
	}
}

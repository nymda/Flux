package main

import (
	"math"
	"testing"

	"flux/sim"
)

func TestAnalogBlocks(t *testing.T) {
	a := &app{}
	a.choose("opamp")
	b := example(4)
	i := b.index("U1")
	b.Parts[i] = a.previewPart(point{})
	b.Parts[i].ID = "U1"
	s, err := b.build()
	if err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 1010; step++ {
		if err := s.Step(); err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
		if step == 100 {
			a.board, a.sim, a.readings = b, s, make([]reading, len(b.Parts))
			a.measure()
			r := a.readings[i]
			if math.Abs(r.volts-4) > .002 || !r.hasCurrent || math.Abs(r.amps+r.volts/20000) > 1e-8 || r.power <= 0 || r.positive != 6 || r.negative != -6 {
				t.Fatalf("loaded amplifier: %+v", r)
			}
		}
		if step == 1010 && math.Abs(s.volts("U1")) > .01 {
			t.Fatalf("return: %g", s.volts("U1"))
		}
	}
	a.choose("comparator")
	b = blank()
	b.add(a.previewPart(point{}))
	for _, q := range []point{{0, -2}, {-2, -1}, {-2, 1}} {
		b.add(part{Kind: "power", At: q, Value: 5})
	}
	b.add(part{Kind: "ground", At: point{0, 2}})
	for _, supply := range []float64{3.3, 5, 12} {
		b.Parts[1].Value = supply
		b.Parts[2].Value = 0
		b.Parts[3].Value = supply / 2
		s, err = b.build()
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range []float64{0, supply/2 - .1, supply/2 + .1, supply, 0} {
			s.models[b.Parts[2].ID].(*sim.VoltageSource).Volts = v
			if err = s.Step(); err != nil {
				t.Fatalf("supply %g input %g: %v", supply, v, err)
			}
			if out := s.volts("X1"); (v < supply/2 && out > .1) || (v > supply/2 && out < supply-.1) {
				t.Fatal(supply, v, out)
			}
		}
	}
}

func TestAnimatedWires(t *testing.T) {
	a := &app{}
	b := blank()
	b.add(part{Kind: "power", At: point{-6, 0}, Value: 5})
	b.add(part{Kind: "wire", At: point{-6, 0}, End: point{5, 0}})
	for _, x := range []int{0, 5} {
		b.add(part{Kind: kindResistor, Turn: 1, At: point{x, 2}, Value: 1000})
		b.add(part{Kind: "ground", At: point{x, 4}})
	}
	a.open(b)
	a.once()
	span := a.sim.flow.spans["W1"]
	if len(span) != 2 || math.Abs(span[0].amps-.01) > 1e-10 || math.Abs(span[1].amps-.005) > 1e-10 || span[0].phase <= span[1].phase {
		t.Fatal(span)
	}
	a.selectOne(1)
	a.setPartColor("#00AA44")
	if a.Parts[1].WireColor != "#00AA44" || a.junctionInk(point{}) != rgb(0x00AA44) {
		t.Fatal("wire color")
	}
	tap, end := a.leads["R1"], a.leads["R2"]
	if len(tap) != 2 || len(end) != 2 || end[0].span != &span[1] || end[0].wire != 1 || math.Abs(tap[0].branch.amps-.005) > 1e-10 || math.Abs(tap[1].branch.amps+.005) > 1e-10 {
		t.Fatal("wire, tap or direct connection lost its current", tap, end)
	}
	a.restore(false)
	if a.Parts[1].WireColor != "" {
		t.Fatal("wire colour undo")
	}
	a.Parts[0].Value = -5
	a.rebuild()
	a.once()
	if a.sim.flow.spans["W1"][0].phase >= 0 {
		t.Fatal("direction")
	}
	// The first tap and the source are now connected by two ideal paths.
	// Only the downstream load has a uniquely determined branch current.
	a.add(part{Kind: "wire", At: point{-6, 0}, End: point{-6, -2}})
	a.add(part{Kind: "wire", At: point{-6, -2}, End: point{0, -2}})
	a.add(part{Kind: "wire", At: point{0, -2}, End: point{0, 0}})
	a.rebuild()
	a.once()
	span = a.sim.flow.spans["W1"]
	if span[0].known || span[0].moving() || !span[1].known || math.Abs(span[1].amps+.005) > 1e-10 {
		t.Fatal(span)
	}
	a.open(example(8))
	a.selectOne(a.index("X1"))
	a.changePins("T", 1)
	if len(a.Parts[a.selected].pins()) != 5 {
		t.Fatal("CMOS pins changed")
	}
}

package main

import (
	"flux/sim"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Each string gives Y for A=0,1 or AB=00,01,10,11.
var truthTables = map[string]string{
	"BUF": "01", "NOT": "10", "AND": "0001", "NAND": "1110",
	"OR": "0111", "NOR": "1000", "XOR": "0110", "XNOR": "1001",
}

func TestCMOS(t *testing.T) {
	for kind, truth := range truthTables {
		t.Run(kind, func(t *testing.T) {
			a := &app{}
			a.Layout(1360, 840)
			a.open(blank())
			a.choose("CMOS " + kind)
			atGrid(a, point{})
			a.canvasClick(false)
			if a.fault != nil || len(a.Parts) != 1 || a.Parts[0].Chip == nil {
				t.Fatal("placement", a.fault)
			}
			a.once()
			if a.fault != nil {
				t.Fatal("floating", a.fault)
			}
			p := a.Parts[0]
			var devices int
			for _, m := range a.sim.models {
				switch m.(type) {
				case *sim.PMOS, *sim.NMOS:
					devices++
				case *sim.Wire:
				default:
					t.Fatalf("unexpected model %T", m)
				}
			}
			if devices < 2 {
				t.Fatal("missing MOSFETs")
			}
			pins := map[string]point{}
			for i, pin := range p.Chip.ports() {
				pins[pin.Text] = p.pins()[i]
			}
			if len(pins) != 3+sim.GateKind(kind).Inputs() || pins["VDD"] != (point{0, -2}) || pins["VSS"] != (point{0, 2}) || pins["Y"] != (point{2, 0}) {
				t.Fatal(pins)
			}
			b := a.board
			for _, name := range []string{"VSS", "VDD", "A", "B"} {
				if q, ok := pins[name]; ok {
					b.add(part{Kind: "power", At: q})
				}
			}
			b.add(part{Kind: kindResistor, At: point{4, 0}, Value: 1000})
			b.add(part{Kind: "wire", At: point{6, 0}, End: point{6, 2}})
			b.add(part{Kind: "wire", At: point{6, 2}, End: pins["VSS"]})
			path := filepath.Join(t.TempDir(), kind+".flx")
			if err := b.saveTo(path); err != nil {
				t.Fatal(err)
			}
			saved, err := loadFrom(path)
			if err != nil || !reflect.DeepEqual(saved.Parts, b.Parts) {
				t.Fatal("gate changed after reload", err)
			}
			s, err := saved.build()
			if err != nil {
				t.Fatal(err)
			}
			drive := func(id string, v float64) { s.models[id].(*sim.VoltageSource).Volts = v }
			for _, rail := range [][2]float64{{0, 5}, {1.2, 4.5}, {-2.5, 2.5}} {
				lo, hi := rail[0], rail[1]
				drive("P1", lo)
				drive("P2", hi)
				for _, i := range []int{0, 1, 3, 2, 0, 3, 1, 2} {
					i %= len(truth)
					drive("P3", rail[2*i/len(truth)])
					if len(truth) == 4 {
						drive("P4", rail[i%2])
					}
					if err := s.Step(); err != nil {
						t.Fatalf("rails %v input %d: %v", rail, i, err)
					}
					v := s.volts("R1")
					current, _ := s.Current("P2", 0)
					if truth[i] == '1' {
						if v < .9*(hi-lo) || v >= hi-lo-.001 {
							t.Fatalf("rails %v input %d: loaded high %g", rail, i, v)
						}
					} else if math.Abs(v) > 1e-6 {
						t.Fatalf("rails %v input %d: expected low, got %g", rail, i, v)
					}
					if math.Abs(current+v/1000) > 1e-8 {
						t.Fatal("supply and load current disagree", current, v/1000)
					}
				}
			}
			b.Parts = append(b.Parts[:2], b.Parts[3:]...) // remove VDD
			b.Parts[2].Value = 5
			unpowered, err := b.build()
			if err != nil {
				t.Fatal(err)
			}
			if err = unpowered.Step(); err != nil || math.Abs(unpowered.volts("R1")) > 1e-6 {
				t.Fatal("unpowered gate drove load", err, unpowered.volts("R1"))
			}
		})
	}
}

func TestPaletteGroups(t *testing.T) {
	a := &app{}
	a.Layout(1120, 720)
	seen := map[string]bool{}
	_, a.scroll = a.paletteSize()
	for i, name := range []string{"LABELS & METERS", "BASIC", "INPUT & OUTPUT", "DIODES", "TRANSISTORS", "THYRISTORS", "ICs", "BLOCKS", "BLOCKS - IDEAL"} {
		if groups[i][0] != name {
			t.Fatal(groups[i])
		}
		for _, tool := range groups[i][1:] {
			if seen[tool] || toolName(tool) == "" {
				t.Fatal(tool)
			}
			seen[tool] = true
			if strings.HasPrefix(toolName(tool), "Ideal ") != (name == "BLOCKS - IDEAL") {
				t.Fatal("wrong block group", name, tool)
			}
			if (tool == "opamp" || tool == "comparator" || strings.HasPrefix(tool, "CMOS ")) && name != "BLOCKS" {
				t.Fatal("wrong block group", name, tool)
			}
		}
		a.toggleGroup(i)
	}
	if _, limit := a.paletteSize(); limit != 0 || a.scroll != 0 {
		t.Fatal("empty space after collapse")
	}
	for kind := range library {
		if kind != "port" && kind != "nodeMeter" && kind != "nodeVoltmeter" && kind != "nodeProbe" && !seen[kind] {
			t.Fatal("missing tool", kind)
		}
	}
	for kind := range truthTables {
		if !seen["CMOS "+kind] || !strings.HasPrefix(toolName(kind), "Ideal ") {
			t.Fatal(kind)
		}
		a.search = "logic"
		if !a.matches("BLOCKS", kind) || !a.matches("BLOCKS", "CMOS "+kind) {
			t.Fatal(kind)
		}
		a.search = "ideal"
		if !a.matches("BLOCKS", kind) || a.matches("BLOCKS", "CMOS "+kind) {
			t.Fatal(kind)
		}
	}
	a.search = "blocks"
	if _, limit := a.paletteSize(); limit == 0 {
		t.Fatal("search ignored folded parts")
	}
	a.search = ""
	if _, limit := a.paletteSize(); limit != 0 {
		t.Fatal("lost collapse state")
	}
}

func TestGateSymbols(t *testing.T) {
	a := &app{}
	a.Layout(1360, 840)
	a.open(blank())
	for kind := range truthTables {
		a.choose("CMOS " + kind)
		p := a.previewPart(point{2, 1})
		p.Text, p.Chip.Title = "Custom", "Renamed"
		if p.gateKind() != kind {
			t.Fatal("renaming lost symbol", kind)
		}
		for turn := range 4 {
			for _, mirror := range []bool{false, true} {
				p.Turn, p.Mirrored = turn, mirror
				ideal := part{Kind: kind, Turn: turn, Mirrored: mirror, At: p.At}
				q := ideal.pins()
				want := map[string]point{"A": q[1], "Y": q[0], "VDD": p.At.add(p.orientation().apply(point{0, -2})), "VSS": p.At.add(p.orientation().apply(point{0, 2}))}
				if len(q) == 3 {
					want["B"] = q[2]
				}
				a.Parts = []part{p}
				if a.bodyBounds(p) != a.bodyBounds(ideal) {
					t.Fatal("wrong gate bounds")
				}
				for i, pin := range p.Chip.ports() {
					at := p.pins()[i]
					atGrid(a, at)
					if j, on := a.hit(); j != 0 || !on || want[pin.Text] != at {
						t.Fatal("wrong terminal", kind, pin.Text, at)
					}
				}
			}
		}
		p.Chip.addPort("T", 2)
		if p.gateKind() != "" {
			t.Fatal("custom pins require a chip outline")
		}
	}
}

func TestOldGatePins(t *testing.T) {
	b := blank()
	old := cmosGate("NOT")
	old.Gate = ""
	b.add(part{Kind: "chip", Text: "CMOS", Chip: old})
	b.add(part{Kind: "power", At: point{0, -4}, Value: 5})
	b.add(part{Kind: "ground", At: point{0, 4}})
	b.add(part{Kind: "ground", At: point{-4, 0}})
	b.add(part{Kind: "nodeVoltmeter", At: point{4, -2}})
	custom := newChip()
	custom.Title = "NOT"
	b.add(part{Kind: "chip", Text: "CMOS", At: point{15, 0}, Chip: custom})
	path := filepath.Join(t.TempDir(), "legacy.flx")
	if err := b.saveTo(path); err != nil {
		t.Fatal(err)
	}
	saved, err := loadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Parts[0].gateKind() != "NOT" || saved.Parts[5].gateKind() != "" || !reflect.DeepEqual(b.Parts[0].pins(), saved.Parts[0].pins()) {
		t.Fatal("legacy gate recognition")
	}
	a := &app{}
	a.open(saved)
	a.once()
	if a.fault != nil || math.Abs(a.sim.volts("VM1")-5) > 1e-6 {
		t.Fatal("legacy wiring disconnected", a.fault)
	}
}

func TestCMOSExample(t *testing.T) {
	a := &app{}
	a.open(example(8))
	for _, id := range []string{"S2", "S1", "S2", "S1"} {
		a.once()
		if a.fault != nil {
			t.Fatal(a.fault)
		}
		inputA := a.Parts[a.index("S1")].Closed
		inputB := a.Parts[a.index("S2")].Closed
		y := !(inputA && inputB)
		sample := a.history[a.pos-1]
		if (sample[0] > 4) != y || (sample[1] > 4) != inputA || (sample[2] > 4) != inputB {
			t.Fatal("NAND scope", sample)
		}
		led, _ := a.sim.Current("D1", 0)
		supply := a.readings[a.index("AM1")].amps
		if math.Abs(supply-led-sample[0]/voltmeterOhms) > 1e-8 || (led > .005) != y {
			t.Fatal("NAND LED", led, supply)
		}
		a.operate(a.index(id))
	}
	a.enterChip(a.index("X1"))
	a.once()
	if a.history[0][0] < 4 || a.history[0][1] < 4 || a.history[0][2] > .01 {
		t.Fatal("NAND pin traces", a.history[0])
	}
}

func TestCMOSAnalogInput(t *testing.T) {
	for kind := range truthTables {
		t.Run(kind, func(t *testing.T) {
			var b board
			chip := part{Kind: "chip", Chip: cmosGate(kind)}
			b.add(chip)
			for i, p := range chip.Chip.ports() {
				at := chip.pins()[i]
				switch p.Text {
				case "VDD", "B":
					b.add(part{Kind: "power", Value: 5, At: at})
				case "VSS":
					b.add(part{Kind: "ground", At: at})
				case "A":
					b.add(part{Kind: kindDCSource, Turn: 1, At: at.add(point{0, 2})})
					b.add(part{Kind: "ground", At: at.add(point{0, 4})})
				case "Y":
					// Measure the unloaded transfer curve with a legacy ideal tap.
					b.add(part{Kind: "nodeProbe", At: at.sub(point{0, 2})})
				}
			}
			s, err := b.build()
			if err != nil {
				t.Fatal(err)
			}
			for i := range 101 {
				v := float64(i) / 20
				s.models["V1"].(*sim.VoltageSource).Volts = v
				if err := s.Step(); err != nil {
					t.Fatalf("A=%g: %v", v, err)
				}
				out := s.volts("PR1")
				if out < -1e-6 || out > 5.000001 {
					t.Fatal("outside rails", out)
				}
				if kind == "NOT" && i == 50 {
					amps, _ := s.Current("P1", 0)
					if math.Abs(out-2.5) > 1e-6 || amps > -.01 {
						t.Fatal("both MOSFETs should conduct at midrail", out, amps)
					}
				}
			}
		})
	}
}

package main

import "flux/sim"

// Keep the symbol independent of editable names and labels. A customized
// interface needs the regular chip outline to show all of its pins.
func (p part) gateKind() string {
	if b := p.Chip; b != nil && b.Gate != "" && b.pinCounts().fitsGate(b.Gate) {
		return b.Gate
	}
	return ""
}

func (n pinCounts) fitsGate(kind string) bool {
	inputs := sim.GateKind(kind).Inputs()
	if kind == "opamp" || kind == "comparator" || kind == "TRI" || kind == "TG" {
		inputs = 2
	}
	if kind == "Schmitt" {
		inputs = 1
	}
	return inputs > 0 && n == (pinCounts{inputs, 1, 1, 1})
}

func (b *board) fixedPins() bool { return b != nil && (b.Gate != "" || b.FixedPins) }

// The first CMOS templates had no symbol metadata. Recognize their port
// layout and devices on load. Their pins must stay at the original coordinates
// even when connected directly to components or to the middle of a wire.
func (p part) recognizeOldGate() {
	b := p.Chip
	if b.Gate != "" || p.Text != "CMOS" || sim.GateKind(b.Title).Inputs() == 0 {
		return
	}
	template := cmosGate(b.Title)
	for _, want := range template.Parts {
		if want.Kind == "wire" {
			continue
		}
		i := b.index(want.ID)
		if i < 0 {
			return
		}
		have := b.Parts[i]
		if have.Kind != want.Kind || have.Side != want.Side || have.Number != want.Number || have.gateKind() != want.gateKind() {
			return
		}
	}
	b.Gate, b.WidePins = b.Title, true
}

// CMOS tools create ordinary editable subcircuits. Coordinates here describe
// the same wires, pins and devices that a user could place in the editor.
type gateLayout struct{ board }

// The package side and position determine the external pin. Inside the
// sheet each port faces the circuit it connects to.
func (g *gateLayout) terminal(name, side string, number, x, y, turn int) {
	p := part{Kind: "port", Text: name, Side: side, Number: number, Turn: turn}
	p.At = point{x, y}.sub(p.orientation().apply(point{0, 2}))
	g.add(p)
}

func (g *gateLayout) logicGate(kind string, x, y int, delayed bool) {
	b := cmosGate(kind)
	for i, p := range b.Parts {
		if p.Kind == "NMOS" || p.Kind == "PMOS" {
			b.Parts[i].Value = .7
			b.Parts[i].SampleGate = delayed
		}
	}
	g.add(part{Kind: "chip", At: point{x, y}, Chip: b, Text: "CMOS"})
}

func (g *gateLayout) port(name string, x, y int) {
	p := part{Kind: "port", Text: name, Number: 1}
	ch := -1
	switch name {
	case "A", "B":
		p.Side, p.Turn = "L", 3
		if name == "B" {
			p.Number = 2
		}
		ch = p.Number
	case "Y":
		p.Side, p.Turn = "R", 1
		ch = 0
	case "VDD":
		p.Side = "T"
	case "VSS":
		p.Side, p.Turn = "B", 2
	}
	p.At = point{x, y}.sub(p.orientation().apply(point{0, 2}))
	g.add(p)
	if ch >= 0 {
		g.Channels[ch] = g.Parts[len(g.Parts)-1].ID
	}
}

func (g *gateLayout) wire(x, y int, path ...int) {
	for len(path) > 0 {
		u, v := path[0], path[1]
		g.add(part{Kind: "wire", At: point{x, y}, End: point{u, v}})
		x, y, path = u, v, path[2:]
	}
}

func (g *gateLayout) mos(x, y int, pmos bool) {
	kind := "NMOS"
	if pmos {
		kind = "PMOS"
	}
	// Reflect the PMOS vertically so its source (and bulk) faces VDD.
	g.add(part{Kind: kind, Value: library[kind].initial, At: point{x, y}, Mirrored: pmos})
}

func (g *gateLayout) inverter(x, rail int) {
	g.mos(x, -3, true)
	g.mos(x, 3, false)
	g.wire(x, -rail, x, -5)
	g.wire(x, 5, x, rail)
	g.wire(x, -1, x, 1)
	g.wire(x-2, -3, x-3, -3, x-3, 3, x-2, 3)
}

// A NAND has parallel PMOS pull-ups and series NMOS pull-downs.
// Reflect the wiring and exchange transistor types for its dual, NOR.
func (g *gateLayout) pair(nor bool) {
	s := 1
	if nor {
		s = -1
	}
	g.mos(-4, -6*s, !nor)
	g.mos(4, -6*s, !nor)
	g.mos(0, 2*s, nor)
	g.mos(0, 7*s, nor)
	g.wire(-4, -4*s, -4, 0, 4, 0, 4, -4*s)
	g.wire(-4, -8*s, -4, -9*s, 4, -9*s, 4, -8*s)
	g.wire(0, 4*s, 0, 5*s)
	g.wire(-12, -6*s, -6, -6*s)
	g.wire(-7, -6*s, -7, 2*s, -2, 2*s)
	g.wire(-12, 7*s, -2, 7*s)
	// The horizontal segment crosses the other input and one drain
	// without a junction, just like a crossing on the main board.
	g.wire(-9, 7*s, -9, -2*s, 2, -2*s, 2, -6*s)
	if nor {
		g.port("A", -12, -7)
		g.port("B", -12, 6)
	} else {
		g.port("A", -12, -6)
		g.port("B", -12, 7)
	}
}

// Four NANDs implement XOR; substituting NORs implements XNOR. The two
// middle stages share the first stage's output and each take one input.
func (g *gateLayout) parity(stage string) {
	for _, at := range []point{{-12, 0}, {0, -6}, {0, 6}, {12, 0}} {
		g.add(part{Kind: "chip", At: at, Chip: cmosGate(stage), Text: "CMOS"})
	}
	g.port("A", -21, -7)
	g.port("B", -21, 7)
	g.port("Y", 19, 0)
	g.port("VDD", 0, -13)
	g.port("VSS", 0, 13)
	g.wire(-10, 0, -5, 0)
	g.wire(14, 0, 19, 0)
	for _, s := range []int{-1, 1} {
		g.wire(-21, 7*s, -2, 7*s)
		g.wire(-18, 7*s, -18, s, -14, s)
		g.wire(-2, 5*s, -5, 5*s)
		g.wire(2, 6*s, 7, 6*s, 7, s, 10, s)
		g.wire(-12, 2*s, -12, 13*s, 12, 13*s, 12, 2*s)
		g.wire(0, 8*s, 0, 13*s)
		g.wire(0, -4*s, 0, -3*s, 6*s, -3*s, 6*s, 13*s)
	}
	g.wire(-5, -5, -5, 5)
}

func cmosGate(kind string) *board {
	switch kind {
	case "TRI":
		return triState()
	case "TG":
		return transmissionGate()
	case "Schmitt":
		return schmitt()
	case "SR":
		return srLatch()
	case "DFF":
		return dFlipFlop()
	case "JK":
		return jkFlipFlop()
	}
	g := gateLayout{board: board{Title: kind, Gate: kind}}
	if kind == "XOR" || kind == "XNOR" {
		stage := "NAND"
		if kind == "XNOR" {
			stage = "NOR"
		}
		g.parity(stage)
	} else {
		rail, out := 9, 4
		if kind == "NOT" || kind == "BUF" {
			rail, out = 6, 0
			g.port("A", -10, 0)
			g.wire(-10, 0, -3, 0)
			g.inverter(0, rail)
		} else {
			g.pair(kind == "NOR" || kind == "OR")
		}
		g.port("VDD", 0, -rail)
		g.port("VSS", 0, rail)
		if kind == "BUF" || kind == "AND" || kind == "OR" {
			x := out + 8
			g.wire(out, 0, x-3, 0)
			g.inverter(x, rail)
			for _, y := range []int{-rail, rail} {
				g.wire(0, y, x, y)
			}
			out = x
		}
		g.wire(out, 0, out+6, 0)
		g.port("Y", out+6, 0)
	}
	g.normalizeWires(nil, -1)
	return &g.board
}

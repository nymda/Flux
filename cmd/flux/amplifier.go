package main

type blockSignals struct {
	output, positive, negative string
	outIndex                   int
	ids                        []string
	pins                       []wireSpan
}

func (p part) analogBlock() bool {
	if p.Chip != nil && blockNames[p.Chip.Gate] != "" {
		n := p.Chip.pinCounts()
		return n.top == 1 && n.bottom == 1 && n.right > 0
	}
	if p.is555() {
		return true
	}
	if p.Chip == nil || (p.Chip.Gate != "opamp" && p.Chip.Gate != "comparator") {
		return false
	}
	return p.gateKind() != ""
}

// Each complementary input pair has a diode-connected bias transistor,
// a tail current mirror and an active mirror load. Its output drives an
// inverting stage, so the left-hand transistor receives the minus input.
func inputPair(pmos bool) *board {
	s := 1
	title := "N pair"
	if pmos {
		s = -1
		title = "P pair"
	}
	g := gateLayout{board: board{Title: title, FixedPins: true}}
	g.port("A", -15, 5*s)
	g.port("B", -15, 2*s)
	g.port("Y", 22, -s)
	g.port("VDD", 0, -11)
	g.port("VSS", 0, 11)
	g.Parts[0].Text, g.Parts[1].Text = "+", "-"

	// Lower threshold input devices allow the two ranges to overlap
	// with a single 3.3 V or 5 V supply.
	for _, x := range []int{-4, 4} {
		g.mos(x, -6*s, !pmos)
		g.mos(x, 2*s, pmos)
		g.wire(x, -11*s, x, -8*s)
		g.wire(x, -4*s, x, 0)
		g.wire(x, 4*s, x, 6*s)
	}
	g.wire(-11, -11*s, 18, -11*s)
	// Copy both branch currents before subtraction. This isolates the
	// input pair's drain voltages from the high-gain summing node.
	g.wire(-6, -6*s, -7, -6*s)
	g.wire(-4, -3*s, -7, -3*s, -7, -9*s, 16, -9*s, 16, -6*s)
	g.wire(2, -6*s, 1, -6*s, 1, -3*s, 7, -3*s, 7, -6*s, 8, -6*s)
	g.Junctions = append(g.Junctions, point{4, -3 * s}, point{10, s})
	for _, x := range []int{10, 18} {
		g.mos(x, -6*s, !pmos)
		g.mos(x, 5*s, pmos)
		g.wire(x, -11*s, x, -8*s)
		g.wire(x, -4*s, x, 3*s)
		g.wire(x, 7*s, x, 11*s)
	}
	g.wire(8, 5*s, 7, 5*s, 7, s, 15, s, 15, 5*s, 16, 5*s)
	g.wire(18, -s, 22, -s)
	g.wire(-15, 2*s, -6, 2*s)
	g.wire(-15, 5*s, 1, 5*s, 1, 2*s, 2, 2*s)
	g.wire(-4, 6*s, 4, 6*s)
	g.wire(0, 6*s, 0, 7*s)

	g.mos(0, 9*s, pmos)
	g.mos(-11, 9*s, pmos)
	g.add(part{Kind: kindResistor, Turn: 1, At: point{-11, -5 * s}, Value: 100000})
	g.wire(-11, -11*s, -11, -7*s)
	g.wire(-11, -3*s, -11, 7*s)
	g.wire(-13, 9*s, -14, 9*s, -14, 7*s, -2, 7*s, -2, 9*s)
	g.wire(-11, 11*s, 18, 11*s)
	for i, p := range g.Parts {
		if p.Kind == "NMOS" || p.Kind == "PMOS" {
			g.Parts[i].Value = .65
		}
	}
	g.normalizeWires(nil, -1)
	return &g.board
}

func cmosAmplifier(kind string) *board {
	g := gateLayout{board: board{Title: "Op-amp", Gate: kind}}
	g.port("A", -16, -7)
	g.port("B", -16, 7)
	g.port("Y", 16, 0)
	g.port("VDD", 0, -13)
	g.port("VSS", 0, 13)
	g.Parts[0].Text, g.Parts[1].Text, g.Parts[2].Text = "+", "-", "Out"
	// Both pairs sense the same differential voltage. Their output
	// currents sum at the gates of the complementary output transistors.
	g.wire(-16, -7, -7, -7)
	g.wire(-12, -7, -12, 5, -7, 5)
	g.wire(-16, 7, -7, 7)
	g.wire(-10, 7, -10, -5, -7, -5)
	g.wire(-3, -2, -8, -2, -8, 13, -3, 13)
	g.wire(-3, 2, 2, 2, 2, -13)
	g.wire(4, -6, 4, 6)
	g.wire(4, 0, 6, 0)
	g.wire(8, -4, 6, -4, 6, 4, 8, 4)
	g.wire(10, -2, 10, 2)
	g.wire(10, 0, 16, 0)
	limit := 68.0
	if kind == "opamp" {
		// Miller compensation across the second stage.
		g.add(part{Kind: kindCapacitor, At: point{8, 0}, Value: 2.2e-9})
	} else {
		g.Title = "Comparator"
		limit = 22
	}
	for _, s := range []int{-1, 1} {
		g.add(part{Kind: "chip", At: point{-3, 6 * s}, Chip: inputPair(s > 0)})
		g.wire(-3, 10*s, -3, 13*s, 10, 13*s, 10, 12*s)
		g.wire(1, 6*s, 4, 6*s)
		g.mos(10, 4*s, s < 0)
		g.add(part{Kind: kindResistor, At: point{10, 10 * s}, Turn: 1, Value: limit})
		g.wire(10, 6*s, 10, 8*s)
	}
	g.normalizeWires(nil, -1)
	return &g.board
}

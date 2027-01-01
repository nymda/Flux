package main

var blockNames = map[string]string{
	"Schmitt": "Schmitt trigger", "DFF": "D flip-flop", "SR": "SR latch",
	"JK": "JK flip-flop", "TG": "Transmission gate", "TRI": "Tri-state buffer",
}

func newLogic(kind string) gateLayout {
	return gateLayout{board: board{Gate: kind, Title: blockNames[kind], FixedPins: true}}
}

func (g *gateLayout) finishLogic() *board {
	g.normalizeWires(nil, -1)
	return &g.board
}

func (g *gateLayout) rails(left, right, h int) {
	g.port("VDD", 0, -h)
	g.port("VSS", 0, h)
	g.wire(left, -h, right, -h)
	g.wire(left, h, right, h)
}

// The rail-side series transistor and its parallel counterpart share
// input B on NAND, A on NOR. Sample only this feedback input.
func (g *gateLayout) feedbackGate(kind string, x, y int) {
	g.logicGate(kind, x, y, false)
	b := g.Parts[len(g.Parts)-1].Chip
	// Match the gate terminals of the two devices in gateLayout.pair.
	s := 1
	if kind == "NOR" {
		s = -1
	}
	for i, p := range b.Parts {
		if (p.Kind == "NMOS" || p.Kind == "PMOS") && (p.At == (point{4, -6 * s}) || p.At == (point{0, 7 * s})) {
			b.Parts[i].SampleGate = true
		}
	}
}

// At startup the sampled transistors have zero stored gate drive. Bias
// the uninitialised node weakly high so Q starts low.
func (g *gateLayout) bias(x, top, bottom int) {
	y := (top + bottom) / 2
	g.add(part{Kind: kindResistor, At: point{x, y}, Turn: 1, Value: 1e6})
	g.wire(x, top, x, y-2)
	g.wire(x, y+2, x, bottom)
}

func srLatch() *board {
	g := newLogic("SR")
	g.terminal("S", "L", 1, -15, 1, 3)
	g.terminal("R", "L", 2, -15, -6, 3)
	g.terminal("Q", "R", 1, 16, 0, 1)
	g.terminal("/Q", "R", 2, 16, 4, 1)
	g.Channels = channels{"PORT3", "PORT4", "PORT1", "PORT2"}
	g.rails(-5, 6, 10)
	g.feedbackGate("NOR", -5, 0)
	g.logicGate("NOR", 6, 0, false)
	for _, x := range []int{-5, 6} {
		g.wire(x, -10, x, -2)
		g.wire(x, 2, x, 10)
	}
	g.wire(-15, 1, -7, 1)
	g.wire(-15, -6, 2, -6, 2, -1, 4, -1)
	g.wire(-3, 0, 3, 0, 3, 1, 4, 1)
	g.wire(0, 0, 0, 4, 16, 4)
	g.bias(0, -10, 0)
	g.wire(8, 0, 16, 0)
	g.wire(10, 0, 10, 7, -10, 7, -10, -1, -7, -1)
	return g.finishLogic()
}

// Transparent when enabled: Q = D*EN + Q(previous)*!EN.
func dLatch() *board {
	g := gateLayout{board: board{Title: "D latch", FixedPins: true}}
	g.terminal("D", "L", 1, -17, -6, 3)
	g.terminal("EN", "L", 2, -17, 4, 3)
	g.terminal("Q", "R", 1, 17, 0, 1)
	g.Channels = channels{"PORT3", "PORT1", "PORT2"}
	g.rails(-9, 10, 13)
	g.logicGate("NOT", -9, 4, false)
	g.logicGate("NAND", 0, -5, false)
	g.feedbackGate("NAND", 0, 5)
	g.logicGate("NAND", 10, 0, false)
	g.wire(-9, -13, -9, 2)
	g.wire(-9, 6, -9, 13)
	g.wire(0, -13, 0, -7)
	g.wire(0, -3, 0, -2, 4, -2, 4, 13)
	g.wire(0, 3, 0, 2, -7, 2, -7, -13)
	g.wire(0, 7, 0, 13)
	g.wire(10, -13, 10, -2)
	g.wire(10, 2, 10, 13)
	g.wire(-17, -6, -2, -6)
	g.wire(-17, 4, -11, 4)
	g.wire(-14, 4, -14, -4, -2, -4)
	g.wire(-7, 4, -2, 4)
	g.wire(2, -5, 7, -5, 7, -1, 8, -1)
	g.wire(2, 5, 7, 5, 7, 1, 8, 1)
	g.bias(5, -13, 5)
	g.wire(12, 0, 17, 0)
	g.wire(14, 0, 14, 10, -4, 10, -4, 6, -2, 6)
	return g.finishLogic()
}

func dFlipFlop() *board {
	g := newLogic("DFF")
	g.terminal("D", "L", 1, -21, -5, 3)
	g.terminal("CLK", "L", 2, -21, 1, 3)
	g.terminal("Q", "R", 1, 21, 0, 1)
	g.terminal("/Q", "R", 2, 21, 5, 1)
	g.Channels = channels{"PORT3", "PORT2", "PORT1", "PORT4"}
	g.rails(-15, 15, 11)
	g.logicGate("NOT", -15, 1, false)
	g.wire(-15, -11, -15, -1)
	g.wire(-15, 3, -15, 11)
	// Opposite clock phases: the master closes on the rising edge.
	for _, x := range []int{-6, 7} {
		g.add(part{Kind: "chip", At: point{x, 0}, Chip: dLatch()})
		g.wire(x, -11, x, -4)
		g.wire(x, 4, x, 11)
	}
	g.wire(-21, -5, -11, -5, -11, -1, -10, -1)
	g.wire(-21, 1, -17, 1)
	g.wire(-13, 1, -10, 1)
	g.wire(-19, 1, -19, 8, 2, 8, 2, 1, 3, 1)
	g.wire(-2, 0, 1, 0, 1, -1, 3, -1)
	g.wire(11, 0, 21, 0)
	g.logicGate("NOT", 15, 5, false)
	g.wire(15, -11, 15, 3)
	g.wire(15, 7, 15, 11)
	g.wire(12, 0, 12, 5, 13, 5)
	g.wire(17, 5, 21, 5)
	return g.finishLogic()
}

// Feed the master with the JK characteristic equation J*!Q + !K*Q.
func jkFlipFlop() *board {
	g := newLogic("JK")
	g.terminal("J", "L", 1, -20, -6, 3)
	g.terminal("CLK", "L", 2, -20, 1, 3)
	g.terminal("K", "L", 3, -20, 4, 3)
	g.terminal("Q", "R", 1, 21, -1, 1)
	g.terminal("/Q", "R", 2, 21, 1, 1)
	g.Channels = channels{"PORT4", "PORT2", "PORT1", "PORT3", "PORT5"}
	g.rails(-13, 9, 13)
	g.logicGate("NOT", -13, 4, false)
	g.wire(-13, -13, -13, 2)
	g.wire(-13, 6, -13, 13)
	g.logicGate("NAND", -5, -5, false)
	g.logicGate("NAND", -5, 5, false)
	g.logicGate("NAND", 2, -1, false)
	g.wire(-5, -13, -5, -7)
	g.wire(-5, -3, -5, -2, -2, -2, -2, 13)
	g.wire(-5, 3, -5, 0, -8, 0, -8, -13)
	g.wire(-5, 7, -5, 13)
	g.wire(2, -13, 2, -3)
	g.wire(2, 1, 2, 13)
	g.add(part{Kind: "chip", At: point{9, 0}, Chip: dFlipFlop(), Text: "CMOS"})
	g.wire(9, -13, 9, -4)
	g.wire(9, 4, 9, 13)
	g.wire(-20, -6, -7, -6)
	g.wire(-20, 4, -15, 4)
	g.wire(-11, 4, -7, 4)
	g.wire(-3, -5, -1, -5, -1, -2, 0, -2)
	g.wire(-3, 5, -1, 5, -1, 0, 0, 0)
	g.wire(4, -1, 5, -1)
	g.wire(-20, 1, -11, 1, -11, 2, 4, 2, 4, 1, 5, 1)
	g.wire(13, -1, 21, -1)
	g.wire(13, 1, 21, 1)
	g.wire(17, 1, 17, -10, -9, -10, -9, -4, -7, -4)
	g.wire(15, -1, 15, 10, -10, 10, -10, 6, -7, 6)
	return g.finishLogic()
}

func (g *gateLayout) logicMOS(x, y int, pmos, mirror bool) {
	g.mos(x, y, pmos)
	m := &g.Parts[len(g.Parts)-1]
	m.Value, m.Mirrored = .7, mirror
}

// The pull-up is enabled by A AND EN, the pull-down by !A AND EN.
// Neither transistor conducts when EN is low.
func triState() *board {
	g := newLogic("TRI")
	g.terminal("A", "L", 1, -18, -6, 3)
	g.terminal("EN", "L", 2, -18, 6, 3)
	g.terminal("Y", "R", 1, 16, 0, 1)
	g.Channels = channels{"PORT3", "PORT1", "PORT2"}
	g.rails(-10, 9, 11)
	g.logicGate("NOT", -10, 6, false)
	g.logicGate("NAND", 0, -5, false)
	g.logicGate("NOR", 0, 5, false)
	g.wire(-10, -11, -10, 4)
	g.wire(-10, 8, -10, 11)
	g.wire(0, -11, 0, -7)
	g.wire(0, -3, 0, -2, 4, -2, 4, 11)
	g.wire(0, 3, 0, 2, -5, 2, -5, -11)
	g.wire(0, 7, 0, 11)
	g.wire(-18, -6, -2, -6)
	g.wire(-7, -6, -7, 4, -2, 4)
	g.wire(-18, 6, -12, 6)
	g.wire(-15, 6, -15, -4, -2, -4)
	g.wire(-8, 6, -2, 6)
	g.logicMOS(9, -5, true, true)
	g.logicMOS(9, 5, false, false)
	g.wire(2, -5, 7, -5)
	g.wire(2, 5, 7, 5)
	g.wire(9, -11, 9, -7)
	g.wire(9, -3, 9, 3)
	g.wire(9, 7, 9, 11)
	g.wire(9, 0, 16, 0)
	return g.finishLogic()
}

// Flux's discrete MOSFETs have a source-tied body. Opposing devices in
// each leg prevent a forward body diode bypassing the disabled switch.
func transmissionGate() *board {
	g := newLogic("TG")
	g.terminal("A", "L", 1, -18, -6, 3)
	g.terminal("EN", "L", 2, -18, 0, 3)
	g.terminal("B", "R", 1, 15, 6, 1)
	g.Channels = channels{"PORT1", "PORT3", "PORT2"}
	g.rails(-12, 0, 11)
	g.logicGate("NOT", -12, 0, false)
	g.wire(-12, -11, -12, -2)
	g.wire(-12, 2, -12, 11)
	g.wire(-18, 0, -14, 0)
	g.wire(-16, 0, -16, 8, -6, 8)
	g.wire(-10, 0, 3, 0)
	for _, x := range []int{-3, 6} {
		g.logicMOS(x, -3, x > 0, false)
		g.logicMOS(x, 3, x > 0, true)
		g.wire(x, -6, x, -5)
		g.wire(x, -1, x, 1)
		g.wire(x, 5, x, 6)
		g.wire(x-2, -3, x-3, -3, x-3, 3, x-2, 3)
	}
	g.wire(-6, 3, -6, 8)
	g.wire(-18, -6, 6, -6)
	g.wire(-3, 6, 15, 6)
	return g.finishLogic()
}

// Complementary feedback devices pull the two stack midpoints towards
// opposite rails. A sampled inverter breaks the regenerative loop. Its
// output is the non-inverting Schmitt output; the next stage feeds back.
func schmitt() *board {
	g := newLogic("Schmitt")
	g.port("A", -16, 0)
	g.port("Y", 26, -8)
	g.rails(-5, 20, 15)
	for _, s := range []int{-1, 1} {
		g.logicMOS(-5, 9*s, s < 0, s < 0)
		g.logicMOS(-5, 3*s, s < 0, s < 0)
		g.logicMOS(3, 3*s, s < 0, s < 0)
		g.wire(-5, 15*s, -5, 11*s)
		g.wire(-5, 7*s, -5, 5*s)
		g.wire(-5, 6*s, 3, 6*s, 3, 5*s)
		g.wire(-7, 9*s, -9, 9*s, -9, 0)
		g.wire(-9, 3*s, -7, 3*s)
		g.wire(0, 3*s, 1, 3*s)
	}
	g.wire(-16, 0, -9, 0)
	g.wire(-5, -1, -5, 1)
	g.wire(3, -1, 6, -1, 6, 15)
	g.wire(3, 1, 8, 1, 8, -15)
	g.wire(-5, 0, 10, 0)
	g.logicGate("NOT", 12, 0, true)
	g.logicGate("NOT", 20, 0, false)
	for _, x := range []int{12, 20} {
		g.wire(x, -15, x, -2)
		g.wire(x, 2, x, 15)
	}
	g.wire(14, 0, 18, 0)
	g.wire(16, 0, 16, -8, 26, -8)
	g.wire(22, 0, 24, 0, 24, 12, 0, 12, 0, -3)
	return g.finishLogic()
}

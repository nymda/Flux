package main

const timer555 = "555"

func (p part) is555() bool {
	return p.Chip != nil && p.Chip.Gate == timer555 && p.Chip.pinCounts() == (pinCounts{4, 4, 0, 0})
}

// The package side and position determine the external pin. Inside the
// sheet each port faces the circuit it connects to.
func (g *gateLayout) terminal(name, side string, number, x, y, turn int) {
	p := part{Kind: "port", Text: name, Side: side, Number: number, Turn: turn}
	p.At = point{x, y}.sub(p.orientation().apply(point{0, 2}))
	g.add(p)
}

func (g *gateLayout) timerGate(kind string, x, y int, delayed bool) {
	b := cmosGate(kind)
	for i, p := range b.Parts {
		if p.Kind == "NMOS" || p.Kind == "PMOS" {
			b.Parts[i].Value = .7
			b.Parts[i].SampleGate = delayed
		}
	}
	g.add(part{Kind: "chip", At: point{x, y}, Chip: b, Text: "CMOS"})
}

// Active-low RESET dominates SET, which dominates the threshold input.
// Q = RESET_N AND (SET OR (Q AND NOT R)). The last inverter drives
// both the feedback path and the external discharge transistor.
func timerLatch() *board {
	g := gateLayout{board: board{Title: "SR latch", FixedPins: true}}
	g.terminal("/RST", "L", 1, -18, -7, 3)
	g.terminal("R", "L", 2, -18, -1, 3)
	g.terminal("S", "L", 3, -18, 4, 3)
	g.terminal("/Q", "R", 1, 22, 0, 1)
	g.terminal("VDD", "T", 1, 0, -12, 0)
	g.terminal("VSS", "B", 1, 0, 12, 2)
	g.Channels = channels{"PORT4", "PORT3", "PORT2", "PORT1"}
	g.timerGate("NOT", 0, -7, false)
	g.wire(-18, -7, -2, -7)
	g.wire(0, -12, 0, -9)
	g.wire(0, -5, 3, -5, 3, 12)
	g.wire(2, -7, 5, -7, 5, -1)
	for _, x := range []int{-9, -1, 7, 15} {
		if x == 15 {
			g.timerGate("NOT", x, 0, true)
		} else {
			g.timerGate("NOR", x, 0, false)
		}
		g.wire(x, 2, x, 12)
	}
	g.wire(-9, -12, 19, -12)
	g.wire(-9, 12, 15, 12)
	for _, x := range []int{-9, 7, 15} {
		g.wire(x, -12, x, -2)
	}
	g.wire(-1, -2, -1, -3, -5, -3, -5, -12)
	g.wire(-18, -1, -11, -1)
	g.wire(-7, 0, -5, 0, -5, -1, -3, -1)
	g.wire(-18, 4, -3, 4, -3, 1)
	g.wire(1, 0, 4, 0, 4, 1, 5, 1)
	g.wire(9, 0, 13, 0)
	g.wire(17, 0, 22, 0)
	g.wire(18, 0, 18, 8, -13, 8, -13, 1, -11, 1)
	// At initial power-up both delayed devices have zero stored Vgs.
	// A weak bias establishes a discharged, low-output startup state.
	g.add(part{Kind: kindResistor, At: point{19, -6}, Turn: 1, Value: 1e6})
	g.wire(19, -12, 19, -8)
	g.wire(19, -4, 19, 0)
	g.normalizeWires(nil, -1)
	return &g.board
}

// A CMOS 555 assembled entirely from editable subcircuits, resistors
// and MOSFETs. The pin order follows a top view of an eight-pin DIP.
func cmos555() *board {
	g := gateLayout{board: board{Title: "555", Gate: timer555, FixedPins: true}}
	g.terminal("1 GND", "L", 1, 0, 14, 2)
	g.terminal("2 TRIG", "L", 2, -22, 7, 3)
	g.terminal("3 OUT", "L", 3, 24, -4, 1)
	g.terminal("4 /RST", "L", 4, -26, -10, 3)
	g.terminal("5 CTRL", "R", 4, -22, -5, 3)
	g.terminal("6 THR", "R", 3, -22, -7, 3)
	g.terminal("7 DIS", "R", 2, 24, 4, 1)
	g.terminal("8 VCC", "R", 1, 0, -14, 0)
	g.Channels = channels{"PORT3", "PORT2", "PORT6", "PORT5"}
	g.wire(-23, -14, 17, -14)
	g.wire(-15, 14, 21, 14)
	// The high impedance CMOS divider still gives 2/3 and 1/3 VCC.
	// Driving CTRL sets the upper reference and halves it for TRIG.
	for _, y := range []int{-11, 0, 11} {
		g.add(part{Kind: kindResistor, At: point{-15, y}, Turn: 1, Value: 100000})
	}
	g.wire(-15, -14, -15, -13)
	g.wire(-15, -9, -15, -2)
	g.wire(-15, 2, -15, 9)
	g.wire(-15, 13, -15, 14)
	g.wire(-22, -5, -8, -5)
	g.Junctions = append(g.Junctions, point{-15, -5})
	g.wire(-15, 5, -8, 5)
	g.wire(-22, -7, -8, -7)
	g.wire(-22, 7, -8, 7)
	for _, y := range []int{-6, 6} {
		g.add(part{Kind: "chip", At: point{-6, y}, Chip: cmosAmplifier("comparator"), Text: "CMOS"})
	}
	g.wire(-6, -14, -6, -8)
	g.wire(-6, 8, -6, 14)
	g.wire(-6, -4, -9, -4, -9, 14)
	g.wire(-6, 4, -11, 4, -11, -14)
	g.add(part{Kind: "chip", At: point{5, 0}, Chip: timerLatch()})
	g.wire(5, -14, 5, -5)
	g.wire(5, 5, 5, 14)
	g.wire(-4, -6, -3, -6, -3, 0, 0, 0)
	g.wire(-4, 6, -2, 6, -2, 2, 0, 2)
	g.wire(-26, -10, -1, -10, -1, -2, 0, -2)
	g.add(part{Kind: kindResistor, At: point{-23, -12}, Turn: 1, Value: 1e6})
	// Push-pull output and a separate open-drain discharge path.
	g.timerGate("NOT", 17, -4, false)
	g.wire(17, -14, 17, -6)
	g.wire(17, -2, 21, -2, 21, 14)
	g.wire(19, -4, 24, -4)
	g.wire(10, 0, 12, 0)
	g.wire(15, -4, 12, -4, 12, 6, 14, 6)
	g.add(part{Kind: "NMOS", At: point{16, 6}, Value: .7})
	g.wire(16, 4, 24, 4)
	g.wire(16, 8, 16, 14)
	g.normalizeWires(nil, -1)
	return &g.board
}

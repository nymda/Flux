package sim

import "strings"

// HCPackage describes the top view of a DIP. Pins[0] is physical pin 1,
// immediately to the left of the orientation notch. A slash means active low.
type HCPackage struct {
	Part, Function     string
	Pins               []string
	gates              []hcGate
	openDrain, schmitt bool
}

type hcGate struct {
	op     GateKind
	y      int
	inputs []int
}

// Keep the electrical model, editor, pin legends and search in agreement.
// The catalogue and its pin slices are read-only after initialization.
var HCParts = hcCatalog()

func hcCatalog() []HCPackage {
	var parts []HCPackage
	add := func(n, description, pins string) {
		parts = append(parts, HCPackage{Part: "74HC" + n, Function: description, Pins: strings.Fields(pins)})
	}
	gates := func(n, description, pins string, op GateKind, groups ...[]int) {
		add(n, description, pins)
		p := &parts[len(parts)-1]
		switch n {
		case "03", "05", "07", "09":
			p.openDrain = true
		case "14", "17", "132":
			p.schmitt = true
		}
		for _, g := range groups {
			p.gates = append(p.gates, hcGate{op, g[0], g[1:]})
		}
	}
	quad := func(n, description string, op GateKind) {
		gates(n, description, "1A 1B 1Y 2A 2B 2Y GND 3Y 3A 3B 4Y 4A 4B VCC", op,
			[]int{3, 1, 2}, []int{6, 4, 5}, []int{8, 9, 10}, []int{11, 12, 13})
	}
	hex := func(n, description string, op GateKind) {
		gates(n, description, "1A 1Y 2A 2Y 3A 3Y GND 4Y 4A 5Y 5A 6Y 6A VCC", op,
			[]int{2, 1}, []int{4, 3}, []int{6, 5}, []int{8, 9}, []int{10, 11}, []int{12, 13})
	}
	triple := func(n, description string, op GateKind) {
		gates(n, description, "1A 1B 2A 2B 2C 2Y GND 3Y 3A 3B 3C 1Y 1C VCC", op,
			[]int{12, 1, 2, 13}, []int{6, 3, 4, 5}, []int{8, 9, 10, 11})
	}
	dual := func(n, description string, op GateKind) {
		gates(n, description, "1A 1B NC 1C 1D 1Y GND 2Y 2A 2B NC 2C 2D VCC", op,
			[]int{6, 1, 2, 4, 5}, []int{8, 9, 10, 12, 13})
	}
	quad("00", "Quad NAND", NAND)
	gates("02", "Quad NOR", "1Y 1A 1B 2Y 2A 2B GND 3A 3B 3Y 4A 4B 4Y VCC", NOR,
		[]int{1, 2, 3}, []int{4, 5, 6}, []int{10, 8, 9}, []int{13, 11, 12})
	quad("03", "Open-drain NAND", NAND)
	hex("04", "Hex inverter", NOT)
	hex("05", "Open-drain inverter", NOT)
	hex("07", "Open-drain buffer", Buffer)
	quad("08", "Quad AND", AND)
	quad("09", "Open-drain AND", AND)
	triple("10", "Triple 3-in NAND", NAND)
	triple("11", "Triple 3-in AND", AND)
	hex("14", "Schmitt inverter", NOT)
	hex("17", "Schmitt buffer", Buffer)
	dual("20", "Dual 4-in NAND", NAND)
	dual("21", "Dual 4-in AND", AND)
	triple("27", "Triple 3-in NOR", NOR)
	gates("30", "8-input NAND", "A B C D E F GND Y NC NC G H NC VCC", NAND, []int{8, 1, 2, 3, 4, 5, 6, 11, 12})
	quad("32", "Quad OR", OR)
	add("42", "BCD decoder", "/Y0 /Y1 /Y2 /Y3 /Y4 /Y5 /Y6 GND /Y7 /Y8 /Y9 D C B A VCC")
	add("74", "Dual D flip-flop", "/CLR1 D1 CLK1 /PRE1 Q1 /Q1 GND /Q2 Q2 /PRE2 CLK2 D2 /CLR2 VCC")
	add("85", "4-bit comparator", "B3 I< I= I> O> O= O< GND B0 A0 B1 A1 A2 B2 A3 VCC")
	quad("86", "Quad XOR", XOR)
	add("112", "Dual JK flip-flop", "CLK1 K1 J1 /PRE1 Q1 /Q1 /Q2 GND Q2 /PRE2 J2 K2 CLK2 /CLR2 /CLR1 VCC")
	add("125", "Tri-state buffer", "/OE1 A1 Y1 /OE2 A2 Y2 GND Y3 A3 /OE3 Y4 A4 /OE4 VCC")
	add("126", "Tri-state buffer", "OE1 A1 Y1 OE2 A2 Y2 GND Y3 A3 OE3 Y4 A4 OE4 VCC")
	quad("132", "Schmitt NAND", NAND)
	gates("133", "13-input NAND", "A B C D E F G GND Y H I J K L M VCC", NAND, []int{9, 1, 2, 3, 4, 5, 6, 7, 10, 11, 12, 13, 14, 15})
	add("138", "3:8 decoder", "A B C /E1 /E2 E3 /Y7 GND /Y6 /Y5 /Y4 /Y3 /Y2 /Y1 /Y0 VCC")
	add("139", "Dual 2:4 decoder", "/E1 1A 1B /1Y0 /1Y1 /1Y2 /1Y3 GND /2Y3 /2Y2 /2Y1 /2Y0 2B 2A /E2 VCC")
	add("148", "Priority encoder", "/I4 /I5 /I6 /I7 /EI /A2 /A1 GND /A0 /I0 /I1 /I2 /I3 /GS /EO VCC")
	add("151", "8:1 mux", "D3 D2 D1 D0 Y /Y /E GND C B A D7 D6 D5 D4 VCC")
	const mux4 = "1D3 1D2 1D1 1D0 1Y GND 2Y 2D0 2D1 2D2 2D3 A /E2 VCC"
	add("153", "Dual 4:1 mux", "/E1 B "+mux4)
	add("154", "4:16 decoder", "/Y0 /Y1 /Y2 /Y3 /Y4 /Y5 /Y6 /Y7 /Y8 /Y9 /Y10 GND /Y11 /Y12 /Y13 /Y14 /Y15 /E1 /E2 D C B A VCC")
	const mux2 = "S 1A 1B 1Y 2A 2B 2Y GND 3Y 3B 3A 4Y 4B 4A /E VCC"
	add("157", "Quad 2:1 mux", mux2)
	add("158", "Inverting mux", mux2)
	const counter = "/MR CLK D0 D1 D2 D3 ENP GND /LD ENT Q3 Q2 Q1 Q0 TC VCC"
	add("160", "Decade counter", counter)
	add("161", "Binary counter", counter)
	add("162", "Sync decade", counter)
	add("163", "Sync binary", counter)
	add("164", "Shift SIPO", "A B Q0 Q1 Q2 Q3 GND CLK /MR Q4 Q5 Q6 Q7 VCC")
	add("165", "Shift PISO", "/PL CLK D4 D5 D6 D7 /Q7 GND Q7 DS D0 D1 D2 D3 INH VCC")
	add("174", "Hex D flip-flop", "/MR Q0 D0 D1 Q1 D2 Q2 GND CLK Q3 D3 Q4 D4 D5 Q5 VCC")
	add("175", "Quad D flip-flop", "/MR Q0 /Q0 D0 D1 /Q1 Q1 GND CLK Q2 /Q2 D2 D3 /Q3 Q3 VCC")
	const upDown = "D1 Q1 Q0 DOWN UP Q2 Q3 GND D3 D2 /LD /CO /BO MR D0 VCC"
	add("192", "BCD up/down", upDown)
	add("193", "Binary up/down", upDown)
	add("194", "Universal shift", "/MR DSR D0 D1 D2 D3 DSL GND S0 S1 CLK Q3 Q2 Q1 Q0 VCC")
	add("238", "3:8 decoder", "A B C /E1 /E2 E3 Y7 GND Y6 Y5 Y4 Y3 Y2 Y1 Y0 VCC")
	const lineDriver = "/OE1 1A0 2Y3 1A1 2Y2 1A2 2Y1 1A3 2Y0 GND 2A0 1Y3 2A1 1Y2 2A2 1Y1 2A3 1Y0 /OE2 VCC"
	add("240", "Inverting driver", lineDriver)
	add("244", "Octal buffer", lineDriver)
	add("245", "Bus transceiver", "DIR A0 A1 A2 A3 A4 A5 A6 A7 GND B7 B6 B5 B4 B3 B2 B1 B0 /OE VCC")
	add("251", "Tri-state 8:1 mux", "D3 D2 D1 D0 Y /Y /OE GND C B A D7 D6 D5 D4 VCC")
	add("253", "Tri-state 4:1 mux", "/E1 B "+mux4)
	add("257", "Tri-state 2:1 mux", mux2)
	add("258", "Inverting 2:1 mux", mux2)
	add("259", "Address latch", "A0 A1 A2 Q0 Q1 Q2 Q3 GND Q4 Q5 Q6 Q7 D /E /MR VCC")
	const registerPins = " Q0 D0 D1 Q1 Q2 D2 D3 Q3 GND "
	const registerEnd = " Q4 D4 D5 Q5 Q6 D6 D7 Q7 VCC"
	add("273", "Octal D flip-flop", "/MR"+registerPins+"CLK"+registerEnd)
	add("283", "4-bit adder", "S1 B1 A1 S0 A0 B0 CIN GND COUT S3 B3 A3 S2 A2 B2 VCC")
	add("373", "Octal latch", "/OE"+registerPins+"LE"+registerEnd)
	add("374", "Octal D register", "/OE"+registerPins+"CLK"+registerEnd)
	add("393", "Dual counter", "CLK1 MR1 1Q0 1Q1 1Q2 1Q3 GND 2Q3 2Q2 2Q1 2Q0 MR2 CLK2 VCC")
	const octal = " A0 A1 A2 A3 A4 A5 A6 A7 GND Y7 Y6 Y5 Y4 Y3 Y2 Y1 Y0 /OE2 VCC"
	add("540", "Inverting buffer", "/OE1"+octal)
	add("541", "Octal buffer", "/OE1"+octal)
	const latch = "/OE D0 D1 D2 D3 D4 D5 D6 D7 GND "
	const latchEnd = " Q7 Q6 Q5 Q4 Q3 Q2 Q1 Q0 VCC"
	add("573", "Octal latch", latch+"LE"+latchEnd)
	add("574", "Octal D register", latch+"CLK"+latchEnd)
	add("595", "Shift register + latch", "Q1 Q2 Q3 Q4 Q5 Q6 Q7 GND Q7S /MR SHCP STCP /OE DS Q0 VCC")
	add("688", "8-bit equality", "/E P0 Q0 P1 Q1 P2 Q2 P3 Q3 GND P4 Q4 P5 Q5 P6 Q6 P7 Q7 /EQ VCC")
	add("4017", "Decade divider", "Q5 Q1 Q0 Q2 Q6 Q7 Q3 GND Q8 Q4 Q9 CO INH CLK MR VCC")
	add("4040", "12-bit counter", "Q11 Q5 Q4 Q6 Q3 Q2 Q1 GND Q0 CLK MR Q8 Q7 Q9 Q10 VCC")
	add("4051", "8:1 analog mux", "Y4 Y6 Z Y7 Y5 /E VEE GND S2 S1 S0 Y3 Y0 Y1 Y2 VCC")
	add("4052", "Dual analog mux", "2Y0 2Y2 2Z 2Y3 2Y1 /E VEE GND S1 S0 1Y3 1Y0 1Z 1Y1 1Y2 VCC")
	add("4053", "Triple analog mux", "2Y1 2Y0 3Y1 3Z 3Y0 /E VEE GND S3 S2 S1 1Y0 1Y1 1Z 2Z VCC")
	add("4066", "Quad switch", "1Y 1Z 2Z 2Y 2E 3E GND 3Y 3Z 4Z 4Y 4E 1E VCC")
	add("4511", "BCD to 7-seg", "B C /LT /BI LE D A GND e d c b a g f VCC")
	return parts
}

package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"flux/internal/firmware"
	"flux/sim"
)

const dt = 10e-6
const defaultFrequency = 50
const ammeterOhms = 0.01
const voltmeterOhms = 10e6
const probeOhms = 1e6

const (
	kindResistor  = "resistor"
	kindCapacitor = "capacitor"
	kindInductor  = "inductor"
	kindDCSource  = "dcSource"
)

type spec struct {
	name, prefix, property, unit string
	initial                      float64
}

var library = map[string]spec{
	"mcu":           {"Microcontroller", "MCU", "", "", 0},
	kindResistor:    {"Resistor", "R", "Resistance", "Ohm", 1000},
	"pot":           {"Variable resistor", "RV", "Total resistance", "Ohm", 10000},
	kindCapacitor:   {"Capacitor", "C", "Capacitance", "F", 2.2e-6},
	kindInductor:    {"Inductor", "L", "Inductance", "H", 0.01},
	"transformer":   {"Transformer", "TR", "Primary turns", "", 500},
	"photoresistor": {"Photoresistor", "LDR", "Resistance at 10 lx", "Ohm", 10000},
	"thermistor":    {"Thermistor", "RT", "Resistance at 25 C", "Ohm", 10000},
	"photodiode":    {"Photodiode", "PD", "Photocurrent at 1000 lx", "A", 50e-6},
	"thyristor":     {"Thyristor", "SCR", "Gate trigger current", "A", .002},
	"triac":         {"TRIAC", "TRI", "Gate trigger current", "A", .005},
	"diac":          {"DIAC", "DI", "Breakover voltage", "V", 32},
	"sparkGap":      {"Spark gap", "SG", "Breakdown voltage", "V", 1000},
	"relay":         {"Relay (SPDT)", "K", "Rated coil voltage", "V", 5},
	"lamp":          {"Lamp", "LP", "Rated voltage", "V", 5},
	kindDCSource:    {"DC source", "V", "Voltage", "V", 5},
	"pulse":         {"Pulse source", "V", "Amplitude", "V", 5},
	"sine":          {"Sine source", "V", "Peak voltage", "V", 5},
	"ground":        {"Ground", "G", "", "", 0},
	"power":         {"Power", "P", "Voltage", "V", 5},
	"label":         {"Label", "T", "", "", 0},
	"voltmeter":     {"Voltmeter", "VM", "", "", 0},
	"ammeter":       {"Ammeter", "AM", "", "", 0},
	"nodeMeter":     {"Legacy meter", "AM", "", "", 0},
	"nodeVoltmeter": {"Legacy voltmeter", "VM", "", "", 0},
	"nodeProbe":     {"Legacy probe", "PR", "", "", 0},
	"probe":         {"Scope probe", "PR", "", "", 0},
	"chip":          {"Subcircuit", "X", "", "", 0},
	"port":          {"Chip pin", "PORT", "", "", 0},
	"switch":        {"Switch", "S", "", "", 0},
	"button":        {"Push button", "B", "", "", 0},
	"LED":           {"LED", "D", "Forward voltage", "V", 2},
	sevenSegment:    {"7-segment LED", "DS", "Forward voltage", "V", 2},
	"rectifier":     {"Rectifier diode", "D", "Forward voltage", "V", 0.7},
	"zener":         {"Zener diode", "D", "Breakdown voltage", "V", 5.1},
	"schottky":      {"Schottky diode", "D", "Forward voltage", "V", 0.3},
	"NMOS":          {"N-MOSFET", "M", "Threshold", "V", 1.5},
	"PMOS":          {"P-MOSFET", "M", "Threshold", "V", 1.5},
	"NPN":           {"NPN", "Q", "Forward gain", "", 100},
	"PNP":           {"PNP", "Q", "Forward gain", "", 100},
	"ideal":         {"Ideal op-amp", "U", "", "", 0},
	"opamp":         {"Real op-amp", "U", "", "", 0},
	"comparator":    {"Comparator", "U", "High level", "V", 5},
	"BUF":           {"Ideal buffer", "U", "High level", "V", 5},
	"NOT":           {"Ideal NOT", "U", "High level", "V", 5},
	"AND":           {"Ideal AND", "U", "High level", "V", 5},
	"NAND":          {"Ideal NAND", "U", "High level", "V", 5},
	"OR":            {"Ideal OR", "U", "High level", "V", 5},
	"NOR":           {"Ideal NOR", "U", "High level", "V", 5},
	"XOR":           {"Ideal XOR", "U", "High level", "V", 5},
	"XNOR":          {"Ideal XNOR", "U", "High level", "V", 5},
	"wire":          {"Wire", "W", "", "", 0},
}

type point struct{ X, Y int }

func (p point) add(q point) point { return point{p.X + q.X, p.Y + q.Y} }
func (p point) sub(q point) point { return point{p.X - q.X, p.Y - q.Y} }
func (p point) rotate(turn int) point {
	for range turn % 4 {
		p = point{-p.Y, p.X}
	}
	return p
}
func (p point) node() string { return fmt.Sprintf("%d:%d", p.X, p.Y) }

type part struct {
	Kind, ID       string
	At, End        point
	Turn           int
	Value          float64
	Closed         bool
	LEDColor       string  `json:",omitempty"`
	WireColor      string  `json:",omitempty"`
	Unit           string  `json:",omitempty"`
	Mirrored       bool    `json:",omitempty"`
	SampleGate     bool    `json:",omitempty"`
	Wiper          float64 `json:",omitempty"`
	Lux            float64 `json:",omitempty"`
	Celsius        float64 `json:",omitempty"`
	SecondaryTurns float64 `json:",omitempty"`
	Watts          float64 `json:",omitempty"`
	PowerUnit      string  `json:",omitempty"`
	Frequency      float64 `json:",omitempty"`
	FrequencyUnit  string  `json:",omitempty"`
	Text           string  `json:",omitempty"`
	Program        string  `json:",omitempty"`
	Draft          *string `json:",omitempty"`
	Chip           *board  `json:",omitempty"`
	Side           string  `json:",omitempty"`
	Number         int     `json:",omitempty"`
}

// Reflect across the local X axis first, then rotate clockwise. A reflection
// reverses the sense of any earlier rotation.
type orientation struct {
	turn     int
	mirrored bool
}

func (o orientation) apply(q point) point {
	if o.mirrored {
		q.Y = -q.Y
	}
	return q.rotate(o.turn)
}

func (o orientation) after(prev orientation) orientation {
	if o.mirrored {
		prev.turn = -prev.turn
	}
	return orientation{(o.turn + prev.turn + 4) % 4, o.mirrored != prev.mirrored}
}

func (p part) orientation() orientation { return orientation{p.Turn, p.Mirrored} }
func (p part) isProbe() bool            { return p.Kind == "probe" || p.Kind == "nodeProbe" }
func (p part) isVoltmeter() bool        { return p.Kind == "voltmeter" || p.Kind == "nodeVoltmeter" }
func (p part) twoPinMeter() bool {
	return p.Kind == "ammeter" || p.Kind == "voltmeter" || p.Kind == "probe"
}
func (p part) inputOhms() float64 {
	if p.Kind == "probe" {
		return probeOhms
	}
	return voltmeterOhms
}

func (a *app) previewPart(at point) part {
	p := part{Kind: a.tool, At: at, Turn: a.turn, Mirrored: a.mirrored, Value: library[a.tool].initial}
	if a.gateTemplate != nil {
		p.Kind, p.Text, p.Chip, p.Value = "chip", "CMOS", a.gateTemplate, 0
		return p
	}
	switch p.Kind {
	case "mcu":
		p.Program = firmware.Starter
	case "label":
		p.Text = "Label"
	case "chip":
		p.Chip = newChip()
	case "pot":
		p.Wiper = .5
	case "photoresistor", "photodiode":
		p.Lux = 100
	case "thermistor":
		p.Celsius = 25
	case "transformer":
		p.SecondaryTurns = 250
	case "lamp":
		p.Watts = 1
	case "sine", "pulse":
		p.Frequency = defaultFrequency
	}
	return p
}

const defaultLEDColor = "#FFBF69"

func parseColor(raw string) (uint32, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 24)
	return uint32(v), err == nil
}

func (p part) ledColor() string {
	if _, ok := parseColor(p.LEDColor); !ok {
		return defaultLEDColor
	}
	return p.LEDColor
}
func (p part) displayColor() string {
	if p.Kind == "mcu" {
		if _, ok := parseColor(p.WireColor); ok {
			return p.WireColor
		}
		return "#8BA9FF"
	}
	if p.Kind == "LED" || p.Kind == sevenSegment {
		return p.ledColor()
	}
	if p.Kind != "wire" {
		return ""
	}
	if _, ok := parseColor(p.WireColor); ok {
		return p.WireColor
	}
	return "#55E6BD"
}

func (p part) hasOutput() bool {
	return p.Kind == "ideal" || p.Kind == "opamp" || p.Kind == "comparator" || sim.GateKind(p.Kind).Inputs() != 0
}

func (p part) pins() []point {
	pin := func(x, y int) point { return p.At.add(p.orientation().apply(point{x, y})) }
	if pkg := hcParts[p.Kind]; pkg != nil {
		n := len(pkg.Pins)
		pins := make([]point, n)
		for i := range n / 2 {
			y := 2*i + 1 - n/2
			pins[i], pins[n-1-i] = pin(-4, y), pin(4, y)
		}
		return pins
	}
	if p.Kind == sevenSegment {
		pins := make([]point, 8)
		for i := range 7 {
			pins[i] = pin(-4, 2*i-6)
		}
		pins[7] = pin(4, 0)
		return pins
	}
	if p.hasOutput() {
		out := pin(2, 0)
		if sim.GateKind(p.Kind).Inputs() == 1 {
			return []point{out, pin(-2, 0)}
		}
		plus, minus := pin(-2, -1), pin(-2, 1)
		if p.Kind == "opamp" {
			return []point{out, plus, minus, pin(0, -2), pin(0, 2)}
		}
		return []point{out, plus, minus}
	}
	switch p.Kind {
	case "mcu":
		return []point{pin(3, -5), pin(-5, 3), pin(-5, 1), pin(-5, -1), pin(-5, -3),
			pin(-3, -5), pin(-1, -5), pin(1, -5), pin(5, -3), pin(5, -1), pin(5, 1), pin(5, 3),
			pin(3, 5), pin(1, 5), pin(-1, 5), pin(-3, 5)}
	case "wire":
		return []point{p.At, p.End}
	case "ground", "power":
		return []point{p.At}
	case "label":
		return nil
	case "chip":
		return p.chipPins()
	case "nodeVoltmeter", "nodeMeter", "nodeProbe", "port":
		return []point{pin(0, 2)}
	case "pot":
		return []point{pin(-2, 0), pin(0, 2), pin(2, 0)}
	case "thyristor", "triac":
		return []point{pin(-2, 0), pin(2, 0), pin(1, 2)}
	case "transformer":
		return []point{pin(-2, -1), pin(-2, 1), pin(2, -1), pin(2, 1)}
	case "relay":
		return []point{pin(-2, -1), pin(-2, 1), pin(0, 2), pin(2, -1), pin(2, 1)}
	case "NMOS", "PMOS", "NPN", "PNP":
		return []point{pin(0, -2), pin(-2, 0), pin(0, 2)}
	default:
		return []point{pin(-2, 0), pin(2, 0)}
	}
}
func (p part) corner() point {
	if p.Turn%2 == 1 {
		return point{p.At.X, p.End.Y}
	}
	return point{p.End.X, p.At.Y}
}
func between(v, a, b int) bool { return v >= min(a, b) && v <= max(a, b) }
func (p part) touches(q point) bool {
	k := p.corner()
	return (between(q.X, p.At.X, k.X) && between(q.Y, p.At.Y, k.Y)) ||
		(between(q.X, k.X, p.End.X) && between(q.Y, k.Y, p.End.Y))
}

type board struct {
	Title       string
	Gate        string `json:",omitempty"`
	FixedPins   bool   `json:",omitempty"`
	WidePins    bool   `json:",omitempty"`
	Parts       []part
	Channels    channels
	StepsPerDiv int     `json:",omitempty"`
	StepUS      int     `json:",omitempty"`
	Junctions   []point `json:",omitempty"`
	path        string  // local document location, never serialized
}

func (b board) clone() board {
	b.Parts = append([]part(nil), b.Parts...)
	b.Junctions = append([]point(nil), b.Junctions...)
	for i := range b.Parts {
		b.Parts[i] = b.Parts[i].clone()
	}
	return b
}
func (p part) clone() part {
	if p.Draft != nil {
		v := *p.Draft
		p.Draft = &v
	}
	if p.Chip != nil {
		child := p.Chip.clone()
		p.Chip = &child
	}
	return p
}
func (b board) index(id string) int {
	for i, p := range b.Parts {
		if p.ID == id {
			return i
		}
	}
	return -1
}
func (b *board) add(p part) {
	if p.Kind == "chip" && p.Chip == nil {
		p.Chip = newChip()
	}
	if (p.Kind == "sine" || p.Kind == "pulse") && p.Frequency == 0 {
		p.Frequency = defaultFrequency
	}
	if p.Kind == "transformer" && p.SecondaryTurns == 0 {
		p.SecondaryTurns = 250
	}
	if p.Kind == "lamp" && p.Watts == 0 {
		p.Watts = 1
	}
	prefix := library[p.Kind].prefix
	for i := 1; ; i++ {
		p.ID = prefix + strconv.Itoa(i)
		if b.index(p.ID) < 0 {
			break
		}
	}
	b.Parts = append(b.Parts, p)
	b.assignProbe(p)
}

func (p part) model() sim.Component {
	return p.modelIn("")
}

func (p part) modelIn(prefix string) sim.Component {
	if p.Kind == "chip" || p.Kind == "label" {
		return nil
	}
	points := p.pins()
	if p.Kind == "mcu" || p.isPackage() {
		nodes := make([]string, len(points))
		for i, q := range points {
			nodes[i] = prefix + q.node()
		}
		switch p.Kind {
		case "mcu":
			return sim.NewMCU(prefix+p.ID, nodes, &firmware.CPU{Source: p.Program})
		case sevenSegment:
			return sim.NewSevenSegment(prefix+p.ID, nodes, p.Value)
		default:
			return sim.NewHC(prefix+p.ID, p.Kind, nodes...)
		}
	}
	var pins [5]string
	for i, q := range points {
		pins[i] = prefix + q.node()
	}
	a := pins[0]
	id, v := prefix+p.ID, p.Value
	if p.Kind == "ground" {
		return sim.NewWire(id, a, sim.Ground)
	}
	b := pins[1]
	switch p.Kind {
	case "power":
		return sim.NewVoltageSource(id, a, sim.Ground, v)
	case "nodeVoltmeter", "nodeMeter", "nodeProbe", "port":
		return sim.NewWire(id, a, a)
	// Each instrument loads only its two terminals. The standard
	// two-pin voltage reading gives the signed difference on every step.
	case "voltmeter", "probe":
		return sim.NewResistor(id, a, b, p.inputOhms())
	case "ammeter":
		// A finite shunt measures signed branch current without adding
		// an ideal voltage constraint when a wire bypasses the meter.
		return sim.NewResistor(id, a, b, ammeterOhms)
	case kindResistor:
		return sim.NewResistor(id, a, b, v)
	case "photoresistor":
		return sim.NewPhotoresistor(id, a, b, v, p.Lux)
	case "photodiode":
		return sim.NewPhotodiode(id, a, b, v, p.Lux)
	case "thermistor":
		return sim.NewThermistor(id, a, b, v, p.Celsius)
	case "thyristor":
		return sim.NewThyristor(id, a, b, pins[2], v)
	case "triac":
		return sim.NewTRIAC(id, a, b, pins[2], v)
	case "diac":
		return sim.NewDIAC(id, a, b, v)
	case "sparkGap":
		return sim.NewSparkGap(id, a, b, v)
	case "transformer":
		return sim.NewTransformer(id, a, b, pins[2], pins[3], v, p.SecondaryTurns)
	case "relay":
		return sim.NewRelay(id, a, b, pins[2], pins[3], pins[4], v)
	case "lamp":
		return sim.NewLamp(id, a, b, v, p.Watts)
	case "pot":
		return sim.NewPotentiometer(id, a, b, pins[2], v, p.Wiper)
	case kindCapacitor:
		return sim.NewCapacitor(id, a, b, v)
	case kindInductor:
		return sim.NewInductor(id, a, b, v)
	case kindDCSource:
		return sim.NewVoltageSource(id, a, b, v)
	case "sine":
		return sim.NewSineSource(id, a, b, v, p.Frequency)
	case "pulse":
		return sim.NewPulseSource(id, a, b, v, p.Frequency)
	case "wire":
		return sim.NewWire(id, a, b)
	case "switch":
		return sim.NewSwitch(id, a, b, p.Closed)
	case "button":
		return sim.NewButton(id, a, b)
	case "LED":
		return sim.NewLED(id, a, b, v)
	case "ideal":
		return sim.NewIdealOpAmp(id, b, pins[2], a)
	// Legacy files contain standalone amplifier models. New placements
	// use editable chips and expand into individual devices in netlist.go.
	case "opamp":
		return sim.NewOpAmp(id, b, pins[2], a, pins[3], pins[4])
	case "comparator":
		c := sim.NewComparator(id, b, pins[2], a)
		c.HighVolts = v
		return c
	case "BUF", "NOT", "AND", "NAND", "OR", "NOR", "XOR", "XNOR":
		inputs := []string{b}
		if len(points) == 3 {
			inputs = append(inputs, pins[2])
		}
		g := sim.NewLogicGate(id, sim.GateKind(p.Kind), a, inputs...)
		g.HighVolts = v
		return g
	case "rectifier":
		return sim.NewRectifier(id, a, b, v)
	case "schottky":
		return sim.NewSchottky(id, a, b, v)
	case "zener":
		return sim.NewZener(id, a, b, v)
	case "NPN":
		q := sim.NewNPN(id, a, b, pins[2])
		q.BetaForward = v
		return q
	case "PNP":
		q := sim.NewPNP(id, a, b, pins[2])
		q.BetaForward = v
		return q
	case "NMOS":
		m := sim.NewNMOS(id, a, b, pins[2])
		m.Threshold, m.SampleGate = v, p.SampleGate
		return m
	case "PMOS":
		m := sim.NewPMOS(id, a, b, pins[2])
		m.Threshold, m.SampleGate = v, p.SampleGate
		return m
	}
	panic("unknown component")
}

type simulation struct {
	*sim.Circuit
	baseParts int
	models    map[string]sim.Component
	autoRef   string
	meters    map[string][]terminal
	flow      *wireFlow
	outputs   map[string]*blockSignals
}

func (s simulation) ledAlpha(id string) uint8 {
	led, ok := s.models[id].(*sim.LED)
	if !ok {
		return 0
	}
	current, _ := s.Current(id, 0)
	return uint8(math.Round(255 * led.Brightness(current)))
}

func (s simulation) volts(id string) float64 {
	if base, pin, ok := parsePinTrace(id); ok && s.Circuit != nil {
		switch m := s.models[base].(type) {
		case *sim.MCU:
			if pin < sim.GPIOCount {
				return m.Inputs.Volts[pin]
			}
		case *sim.HC:
			return s.relativePin(base, pin-1, len(m.Nodes)/2-1)
		case *sim.SevenSegment:
			return s.relativePin(base, pin-1, 7)
		}
	}
	if block := s.outputs[id]; block != nil {
		id = block.output
	}
	if s.Circuit == nil || s.models[id] == nil {
		return 0
	}
	nodes := s.models[id].Definition().Nodes
	v, _ := s.PinVoltage(id, 0)
	switch s.models[id].(type) {
	case *sim.HC:
		return s.relativePin(id, len(nodes)-1, len(nodes)/2-1)
	case *sim.Potentiometer:
		wiper, _ := s.PinVoltage(id, 1)
		return wiper
	case *sim.Transformer, *sim.Relay, *sim.Thyristor, *sim.TRIAC:
		w, _ := s.PinVoltage(id, 1)
		return v - w
	case *sim.Wire, *sim.OpAmp:
		return v
	}
	w, _ := s.PinVoltage(id, len(nodes)-1)
	return v - w
}

var prefixes = []string{"p", "n", "u", "m", "", "k", "M", "G"}

func eng(v float64, unit string) string {
	if math.Abs(v) < 1e-12 {
		return "0 " + unit
	}
	i := max(0, min(7, 4+int(math.Floor(math.Log10(math.Abs(v))/3))))
	scaled := v / math.Pow10(3*(i-4))
	digits := 4
	if unit == "Hz" {
		digits = 6
	}
	return strings.TrimSpace(strconv.FormatFloat(scaled, 'g', digits, 64) + " " + prefixes[i] + unit)
}

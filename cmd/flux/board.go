package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"flux/sim"
)

const dt = 10e-6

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
	kindResistor:  {"Resistor", "R", "Resistance", "Ohm", 1000},
	"pot":         {"Variable resistor", "RV", "Total resistance", "Ohm", 10000},
	kindCapacitor: {"Capacitor", "C", "Capacitance", "F", 2.2e-6},
	kindInductor:  {"Inductor", "L", "Inductance", "H", 0.01},
	kindDCSource:  {"DC source", "V", "Voltage", "V", 5},
	"pulse":       {"Pulse source", "V", "Amplitude", "V", 5},
	"sine":        {"Sine source", "V", "Peak voltage", "V", 5},
	"ground":      {"Ground", "G", "", "", 0},
	"power":       {"Power", "P", "Voltage", "V", 5},
	"label":       {"Label", "T", "", "", 0},
	"voltmeter":   {"Voltmeter", "VM", "", "", 0},
	"ammeter":     {"Ammeter", "AM", "", "", 0},
	"probe":       {"Scope probe", "PR", "", "", 0},
	"chip":        {"Subcircuit", "X", "", "", 0},
	"port":        {"Chip pin", "PORT", "", "", 0},
	"switch":      {"Switch", "S", "", "", 0},
	"button":      {"Push button", "B", "", "", 0},
	"LED":         {"LED", "D", "Forward voltage", "V", 2},
	"rectifier":   {"Rectifier diode", "D", "Forward voltage", "V", 0.7},
	"zener":       {"Zener diode", "D", "Breakdown voltage", "V", 5.1},
	"schottky":    {"Schottky diode", "D", "Forward voltage", "V", 0.3},
	"NMOS":        {"N-MOSFET", "M", "Threshold", "V", 1.5},
	"PMOS":        {"P-MOSFET", "M", "Threshold", "V", 1.5},
	"NPN":         {"NPN", "Q", "Forward gain", "", 100},
	"PNP":         {"PNP", "Q", "Forward gain", "", 100},
	"ideal":       {"Ideal op-amp", "U", "", "", 0},
	"opamp":       {"Real op-amp", "U", "", "", 0},
	"comparator":  {"Comparator", "U", "High level", "V", 5},
	"BUF":         {"Ideal buffer", "U", "High level", "V", 5},
	"NOT":         {"Ideal NOT", "U", "High level", "V", 5},
	"AND":         {"Ideal AND", "U", "High level", "V", 5},
	"NAND":        {"Ideal NAND", "U", "High level", "V", 5},
	"OR":          {"Ideal OR", "U", "High level", "V", 5},
	"NOR":         {"Ideal NOR", "U", "High level", "V", 5},
	"XOR":         {"Ideal XOR", "U", "High level", "V", 5},
	"XNOR":        {"Ideal XNOR", "U", "High level", "V", 5},
	"wire":        {"Wire", "W", "", "", 0},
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
	Kind, ID      string
	At, End       point
	Turn          int
	Value         float64
	Closed        bool
	LEDColor      string  `json:",omitempty"`
	Unit          string  `json:",omitempty"`
	Mirrored      bool    `json:",omitempty"`
	Wiper         float64 `json:",omitempty"`
	Frequency     float64 `json:",omitempty"`
	FrequencyUnit string  `json:",omitempty"`
	Text          string  `json:",omitempty"`
	Chip          *board  `json:",omitempty"`
	Side          string  `json:",omitempty"`
	Number        int     `json:",omitempty"`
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

func (a *app) previewPart(at point) part {
	p := part{Kind: a.tool, At: at, Turn: a.turn, Mirrored: a.mirrored, Value: library[a.tool].initial}
	if a.gateTemplate != nil {
		p.Kind, p.Text, p.Chip = "chip", "CMOS", a.gateTemplate
		return p
	}
	switch p.Kind {
	case "label":
		p.Text = "Label"
	case "chip":
		p.Chip = newChip()
	case "pot":
		p.Wiper = .5
	case "sine":
		p.Frequency = 50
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

func (p part) hasOutput() bool {
	return p.Kind == "ideal" || p.Kind == "opamp" || p.Kind == "comparator" || sim.GateKind(p.Kind).Inputs() != 0
}

func (p part) pins() []point {
	pin := func(x, y int) point { return p.At.add(p.orientation().apply(point{x, y})) }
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
	case "wire":
		return []point{p.At, p.End}
	case "ground", "power":
		return []point{p.At}
	case "label":
		return nil
	case "chip":
		return p.chipPins()
	case "voltmeter", "ammeter", "probe", "port":
		return []point{pin(0, 2)}
	case "pot":
		return []point{pin(-2, 0), pin(0, 2), pin(2, 0)}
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
	WidePins    bool   `json:",omitempty"`
	Parts       []part
	Channels    channels
	StepsPerDiv int     `json:",omitempty"`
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
	if p.Kind == "sine" && p.Frequency == 0 {
		p.Frequency = 50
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
	case "voltmeter", "ammeter", "probe", "port":
		return sim.NewWire(id, a, a)
	case kindResistor:
		return sim.NewResistor(id, a, b, v)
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
		src := sim.NewVoltageSource(id, a, b, v)
		src.Waveform = func(t float64) float64 {
			if int64(math.Round(t/dt))%2000 < 1000 {
				return v
			}
			return 0
		}
		return src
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
		m.Threshold = v
		return m
	case "PMOS":
		m := sim.NewPMOS(id, a, b, pins[2])
		m.Threshold = v
		return m
	}
	panic("unknown component")
}

type simulation struct {
	*sim.Circuit
	models  map[string]sim.Component
	autoRef string
	meters  map[string][]terminal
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
	if s.Circuit == nil || s.models[id] == nil {
		return 0
	}
	nodes := s.models[id].Definition().Nodes
	v, _ := s.PinVoltage(id, 0)
	switch s.models[id].(type) {
	case *sim.Potentiometer:
		wiper, _ := s.PinVoltage(id, 1)
		return wiper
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
	return strings.TrimSpace(strconv.FormatFloat(scaled, 'g', 4, 64) + " " + prefixes[i] + unit)
}

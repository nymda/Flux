package sim

import "errors"

type GateKind string

const (
	Buffer GateKind = "BUF"
	NOT    GateKind = "NOT"
	AND    GateKind = "AND"
	OR     GateKind = "OR"
	XOR    GateKind = "XOR"
	NAND   GateKind = "NAND"
	NOR    GateKind = "NOR"
	XNOR   GateKind = "XNOR"
)

func (k GateKind) Inputs() int {
	switch k {
	case Buffer, NOT:
		return 1
	case AND, OR, XOR, NAND, NOR, XNOR:
		return 2
	default:
		return 0
	}
}

// LogicGate is a zero-delay voltage-mode gate with high impedance inputs
// and a resistive output driver. Pins: OUT, A, optional B, ground.
type LogicGate struct {
	Base
	Kind                  GateKind
	HighVolts, OutputOhms float64
}

func NewLogicGate(id string, kind GateKind, out string, inputs ...string) *LogicGate {
	nodes := append([]string{out}, inputs...)
	nodes = append(nodes, Ground)
	return &LogicGate{Base: Base{ID: id, Nodes: nodes, expectedPins: kind.Inputs() + 2},
		Kind: kind, HighVolts: 5, OutputOhms: 25}
}

func (g *LogicGate) Validate() error {
	if n := g.Kind.Inputs(); n == 0 || n+2 != len(g.Nodes) {
		return errors.New("invalid logic gate or input count")
	}
	return positive(g.HighVolts, g.OutputOhms)
}

func (g *LogicGate) level(s *Stamp) bool {
	ref := len(g.Nodes) - 1
	a := s.logicVoltage(1, ref) >= g.HighVolts/2
	b := ref == 3 && s.logicVoltage(2, ref) >= g.HighVolts/2
	switch g.Kind {
	case Buffer:
		return a
	case NOT:
		return !a
	case AND:
		return a && b
	case NAND:
		return !(a && b)
	case OR:
		return a || b
	case NOR:
		return !(a || b)
	case XOR:
		return a != b
	case XNOR:
		return a == b
	}
	return false
}

func (g *LogicGate) Stamp(s *Stamp) {
	ref := len(g.Nodes) - 1
	for i := 1; i < ref; i++ {
		s.Conductance(i, ref, 1e-9)
	}
	driveLogic(s, ref, g.level(s), g.HighVolts, g.OutputOhms)
}

func driveLogic(s *Stamp, ref int, high bool, volts, ohms float64) {
	s.Conductance(0, ref, 1/ohms)
	if high {
		s.Current(ref, 0, volts/ohms)
	}
}

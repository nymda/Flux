package main

import (
	"errors"
	"fmt"
	"strings"

	"flux/internal/firmware"
	"flux/sim"
)

// Each chip has its own namespace, but its pins are ideal wire connections
// and all levels share the same ground, solver, state and clock.
type netlist struct {
	flow       flowBuilder
	outputs    map[string]*blockSignals
	components []sim.Component
	ports      int
	models     map[string]sim.Component
	nodeMeters []string
	source     sim.Component
	grounded   bool
}

func (b board) build() (simulation, error) {
	if err := b.validateTree(0); err != nil {
		return simulation{}, err
	}
	n := netlist{models: make(map[string]sim.Component), outputs: map[string]*blockSignals{}}
	n.flow.init()
	n.expand(b, "")
	ref := ""
	if !n.grounded && n.source != nil {
		src := n.source.Definition()
		ref = src.ID
		n.components = append(n.components, sim.NewWire(ref+"@reference", src.Nodes[1], sim.Ground))
		n.flow.link(src.Nodes[1], sim.Ground, nil)
	}
	c, err := sim.New(b.stepSeconds(), n.components...)
	// The expanded model index already contains every instance, without
	// chip wrappers, labels or synthetic wiring. Ports are only pin aliases.
	s := simulation{baseParts: len(n.models) - n.ports}
	if err != nil {
		return s, err
	}
	s.Circuit, s.models, s.autoRef = c, n.models, ref
	s.meters, s.flow, s.outputs = n.meterPins(), n.flow.compile(n.components), n.outputs
	return s, nil
}

func (b board) validateTree(depth int) error {
	if !validStep(b.stepUS()) {
		return errors.New("invalid simulation timestep")
	}
	return b.validateAt(depth, b.stepUS())
}

func (b board) validateAt(depth, us int) error {
	if depth > maxDepth || len(b.Parts) > maxParts || len(b.Junctions) > maxParts {
		return errors.New("circuit exceeds editor limits")
	}
	ids := map[string]bool{}
	for _, p := range b.Parts {
		if len(p.Program) > firmware.SourceLimit || (p.Draft != nil && len(*p.Draft) > firmware.SourceLimit) {
			return fmt.Errorf("%s: program too large", p.ID)
		}
		if _, ok := library[p.Kind]; !ok || p.Turn < 0 || p.Turn > 3 || (p.Kind == "chip") != (p.Chip != nil) {
			return errors.New("invalid part")
		}
		if p.ID == "" || len(p.ID) > 64 || strings.ContainsAny(p.ID, "/\r\n\x00") || ids[p.ID] {
			return fmt.Errorf("invalid or duplicate part ID %q", p.ID)
		}
		ids[p.ID] = true
		if (p.Kind == "sine" || p.Kind == "pulse") && p.Frequency >= nyquist(us) {
			return fmt.Errorf("%s: frequency must be below %s", p.ID, eng(nyquist(us), "Hz"))
		}
		if p.Chip != nil {
			if err := p.Chip.validateAt(depth+1, us); err != nil {
				return err
			}
			for _, side := range sides {
				count := p.Chip.sideCount(side)
				if count > maxPins {
					return errors.New("too many chip pins")
				}
				seen := map[int]bool{}
				for _, pin := range p.Chip.Parts {
					if pin.Kind == "port" && pin.Side == side {
						if pin.Number < 1 || pin.Number > count || seen[pin.Number] {
							return errors.New("invalid chip pin numbering")
						}
						seen[pin.Number] = true
					}
				}
			}
		}
		if depth > 0 && p.Kind == "port" && (len(p.Side) != 1 || !strings.Contains("LRTB", p.Side)) {
			return errors.New("invalid pin side")
		}
	}
	return nil
}

func (n *netlist) expand(b board, prefix string) {
	points := map[point]bool{}
	for _, q := range b.Junctions {
		points[q] = true
	}
	for _, p := range b.Parts {
		for _, q := range p.pins() {
			points[q] = true
		}
		if p.Kind == "label" || p.Kind == "chip" {
			continue
		}
		m := p.modelIn(prefix)
		id := prefix + p.ID
		n.models[id] = m
		n.components = append(n.components, m)
		if p.Kind == "ground" {
			pin := make([]wireSpan, 1)
			n.flow.f.links[id] = pin
			n.flow.link(prefix+p.At.node(), sim.Ground, &pin[0])
		}
		switch p.Kind {
		case "ground", "power":
			n.grounded = true
		case kindDCSource, "sine", "pulse":
			if n.source == nil {
				n.source = m
			}
		case "nodeMeter":
			n.nodeMeters = append(n.nodeMeters, id)
		}
	}
	for _, p := range b.Parts {
		switch p.Kind {
		case "chip":
			child := prefix + p.ID + "/"
			n.expand(*p.Chip, child)
			pins := p.pins()
			n.ports += len(pins)
			var block *blockSignals
			var links []wireSpan
			if p.analogBlock() {
				block = &blockSignals{ids: make([]string, len(pins)), pins: make([]wireSpan, len(pins))}
				n.outputs[prefix+p.ID] = block
				links = block.pins
			} else {
				links = make([]wireSpan, len(pins))
			}
			n.flow.f.links[prefix+p.ID] = links
			timer := p.is555()
			for i, port := range p.Chip.ports() {
				a, b := prefix+pins[i].node(), child+port.pins()[0].node()
				n.components = append(n.components, sim.NewWire(child+"@"+port.ID, a, b))
				id := child + port.ID
				n.flow.f.links[id] = links[i : i+1]
				n.flow.link(a, b, &links[i])
				if block != nil {
					block.ids[i] = id
					if timer {
						switch {
						case port.Side == "L" && port.Number == 1:
							block.negative = id
						case port.Side == "L" && port.Number == 3:
							block.output, block.outIndex = id, i
						case port.Side == "R" && port.Number == 1:
							block.positive = id
						}
						continue
					}
					switch port.Side {
					case "R":
						if port.Number == 1 {
							block.output, block.outIndex = id, i
						}
					case "T":
						block.positive = id
					case "B":
						block.negative = id
					}
				}
			}
		case "wire":
			// A pin or endpoint on a segment creates a junction. Plain
			// crossings of wire interiors stay separate.
			cuts := []point{p.At, p.End}
			for q := range points {
				if q != p.At && q != p.End && p.touches(q) {
					cuts = append(cuts, q)
					n.components = append(n.components, sim.NewWire(prefix+p.ID+"@"+q.node(), prefix+p.At.node(), prefix+q.node()))
				}
			}
			n.flow.wire(prefix, p, cuts)
		}
	}
}

type terminal struct {
	id  string
	pin int
}

// Resolve wire aliases before the solver simplifies open branches and
// assigns floating references. Those simplifications do not make two
// distinct physical nets the same measuring point.
func (n *netlist) meterPins() map[string][]terminal {
	if len(n.nodeMeters) == 0 {
		return nil
	}
	parent := map[string]string{}
	root := func(node string) string {
		for parent[node] != "" {
			if next := parent[parent[node]]; next != "" {
				parent[node] = next
			}
			node = parent[node]
		}
		return node
	}
	for _, m := range n.components {
		if w, ok := m.(*sim.Wire); ok {
			a, b := root(w.Nodes[0]), root(w.Nodes[1])
			if a != b {
				parent[a] = b
			}
		}
	}
	byNode := map[string][]terminal{}
	for _, m := range n.components {
		if _, ok := m.(*sim.Wire); ok {
			continue
		}
		def := m.Definition()
		for i, node := range def.Nodes {
			k := root(node)
			byNode[k] = append(byNode[k], terminal{def.ID, i})
		}
	}
	out := map[string][]terminal{}
	for _, id := range n.nodeMeters {
		out[id] = byNode[root(n.models[id].Definition().Nodes[0])]
	}
	return out
}

func (s simulation) nodeFlow(id string) float64 {
	// Positive device currents leave the node. Counting just this direction
	// measures total flow once, even at a split or with reversed polarity.
	var sum float64
	for _, pin := range s.meters[id] {
		i, _ := s.Current(pin.id, pin.pin)
		sum += max(0, i)
	}
	return sum
}

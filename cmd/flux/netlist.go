package main

import (
	"errors"
	"fmt"
	"strings"

	"flux/sim"
)

// Each chip has its own namespace, but its pins are ideal wire connections
// and all levels share the same ground, solver, state and clock.
type netlist struct {
	components []sim.Component
	models     map[string]sim.Component
	ammeters   []string
	source     sim.Component
	grounded   bool
}

func (b board) build() (simulation, error) {
	if err := b.validateTree(0); err != nil {
		return simulation{}, err
	}
	n := netlist{models: make(map[string]sim.Component)}
	n.expand(b, "")
	ref := ""
	if !n.grounded && n.source != nil {
		src := n.source.Definition()
		ref = src.ID
		n.components = append(n.components, sim.NewWire(ref+"@reference", src.Nodes[1], sim.Ground))
	}
	c, err := sim.New(dt, n.components...)
	if err != nil {
		return simulation{}, err
	}
	return simulation{Circuit: c, models: n.models, autoRef: ref, meters: n.meterPins()}, nil
}

func (b board) validateTree(depth int) error {
	if depth > maxDepth || len(b.Parts) > maxParts || len(b.Junctions) > maxParts {
		return errors.New("circuit exceeds editor limits")
	}
	ids := map[string]bool{}
	for _, p := range b.Parts {
		if _, ok := library[p.Kind]; !ok || p.Turn < 0 || p.Turn > 3 || (p.Kind == "chip") != (p.Chip != nil) {
			return errors.New("invalid part")
		}
		if p.ID == "" || len(p.ID) > 64 || strings.ContainsAny(p.ID, "/\r\n\x00") || ids[p.ID] {
			return fmt.Errorf("invalid or duplicate part ID %q", p.ID)
		}
		ids[p.ID] = true
		if p.Kind == "sine" && p.Frequency*dt >= .5 {
			return fmt.Errorf("%s: frequency must be below %s", p.ID, eng(.5/dt, "Hz"))
		}
		if p.Chip != nil {
			if err := p.Chip.validateTree(depth + 1); err != nil {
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
		switch p.Kind {
		case "ground", "power":
			n.grounded = true
		case kindDCSource, "sine", "pulse":
			if n.source == nil {
				n.source = m
			}
		case "ammeter":
			n.ammeters = append(n.ammeters, id)
		}
	}
	for _, p := range b.Parts {
		switch p.Kind {
		case "chip":
			child := prefix + p.ID + "/"
			n.expand(*p.Chip, child)
			pins := p.pins()
			for i, port := range p.Chip.ports() {
				n.components = append(n.components, sim.NewWire(child+"@"+port.ID, prefix+pins[i].node(), child+port.pins()[0].node()))
			}
		case "wire":
			// A pin or endpoint on a segment creates a junction. Plain
			// crossings of wire interiors stay separate.
			for q := range points {
				if q != p.At && q != p.End && p.touches(q) {
					n.components = append(n.components, sim.NewWire(prefix+p.ID+"@"+q.node(), prefix+p.At.node(), prefix+q.node()))
				}
			}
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
	if len(n.ammeters) == 0 {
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
	for _, id := range n.ammeters {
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

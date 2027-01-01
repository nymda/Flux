package main

import (
	"cmp"
	"math"
	"slices"

	"flux/sim"
)

// One cycle is one-third highlight and two-thirds base colour.
const wirePeriod = 24

// Keep the physical wire graph before the solver collapses ideal connections.
// One drawn wire can carry different currents on either side of a tap.
type wireSpan struct {
	from, to    point
	amps, phase float64
	known       bool
}

// Ignore sub-100 pA leakage for animation only. Measurements still use
// the unrounded terminal currents.
func (s wireSpan) moving() bool { return math.Abs(s.amps) >= 1e-10 }

func (s *wireSpan) advance(amps, elapsed float64) {
	s.amps = amps
	if !s.moving() {
		return
	}
	// Track distance in pixels so changing stripe width preserves speed.
	speed := min(16.5, .84+2.58*math.Log10(1+math.Abs(amps)*1e6))
	s.phase = math.Mod(s.phase+math.Copysign(speed, amps)*elapsed, wirePeriod)
}

type flowPin struct {
	terminal
	node int
}
type flowBranch struct {
	parent, child int
	sign          float64
	span          *wireSpan
}
type wireFlow struct {
	spans map[string][]wireSpan
	links map[string][]wireSpan // ideal connections through ground and chip pins
	pins  []flowPin
	order []flowBranch
	sum   []float64
	time  float64
}
type flowEdge struct {
	to, id int
	sign   float64
	span   *wireSpan
}
type flowBuilder struct {
	nodes map[string]int
	adj   [][]flowEdge
	next  int
	f     wireFlow
}

func (g *flowBuilder) init() {
	g.nodes = map[string]int{}
	g.f.spans = map[string][]wireSpan{}
	g.f.links = map[string][]wireSpan{}
}
func (g *flowBuilder) node(name string) int {
	if i, ok := g.nodes[name]; ok {
		return i
	}
	i := len(g.adj)
	g.nodes[name] = i
	g.adj = append(g.adj, nil)
	return i
}
func (g *flowBuilder) link(from, to string, s *wireSpan) {
	i, j := g.node(from), g.node(to)
	g.next++
	g.adj[i] = append(g.adj[i], flowEdge{j, g.next, 1, s})
	g.adj[j] = append(g.adj[j], flowEdge{i, g.next, -1, s})
}
func (g *flowBuilder) wire(prefix string, p part, cuts []point) {
	distance := func(q point) int { return abs(q.X-p.At.X) + abs(q.Y-p.At.Y) }
	slices.SortFunc(cuts, func(a, b point) int { return cmp.Compare(distance(a), distance(b)) })
	spans := make([]wireSpan, len(cuts)-1)
	for i := range spans {
		a, b := cuts[i], cuts[i+1]
		spans[i].from, spans[i].to = a, b
		g.link(prefix+a.node(), prefix+b.node(), &spans[i])
	}
	g.f.spans[prefix+p.ID] = spans
}

func (g *flowBuilder) compile(models []sim.Component) *wireFlow {
	f := g.f
	for _, m := range models {
		if _, ok := m.(*sim.Wire); ok {
			continue
		}
		d := m.Definition()
		for i, name := range d.Nodes {
			if node, ok := g.nodes[name]; ok {
				f.pins = append(f.pins, flowPin{terminal{d.ID, i}, node})
			}
		}
	}
	// Only graph bridges have a unique ideal-wire current. Record a
	// postorder so each UI sample costs one pass, without another solve.
	f.sum = make([]float64, len(g.adj))
	seen := make([]int, len(g.adj))
	clock := 0
	var visit func(int, int) int
	visit = func(node, via int) int {
		clock++
		seen[node] = clock
		low := clock
		for _, e := range g.adj[node] {
			if e.id == via {
				continue
			}
			if seen[e.to] != 0 {
				low = min(low, seen[e.to])
				continue
			}
			back := visit(e.to, e.id)
			low = min(low, back)
			span := e.span
			if back <= seen[node] {
				span = nil
			}
			if span != nil {
				span.known = true
			}
			f.order = append(f.order, flowBranch{node, e.to, e.sign, span})
		}
		return low
	}
	for i := range seen {
		if seen[i] == 0 {
			visit(i, 0)
		}
	}
	return &f
}

func (f *wireFlow) update(c *sim.Circuit) float64 {
	clear(f.sum)
	for _, p := range f.pins {
		i, _ := c.Current(p.id, p.pin)
		f.sum[p.node] += i
	}
	// Use completed simulation time so pause, stepping and reversal are
	// continuous. Compress the current range to avoid visual aliasing.
	elapsed := (c.Time() - f.time) / (c.DT() * stepsPerTick * tickRate)
	f.time = c.Time()
	for _, b := range f.order {
		i := f.sum[b.child]
		f.sum[b.parent] += i
		if s := b.span; s != nil {
			s.advance(b.sign*i, elapsed)
		}
	}
	return elapsed
}

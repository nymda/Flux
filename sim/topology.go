package sim

// Each connected island needs exactly one potential reference. Build a
// multigraph after wire contraction. Keep insulated terminals separate:
// a MOS gate controls current but cannot provide a DC return path.
func (c *Circuit) references(parts []Component, root func(string) string, parent map[string]string) {
	type edge struct {
		to       string
		id       int
		zeroDrop bool
	}
	graph := map[string][]edge{}
	var order []string
	add := func(n string) {
		if _, ok := graph[n]; !ok {
			graph[n] = nil
			order = append(order, n)
		}
	}
	add(Ground)
	for _, p := range parts {
		switch p.(type) {
		case *VoltageSource, *SineSource, *PulseSource:
			add(root(p.Definition().Nodes[1]))
		}
	}
	id := 0
	for _, p := range parts {
		names := p.Definition().Nodes
		a := root(names[0])
		add(a)
		zeroDrop := false
		switch p.(type) {
		case *Resistor, *Capacitor, *Inductor, *Switch, *Button, *Diode, *Rectifier, *Schottky, *Zener, *LED, *NMOS, *PMOS,
			*Thermistor, *Photoresistor, *Lamp, *Relay, *Thyristor, *TRIAC, *DIAC, *SparkGap:
			zeroDrop = true
		}
		others := names[1:]
		if _, ok := p.(*SevenSegment); ok {
			// Each LED is a branch from the common cathode to its anode.
			// A floating anode has zero branch current and zero drop.
			a, others, zeroDrop = root(names[7]), names[:7], true
			add(a)
		}
		for i, name := range others {
			b := root(name)
			add(b)
			switch model := p.(type) {
			case *HC:
				if model.pkg.Pins[i+1] == "NC" {
					continue
				}
			case *Transformer, *Relay:
				// No electrical connection between the windings or from
				// coil to contacts. An unloaded secondary can develop EMF,
				// so transformer edges must never be contracted.
				if i == 1 {
					a = b
					continue
				}
			case *Thyristor, *TRIAC:
				if i == 1 {
					a = root(names[1]) // gate returns to K or MT1
				}
			}
			if a == b {
				continue
			}
			switch p.(type) {
			case *NMOS, *PMOS:
				// The gate draws no current. The channel, body diode and
				// leakage all conduct in the direction of Vds, so zero
				// drain current implies Vds = 0 for any gate voltage.
				if i == 0 {
					continue
				}
			case *IdealOpAmp:
				if i < 2 {
					continue
				}
			}
			id++
			graph[a] = append(graph[a], edge{b, id, zeroDrop})
			graph[b] = append(graph[b], edge{a, id, zeroDrop})
		}
	}
	for i, p := range parts {
		if o, ok := p.(*IdealOpAmp); ok {
			for _, pin := range o.Nodes[1:3] {
				if n := root(pin); n != Ground && len(graph[n]) == 0 {
					c.parts[i].idle = true
				}
			}
		}
	}
	// A bridge is the only path between two groups of nodes. Summing
	// KCL over either group gives exactly zero bridge current. For a
	// zeroDrop edge starting at zero energy this also means zero
	// voltage. Contract it exactly, avoiding tiny leakage pivots
	// competing with much larger switch and capacitor conductances.
	seen := map[string]int{}
	var visit func(string, int) int
	visit = func(a string, via int) int {
		seen[a] = len(seen) + 1
		low := seen[a]
		for _, e := range graph[a] {
			if e.id == via {
				continue
			}
			if seen[e.to] != 0 {
				low = min(low, seen[e.to])
				continue
			}
			child := visit(e.to, e.id)
			if child > seen[a] && e.zeroDrop {
				parent[e.to] = a
			}
			low = min(low, child)
		}
		return low
	}
	for _, n := range order {
		if seen[n] != 0 {
			continue
		}
		visit(n, 0)
		if n != Ground {
			parent[n] = Ground
		}
	}
}

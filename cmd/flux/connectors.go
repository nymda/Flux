package main

// Each lead belongs to a physical pin on the current sheet. Keep the
// wire index so a colour edit takes effect without restarting the solver.
type connector struct {
	tip    point
	pin    int
	wire   int
	span   *wireSpan
	branch wireSpan
	direct terminal
	volts  float64
}

type wireEnd struct {
	index int
	span  *wireSpan
}

func (a *app) connectLeads() {
	a.leads = nil
	a.nodeWires = nil
	if a.sim.flow == nil {
		return
	}
	ends := map[point][]wireEnd{}
	a.nodeWires = map[point]int{}
	for i, p := range a.Parts {
		if p.Kind != "wire" {
			continue
		}
		spans := a.sim.flow.spans[a.prefix+p.ID]
		for j := range spans {
			s := &spans[j]
			for _, q := range [...]point{s.from, s.to} {
				if len(ends[q]) == 0 {
					a.nodeWires[q] = i
				}
				ends[q] = append(ends[q], wireEnd{i, s})
			}
		}
	}
	counts := a.nodeCounts()
	a.leads = map[string][]connector{}
	for _, p := range a.Parts {
		if p.Kind == "wire" {
			continue
		}
		pins := p.pins()
		var ports []part
		var leads []connector
		for j, q := range pins {
			if counts[q] < 2 {
				continue
			}
			if leads == nil {
				leads = make([]connector, 0, len(pins))
			}
			options := ends[q]
			if len(options) == 0 {
				// Two pins can touch without a wire. The local device or
				// the chip's port alias supplies the voltage in that case.
				ref := terminal{a.prefix + p.ID, j}
				if p.Chip != nil {
					if ports == nil {
						ports = p.Chip.ports()
					}
					ref = terminal{a.prefix + p.ID + "/" + ports[j].ID, 0}
				}
				leads = append(leads, connector{tip: q, pin: j, wire: -1, direct: ref})
				continue
			}
			// Prefer a wire that continues straight out of the symbol.
			// Ties follow schematic order, independent of current direction.
			out := q.sub(p.bodyCenter())
			if p.isPackage() {
				// Even the end pins of a long DIP exit along the short axis.
				if p.Turn%2 == 0 {
					out.Y = 0
				} else {
					out.X = 0
				}
			}
			chosen := options[0]
			for _, opt := range options {
				other := opt.span.from
				if other == q {
					other = opt.span.to
				}
				d := other.sub(q)
				if abs(out.X) > abs(out.Y) && d.X*out.X > 0 || abs(out.Y) > abs(out.X) && d.Y*out.Y > 0 {
					chosen = opt
					break
				}
			}
			lead := connector{tip: q, pin: j, wire: chosen.index}
			if counts[q] == 2 {
				lead.span = chosen.span
			}
			leads = append(leads, lead)
		}
		if leads != nil {
			a.leads[p.ID] = leads
		}
	}
}

// A tapped wire can have different current on each side. Only the
// current entering this pin belongs on the lead.
func (a *app) measureLeads(p part, id string, elapsed float64) {
	s := a.sim
	leads := a.leads[p.ID]
	for j := range leads {
		lead := &leads[j]
		if lead.span != nil {
			continue
		}
		if lead.wire < 0 {
			lead.volts, _ = s.PinVoltage(lead.direct.id, lead.direct.pin)
		}
		var amps float64
		if links := s.flow.links[id]; lead.pin < len(links) {
			amps = links[lead.pin].amps
			if p.Kind == "port" {
				amps = -amps
			}
		} else {
			amps, _ = s.Current(id, lead.pin)
		}
		wasMoving := lead.branch.moving()
		lead.branch.advance(amps, elapsed)
		if wasMoving || lead.branch.moving() {
			a.indicatorsChanged = true
		}
	}
}

func (p part) wireInk() ink {
	value, ok := parseColor(p.WireColor)
	if !ok {
		return mint
	}
	return rgb(value)
}

func (a *app) junctionInk(q point) ink {
	if i, ok := a.nodeWires[q]; ok && !a.dragging {
		return a.Parts[i].wireInk()
	}
	return mint
}

type leadPainter struct {
	app  *app
	pins []connector
}

func (a *app) leadPainter(p part, ghost bool) leadPainter {
	if ghost {
		return leadPainter{}
	}
	return leadPainter{a, a.leads[p.ID]}
}

// All leads are drawn from the wire toward the component body, even
// when the symbol has been rotated, mirrored or drawn with extended pins.
func (l leadPainter) draw(dst *screen, q point, x, y, bx, by, width float32, c ink) {
	for i := range l.pins {
		pin := &l.pins[i]
		if pin.tip != q {
			continue
		}
		a := l.app
		volts := pin.volts
		if pin.wire >= 0 {
			c = a.Parts[pin.wire].wireInk()
			volts = a.readings[pin.wire].volts
		}
		tip := a.screen(q)
		if x == bx {
			bx = float32(tip.X)
		} else {
			by = float32(tip.Y)
		}
		x, y = float32(tip.X), float32(tip.Y)
		width = 2.35
		s := pin.span
		if s == nil {
			s = &pin.branch
		}
		if !a.dragging && s.moving() {
			phase := s.phase
			if pin.span != nil {
				if s.from == q {
					phase = -phase
				} else {
					start := a.screen(s.from)
					phase -= float64(abs(start.X-tip.X) + abs(start.Y-tip.Y))
				}
			}
			wireBands(dst, x, y, bx, by, c, phase, volts)
			return
		}
		break
	}
	segment(dst, x, y, bx, by, width, c)
}

package sim

import "errors"

// HC is one powered logic package. Pin numbers in the logic below follow
// the DIP data sheet (1-based); Stamp and the Circuit API use zero-based pins.
type HC struct {
	Base
	pkg                   *HCPackage
	on                    bool
	in, prev, drive, high uint32
	state, latch          int
}

func NewHC(id, part string, nodes ...string) *HC {
	h := &HC{Base: Base{ID: id, Nodes: nodes}}
	for i := range HCParts {
		if HCParts[i].Part == part {
			h.pkg = &HCParts[i]
			h.expectedPins = len(h.pkg.Pins)
			break
		}
	}
	return h
}

func (h *HC) Validate() error {
	if h.pkg == nil || len(h.Nodes) != len(h.pkg.Pins) {
		return errors.New("invalid 74HC part or pin count")
	}
	return nil
}

func (h *HC) Reset()            { *h = HC{Base: h.Base, pkg: h.pkg} }
func (h *HC) bit(pin int) bool  { return h.in&(1<<pin) != 0 }
func (h *HC) rise(pin int) bool { return h.bit(pin) && h.prev&(1<<pin) == 0 }
func (h *HC) fall(pin int) bool { return !h.bit(pin) && h.prev&(1<<pin) != 0 }
func (h *HC) out(pin int, v bool) {
	if v && h.pkg.openDrain {
		return
	}
	h.drive |= 1 << pin
	if v {
		h.high |= 1 << pin
	}
}
func (h *HC) read(pins ...int) int {
	v := 0
	for i, pin := range pins {
		if h.bit(pin) {
			v |= 1 << i
		}
	}
	return v
}
func (h *HC) write(v int, pins ...int) {
	for i, pin := range pins {
		h.out(pin, v&(1<<i) != 0)
	}
}

func (h *HC) Stamp(s *Stamp) {
	n := len(h.Nodes)
	gnd, vcc := n/2-1, n-1
	s.Conductance(vcc, gnd, 1e-6)
	for i, name := range h.pkg.Pins {
		if i == gnd || i == vcc || name == "NC" {
			continue
		}
		s.Conductance(i, gnd, 1e-9)
		if mask := uint32(1) << (i + 1); h.drive&mask != 0 {
			rail := gnd
			if h.high&mask != 0 {
				rail = vcc
			}
			s.Conductance(i, rail, 1.0/40)
		}
	}
	if h.on {
		h.switches(s)
	}
}

// Analogue switches are reciprocal resistive paths. The selected signal
// is never digitized, clamped or driven by an internal voltage source.
func (h *HC) switches(s *Stamp) {
	link := func(a, b int) { s.Conductance(a-1, b-1, 1.0/70) }
	if h.pkg.Part == "74HC4066" {
		for i, en := range [...]int{13, 5, 6, 12} {
			if h.bit(en) {
				a := [...]int{1, 3, 8, 10}[i]
				link(a, a+1)
			}
		}
		return
	}
	if h.bit(6) {
		return
	}
	switch h.pkg.Part {
	case "74HC4051":
		link(3, [...]int{13, 14, 15, 12, 1, 5, 2, 4}[h.read(11, 10, 9)])
	case "74HC4052":
		i := h.read(10, 9)
		link(13, [...]int{12, 14, 15, 11}[i])
		link(3, [...]int{1, 5, 2, 4}[i])
	case "74HC4053":
		link(14, 12+h.read(11))
		link(15, 2-h.read(10))
		link(4, 5-2*h.read(9))
	}
}

// Sample once per accepted step. All outputs presented to the next solve
// come from the same input snapshot, even for chained registers and feedback.
func (h *HC) Commit(s *Stamp) {
	n := len(h.Nodes)
	gnd := n/2 - 1
	vcc := s.V(n-1, gnd)
	if vcc < 2 {
		h.Reset()
		return
	}
	h.prev = h.in
	lo, hi := .5*vcc, .5*vcc
	if h.pkg.schmitt {
		lo, hi = .3*vcc, .7*vcc
	}
	for i := range h.Nodes {
		v := s.V(i, gnd)
		if v >= hi {
			h.in |= 1 << (i + 1)
		} else if v <= lo {
			h.in &^= 1 << (i + 1)
		}
	}
	if !h.on {
		h.prev = h.in
		h.on = true
	}
	h.drive, h.high = 0, 0
	for _, g := range h.pkg.gates {
		ones := 0
		for _, p := range g.inputs {
			if h.bit(p) {
				ones++
			}
		}
		switch g.op {
		case NAND:
			h.out(g.y, ones != len(g.inputs))
		case AND:
			h.out(g.y, ones == len(g.inputs))
		case OR, Buffer:
			h.out(g.y, ones != 0)
		case NOR, NOT:
			h.out(g.y, ones == 0)
		case XOR:
			h.out(g.y, ones == 1)
		}
	}
	if len(h.pkg.gates) != 0 {
		return
	}
	switch h.pkg.Part {
	case "74HC42":
		h.write(^(1 << h.read(15, 14, 13, 12)), 1, 2, 3, 4, 5, 6, 7, 9, 10, 11)
	case "74HC85":
		a, b := h.read(10, 12, 13, 15), h.read(9, 11, 14, 1)
		eq := a == b && h.bit(3)
		h.out(5, a > b || a == b && !eq && !h.bit(2))
		h.out(6, eq)
		h.out(7, a < b || a == b && !eq && !h.bit(4))
	case "74HC125", "74HC126":
		for _, p := range [...][3]int{{1, 2, 3}, {4, 5, 6}, {10, 9, 8}, {13, 12, 11}} {
			if h.bit(p[0]) == (h.pkg.Part == "74HC126") {
				h.out(p[2], h.bit(p[1]))
			}
		}
	case "74HC138", "74HC238":
		v := 0
		if !h.bit(4) && !h.bit(5) && h.bit(6) {
			v = 1 << h.read(1, 2, 3)
		}
		if h.pkg.Part == "74HC138" {
			v = ^v
		}
		h.write(v, 15, 14, 13, 12, 11, 10, 9, 7)
	case "74HC139":
		a, b := 0, 0
		if !h.bit(1) {
			a = 1 << h.read(2, 3)
		}
		if !h.bit(15) {
			b = 1 << h.read(14, 13)
		}
		h.write(^a, 4, 5, 6, 7)
		h.write(^b, 12, 11, 10, 9)
	case "74HC148":
		code := -1
		if !h.bit(5) {
			for i, p := range [...]int{10, 11, 12, 13, 1, 2, 3, 4} {
				if !h.bit(p) {
					code = i
				}
			}
		}
		h.out(14, code < 0)
		h.out(15, h.bit(5) || code >= 0)
		h.write(^max(0, code), 9, 7, 6)
	case "74HC151", "74HC251":
		if h.bit(7) && h.pkg.Part == "74HC251" {
			return
		}
		v := !h.bit(7) && h.bit([...]int{4, 3, 2, 1, 15, 14, 13, 12}[h.read(11, 10, 9)])
		h.out(5, v)
		h.out(6, !v)
	case "74HC153", "74HC253":
		i := h.read(14, 2)
		if !h.bit(1) || h.pkg.Part == "74HC153" {
			h.out(7, !h.bit(1) && h.bit(6-i))
		}
		if !h.bit(15) || h.pkg.Part == "74HC153" {
			h.out(9, !h.bit(15) && h.bit(10+i))
		}
	case "74HC154":
		v := 0
		if !h.bit(18) && !h.bit(19) {
			v = 1 << h.read(23, 22, 21, 20)
		}
		h.write(^v, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 14, 15, 16, 17)
	case "74HC157", "74HC158", "74HC257", "74HC258":
		if h.bit(15) && (h.pkg.Part == "74HC257" || h.pkg.Part == "74HC258") {
			return
		}
		inv := h.pkg.Part == "74HC158" || h.pkg.Part == "74HC258"
		for _, p := range [...][3]int{{2, 3, 4}, {5, 6, 7}, {11, 10, 9}, {14, 13, 12}} {
			h.out(p[2], inv != (!h.bit(15) && h.bit(p[h.read(1)])))
		}
	case "74HC240", "74HC244":
		for i := range 4 {
			if !h.bit(1) {
				h.out(18-2*i, h.bit(2+2*i) != (h.pkg.Part == "74HC240"))
			}
			if !h.bit(19) {
				h.out(9-2*i, h.bit(11+2*i) != (h.pkg.Part == "74HC240"))
			}
		}
	case "74HC245":
		if !h.bit(19) {
			for i := range 8 {
				a, b := 2+i, 18-i
				if !h.bit(1) {
					a, b = b, a
				}
				h.out(b, h.bit(a))
			}
		}
	case "74HC283":
		a, b := h.read(5, 3, 14, 12), h.read(6, 2, 15, 11)
		h.write(a+b+h.read(7), 4, 1, 13, 10, 9)
	case "74HC540", "74HC541":
		if !h.bit(1) && !h.bit(19) {
			for i := range 8 {
				h.out(18-i, h.bit(2+i) != (h.pkg.Part == "74HC540"))
			}
		}
	case "74HC688":
		h.out(19, h.bit(1) || h.read(2, 4, 6, 8, 11, 13, 15, 17) != h.read(3, 5, 7, 9, 12, 14, 16, 18))
	case "74HC4511":
		if !h.bit(5) {
			h.latch = h.read(7, 1, 2, 6)
		}
		// 4511 function table: open 6 and 9; invalid BCD codes blank.
		digit := [16]int{0x3f, 0x06, 0x5b, 0x4f, 0x66, 0x6d, 0x7c, 0x07, 0x7f, 0x67}[h.latch]
		if !h.bit(3) {
			digit = 0x7f
		} else if !h.bit(4) {
			digit = 0
		}
		h.write(digit, 13, 12, 11, 10, 9, 15, 14)
	default:
		h.sequential()
	}
}

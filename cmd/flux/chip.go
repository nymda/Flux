package main

import (
	"fmt"
	"reflect"
	"slices"
)

const maxPins = 12
const maxDepth = 32

var sides = [...]string{"L", "R", "T", "B"}
var sideNames = [...]string{"Left", "Right", "Top", "Bottom"}
var sideDirections = [...]point{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

// The inspector addresses the visible side. The stored side and number
// identify a terminal permanently, even after rotation or reflection.
func (p part) localSide(index int) string {
	for i, d := range sideDirections {
		if p.orientation().apply(d) == sideDirections[index] {
			return sides[i]
		}
	}
	panic("invalid chip orientation")
}

func newChip() *board {
	b := &board{Title: "Subcircuit"}
	for _, side := range sides[:2] {
		for i := 1; i <= 2; i++ {
			b.addPort(side, i)
		}
	}
	return b
}

func (b board) ports() []part {
	var ports []part
	for i := range b.Parts {
		if b.Parts[i].Kind == "port" {
			ports = append(ports, b.Parts[i])
		}
	}
	return ports
}

func (b board) sideCount(side string) int {
	count := 0
	for i := range b.Parts {
		if p := &b.Parts[i]; p.Kind == "port" && p.Side == side {
			count++
		}
	}
	return count
}

func (p part) pinName() string {
	if p.Text != "" {
		return p.Text
	}
	return fmt.Sprintf("%s%d", p.Side, p.Number)
}

func (b *board) addPort(side string, number int) {
	// Alternate above and below centre. Adding pins never moves existing
	// terminals or their wiring inside the chip.
	offset := 2 * ((number + 1) / 2)
	if number%2 == 1 {
		offset = -offset
	}
	p := part{Kind: "port", Side: side, Number: number}
	d := point{0, 2}
	switch side {
	case "L":
		p.At, p.Turn = point{-11, offset}, 3
	case "R":
		p.At, p.Turn = point{11, offset}, 1
	case "T":
		p.At, d = point{offset * 2, -7}, point{4, 0}
	case "B":
		p.At, p.Turn, d = point{offset * 2, 7}, 2, point{4, 0}
	}
	occupied := map[point]bool{}
	for _, q := range b.Parts {
		occupied[q.At] = true
		for _, pin := range q.pins() {
			occupied[pin] = true
		}
	}
	blocked := func() bool {
		pin := p.pins()[0]
		if occupied[p.At] || occupied[pin] {
			return true
		}
		for _, q := range b.Parts {
			if q.Kind == "wire" && q.touches(pin) {
				return true
			}
			if q.Kind == "port" && abs(q.At.X-p.At.X) < 4 && abs(q.At.Y-p.At.Y) < 2 {
				return true
			}
		}
		return false
	}
	for blocked() {
		p.At = p.At.add(d)
	}
	b.add(p)
}

type pinCounts struct{ left, right, top, bottom int }

func (b *board) pinCounts() (n pinCounts) {
	if b == nil {
		return
	}
	for i := range b.Parts {
		port := &b.Parts[i]
		if port.Kind != "port" {
			continue
		}
		switch port.Side {
		case "L":
			n.left++
		case "R":
			n.right++
		case "T":
			n.top++
		case "B":
			n.bottom++
		}
	}
	return
}

func (n pinCounts) radius() int { return 1 + max(2, n.left, n.right, n.top, n.bottom) }
func (p part) chipRadius() int  { return p.Chip.pinCounts().radius() }

func (p part) chipPins() []point {
	if p.Chip == nil {
		return nil
	}
	count := p.Chip.pinCounts()
	r := count.radius() + 1
	if !p.Chip.WidePins && count.fitsGate(p.Chip.Gate) {
		r = 2
	}
	pins := make([]point, 0, count.left+count.right+count.top+count.bottom)
	for i := range p.Chip.Parts {
		port := &p.Chip.Parts[i]
		if port.Kind != "port" {
			continue
		}
		k := 2*port.Number - 1
		var q point
		switch port.Side {
		case "L":
			q = point{-r, k - count.left}
		case "R":
			q = point{r, k - count.right}
		case "T":
			q = point{k - count.top, -r}
		case "B":
			q = point{k - count.bottom, r}
		}
		pins = append(pins, p.At.add(p.orientation().apply(q)))
	}
	return pins
}

func (a *app) changePins(side string, delta int) {
	p := &a.Parts[a.selected]
	if p.Chip.fixedPins() {
		return
	}
	n := p.Chip.sideCount(side)
	if n+delta < 0 || n+delta > maxPins {
		return
	}
	before := a.clone()
	// A drag or undo may have shared the previous chip with history.
	*p = p.clone()
	old := map[string]point{}
	pins := p.pins()
	for i, port := range p.Chip.ports() {
		old[port.ID] = pins[i]
	}
	if delta > 0 {
		if !a.roomFor(1) {
			return
		}
		p.Chip.addPort(side, n+1)
	} else {
		for i, q := range p.Chip.Parts {
			if q.Kind == "port" && q.Side == side && q.Number == n {
				p.Chip.Parts = slices.Delete(p.Chip.Parts, i, i+1)
				for ch, id := range p.Chip.Channels {
					if id == q.ID {
						p.Chip.Channels[ch] = ""
					}
				}
				break
			}
		}
	}
	moved := map[point]point{}
	pins = p.pins()
	for i, port := range p.Chip.ports() {
		if q, ok := old[port.ID]; ok {
			moved[q] = pins[i]
		}
	}
	for i, w := range a.Parts {
		if w.Kind != "wire" {
			continue
		}
		if q, ok := moved[w.At]; ok {
			a.Parts[i].At = q
		}
		if q, ok := moved[w.End]; ok {
			a.Parts[i].End = q
		}
	}
	a.pinIndex = 0
	a.finishWires(before)
}

// Parent snapshots stay immutable while editing a child. Folding the active
// sheet back into the path makes Save and Run operate on the whole document.
type parentSheet struct {
	board      board
	index      int
	zoom       float64
	pan        point
	undo, redo []historyEntry
	prefix     string
}

func (a *app) document() board {
	b := a.board
	for i := len(a.parents) - 1; i >= 0; i-- {
		level := a.parents[i]
		parent := level.board
		parent.Parts = slices.Clone(parent.Parts)
		child := b
		parent.Parts[level.index].Chip = &child
		b = parent
	}
	return b
}

func (a *app) rootBoard() *board {
	if len(a.parents) > 0 {
		return &a.parents[0].board
	}
	return &a.board
}

func (a *app) enterChip(i int) {
	p := a.Parts[i]
	if p.Chip == nil {
		return
	}
	a.parents = append(a.parents, parentSheet{a.board, i, a.zoom, a.pan, a.undo, a.redo, a.prefix})
	a.prefix += p.ID + "/"
	a.board = p.Chip.clone()
	a.undo, a.redo = nil, nil
	a.fit()
	// Leave enough room to reach every internal terminal of a large chip.
	if a.canvas.w > 0 && a.canvas.h > 112 {
		for _, port := range a.ports() {
			q := port.At
			base := a.grid() / a.zoom
			a.zoom = max(.1, min(a.zoom, float64(a.canvas.w-24)/(2*base*float64(abs(q.X)+2)), float64(a.canvas.h-128)/(2*base*float64(abs(q.Y)+1))))
		}
	}
	a.switchView(-1)
}

func (a *app) leaveChip() {
	n := len(a.parents)
	if n == 0 {
		return
	}
	parent := a.parents[n-1]
	a.parents[n-1] = parentSheet{}
	a.parents = a.parents[:n-1]
	child := a.board
	a.board, a.prefix = parent.board, parent.prefix
	a.zoom, a.pan = parent.zoom, parent.pan
	a.undo, a.redo = parent.undo, parent.redo
	if !reflect.DeepEqual(*a.Parts[parent.index].Chip, child) {
		a.remember(a.clone())
		a.Parts[parent.index].Chip = &child
	}
	a.switchView(parent.index)
}

func (a *app) switchView(selected int) {
	a.packageData = nil
	a.editors, a.focusEditor, a.mcuData = nil, nil, nil
	a.clearTrigger()
	a.nodes = nil
	a.choose("select")
	a.selectOne(selected)
	a.lastClickID = ""
	a.notice = 0
	a.pos, a.filled, a.flatSamples = 0, 0, 0
	a.ensureHistory()
	a.readings = make([]reading, len(a.Parts))
	a.connectLeads()
	if !a.busy && a.sim.Circuit != nil {
		a.measure()
	}
	a.redraw = true
}

func (b board) size() int {
	n := len(b.Parts)
	for _, p := range b.Parts {
		if p.Chip != nil {
			n += p.Chip.size()
		}
	}
	return n
}

func (a *app) roomFor(n int) bool {
	if a.document().size()+n > maxParts {
		a.info("Editor limit reached")
		return false
	}
	return true
}

func (b *board) assignProbe(p part) {
	if !p.isProbe() {
		return
	}
	for i, id := range b.Channels {
		if id == "" {
			b.Channels[i] = p.ID
			return
		}
	}
}

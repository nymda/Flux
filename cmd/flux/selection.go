package main

import (
	"maps"
	"math"
	"slices"
)

// A single selection uses selected. Larger selections also keep a set
// of indices, with selected as the anchor for rotation.
type selection struct {
	group      map[int]bool
	boxing     bool
	origin     point
	base       map[int]bool
	dragEnd    int // 0: whole selection, 1/2: start/end handle of a wire
	toggleOff  bool
	dragSingle bool
	dragDelta  point
}

func (a *app) picked(i int) bool { return i >= 0 && (a.selected == i || a.group[i]) }
func (a *app) selectOne(i int)   { a.selected = i; a.group = nil; a.pinIndex = 0 }

// An empty colour with enabled=true means the selection has mixed colours.
func (a *app) selectionColor() (color string, enabled bool) {
	if a.group == nil {
		if a.selected >= 0 {
			color = a.Parts[a.selected].displayColor()
		}
		return color, color != ""
	}
	for i := range a.group {
		c := a.Parts[i].displayColor()
		if c == "" {
			continue
		}
		if color != "" && color != c {
			return "", true
		}
		color = c
	}
	return color, color != ""
}

func (a *app) pickedSet() map[int]bool {
	if a.group != nil {
		return maps.Clone(a.group)
	}
	set := make(map[int]bool)
	if a.selected >= 0 {
		set[a.selected] = true
	}
	return set
}
func (a *app) selectSet(set map[int]bool, primary int) {
	if !set[primary] {
		primary = -1
		for i := range set {
			primary = max(primary, i)
		}
	}
	a.selectOne(primary)
	if len(set) > 1 {
		a.group = set
	}
}

func bounds(p, q point) rect {
	return rect{min(p.X, q.X), min(p.Y, q.Y), abs(p.X-q.X) + 1, abs(p.Y-q.Y) + 1}
}
func (r rect) intersects(b rect) bool {
	return r.x < b.x+b.w && b.x < r.x+r.w && r.y < b.y+b.h && b.y < r.y+r.h
}

func (p part) halfSize() (float64, float64) {
	if pkg := hcParts[p.Kind]; pkg != nil {
		return 3.08, float64(len(pkg.Pins)/2) + .18
	}
	if p.Kind == sevenSegment {
		return 3.05, 7
	}
	switch p.Kind {
	case "mcu":
		return 4, 4
	case "ground", "power":
		return .85, .72
	case "chip":
		if p.gateKind() != "" {
			return 1.55, 1.55
		}
		r := float64(p.chipRadius())
		return r, r
	case "label", "voltmeter", "ammeter", "nodeMeter", "probe", "nodeVoltmeter", "nodeProbe", "port":
		return p.badgeWidth(), .64
	case "NMOS", "PMOS", "NPN", "PNP", "pot", "thyristor", "triac", "transformer", "relay", "photoresistor", "photodiode":
		return 1.5, 1.6
	}
	if p.hasOutput() {
		return 1.55, 1.55
	}
	return 1.65, 1.1
}

func (a *app) bodyBounds(p part) rect {
	start := a.screen(p.bodyCenter())
	w, h := p.halfSize()
	if p.Turn%2 != 0 && !p.badge() {
		w, h = h, w
	}
	d := point{int(w * a.grid()), int(h * a.grid())}
	return bounds(start.sub(d), start.add(d))
}

func (a *app) overlaps(p part, r rect) bool {
	if p.Kind == "wire" {
		start := a.screen(p.At)
		k := a.screen(p.corner())
		return r.intersects(bounds(start, k)) || r.intersects(bounds(k, a.screen(p.End)))
	}
	return r.intersects(a.bodyBounds(p))
}

func (a *app) boxRect() rect {
	r := a.canvas
	return bounds(a.origin, point{max(r.x, min(r.x+r.w-1, a.mx)), max(r.y, min(r.y+r.h-1, a.my))})
}

func (a *app) updateBox() {
	set := maps.Clone(a.base)
	r := a.boxRect()
	if r.w > 4 || r.h > 4 {
		for i, p := range a.Parts {
			if a.overlaps(p, r) {
				set[i] = true
			}
		}
	}
	a.selectSet(set, -1)
	a.redraw = true
}

// A selected wire exposes both handles, even when they coincide with
// component pins. The wire tool always retains priority for new wiring.
func (a *app) wireHandle() int {
	if a.selected < 0 || a.group != nil || a.tool != "select" {
		return 0
	}
	p := a.Parts[a.selected]
	if p.Kind != "wire" {
		return 0
	}
	for j, q := range [2]point{p.At, p.End} {
		d := a.screen(q).sub(point{a.mx, a.my})
		if math.Hypot(float64(d.X), float64(d.Y)) <= 8 {
			return j + 1
		}
	}
	return 0
}

func (a *app) beginSelect(i int, shift bool, handle int) {
	if i < 0 {
		a.origin = point{a.mx, a.my}
		a.boxing = true
		a.base = make(map[int]bool)
		if shift {
			a.base = a.pickedSet()
		}
		a.updateBox()
		return
	}
	p := a.Parts[i]
	control := p.Kind == "switch" || p.Kind == "button"
	a.toggleOff = shift && a.picked(i)
	// Shift-click adds a control; Shift-drag still moves it independently.
	a.dragSingle = shift && control && !a.picked(i)
	if shift {
		set := a.pickedSet()
		set[i] = true
		a.selectSet(set, i)
	} else if !a.picked(i) {
		a.selectOne(i)
	}
	if !shift && a.group == nil && control {
		a.operate(i)
		return
	}
	a.dragging = true
	a.origin = point{a.mx, a.my}
	a.dragDelta = point{}
	a.dragEnd = handle
	a.before = a.clone()
}

// Apply one rigid grid transform to each selected object. Unselected
// wires follow moved component pins, using the original coordinates so
// adjacent pins cannot accidentally move an endpoint twice.
func (a *app) transform(src board, delta point, o orientation) {
	pivot := src.Parts[a.selected].At
	move := func(q point) point { return o.apply(q.sub(pivot)).add(pivot).add(delta) }
	copy(a.Parts, src.Parts)
	for i, q := range src.Junctions {
		a.Junctions[i] = q
		if a.group != nil && src.crossing(q, a.group) {
			a.Junctions[i] = move(q)
		}
	}
	pins := make(map[point]point)
	for i, p := range src.Parts {
		if !a.picked(i) {
			continue
		}
		dst := &a.Parts[i]
		dst.At = move(p.At)
		dst.orient(o)
		if p.Kind == "wire" {
			dst.End = move(p.End)
		} else {
			original := p.pins()
			for _, q := range original {
				// Flipping a single part can swap two pins in place. Keep
				// the wires at those locations; stretching them across the
				// body would connect both terminals to the same net.
				if o.mirrored && a.group == nil && slices.Contains(original, move(q)) {
					continue
				}
				pins[q] = move(q)
			}
		}
	}
	for i, w := range src.Parts {
		if w.Kind != "wire" || a.picked(i) {
			continue
		}
		if q, ok := pins[w.At]; ok {
			a.Parts[i].At = q
		}
		if q, ok := pins[w.End]; ok {
			a.Parts[i].End = q
		}
	}
}

func (a *app) updateDrag(down bool) {
	if a.canvas.contains(a.mx, a.my) {
		d := point{a.mx, a.my}.sub(a.origin)
		delta := point{int(math.Round(float64(d.X) / a.grid())), int(math.Round(float64(d.Y) / a.grid()))}
		if delta != a.dragDelta {
			if a.dragSingle {
				a.selectOne(a.selected)
			}
			a.dragDelta = delta
			if a.dragEnd != 0 {
				p := a.before.Parts[a.selected]
				p.Turn = 0
				if (p.At.X == p.End.X) == (a.dragEnd == 2) {
					p.Turn = 1
				}
				if a.dragEnd == 1 {
					p.At = p.At.add(delta)
				} else {
					p.End = p.End.add(delta)
				}
				a.Parts[a.selected] = p
			} else {
				a.transform(a.before, delta, orientation{})
			}
		}
	}
	if down {
		return
	}
	a.dragging = false
	if a.dragDelta != (point{}) {
		if p := a.Parts[a.selected]; a.dragEnd != 0 && p.At == p.End {
			copy(a.Parts, a.before.Parts)
		} else {
			a.finishWires(a.before)
		}
	} else if a.toggleOff {
		set := a.pickedSet()
		delete(set, a.selected)
		a.selectSet(set, -1)
	}
	a.before = board{}
}

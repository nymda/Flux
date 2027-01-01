package main

import (
	"cmp"
	"slices"
	"strconv"
)

// When both meter pins land on one straight wire, remove the bypass.
// Only cut an uninterrupted span. A tap inside it would be disconnected.
func (a *app) makeMeterGap(m part) bool {
	pins := m.pins()
	for i, w := range a.Parts {
		if w.Kind != "wire" || !w.touches(pins[0]) || !w.touches(pins[1]) {
			continue
		}
		counts := a.nodeCounts()
		for d := -1; d <= 1; d++ {
			if counts[m.At.add(m.orientation().apply(point{d, 0}))] > 0 {
				a.info("Place the ammeter clear of junctions and other pins")
				return false
			}
		}
		first, last := pins[0], pins[1]
		if (w.At.X > w.End.X || w.At.Y > w.End.Y) != (first.X > last.X || first.Y > last.Y) {
			first, last = last, first
		}
		switch {
		case w.At == first && w.End == last:
			if slices.Contains(a.Channels[:], w.ID) {
				a.info("Remove the wire's scope assignment before replacing it")
				return false
			}
			a.Parts = slices.Delete(a.Parts, i, i+1)
		case w.At == first:
			a.Parts[i].At = last
		case w.End == last:
			a.Parts[i].End = first
		default:
			if !a.roomFor(2) {
				return false
			}
			a.Parts[i].End = first
			w.At = last
			a.add(w)
		}
		break
	}
	return true
}

func (a *app) trackBend() {
	if a.start == nil || a.bendLocked {
		return
	}
	d := point{a.mx, a.my}.sub(a.wireOrigin)
	// Ignore a few pixels of click jitter. Opposite 90 degree sectors
	// select the same first leg, independent of the final endpoint.
	if max(abs(d.X), abs(d.Y)) < 3 {
		return
	}
	a.bendLocked = true
	a.turn = 0
	if abs(d.Y) > abs(d.X) {
		a.turn = 1
	}
}

type interval struct {
	axis, line, lo, hi, index int
}

func span(p part, i int) interval {
	if p.At.Y == p.End.Y {
		return interval{0, p.At.Y, min(p.At.X, p.End.X), max(p.At.X, p.End.X), i}
	}
	return interval{1, p.At.X, min(p.At.Y, p.End.Y), max(p.At.Y, p.End.Y), i}
}

func (s interval) at(n int) point {
	if s.axis == 0 {
		return point{n, s.line}
	}
	return point{s.line, n}
}

// Only wire endpoints and saved junctions can connect perpendicular runs.
// Index them by row and column before merging: an endpoint can be hidden
// by an overlap, and crossing interiors alone must never create a join.
type wireCuts [2]map[int][]int

const bothAxes = 1<<0 | 1<<1

func (cuts wireCuts) along(s interval) []int {
	values := cuts[s.axis][s.line]
	lo, _ := slices.BinarySearch(values, s.lo)
	hi, found := slices.BinarySearch(values, s.hi)
	if found {
		hi++
	}
	return values[lo:hi]
}

func junctionCuts(lines []interval, saved []point) (wireCuts, map[point]uint8) {
	cuts := wireCuts{{}, {}}
	axes := make(map[point]uint8)
	add := func(q point) {
		if _, ok := axes[q]; ok {
			return
		}
		axes[q] = 0
		cuts[0][q.Y] = append(cuts[0][q.Y], q.X)
		cuts[1][q.X] = append(cuts[1][q.X], q.Y)
	}
	for _, s := range lines {
		if s.lo != s.hi {
			add(s.at(s.lo))
			add(s.at(s.hi))
		}
	}
	for _, q := range saved {
		add(q)
	}
	for _, axis := range cuts {
		for _, values := range axis {
			slices.Sort(values)
		}
	}
	for _, s := range lines {
		if s.lo == s.hi {
			continue
		}
		for _, n := range cuts.along(s) {
			axes[s.at(n)] |= 1 << s.axis
		}
	}
	return cuts, axes
}

// Normalize once per edit, never while the pointer is moving. Keep the
// earliest ID in each connected run and remap selection and scope probes.
func (b *board) normalizeWires(selected map[int]bool, primary int) (map[int]bool, int) {
	used := make(map[string]bool, len(b.Parts))
	for _, p := range b.Parts {
		used[p.ID] = true
	}
	next := 0
	appendWire := func(p part, src int) int {
		for {
			next++
			p.ID = "W" + strconv.Itoa(next)
			if !used[p.ID] {
				break
			}
		}
		j := len(b.Parts)
		if selected[src] {
			selected[j] = true
		}
		b.Parts = append(b.Parts, p)
		return j
	}
	var lines []interval
	for i, p := range b.Parts {
		if p.Kind != "wire" {
			continue
		}
		if p.At.X != p.End.X && p.At.Y != p.End.Y {
			k := p.corner()
			p.End = k
			second := part{Kind: "wire", At: k, End: b.Parts[i].End, WireColor: p.WireColor}
			j := appendWire(second, i)
			lines = append(lines, span(second, j))
			b.Parts[i] = p
		}
		lines = append(lines, span(p, i))
	}
	slices.SortFunc(lines, func(a, b interval) int {
		return cmp.Or(cmp.Compare(a.axis, b.axis), cmp.Compare(a.line, b.line), cmp.Compare(a.lo, b.lo))
	})
	cuts, axes := junctionCuts(lines, b.Junctions)
	// Explicit four-way joins in older files become ordinary shared endpoints.
	b.Junctions = nil
	for len(lines) > 0 {
		run := lines[0]
		n := 1
		for n < len(lines) {
			v := lines[n]
			if v.axis != run.axis || v.line != run.line || v.lo > run.hi {
				break
			}
			if v.lo == run.hi && (axes[run.at(v.lo)] == bothAxes || b.Parts[run.index].displayColor() != b.Parts[v.index].displayColor()) {
				break
			}
			run.hi = max(run.hi, v.hi)
			run.index = min(run.index, v.index)
			n++
		}
		if n > 1 {
			dst := &b.Parts[run.index]
			for _, v := range lines[:n] {
				p := &b.Parts[v.index]
				if v.index == run.index {
					continue
				}
				if selected[v.index] {
					selected[run.index] = true
				}
				if primary == v.index {
					primary = run.index
				}
				for ch, id := range b.Channels {
					if id == p.ID {
						b.Channels[ch] = dst.ID
					}
				}
				p.Kind = ""
			}
			lo, hi := run.lo, run.hi
			if dst.At.X > dst.End.X || dst.At.Y > dst.End.Y {
				lo, hi = hi, lo
			}
			if run.axis == 0 {
				dst.At.X, dst.End.X = lo, hi
			} else {
				dst.At.Y, dst.End.Y = lo, hi
			}
		}
		// Split in draw order so the original ID stays at the original start.
		// Already split segments survive unrelated edits with their own IDs.
		p := b.Parts[run.index]
		index := run.index
		positions := cuts.along(run)
		reverse := p.At == run.at(run.hi)
		for i, pos := range positions {
			if reverse {
				pos = positions[len(positions)-1-i]
			}
			q := run.at(pos)
			if pos == run.lo || pos == run.hi || axes[q] != bothAxes {
				continue
			}
			b.Parts[index].End = q
			p.At = q
			index = appendWire(p, run.index)
		}
		lines = lines[n:]
	}
	kept := b.Parts[:0]
	set := map[int]bool{}
	anchor := -1
	for i, p := range b.Parts {
		if p.Kind == "" {
			continue
		}
		if p.Kind == "wire" && p.At == p.End {
			for ch, id := range b.Channels {
				if id == p.ID {
					b.Channels[ch] = ""
				}
			}
			continue
		}
		if selected[i] {
			set[len(kept)] = true
		}
		if primary == i {
			anchor = len(kept)
		}
		kept = append(kept, p)
	}
	b.Parts = kept
	return set, anchor
}

func (b board) crossing(q point, set map[int]bool) bool {
	h, v := false, false
	for i, w := range b.Parts {
		if w.Kind != "wire" || set != nil && !set[i] || w.At == q || w.End == q || !w.touches(q) {
			continue
		}
		if w.At.X == w.End.X {
			v = true
		} else {
			h = true
		}
		if h && v {
			return true
		}
	}
	return false
}

func (a *app) finishWires(before board) {
	set, primary := a.normalizeWires(a.pickedSet(), a.selected)
	if a.document().size() > maxParts {
		a.board = before
		a.selectOne(-1)
		a.info("Editor limit reached")
		return
	}
	// Drawing a branch through a selected wire must not turn its two
	// halves into a group that moves together on the next click.
	if a.tool == "wire" && a.group == nil {
		a.selectOne(primary)
	} else {
		a.selectSet(set, primary)
	}
	a.remember(before)
	a.rebuild()
}

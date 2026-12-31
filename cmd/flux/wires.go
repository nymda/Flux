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

// Normalize once per edit, never while the pointer is moving. Keep the
// earliest ID in each connected run and remap selection and scope probes.
func (b *board) normalizeWires(selected map[int]bool, primary int) (map[int]bool, int) {
	used := make(map[string]bool, len(b.Parts))
	for _, p := range b.Parts {
		used[p.ID] = true
	}
	next := 0
	var lines []interval
	for i, p := range b.Parts {
		if p.Kind != "wire" {
			continue
		}
		if p.At.X != p.End.X && p.At.Y != p.End.Y {
			k := p.corner()
			p.End = k
			second := part{Kind: "wire", At: k, End: b.Parts[i].End, WireColor: p.WireColor}
			for {
				next++
				second.ID = "W" + strconv.Itoa(next)
				if !used[second.ID] {
					break
				}
			}
			j := len(b.Parts)
			if selected[i] {
				selected[j] = true
			}
			b.Parts = append(b.Parts, second)
			lines = append(lines, span(second, j))
			b.Parts[i] = p
		}
		lines = append(lines, span(p, i))
	}
	slices.SortFunc(lines, func(a, b interval) int {
		return cmp.Or(cmp.Compare(a.axis, b.axis), cmp.Compare(a.line, b.line), cmp.Compare(a.lo, b.lo))
	})
	points := b.Junctions
	for len(lines) > 0 {
		run := lines[0]
		n := 1
		for n < len(lines) {
			v := lines[n]
			if v.axis != run.axis || v.line != run.line || v.lo > run.hi {
				break
			}
			if v.lo == run.hi && b.Parts[run.index].displayColor() != b.Parts[v.index].displayColor() {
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
				points = append(points, p.At, p.End)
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
	// Merging away an endpoint must not turn a four-way connection
	// into a plain crossing. T connections still have a real endpoint.
	b.Junctions = nil
	seen := map[point]bool{}
	for _, q := range points {
		if !seen[q] && b.crossing(q, nil) {
			b.Junctions = append(b.Junctions, q)
		}
		seen[q] = true
	}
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
	a.selectSet(set, primary)
	a.remember(before)
	a.rebuild()
}

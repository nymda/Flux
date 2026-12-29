package main

import (
	"fmt"
	"strconv"
)

// Store value copies in local grid coordinates. The clipboard survives
// switching circuits and never holds live simulation or selection state.
func (a *app) copySelection() {
	if a.selected < 0 || a.selected >= len(a.Parts) {
		a.info("Select components or wires to copy")
		return
	}
	if a.group == nil && a.Parts[a.selected].Kind == "port" {
		a.info("Add pins from the parent chip inspector")
		return
	}
	a.clipboard = a.clipboard[:0]
	lo, hi := a.Parts[a.selected].At, a.Parts[a.selected].At
	for i, p := range a.Parts {
		if !a.picked(i) || p.Kind == "port" {
			continue
		}
		if len(a.clipboard) == 0 {
			lo, hi = p.At, p.At
		}
		a.clipboard = append(a.clipboard, p.clone())
		lo, hi = point{min(lo.X, p.At.X), min(lo.Y, p.At.Y)}, point{max(hi.X, p.At.X), max(hi.Y, p.At.Y)}
		for _, q := range p.pins() {
			lo = point{min(lo.X, q.X), min(lo.Y, q.Y)}
			hi = point{max(hi.X, q.X), max(hi.Y, q.Y)}
		}
	}
	center := point{(lo.X + hi.X) / 2, (lo.Y + hi.Y) / 2}
	if len(a.clipboard) == 1 && a.clipboard[0].Kind != "wire" {
		center = a.clipboard[0].At
	}
	a.clipboardJunctions = nil
	if a.group != nil {
		for _, q := range a.Junctions {
			if a.crossing(q, a.group) {
				a.clipboardJunctions = append(a.clipboardJunctions, q.sub(center))
			}
		}
	}
	for i := range a.clipboard {
		p := &a.clipboard[i]
		p.At = p.At.sub(center)
		if p.Kind == "wire" {
			p.End = p.End.sub(center)
		}
	}
	a.info(fmt.Sprintf("Copied %d - Ctrl+V to paste", len(a.clipboard)))
}

func (a *app) startPaste() {
	if len(a.clipboard) == 0 {
		a.info("Select a group and press Ctrl+C first")
		return
	}
	copied := board{Parts: a.clipboard}
	if !a.roomFor(copied.size()) || copied.validateTree(len(a.parents)) != nil {
		a.info("Paste would exceed the editor limit")
		return
	}
	a.notice = 0
	a.choose("paste")
}

func (p *part) orient(o orientation) {
	next := o.after(p.orientation())
	p.Turn, p.Mirrored = next.turn, next.mirrored
	if p.Kind == "wire" {
		p.Turn %= 2
		p.Mirrored = false
	}
}

func (p part) placed(anchor point, o orientation) part {
	p.At = o.apply(p.At).add(anchor)
	p.orient(o)
	if p.Kind == "wire" {
		p.End = o.apply(p.End).add(anchor)
	}
	return p
}

func (a *app) pasteAt(anchor point) {
	if len(a.clipboard) == 0 || len(a.Parts)+len(a.clipboard) > maxParts {
		return
	}
	before := a.clone()
	for _, q := range a.clipboardJunctions {
		a.Junctions = append(a.Junctions, a.orientation.apply(q).add(anchor))
	}
	used := make(map[string]bool, len(a.Parts)+len(a.clipboard))
	for _, p := range a.Parts {
		used[p.ID] = true
	}
	next := make(map[string]int)
	set := make(map[int]bool, len(a.clipboard))
	for _, src := range a.clipboard {
		p := src.clone().placed(anchor, a.orientation)
		prefix := library[p.Kind].prefix
		for {
			next[prefix]++
			p.ID = prefix + strconv.Itoa(next[prefix])
			if !used[p.ID] {
				break
			}
		}
		used[p.ID] = true
		set[len(a.Parts)] = true
		a.Parts = append(a.Parts, p)
		a.assignProbe(p)
	}
	a.selectSet(set, len(a.Parts)-1)
	a.choose("select")
	a.finishWires(before)
}

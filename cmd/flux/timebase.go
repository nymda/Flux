package main

import (
	"fmt"
	"slices"
)

// Each division spans an integer number of solver steps. Changing the
// view never changes DT or the sampling rate.
var timebases = []int{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000}

func (a *app) scopeWindow() int {
	if a.StepsPerDiv == 0 {
		return samples
	}
	return 10 * a.StepsPerDiv
}

func (a *app) ensureHistory() {
	n := max(samples, a.scopeWindow())
	if len(a.history) >= n {
		return
	}
	history := make([]sample, n)
	for i := range a.filled {
		history[i] = a.history[(a.pos+len(a.history)-a.filled+i)%len(a.history)]
	}
	a.history, a.pos = history, a.filled
}

func (a *app) setTimebase(index int) {
	if index < 0 || index >= len(timebases) {
		return
	}
	a.StepsPerDiv = timebases[index]
	if a.StepsPerDiv == samples/10 {
		a.StepsPerDiv = 0
	}
	a.ensureHistory()
	a.redraw = true
}

func (a *app) timeControl(dst *screen, start, y int) {
	index := slices.Index(timebases, a.scopeWindow()/10)
	x := start + scopeTime/2
	frame(dst, rect{start, y - scopeH/2, scopeTime, scopeH}, 6, bg, border)
	a.iconButton(dst, x-57, y, "minus", "Less time per division", false, index > 0, func() { a.setTimebase(index - 1) })
	a.iconButton(dst, x+57, y, "plus", "More time per division", false, index < len(timebases)-1, func() { a.setTimebase(index + 1) })
	c := soft
	if a.action(rect{x - 41, y - 15, 82, 30}, "Reset to "+eng(a.scopeDT()*float64(samples/10), "s")+"/div", func() { a.setTimebase(slices.Index(timebases, samples/10)) }) {
		c = mint
	}
	mid(dst, eng(a.scopeDT()*float64(a.scopeWindow()/10), "s")+"/div", x, y, 13, c)
}

func (a *app) tickLabel(i int) string {
	div := a.scopeDT() * float64(a.scopeWindow()/10)
	unit, scale := "ms", 1e3
	if div < .001 {
		unit, scale = "us", 1e6
	} else if div >= 1 {
		unit, scale = "s", 1
	}
	return fmt.Sprintf("%.0f %s", float64(i-10)*div*scale, unit)
}

// Only the visible time interval determines the voltage scale. The newest
// sample is always at the right edge, even when the buffer is partly full.
func (a *app) visibleHistory() (start, count int) {
	if a.filled == 0 {
		return 0, 0
	}
	count = min(a.filled, a.scopeWindow()+1)
	return (a.pos + len(a.history) - count) % len(a.history), count
}

// For long captures keep the extrema in chronological order within each
// pixel, so a narrow pulse is still visible without drawing every segment.
func (a *app) tracePoints(ch, start, count, width int, emit func(int, float64)) {
	stride := max(1, a.scopeWindow()/width)
	if stride < 10 {
		stride = 1
	}
	for i := 0; i < count; {
		v := a.history[(start+i)%len(a.history)][ch]
		if stride == 1 || i == 0 || i == count-1 {
			emit(i, v)
			i++
			continue
		}
		end := min(i+stride, count-1)
		lo, hi := v, v
		il, ih := i, i
		for j := i + 1; j < end; j++ {
			v = a.history[(start+j)%len(a.history)][ch]
			if v < lo {
				il, lo = j, v
			}
			if v > hi {
				ih, hi = j, v
			}
		}
		if ih < il {
			il, ih, lo, hi = ih, il, hi, lo
		}
		emit(il, lo)
		if ih != il {
			emit(ih, hi)
		}
		i = end
	}
}

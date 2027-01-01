package main

import (
	"fmt"
	"math"
	"strconv"
)

// An arm creates an immutable request. A worker may still hold the previous
// request when the user changes the trigger or switches sheets.
type scopeTrigger struct {
	ch    int
	level float64
	edge  int
}

var edgeNames = [...]string{"Rising", "Falling", "Either"}

func (t scopeTrigger) crossed(before, after float64) bool {
	return (t.edge != 1 && before < t.level && after >= t.level) ||
		(t.edge != 0 && before > t.level && after <= t.level)
}

type scopeTools struct {
	scopePanel           string
	measureCh, triggerCh int
	timing               bool
	level                float64
	edgeMode             int
	armed                *scopeTrigger
	triggered            bool
}

func (a *app) clearTrigger() {
	a.armed = nil
	a.triggered = false
}

func (a *app) armTrigger() {
	if a.armed != nil {
		a.clearTrigger()
		return
	}
	if a.Channels[a.triggerCh] == "" || a.sim.Circuit == nil {
		a.info("Assign a trace to a scope channel before arming")
		return
	}
	a.armed = &scopeTrigger{a.triggerCh, a.level, a.edgeMode}
	a.triggered = false
	a.running = true
	a.notice = 0
}

func (a *app) cursorSample(r rect) (sample, int, bool) {
	if a.collapsed || a.menu || a.unitMenu || a.resizing || !r.contains(a.mx, a.my) || a.Channels == (channels{}) {
		return sample{}, 0, false
	}
	// Use the exact inverse of the plot's time axis, independent of the
	// reduction used to draw long captures. Never read unfilled history.
	age := int(math.Round(float64(r.x+r.w-1-a.mx) * float64(a.scopeWindow()) / float64(r.w-1)))
	if age >= a.filled {
		return sample{}, 0, false
	}
	return a.history[(a.pos+len(a.history)-1-age)%len(a.history)], age, true
}

type scopeStats struct {
	min, max, rms float64
	high, low     float64
}

// Use the last complete cycle at the midpoint of the visible voltage range.
// Interpolate between adjacent samples at the crossing, never screen pixels.
func (a *app) scopeStats(ch int, timing bool) (scopeStats, bool) {
	start, n := a.visibleHistory()
	if n == 0 || a.Channels[ch] == "" {
		return scopeStats{}, false
	}
	at := func(i int) float64 { return a.history[(start+i)%len(a.history)][ch] }
	s := scopeStats{min: at(0), max: at(0)}
	for i := range n {
		v := at(i)
		s.min = min(s.min, v)
		s.max = max(s.max, v)
		s.rms += v * v
	}
	s.rms = math.Sqrt(s.rms / float64(n))
	if !timing || s.max-s.min < 1e-9 {
		return s, true
	}
	level := s.min/2 + s.max/2
	var last, width float64
	edges := 0
	step := a.scopeDT()
	for i := 1; i < n; i++ {
		p, v := at(i-1), at(i)
		if (p < level) == (v < level) {
			continue
		}
		t := (float64(i-1) + (level-p)/(v-p)) * step
		if edges >= 2 {
			s.high, s.low = width, t-last
			if v < level {
				s.high, s.low = s.low, s.high
			}
		}
		width, last = t-last, t
		edges++
	}
	return s, true
}

func (a *app) toolHeight() int {
	if a.scopePanel != "" {
		return scopeH + scopeGap
	}
	return 0
}

func (a *app) scopeButton(dst *screen, x, y, w int, name, tip string, active bool, fn func()) {
	r := rect{x, y - scopeH/2, w, scopeH}
	hot := a.action(r, tip, fn)
	back, line, col := bg, border, soft
	if active {
		back, line, col = blueBg, blue, white
	}
	if hot {
		line, col = mint, mint
	}
	frame(dst, r, 6, back, line)
	mid(dst, name, x+w/2, y, 13, col)
}

func (a *app) nextTrace(ch int) int {
	for i := 1; i <= channelCount; i++ {
		j := (ch + i) % channelCount
		if a.Channels[j] != "" {
			return j
		}
	}
	return ch
}

func (a *app) scopeButtons(dst *screen, b scopeBar) {
	for i, name := range []string{"Measure", "Trigger"} {
		active := a.scopePanel == name
		title := name
		if i == 1 {
			if a.armed != nil {
				title = "Armed"
			} else if a.triggered {
				title = "Triggered"
			}
		}
		a.scopeButton(dst, b.x+(scopeTab+scopeGap)*i, b.center, scopeTab, title, name+" options", active || title != name, func() {
			a.scopePanel = name
			if active {
				a.scopePanel = ""
			}
			a.layoutScope()
		})
	}
	if a.scopePanel == "" {
		return
	}
	y := a.plotBounds().y - 16 - scopeH/2
	x := b.x
	ch := &a.measureCh
	if a.scopePanel == "Trigger" {
		ch = &a.triggerCh
	}
	if a.Channels[*ch] == "" {
		*ch = a.nextTrace(*ch)
	}
	name := fmt.Sprintf("CH %d", *ch+1)
	if a.Channels[*ch] == "" {
		name = "No CH"
	}
	a.scopeButton(dst, x, y, scopeTab, name, "Next assigned channel", false, func() {
		*ch = a.nextTrace(*ch)
		if ch == &a.triggerCh {
			a.clearTrigger()
		}
	})
	circle(dst, x+8, y, 3, traceColors[*ch])
	if a.scopePanel == "Measure" {
		mode := "Voltage"
		if a.timing {
			mode = "Timing"
		}
		a.scopeButton(dst, x+scopeTab+scopeGap, y, scopeTab, mode, "Toggle voltage / timing at 50% of visible range", false, func() { a.timing = !a.timing })
		return
	}
	a.scopeButton(dst, x+scopeTab+scopeGap, y, scopeTab, edgeNames[a.edgeMode], "Change trigger edge", false, func() {
		a.edgeMode = (a.edgeMode + 1) % len(edgeNames)
		a.clearTrigger()
	})
	txt(dst, "Level", x+173, y, 13, soft)
	level := eng(a.level, "V")
	if a.edit == "trigger" {
		level = a.buffer + "|"
	}
	a.scopeButton(dst, x+217, y, 119, "", "Enter trigger voltage", a.edit == "trigger", func() {
		a.edit, a.buffer, a.replace = "trigger", strconv.FormatFloat(a.level, 'g', -1, 64), true
	})
	fitText(dst, level, x+276, y, 14, 108, white)
	action, state := "Arm + run", "Single shot"
	if a.armed != nil {
		action, state = "Disarm", "Waiting for edge"
	} else if a.triggered {
		state = "Triggered"
	}
	txt(dst, state, x+356, y, 13, muted)
	a.scopeButton(dst, b.collapseX+scopeH-113, y, 113, action, "Pause the simulation at the next crossing", a.armed != nil, a.armTrigger)
}

func (a *app) measurementRow(dst *screen, y int) {
	x := a.legendCell(0).x
	w := a.w - right - x - 8
	fill(dst, rect{x, y - 15, w, 31}, panel)
	s, ok := a.scopeStats(a.measureCh, a.timing)
	if !ok {
		txt(dst, "Assign a trace and run to collect samples", x+10, y, 13, muted)
		return
	}
	names := [4]string{"Min", "Max", "P-P", "RMS"}
	values := [4]string{eng(s.min, "V"), eng(s.max, "V"), eng(s.max-s.min, "V"), eng(s.rms, "V")}
	if a.timing {
		period := s.high + s.low
		if period == 0 {
			txt(dst, "Need a full cycle in view at the 50% level", x+10, y, 13, muted)
			return
		}
		names = [4]string{"Freq", "Duty", "High", "Low"}
		values = [4]string{eng(1/period, "Hz"), fmt.Sprintf("%.2f%%", 100*s.high/period), eng(s.high, "s"), eng(s.low, "s")}
	}
	for i, name := range names {
		cx := x + w*(2*i+1)/8
		fitText(dst, name+" "+values[i], cx, y, 13, float64(w/4-6), traceColors[a.measureCh])
	}
}

func (a *app) scopeOverlay(dst *screen, r rect, lo, hi float64, values sample, age int, cursor bool) {
	py := func(v float64) int { return r.y + int(math.Round(float64(r.h-1)*(hi-v)/(hi-lo))) }
	if (a.scopePanel == "Trigger" || a.armed != nil) && a.level >= lo && a.level <= hi {
		y := py(a.level)
		for x := r.x; x < r.x+r.w-6; x += 12 {
			fill(dst, rect{x, y, 6, 1}, gold)
		}
	}
	if !cursor {
		return
	}
	x := r.x + r.w - 1 - int(math.Round(float64(age)*float64(r.w-1)/float64(a.scopeWindow())))
	fill(dst, rect{x, r.y, 1, r.h}, soft)
	for ch, id := range a.Channels {
		if id != "" {
			circle(dst, x, py(values[ch]), 4, traceColors[ch])
			ring(dst, x, py(values[ch]), 5, 1, white)
		}
	}
	cx := max(r.x+44, min(x, r.x+r.w-44))
	y := r.y + r.h + 15
	frame(dst, rect{cx - 46, y - 11, 92, 22}, 5, raised, border)
	fitText(dst, eng(-float64(age)*a.scopeDT(), "s"), cx, y, 13, 84, white)
}

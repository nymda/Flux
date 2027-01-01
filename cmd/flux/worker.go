package main

import (
	"flux/sim"
	"strconv"
	"time"
)

const stepsPerTick = 10
const maxBatch = stepsPerTick * 3
const channelCount = 8

type channels [channelCount]string
type sample [channelCount]float64

// Only one batch can be outstanding. Sending it transfers exclusive access
// to the circuit to the worker; receiving the result gives it back to Update.
// The renderer reads only the last completed measurements.
type batch struct {
	trigger  *scopeTrigger
	net      simulation
	channels channels
	steps    int
}

type result struct {
	timing   solverTiming
	hit      *scopeTrigger
	owner    *sim.Circuit
	channels channels
	data     [maxBatch]sample
	count    int
	err      error
}

// Wall time spent in successful Step calls, excluding sampling, rendering
// and the wait for the UI to collect the result.
type solverTiming struct {
	last, total time.Duration
	steps       int
}

func (b batch) solve() result {
	r := result{owner: b.net.Circuit, channels: b.channels}
	// Compare consecutive accepted samples, including across batch boundaries.
	// Before the first solve there is no valid reference sample.
	t := b.trigger
	valid := t != nil && b.net.Time() > 0
	var prev float64
	if valid {
		prev = b.net.volts(b.channels[t.ch])
	}
	var clock stepClock
	for i := 0; i < b.steps; i++ {
		start := clock.now()
		if r.err = b.net.Step(); r.err != nil {
			break
		}
		r.timing.last = clock.since(start)
		r.timing.total += r.timing.last
		for ch, id := range b.channels {
			if id != "" {
				r.data[i][ch] = b.net.volts(id)
			}
		}
		r.count++
		if t != nil {
			v := r.data[i][t.ch]
			if valid && t.crossed(prev, v) {
				r.hit = t
				break
			}
			prev, valid = v, true
		}
	}
	r.timing.steps = r.count
	return r
}

type worker struct {
	jobs    chan batch
	results chan result
	stopped chan struct{}
}

func newWorker() *worker {
	w := &worker{make(chan batch, 1), make(chan result, 1), make(chan struct{})}
	go func() {
		defer close(w.stopped)
		for job := range w.jobs {
			w.results <- job.solve()
		}
	}()
	return w
}

func (w *worker) close() {
	close(w.jobs)
	<-w.stopped
}

type reading struct {
	segments           [7]uint8
	moving             bool
	volts, amps, power float64
	positive, negative float64
	hasCurrent         bool
	alpha              uint8
}

func (a *app) measure() {
	s := a.sim
	a.seconds = s.Time()
	var elapsed float64
	if s.flow != nil {
		elapsed = s.flow.update(s.Circuit)
	}
	for i, p := range a.Parts {
		r := &a.readings[i]
		before := *r
		id := a.prefix + p.ID
		if p.Kind != "wire" {
			a.measureLeads(p, id, elapsed)
		}
		r.volts = s.volts(id)
		r.amps, r.hasCurrent = s.Current(id, 0)
		r.power, _ = s.Power(id)
		if block := s.outputs[id]; block != nil {
			r.positive = s.volts(block.positive)
			r.negative = s.volts(block.negative)
			out := block.pins[block.outIndex]
			r.amps, r.hasCurrent = out.amps, out.known
			for j, pin := range block.pins {
				r.power += pin.amps * (s.volts(block.ids[j]) - r.negative)
			}
		}
		if p.Kind == "wire" && s.flow != nil {
			moving := false
			spans := s.flow.spans[id]
			if len(spans) > 0 {
				r.amps, r.hasCurrent = spans[0].amps, spans[0].known
			}
			for _, span := range spans {
				moving = moving || span.moving()
			}
			if moving || before.moving {
				a.indicatorsChanged = true
			}
			r.moving = moving
		}
		if p.Kind == "nodeMeter" {
			r.amps = s.nodeFlow(id)
		}
		if (p.isVoltmeter() && before.volts != r.volts) || ((p.Kind == "ammeter" || p.Kind == "nodeMeter") && before.amps != r.amps) {
			a.indicatorsChanged = true
		}
		if p.Kind == "opamp" {
			r.positive, _ = s.PinVoltage(id, 3)
			r.negative, _ = s.PinVoltage(id, 4)
		}
		switch m := s.models[id].(type) {
		case *sim.SevenSegment:
			data := a.measurePackage(p.ID, id, 8, 7)
			for j := range r.segments {
				r.segments[j] = uint8(255*m.Brightness(data.amps[j]) + .5)
			}
			if before.segments != r.segments {
				a.indicatorsChanged = true
			}
			r.amps = -data.amps[7]
		case *sim.HC:
			data := a.measurePackage(p.ID, id, len(m.Nodes), len(m.Nodes)/2-1)
			r.amps = data.amps[len(m.Nodes)-1]
		case *sim.MCU:
			a.measureMCU(p.ID, m)
		case *sim.LED:
			r.alpha = s.ledAlpha(id)
		case *sim.Lamp:
			r.alpha = uint8(255*m.Brightness() + .5)
		case *sim.Relay:
			r.alpha = 0
			if m.Picked() {
				r.alpha = 255
			}
		case *sim.SparkGap:
			r.alpha = 0
			if m.Conducting() {
				r.alpha = 255
			}
		}
		if before.alpha != r.alpha {
			a.indicatorsChanged = true
		}
		if i == a.selected && before != *r {
			a.readingChanged = true
		}
	}
}

func (a *app) scopeIDs() channels {
	ids := a.Channels
	if a.prefix != "" {
		for i, id := range ids {
			if id != "" {
				ids[i] = a.prefix + id
			}
		}
	}
	return ids
}

func (a *app) accept(r result) {
	defer a.syncStep()
	// An edit or reset may have replaced the entire circuit in flight.
	if r.owner != a.sim.Circuit {
		if r.owner != nil {
			r.owner.Close()
		}
		return
	}
	if r.timing.steps > 0 {
		a.timingStats = r.timing
	}
	if r.channels == a.scopeIDs() {
		if r.hit != nil && r.hit == a.armed {
			a.running, a.redraw = false, true
			a.pending, a.manual = 0, 0
			a.armed, a.triggered = nil, true
			a.info("Triggered on CH " + strconv.Itoa(r.hit.ch+1) + " at " + eng(r.owner.Time(), "s") + " - simulation paused")
		}
		size := len(a.history)
		for _, sample := range r.data[:r.count] {
			if a.Channels != (channels{}) {
				if a.flatSamples == 0 || sample != a.history[(a.pos+size-1)%size] {
					a.flatSamples = 1
					a.traceChanged = true
				} else if a.flatSamples < a.scopeWindow()+1 {
					a.flatSamples++
					a.traceChanged = true
				}
			}
			a.history[a.pos] = sample
			a.pos = (a.pos + 1) % size
		}
		a.filled = min(size, a.filled+r.count)
	}
	if r.err != nil || a.fault != nil {
		a.redraw = true
	}
	a.fault = r.err
	if a.fault != nil {
		a.running = false
		a.pending, a.manual = 0, 0
	}
	a.measure()
	a.instrumentsChanged = true
}

func (a *app) collect() {
	if !a.busy {
		return
	}
	select {
	case r := <-a.worker.results:
		a.busy = false
		a.accept(r)
	default:
	}
}

func (a *app) applyInputs(b board, prefix string) {
	for _, p := range b.Parts {
		id := prefix + p.ID
		switch p.Kind {
		case "mcu":
			a.applyMCU(id, p.Program)
		case "chip":
			a.applyInputs(*p.Chip, id+"/")
		case "switch":
			a.sim.models[id].(*sim.Switch).Closed = p.Closed
		case "button":
			a.sim.models[id].(*sim.Button).Pressed = prefix == a.prefix && p.ID == a.held
		case "pot":
			m := a.sim.models[id].(*sim.Potentiometer)
			m.Ohms, m.Position = p.Value, p.Wiper
		case "photoresistor":
			m := a.sim.models[id].(*sim.Photoresistor)
			m.OhmsAt10Lux, m.Lux = p.Value, p.Lux
		case "photodiode":
			m := a.sim.models[id].(*sim.Photodiode)
			m.AmpsAt1000Lux, m.Lux = p.Value, p.Lux
		case "thermistor":
			m := a.sim.models[id].(*sim.Thermistor)
			m.OhmsAt25C, m.Celsius = p.Value, p.Celsius
		case "sparkGap":
			a.sim.models[id].(*sim.SparkGap).BreakdownVolts = p.Value
		case "sine":
			v := a.sim.models[id].(*sim.SineSource)
			v.PeakVolts, v.Hertz = p.Value, p.Frequency
		case "pulse":
			v := a.sim.models[id].(*sim.PulseSource)
			v.HighVolts, v.Hertz = p.Value, p.Frequency
		}
	}
}

// Apply live inputs only while the UI owns the circuit.
func (a *app) submit(n int) {
	if a.inputsChanged {
		a.applyInputs(a.document(), "")
		a.inputsChanged = false
	}
	job := batch{net: a.sim, channels: a.scopeIDs(), steps: n, trigger: a.armed}
	if a.triggered {
		a.triggered = false
		a.redraw = true
	}
	if a.worker == nil {
		// Deterministic startup and headless editor tests.
		a.accept(job.solve())
		return
	}
	a.busy = true
	a.worker.jobs <- job
}

func (a *app) schedule() {
	if a.sim.Circuit == nil || a.dragging {
		return
	}
	if a.running {
		// Bound catch-up work. If a large net cannot keep pace, simulated
		// time runs slower; the solver still visits every DT interval.
		a.pending = min(maxBatch, a.pending+stepsPerTick)
	} else {
		a.pending = 0
	}
	if a.busy {
		return
	}
	if a.manual > 0 {
		a.manual--
		a.submit(1)
	} else if a.pending > 0 {
		a.submit(a.pending)
		a.pending = 0
	}
}

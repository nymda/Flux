package main

import "flux/sim"

const stepsPerTick = 10
const maxBatch = stepsPerTick * 3
const channelCount = 8

type channels [channelCount]string
type sample [channelCount]float64

// Only one batch can be outstanding. Sending it transfers exclusive access
// to the circuit to the worker; receiving the result gives it back to Update.
// The renderer reads only the last completed measurements.
type batch struct {
	net      simulation
	channels channels
	steps    int
}

type result struct {
	owner    *sim.Circuit
	channels channels
	data     [maxBatch]sample
	count    int
	err      error
}

func (b batch) solve() result {
	r := result{owner: b.net.Circuit, channels: b.channels}
	for i := 0; i < b.steps; i++ {
		if r.err = b.net.Step(); r.err != nil {
			break
		}
		for ch, id := range b.channels {
			if id != "" {
				r.data[i][ch] = b.net.volts(id)
			}
		}
		r.count++
	}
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
	volts, amps, power float64
	positive, negative float64
	hasCurrent         bool
	alpha              uint8
}

func (a *app) measure() {
	s := a.sim
	a.seconds = s.Time()
	for i, p := range a.Parts {
		r := &a.readings[i]
		before := *r
		id := a.prefix + p.ID
		r.volts = s.volts(id)
		r.amps, r.hasCurrent = s.Current(id, 0)
		r.power, _ = s.Power(id)
		if p.Kind == "ammeter" {
			r.amps = s.nodeFlow(id)
		}
		if (p.Kind == "voltmeter" && before.volts != r.volts) || (p.Kind == "ammeter" && before.amps != r.amps) {
			a.indicatorsChanged = true
		}
		if p.Kind == "opamp" {
			r.positive, _ = s.PinVoltage(id, 3)
			r.negative, _ = s.PinVoltage(id, 4)
		}
		if p.Kind == "LED" {
			alpha := s.ledAlpha(id)
			if alpha != r.alpha {
				a.indicatorsChanged = true
			}
			r.alpha = alpha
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
	// An edit or reset may have replaced the entire circuit in flight.
	if r.owner != a.sim.Circuit {
		return
	}
	if r.channels == a.scopeIDs() {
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
		case "chip":
			a.applyInputs(*p.Chip, id+"/")
		case "switch":
			a.sim.models[id].(*sim.Switch).Closed = p.Closed
		case "button":
			a.sim.models[id].(*sim.Button).Pressed = prefix == a.prefix && p.ID == a.held
		case "pot":
			m := a.sim.models[id].(*sim.Potentiometer)
			m.Ohms, m.Position = p.Value, p.Wiper
		case "sine":
			v := a.sim.models[id].(*sim.SineSource)
			v.PeakVolts, v.Hertz = p.Value, p.Frequency
		}
	}
}

// Apply live inputs only while the UI owns the circuit.
func (a *app) submit(n int) {
	if a.inputsChanged {
		a.applyInputs(a.document(), "")
		a.inputsChanged = false
	}
	job := batch{a.sim, a.scopeIDs(), n}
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

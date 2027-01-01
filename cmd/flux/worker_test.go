package main

import (
	"math"
	"sync"
	"testing"
	"time"

	"flux/sim"
)

func receive(t *testing.T, a *app) {
	t.Helper()
	select {
	case r := <-a.worker.results:
		a.busy = false
		a.accept(r)
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not deliver a result")
	}
}

func TestSolverTiming(t *testing.T) {
	a := &app{worker: newWorker()}
	defer a.worker.close()
	a.open(example(10))
	a.schedule()
	if a.timingStats != (solverTiming{}) {
		t.Fatal("timing before first step")
	}
	a.once()
	receive(t, a)
	single := a.timingStats
	if single.steps != 1 || single.last <= 0 || single.last != single.total {
		t.Fatal("manual step", single)
	}
	a.toggle()
	a.schedule()
	receive(t, a)
	got := a.timingStats
	if got.steps != stepsPerTick || got.last <= 0 || got.total <= got.last {
		t.Fatal("batch timing", got)
	}
	a.toggle()
	a.schedule()
	if a.timingStats != got {
		t.Fatal("pause lost timing")
	}
	a.submit(maxBatch)
	a.restart()
	receive(t, a)
	if a.timingStats != (solverTiming{}) {
		t.Fatal("stale worker timing after reset")
	}
	if tickShare(tickBudget/2) != "50.00%" || tickShare(2*tickBudget) != "200.00%" || tickShare(time.Microsecond) != "<0.01%" {
		t.Fatal("incorrect tick percentages")
	}
}

func TestWorkerMatchesSequentialSteps(t *testing.T) {
	a := &app{worker: newWorker()}
	defer a.worker.close()
	a.open(example(0))
	a.Channels = channels{"V1", "C1", "S1", "D1", "R1", "R2", "W1", "W2"}
	ref, err := a.board.build()
	if err != nil {
		t.Fatal(err)
	}
	a.toggle()
	for j := range 205 {
		if j == 85 || j == 120 {
			a.operate(a.index("S1"))
			ref.models["S1"].(*sim.Switch).Closed = a.Parts[a.index("S1")].Closed
		}
		a.schedule()
		receive(t, a)
		for k := range stepsPerTick {
			if err = ref.Step(); err != nil {
				t.Fatal(err)
			}
			for ch, id := range a.Channels {
				want := ref.volts(id)
				got := a.history[j*stepsPerTick+k][ch]
				if math.Abs(want-got) > 1e-10 {
					t.Fatalf("sample %d, channel %d: got %g want %g", j*stepsPerTick+k, ch, got, want)
				}
			}
		}
	}
	if a.seconds != ref.Time() || a.fault != nil {
		t.Fatalf("worker time=%g want=%g: %v", a.seconds, ref.Time(), a.fault)
	}
	before := a.filled
	a.once()
	receive(t, a)
	a.schedule()
	if a.busy || a.filled != before+1 {
		t.Fatal("manual step did not stop after exactly one sample")
	}
}

func TestEditDuringSlowStep(t *testing.T) {
	a := &app{worker: newWorker()}
	defer a.worker.close()
	b := example(0)
	// Use a programmable voltage source to block a trial solve.
	b.Parts[b.index("V1")].Kind = kindDCSource
	a.open(b)
	entered, resume := make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	release := func() { unblock.Do(func() { close(resume) }) }
	defer release()
	var first sync.Once
	a.sim.models["V1"].(*sim.VoltageSource).Waveform = func(float64) float64 {
		first.Do(func() { close(entered); <-resume })
		return 5
	}
	a.toggle()
	a.schedule()
	<-entered
	// No calls below may wait for the blocked model or read its trial data.
	for range 100 {
		a.collect()
		a.schedule()
	}
	if a.pending != maxBatch || a.seconds != 0 {
		t.Fatal("unbounded queue or partial result")
	}
	a.operate(a.index("S1"))
	a.open(example(1))
	a.once()
	release()
	receive(t, a)
	if a.seconds != 0 || a.filled != 0 {
		t.Fatal("old batch applied after circuit replacement")
	}
	a.schedule()
	receive(t, a)
	if a.seconds != dt || a.filled != 1 {
		t.Fatal("replacement circuit lost manual step")
	}
}

func TestLEDAlphaAndScope(t *testing.T) {
	a := &app{}
	a.open(loadedRC())
	a.once()
	if a.readings[a.index("D1")].alpha != 0 {
		t.Fatal("LED lit under leakage")
	}
	for range 60 {
		a.submit(10)
	}
	r := a.readings[a.index("D1")]
	want := uint8(math.Round(255 * r.amps / 0.01))
	if r.alpha == 0 || r.alpha == 255 || r.alpha != want {
		t.Fatalf("%g A displayed at opacity %d; want %d", r.amps, r.alpha, want)
	}
}

package main

import (
	"flux/sim"
	"math"
	"testing"
)

func TestScopeBarAlignment(t *testing.T) {
	a := &app{}
	for width := 1120; width <= 2000; width++ {
		a.Layout(width, 840)
		b := a.scopeBar()
		first, last := a.legendCell(0), a.legendCell(7)
		if first.h != scopeH || first.y+last.y+scopeH != 2*b.center ||
			first.x != b.x+2*(scopeTab+scopeGap) || last.x+last.w+scopeGap != b.timeX ||
			b.timeX+scopeTime+scopeGap != b.collapseX || b.collapseX+scopeH > width-right {
			t.Fatalf("misaligned toolbar at width %d: %+v", width, b)
		}
		for i := 1; i < channelCount; i++ {
			r, p := a.legendCell(i), a.legendCell(i-1)
			if i == b.cols {
				if r.x != first.x || r.y != p.y+p.h+scopeGap {
					t.Fatal("row spacing", width)
				}
			} else if r.x != p.x+p.w+scopeGap || r.y != p.y {
				t.Fatal("cell spacing", width)
			}
		}
	}
}

func TestScopeLegendHover(t *testing.T) {
	a := newApp()
	a.Channels = channels{"V1", "R1", "C1", "W1", "W2", "W3", "W4", "W5"}
	for _, width := range []int{1120, 1360, 1478, 1920} {
		a.Layout(width, 840)
		first := a.legendCell(0)
		for i := range a.Channels {
			r := a.legendCell(i)
			if r.w != first.w || r.h != first.h || r.x < left+165 || r.x+r.w > width-right-202 || r.y+r.h >= a.plotBounds().y {
				t.Fatalf("width %d, cell %d: %+v", width, i, r)
			}
			if a.legendAt(r.x, r.y) != i || a.legendAt(r.x+r.w-1, r.y+r.h-1) != i || a.legendAt(r.x+r.w, r.y) != -1 {
				t.Fatal("hover bounds", width, i)
			}
		}
	}
	a.Channels[0] = ""
	r := a.legendCell(0)
	if a.legendAt(r.x, r.y) != -1 {
		t.Fatal("empty channel highlighted")
	}
	r = a.legendCell(1)
	a.toggleScope()
	if a.legendAt(r.x, r.y) != -1 {
		t.Fatal("collapsed channel highlighted")
	}
}

func TestScopeTriggerStopsCircuit(t *testing.T) {
	for _, tc := range []struct{ edge, step int }{{0, 7}, {1, 11}, {2, 7}} {
		a := &app{worker: newWorker()}
		defer a.worker.close()
		b := example(0)
		b.Parts[b.index("V1")].Kind = kindDCSource
		b.Channels = channels{"C1", "V1"}
		a.open(b)
		a.sim.models["V1"].(*sim.VoltageSource).Waveform = func(t float64) float64 {
			i := int(math.Round(t / dt))
			if i >= 7 && i < 11 {
				return 5
			}
			return 0
		}
		a.triggerCh, a.edgeMode = 1, tc.edge
		a.collapsed = true
		a.armTrigger()
		a.schedule()
		a.pending = maxBatch
		receive(t, a)
		if tc.step == 11 {
			if !a.running || a.filled != 10 {
				t.Fatal("premature trigger")
			}
			a.schedule()
			receive(t, a)
		}
		a.schedule()
		if a.running || a.busy || a.armed != nil || !a.triggered || a.pending != 0 || a.filled != tc.step || a.seconds != dt*float64(tc.step) || a.sim.Time() != a.seconds {
			t.Fatalf("edge %d: stopped at %g with %d samples", tc.edge, a.seconds, a.filled)
		}
		if a.history[a.pos-1][0] != a.sim.volts("C1") {
			t.Fatal("circuit advanced past capture")
		}
		a.toggle()
		a.schedule()
		receive(t, a)
		if a.triggered || !a.running || a.filled != tc.step+stepsPerTick {
			t.Fatal("resume")
		}
	}
}

func TestScopeThresholdAndCancel(t *testing.T) {
	a := newApp()
	a.edit, a.buffer = "trigger", "-125mV"
	if !a.commitEdit() || a.level != -.125 {
		t.Fatal(a.level)
	}
	for _, bad := range []string{"NaN", "Inf", "no", ""} {
		a.edit, a.buffer = "trigger", bad
		if a.commitEdit() || a.level != -.125 {
			t.Fatal(bad)
		}
	}
	a.armTrigger()
	old := a.armed
	if old == nil || !old.crossed(-1, -.125) || old.crossed(-.125, 0) {
		t.Fatal("crossing at level")
	}
	a.armTrigger()
	a.armTrigger()
	a.accept(result{owner: a.sim.Circuit, channels: a.scopeIDs(), hit: old})
	if !a.running || a.armed == nil || a.triggered {
		t.Fatal("stale trigger")
	}
	a.restart()
	if a.armed != nil {
		t.Fatal("restart retained trigger")
	}
}

func TestScopeCursorAndMeasurements(t *testing.T) {
	a := &app{}
	a.Layout(1120, 720)
	a.StepsPerDiv = 1
	a.ensureHistory()
	a.pos, a.filled = 3, samples
	for i := range 11 {
		for ch := range channelCount {
			a.Channels[ch] = "V"
			v := -2.
			if i%4 == 1 {
				v = 2
			}
			a.history[(samples+a.pos-11+i)%samples][ch] = v + float64(ch)
		}
	}
	r := a.plotBounds()
	a.mx, a.my = r.x+(r.w-1)/2, r.y
	vals, age, ok := a.cursorSample(r)
	if !ok || age != 5 || vals[0] != 2 || vals[7] != 9 {
		t.Fatal(vals, age)
	}
	s, ok := a.scopeStats(0, true)
	if !ok || s.min != -2 || s.max != 2 || s.rms != 2 || math.Abs(s.high-dt) > 1e-12 || math.Abs(s.low-3*dt) > 1e-12 {
		t.Fatal(s)
	}
	a.filled = 2
	if _, _, ok = a.cursorSample(r); ok {
		t.Fatal("read before first sample")
	}
	a.mx = r.x + r.w - 1
	if vals, age, ok = a.cursorSample(r); !ok || age != 0 || vals[0] != -2 {
		t.Fatal("newest sample")
	}
	if s, _ = a.scopeStats(0, true); s.high+s.low != 0 {
		t.Fatal("invented cycle")
	}
}

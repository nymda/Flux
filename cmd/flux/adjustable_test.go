package main

import (
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"flux/sim"
)

func TestLivePulse(t *testing.T) {
	b, err := decodeCircuit(strings.NewReader(`{"Parts":[{"ID":"V1","Kind":"pulse","Value":5}]}`), "")
	if err != nil || b.Parts[0].Frequency != 50 {
		t.Fatal("legacy pulse frequency", err)
	}
	a := &app{}
	a.open(b)
	a.selectOne(0)
	c := a.sim.Circuit
	for step := 25; step <= 2500; step += 25 {
		a.submit(25)
		if a.fault != nil || (a.readings[0].volts == 5) != (step%2000 < 1000) {
			t.Fatal("default pulse timing", step, a.readings[0], a.fault)
		}
	}
	// One quarter cycle has elapsed. At 1 kHz the next edge is 25 steps away.
	for _, invalid := range []string{"0", "-1", "50kHz"} {
		a.edit, a.buffer = "frequency", invalid
		if a.commitEdit() {
			t.Fatal("accepted", invalid)
		}
	}
	a.edit, a.buffer = "frequency", "1kHz"
	if !a.commitEdit() {
		t.Fatal(a.message)
	}
	a.submit(24)
	if a.sim.Circuit != c || a.filled != 2524 || a.readings[0].volts != 5 {
		t.Fatal("lost phase or history")
	}
	a.once()
	if a.readings[0].volts != 0 {
		t.Fatal("missed falling edge")
	}
	path := filepath.Join(t.TempDir(), "pulse.flx")
	if err := a.saveTo(path); err != nil {
		t.Fatal(err)
	}
	saved, err := loadFrom(path)
	if err != nil || saved.Parts[0].Frequency != 1000 || saved.Parts[0].FrequencyUnit != "kHz" {
		t.Fatal("pulse frequency round trip", err)
	}
}

func TestLiveDivider(t *testing.T) {
	a := &app{worker: newWorker()}
	defer a.worker.close()
	a.Layout(1120, 720)
	a.open(example(6))
	c := a.sim.Circuit
	a.submit(10)
	// Change settings while the worker still owns the previous batch.
	undo := len(a.undo)
	r := a.sliderTrack()
	for _, x := range []int{r.x - 10, r.x + r.w + 10, r.x + r.w/2} {
		a.moveSlider(x)
	}
	if len(a.undo) != undo+1 || a.Parts[a.selected].Wiper != .5 {
		t.Fatal("slider gesture")
	}
	a.edit, a.buffer = "value", "2kOhm"
	if !a.commitEdit() {
		t.Fatal(a.message)
	}
	a.selectOne(a.index("V1"))
	for _, bad := range []string{"0 Hz", "-200", "50kHz", "NaN", "Inf"} {
		a.edit, a.buffer = "frequency", bad
		if a.commitEdit() {
			t.Fatal("accepted", bad)
		}
	}
	a.edit, a.buffer = "frequency", "1.5kHz"
	if !a.commitEdit() {
		t.Fatal(a.message)
	}
	receive(t, a)
	a.submit(1)
	receive(t, a)
	if c != a.sim.Circuit || a.filled != 11 || a.seconds != 11*dt || a.fault != nil {
		t.Fatal("live edit reset the simulation", a.fault)
	}
	src := a.sim.models["V1"].(*sim.SineSource)
	pot := a.sim.models["RV1"].(*sim.Potentiometer)
	if src.Hertz != 1500 || pot.Ohms != 2000 || pot.Position != .5 {
		t.Fatal("wrong live parameters")
	}
	vin := 5 * math.Sin(2*math.Pi*dt*(10*100+1500))
	want := vin * .5 * 10000 / (10000 + 500 + .01)
	if math.Abs(a.history[10][0]-vin) > 1e-12 || math.Abs(a.history[10][1]-want) > 1e-12 {
		t.Fatalf("changed phase or wiper voltage: %v", a.history[10])
	}
	a.setTimebase(len(timebases) - 1)
	file := filepath.Join(t.TempDir(), "divider.flx")
	if err := a.saveTo(file); err != nil {
		t.Fatal(err)
	}
	b, err := loadFrom(file)
	if err != nil || b.StepsPerDiv != 10000 || !reflect.DeepEqual(b.Parts, a.Parts) {
		t.Fatal("divider round trip", err)
	}
	a.restore(false)
	a.restore(false)
	a.restore(false)
	if a.Parts[a.index("RV1")].Wiper != .35 {
		t.Fatal("drag undo")
	}
}

func TestScopeTimebase(t *testing.T) {
	a := newApp()
	clock := a.seconds
	if a.tickLabel(0) != "-50 ms" {
		t.Fatal("default scale")
	}
	before := slices.Clone(a.history)
	pos := a.pos
	a.setTimebase(0)
	start, n := a.visibleHistory()
	if n != 11 || a.tickLabel(0) != "-100 us" || a.history[start] != before[(pos+samples-11)%samples] {
		t.Fatal("short timebase lost recent history")
	}
	a.setTimebase(len(timebases) - 1)
	start, n = a.visibleHistory()
	if n != samples || start != 0 || a.seconds != clock || a.tickLabel(0) != "-1000 ms" {
		t.Fatal("expanded window")
	}
	for i := range n {
		if a.history[i] != before[(pos+i)%samples] {
			t.Fatalf("history changed at %d", i)
		}
	}
	a.toggleScope()
	a.submit(1)
	if a.filled != samples+1 || a.fault != nil {
		t.Fatal("hidden capture")
	}
	// Both polarities of a pulse shorter than a pixel must survive.
	clear(a.history)
	a.history[2][0], a.history[3][0] = 10, -10
	var peaks []float64
	prev := -1
	a.tracePoints(0, 0, a.filled, 700, func(i int, v float64) {
		if i <= prev {
			t.Fatal("trace out of order")
		}
		prev = i
		if v != 0 {
			peaks = append(peaks, v)
		}
	})
	if !slices.Equal(peaks, []float64{10, -10}) || prev != a.filled-1 {
		t.Fatal("missing peaks or latest point")
	}
	for _, doc := range []string{
		`{"Parts":[],"StepsPerDiv":999999999}`,
		`{"Parts":[{"ID":"RV1","Kind":"pot","Value":100,"Wiper":1.1}]}`,
		`{"Parts":[{"ID":"V1","Kind":"sine","Value":5,"Frequency":50000}]}`,
	} {
		if _, err := decodeCircuit(strings.NewReader(doc), ""); err == nil {
			t.Fatal("accepted invalid file", doc)
		}
	}
}

func TestMirrorGeometry(t *testing.T) {
	x, y := orientation{mirrored: true}, orientation{turn: 2, mirrored: true}
	for kind := range library {
		for turn := range 4 {
			for _, flip := range []bool{false, true} {
				p := part{Kind: kind, Turn: turn, Mirrored: flip, At: point{3, -4}, End: point{2, 1}}
				for _, op := range []orientation{x, y} {
					got := p.placed(point{}, op)
					for i, pin := range p.pins() {
						want := point{pin.X, -pin.Y}
						if op == y {
							want = point{-pin.X, pin.Y}
						}
						if got.pins()[i] != want {
							t.Fatalf("%s turn %d pin %d: %v want %v", kind, turn, i, got.pins()[i], want)
						}
					}
					if kind == "wire" && got.corner() != op.apply(p.corner()) {
						t.Fatal("wire bend moved")
					}
				}
			}
		}
	}
	a := &app{}
	a.Layout(1360, 840)
	a.open(blank())
	a.choose("sine")
	a.reorient(x)
	atGrid(a, point{-5, 0})
	a.canvasClick(false)
	if a.sim.autoRef != "V1" || a.Parts[0].Frequency != 50 || a.Parts[0].pins()[0] != (point{-5, 2}) {
		t.Fatal("sine placement")
	}
	a.choose("pot")
	a.reorient(y)
	atGrid(a, point{})
	a.canvasClick(false)
	if p := a.Parts[1]; p.Wiper != .5 || p.Value != 1e4 || p.pins()[0] != (point{2, 0}) {
		t.Fatal("pot placement")
	}
	a.add(part{Kind: "wire", At: point{0, 2}, End: point{0, 5}})
	a.reorient(x)
	if a.Parts[2].At != (point{0, -2}) || a.Parts[2].At != a.Parts[1].pins()[1] {
		t.Fatal("attached wiper wire")
	}
	a.restore(false)
	if a.Parts[2].At != (point{0, 2}) {
		t.Fatal("mirror undo")
	}
}

func TestMirrorGroupAndPaste(t *testing.T) {
	a := &app{}
	a.open(example(6))
	group := map[int]bool{}
	for i := range a.Parts {
		group[i] = true
	}
	a.selectSet(group, a.index("RV1"))
	a.reorient(orientation{mirrored: true})
	a.copySelection()
	a.open(blank())
	a.startPaste()
	a.rotate()
	a.reorient(orientation{turn: 2, mirrored: true})
	a.pasteAt(point{7, 1})
	for range 25 {
		a.submit(10)
	}
	if a.fault != nil || math.Abs(a.sim.volts("RV1")-5*.65*10000/(10000+2275+.01)) > 1e-10 {
		t.Fatal("mirroring changed the divider", a.fault)
	}
}

func TestMirrorConnectedSource(t *testing.T) {
	a := &app{}
	a.open(example(6))
	a.selectOne(a.index("V1"))
	original := a.clone()
	a.reorient(orientation{mirrored: true})
	if !reflect.DeepEqual(a.Parts[1:], original.Parts[1:]) {
		t.Fatal("wire endpoints moved with swapped pins")
	}
	a.once()
	if a.fault != nil || a.sim.volts("RV1") >= 0 {
		t.Fatal("expected reversed polarity", a.fault)
	}
}

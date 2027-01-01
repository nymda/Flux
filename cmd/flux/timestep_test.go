package main

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"flux/sim"
)

func TestFrequencyClamp(t *testing.T) {
	for _, kind := range []string{"sine", "pulse"} {
		b := blank()
		b.add(part{Kind: kind, Value: 5})
		a := &app{}
		a.open(b)
		a.selectOne(0)
		a.secondUnitMenu = true
		a.changeUnit("kHz")
		p := &a.Parts[0]
		if p.Frequency != 49999 || p.FrequencyUnit != "kHz" || eng(p.Frequency, "Hz") != "49.999 kHz" {
			t.Fatal(*p)
		}
		a.edit, a.buffer = "frequency", "50khz"
		if !a.commitEdit() || p.Frequency != 49999 || p.FrequencyUnit != "kHz" {
			t.Fatal(*p)
		}
		a.edit, a.buffer = "frequency", "900000 Hz"
		if !a.commitEdit() || p.Frequency != 49999 || p.FrequencyUnit != "Hz" {
			t.Fatal(*p)
		}
		a.setStep(0)
		a.edit, a.buffer = "frequency", "50kHz"
		if !a.commitEdit() || p.Frequency != 50000 {
			t.Fatal(*p)
		}
		a.submit(1)
		if a.fault != nil {
			t.Fatal(a.fault)
		}
		a.setStep(len(stepChoices) - 1)
		if a.sim.DT() != 5e-6 || p.Frequency != 50000 {
			t.Fatal(a.sim.DT(), *p)
		}
	}
}

func TestLiveStep(t *testing.T) {
	a := &app{worker: newWorker()}
	defer a.worker.close()
	a.Layout(1120, 720)
	a.open(example(6))
	c := a.sim.Circuit
	a.running = true
	a.submit(10)
	r := a.stepTrack()
	a.moveStep(r.x + r.w)
	if !a.busy || a.sim.DT() != dt {
		t.Fatal("changed a busy circuit")
	}
	receive(t, a)
	if c != a.sim.Circuit || !a.running || a.seconds != 10*dt || a.filled != 0 || a.sim.DT() != .001 {
		t.Fatal(a.seconds, a.filled, a.sim.DT())
	}
	a.submit(1)
	receive(t, a)
	want := 5 * math.Sin(2*math.Pi*100*.0011)
	if a.filled != 1 || math.Abs(a.seconds-.0011) > 1e-14 || math.Abs(a.history[0][0]-want) > 1e-10 {
		t.Fatal(a.seconds, a.history[0])
	}
	a.setTimebase(0)
	if a.tickLabel(0) != "-10 ms" {
		t.Fatal(a.tickLabel(0))
	}
	a.moveStep(r.x)
	if a.tickLabel(0) != "-10 us" || a.filled != 0 {
		t.Fatal(a.tickLabel(0))
	}
}

func TestNestedStep(t *testing.T) {
	child := blank()
	child.add(part{Kind: "sine", Value: 5, Frequency: 100000})
	root := blank()
	root.StepUS = 2
	root.add(part{Kind: "chip", Chip: &child})
	a := &app{}
	a.open(root)
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	a.enterChip(0)
	a.setStep(9)
	if a.sim.DT() != 2e-6 {
		t.Fatal("ignored nested source")
	}
	a.setStep(0)
	a.selectOne(0)
	a.edit, a.buffer = "frequency", "800kHz"
	if !a.commitEdit() || a.Parts[0].Frequency != 499999 {
		t.Fatal(a.message)
	}
	path := filepath.Join(t.TempDir(), "fast.flx")
	if err := a.saveTo(path); err != nil {
		t.Fatal(err)
	}
	b, err := loadFrom(path)
	if err != nil || b.StepUS != 1 || b.Parts[0].Chip.Parts[0].Frequency != 499999 {
		t.Fatal(b, err)
	}
	a.leaveChip()
	a.restart()
	if a.sim.DT() != 1e-6 {
		t.Fatal(a.sim.DT())
	}
	if _, err := decodeCircuit(strings.NewReader(`{"StepUS":-1,"Parts":[]}`), ""); err == nil {
		t.Fatal("invalid DT accepted")
	}
}

func TestMCUStepChange(t *testing.T) {
	a := &app{}
	a.open(mcuDemo())
	defer a.sim.Close()
	a.submit(20)
	m := a.sim.models["MCU1"].(*sim.MCU)
	before := m.Inputs.Micros
	a.setStep(6)
	a.submit(10)
	if a.sim.models["MCU1"] != m || m.Inputs.Micros != before+1000 || a.sim.volts("MCU1/P0") < 4 {
		t.Fatal(m.Inputs)
	}
}

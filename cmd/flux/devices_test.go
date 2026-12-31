package main

import (
	"path/filepath"
	"slices"
	"testing"

	"flux/sim"
)

func TestSparkIndicatorAndWires(t *testing.T) {
	b := blank()
	b.add(part{Kind: "power", At: point{-8, 0}, Value: 1200})
	b.add(part{Kind: "switch", At: point{-6, 0}})
	b.add(part{Kind: "wire", At: point{-4, 0}, End: point{-2, 0}})
	b.add(part{Kind: "sparkGap", Value: 1000})
	b.add(part{Kind: "wire", At: point{2, 0}, End: point{4, 0}})
	b.add(part{Kind: kindResistor, At: point{6, 0}, Value: 10000})
	b.add(part{Kind: "ground", At: point{8, 0}})
	a := &app{}
	a.open(b)
	for _, closed := range []bool{false, true, false, true, false} {
		if a.Parts[1].Closed != closed {
			a.operate(1)
		}
		for range 3 {
			a.submit(1)
			r := a.readings[3]
			if a.fault != nil || (r.alpha > 0) != closed || a.readings[2].moving != closed || a.readings[4].moving != closed {
				t.Fatalf("closed=%v gap=%+v wires=%v %v: %v", closed, r, a.readings[2].moving, a.readings[4].moving, a.fault)
			}
		}
	}
}

func deviceBoard() board {
	a := &app{}
	b := blank()
	for i, kind := range []string{"photoresistor", "photodiode", "thermistor", "sparkGap", "lamp", "thyristor", "triac", "diac", "transformer", "relay"} {
		a.choose(kind)
		b.add(a.previewPart(point{(i%5 - 2) * 6, (i/5)*7 - 3}))
	}
	return b
}

func TestDeviceControls(t *testing.T) {
	a := &app{}
	a.Layout(1360, 840)
	a.open(deviceBoard())
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	owner := a.sim.Circuit
	r := a.sliderTrack()
	for i, p := range a.Parts {
		if !p.hasSlider() {
			continue
		}
		a.selectOne(i)
		a.sliderChanged = false
		a.moveSlider(r.x + r.w)
	}
	a.submit(1)
	if a.fault != nil || a.sim.Circuit != owner || a.sim.models["LDR1"].(*sim.Photoresistor).Lux != 1e5 ||
		a.sim.models["PD1"].(*sim.Photodiode).Lux != 1e5 || a.sim.models["RT1"].(*sim.Thermistor).Celsius != 150 ||
		a.sim.models["SG1"].(*sim.SparkGap).BreakdownVolts != 1e5 {
		t.Fatal("live inputs", a.fault)
	}
	edit := func(id, field, value string) {
		t.Helper()
		a.selectOne(a.index(id))
		a.edit, a.buffer, a.replace = field, value, false
		if !a.commitEdit() || a.fault != nil {
			t.Fatal(id, a.message, a.fault)
		}
	}
	edit("TR1", "value", "1000")
	edit("TR1", "secondary", "150")
	edit("LP1", "secondary", "250mW")
	if a.Parts[a.index("LP1")].Watts != .25 || a.Parts[a.index("TR1")].SecondaryTurns != 150 {
		t.Fatal("second value")
	}
	parent := blank()
	parent.add(part{Kind: "chip", Chip: &a.board})
	path := filepath.Join(t.TempDir(), "devices.flx")
	if err := parent.saveTo(path); err != nil {
		t.Fatal(err)
	}
	b, err := loadFrom(path)
	if err != nil || !slices.Equal(b.Parts[0].Chip.Parts, a.Parts) {
		t.Fatal("nested devices", err)
	}
}

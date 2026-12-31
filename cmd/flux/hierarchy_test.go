package main

import (
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNodeInstruments(t *testing.T) {
	for _, supply := range []float64{6, -6} {
		b := blank()
		b.add(part{Kind: "power", At: point{-7, 0}, Value: supply})
		b.add(part{Kind: "wire", At: point{-7, 0}, End: point{7, 0}})
		for i, v := range []float64{1000, 2000} {
			y := 2
			if i == 1 {
				y += 4
			}
			b.add(part{Kind: kindResistor, Turn: 1, At: point{i * 5, y}, Value: v})
			b.add(part{Kind: "ground", At: point{i * 5, y + 2}})
		}
		b.add(part{Kind: "ammeter", At: point{5, 2}, Turn: 1})
		b.add(part{Kind: "voltmeter", At: point{1, -2}, Turn: 3})
		b.add(part{Kind: "ground", At: point{1, -4}})
		b.add(part{Kind: "probe", At: point{7, -2}, Turn: 3})
		b.add(part{Kind: "ground", At: point{7, -4}})
		b.add(part{Kind: "label", Text: "Supply"})
		a := &app{}
		a.open(b)
		a.once()
		vm := a.readings[a.index("VM1")].volts
		if a.fault != nil || a.sim.autoRef != "" || a.Channels[0] != "PR1" || a.history[0][0] != vm || math.Abs(vm-supply) > 1e-12 {
			t.Fatal("wrong node potential", vm, a.history[0][0], a.fault)
		}
		meter := a.readings[a.index("AM1")]
		want := supply / (2000 + ammeterOhms)
		if !meter.hasCurrent || math.Abs(meter.amps-want) > 1e-12 || math.Abs(meter.volts-ammeterOhms*want) > 1e-12 {
			t.Fatal("signed branch current or voltage drop", meter)
		}
		if got, _ := a.sim.Current("R1", 0); math.Abs(got-supply/1000) > 1e-12 {
			t.Fatal("meter loaded the node")
		}
		if a.sim.models["T1"] != nil || len(a.Parts[a.index("T1")].pins()) != 0 {
			t.Fatal("label changed netlist")
		}
		a.selectOne(a.index("PR1"))
		a.channel(7)
		a.once()
		if a.Channels[0] != "" || math.Abs(a.history[0][7]-supply) > 1e-12 {
			t.Fatal("probe reassignment")
		}
		a.remove()
		if a.Channels[7] != "" {
			t.Fatal("orphaned scope channel")
		}
	}
}

func TestDifferentialAC(t *testing.T) {
	// Two stacked AC sources, no ground. Measure the upper source with
	// opposite polarities while the middle node swings by +/-2 V.
	b := blank()
	b.add(part{Kind: "sine", At: point{0, 2}, Turn: 1, Value: 2, Frequency: 1000})
	b.add(part{Kind: "sine", At: point{0, -2}, Turn: 1, Value: 3, Frequency: 1000})
	for _, y := range []int{-4, 0} {
		b.add(part{Kind: "wire", At: point{0, y}, End: point{10, y}})
	}
	b.add(part{Kind: "voltmeter", At: point{5, -2}, Turn: 1})
	b.add(part{Kind: "probe", At: point{10, -2}, Turn: 3})
	a := &app{}
	a.open(b)
	for step := 1; step <= 100; step++ {
		a.once()
		want := 3 * math.Sin(2*math.Pi*float64(step)/100)
		vm, pr := a.readings[a.index("VM1")], a.readings[a.index("PR1")]
		if a.fault != nil || math.Abs(vm.volts-want) > 1e-10 || math.Abs(pr.volts+want) > 1e-10 || a.history[step-1][0] != pr.volts {
			t.Fatalf("step %d: meter %g, scope %g, expected %g and %g: %v", step, vm.volts, pr.volts, want, -want, a.fault)
		}
		if math.Abs(vm.amps-want/voltmeterOhms) > 1e-12 || math.Abs(pr.amps+want/probeOhms) > 1e-12 {
			t.Fatal("incorrect input loading")
		}
	}
}

func TestAmmeterPlacement(t *testing.T) {
	b := blank()
	b.add(part{Kind: "power", At: point{-6, 0}, Value: 5})
	b.add(part{Kind: "wire", At: point{6, 0}, End: point{-6, 0}, WireColor: "#FF5353"})
	b.add(part{Kind: kindResistor, At: point{6, 2}, Turn: 1, Value: 1000})
	b.add(part{Kind: "ground", At: point{6, 4}})
	a := &app{}
	a.Layout(1360, 840)
	a.open(b.clone())
	a.choose("ammeter")
	atGrid(a, point{})
	a.canvasClick(false)
	a.once()
	if a.fault != nil || a.index("W2") < 0 || a.Parts[a.index("W2")].WireColor != "#FF5353" || a.index("AM1") < 0 {
		t.Fatal("failed to insert meter", a.fault)
	}
	if got := a.readings[a.index("AM1")].amps; math.Abs(got-5/(1000+ammeterOhms)) > 1e-12 {
		t.Fatal("meter bypassed", got)
	}
	a.restore(false)
	if !reflect.DeepEqual(b, a.board) {
		t.Fatal("undo failed to restore original wire")
	}
	legacy, err := decodeCircuit(strings.NewReader(`{"Version":1,"Parts":[{"Kind":"ammeter","ID":"AM1"}]}`), "")
	if err != nil || len(legacy.Parts[0].pins()) != 1 || legacy.Parts[0].pins()[0] != (point{0, 2}) {
		t.Fatal("legacy meter changed wiring", err)
	}
}

func TestNestedChipRoundTrip(t *testing.T) {
	a := &app{}
	a.Layout(1360, 840)
	a.open(example(7))
	a.zoom = .85
	a.pan = point{-30, 20}
	a.once()
	check := func(a *app, resistance float64) {
		t.Helper()
		// Two probes and one voltmeter are in parallel with the lower leg.
		load := 1 / (.001 + 2/probeOhms + 1/voltmeterOhms)
		want := 5 / (load + resistance + .01 + ammeterOhms)
		got, ok := a.sim.Current("AM1", 0)
		if a.fault != nil || !ok || math.Abs(a.sim.volts("PR1")-load*want) > 1e-9 || math.Abs(got-want) > 1e-12 {
			t.Fatalf("expected %.6g A, got %g A, %g V: %v", want, got, a.sim.volts("PR1"), a.fault)
		}
	}
	check(a, 1000)
	c := a.sim.Circuit
	for depth := range 2 {
		q := a.Parts[a.index("X1")].At
		gesture(a, q, q, false)
		a.tick += 10
		gesture(a, q, q, false)
		if len(a.parents) != depth+1 || a.sim.Circuit != c || a.seconds != dt {
			t.Fatal("double-click reset simulation or failed to enter", depth)
		}
	}
	if a.prefix != "X1/X1/" || a.readings[a.index("PORT1")].volts < 4.9 {
		t.Fatal("missing parent drive")
	}
	a.selectOne(a.index("R1"))
	a.edit, a.buffer = "value", "3k"
	if !a.commitEdit() {
		t.Fatal(a.message)
	}
	a.once()
	check(a, 3000)
	a.selectOne(a.index("PORT1"))
	a.edit, a.buffer = "text", "VIN"
	if !a.commitEdit() {
		t.Fatal(a.message)
	}
	path := filepath.Join(t.TempDir(), "tree.flx")
	a.fileDialog(true, func(save bool, dir, name string) (string, error) {
		if !save || name != "Nested divider.flx" {
			t.Fatal("save targeted child", name)
		}
		return path, nil
	})
	b, err := loadFrom(path)
	if err != nil || !reflect.DeepEqual(b, a.document()) {
		t.Fatal("nested save failed", err)
	}
	a.leaveChip()
	if a.Parts[a.index("X1")].Chip.ports()[0].pinName() != "VIN" {
		t.Fatal("pin label did not reach parent")
	}
	a.once()
	if a.history[0][0] < 4.9 || a.history[0][1] < 1.24 || a.history[0][1] > 1.26 {
		t.Fatal("inner scope", a.history[0])
	}
	a.leaveChip()
	if a.zoom != .85 || a.pan != (point{-30, 20}) || a.path != path {
		t.Fatal("lost parent view")
	}
	a.restore(false)
	a.once()
	check(a, 1000)
	a.restore(true)
	a.once()
	check(a, 3000)
	a.open(b)
	a.once()
	check(a, 3000)
}

func TestIndependentChipCopies(t *testing.T) {
	a := &app{}
	a.open(example(7))
	a.selectOne(a.index("X1"))
	a.copySelection()
	a.startPaste()
	a.rotate()
	a.reorient(orientation{mirrored: true})
	a.pasteAt(point{20, 20})
	copy := a.Parts[a.index("X2")]
	for i, pin := range copy.Chip.ports() {
		q := copy.pins()[i]
		switch pin.Text {
		case "IN":
			a.add(part{Kind: "power", At: q, Value: 9})
		case "REF":
			a.add(part{Kind: "ground", At: q})
		case "OUT":
			a.add(part{Kind: "voltmeter", At: q.add(point{0, 2}), Turn: 1})
			a.add(part{Kind: "ground", At: q.add(point{0, 4})})
		}
	}
	a.rebuild()
	a.once()
	load := 1 / (.001 + 1/probeOhms + 1/voltmeterOhms)
	original := a.sim.volts("VM1")
	if a.fault != nil || math.Abs(a.sim.volts("VM2")-9*load/(1000+load)) > 1e-10 {
		t.Fatal("copied chip disconnected", a.fault)
	}
	a.enterChip(a.index("X2"))
	a.enterChip(a.index("X1"))
	a.selectOne(a.index("R1"))
	a.edit, a.buffer = "value", "2 kOhm"
	a.commitEdit()
	a.leaveChip()
	a.leaveChip()
	a.once()
	if math.Abs(a.sim.volts("VM2")-9*load/(2000+load)) > 1e-10 || math.Abs(a.sim.volts("VM1")-original) > 1e-10 {
		t.Fatal("child IDs or state leaked")
	}
	if !reflect.DeepEqual(a.clipboard[0].Chip, a.Parts[a.index("X1")].Chip) {
		t.Fatal("editing a paste mutated the clipboard")
	}
}

func TestChipPinsAndLabels(t *testing.T) {
	a := &app{}
	a.Layout(1120, 720)
	a.open(blank())
	a.choose("chip")
	atGrid(a, point{})
	a.canvasClick(false)
	for field, value := range map[string]string{"chipName": "Stage", "text": "Left", "pinLabel": "A"} {
		a.edit, a.buffer = field, value
		if !a.commitEdit() {
			t.Fatal(field)
		}
	}
	for _, side := range sides {
		a.changePins(side, 1)
	}
	p := a.Parts[0]
	if p.Chip.Title != "Stage" || p.Text != "Left" || p.Chip.ports()[0].pinName() != "A" || len(p.pins()) != 8 {
		t.Fatal("missing chip metadata")
	}
	for _, q := range p.pins() {
		atGrid(a, q)
		if i, pin := a.hit(); i != 0 || !pin {
			t.Fatal("missing external pin", q)
		}
	}
	a.enterChip(0)
	for i, port := range a.Parts {
		atGrid(a, port.pins()[0])
		if got, on := a.hit(); got != i || !on {
			t.Fatal("missing internal pin", i)
		}
	}
	a.leaveChip()
	a.changePins("B", -1)
	if len(a.Parts[0].pins()) != 7 {
		t.Fatal("pin removal")
	}
	a.restore(false)
	if len(a.Parts[0].pins()) != 8 {
		t.Fatal("pin undo")
	}
	a.choose("label")
	atGrid(a, point{8, 0})
	a.canvasClick(false)
	a.edit, a.buffer = "text", "Test point 1"
	a.commitEdit()
	tag := a.Parts[a.selected]
	w := a.bodyBounds(tag).w
	a.zoom = 2
	if tag.Text != "Test point 1" || abs(a.bodyBounds(tag).w-2*w) > 2 {
		t.Fatal("label zoom")
	}
	for _, kind := range []string{"ground", "power"} {
		for i := range 4 {
			q := part{Kind: kind, At: point{4, 5}, Turn: i}
			atGrid(a, q.pins()[0])
			if a.bodyBounds(q).contains(a.mx, a.my) {
				t.Fatal("pin buried in symbol", kind, i)
			}
		}
	}
}

func TestChipWorkerNavigation(t *testing.T) {
	a := &app{worker: newWorker()}
	defer a.worker.close()
	a.open(example(7))
	a.submit(10)
	a.enterChip(a.index("X1"))
	receive(t, a)
	if a.seconds != 10*dt || a.filled != 0 {
		t.Fatal("parent samples leaked into chip scope")
	}
	a.submit(10)
	receive(t, a)
	if a.history[0][0] < 4.9 || a.history[0][1] < 2.49 {
		t.Fatal("chip samples not recorded")
	}
	a.submit(10)
	a.leaveChip()
	a.operate(a.index("S1"))
	receive(t, a)
	a.submit(1)
	receive(t, a)
	if a.fault != nil || a.history[0][0] > 1e-7 {
		t.Fatal("switch did not update nested divider", a.fault)
	}
}

func TestInvalidChipFile(t *testing.T) {
	for _, parts := range []string{
		`[{"Kind":"chip","ID":"X1"}]`,
		`[{"Kind":"chip","ID":"X1","Chip":{"Parts":[{"Kind":"port","ID":"PORT1","Side":"T","Number":2}]}}]`,
		`[{"Kind":"chip","ID":"X1","Chip":{"Channels":["bad"]}}]`,
		`[{"Kind":"chip","ID":"X1","Chip":{"StepsPerDiv":-1}}]`,
	} {
		if _, err := decodeCircuit(strings.NewReader(`{"Version":1,"Parts":`+parts+`}`), ""); err == nil {
			t.Fatal("accepted invalid chip", parts)
		}
	}
}

func TestRotatedChipPinCount(t *testing.T) {
	a := &app{}
	a.open(blank())
	a.add(part{Kind: "chip", Turn: 1, Mirrored: true})
	a.selectOne(0)
	for i := range sides {
		p := a.Parts[0]
		side := p.localSide(i)
		old := p.Chip.sideCount(side)
		a.changePins(side, 1)
		p = a.Parts[0]
		if p.Chip.sideCount(side) != old+1 {
			t.Fatal("pin count")
		}
		pins := p.pins()
		d := pins[len(pins)-1].sub(p.At)
		v := sideDirections[i]
		if d.X*v.X+d.Y*v.Y != p.chipRadius()+1 {
			t.Fatal("wrong visible pin side", i)
		}
	}
}

func TestChipResizeConnectedPins(t *testing.T) {
	a := &app{}
	a.open(blank())
	a.add(part{Kind: "chip"})
	a.add(part{Kind: "wire", At: point{-10, -1}, End: point{-4, -1}})
	a.selectOne(0)
	a.changePins("L", 1)
	newPin := a.Parts[0].pins()[0]
	connected := false
	for _, w := range a.Parts[1:] {
		if w.touches(newPin) {
			connected = true
		}
	}
	if !connected {
		t.Fatal("wire lost chip terminal on resize")
	}
	a.enterChip(0)
	a.selectOne(0)
	a.beginText("text", "")
	a.buffer, a.replace = "INPUT", false
	a.commitEdit()
	a.leaveChip()
	if a.Parts[0].Chip.ports()[0].pinName() != "INPUT" {
		t.Fatal("port lost its label")
	}
}

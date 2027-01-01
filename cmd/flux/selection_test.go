package main

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func atGrid(a *app, q point) {
	v := a.screen(q)
	a.mx, a.my = v.X, v.Y
}

func gesture(a *app, from, to point, shift bool) {
	atGrid(a, from)
	a.canvasClick(shift)
	atGrid(a, to)
	if a.dragging {
		a.updateDrag(true)
		a.updateDrag(false)
	}
	if a.boxing {
		a.updateBox()
		a.boxing = false
		a.base = nil
	}
}

func selectionFixture() *app {
	a := &app{}
	var b board
	b.add(part{Kind: kindResistor, At: point{-5, 0}, Value: 1000})
	b.add(part{Kind: kindResistor, At: point{2, 0}, Value: 1000})
	b.add(part{Kind: "switch", At: point{10, 0}})
	b.add(part{Kind: "wire", At: point{-3, 0}, End: point{0, 0}})
	b.add(part{Kind: "wire", At: point{4, 0}, End: point{8, 0}})
	b.add(part{Kind: "wire", At: point{8, 0}, End: point{8, 3}})
	b.Channels = channels{"R1", "R2"}
	a.open(b)
	a.Layout(1360, 840)
	return a
}

func TestBoxAndShiftSelection(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		a := selectionFixture()
		a.zoom = .85
		a.pan = point{21, -14}
		from, to := point{-8, -2}, point{3, 2}
		if reverse {
			from, to = to, from
		}
		gesture(a, from, to, false)
		if len(a.group) != 3 || !a.picked(0) || !a.picked(1) || !a.picked(3) {
			t.Fatalf("box selection: %v", a.group)
		}
		for _, i := range []int{1, 2} {
			q := a.Parts[i].At
			gesture(a, q, q, true)
		}
		if len(a.group) != 3 || a.picked(1) || !a.picked(2) || a.Parts[2].Closed {
			t.Fatal("shift-click toggled switch or lost selection")
		}
		gesture(a, point{6, 2}, point{7, 3}, true)
		if a.picked(4) || a.picked(5) {
			t.Fatal("selected empty area of wire bounding box")
		}
		gesture(a, point{6, 2}, point{9, 3}, true)
		if !a.picked(5) || a.picked(4) || len(a.group) != 4 {
			t.Fatal("shift-drag should add the crossing wire")
		}
		gesture(a, point{0, 4}, point{0, 4}, false)
		if a.selected != -1 || a.group != nil {
			t.Error("empty click did not deselect")
		}
	}
}

func TestGroupOperations(t *testing.T) {
	a := selectionFixture()
	original := a.clone()
	gesture(a, point{-5, 0}, point{-5, 0}, false)
	gesture(a, point{2, 0}, point{2, 0}, true)
	if len(a.group) != 2 {
		t.Fatal("no multi-selection")
	}
	gesture(a, point{2, 0}, point{2, 2}, false)
	if a.Parts[0].At != (point{-5, 2}) || a.Parts[1].At != (point{2, 2}) ||
		a.Parts[3].At != (point{-3, 2}) || a.Parts[3].End != (point{0, 2}) ||
		a.Parts[4].At != (point{4, 2}) || a.Parts[4].End != (point{8, 2}) ||
		len(a.Parts) != 7 || a.Parts[5].At != original.Parts[5].At || a.Parts[5].End != a.Parts[4].End ||
		a.Parts[6].At != a.Parts[4].End || a.Parts[6].End != original.Parts[5].End {
		t.Fatalf("incorrect group movement: %+v", a.Parts)
	}
	moved := a.clone()
	a.restore(false)
	if !reflect.DeepEqual(a.board, original) || a.group != nil {
		t.Fatal("undo did not restore entire group")
	}
	a.restore(true)
	if !reflect.DeepEqual(a.board, moved) {
		t.Fatal("redo failed")
	}
	gesture(a, point{-8, -2}, point{13, 4}, false)
	for range 4 {
		a.rotate()
	}
	if !reflect.DeepEqual(a.board, moved) {
		t.Fatal("rotation changed relative geometry")
	}
	gesture(a, point{-8, 0}, point{3, 4}, false)
	a.remove()
	if len(a.Parts) != 4 || a.Channels != (channels{}) {
		t.Fatalf("delete failed: %+v", a.board)
	}
	a.restore(false)
	if !reflect.DeepEqual(a.board, moved) {
		t.Fatal("delete undo failed")
	}
}

func TestDragWireAndHandles(t *testing.T) {
	a := selectionFixture()
	w := a.Parts[5]
	gesture(a, point{8, 2}, point{7, 4}, false)
	got := a.Parts[5]
	if got.At != (point{7, 2}) || got.End != (point{7, 5}) || got.Turn != w.Turn {
		t.Fatalf("whole wire: %+v", got)
	}
	gesture(a, got.End, point{7, 4}, false)
	if a.Parts[5].At != got.At || a.Parts[5].End != (point{7, 4}) {
		t.Fatal("end handle moved both ends")
	}
	gesture(a, got.At, point{7, 1}, false)
	if a.Parts[5].At != (point{7, 1}) || a.Parts[5].End != (point{7, 4}) {
		t.Fatal("start handle failed to reconnect")
	}
	gesture(a, point{7, 1}, point{7, 4}, false)
	if a.Parts[5].At != (point{7, 1}) {
		t.Fatal("allowed zero length wire")
	}
	for range 3 {
		a.restore(false)
	}
	if a.Parts[5] != w {
		t.Fatal("wire undo failed")
	}
	a.selectOne(5)
	gesture(a, w.End, point{10, 4}, false)
	if len(a.Parts) != 7 || a.Parts[5].End != (point{8, 4}) || a.Parts[6].At != a.Parts[5].End || a.Parts[6].End != (point{10, 4}) {
		t.Fatal("reconnection did not split the bend")
	}
}

func TestActivePartsInEditor(t *testing.T) {
	for kind, spec := range library {
		p := part{Kind: kind, ID: "U1", At: point{-2, 1}, Value: spec.initial}
		if !p.hasOutput() {
			continue
		}
		for turn := range 4 {
			p.Turn = turn
			model := p.model()
			if err := model.Validate(); err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
			nodes := model.Definition().Nodes
			pins := p.pins()
			if kind == "opamp" {
				if len(pins) != 5 || len(nodes) != 5 {
					t.Fatal("real amplifier requires two supply pins")
				}
			} else if len(nodes) != len(pins)+1 || nodes[len(pins)] != "0" {
				t.Fatalf("%s: bad reference pin", kind)
			}
			for i, q := range pins {
				if nodes[i] != q.node() {
					t.Fatalf("%s turn %d: pin %d", kind, turn, i)
				}
			}
		}
	}
	a := &app{}
	for _, exampleID := range []int{4, 5} {
		b := example(exampleID)
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		var saved board
		if err = json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		a.open(saved)
		for range 20 {
			a.submit(10)
		}
		if a.fault != nil {
			t.Fatal(a.fault)
		}
		if a.Parts[a.selected].ID != "U1" || a.readings[a.selected].volts != a.history[a.pos-1][1] {
			t.Fatal("wrong output on scope")
		}
		if exampleID == 4 {
			if math.Abs(a.sim.volts("U1")-4) > .002 {
				t.Fatalf("gain error: output %g V", a.sim.volts("U1"))
			}
			a.Parts[a.selected].Kind = "ideal"
			a.Parts[a.selected].Chip = nil
			a.rebuild()
			a.once()
			if math.Abs(a.sim.volts("U1")-4) > 1e-10 {
				t.Fatal("ideal feedback error")
			}
		} else {
			for _, on := range []bool{true, false, true, false} {
				a.once()
				if a.fault != nil || (a.readings[a.index("D1")].alpha > 0) != on {
					t.Fatalf("XOR LED: %v", a.fault)
				}
				a.operate(a.index("S2"))
			}
		}
	}
}

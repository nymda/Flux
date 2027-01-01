package main

import (
	"math"
	"reflect"
	"testing"
)

func TestWireBranch(t *testing.T) {
	a := &app{}
	a.Layout(1360, 840)
	a.open(blank())
	draw := func(p, q point) {
		a.choose("wire")
		atGrid(a, p)
		a.canvasClick(false)
		atGrid(a, q)
		a.canvasClick(false)
	}
	left, right, tip := point{-8, 0}, point{8, 0}, point{0, 6}
	draw(left, right)
	a.Parts[0].WireColor = "#FF5533"
	a.selectOne(0)
	draw(point{}, tip)
	if a.group != nil {
		t.Fatal("split selected both halves")
	}
	if len(a.Parts) != 3 || a.Parts[0].ID != "W1" || a.Parts[0].At != left || a.Parts[0].End != (point{}) ||
		a.Parts[1].ID != "W2" || a.Parts[1].End != tip || a.Parts[2].ID != "W3" || a.Parts[2].At != (point{}) || a.Parts[2].End != right ||
		a.Parts[2].WireColor != "#FF5533" || a.nodeCounts()[point{}] != 3 {
		t.Fatal(a.Parts)
	}
	a.Channels[0] = "W3"
	joined := a.clone()
	gesture(a, point{4, 0}, point{4, -2}, false)
	if a.Parts[2].At != (point{0, -2}) || a.Parts[0] != joined.Parts[0] || a.Parts[1] != joined.Parts[1] {
		t.Fatal("segment drag", a.Parts)
	}
	a.restore(false)
	gesture(a, point{4, 0}, point{4, 0}, false)
	a.remove()
	if len(a.Parts) != 2 || a.Parts[0] != joined.Parts[0] || a.Parts[1] != joined.Parts[1] {
		t.Fatal("segment delete")
	}
	a.restore(false)
	gesture(a, point{0, 3}, point{0, 3}, false)
	a.remove()
	if len(a.Parts) != 1 || a.Parts[0].At != left || a.Parts[0].End != right || a.Channels[0] != "W1" {
		t.Fatal(a.board)
	}
	a.restore(false)
	if !reflect.DeepEqual(joined, a.board) {
		t.Fatal("undo")
	}
	gesture(a, point{0, 3}, point{0, 4}, false)
	if len(a.Parts) != 2 || a.Parts[0].End != right || a.Parts[1].At != (point{0, 1}) {
		t.Fatal("branch moved away", a.Parts)
	}
}

func TestWireMultipleJoins(t *testing.T) {
	b := blank()
	b.add(part{Kind: "wire", At: point{0, 8}, End: point{0, -8}})
	for _, y := range []int{-4, 4, 0} {
		b.add(part{Kind: "wire", At: point{-4, y}, End: point{0, y}})
	}
	b.normalizeWires(nil, -1)
	if len(b.Parts) != 7 || b.Parts[0].End != (point{0, 4}) || b.Parts[6].End != (point{0, -8}) {
		t.Fatal(b.Parts)
	}
	b.Channels[3] = "W6"
	original := b.clone()
	set, i := b.normalizeWires(map[int]bool{5: true}, 5)
	if !reflect.DeepEqual(original, b) || len(set) != 1 || !set[5] || i != 5 {
		t.Fatal("wire identities changed")
	}
	a := &app{}
	a.open(b)
	a.selectOne(3)
	a.remove()
	if len(a.Parts) != 5 || a.Channels[3] != "W5" || a.Parts[a.index("W5")].End != (point{0, -4}) {
		t.Fatal(a.board)
	}
}

func TestWireLegacyCross(t *testing.T) {
	b := blank()
	b.add(part{Kind: "wire", At: point{-4, 0}, End: point{4, 0}})
	b.add(part{Kind: "wire", At: point{0, -4}, End: point{0, 4}})
	b.normalizeWires(nil, -1)
	if len(b.Parts) != 2 {
		t.Fatal("connected plain crossing")
	}
	b.Junctions = []point{{}}
	b.normalizeWires(nil, -1)
	if len(b.Parts) != 4 || len(b.Junctions) != 0 {
		t.Fatal(b)
	}
	a := &app{}
	a.open(b)
	a.selectOne(a.index("W2"))
	a.remove()
	if len(a.Parts) != 3 {
		t.Fatal("remaining branch should keep join")
	}
	a.selectOne(a.index("W4"))
	a.remove()
	if len(a.Parts) != 1 || a.Parts[0].End != (point{4, 0}) {
		t.Fatal(a.Parts)
	}
}

func TestWireBranchFlow(t *testing.T) {
	b := blank()
	b.add(part{Kind: "wire", At: point{-6, 0}, End: point{6, 0}})
	b.add(part{Kind: "wire", At: point{}, End: point{0, 2}})
	b.add(part{Kind: "power", At: point{-6, 0}, Value: 5})
	for _, q := range []point{{0, 2}, {6, 0}} {
		b.add(part{Kind: kindResistor, Turn: 1, At: q.add(point{0, 2}), Value: 1000})
		b.add(part{Kind: "ground", At: q.add(point{0, 4})})
	}
	b.normalizeWires(nil, -1)
	a := &app{}
	a.open(b)
	a.once()
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	for id, want := range map[string]float64{"W1": .01, "W2": .005, "W3": .005} {
		r := a.readings[a.index(id)]
		if !r.hasCurrent || math.Abs(r.amps-want) > 1e-10 {
			t.Fatal(id, r)
		}
	}
	a.selectOne(a.index("W3"))
	a.setPartColor("#112233")
	a.selectOne(a.index("W2"))
	a.remove()
	if a.index("W3") < 0 || a.Parts[a.index("W3")].WireColor != "#112233" {
		t.Fatal("lost colour boundary")
	}
}

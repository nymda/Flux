package main

import (
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestPlacementShortcuts(t *testing.T) {
	old := pressed
	defer func() { pressed = old }()
	var key ebiten.Key
	pressed = func(k ebiten.Key) bool { return k == key }
	a := &app{}
	a.Layout(1360, 840)
	a.open(blank())
	for i, test := range []struct {
		key      ebiten.Key
		kind, id string
		turn     int
	}{
		{ebiten.KeyP, "power", "P1", 0},
		{ebiten.KeyG, "ground", "G1", 0},
		{ebiten.KeyR, kindResistor, "R1", 0},
		{ebiten.KeyC, kindCapacitor, "C1", 1},
	} {
		key = test.key
		a.selectOne(-1)
		if a.placementShortcut(true, false) {
			t.Fatalf("Ctrl+%s intercepted", key)
		}
		if !a.placementShortcut(false, false) || a.tool != test.kind {
			t.Fatal(key, a.tool)
		}
		atGrid(a, point{6*i - 9, 0})
		a.canvasClick(false)
		p := a.Parts[a.selected]
		if p.Kind != test.kind || p.ID != test.id || p.Turn != test.turn || p.Value != library[test.kind].initial {
			t.Fatal(key, p)
		}
	}
	key = ebiten.KeyR
	if !a.placementShortcut(false, false) || a.Parts[a.selected].Turn != 2 || a.tool != "select" {
		t.Fatal("selection rotation")
	}
	a.copySelection()
	a.startPaste()
	if !a.placementShortcut(false, false) || a.tool != "paste" || a.turn != 1 || a.Parts[a.selected].Turn != 2 {
		t.Fatal("paste rotation")
	}
	a.choose("select")
	a.selectOne(-1)
	if !a.placementShortcut(false, false) || a.tool != kindResistor || a.turn != 0 {
		t.Fatal("resistor placement")
	}
	if !a.placementShortcut(false, false) || a.tool != kindResistor || a.turn != 1 {
		t.Fatal("preview rotation")
	}
	key = ebiten.KeyW
	a.placementShortcut(false, false)
	atGrid(a, point{})
	a.canvasClick(false)
	key = ebiten.KeyR
	if !a.placementShortcut(false, false) || !a.bendLocked || a.turn != 1 || a.tool != "wire" {
		t.Fatal("bend override")
	}
}

func TestLegacyBendAndChannels(t *testing.T) {
	b, err := decodeCircuit(strings.NewReader(`{"Version":1,"Parts":[{"Kind":"wire","ID":"W1","At":{"X":2,"Y":3},"End":{"X":7,"Y":8},"Turn":1}],"Channels":["W1",""]}`), "")
	if err != nil || b.Channels != (channels{"W1"}) || len(b.Parts) != 2 || b.Parts[0].End != (point{2, 8}) || b.Parts[1].At != b.Parts[0].End {
		t.Fatal("old wire or channels failed to load", err, b)
	}
}

func TestOpenComponents(t *testing.T) {
	for kind, spec := range library {
		b := example(1)
		b.add(part{Kind: kind, Value: spec.initial, At: point{30, 30}, End: point{32, 30}})
		s, err := b.build()
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		for range 10 {
			if err = s.Step(); err != nil {
				t.Fatalf("unconnected %s stopped RC network: %v", kind, err)
			}
		}
		if v := s.volts("C1"); math.Abs(v-5*(1-math.Pow(220.0/221, 10))) > 1e-10 {
			t.Fatalf("%s: %g", kind, v)
		}
	}
}

func TestWireRouting(t *testing.T) {
	for _, d := range []point{{5, 3}, {-5, 3}, {2, 5}, {2, -5}} {
		a := &app{}
		a.Layout(1360, 840)
		a.open(blank())
		a.choose("wire")
		atGrid(a, point{})
		a.canvasClick(false)
		a.mx += d.X
		a.my += d.Y
		a.trackBend()
		end, k := point{2, 5}, point{2, 0}
		if abs(d.Y) > abs(d.X) {
			end, k = point{5, 2}, point{0, 2}
		}
		atGrid(a, end)
		a.canvasClick(false)
		if len(a.Parts) != 2 || a.Parts[0].At != (point{}) || a.Parts[0].End != k || a.Parts[1].At != k || a.Parts[1].End != end {
			t.Fatalf("direction %v: %+v", d, a.Parts)
		}
		a.restore(false)
		if len(a.Parts) != 0 {
			t.Fatal("wire bend must be one undo")
		}
	}
}

func TestMergedJunction(t *testing.T) {
	var b board
	wire := func(start, end point) { b.add(part{Kind: "wire", At: start, End: end}) }
	wire(point{5, 0}, point{-5, 0})
	wire(point{0, -3}, point{0, 3})
	b.add(part{Kind: kindDCSource, At: point{-5, 2}, Value: 5, Turn: 1})
	check := func(b board, want float64) {
		t.Helper()
		s, err := b.build()
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Step(); err != nil {
			t.Fatal(err)
		}
		if s.volts("W2") != want {
			t.Fatalf("crossing voltage: %g want %g", s.volts("W2"), want)
		}
	}
	b.normalizeWires(nil, -1)
	check(b, 0)
	wire(point{0, 0}, point{3, 0})
	wire(point{9, 0}, point{6, 0})
	wire(point{6, 0}, point{4, 0})
	b.Channels[7] = "W4"
	sel, primary := b.normalizeWires(map[int]bool{4: true}, 4)
	if len(b.Parts) != 5 || b.Parts[0].At != (point{9, 0}) || b.Parts[0].End != (point{}) || b.Channels[7] != "W1" || primary != 0 || !sel[0] || len(b.Junctions) != 0 {
		t.Fatalf("bad merge: %+v", b)
	}
	check(b, 5)
	path := filepath.Join(t.TempDir(), "cross.flx")
	if err := b.saveTo(path); err != nil {
		t.Fatal(err)
	}
	saved, err := loadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	check(saved, 5)
	a := &app{}
	a.open(saved)
	a.selectSet(map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true}, 0)
	a.copySelection()
	a.open(blank())
	a.startPaste()
	a.rotate()
	a.pasteAt(point{6, 7})
	check(a.board, 5)
	a.rotate()
	check(a.board, 5)
	a.selectOne(1)
	a.remove()
	if len(a.Junctions) != 0 {
		t.Fatal("orphaned junction")
	}
}

func TestUnitControls(t *testing.T) {
	a := &app{}
	a.open(example(1))
	if a.Parts[a.selected].displayUnit() != "uF" {
		t.Fatal("default unit")
	}
	a.changeUnit("nF")
	if math.Abs(a.Parts[a.selected].Value-2.2e-9) > 1e-20 {
		t.Fatal("nF conversion")
	}
	for _, tc := range []struct {
		id, input, unit string
		value           float64
	}{
		{"C1", "470", "nF", 470e-9}, {"C1", "1.5mF", "mF", .0015}, {"C1", "4.7u", "uF", 4.7e-6},
		{"V1", "-50mV", "mV", -.05}, {"V1", "2nV", "nV", 2e-9}, {"V1", "2V", "V", 2},
		{"R1", "47 Ohm", "Ohm", 47}, {"R1", "100k", "kOhm", 1e5}, {"R1", "1MOhm", "MOhm", 1e6},
	} {
		a.selectOne(a.index(tc.id))
		a.edit, a.buffer = "value", tc.input
		if !a.commitEdit() {
			t.Fatal(tc.input)
		}
		p := a.Parts[a.selected]
		if p.displayUnit() != tc.unit || math.Abs(p.Value-tc.value) > 1e-12*math.Abs(tc.value) {
			t.Fatalf("%s -> %+v", tc.input, p)
		}
	}
	path := filepath.Join(t.TempDir(), "units.flx")
	if err := a.saveTo(path); err != nil {
		t.Fatal(err)
	}
	b, err := loadFrom(path)
	if err != nil || !reflect.DeepEqual(b.Parts, a.Parts) {
		t.Fatal("unit round trip", err)
	}
}

func TestScopeLayout(t *testing.T) {
	a := newApp()
	a.Layout(1120, 720)
	a.resizeScope(350)
	if header+a.canvas.h != 350 {
		t.Fatal("drag")
	}
	prev := a.canvas
	a.toggleScope()
	if a.canvas.h <= prev.h {
		t.Fatal("collapse")
	}
	clock := a.seconds
	a.submit(1)
	a.toggleScope()
	if a.canvas != prev || a.seconds <= clock || a.filled != samples {
		t.Fatal("restore lost height or data")
	}
	a.resizeScope(-100)
	if a.grid() <= 0 {
		t.Fatal("canvas collapsed")
	}
	a.resizeScope(9999)
	if a.h-status-header-a.canvas.h < 180 {
		t.Fatal("plot collapsed")
	}
}

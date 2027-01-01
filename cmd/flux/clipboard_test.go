package main

import (
	"reflect"
	"testing"
)

func TestCutPasteSelection(t *testing.T) {
	a := selectionFixture()
	gesture(a, point{-8, -2}, point{3, 2}, false)
	before := a.clone()
	a.cutSelection()
	if len(a.clipboard) != 3 || a.partCount != 3 || a.selected != -1 || a.Channels != (channels{}) {
		t.Fatal("cut left an incorrect selection, count or scope assignment")
	}
	a.restore(false)
	if !reflect.DeepEqual(before, a.board) || a.partCount != 6 {
		t.Fatal("cut undo")
	}
	a.restore(true)
	a.startPaste()
	a.pasteAt(point{-8, 4})
	if len(a.group) != 3 || a.partCount != 6 || a.fault != nil {
		t.Fatal("paste after cut", a.fault)
	}
	a.restore(false)
	if a.partCount != 3 {
		t.Fatal("paste undo")
	}
}

func TestCutNestedParts(t *testing.T) {
	inner := newChip()
	inner.add(part{Kind: kindResistor, Value: 1000})
	inner.add(part{Kind: "label", Text: "Note", At: point{0, 6}})
	outer := newChip()
	outer.add(part{Kind: "chip", Chip: inner})
	var root board
	root.add(part{Kind: "chip", Chip: outer})
	root.add(part{Kind: "wire", At: point{15, 0}, End: point{20, 0}})
	a := &app{}
	a.open(root)
	check := func(n int) {
		t.Helper()
		if a.fault != nil || a.partCount != n {
			t.Fatalf("expected %d, got %s: %v", n, a.partCountText, a.fault)
		}
	}
	check(2)
	a.selectOne(0)
	a.cutSelection()
	check(1)
	a.startPaste()
	a.pasteAt(point{})
	a.startPaste()
	a.pasteAt(point{30, 0})
	check(3)
	a.enterChip(a.index("X1"))
	a.enterChip(a.index("X1"))
	check(3)
	a.selectSet(map[int]bool{0: true, 1: true}, 0)
	a.cutSelection()
	if len(a.clipboard) != 1 || a.clipboard[0].Chip == nil {
		t.Fatal("protected pins replaced clipboard")
	}
	a.selectSet(map[int]bool{0: true, a.index("R1"): true}, 0)
	a.cutSelection()
	check(2)
	if len(a.ports()) != 4 || len(a.clipboard) != 1 || a.clipboard[0].Kind != kindResistor {
		t.Fatal("mixed cut changed pins")
	}
	a.restore(false)
	check(3)
	a.restore(true)
	a.leaveChip()
	a.leaveChip()
	check(2)
	a.enterChip(a.index("X2"))
	a.enterChip(a.index("X1"))
	if a.index("R1") < 0 {
		t.Fatal("cut affected the other instance")
	}
	check(2)
}

func TestCopyPasteSelection(t *testing.T) {
	a := selectionFixture()
	gesture(a, point{-8, -2}, point{3, 2}, false)
	original := a.clone()
	a.copySelection()
	if len(a.clipboard) != 3 {
		t.Fatal("wrong selected set")
	}
	a.startPaste()
	a.rotate()
	if a.tool != "paste" || !reflect.DeepEqual(original, a.board) {
		t.Fatal("preview edited the board")
	}
	a.choose("select")
	a.startPaste()
	a.rotate()
	atGrid(a, point{-9, 0})
	a.canvasClick(false)
	n := len(original.Parts)
	if len(a.group) != 3 || len(a.Parts) != n+3 || a.tool != "select" || a.Channels != original.Channels {
		t.Fatal("paste did not select the copy")
	}
	if !reflect.DeepEqual(a.Parts[:n], original.Parts) {
		t.Fatal("original objects changed")
	}
	for i, p := range a.Parts {
		if a.index(p.ID) != i {
			t.Fatalf("duplicate ID %s", p.ID)
		}
	}
	wire := a.Parts[n+2]
	if wire.At != a.Parts[n].pins()[1] || wire.End != a.Parts[n+1].pins()[0] {
		t.Fatal("rotated wires disconnected")
	}
	after := a.clone()
	a.restore(false)
	if !reflect.DeepEqual(a.board, original) {
		t.Fatal("paste not undone in one operation")
	}
	a.restore(true)
	if !reflect.DeepEqual(a.board, after) {
		t.Fatal("redo failed")
	}
	a.startPaste()
	a.pasteAt(point{1, 5})
	if a.Parts[n+3].Turn != 0 || a.Parts[n+3].ID == "R3" {
		t.Fatal("clipboard mutated by prior paste")
	}
}

func TestClipboardAcrossCircuits(t *testing.T) {
	a := &app{}
	a.open(example(5))
	a.Parts[a.index("D1")].LEDColor = "#55EE00"
	all := map[int]bool{}
	for i := range a.Parts {
		all[i] = true
	}
	a.selectSet(all, 0)
	a.copySelection()
	a.remove()
	a.open(example(3))
	a.startPaste()
	a.pasteAt(point{4, -2})
	a.once()
	if a.fault != nil || a.Parts[a.index("D1")].ledColor() != "#55EE00" || a.readings[a.index("D1")].alpha == 0 {
		t.Fatal("copied circuit failed", a.fault)
	}
	a.Parts = make([]part, maxParts-1)
	a.startPaste()
	if a.tool == "paste" || len(a.Parts) != maxParts-1 {
		t.Fatal("accepted partial paste")
	}
}

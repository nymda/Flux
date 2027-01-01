package main

import (
	"flux/examples"
	"flux/sim"
	"math"
	"path/filepath"
	"testing"
)

func displayDemo() board {
	b, err := readExample(examples.Files, "MCU 74HC595 display.flx")
	if err != nil {
		panic(err)
	}
	return b
}

func TestHCDisplayDemo(t *testing.T) {
	a := &app{}
	a.open(displayDemo())
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	defer a.sim.Close()
	seen := 0
	for range 450 {
		a.submit(10)
		if a.fault != nil {
			t.Fatal(a.fault)
		}
		r := a.readings[2]
		mask := 0
		total := 0.
		for j, alpha := range r.segments {
			total += a.packageData["DS1"].amps[j]
			if alpha > 0 {
				if alpha < 140 || alpha > 160 {
					t.Fatal("brightness", alpha)
				}
				mask |= 1 << j
			}
		}
		if math.Abs(total-r.amps) > 1e-8 {
			t.Fatal("cathode current", r.amps, total)
		}
		if mask == 0 && seen == 0 {
			continue
		}
		want := [...]int{63, 6, 91, 79, 102, 109, 125, 7, 127, 111}
		if mask == want[seen%10] {
			seen++
		} else if seen == 0 || mask != want[(seen-1)%10] {
			t.Fatalf("digit %d: unexpected segments %07b", seen, mask)
		}
	}
	if seen != 11 {
		t.Fatalf("displayed %d digits", seen)
	}
	a.selectOne(2)
	owner := a.sim.Circuit
	a.setPartColor("#55AAFF")
	a.pinIndex = 6
	a.channel(4)
	a.selectOne(1)
	a.pinIndex = 15
	a.channel(5)
	if owner != a.sim.Circuit {
		t.Fatal("replaced running circuit")
	}
	path := filepath.Join(t.TempDir(), "display.flx")
	if err := a.board.saveTo(path); err != nil {
		t.Fatal(err)
	}
	b, err := loadFrom(path)
	if err != nil || b.Parts[2].ledColor() != "#55AAFF" || b.Channels[4] != "DS1/P7" || b.Channels[5] != "U1/P16" || b.Parts[1].Turn != 2 {
		t.Fatal(err, b.Channels)
	}
}

func TestHCPalette(t *testing.T) {
	a := &app{}
	a.open(blank())
	ics := groups[len(groups)-3]
	if len(a.paletteItems(ics)) != 3 {
		t.Fatal("expected 555, MCU and one 74HC row")
	}
	a.search = "74HC"
	count := 0
	for _, kind := range a.paletteItems(ics) {
		if a.matches("ICs", kind) {
			count++
		}
	}
	if count != len(sim.HCParts) {
		t.Fatal("search count", count)
	}
	a.search = ""
	for _, size := range []point{{1120, 720}, {1360, 840}, {1920, 1080}} {
		a.Layout(size.X, size.Y)
		b, _, _ := a.hcLayout()
		if b.x < left || b.y < header || b.x+b.w > a.w || b.y+b.h > a.h-status {
			t.Fatal("menu clipped", b)
		}
		for i, pkg := range sim.HCParts {
			r := a.hcCell(i)
			if a.hcItemAt(r.x+r.w/2, r.y+r.h/2) != pkg.Part {
				t.Fatal(pkg.Part)
			}
		}
	}
	for _, pkg := range sim.HCParts {
		a.choose(pkg.Part)
		p := a.previewPart(point{})
		if p.Kind != pkg.Part || len(p.pins()) != len(pkg.Pins) {
			t.Fatal(pkg.Part)
		}
	}
	for query, kind := range map[string]string{"595": "74HC595", "shift register": "74HC165", "7-segment": "sevenSegment", "seven segment": "sevenSegment", "NAND": "74HC00"} {
		a.search = query
		if !a.matches("ICs", kind) {
			t.Fatal(query, kind)
		}
	}
}

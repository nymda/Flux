package sim

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func hcNodes(n int) []string {
	nodes := make([]string, n)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("p%d", i+1)
	}
	return nodes
}

func TestHCCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range HCParts {
		t.Run(p.Part, func(t *testing.T) {
			n := len(p.Pins)
			if seen[p.Part] || n > 24 || n%2 != 0 || p.Pins[n/2-1] != "GND" || p.Pins[n-1] != "VCC" {
				t.Fatal(p.Pins)
			}
			seen[p.Part] = true
			nodes := hcNodes(n)
			h := NewHC("U", p.Part, nodes...)
			c, err := New(1e-5, h)
			if err != nil {
				t.Fatal(err)
			}
			if err = c.Step(); err != nil || h.on {
				t.Fatal("floating", err)
			}
			c, err = New(1e-5, h, NewVoltageSource("V", nodes[n-1], nodes[n/2-1], 5))
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				if err = c.Step(); err != nil || !h.on {
					t.Fatal("powered", err)
				}
			}
			if h.drive == 0 && !strings.HasPrefix(p.Part, "74HC405") && p.Part != "74HC4066" && p.Part != "74HC126" && !p.openDrain {
				t.Fatal("no outputs")
			}
			if h.drive&(1<<n|1<<(n/2)) != 0 {
				t.Fatal("driving a supply pin")
			}
			c.Reset()
			if h.drive != 0 || h.on || h.state != 0 || h.latch != 0 {
				t.Fatal("reset")
			}
		})
	}
	if _, err := New(1e-5, NewHC("U", "74HC00", "1", "2")); err == nil {
		t.Fatal("bad pin count")
	}
}

// Use physical DIP pin numbers in vectors. Capture once per vector, just
// as in an accepted solve, without introducing external driver impedances.
type hcFixture struct {
	*HC
	s Stamp
}

func newHCFixture(part string) *hcFixture {
	h := NewHC("U", "74HC"+part)
	n := len(h.pkg.Pins)
	h.Nodes = hcNodes(n)
	f := &hcFixture{h, Stamp{x: make([]float64, n+1), pins: make([]int, n)}}
	for i := range n {
		f.s.pins[i] = i + 1
	}
	f.s.x[n] = 5
	return f
}

func (f *hcFixture) set(value int, pins ...int) {
	for i, pin := range pins {
		f.s.x[pin] = float64((value>>i)&1) * 5
	}
}

func (f *hcFixture) check(t *testing.T, want int, pins ...int) {
	t.Helper()
	f.Commit(&f.s)
	for i, p := range pins {
		if (f.drive>>p)&1 == 0 || int(f.high>>p)&1 != want>>i&1 {
			t.Fatalf("%s pin %d: want %d, driven %b, high %b", f.pkg.Part, p, want>>i&1, f.drive, f.high)
		}
	}
}

func TestHCGates(t *testing.T) {
	for _, pkg := range HCParts {
		for _, g := range pkg.gates {
			f := newHCFixture(pkg.Part[4:])
			all := 1<<len(g.inputs) - 1
			for i := 0; i <= all; i++ {
				f.set(i, g.inputs...)
				f.Commit(&f.s)
				high := false
				switch g.op {
				case AND:
					high = i == all
				case NAND:
					high = i != all
				case OR, Buffer:
					high = i != 0
				case NOR, NOT:
					high = i == 0
				case XOR:
					high = i == 1 || i == 2
				}
				mask := uint32(1) << g.y
				if (f.drive&mask == 0) != (pkg.openDrain && high) || (f.high&mask != 0) != (!pkg.openDrain && high) {
					t.Fatal(pkg.Part, i, g.y)
				}
			}
		}
	}
	f := newHCFixture("14")
	for i, v := range []float64{0, 3, 4, 2, 1} {
		f.s.x[1] = v
		f.check(t, []int{1, 1, 0, 0, 1}[i], 2)
	}
}

func TestHCDecoders(t *testing.T) {
	f := newHCFixture("4511")
	f.set(3, 3, 4)
	for i, v := range [16]int{63, 6, 91, 79, 102, 109, 124, 7, 127, 103} {
		f.set(i, 7, 1, 2, 6)
		f.check(t, v, 13, 12, 11, 10, 9, 15, 14)
	}
	f.set(1, 7, 1, 2, 6)
	f.check(t, 6, 13, 12, 11, 10, 9, 15, 14)
	f.set(1, 5)
	f.set(8, 7, 1, 2, 6)
	f.check(t, 6, 13, 12, 11, 10, 9, 15, 14)
	f.set(0, 4)
	f.check(t, 0, 13, 12, 11, 10, 9, 15, 14)
	f.set(0, 3)
	f.check(t, 127, 13, 12, 11, 10, 9, 15, 14)
	for _, part := range []string{"138", "238"} {
		f := newHCFixture(part)
		f.set(1, 6)
		for i := range 8 {
			f.set(i, 1, 2, 3)
			want := 1 << i
			if part == "138" {
				want = ^want
			}
			f.check(t, want, 15, 14, 13, 12, 11, 10, 9, 7)
		}
	}
	f = newHCFixture("154")
	for i := range 16 {
		f.set(i, 23, 22, 21, 20)
		f.check(t, ^(1 << i), 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 14, 15, 16, 17)
	}
	f = newHCFixture("283")
	for i := range 512 {
		f.set(i, 5, 3, 14, 12, 6, 2, 15, 11, 7)
		f.check(t, (i&15)+(i>>4&15)+(i>>8), 4, 1, 13, 10, 9)
	}
}

func TestHCRegisters(t *testing.T) {
	f := newHCFixture("595")
	f.set(1, 10)
	q := []int{15, 1, 2, 3, 4, 5, 6, 7}
	for i := range 8 {
		f.set(0xa5>>(7-i), 14)
		f.set(0, 11)
		f.check(t, 0, q...)
		f.set(1, 11)
		f.check(t, 0, q...)
	}
	f.check(t, 1, 9)
	f.set(1, 12)
	f.check(t, 0xa5, q...)
	f.set(0, 10)
	f.check(t, 0xa5, q...)
	f.check(t, 0, 9)
	f.set(1, 13)
	f.check(t, 0, 9)
	if f.drive != 1<<9 {
		t.Fatal("OE must leave serial output driven")
	}
	f = newHCFixture("165")
	f.set(0x9b, 11, 12, 13, 14, 3, 4, 5, 6)
	f.check(t, 1, 9)
	f.set(1, 1)
	for i := range 8 {
		f.set(0, 2)
		f.check(t, 0x9b>>(7-i), 9)
		f.set(1, 2)
		f.check(t, 0x9b<<1>>(7-i), 9)
	}
	f = newHCFixture("74")
	f.set(7, 1, 2, 4)
	f.check(t, 2, 5, 6)
	f.set(1, 3)
	f.check(t, 1, 5, 6)
	f.set(0, 2)
	f.check(t, 1, 5, 6)
	f.set(0, 1)
	f.check(t, 2, 5, 6)
	f.set(0, 4)
	f.check(t, 3, 5, 6)
	f = newHCFixture("112")
	f.set(31, 1, 2, 3, 4, 15)
	f.check(t, 2, 5, 6)
	f.set(0, 1)
	f.check(t, 1, 5, 6)
	for _, part := range []string{"160", "161", "162", "163"} {
		f := newHCFixture(part)
		f.set(15, 1, 7, 9, 10)
		modulus := 16
		if part == "160" || part == "162" {
			modulus = 10
		}
		for i := range 33 {
			f.set(0, 2)
			f.check(t, i%modulus, 14, 13, 12, 11)
			f.set(1, 2)
			f.check(t, (i+1)%modulus, 14, 13, 12, 11)
		}
	}
}

func TestHCLoadedRails(t *testing.T) {
	for _, part := range []string{"125", "07", "4051", "4066"} {
		input, output, en, n := 2, 3, 1, 14
		switch part {
		case "07":
			input, output, en = 1, 2, 1
		case "4051":
			input, output, en, n = 13, 3, 6, 16
		case "4066":
			input, output, en = 2, 1, 13
		}
		nodes := hcNodes(n)
		g := nodes[n/2-1]
		h := NewHC("U", "74HC"+part, nodes...)
		supply := NewVoltageSource("V", nodes[n-1], g, 3.3)
		in := NewVoltageSource("I", nodes[input-1], g, 3.3)
		enable := NewVoltageSource("E", nodes[en-1], g, 0)
		load := NewResistor("R", nodes[output-1], g, 290)
		parts := []Component{h, supply, in, load, NewVoltageSource("offset", g, Ground, 1.2)}
		want := 2.9
		switch part {
		case "07":
			load.Nodes[1] = nodes[n-1]
			want = 3.3
			enable = in
		case "4051", "4066":
			in.Volts = 1.8
			want = 1.45
			if part == "4066" {
				enable.Volts = 3.3
			}
		}
		if enable != in {
			parts = append(parts, enable)
		}
		c, err := New(1e-5, parts...)
		if err != nil {
			t.Fatal(err)
		}
		check := func(want float64) {
			t.Helper()
			for range 2 {
				if err := c.Step(); err != nil {
					t.Fatal(part, err)
				}
			}
			v, _ := c.PinVoltage("U", output-1)
			if math.Abs(v-1.2-want) > 1e-5 {
				t.Fatal(part, v-1.2, want)
			}
		}
		check(want)
		if part == "125" {
			i, _ := c.Current("U", n-1)
			if math.Abs(i-.0100033) > 1e-7 {
				t.Fatal("VCC current", i)
			}
		}
		enable.Volts = 3.3 - enable.Volts
		if part == "07" {
			check(.4)
		} else {
			check(0)
		}
		enable.Volts = 3.3 - enable.Volts
		supply.Volts = 0
		check(0)
	}
}

func TestHCDataPaths(t *testing.T) {
	// Each row gives the high inputs, the readback pins (LSB first) and
	// their expected logic levels. Other inputs are grounded.
	for _, v := range []struct {
		part          string
		high, outputs []int
		want          int
	}{
		{"42", []int{12, 15}, []int{1, 2, 3, 4, 5, 6, 7, 9, 10, 11}, 0x1ff},
		{"85", []int{3, 10, 9}, []int{5, 6, 7}, 2},
		{"85", []int{3, 15, 9}, []int{5, 6, 7}, 1},
		{"126", []int{10, 9}, []int{8}, 1},
		{"139", []int{2, 13}, []int{4, 5, 6, 7, 12, 11, 10, 9}, 0xbd},
		{"148", []int{10, 11, 12, 1, 2, 4}, []int{9, 7, 6, 14, 15}, 17},
		{"151", []int{9, 11, 14}, []int{5, 6}, 1},
		{"153", []int{2, 4, 12}, []int{7, 9}, 3},
		{"157", []int{1, 3, 13}, []int{4, 7, 9, 12}, 9},
		{"158", []int{2, 11}, []int{4, 7, 9, 12}, 10},
		{"238", []int{4, 6}, []int{15, 14, 13, 12, 11, 10, 9, 7}, 0},
		{"240", []int{4, 17}, []int{18, 16, 14, 12, 9, 7, 5, 3}, 125},
		{"244", []int{4, 17}, []int{18, 16, 14, 12, 9, 7, 5, 3}, 130},
		{"245", []int{1, 3, 9}, []int{18, 17, 16, 15, 14, 13, 12, 11}, 130},
		{"245", []int{18, 12}, []int{2, 3, 4, 5, 6, 7, 8, 9}, 65},
		{"251", []int{10, 2}, []int{5, 6}, 1},
		{"253", []int{14, 11}, []int{7, 9}, 2},
		{"257", []int{1, 6, 10}, []int{4, 7, 9, 12}, 6},
		{"258", []int{5, 14}, []int{4, 7, 9, 12}, 5},
		{"259", []int{1, 3, 13, 15}, []int{4, 5, 6, 7, 9, 10, 11, 12}, 32},
		{"373", []int{11, 3, 18}, []int{2, 5, 6, 9, 12, 15, 16, 19}, 129},
		{"540", []int{2, 9}, []int{18, 17, 16, 15, 14, 13, 12, 11}, 126},
		{"541", []int{2, 9}, []int{18, 17, 16, 15, 14, 13, 12, 11}, 129},
		{"573", []int{11, 2, 9}, []int{19, 18, 17, 16, 15, 14, 13, 12}, 129},
		{"688", []int{2, 3, 16, 15}, []int{19}, 0},
		{"688", []int{2, 3, 15}, []int{19}, 1},
	} {
		t.Run(v.part, func(t *testing.T) {
			f := newHCFixture(v.part)
			f.set(-1, v.high...)
			f.check(t, v.want, v.outputs...)
		})
	}
}

func TestHCClockEdges(t *testing.T) {
	for _, v := range []struct {
		part    string
		high    []int
		clock   int // negative for falling
		outputs []int
		want    int
	}{
		{"164", []int{1, 2, 9}, 8, []int{3, 4, 5, 6, 10, 11, 12, 13}, 1},
		{"174", []int{1, 4, 14}, 9, []int{2, 5, 7, 10, 12, 15}, 34},
		{"175", []int{1, 4, 13}, 9, []int{2, 7, 10, 15, 3, 6, 11, 14}, 105},
		{"192", []int{5, 11}, 4, []int{3, 2, 6, 7}, 9},
		{"193", []int{5, 11}, 4, []int{3, 2, 6, 7}, 15},
		{"194", []int{1, 9, 10, 3, 6}, 11, []int{15, 14, 13, 12}, 9},
		{"273", []int{1, 4, 17}, 11, []int{2, 5, 6, 9, 12, 15, 16, 19}, 66},
		{"374", []int{4, 17}, 11, []int{2, 5, 6, 9, 12, 15, 16, 19}, 66},
		{"393", nil, -13, []int{11, 10, 9, 8}, 1},
		{"574", []int{4, 9}, 11, []int{19, 18, 17, 16, 15, 14, 13, 12}, 132},
		{"4017", nil, 14, []int{3, 2, 4, 7, 10, 1, 5, 6, 9, 11}, 2},
		{"4040", nil, -10, []int{9, 7, 6, 5, 3, 2, 4, 13, 12, 14, 15, 1}, 1},
	} {
		t.Run(v.part, func(t *testing.T) {
			f := newHCFixture(v.part)
			f.set(-1, v.high...)
			p, level := v.clock, 0
			if p < 0 {
				p, level = -p, 1
			}
			f.set(level, p)
			f.Commit(&f.s)
			f.set(1-level, p)
			f.check(t, v.want, v.outputs...)
			f.check(t, v.want, v.outputs...)
		})
	}
}

func TestSevenSegmentJunctions(t *testing.T) {
	nodes := hcNodes(8)
	d := NewSevenSegment("D", nodes, 2)
	parts := []Component{d, NewVoltageSource("offset", nodes[7], Ground, 1.5)}
	for i := range 7 {
		parts = append(parts, NewVoltageSource(fmt.Sprint(i), nodes[i], nodes[7], 2))
	}
	c, err := New(1e-5, parts...)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Step(); err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		want := .01
		if i == 7 {
			want = -.07
		}
		if v, _ := c.Current("D", i); math.Abs(v-want) > 1e-8 {
			t.Fatal(i, v)
		}
	}
	c, err = New(1e-5, d, NewVoltageSource("V", nodes[0], Ground, 5))
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Step(); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Current("D", 0); math.Abs(v) > 1e-8 {
		t.Fatal("floating K", v)
	}
}

func TestHCAnalogMux(t *testing.T) {
	for _, v := range []struct {
		part              string
		z                 int
		selects, channels []int
	}{
		{"4051", 3, []int{11, 10, 9}, []int{13, 14, 15, 12, 1, 5, 2, 4}},
		{"4052", 3, []int{10, 9}, []int{1, 5, 2, 4}},
		{"4052", 13, []int{10, 9}, []int{12, 14, 15, 11}},
		{"4053", 14, []int{11}, []int{12, 13}},
		{"4053", 15, []int{10}, []int{2, 1}},
		{"4053", 4, []int{9}, []int{5, 3}},
	} {
		nodes := hcNodes(16)
		nodes[7] = Ground
		h := NewHC("U", "74HC"+v.part, nodes...)
		parts := []Component{h, NewVoltageSource("VCC", nodes[15], Ground, 5), NewVoltageSource("signal", nodes[v.z-1], Ground, 1.07)}
		var selects []*VoltageSource
		for _, p := range v.selects {
			s := NewVoltageSource(nodes[p-1], nodes[p-1], Ground, 0)
			selects = append(selects, s)
			parts = append(parts, s)
		}
		for _, p := range v.channels {
			parts = append(parts, NewResistor(nodes[p-1], nodes[p-1], Ground, 1000))
		}
		c, err := New(1e-5, parts...)
		if err != nil {
			t.Fatal(err)
		}
		for i := range v.channels {
			for j, s := range selects {
				s.Volts = 5 * float64(i>>j&1)
			}
			for range 2 {
				if err = c.Step(); err != nil {
					t.Fatal(err)
				}
			}
			for j, p := range v.channels {
				want := 0.
				if i == j {
					want = 1
				}
				if got, _ := c.PinVoltage("U", p-1); math.Abs(got-want) > 1e-6 {
					t.Fatal(v.part, p, got, want)
				}
			}
		}
	}
}

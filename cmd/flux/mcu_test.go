package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"flux/examples"
	"flux/internal/firmware"
	"flux/sim"
)

func controller(b *board, at point, source string, vin, gnd float64) []point {
	p := part{Kind: "mcu", At: at, Program: source}
	b.add(p)
	q := p.pins()
	b.add(part{Kind: "power", Value: vin, At: q[0]})
	b.add(part{Kind: "power", Value: gnd, At: q[15]})
	return q
}

func mcuDemo() board {
	b, err := readExample(examples.Files, "MCU blink.flx")
	if err != nil {
		panic(err)
	}
	return b
}

func TestMCUDemo(t *testing.T) {
	a := &app{}
	a.open(mcuDemo())
	defer a.sim.Close()
	if a.Parts[0].Program != firmware.Starter {
		t.Fatal("example program")
	}
	for i := range 1003 {
		a.once()
		if a.fault != nil {
			t.Fatal(a.fault)
		}
		high := i >= 1 && (i-1)%1000 < 500
		if (a.history[i][0] > 4.8) != high || (a.readings[a.index("D1")].alpha > 0) != high {
			t.Fatal(i, a.history[i])
		}
	}
}

func TestMCUDrivePower(t *testing.T) {
	b := blank()
	q := controller(&b, point{}, firmware.Starter, 4.5, 1.2)
	b.add(part{Kind: kindResistor, At: q[1].add(point{-2, 0}), Value: 300})
	b.add(part{Kind: "power", At: q[1].add(point{-4, 0}), Value: 1.2})
	s, err := b.build()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := s.models["MCU1"].(*sim.MCU)
	vin := s.models["P1"].(*sim.VoltageSource)
	step := func(n int) {
		t.Helper()
		for range n {
			if err := s.Step(); err != nil {
				t.Fatal(err)
			}
		}
	}
	step(1)
	if !m.Powered || !m.Pins[0].High || math.Abs(s.volts("MCU1/P0")) > 1e-8 {
		t.Fatal("uncommitted pin change")
	}
	step(1)
	i, _ := s.Current("MCU1", 0)
	if math.Abs(s.volts("MCU1/P0")-3) > .0001 || math.Abs(i-.0100033) > 1e-7 {
		t.Fatal(m.Inputs, i)
	}
	vin.Volts = 3.8
	step(1)
	if !m.Powered {
		t.Fatal("brownout hysteresis")
	}
	vin.Volts = 3.6
	step(2)
	if m.Powered || m.Pins[0].Mode != sim.Input || math.Abs(s.volts("MCU1/P0")) > 1e-8 {
		t.Fatal("failed brownout")
	}
	vin.Volts = 3.8
	step(2)
	if m.Powered {
		t.Fatal("premature boot")
	}
	vin.Volts = 6.2
	step(502)
	if m.Inputs.Micros != 5010 || m.Pins[0].High || s.volts("MCU1/P0") > .001 {
		t.Fatal("blink timing", m.Inputs)
	}
	s.Reset()
	step(2)
	if !m.Pins[0].High || m.Inputs.Micros != 10 || math.Abs(s.volts("MCU1/P0")-5*300./330) > .0001 {
		t.Fatal("reset")
	}
}

func TestMCUInputsPWM(t *testing.T) {
	b := blank()
	q := controller(&b, point{}, `function init()
    pinMode(0,INPUT_PULLUP)
    pinMode(1,INPUT_PULLDOWN)
    pinMode(2,OPEN_DRAIN)
    digitalWrite(2,HIGH)
    analogWrite(3,128)
    pinMode(4,OUTPUT)
    delayMicroseconds(20)
    assert(micros()==20 and millis()==0)
    assert(analogRead(0)>4.99 and analogRead(1)<0.01)
    assert(digitalRead(2)==HIGH)
    digitalWrite(2,LOW)
end
function loop()
    digitalWrite(4,digitalRead(5))
end`, 5, 0)
	b.add(part{Kind: kindResistor, Value: 10000, At: q[3].add(point{-2, 0})})
	b.add(part{Kind: "power", At: q[3].add(point{-4, 0}), Value: 5})
	b.add(part{Kind: "power", At: q[6], Value: 3.6})
	s, err := b.build()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	high := 0
	m := s.models["MCU1"].(*sim.MCU)
	for j := range 201 {
		if j == 5 {
			s.models["P4"].(*sim.VoltageSource).Volts = 2
		}
		if j == 10 {
			s.models["P4"].(*sim.VoltageSource).Volts = 1.4
		}
		if err := s.Step(); err != nil {
			t.Fatal(err)
		}
		if j > 0 && s.volts("MCU1/P3") > 4.99 {
			high++
		}
		if j > 3 && ((s.volts("MCU1/P4") > 2.5) != (j <= 10) || s.volts("MCU1/P2") > .02) {
			t.Fatal(j, m.Inputs, m.CPU.(*firmware.CPU).Error)
		}
	}
	if high != 100 {
		t.Fatal("PWM high samples", high)
	}
}

func TestMCUCommunication(t *testing.T) {
	b := blank()
	q := controller(&b, point{-7, 0}, `function init() pinMode(10, OUTPUT) end
function loop() digitalWrite(10, HIGH) end`, 5, 0)
	r := controller(&b, point{7, 0}, `function init() pinMode(1, OUTPUT) end
function loop() digitalWrite(1, digitalRead(0)) end`, 3.3, 0)
	b.add(part{Kind: "wire", At: q[11], End: r[1]})
	controller(&b, point{23, 0}, `function init() end function loop() while true do end end`, 5, 0)
	controller(&b, point{39, 0}, `function init() end function loop() error("halt") end`, 5, 0)
	a := &app{worker: newWorker()}
	defer a.worker.close()
	a.open(b)
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	defer a.sim.Close()
	for i := range 3 {
		a.once()
		receive(t, a)
		if v := a.sim.volts("MCU2/P1"); (v > 3.29) != (i == 2) || v > 3.31 {
			t.Fatal(i, v)
		}
	}
	if !strings.Contains(a.mcuData["MCU4"].Error, "halt") || a.mcuData["MCU3"].Error != "" {
		t.Fatal("failure isolation")
	}
	a.openEditor(0)
	a.submit(20)
	e := a.focusEditor
	e.anchor = len(e.src)
	e.insert(&a.Parts[0], firmware.Starter)
	a.program(e, true)
	receive(t, a)
	a.submit(2)
	receive(t, a)
	if a.mcuData["MCU1"].Micros != 10 || a.mcuData["MCU2"].Micros != 240 {
		t.Fatal("apply disturbed another MCU")
	}
	a.submit(maxBatch)
	a.restart()
	receive(t, a)
	if a.seconds != 0 || a.mcuData["MCU3"].powered {
		t.Fatal("stale worker")
	}
}

func TestMCUNestedScopeAndOverload(t *testing.T) {
	child := blank()
	q := controller(&child, point{}, firmware.Starter, 5, 0)
	child.add(part{Kind: "ground", At: q[1]})
	child.Channels[0] = "MCU1/P0"
	b := blank()
	b.add(part{Kind: "chip", Chip: &child})
	a := &app{}
	a.open(b)
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	defer a.sim.Close()
	a.enterChip(0)
	a.submit(3)
	if !a.mcuData["MCU1"].overload || a.readings[0].amps < .16 {
		t.Fatal("shorted driver", a.readings[0])
	}
	a.openEditor(0)
	e := a.focusEditor
	e.anchor = len(e.src)
	e.insert(&a.Parts[0], `function init() pinMode(13, OUTPUT) end
function loop() digitalWrite(13, HIGH) end`)
	a.program(e, true)
	a.pinIndex = 13
	a.channel(0)
	a.submit(2)
	if a.history[1][0] < 4.99 || a.mcuData["MCU1"].overload {
		t.Fatal("GPIO trace", a.history[1])
	}
	a.leaveChip()
	if len(a.editors) > 0 || !strings.Contains(a.Parts[0].Chip.Parts[0].Program, "13, HIGH") {
		t.Fatal("nested program")
	}
}

func TestMCUWindowsAndFiles(t *testing.T) {
	a := &app{}
	a.Layout(1360, 840)
	a.open(blank())
	for _, x := range []int{-7, 7} {
		a.choose("mcu")
		atGrid(a, point{x, 0})
		a.canvasClick(false)
		a.canvasClick(false)
		a.updateDrag(false)
		a.canvasClick(false)
	}
	if len(a.editors) != 2 || a.focusEditor.id != "MCU2" || a.partCount != 2 {
		t.Fatal("double click", len(a.editors))
	}
	e := a.editors[0]
	a.focusCode(e)
	e.start, e.drag = e.rect, "rb"
	e.dragTo(point{-50, -40}, a.canvas)
	if e.w != e.start.w-50 || e.h != e.start.h-40 {
		t.Fatal(e.rect)
	}
	e.start, e.drag = e.rect, "move"
	e.dragTo(point{-999, 999}, a.canvas)
	if e.x != left || e.y+e.h != header+a.canvas.h {
		t.Fatal(e.rect)
	}
	p := &a.Parts[0]
	e.insert(p, "bad(")
	a.program(e, true)
	if e.message == "" || p.Program != firmware.Starter {
		t.Fatal("invalid source applied")
	}
	e.history(p, false)
	if p.Draft != nil {
		t.Fatal("undo")
	}
	e.history(p, true)
	e.anchor, e.cursor = 0, len(e.src)
	e.insert(p, `function init() print("one") end
function loop() end`)
	a.program(e, true)
	e.insert(p, "\n-- draft")
	if p.Program == a.Parts[1].Program || p.Draft == nil || a.Parts[1].Draft != nil {
		t.Fatal("shared program")
	}
	a.selectOne(0)
	a.pinIndex = 13
	a.channel(4)
	a.copySelection()
	a.pasteAt(point{21, 0})
	if a.Parts[2].Draft == a.Parts[0].Draft || a.Parts[2].source() != a.Parts[0].source() {
		t.Fatal("copy")
	}
	for turn := range 4 {
		p := a.Parts[0]
		p.Turn, p.Mirrored = turn, true
		pins := p.pins()
		if len(pins) != 16 {
			t.Fatal("pin count")
		}
		count := map[point]int{}
		for _, q := range pins {
			count[q]++
		}
		if len(count) != 16 {
			t.Fatal("overlapping pins")
		}
	}
	b := blank()
	b.add(part{Kind: "chip", Chip: &a.board})
	path := filepath.Join(t.TempDir(), "mcu.flx")
	if err := b.saveTo(path); err != nil {
		t.Fatal(err)
	}
	got, err := loadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	a.open(got)
	a.enterChip(0)
	if a.Channels[4] != "MCU1/P13" || !strings.HasSuffix(a.Parts[0].source(), "-- draft") || !strings.Contains(a.Parts[0].Program, "one") {
		t.Fatal("round trip")
	}
	a.once()
	if a.fault != nil {
		t.Fatal(a.fault)
	}
}

func BenchmarkMCU(b *testing.B) {
	for _, n := range []int{1, 4, 8} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			board := blank()
			for i := range n {
				controller(&board, point{i * 12, 0}, "function init() end function loop() while true do end end", 5, 0)
			}
			s, err := board.build()
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			b.ReportAllocs()
			for b.Loop() {
				if err := s.Step(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

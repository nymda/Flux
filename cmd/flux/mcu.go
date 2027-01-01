package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"flux/internal/firmware"
	"flux/sim"
)

type mcuUI struct {
	editors     []*codeWindow
	focusEditor *codeWindow
	mcuData     map[string]mcuReading
	restartCPU  map[string]bool
}

type mcuReading struct {
	firmware.Status
	sim.Inputs
	pins                           [sim.GPIOCount]sim.GPIO
	powered, overload, overvoltage bool
}

func pinTrace(id string, pin int) string { return id + "/P" + strconv.Itoa(pin) }

func parsePinTrace(id string) (string, int, bool) {
	at := strings.LastIndex(id, "/P")
	if at < 1 {
		return "", 0, false
	}
	n, err := strconv.Atoi(id[at+2:])
	return id[:at], n, err == nil && n >= 0 && n <= 24
}

func (a *app) applyMCU(id, program string) {
	m := a.sim.models[id].(*sim.MCU)
	c := m.CPU.(*firmware.CPU)
	if c.Source != program || a.restartCPU[id] {
		m.Reset()
		c.Source = program
		delete(a.restartCPU, id)
	}
}

func (a *app) measureMCU(id string, m *sim.MCU) {
	if a.mcuData == nil {
		a.mcuData = map[string]mcuReading{}
	}
	r := mcuReading{Status: m.CPU.(*firmware.CPU).Status, Inputs: m.Inputs, pins: m.Pins, powered: m.Powered}
	r.overvoltage = a.sim.volts(m.ID) > 5.5
	for i := range m.Pins {
		amps, _ := a.sim.Current(m.ID, i+1)
		if math.Abs(amps) > .025 {
			r.overload = true
		}
	}
	prev := a.mcuData[id]
	if r.powered != prev.powered || r.Error != prev.Error || r.overload != prev.overload || r.overvoltage != prev.overvoltage {
		a.indicatorsChanged = true
	}
	a.mcuData[id] = r
}

func (r mcuReading) state(running bool) (string, ink) {
	switch {
	case r.Error != "":
		return "Error", red
	case !r.powered:
		return "Power off", muted
	case r.overload:
		return "Overcurrent", gold
	case r.overvoltage:
		return "VIN > 5.5 V", gold
	case !running:
		return "Paused", blue
	case r.Wake > r.Micros:
		return "Waiting", mint
	default:
		return "Running", mint
	}
}

func (a *app) mcuFace(dst *screen, p part, b rect, at point, pins []point, ghost bool) {
	if a.zoom <= .33 {
		return
	}
	u := a.grid()
	accent, _ := parseColor(p.displayColor())
	// Stagger the corner labels on adjacent sides in every orientation.
	inset := int(.95 * u)
	b.y += inset
	b.h -= 2 * inset
	for i, q := range pins {
		name, col := "P"+strconv.Itoa(i-1), soft
		switch i {
		case 0:
			name, col = "VIN", gold
		case len(pins) - 1:
			name, col = "GND", blue
		default:
			if a.selected >= 0 && a.Parts[a.selected].ID == p.ID && a.pinIndex == i-1 {
				col = mint
			}
		}
		a.drawPinLabel(dst, at, a.screen(q), name, col, b)
	}
	name := p.Text
	if name == "" {
		name = "MCU-14"
	}
	fitText(dst, name, at.X, at.Y-int(.42*u), .76*u, 4.4*u, rgb(accent))
	fitText(dst, p.ID, at.X, at.Y+int(.5*u), .58*u, 4.2*u, white)
	if !ghost {
		_, c := a.mcuData[p.ID].state(a.running)
		circle(dst, at.X, at.Y+int(1.38*u), max(2, int(.17*u)), c)
	}
}

func (a *app) mcuInspector(dst *screen, p part, x, y int) {
	a.textControl(dst, "text", "Name", p.Text, x, y, 158)
	a.iconButton(dst, x+189, y+29, "rotate", "Rotate  R", false, true, a.rotate)
	a.colorControl(dst, x, y+60)
	r := rect{x, y + 104, 206, 32}
	col := blueBg
	if a.action(r, "Double-click the MCU to edit Lua", func() { a.openEditor(a.selected) }) {
		col = raised
	}
	frame(dst, r, 6, col, blue)
	mid(dst, "Open Lua editor", x+103, r.y+16, 14, blue)
	a.mcuReadings(dst, p)
	for i := range sim.GPIOCount {
		r := rect{x + i%2*106, header + 361 + i/2*24, 101, 23}
		a.action(r, "Select GPIO for the scope", func() { a.pinIndex = i })
	}
	a.pinChannels(dst, x, header+563, pinTrace(p.ID, a.pinIndex))
}

func (a *app) pinChannels(dst *screen, x, y int, id string) {
	for i, c := range traceColors {
		r := rect{x + i%4*53, y + i/4*33, 47, 28}
		bgCol, outline := panel, border
		if a.action(r, "Toggle pin trace", func() { a.channel(i) }) {
			bgCol = raised
		}
		if a.Channels[i] == id {
			bgCol, outline = blueBg, c
		}
		frame(dst, r, 5, bgCol, outline)
		mid(dst, fmt.Sprintf("CH%d", i+1), r.x+23, r.y+14, 12, c)
	}
}

func (a *app) mcuReadings(dst *screen, p part) {
	x, y := a.w-right+20, header+286
	r := a.mcuData[p.ID]
	s := a.readings[a.selected]
	fill(dst, rect{x, y - 14, 208, 289}, panel)
	title, col := r.state(a.running)
	strong(dst, title, x, y, 14, col)
	number(dst, eng(float64(r.Micros)/1e6, "s"), x+206, y, 13, soft)
	txt(dst, "VIN", x, y+25, 13, muted)
	number(dst, eng(s.volts, "V"), x+87, y+25, 13, white)
	number(dst, eng(s.amps, "A"), x+206, y+25, 13, white)
	strong(dst, "GPIO (V)", x, y+55, 11, muted)
	number(dst, eng(s.power, "W"), x+206, y+55, 12, muted)
	for i, pin := range r.pins {
		x, y := x+i%2*106, y+86+i/2*24
		mode := [...]string{"IN", "UP", "DN", "OUT", "OD", "ADC"}[pin.Mode]
		if pin.PWM != 0 {
			mode = "PWM"
		}
		if a.pinIndex == i {
			box(dst, rect{x, y - 11, 101, 23}, 4, blueBg)
		}
		txt(dst, strconv.Itoa(i), x+4, y, 12, soft)
		txt(dst, mode, x+23, y, 11, muted)
		c := soft
		if r.High[i] {
			c = mint
		}
		number(dst, fmt.Sprintf("%.2f", r.Volts[i]), x+97, y, 12, c)
	}
	strong(dst, fmt.Sprintf("SCOPE - GPIO %d", a.pinIndex), x, header+545, 11, muted)
}

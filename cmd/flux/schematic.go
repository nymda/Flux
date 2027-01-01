package main

import (
	"fmt"
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// The library, inspector, placement preview, and schematic use the same
// symbols. A local drawing unit is one grid interval.
func symbol(dst *screen, p part, x, y int, u float64, c, lead ink, alpha uint8) {
	leadPainter{}.symbol(dst, p, x, y, u, c, lead, alpha)
}

func (paint leadPainter) symbol(dst *screen, p part, x, y int, u float64, c, lead ink, alpha uint8) {
	if hcParts[p.Kind] != nil {
		frame(dst, rect{x - 7, y - 11, 14, 22}, 3, bar, c)
		circle(dst, x, y-11, 3, bar)
		for i := -8; i <= 8; i += 4 {
			line(dst, c, 1.5, x-11, y+i, x-7, y+i)
			line(dst, c, 1.5, x+7, y+i, x+11, y+i)
		}
		return
	}
	w := float32(2.3)
	if u < 13 {
		w = 1.55
	}
	pos := func(a, b float64) (float32, float32) {
		if p.Mirrored {
			b = -b
		}
		for range p.Turn % 4 {
			a, b = -b, a
		}
		return float32(float64(x) + a*u), float32(float64(y) + b*u)
	}
	draw := func(col ink, coords ...float64) {
		px, py := pos(coords[0], coords[1])
		for i := 2; i < len(coords); i += 2 {
			nx, ny := pos(coords[i], coords[i+1])
			segment(dst, px, py, nx, ny, w, col)
			px, py = nx, ny
		}
	}
	l := func(coords ...float64) { draw(c, coords...) }
	dot := func(a, b, r float64) {
		cx, cy := pos(a, b)
		disk(dst, cx, cy, float32(r*u), 0, c)
	}
	pin := func(a, b, innerX, innerY float64) {
		px, py := pos(a, b)
		bx, by := pos(innerX, innerY)
		q := p.At.add(p.orientation().apply(point{int(a), int(b)}))
		paint.draw(dst, q, px, py, bx, by, w, lead)
	}
	leads := func(d float64) { pin(-2, 0, -d, 0); pin(2, 0, d, 0) }
	if p.Kind == "photoresistor" || p.Kind == "photodiode" {
		for _, a := range [...]float64{-.62, .04} {
			l(a-.53, -1.41, a, -.83)
			l(a-.32, -.87, a, -.83, a-.02, -1.15)
		}
	}
	switch p.Kind {
	case sevenSegment:
		for _, s := range digitBars {
			l(s[0]*.29, s[1]*.29, s[2]*.29, s[3]*.29)
		}
	case "label", "probe", "ammeter", "nodeMeter", "voltmeter", "nodeVoltmeter", "nodeProbe", "port":
		s := "T"
		switch p.Kind {
		case "probe", "nodeProbe":
			s = "CH"
		case "ammeter", "nodeMeter":
			s = "A"
		case "voltmeter", "nodeVoltmeter":
			s = "V"
		case "port":
			s = "P"
		}
		if p.twoPinMeter() {
			leads(1.25)
		} else if p.Kind != "label" {
			draw(lead, 0, .95, 0, 1.85)
		}
		frame(dst, rect{x - 12, y - 8, 24, 16}, 4, panel, c)
		mid(dst, s, x, y, 11, c)
	case "mcu":
		for _, v := range []float64{-.9, -.3, .3, .9} {
			for _, s := range []float64{-1, 1} {
				l(s*1.35, v, s*1.92, v)
				l(v, s*1.35, v, s*1.92)
			}
		}
		l(-1.35, -1.35, 1.35, -1.35, 1.35, 1.35, -1.35, 1.35, -1.35, -1.35)
		mid(dst, "uC", x, y, 11, c)
	case "chip":
		for _, v := range []float64{-.6, .6} {
			l(-1.9, v, -1.25, v)
			l(1.25, v, 1.9, v)
			l(v, -1.9, v, -1.25)
			l(v, 1.25, v, 1.9)
		}
		l(-1.25, -1.25, 1.25, -1.25, 1.25, 1.25, -1.25, 1.25, -1.25, -1.25)
		dot(-.6, -.6, .22)
	case "wire":
		icon(dst, "wire", x, y, c)
	case kindResistor, "photoresistor", "thermistor":
		leads(1.3)
		l(-1.3, 0, -1.08, -.4, -.65, .4, -.22, -.4, .22, .4, .65, -.4, 1.08, .4, 1.3, 0)
		if p.Kind == "thermistor" {
			l(-1.15, .82, -.7, .82, .7, -.82)
			l(.78, -.75, 1.16, -.75)
		}
	case "pot":
		leads(1)
		pin(0, 2, 0, 1)
		disk(dst, float32(x), float32(y), float32(u), w, c)
		sin, cos := math.Sincos(math.Pi * p.Wiper)
		l(0, 1, 0, 0, -cos, -sin)
		dot(0, 0, .13)
		dot(-cos, -sin, .12)
	case kindCapacitor:
		leads(.22)
		l(-.22, -.82, -.22, .82)
		l(.22, -.82, .22, .82)
	case kindInductor:
		leads(1.4)
		px, py := pos(-1.4, 0)
		for j := range 4 {
			for k := 1; k <= 12; k++ {
				ang := math.Pi * float64(k) / 12
				nx, ny := pos(-1.05+.7*float64(j)-.35*math.Cos(ang), -.67*math.Sin(ang))
				segment(dst, px, py, nx, ny, w, c)
				px, py = nx, ny
			}
		}
	case "transformer":
		for _, side := range [...]float64{-1, 1} {
			pin(2*side, -1, .94*side, -1)
			pin(2*side, 1, .94*side, 1)
			dot(1.17*side, -.75, .1)
			l(.14*side, -1.12, .14*side, 1.12)
			px, py := pos(.94*side, -1)
			for j := range 4 {
				for k := 1; k <= 10; k++ {
					t := math.Pi * float64(k) / 10
					nx, ny := pos(side*(.94-.54*math.Sin(t)), -.75+.5*float64(j)-.25*math.Cos(t))
					segment(dst, px, py, nx, ny, w, c)
					px, py = nx, ny
				}
			}
		}
	case "relay":
		pin(-2, -1, -.86, -1)
		pin(-2, 1, -.86, 1)
		l(-.86, -1, -.86, -.67)
		l(-.86, 1, -.86, .67)
		l(-1.21, -.67, -.51, -.67, -.51, .67, -1.21, .67, -1.21, -.67)
		l(-.51, 0, -.29, 0)
		pin(0, 2, 0, 0)
		dot(0, 0, .12)
		for _, v := range [...]float64{-1, 1} {
			pin(2, v, 1.15, v)
			dot(1.15, v, .13)
		}
		if alpha > 0 {
			l(0, 0, 1.15, 1)
		} else {
			l(0, 0, 1.15, -1)
		}
	case "sparkGap":
		leads(.48)
		for _, side := range [...]float64{-1, 1} {
			l(.48*side, -.64, .48*side, .64)
			dot(.38*side, 0, .17)
		}
		if alpha > 0 {
			draw(gold, -.32, 0, .03, -.28, -.06, .26, .32, 0)
		}
	case "pulse", kindDCSource, "sine":
		leads(.94)
		disk(dst, float32(x), float32(y), float32(u*.94), w, c)
		if p.Kind == "sine" {
			px, py := pos(0, .64)
			for i := 1; i <= 20; i++ {
				t := float64(i) / 20
				nx, ny := pos(-.34*math.Sin(2*math.Pi*t), .64-1.28*t)
				segment(dst, px, py, nx, ny, w, c)
				px, py = nx, ny
			}
		} else if p.Kind == "pulse" {
			l(.25, .58, .25, .3, -.25, .3, -.25, -.3, .25, -.3, .25, -.58)
		} else {
			l(-.38, -.22, -.38, .22)
			l(-.6, 0, -.16, 0)
			l(.38, -.22, .38, .22)
		}
	case "switch", "button":
		leads(.86)
		dot(-.86, 0, .145)
		dot(.86, 0, .145)
		if p.Kind == "button" {
			d := -.42
			if p.Closed {
				d = 0
			}
			l(-1, d, 1, d)
			l(0, d, 0, d-.44)
			l(-.45, d-.44, .45, d-.44)
		} else if p.Closed {
			l(-.86, 0, .86, 0)
		} else {
			l(-.86, 0, .68, -.74)
		}
	case "ground":
		pin(0, 0, 0, .85)
		l(-.65, .85, .65, .85)
		l(-.42, 1.12, .42, 1.12)
		l(-.18, 1.39, .18, 1.39)
	case "power":
		pin(0, 0, 0, -.85)
		l(-.55, -.85, .55, -.85, 0, -1.5, -.55, -.85)
	case "lamp":
		leads(.9)
		r := float32(.9 * u)
		if alpha > 0 {
			glow := rgb(0xffcf62)
			glow.A = alpha
			disk(dst, float32(x), float32(y), r, 0, glow)
		}
		disk(dst, float32(x), float32(y), r, w, c)
		filament := c
		if alpha > 0 {
			filament = ink{R: 255, G: 255, B: 255 - alpha/3, A: 255}
		}
		l(-.9, 0, -.68, 0, -.48, .26)
		l(.9, 0, .68, 0, .48, .26)
		draw(filament, -.48, .26, -.32, -.26, -.16, .19, 0, -.26, .16, .19, .32, -.26, .48, .26)
	case "LED":
		leads(.78)
		r := float32(.78 * u)
		if alpha > 0 {
			value, _ := parseColor(p.ledColor())
			color := rgb(value)
			color.A = alpha
			disk(dst, float32(x), float32(y), r, 0, color)
		}
		disk(dst, float32(x), float32(y), r, w, c)
	case "ideal", "opamp", "comparator":
		pin(-2, -1, -1.3, -1)
		pin(-2, 1, -1.3, 1)
		pin(2, 0, 1.35, 0)
		l(-1.3, -1.55, 1.35, 0, -1.3, 1.55, -1.3, -1.55)
		l(-1.09, -.84, -.68, -.84)
		l(-.885, -1.045, -.885, -.635)
		l(-1.09, .84, -.68, .84)
		if p.Kind == "comparator" {
			l(-.57, .26, -.12, .26, -.12, -.26, .32, -.26)
		}
		if p.Kind == "opamp" || p.Chip != nil {
			pin(0, -2, 0, -.79)
			pin(0, 2, 0, .79)
		} else if p.Kind == "ideal" {
			l(-.15, 0, -.4, -.22, -.61, -.18, -.67, 0, -.61, .18, -.4, .22, .1, -.22, .31, -.18, .37, 0, .31, .18, .1, .22, -.15, 0)
		}
	case "DFF", "SR", "JK":
		l(-1.25, -1.45, 1.25, -1.45, 1.25, 1.45, -1.25, 1.45, -1.25, -1.45)
		for _, s := range []float64{-1, 1} {
			l(-2, s*.85, -1.25, s*.85)
			l(1.25, s*.85, 2, s*.85)
		}
		if p.Kind != "SR" {
			l(-1.25, -.35, -.8, 0, -1.25, .35)
		}
		if p.Kind == "DFF" {
			mid(dst, "D", x+2, y, 10, c)
		} else {
			mid(dst, p.Kind, x+1, y, 9, c)
		}
	case "TRI", "TG":
		pin(-2, -1, -1.55, -1)
		l(-1.55, -1, -1.55, 0, -1.1, 0)
		pin(-2, 1, -1.45, 1)
		l(-1.45, 1, -1.45, 1.45, -.58, 1.45, -.58, .95)
		l(-1.1, -1.28, 1.1, 0, -1.1, 1.28, -1.1, -1.28)
		if p.Kind == "TG" {
			l(1.1, -1.28, -1.1, 0, 1.1, 1.28, 1.1, -1.28)
		}
		pin(2, 0, 1.1, 0)
		pin(0, -2, 0, -.64)
		pin(0, 2, 0, .64)
	case "BUF", "NOT", "AND", "NAND", "OR", "NOR", "XOR", "XNOR", "Schmitt":
		// Conventional gate outlines. All coordinates rotate with the pins.
		tip := 1.05
		reach := 2.0
		if p.Chip != nil {
			if p.Chip.WidePins {
				reach = 4
			}
			// Intersect the supply leads with the outline at local x=0.
			edge := 1.04
			switch p.Kind {
			case "BUF", "NOT", "Schmitt":
				edge = .60
			case "AND", "NAND":
				edge = 1.24
			}
			pin(0, -reach, 0, -edge)
			pin(0, reach, 0, edge)
		}
		curve := func(ax, ay, bx, by, cx, cy float64) {
			px, py := pos(ax, ay)
			for i := 1; i <= 12; i++ {
				t := float64(i) / 12
				v := 1 - t
				nx, ny := pos(v*v*ax+2*t*v*bx+t*t*cx, v*v*ay+2*t*v*by+t*t*cy)
				segment(dst, px, py, nx, ny, w, c)
				px, py = nx, ny
			}
		}
		switch p.Kind {
		case "BUF", "NOT", "Schmitt":
			pin(-reach, 0, -1.1, 0)
			l(-1.1, -1.23, tip, 0, -1.1, 1.23, -1.1, -1.23)
			if p.Kind == "Schmitt" {
				l(-.8, .34, -.16, .34, -.16, -.34, .12, -.34)
				l(-.52, .34, -.52, -.34, -.16, -.34)
			}
		case "AND", "NAND":
			pin(-reach, -1, -1.18, -1)
			pin(-reach, 1, -1.18, 1)
			l(-.2, -1.25, -1.18, -1.25, -1.18, 1.25, -.2, 1.25)
			curve(-.2, -1.25, tip, -1.25, tip, 0)
			curve(tip, 0, tip, 1.25, -.2, 1.25)
		default:
			pin(-reach, -1, -1, -1)
			pin(-reach, 1, -1, 1)
			curve(-1.16, -1.28, .35, -1.28, tip, 0)
			curve(tip, 0, .35, 1.28, -1.16, 1.28)
			curve(-1.16, -1.28, -.34, 0, -1.16, 1.28)
			if p.Kind == "XOR" || p.Kind == "XNOR" {
				curve(-1.47, -1.28, -.65, 0, -1.47, 1.28)
			}
		}
		switch p.Kind {
		case "NOT", "NAND", "NOR", "XNOR":
			cx, cy := pos(tip+.235, 0)
			disk(dst, cx, cy, float32(.235*u), w, c)
			tip += .47
		}
		pin(reach, 0, tip, 0)
	case "triac", "diac":
		leads(.62)
		l(-.62, -.83, -.62, .83, .62, .4, -.62, 0)
		l(.62, .83, .62, -.83, -.62, -.4, .62, 0)
		if p.Kind == "triac" {
			pin(1, 2, 1, 1.2)
			l(.62, .8, 1, 1.2)
		}
	case "rectifier", "zener", "schottky", "photodiode", "thyristor":
		leads(.56)
		l(-.56, -.64, -.56, .64, .56, 0, -.56, -.64)
		if p.Kind == "thyristor" {
			pin(1, 2, 1, 1.06)
			l(.56, .62, 1, 1.06)
		}
		switch p.Kind {
		case "zener":
			l(.16, -.88, .56, -.64, .56, .64, .96, .88)
		case "schottky":
			l(.13, -.43, .13, -.78, .56, -.78, .56, .78, .99, .78, .99, .43)
		default:
			l(.56, -.64, .56, .64)
		}
	case "NMOS", "PMOS", "NPN", "PNP":
		pin(0, -2, 0, -1.15)
		pin(0, 2, 0, 1.15)
		pin(-2, 0, -1, 0)
		if p.Kind == "NMOS" || p.Kind == "PMOS" {
			l(-1, -.8, -1, .8)
			l(-.57, -.87, -.57, .87)
			l(0, -1.15, 0, -.66, -.57, -.66)
			l(0, 1.15, 0, .66, -.57, .66)
			l(-.57, 0, .28, 0, .28, .85, 0, .85)
			if p.Kind == "PMOS" {
				l(-.27, -.23, .08, 0, -.27, .23)
			} else {
				l(-.04, -.23, -.39, 0, -.04, .23)
			}
		} else {
			l(-1, -.85, -1, .85)
			l(0, -1.15, -1, -.42)
			l(0, 1.15, -1, .42)
			if p.Kind == "PNP" {
				l(-.4, .55, -.84, .55, -.7, .95)
			} else {
				l(-.13, .61, -.13, 1.06, -.58, 1.06)
			}
		}
	}
}

// Pin and junction counts stay unchanged across animated frames. While
// dragging, use the preview geometry without replacing the saved counts.
func (a *app) nodeCounts() map[point]int {
	if !a.dragging && a.nodes != nil {
		return a.nodes
	}
	nodes := map[point]int{}
	for _, q := range a.Junctions {
		nodes[q] = 0
	}
	for _, p := range a.Parts {
		for _, q := range p.pins() {
			nodes[q]++
		}
	}
	for _, p := range a.Parts {
		if p.Kind != "wire" {
			continue
		}
		if !a.dragging && a.sim.flow != nil {
			spans := a.sim.flow.spans[a.prefix+p.ID]
			for j := 1; j < len(spans); j++ {
				nodes[spans[j].from] += 2
			}
			continue
		}
		for q := range nodes {
			if q != p.At && q != p.End && p.touches(q) {
				nodes[q] += 2
			}
		}
	}
	if !a.dragging {
		a.nodes = nodes
	}
	return nodes
}

func (a *app) drawBoard(dst *screen) {
	r := a.canvas
	dst = dst.SubImage(image.Rect(r.x, r.y, r.x+r.w, r.y+r.h)).(*screen)
	fill(dst, r, bg)
	u := a.grid()
	center := a.center()
	gridColor := rgb(0x293447)
	if a.zoom > 0.33 {
		for x := math.Mod(float64(center.X-r.x), u); x < float64(r.w); x += u {
			for y := math.Mod(float64(center.Y-r.y), u); y < float64(r.h); y += u {
				fill(dst, rect{r.x + int(math.Round(x)) - 1, r.y + int(math.Round(y)) - 1, 2, 2}, gridColor)
			}
		}
	}
	var nodes map[point]int
	if a.zoom > .33 {
		nodes = a.nodeCounts()
	}
	for i, p := range a.Parts {
		if p.Kind != "wire" {
			continue
		}
		clr := p.wireInk()
		if a.picked(i) {
			b, k, e := a.screen(p.At), a.screen(p.corner()), a.screen(p.End)
			line(dst, rgb(0x38558a), 8, b.X, b.Y, k.X, k.Y, e.X, e.Y)
		}
		if !a.dragging && a.sim.flow != nil && a.readings[i].moving {
			for _, span := range a.sim.flow.spans[a.prefix+p.ID] {
				start, end := a.screen(span.from), a.screen(span.to)
				if span.moving() {
					wireBands(dst, float32(start.X), float32(start.Y), float32(end.X), float32(end.Y), clr, span.phase, a.readings[i].volts)
				} else {
					line(dst, clr, 2.35, start.X, start.Y, end.X, end.Y)
				}
			}
		} else {
			a.drawWire(dst, p, clr)
		}
	}
	for i, p := range a.Parts {
		if p.Kind == "wire" {
			continue
		}
		if p.Kind == "button" {
			p.Closed = a.held == p.ID
		}
		if p.badge() || p.isPackage() {
			a.drawObject(dst, p, a.picked(i), false, a.readings[i])
		} else {
			a.component(dst, p, a.picked(i), false, a.readings[i].alpha)
		}
	}
	for q, n := range nodes {
		v := a.screen(q)
		switch {
		case n > 2:
			circle(dst, v.X, v.Y, 5, a.junctionInk(q))
		case n == 1:
			circle(dst, v.X, v.Y, 4, bg)
			ring(dst, v.X, v.Y, 4, 1.6, gold)
		case a.tool == "wire":
			circle(dst, v.X, v.Y, 4, a.junctionInk(q))
		}
	}
	if a.selected >= 0 && a.group == nil && a.Parts[a.selected].Kind == "wire" && a.tool == "select" {
		for _, q := range a.Parts[a.selected].pins() {
			v := a.screen(q)
			frame(dst, rect{v.X - 5, v.Y - 5, 11, 11}, 3, blueBg, blue)
		}
	}
	if ch := a.legendAt(a.mx, a.my); ch >= 0 {
		id := a.Channels[ch]
		if base, _, ok := parsePinTrace(id); ok {
			id = base
		}
		if i := a.index(id); i >= 0 {
			a.highlightTrace(dst, a.Parts[i], traceColors[ch])
		}
	}
	if a.boxing {
		b := a.boxRect()
		shape(dst, float32(b.x)+float32(b.w)/2, float32(b.y)+float32(b.h)/2, float32(b.w)/2, float32(b.h)/2, 0, 0, 1, 0, ink{R: 105, G: 156, B: 255, A: 38})
		line(dst, blue, 1.5, b.x, b.y, b.x+b.w, b.y, b.x+b.w, b.y+b.h, b.x, b.y+b.h, b.x, b.y)
		return
	}
	if !r.contains(a.mx, a.my) || a.menu || a.dragging || a.wireHandle() != 0 {
		return
	}
	q := a.snap()
	v := a.screen(q)
	switch a.tool {
	case "paste":
		for _, p := range a.clipboard {
			if p.Kind == "wire" {
				a.drawWire(dst, p.placed(q, a.orientation), p.wireInk())
			}
		}
		for _, p := range a.clipboard {
			if p.Kind != "wire" {
				a.component(dst, p.placed(q, a.orientation), false, true, 0)
			}
		}
	case "wire":
		if a.start != nil {
			a.drawWire(dst, part{At: *a.start, End: q, Turn: a.turn}, blue)
		}
		ring(dst, v.X, v.Y, 6, 2, blue)
	case "select":
		if _, pin := a.hit(); pin {
			ring(dst, v.X, v.Y, 6, 2, blue)
		}
	case "pan":
	default:
		p := a.previewPart(q)
		a.component(dst, p, false, true, 0)
	}
}
func (a *app) highlightTrace(dst *screen, p part, c ink) {
	tint := c
	tint.A = 48
	if p.Kind == "wire" {
		b, k, e := a.screen(p.At), a.screen(p.corner()), a.screen(p.End)
		line(dst, tint, 12, b.X, b.Y, k.X, k.Y, e.X, e.Y)
		line(dst, c, 4, b.X, b.Y, k.X, k.Y, e.X, e.Y)
		for _, q := range []point{b, e} {
			ring(dst, q.X, q.Y, 6, 2, c)
		}
		return
	}
	r := a.bodyBounds(p)
	x, y := float32(r.x)+float32(r.w)/2, float32(r.y)+float32(r.h)/2
	w, h := float32(r.w)/2+6, float32(r.h)/2+6
	shape(dst, x, y, w, h, 7, 0, 1, 0, tint)
	shape(dst, x, y, w, h, 7, 2.5, 1, 0, c)
}

func (a *app) drawWire(dst *screen, p part, c ink) {
	b, k, e := a.screen(p.At), a.screen(p.corner()), a.screen(p.End)
	line(dst, c, 2.35, b.X, b.Y, k.X, k.Y, e.X, e.Y)
}

func (a *app) component(dst *screen, p part, selected, ghost bool, alpha uint8) {
	gate := p.gateKind()
	if p.badge() || p.isPackage() || p.Kind == "mcu" || (p.Kind == "chip" && gate == "") {
		a.drawObject(dst, p, selected, ghost, reading{})
		return
	}
	at := a.screen(p.At)
	u := a.grid()
	size := func(f float64) int { return int(math.Round(u * f)) }
	x, y := at.X, at.Y
	clr, lead := white, mint
	output := p.hasOutput() || gate != ""
	transistor := p.Kind == "NPN" || p.Kind == "PNP" || p.Kind == "NMOS" || p.Kind == "PMOS"
	gated := p.Kind == "thyristor" || p.Kind == "triac"
	isolated := p.Kind == "transformer" || p.Kind == "relay"
	photo := p.Kind == "photoresistor" || p.Kind == "photodiode"
	vertical := (p.Turn%2 == 1) != transistor
	if selected || ghost {
		clr = blue
		w, h := size(1.72), size(1.05)
		if transistor {
			h = size(1.56)
		} else if p.Kind == "pot" || gated || isolated || photo {
			w, h = size(1.55), size(1.55)
		} else if output {
			w, h = size(1.74), size(1.79)
		}
		if vertical {
			w, h = h, w
		}
		r := rect{x - w, y - h, 2 * w, 2 * h}
		if p.Kind == "ground" || p.Kind == "power" {
			r = a.bodyBounds(p)
		}
		frame(dst, r, 8, rgb(0x17243c), rgb(0x526fab))
	}
	if gate != "" {
		glyph := p
		glyph.Kind = gate
		a.leadPainter(p, ghost).symbol(dst, glyph, x, y, u, clr, lead, alpha)
		a.gateLabels(dst, p, selected, ghost)
		return
	}
	a.leadPainter(p, ghost).symbol(dst, p, x, y, u, clr, lead, alpha)
	if selected || ghost {
		for i, q := range p.pins() {
			v := a.screen(q)
			circle(dst, v.X, v.Y, 4, bg)
			ring(dst, v.X, v.Y, 4, 1.8, blue)
			if p.Kind == "LED" || p.Kind == "pot" || p.Kind == "pulse" || output || gated || isolated || p.Kind == "photodiode" {
				dx, dy := 12, -12
				if v.X < x {
					dx = -dx
				}
				if v.Y > y {
					dy = -dy
				}
				names := [5]string{"A", "K"}
				switch p.Kind {
				case "thyristor":
					names = [5]string{"A", "K", "G"}
				case "triac":
					names = [5]string{"MT2", "MT1", "G"}
				case "transformer":
					names = [5]string{"P1", "P2", "S1", "S2"}
				case "relay":
					names = [5]string{"A1", "A2", "COM", "NC", "NO"}
				}
				if p.Kind == "relay" && i == 2 {
					// COM sits between the other contacts, outside the body.
					d := q.sub(p.At)
					dx, dy = 20, 14
					if d.X != 0 {
						dx = 10 * d.X
					} else {
						dy = 7 * d.Y
					}
				} else if isolated || gated {
					// Keep labels clear of the usual straight wire extensions.
					d := q.sub(p.At)
					if abs(d.X) == 2 {
						dx = -d.X * 6
						dy = 13
						if d.Y <= 0 {
							dy = -13
						}
					} else {
						dx = 19
						if d.X < 0 {
							dx = -19
						}
						dy = -d.Y * 5
					}
				}
				if p.Kind == "pot" {
					names = [5]string{"A", "W", "B"}
				}
				if p.Kind == "pulse" {
					names = [5]string{"+", "-"}
				}
				if output {
					names = [5]string{"Y", "A", "B"}
					if p.Kind == "ideal" || p.Kind == "opamp" || p.Kind == "comparator" {
						names = [5]string{"Out", "+", "-", "VS+", "VS-"}
					}
					d := q.sub(p.At)
					if abs(d.X) == 2 {
						dx = 0
						dy = -13
					} else {
						dx = 18
						dy = 0
					}
				}
				mid(dst, names[i], v.X+dx, v.Y+dy, 12, soft)
			}
		}
	} else if p.Kind == "opamp" {
		for i, name := range []string{"VS+", "VS-"} {
			v := a.screen(p.pins()[i+3])
			if vertical {
				v.Y -= 12
			} else {
				v.X += 18
			}
			mid(dst, name, v.X, v.Y, 11, muted)
		}
	}
	if ghost || p.Kind == "ground" {
		return
	}
	if p.Kind == "power" {
		if a.zoom > .33 {
			center := a.screen(p.bodyCenter())
			if p.Turn%2 == 0 {
				strong(dst, eng(p.Value, "V"), center.X+size(.88), center.Y, max(11, size(.58)), clr)
			} else {
				mid(dst, eng(p.Value, "V"), center.X, center.Y-size(1.1), max(11, size(.58)), clr)
			}
		}
		return
	}
	value := eng(p.Value, library[p.Kind].unit)
	if output {
		value = "Ideal " + p.Kind
	}
	switch p.Kind {
	case "transformer":
		value = fmt.Sprintf("%.0f:%.0f", p.Value, p.SecondaryTurns)
	case "lamp":
		value += "  " + eng(p.Watts, "W")
	case "thermistor":
		value = fmt.Sprintf("%g C", p.Celsius)
	case "photoresistor", "photodiode":
		value = eng(p.Lux, "lx")
	case "sine", "pulse":
		value += "  " + eng(p.Frequency, "Hz")
	case "ideal":
		value = "Ideal"
	case "opamp":
		value = ""
	case "comparator":
		value = "Comparator"
	case "switch":
		value = "Open"
		if p.Closed {
			value = "Closed"
		}
	case "button":
		value = "Push"
		if p.Closed {
			value = "Held"
		}
	case "NPN", "PNP", "NMOS", "PMOS":
		value = p.Kind
	}
	align := text.AlignCenter
	tx, ty := x, y-max(size(1.8), 40)
	if output {
		ty = y - max(size(3.1), size(1.8)+35)
		if vertical {
			tx, ty, align = x+size(2.1), y-10, text.AlignStart
		}
		if p.Kind == "opamp" {
			tx, ty, align = x-size(1.25), y-max(27, size(2.2)), text.AlignEnd
		}
	} else if p.Kind == "pot" || gated || p.Kind == "relay" || photo {
		d := p.orientation().apply(point{0, 1})
		if photo {
			d = p.orientation().apply(point{0, -1})
		}
		gap := max(size(1.85), 32)
		switch {
		case d.X < 0:
			tx, ty, align = x+gap, y-10, text.AlignStart
		case d.X > 0:
			tx, ty, align = x-gap, y-10, text.AlignEnd
		case d.Y < 0:
			ty = y + gap
		default:
			ty = y - gap - 20
		}
	} else if p.Kind == "transformer" {
		if vertical {
			tx, ty, align = x+max(size(1.85), 38), y-10, text.AlignStart
		} else {
			ty = y - max(size(2.45), 54)
		}
	} else if vertical {
		tx, ty, align = x+size(1.4), y-10, text.AlignStart
		if p.Kind == "pulse" || p.Kind == kindDCSource || p.Kind == "sine" || p.Kind == "LED" {
			tx, align = x-size(1.38), text.AlignEnd
		}
	} else if p.Kind == "button" || p.Kind == "lamp" || p.Kind == kindDCSource || p.Kind == "pulse" || p.Kind == "sine" || selected {
		ty = y - max(size(2.32), 48)
	}
	fontSize := max(12, min(16, size(.62)))
	if a.zoom > .33 {
		// Keep legends between rows of resistors stacked on DIP pitch.
		if p.Kind == kindResistor && !vertical {
			for _, dy := range [...]int{-2, 2} {
				if a.nodes[p.At.add(point{-2, dy})] > 0 && a.nodes[p.At.add(point{2, dy})] > 0 {
					fitText(dst, p.ID+" "+value, x, y-size(1), .49*u, 3.8*u, soft)
					return
				}
			}
		}
		label(dst, p.ID, tx, ty, fontSize, clr, bold, align)
		label(dst, value, tx, ty+fontSize+4, fontSize-1, soft, regular, align)
	}
	if transistor {
		names := [3]string{"C", "B", "E"}
		if p.Kind == "NMOS" || p.Kind == "PMOS" {
			names = [3]string{"D", "G", "S"}
		}
		for i, q := range p.pins() {
			v := a.screen(q)
			mid(dst, names[i], v.X-10, v.Y-10, 11, muted)
		}
	}
}

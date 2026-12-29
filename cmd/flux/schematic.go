package main

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// The library, inspector, placement preview, and schematic use the same
// symbols. A local drawing unit is one grid interval.
func symbol(dst *screen, p part, x, y int, u float64, c, lead ink, alpha uint8) {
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
	leads := func(d float64) { draw(lead, -2, 0, -d, 0); draw(lead, d, 0, 2, 0) }
	switch p.Kind {
	case "label", "probe", "ammeter", "voltmeter", "port":
		s := "T"
		switch p.Kind {
		case "probe":
			s = "CH"
		case "ammeter":
			s = "A"
		case "voltmeter":
			s = "V"
		case "port":
			s = "P"
		}
		if p.Kind != "label" {
			draw(lead, 0, .95, 0, 1.85)
		}
		frame(dst, rect{x - 12, y - 8, 24, 16}, 4, panel, c)
		mid(dst, s, x, y, 11, c)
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
	case kindResistor:
		leads(1.3)
		l(-1.3, 0, -1.08, -.4, -.65, .4, -.22, -.4, .22, .4, .65, -.4, 1.08, .4, 1.3, 0)
	case "pot":
		leads(1)
		draw(lead, 0, 2, 0, 1)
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
		draw(lead, 0, 0, 0, .85)
		l(-.65, .85, .65, .85)
		l(-.42, 1.12, .42, 1.12)
		l(-.18, 1.39, .18, 1.39)
	case "power":
		draw(lead, 0, 0, 0, -.85)
		l(-.55, -.85, .55, -.85, 0, -1.5, -.55, -.85)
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
		draw(lead, -2, -1, -1.3, -1)
		draw(lead, -2, 1, -1.3, 1)
		draw(lead, 1.35, 0, 2, 0)
		l(-1.3, -1.55, 1.35, 0, -1.3, 1.55, -1.3, -1.55)
		l(-1.09, -.84, -.68, -.84)
		l(-.885, -1.045, -.885, -.635)
		l(-1.09, .84, -.68, .84)
		if p.Kind == "comparator" {
			l(-.57, .26, -.12, .26, -.12, -.26, .32, -.26)
		} else if p.Kind == "opamp" {
			draw(lead, 0, -2, 0, -.79)
			draw(lead, 0, .79, 0, 2)
		} else if p.Kind == "ideal" {
			l(-.15, 0, -.4, -.22, -.61, -.18, -.67, 0, -.61, .18, -.4, .22, .1, -.22, .31, -.18, .37, 0, .31, .18, .1, .22, -.15, 0)
		}
	case "BUF", "NOT", "AND", "NAND", "OR", "NOR", "XOR", "XNOR":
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
			case "BUF", "NOT":
				edge = .60
			case "AND", "NAND":
				edge = 1.24
			}
			draw(lead, 0, -reach, 0, -edge)
			draw(lead, 0, edge, 0, reach)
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
		case "BUF", "NOT":
			draw(lead, -reach, 0, -1.1, 0)
			l(-1.1, -1.23, tip, 0, -1.1, 1.23, -1.1, -1.23)
		case "AND", "NAND":
			draw(lead, -reach, -1, -1.18, -1)
			draw(lead, -reach, 1, -1.18, 1)
			l(-.2, -1.25, -1.18, -1.25, -1.18, 1.25, -.2, 1.25)
			curve(-.2, -1.25, tip, -1.25, tip, 0)
			curve(tip, 0, tip, 1.25, -.2, 1.25)
		default:
			draw(lead, -reach, -1, -1, -1)
			draw(lead, -reach, 1, -1, 1)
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
		draw(lead, tip, 0, reach, 0)
	case "rectifier", "zener", "schottky":
		leads(.56)
		l(-.56, -.64, -.56, .64, .56, 0, -.56, -.64)
		switch p.Kind {
		case "zener":
			l(.16, -.88, .56, -.64, .56, .64, .96, .88)
		case "schottky":
			l(.13, -.43, .13, -.78, .56, -.78, .56, .78, .99, .78, .99, .43)
		default:
			l(.56, -.64, .56, .64)
		}
	case "NMOS", "PMOS", "NPN", "PNP":
		draw(lead, 0, -2, 0, -1.15)
		draw(lead, 0, 1.15, 0, 2)
		draw(lead, -2, 0, -1, 0)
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
	nodes := map[point]int{}
	for _, q := range a.Junctions {
		nodes[q] = 0
	}
	for _, p := range a.Parts {
		for _, q := range p.pins() {
			nodes[q]++
		}
	}
	for i, p := range a.Parts {
		if p.Kind != "wire" {
			continue
		}
		for q := range nodes {
			if q != p.At && q != p.End && p.touches(q) {
				nodes[q] += 2
			}
		}
		clr := mint
		if a.picked(i) {
			clr = blue
			b, k, e := a.screen(p.At), a.screen(p.corner()), a.screen(p.End)
			line(dst, blueBg, 8, b.X, b.Y, k.X, k.Y, e.X, e.Y)
		}
		a.drawWire(dst, p, clr)
	}
	for i, p := range a.Parts {
		if p.Kind == "wire" {
			continue
		}
		if p.Kind == "button" {
			p.Closed = a.held == p.ID
		}
		if p.badge() {
			a.drawObject(dst, p, a.picked(i), false, a.readings[i])
		} else {
			a.component(dst, p, a.picked(i), false, a.readings[i].alpha)
		}
	}
	for q, n := range nodes {
		if a.zoom <= 0.33 {
			continue
		}
		v := a.screen(q)
		switch {
		case n > 2:
			circle(dst, v.X, v.Y, 5, mint)
		case n == 1:
			circle(dst, v.X, v.Y, 4, bg)
			ring(dst, v.X, v.Y, 4, 1.6, gold)
		case a.tool == "wire":
			circle(dst, v.X, v.Y, 4, mint)
		}
	}
	if a.selected >= 0 && a.group == nil && a.Parts[a.selected].Kind == "wire" && a.tool == "select" {
		for _, q := range a.Parts[a.selected].pins() {
			v := a.screen(q)
			frame(dst, rect{v.X - 5, v.Y - 5, 11, 11}, 3, blueBg, blue)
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
				a.drawWire(dst, p.placed(q, a.orientation), blue)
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
func (a *app) drawWire(dst *screen, p part, c ink) {
	b, k, e := a.screen(p.At), a.screen(p.corner()), a.screen(p.End)
	line(dst, c, 2.35, b.X, b.Y, k.X, k.Y, e.X, e.Y)
}

func (a *app) component(dst *screen, p part, selected, ghost bool, alpha uint8) {
	gate := p.gateKind()
	if p.badge() || (p.Kind == "chip" && gate == "") {
		a.drawObject(dst, p, selected, ghost, reading{})
		return
	}
	at := a.screen(p.At)
	u := a.grid()
	size := func(f float64) int { return int(math.Round(u * f)) }
	x, y := at.X, at.Y
	clr, lead := white, mint
	output := p.hasOutput() || gate != ""
	transistor := !output && p.Kind != "pot" && len(p.pins()) == 3
	vertical := (p.Turn%2 == 1) != transistor
	if selected || ghost {
		clr = blue
		w, h := size(1.72), size(1.05)
		if transistor {
			h = size(1.56)
		} else if p.Kind == "pot" {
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
		symbol(dst, glyph, x, y, u, clr, lead, alpha)
		a.gateLabels(dst, p, selected, ghost)
		return
	}
	symbol(dst, p, x, y, u, clr, lead, alpha)
	if selected || ghost {
		for i, q := range p.pins() {
			v := a.screen(q)
			circle(dst, v.X, v.Y, 4, bg)
			ring(dst, v.X, v.Y, 4, 1.8, blue)
			if p.Kind == "LED" || p.Kind == "pot" || p.Kind == "sine" || output {
				dx, dy := 12, -12
				if v.X < x {
					dx = -dx
				}
				if v.Y > y {
					dy = -dy
				}
				names := [5]string{"A", "K"}
				if p.Kind == "pot" {
					names = [5]string{"A", "W", "B"}
				}
				if p.Kind == "sine" {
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
	case "sine":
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
	} else if p.Kind == "pot" {
		d := p.pins()[1].sub(p.At)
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
	} else if vertical {
		tx, ty, align = x+size(1.4), y-10, text.AlignStart
		if p.Kind == "pulse" || p.Kind == kindDCSource || p.Kind == "sine" || p.Kind == "LED" {
			tx, align = x-size(1.38), text.AlignEnd
		}
	} else if p.Kind == "button" || selected {
		ty = y - max(size(2.32), 48)
	}
	fontSize := max(12, min(16, size(.62)))
	if a.zoom > .33 {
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

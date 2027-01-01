package main

import (
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (p part) bodyCenter() point {
	switch p.Kind {
	case "ground":
		return p.At.add(p.orientation().apply(point{0, 1}))
	case "power":
		return p.At.add(p.orientation().apply(point{0, -1}))
	}
	return p.At
}

func (p part) badge() bool {
	switch p.Kind {
	case "label", "ammeter", "nodeMeter", "voltmeter", "probe", "nodeVoltmeter", "nodeProbe", "port":
		return true
	}
	return false
}

func (p part) badgeWidth() float64 {
	switch p.Kind {
	case "label":
		return max(1.2, .43+.18*float64(utf8.RuneCountInString(p.Text)))
	case "probe", "nodeProbe":
		return 1.24
	case "port":
		return 1.55
	case "ammeter", "voltmeter":
		return 1.5
	}
	return 1.77
}

func (a *app) badgeText(p part, r reading, ghost bool) (string, ink) {
	switch p.Kind {
	case "label":
		return p.Text, soft
	case "port":
		return p.pinName(), blue
	case "ammeter", "nodeMeter":
		return eng(r.amps, "A"), gold
	case "voltmeter", "nodeVoltmeter":
		return eng(r.volts, "V"), mint
	case "probe", "nodeProbe":
		if !ghost {
			for i, id := range a.Channels {
				if id == p.ID {
					return fmt.Sprintf("CH %d", i+1), traceColors[i]
				}
			}
		}
		return "CH -", muted
	}
	return "", white
}

func (a *app) gateLabels(dst *screen, p part, selected, ghost bool) {
	if a.zoom <= .33 && !selected && !ghost {
		return
	}
	center := a.screen(p.At)
	u := a.grid()
	compact := u < 18 && !selected && !ghost
	pins := p.pins()
	i := 0
	for j := range p.Chip.Parts {
		port := &p.Chip.Parts[j]
		if port.Kind != "port" {
			continue
		}
		tip := a.screen(pins[i])
		col := muted
		if selected || ghost {
			circle(dst, tip.X, tip.Y, 4, bg)
			ring(dst, tip.X, tip.Y, 4, 1.8, blue)
			col = soft
			if selected && a.group == nil && i == a.pinIndex {
				col = mint
			}
		}
		i++
		if a.zoom <= .33 {
			continue
		}
		name := port.pinName()
		switch port.Side {
		case "T", "B":
			polarity := "+"
			if port.Side == "B" {
				polarity = "-"
			}
			if compact {
				name = polarity
			} else {
				name = polarity + " " + name
			}
		default:
			if !selected && !ghost && (compact || (p.Chip.Gate != "TG" && p.Chip.Gate != "TRI")) {
				continue
			}
		}
		if abs(tip.X-center.X) > abs(tip.Y-center.Y) {
			mid(dst, name, tip.X, tip.Y-13, 12, col)
		} else {
			strong(dst, name, tip.X+9, tip.Y, 12, col)
		}
	}
	if ghost || a.zoom <= .33 {
		return
	}
	size := max(12, min(16, int(math.Round(.62*u))))
	if compact {
		label(dst, p.ID, center.X-9, center.Y-int(2*u), size, white, bold, text.AlignEnd)
		return
	}
	x, y := center.X-max(12, int(.55*u)), center.Y-max(36, int(2*u)+6)-size-4
	// Leave the central supply wire clear, including after rotation.
	if p.Turn%2 != 0 {
		x = center.X - max(24, int(1.65*u))
		y = center.Y - max(42, int(2.2*u))
	}
	title := p.Chip.Title
	if p.Text != "" {
		title = p.Text + " " + title
	}
	label(dst, p.ID, x, y, size, white, bold, text.AlignEnd)
	label(dst, title, x, y+size+4, size-1, soft, regular, text.AlignEnd)
}

func (a *app) drawObject(dst *screen, p part, selected, ghost bool, reading reading) {
	b := a.bodyBounds(p)
	at := a.screen(p.At)
	u := a.grid()
	pins := p.pins()
	paint := a.leadPainter(p, ghost)
	fg, outline := white, border
	if selected || ghost {
		outline = blue
	}
	if p.isPackage() {
		a.drawPackage(dst, p, b, at, pins, outline, paint, reading)
	} else if p.Kind == "chip" || p.Kind == "mcu" {
		for _, q := range pins {
			tip := a.screen(q)
			if abs(tip.X-at.X) > abs(tip.Y-at.Y) {
				paint.draw(dst, q, float32(tip.X), float32(tip.Y), float32(at.X), float32(tip.Y), 2, mint)
			} else {
				paint.draw(dst, q, float32(tip.X), float32(tip.Y), float32(tip.X), float32(at.Y), 2, mint)
			}
		}
		frame(dst, b, max(2, int(.28*u)), raised, outline)
		if p.Kind == "mcu" {
			a.mcuFace(dst, p, b, at, pins, ghost)
		} else if a.zoom > .33 {
			for i, port := range p.Chip.ports() {
				col := soft
				if selected && a.group == nil && i == a.pinIndex {
					col = mint
				}
				tip := a.screen(pins[i])
				if port.Side == "L" && port.Number == 2 && (p.Chip.Gate == "DFF" || p.Chip.Gate == "JK") {
					// Rising-edge marker follows the clock terminal through
					// rotation and reflection, even if its label is edited.
					d := p.orientation().apply(point{1, 0})
					q := tip.add(point{d.X * int(u), d.Y * int(u)})
					h := int(.25 * u)
					line(dst, col, 1.6, q.X-d.Y*h, q.Y+d.X*h, q.X+d.X*h, q.Y+d.Y*h, q.X+d.Y*h, q.Y-d.X*h)
				}
				a.drawPinLabel(dst, at, tip, port.pinName(), col, b)
			}
			name := p.Chip.Title
			if name == "" {
				name = "Subcircuit"
			}
			w := float64(b.w) - 3.55*u
			if p.Chip.Gate == "DFF" {
				w = float64(b.w) - 2.5*u
			}
			fitText(dst, name, at.X, at.Y-int(.37*u), .65*u, w, fg)
			detail := p.ID
			if p.Text != "" {
				detail = p.Text
			}
			fitText(dst, detail, at.X, at.Y+int(.43*u), .51*u, w, blue)
		}
	} else {
		s, col := a.badgeText(p, reading, ghost)
		for i, q := range pins {
			tip := a.screen(q)
			paint.draw(dst, q, float32(tip.X), float32(tip.Y), float32(at.X), float32(at.Y), 2, col)
			if p.twoPinMeter() && a.zoom > .33 {
				if p.Turn%2 == 0 {
					tip.Y -= 12
				} else {
					// Keep polarity marks clear of horizontal rails at the pins.
					tip.X += 12
					tip.Y += (at.Y - tip.Y) / 3
				}
				mid(dst, [2]string{"+", "-"}[i], tip.X, tip.Y, 13, col)
			}
			if !selected && !ghost {
				outline = col
			}
		}
		frame(dst, b, max(2, int(.25*u)), panel, outline)
		if a.zoom > .33 {
			fitText(dst, s, at.X, at.Y, .62*u, float64(b.w)-.35*u, col)
		}
	}
	if selected || ghost {
		for _, q := range pins {
			tip := a.screen(q)
			circle(dst, tip.X, tip.Y, 4, bg)
			ring(dst, tip.X, tip.Y, 4, 1.8, blue)
		}
	}
}

func fitText(dst *screen, s string, x, y int, size, width float64, c ink) {
	if s == "" {
		return
	}
	face := &text.GoTextFace{Source: mono, Size: 16}
	w, _ := text.Measure(s, face, 0)
	size = min(size, 16*width/max(w, 1))
	if size < 1 {
		return
	}
	label(dst, s, x, y, int(math.Round(size)), c, mono, text.AlignCenter)
}

func (a *app) drawPinLabel(dst *screen, center, tip point, name string, c ink, b rect) {
	u := a.grid()
	off := int(.88 * u)
	x, y := tip.X, tip.Y
	vertical := abs(tip.Y-center.Y) > abs(tip.X-center.X)
	if vertical {
		y = b.y + off
		if tip.Y > center.Y {
			y = b.y + b.h - off
		}
	} else {
		x = b.x + off
		if tip.X > center.X {
			x = b.x + b.w - off
		}
	}
	var o text.DrawOptions
	o.PrimaryAlign, o.SecondaryAlign = text.AlignCenter, text.AlignCenter
	if vertical {
		o.GeoM.Rotate(-math.Pi / 2)
	}
	o.GeoM.Translate(float64(x), float64(y))
	o.ColorScale.ScaleWithColor(c)
	size := min(.48*u, 2.6*u/float64(max(1, utf8.RuneCountInString(name))))
	text.Draw(dst, name, &text.GoTextFace{Source: mono, Size: max(1, math.Round(size))}, &o)
}

package main

import (
	"fmt"
	"image"
	"strings"
)

func (a *app) editLimit() int {
	switch a.edit {
	case "color":
		return 7
	case "pinLabel":
		return 10
	case "chipName":
		return 32
	case "text":
		if a.selected >= 0 && a.Parts[a.selected].Kind == "port" {
			return 10
		}
		if a.selected >= 0 && a.Parts[a.selected].Kind == "chip" {
			return 32
		}
		return 96
	}
	return 19
}

func (a *app) beginText(field, value string) {
	a.edit, a.buffer, a.replace = field, value, true
	a.redraw = true
}

func (a *app) commitText() bool {
	field := a.edit
	a.edit = ""
	if a.replace || a.selected < 0 {
		return true
	}
	p := &a.Parts[a.selected]
	value := strings.TrimSpace(a.buffer)
	if value == "" && (field == "chipName" || p.Kind == "label") {
		a.edit = field
		a.info("Enter a name or press Esc to cancel")
		return false
	}
	candidate := p.clone()
	switch field {
	case "chipName":
		if candidate.Chip.Title == value {
			return true
		}
		candidate.Chip.Title = value
	case "pinLabel":
		ports := candidate.Chip.ports()
		if a.pinIndex >= len(ports) || ports[a.pinIndex].Text == value {
			return true
		}
		candidate.Chip.Parts[candidate.Chip.index(ports[a.pinIndex].ID)].Text = value
	default:
		if candidate.Text == value {
			return true
		}
		candidate.Text = value
	}
	a.remember(a.clone())
	*p = candidate
	a.notice = 0
	a.redraw = true
	return true
}

func (a *app) textControl(dst *screen, field, title, value string, x, y, w int) {
	txt(dst, title, x, y, 13, muted)
	r := rect{x, y + 13, w, 32}
	outline := border
	if a.action(r, "Edit "+strings.ToLower(title), func() { a.beginText(field, value) }) || a.edit == field {
		outline = blue
	}
	frame(dst, r, 6, bg, outline)
	s, c := value, white
	if a.edit == field {
		s = a.buffer + "|"
		if a.replace {
			box(dst, rect{x + 4, y + 17, w - 8, 24}, 4, blueBg)
		}
	} else if value == "" {
		s, c = "Optional", dim
	}
	area := dst.SubImage(image.Rect(x+6, y+14, x+w-6, y+44)).(*screen)
	if a.edit == field && len([]rune(s)) > (w-16)/8 {
		number(area, s, x+w-8, y+29, 14, c)
	} else {
		txt(area, s, x+9, y+28, 14, c)
	}
}

func (a *app) chipInspector(dst *screen, p part, x, y int) {
	w := right - 40
	a.textControl(dst, "chipName", "Name", p.Chip.Title, x, y, w)
	a.textControl(dst, "text", "Label", p.Text, x, y+60, w)
	y += 122
	fixed := p.Chip.fixedPins()
	title := "PINS PER SIDE"
	if fixed {
		title = "FIXED PINS"
	}
	strong(dst, title, x, y, 11, muted)
	a.iconButton(dst, x+w-16, y, "rotate", "Rotate chip  R", false, true, a.rotate)
	for i := range sides {
		side := p.localSide(i)
		row := y + 32 + i*33
		n := p.Chip.sideCount(side)
		txt(dst, sideNames[i], x, row, 14, soft)
		if fixed {
			number(dst, fmt.Sprint(n), x+w-8, row, 14, muted)
			continue
		}
		a.iconButton(dst, x+111, row, "minus", "Remove last "+sideNames[i]+" pin", false, n > 0, func() { a.changePins(side, -1) })
		mid(dst, fmt.Sprint(n), x+151, row, 14, white)
		a.iconButton(dst, x+w-16, row, "plus", "Add "+sideNames[i]+" pin", false, n < maxPins, func() { a.changePins(side, 1) })
	}
	y += 162
	ports := p.Chip.ports()
	if len(ports) > 0 {
		a.pinIndex = min(a.pinIndex, len(ports)-1)
		port := ports[a.pinIndex]
		a.textControl(dst, "pinLabel", fmt.Sprintf("Pin %s%d label", port.Side, port.Number), port.Text, x, y, w)
		for i, s := range []string{"<", ">"} {
			r := rect{x + 127 + i*42, y - 15, 37, 26}
			c := raised
			if a.action(r, "Select pin", func() { a.pinIndex = (a.pinIndex + len(ports) + 2*i - 1) % len(ports) }) {
				c = blueBg
			}
			box(dst, r, 5, c)
			mid(dst, s, r.x+18, y-2, 15, blue)
		}
	}
	r := rect{x, y + 64, w, 37}
	c := blueBg
	if a.action(r, "Open subcircuit", func() { a.enterChip(a.selected) }) {
		c = edge
	}
	frame(dst, r, 7, c, border)
	mid(dst, "Edit subcircuit  >", x+w/2, r.y+18, 15, blue)
}

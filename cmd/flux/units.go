package main

import (
	"image"
	"math"
	"strconv"
	"strings"
)

func units(base string) []string {
	switch base {
	case "V":
		return []string{"kV", "V", "mV", "uV", "nV", "pV"}
	case "A":
		return []string{"A", "mA", "uA", "nA", "pA"}
	case "W":
		return []string{"kW", "W", "mW", "uW"}
	case "F":
		return []string{"F", "mF", "uF", "nF", "pF"}
	case "H":
		return []string{"H", "mH", "uH", "nH", "pH"}
	case "Hz":
		return []string{"kHz", "Hz", "mHz"}
	case "Ohm":
		return []string{"GOhm", "MOhm", "kOhm", "Ohm", "mOhm", "uOhm"}
	}
	return nil
}

func unitFactor(unit, base string) float64 {
	prefix := strings.TrimSuffix(unit, base)
	for i, p := range prefixes {
		if p == prefix {
			return math.Pow10(3 * (i - 4))
		}
	}
	return 1
}

type quantity struct {
	value      float64
	unit, base string
}

func (p part) field(second bool) quantity {
	if second {
		switch p.Kind {
		case "transformer":
			return quantity{p.SecondaryTurns, "", "turns"}
		case "lamp":
			return quantity{p.Watts, p.PowerUnit, "W"}
		}
		return quantity{p.Frequency, p.FrequencyUnit, "Hz"}
	}
	return quantity{p.Value, p.Unit, library[p.Kind].unit}
}

func (p part) displayUnit() string { return p.field(false).displayUnit() }

func (q quantity) displayUnit() string {
	base := q.base
	options := units(base)
	for _, u := range options {
		if u == q.unit {
			return u
		}
	}
	if q.value == 0 || len(options) == 0 {
		return base
	}
	for _, u := range options {
		if math.Abs(q.value) >= unitFactor(u, base) {
			return u
		}
	}
	return options[len(options)-1]
}

func (q quantity) parseInput(raw string) (quantity, error) {
	base := q.base
	s := strings.TrimSpace(raw)
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		q.unit = q.displayUnit()
		q.value = n * unitFactor(q.unit, base)
		return q, nil
	}
	// Explicit suffixes override the selector, including unprefixed units.
	s = strings.NewReplacer("\u03a9", "Ohm", "\u00b5", "u", "K", "k").Replace(s)
	if base == "Hz" && len(s) >= 2 && strings.EqualFold(s[len(s)-2:], "Hz") {
		s = s[:len(s)-2] + "Hz"
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, base))
	q.unit = base
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasSuffix(s, prefix) {
			q.unit = prefix + base
			s = strings.TrimSpace(strings.TrimSuffix(s, prefix))
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	q.value = v * unitFactor(q.unit, base)
	if base == "" {
		q.unit = ""
	}
	return q, err
}

func (a *app) changeUnit(unit string) {
	a.unitMenu = false
	q := a.Parts[a.selected].field(a.secondUnitMenu)
	a.secondUnitMenu = false
	old := q.displayUnit()
	if old == unit {
		return
	}
	q.value = q.value / unitFactor(old, q.base) * unitFactor(unit, q.base)
	q.unit = unit
	a.applyQuantity(q)
}

func (a *app) applyQuantity(q quantity) bool {
	p := &a.Parts[a.selected]
	candidate := *p
	clamped := false
	switch q.base {
	case "turns":
		candidate.SecondaryTurns = q.value
	case "W":
		candidate.Watts, candidate.PowerUnit = q.value, q.unit
	case "Hz":
		if !(q.value > 0) || math.IsInf(q.value, 0) {
			a.info("Frequency must be positive and finite. Esc cancels.")
			return false
		}
		if limit := nyquist(a.rootBoard().stepUS()); q.value >= limit {
			// Stay strictly below half the sample rate. Use a whole Hz
			// so the field can round-trip without displaying the boundary.
			q.value = math.Ceil(limit) - 1
			clamped = true
		}
		candidate.Frequency, candidate.FrequencyUnit = q.value, q.unit
	default:
		candidate.Value, candidate.Unit = q.value, q.unit
	}
	if math.IsNaN(q.value) || math.IsInf(q.value, 0) || candidate.model().Validate() != nil {
		if p.Kind == "transformer" {
			a.info("Enter 1 to 100000 whole turns. Esc cancels.")
		} else {
			a.info("Value outside the valid range. Esc cancels.")
		}
		return false
	}
	a.notice = 0
	if clamped {
		a.info("Frequency limited to " + strconv.FormatFloat(q.value, 'f', 0, 64) + " Hz at this dt. Reduce dt for higher frequencies.")
	}
	if candidate == *p {
		return true
	}
	a.remember(a.clone())
	*p = candidate
	if (p.Kind == "sine" || p.Kind == "pulse" || p.hasSlider()) && a.fault == nil {
		a.inputsChanged, a.redraw = true, true
	} else {
		a.rebuild()
	}
	return true
}

func (a *app) valueControl(dst *screen, q quantity, r rect) {
	base := q.base
	unit := q.displayUnit()
	field := "value"
	if base == "Hz" {
		field = "frequency"
	} else if base == "turns" || base == "W" {
		field = "secondary"
	}
	if len(units(base)) > 0 {
		second := field != "value"
		r.w -= 72
		button := rect{r.x + r.w + 5, r.y, 67, r.h}
		c := border
		if a.action(button, "Change "+field+" unit", func() { a.unitMenu, a.secondUnitMenu = true, second }) || a.unitMenu && a.secondUnitMenu == second {
			c = blue
		}
		frame(dst, button, 7, bg, c)
		mid(dst, unit, button.x+25, button.y+17, 13, soft)
		icon(dst, "down", button.x+54, button.y+18, muted)
	}
	s := strconv.FormatFloat(q.value/unitFactor(unit, base), 'g', 10, 64)
	input := s
	if len(s) > 10 && base != "Hz" {
		s = strconv.FormatFloat(q.value/unitFactor(unit, base), 'g', 4, 64)
	}
	c := border
	if a.action(r, "Edit "+field, func() { a.edit, a.buffer, a.replace = field, input, true }) {
		c = blue
	}
	if a.edit == field {
		c, s = blue, a.buffer+"|"
	}
	frame(dst, r, 7, bg, c)
	if a.edit == field && a.replace {
		box(dst, rect{r.x + 5, r.y + 6, r.w - 10, 24}, 4, blueBg)
	}
	textArea := dst.SubImage(image.Rect(r.x+5, r.y, r.x+r.w-5, r.y+r.h)).(*screen)
	if len(s) > 9 {
		number(textArea, s, r.x+r.w-7, r.y+18, 13, white)
	} else {
		txt(textArea, s, r.x+9, r.y+17, 15, white)
	}
}

func (a *app) unitDropdown(dst *screen) {
	a.targets = a.targets[:0]
	q := a.Parts[a.selected].field(a.secondUnitMenu)
	list := units(q.base)
	x, y := a.w-right+109, header+183
	if a.secondUnitMenu {
		y += secondFieldOffset
	}
	frame(dst, rect{x, y, 75, 8 + len(list)*30}, 7, bar, border)
	for i, u := range list {
		r := rect{x + 4, y + 4 + i*30, 67, 30}
		if a.action(r, "", func() { a.changeUnit(u) }) {
			box(dst, r, 4, edge)
		}
		c := white
		if u == q.displayUnit() {
			c = mint
		}
		mid(dst, u, r.x+33, r.y+15, 14, c)
	}
}

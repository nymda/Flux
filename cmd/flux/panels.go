package main

import (
	"flux/sim"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func (a *app) action(r rect, tip string, fn func()) bool {
	a.targets = append(a.targets, target{r, tip, fn})
	return r.contains(a.mx, a.my)
}
func (a *app) iconButton(dst *screen, x, y int, name, tip string, active, enabled bool, fn func()) {
	r := rect{x - 16, y - 16, 32, 32}
	c := soft
	if !enabled {
		c = dim
	} else {
		hot := a.action(r, tip, fn)
		if active {
			box(dst, r, 6, blueBg)
			c = blue
		} else if hot {
			box(dst, r, 6, edge)
			c = white
		}
	}
	icon(dst, name, x, y, c)
}
func (a *app) Draw(dst *screen) {
	// The screen is retained between draws. With no interaction only the
	// live readings, traces, clock and board indicators can change.
	// Rate-limit passive instrument updates only. Input and manual steps
	// draw immediately, independent of the display refresh rate.
	interval := uint64(2)
	if (!a.traceChanged || a.collapsed) && !a.readingChanged && !a.indicatorsChanged {
		interval = 6
	}
	if !a.redraw && (!a.instrumentsChanged || (a.running && a.tick-a.lastPaint < interval)) {
		return
	}
	a.lastPaint = a.tick
	full := a.redraw || a.menu || a.unitMenu || a.hcMenu || (a.hover != "" && a.hoverTicks > 30)
	boardChanged := a.indicatorsChanged
	trace, readings := a.traceChanged, a.readingChanged
	a.traceChanged, a.readingChanged = false, false
	a.redraw, a.instrumentsChanged, a.indicatorsChanged = false, false, false
	if !full {
		if boardChanged {
			a.drawBoard(dst)
		}
		fill(dst, rect{a.w - 377, 18, 118, 31}, panel)
		a.clock(dst)
		if a.selected >= 0 && a.group == nil && a.Parts[a.selected].isPackage() {
			a.packageReadings(dst, a.Parts[a.selected])
		} else if a.selected >= 0 && a.group == nil && a.Parts[a.selected].Kind == "mcu" {
			a.mcuReadings(dst, a.Parts[a.selected])
		} else if readings && a.selected >= 0 && a.group == nil {
			y := a.inspectorSection()
			if a.Parts[a.selected].Kind == "opamp" || a.Parts[a.selected].analogBlock() {
				a.rails(dst, a.w-right+20, header+128)
			}
			fill(dst, rect{a.w - right + 2, y + 35, right - 2, 103}, panel)
			a.measurements(dst)
		}
		if trace && !a.collapsed {
			a.plot(dst)
		}
		a.drawEditors(dst)
		if a.stepOpen {
			a.drawStepPanel(dst)
		}
		a.clockTooltip(dst)
		return
	}
	dst.Fill(panel)
	a.targets = a.targets[:0]
	a.drawBoard(dst)
	a.library(dst)
	a.inspector(dst)
	a.scope(dst)
	a.drawEditors(dst)
	//a.toolbar(dst)
	a.top(dst)
	y := a.h - status
	fill(dst, rect{0, y, a.w, status}, bar)
	fill(dst, rect{0, y, a.w, 1}, edge)
	c := muted
	if a.fault != nil && a.notice == 0 {
		c = red
	}
	txt(dst.SubImage(image.Rect(0, y, a.w-425, a.h)).(*screen), a.hint(), 18, y+15, 13, c)
	details := a.partCountText
	if a.sim.autoRef != "" {
		ref := " (-)"
		if _, sine := a.sim.models[a.sim.autoRef].(*sim.SineSource); sine {
			ref = " pin 2"
		}
		details = "0V at " + a.sim.autoRef + ref + " | " + details
	}
	number(dst, details, a.w-108, y+16, 13, muted)
	stepColor := soft
	if a.stepOpen {
		stepColor = mint
	}
	number(dst, fmt.Sprintf("dt %d us", a.rootBoard().stepUS()), a.w-18, y+16, 13, stepColor)
	if a.stepOpen {
		a.drawStepPanel(dst)
		return
	}
	if a.hcMenu {
		a.hcDropdown(dst)
		return
	} else if a.menu {
		a.dropdown(dst)
	} else if a.unitMenu {
		a.unitDropdown(dst)
	}
	if a.hover != "" && a.hoverTicks > 30 && !a.menu {
		width := len(a.hover)*7 + 20
		x, y := min(a.mx+10, a.w-width-5), min(a.my+20, a.h-34)
		frame(dst, rect{x, y, width, 29}, 6, raised, border)
		mid(dst, a.hover, x+width/2, y+14, 12, white)
	}
	a.clockTooltip(dst)
}

func (a *app) top(dst *screen) {
	fill(dst, rect{0, 0, a.w, header}, panel)
	fill(dst, rect{0, header - 1, a.w, 1}, edge)
	box(dst, rect{19, 16, 34, 34}, 10, mint)
	line(dst, bg, 2.8, 24, 35, 29, 35, 34, 23, 38, 43, 43, 31, 48, 31)
	strong(dst, "Flux", 64, 32, 24, white)
	fill(dst, rect{135, 20, 1, 26}, edge)
	r := rect{151, 14, 208, 38}
	title, tip := a.rootBoard().documentName(), "Examples and files"
	if a.rootBoard().path != "" {
		tip = title
	}
	if a.action(r, tip, a.openMenu) || a.menu {
		box(dst, r, 7, raised)
	}
	if name := []rune(title); len(name) > 17 {
		title = string(name[:14]) + "..."
	}
	strong(dst.SubImage(image.Rect(160, 14, 327, 52)).(*screen), title, 163, 33, 16, white)
	icon(dst, "down", 340, 34, muted)
	a.iconButton(dst, 384, 33, "folder", "Open circuit  Ctrl+O", false, true, a.openFile)
	a.iconButton(dst, 424, 33, "save", "Save circuit  Ctrl+S", false, true, a.saveFile)
	if len(a.parents) > 0 {
		r := rect{452, 15, min(270, a.w-922), 36}
		c := raised
		if a.action(r, "Return to parent - "+a.prefix, a.leaveChip) {
			c = blueBg
		}
		frame(dst, r, 7, c, border)
		strong(dst, "< Back", r.x+10, 33, 14, blue)
		txt(dst.SubImage(image.Rect(r.x+68, r.y, r.x+r.w-6, r.y+r.h)).(*screen), a.Title, r.x+69, 33, 14, white)
	}
	x := a.w - 245
	message, c := "Paused", muted
	if a.running {
		message, c = "Running", mint
	} else if a.fault != nil {
		message, c = "Error", red
	}
	circle(dst, x-211, 33, 4, c)
	strong(dst, message, x-199, 33, 14, c)
	a.clock(dst)
	fill(dst, rect{x, 20, 1, 26}, edge)
	a.iconButton(dst, x+34, 33, "reset", "Reset simulation", false, true, a.restart)
	a.iconButton(dst, x+76, 33, "step", "Single step  .", false, true, a.once)
	r = rect{a.w - 134, 14, 112, 38}
	c = mint
	if a.action(r, "Run / pause  Space", a.toggle) {
		c = rgb(0x82f2d4)
	}
	box(dst, r, 8, c)
	name, title := "play", "Run"
	if a.running {
		name, title = "pause", "Pause"
	}
	icon(dst, name, r.x+28, 33, bg)
	mid(dst, title, r.x+68, 33, 15, bg)
}
func (a *app) clock(dst *screen) {
	number(dst, fmt.Sprintf("%.2f ms", a.seconds*1e3), a.w-263, 34, 15, soft)
}
func (a *app) clockBounds() rect {
	return rect{a.w - 377, 14, 128, 38}
}

func tickShare(d time.Duration) string {
	percent := 100 * float64(d) / float64(tickBudget)
	if percent > 0 && percent < .01 {
		return "<0.01%"
	}
	return fmt.Sprintf("%.2f%%", percent)
}

func (a *app) clockTooltip(dst *screen) {
	if !a.clockBounds().contains(a.mx, a.my) || a.menu || a.unitMenu || a.dragging || a.boxing || a.resizing || a.sliding || a.panning {
		return
	}
	x, y := a.w-249-322, 56
	frame(dst, rect{x, y, 322, 114}, 8, raised, border)
	strong(dst, "Solver timing", x+14, y+18, 13, white)
	number(dst, "Wall time", x+222, y+18, 12, muted)
	number(dst, "Tick used", x+308, y+18, 12, muted)
	fill(dst, rect{x + 14, y + 33, 294, 1}, border)
	txt(dst, fmt.Sprintf("Tick (%d Hz)", tickRate), x+14, y+48, 13, soft)
	number(dst, eng(tickBudget.Seconds(), "s"), x+222, y+48, 13, white)
	if a.timingStats.steps == 0 {
		txt(dst, "Run or step to measure solver time", x+14, y+81, 13, muted)
		return
	}
	row := func(dy int, name string, d time.Duration) {
		txt(dst, name, x+14, y+dy, 13, soft)
		number(dst, eng(d.Seconds(), "s"), x+222, y+dy, 13, white)
		col := mint
		if d > tickBudget {
			col = gold
		}
		number(dst, tickShare(d), x+308, y+dy, 13, col)
	}
	row(72, "Last "+eng(a.sim.DT(), "s")+" step", a.timingStats.last)
	batchName := "Batch (1 step)"
	if a.timingStats.steps > 1 {
		batchName = fmt.Sprintf("Batch (%d steps)", a.timingStats.steps)
	}
	row(96, batchName, a.timingStats.total)
}
func (a *app) toolbar(dst *screen) {
	y := header + 39
	x := left + 19
	frame(dst, rect{x, y - 21, 198, 42}, 9, panel, border)
	for i, k := range []string{"select", "wire", "pan"} {
		a.iconButton(dst, x+22+36*i, y, k, []string{"Select  V", "Draw wire  W", "Pan view"}[i], a.tool == k, true, func() { a.choose(k) })
	}
	fill(dst, rect{x + 114, y - 11, 1, 22}, border)
	a.iconButton(dst, x+136, y, "undo", "Undo  Ctrl+Z", false, len(a.undo) > 0, func() { a.restore(false) })
	a.iconButton(dst, x+172, y, "redo", "Redo  Ctrl+Y", false, len(a.redo) > 0, func() { a.restore(true) })
	x = a.w - right - 183
	frame(dst, rect{x, y - 21, 164, 42}, 9, panel, border)
	a.iconButton(dst, x+21, y, "minus", "Zoom out", false, true, func() { a.magnify(1/1.15, false) })
	mid(dst, fmt.Sprintf("%.0f%%", 100*a.zoom), x+60, y, 13, soft)
	a.iconButton(dst, x+99, y, "plus", "Zoom in", false, true, func() { a.magnify(1.15, false) })
	fill(dst, rect{x + 119, y - 11, 1, 22}, border)
	a.iconButton(dst, x+142, y, "fit", "Reset view  F", false, true, a.fit)
}

const paletteTop = header + 100
const groupHeight = 28

var groups = [...][]string{
	{"LABELS & METERS", "label", "voltmeter", "ammeter", "probe"},
	{"BASIC", "wire", "power", "ground", kindResistor, "pot", kindCapacitor, kindInductor, "transformer", kindDCSource, "pulse", "sine", "chip"},
	{"INPUT & OUTPUT", "switch", "button", "LED", "lamp", "relay", "photoresistor", "thermistor", "sparkGap", sevenSegment},
	{"DIODES", "rectifier", "zener", "schottky", "photodiode"},
	{"TRANSISTORS", "NMOS", "PMOS", "NPN", "PNP"},
	{"THYRISTORS", "thyristor", "triac", "diac"},
	icTools(),
	{"BLOCKS", "opamp", "comparator",
		"CMOS BUF", "CMOS NOT", "CMOS AND", "CMOS NAND", "CMOS OR", "CMOS NOR", "CMOS XOR", "CMOS XNOR",
		"CMOS Schmitt", "CMOS DFF", "CMOS SR", "CMOS JK", "CMOS TG", "CMOS TRI"},
	{"BLOCKS - IDEAL", "ideal", "BUF", "NOT", "AND", "NAND", "OR", "NOR", "XOR", "XNOR"},
}

func toolName(kind string) string {
	if name := blockNames[strings.TrimPrefix(kind, "CMOS ")]; name != "" {
		return name
	}
	if kind == timer555 {
		return "555 timer"
	}
	if kind == "opamp" {
		return "CMOS op-amp"
	}
	if kind == "comparator" {
		return "CMOS comparator"
	}
	if kind == "CMOS BUF" {
		return "CMOS buffer"
	}
	if strings.HasPrefix(kind, "CMOS ") {
		return kind
	}
	return library[kind].name
}

func (a *app) matches(group, kind string) bool {
	if a.search == "" {
		return true
	}
	normalize := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(s), "-", ""), " ", "")
	}
	query := normalize(a.search)
	if pkg := hcParts[kind]; pkg != nil {
		return strings.Contains(normalize(kind+" "+pkg.Function), query) || strings.Contains("ics", query) ||
			strings.Contains(normalize(strings.Replace(kind, "HC", "", 1)), query) ||
			(strings.Contains(pkg.Function, "mux") && strings.Contains("multiplexer", query)) ||
			(strings.Contains(pkg.Function, "Shift") && strings.Contains("shiftregister", query)) ||
			(kind == "74HC4511" && strings.Contains("sevensegmentdecoder", query))
	}
	if kind == sevenSegment && (strings.Contains("sevensegmentdisplay", query) || strings.Contains("7segmentdisplay", query)) {
		return true
	}
	if kind == "mcu" && (strings.Contains("mcu14", query) || strings.Contains("lua", query) || query == "gpio") {
		return true
	}
	if name := blockNames[strings.TrimPrefix(kind, "CMOS ")]; name != "" && (query == "logic" || strings.Contains(normalize(kind), query) || strings.Contains(normalize("CMOS "+name), query)) {
		return true
	}
	if kind == "chip" && strings.Contains("chip", query) || kind == "power" && strings.Contains("voltage", query) {
		return true
	}
	if kind == "pot" && strings.Contains("potentiometer", query) {
		return true
	}
	if kind == "photoresistor" && query == "ldr" || kind == "thyristor" && query == "scr" || kind == "thermistor" && query == "ntc" || kind == "lamp" && strings.Contains("filament", query) {
		return true
	}
	base := strings.TrimPrefix(kind, "CMOS ")
	if sim.GateKind(base).Inputs() != 0 && (strings.Contains("logicgates", query) || strings.Contains(normalize(base+" gate"), query)) {
		return true
	}
	if (base == "ideal" || base == "opamp" || base == "comparator") && strings.Contains("amplifiers", query) {
		return true
	}
	if (base == kindDCSource || base == "pulse" || base == "sine" || base == "power") && strings.Contains("sources", query) {
		return true
	}
	return strings.Contains(normalize(toolName(kind)), query) || strings.Contains(normalize(group), query)
}

// The first HC slot represents the whole family when browsing. Search
// always walks the full catalogue, including entries in folded groups.
func (a *app) paletteItems(group []string) []string {
	if a.search == "" && group[0] == "ICs" {
		return group[1 : len(group)-len(sim.HCParts)+1]
	}
	return group[1:]
}

func (a *app) paletteSize() (row, limit int) {
	count, sections := 0, 0
	for i, group := range groups {
		if a.search == "" && a.folded[i] {
			sections++
			continue
		}
		before := count
		for _, kind := range a.paletteItems(group) {
			if a.matches(group[0], kind) {
				count++
			}
		}
		if count != before {
			sections++
		}
	}
	space := a.h - status - paletteTop - groupHeight*sections - 8
	row = min(42, max(29, space/max(1, count)))
	return row, max(0, count*row-space)
}

func (a *app) toggleGroup(i int) {
	a.folded[i] = !a.folded[i]
	_, limit := a.paletteSize()
	a.scroll = min(a.scroll, limit)
	a.redraw = true
}

func (a *app) groupHeader(dst *screen, i, y int) {
	r := rect{10, y, left - 21, groupHeight}
	t, b := max(y, paletteTop), min(y+groupHeight, a.h-status)
	if b <= t {
		return
	}
	c := muted
	if a.search == "" {
		if a.action(rect{r.x, t, r.w, b - t}, "", func() { a.toggleGroup(i) }) {
			box(dst, r, 6, raised)
			c = white
		}
		x, cy := r.x+r.w-17, y+groupHeight/2
		if a.folded[i] {
			line(dst, c, 1.7, x-2, cy-4, x+2, cy, x-2, cy+4)
		} else {
			line(dst, c, 1.7, x-4, cy-2, x, cy+2, x+4, cy-2)
		}
	}
	strong(dst, groups[i][0], 19, y+groupHeight/2, 11, c)
}

func (a *app) library(dst *screen) {
	fill(dst, rect{left - 1, header, 1, a.h - header}, edge)
	icon(dst, "grid", 27, header+30, muted)
	strong(dst, "Components", 48, header+29, 17, white)
	search := rect{15, header + 55, left - 31, 35}
	outline := edge
	if a.action(search, "", func() { a.edit = "search"; a.buffer = a.search; a.replace = false }) || a.edit == "search" {
		outline = blue
	}
	frame(dst, search, 7, bg, outline)
	icon(dst, "search", 32, search.y+18, muted)
	s, c := a.search, white
	if a.edit == "search" {
		s += "|"
	} else if s == "" {
		s = "Search parts"
		c = muted
	}
	txt(dst, s, 49, search.y+17, 14, c)
	if a.search != "" {
		a.iconButton(dst, 180, search.y+18, "close", "Clear", false, true, func() { a.search = ""; a.scroll = 0 })
	}
	top := paletteTop
	dst = dst.SubImage(image.Rect(0, top, left-1, a.h-status)).(*screen)
	row, limit := a.paletteSize()
	y := top - a.scroll
	if limit > 0 {
		height := a.h - status - top
		thumb := height * height / (height + limit)
		fill(dst, rect{left - 5, top + a.scroll*(height-thumb)/limit, 3, thumb}, border)
	}
	count := 0
	for i, group := range groups {
		first := true
		for _, kind := range a.paletteItems(group) {
			if !a.matches(group[0], kind) {
				continue
			}
			count++
			if first {
				a.groupHeader(dst, i, y)
				if a.search == "" && a.folded[i] {
					y += groupHeight
					break
				}
				y += row/2 + groupHeight
				first = false
			}
			r := rect{10, y - row/2 + 1, left - 21, row - 2}
			t, b := max(top, r.y), min(a.h-status, r.y+r.h)
			if b <= t {
				y += row
				continue
			}
			active := a.tool == kind
			family := a.search == "" && hcParts[kind] != nil
			tip := ""
			if family {
				active = a.hcMenu || hcParts[a.tool] != nil
			} else if pkg := hcParts[kind]; pkg != nil {
				tip = kind + " - " + pkg.Function
			}
			hot := a.action(rect{r.x, t, r.w, b - t}, tip, func() {
				if family {
					a.hcMenu = true
					a.redraw = true
					return
				}
				a.choose(kind)
			})
			clr, ic := soft, muted
			if active {
				box(dst, r, 6, blueBg)
				clr, ic = blue, blue
			} else if hot {
				box(dst, r, 6, raised)
				clr, ic = white, mint
			}
			turn := 0
			if kind == kindDCSource || kind == "pulse" || kind == "sine" {
				turn = 1
			}
			sx, sy, u := 34, y, 7.5
			symbolKind := strings.TrimPrefix(kind, "CMOS ")
			if kind == timer555 {
				symbolKind = "chip"
			}
			if (part{Kind: symbolKind}).hasOutput() {
				u = 6.7
			}
			// if symbolKind != kind && !active {
			// 	//ic = mint
			// }
			switch kind {
			case "ground":
				sy -= 9
				u = 11
			case "power":
				sy += 8
				u = 11
			case "chip", "mcu", timer555:
				u = 6.4
			case kindDCSource, "pulse", "sine", "pot":
				u = 6.4
			case "NPN", "PNP", "PMOS", "NMOS":
				sx += 5
				u = 6.4
			}
			glyph := part{Kind: symbolKind, Turn: turn, Wiper: .33}
			if kind == "comparator" {
				glyph.Chip = &board{Gate: kind}
			}
			symbol(dst, glyph, sx, sy, u, ic, ic, 0)
			if family {
				txt(dst, "74HCXXX", 62, y, 15, clr)
				x := r.x + r.w - 17
				line(dst, clr, 1.8, x-2, y-5, x+3, y, x-2, y+5)
			} else if pkg := hcParts[kind]; pkg != nil {
				strong(dst, kind, 55, y-7, 13, clr)
				txt(dst, pkg.Function, 55, y+7, 11, ic)
			} else {
				txt(dst, toolName(kind), 62, y, 15, clr)
			}
			for _, shortcut := range placementKeys {
				if shortcut.kind == kind {
					number(dst, shortcut.key.String(), 183, y, 12, dim)
					break
				}
			}
			y += row
		}
		if !first {
			y -= row / 2
		}
	}
	if count == 0 {
		txt(dst, "No matching parts", 19, top+22, 14, muted)
	}
}

func (a *app) colorControl(dst *screen, x, y int) {
	color, enabled := a.selectionColor()
	r := rect{x, y, 98, 30}
	hot := enabled && a.action(r, "Colour  #RRGGBB", func() {
		a.beginText("color", color)
	})
	outline := border
	if hot || a.edit == "color" {
		outline = blue
	}
	frame(dst, r, 6, bg, outline)
	if value, ok := parseColor(color); ok {
		circle(dst, x+15, y+15, 7, rgb(value))
		ring(dst, x+15, y+15, 7, 1, muted)
	}
	display := color
	if a.edit == "color" {
		display = a.buffer + "|"
		if a.replace {
			box(dst, rect{x + 25, y + 4, 67, 22}, 4, blueBg)
		}
	} else if !enabled {
		mid(dst, "N/A", x+49, y+15, 14, dim)
	} else if color == "" {
		mid(dst, "Mixed", x+49, y+15, 14, soft)
	}
	if display != "" {
		number(dst, display, x+90, y+16, 14, white)
	}
	for i, hex := range ledColors {
		cx := x + 116 + 25*(i%4)
		y := y - 10 + 20*(i/4)
		if !enabled {
			circle(dst, cx, y+15, 7, border)
			continue
		}
		hot := a.action(rect{cx - 10, y + 5, 20, 20}, hex, func() { a.setPartColor(hex) })
		if hot || color == hex {
			ring(dst, cx, y+15, 9, 1.4, white)
		}
		v, _ := parseColor(hex)
		circle(dst, cx, y+15, 7, rgb(v))
	}
}

const secondFieldOffset = 66

func (p part) hasSlider() bool {
	switch p.Kind {
	case "pot", "photoresistor", "photodiode", "thermistor", "sparkGap":
		return true
	}
	return false
}

func (a *app) sliderTrack() rect {
	return rect{a.w - right + 42, header + 215, right - 84, 28}
}

func (a *app) moveSlider(mx int) {
	r := a.sliderTrack()
	position := float64(max(0, min(r.w, mx-r.x))) / float64(r.w)
	p := &a.Parts[a.selected]
	next := *p
	switch p.Kind {
	case "pot":
		next.Wiper = math.Round(100*position) / 100
	case "photoresistor", "photodiode":
		// Log scale from darkness to direct sunlight.
		next.Lux = math.Round(math.Pow(100001, position) - 1)
	case "thermistor":
		next.Celsius = math.Round(200*position) - 50
	case "sparkGap":
		next.Value = math.Round(math.Pow(1e5, position)*10) / 10
		next.Unit = ""
	default:
		return
	}
	if next == *p {
		return
	}
	if !a.sliderChanged {
		a.remember(a.clone())
		a.sliderChanged = true
	}
	*p = next
	a.inputsChanged, a.redraw = true, true
}

func (a *app) sliderControl(dst *screen, p part) {
	title, value, position := "Wiper position", fmt.Sprintf("%.0f%%", 100*p.Wiper), p.Wiper
	lo, hi := "A", "B"
	switch p.Kind {
	case "photoresistor", "photodiode":
		title, value, position = "Illumination", eng(p.Lux, "lx"), math.Log1p(p.Lux)/math.Log(100001)
	case "thermistor":
		title, value, position = "Temperature", fmt.Sprintf("%g C", p.Celsius), (p.Celsius+50)/200
	case "sparkGap":
		title, value, position = "Breakdown", eng(p.Value, "V"), math.Log10(p.Value)/5
	}
	if p.Kind != "pot" {
		lo, hi = "-", "+"
	}
	r := a.sliderTrack()
	y := r.y + r.h/2
	x := r.x + int(math.Round(float64(r.w)*max(0, min(1, position))))
	hot := a.action(rect{r.x - 10, r.y, r.w + 20, r.h}, "Drag to adjust "+strings.ToLower(title), func() {
		a.sliding, a.sliderChanged = true, false
		a.moveSlider(a.mx)
	})
	txt(dst, title, r.x-22, y-30, 13, muted)
	number(dst, value, r.x+r.w+22, y-30, 14, white)
	mid(dst, lo, r.x-17, y, 13, soft)
	mid(dst, hi, r.x+r.w+17, y, 13, soft)
	box(dst, rect{r.x, y - 2, r.w, 4}, 2, border)
	if x > r.x {
		box(dst, rect{r.x, y - 2, x - r.x, 4}, 2, blue)
	}
	if hot || a.sliding {
		circle(dst, x, y, 11, blueBg)
	}
	circle(dst, x, y, 7, blue)
	circle(dst, x, y, 3, white)
}

func (a *app) inspectorSection() int {
	extra := 0
	p := a.Parts[a.selected]
	switch {
	case p.Kind == "LED", p.Kind == "wire", p.hasSlider():
		extra = 48
	case p.Kind == "sine", p.Kind == "pulse", p.Kind == "transformer", p.Kind == "lamp":
		extra = secondFieldOffset
	}
	return header + 203 + extra
}

func (a *app) inspector(dst *screen) {
	x := a.w - right
	fill(dst, rect{x, header, 1, a.h - header - status}, edge)
	x += 20
	icon(dst, "sliders", x+8, header+30, muted)
	strong(dst, "Inspector", x+29, header+29, 17, white)
	if a.selected < 0 {
		txt(dst, "Select a component to", x, header+82, 15, muted)
		txt(dst, "edit it or view readings.", x, header+104, 15, muted)
		return
	}
	if a.group != nil {
		y := header + 78
		strong(dst, fmt.Sprintf("%d selected", len(a.group)), x, y, 17, blue)
		a.iconButton(dst, x+149, y, "rotate", "Rotate selection  R", false, true, a.rotate)
		a.iconButton(dst, x+189, y, "delete", "Delete selection  Del", false, true, a.remove)
		fill(dst, rect{x, y + 31, right - 40, 1}, edge)
		txt(dst, "Component colour", x, y+56, 13, muted)
		a.colorControl(dst, x, y+76)
		y += 96
		fill(dst, rect{x, y + 31, right - 40, 1}, edge)
		for i, s := range []string{"Drag a highlighted part", "to move the selection.", "", "Ctrl+C copies the selection.", "Ctrl+X cuts the selection.", "Ctrl+V previews a paste.", "X / Y mirror the selection.", "", "Shift-click to add or remove.", "Esc clears the selection."} {
			txt(dst, s, x, y+57+i*22, 14, soft)
		}
		return
	}
	p := a.Parts[a.selected]
	info := library[p.Kind]
	section := a.inspectorSection()
	y := header + 77
	box(dst, rect{x, y - 20, 42, 42}, 8, blueBg)
	dy := 0
	if p.Kind == "ground" {
		dy = -6
	}
	if p.Kind == "power" {
		dy = 6
	}
	glyph := part{Kind: p.Kind, Wiper: p.Wiper}
	if p.Chip != nil && blockNames[p.Chip.Gate] != "" {
		glyph.Kind = p.Chip.Gate
		info.name = blockNames[glyph.Kind]
	}
	if p.is555() {
		info.name = toolName(timer555)
	}
	if p.SampleGate && (p.Kind == "NMOS" || p.Kind == "PMOS") {
		info.property = "Threshold (1-step gate delay)"
	}
	if gate := p.gateKind(); gate != "" {
		glyph.Kind = gate
		glyph.Chip = &board{Gate: gate}
		info.name = toolName("CMOS " + gate)
		if gate == "opamp" {
			info.name = toolName(gate)
		}
		if gate == "comparator" {
			info.name = library[gate].name
		}
	}
	symbol(dst, glyph, x+21, y+dy, 8, blue, blue, 0)
	strong(dst, info.name, x+54, y-10, 16, white)
	txt(dst, p.ID, x+54, y+11, 14, muted)
	if p.Kind != "port" {
		a.iconButton(dst, x+189, y, "delete", "Delete  Del", false, true, a.remove)
	}
	w := right - 40
	y += 51
	if p.isPackage() {
		a.packageInspector(dst, p, x, y)
		return
	} else if p.Kind == "mcu" {
		a.mcuInspector(dst, p, x, y)
		return
	} else if p.analogBlock() {
		a.rails(dst, x, y)
		a.iconButton(dst, x+w-17, y+14, "rotate", "Rotate  R", false, true, a.rotate)
		a.iconButton(dst, x+w-17, y+49, "grid", "Edit CMOS circuit", false, true, func() { a.enterChip(a.selected) })
	} else if p.Kind == "chip" {
		a.chipInspector(dst, p, x, y)
		return
	} else if p.Kind == "label" || p.Kind == "port" {
		title := "Label text"
		if p.Kind == "port" {
			title = fmt.Sprintf("Pin %s%d label", p.Side, p.Number)
		}
		a.textControl(dst, "text", title, p.Text, x, y, w)
		if p.Kind == "label" {
			return
		}
		a.iconButton(dst, x+w-17, header+77, "rotate", "Rotate  R", false, true, a.rotate)
	} else if p.Kind == "ammeter" || p.Kind == "nodeMeter" || p.isVoltmeter() || p.isProbe() {
		desc := []string{"Voltage relative to", "ground"}
		switch p.Kind {
		case "ammeter":
			desc = []string{"Connect in series", "10 mOhm shunt"}
		case "nodeMeter":
			desc = []string{"Total current through", "the connected node"}
		case "nodeProbe":
			desc = []string{"Select a channel for", "this node below"}
		case "voltmeter", "probe":
			desc = []string{"+ Signal   - Reference", eng(p.inputOhms(), "Ohm") + " input"}
		}
		for i, s := range desc {
			txt(dst, s, x, y+9+22*i, 14, soft)
		}
		a.iconButton(dst, x+w-17, y+21, "rotate", "Rotate  R", false, true, a.rotate)
	} else {
		r := rect{x, y + 16, w - 46, 36}
		if info.property != "" {
			txt(dst, info.property, x, y, 13, muted)
			a.valueControl(dst, p.field(false), r)
		} else if p.Kind == "opamp" {
			a.rails(dst, x, y)
		} else if p.Kind == "ideal" {
			txt(dst, "Ideal feedback", x, y, 13, muted)
			txt(dst, "V+ = V-", x, y+32, 15, white)
		} else if p.Kind == "switch" || p.Kind == "button" {
			txt(dst, "Contact", x, y, 13, muted)
			s := "Open"
			if p.Closed {
				s = "Closed"
			}
			if p.Kind == "button" {
				s = "Hold to press"
				if a.held == p.ID {
					s = "Pressed"
				}
			}
			c := raised
			if a.action(r, "", func() { a.operate(a.selected) }) {
				c = blueBg
			}
			frame(dst, r, 7, c, border)
			mid(dst, s, x+r.w/2, y+33, 14, white)
		} else {
			txt(dst, "Connection", x, y, 13, muted)
			txt(dst, p.ID, x, y+32, 15, white)
		}
		a.iconButton(dst, x+w-17, y+34, "rotate", "Rotate  R", false, true, a.rotate)
		switch {
		case p.Kind == "LED", p.Kind == "wire":
			a.colorControl(dst, x, y+68)
		case p.hasSlider():
			a.sliderControl(dst, p)
		case p.Kind == "sine", p.Kind == "pulse", p.Kind == "transformer", p.Kind == "lamp":
			title := "Frequency"
			if p.Kind == "transformer" {
				title = "Secondary turns"
			}
			if p.Kind == "lamp" {
				title = "Rated power"
			}
			txt(dst, title, x, y+secondFieldOffset, 13, muted)
			r.y += secondFieldOffset
			a.valueControl(dst, p.field(true), r)
		}
	}
	y = section
	fill(dst, rect{x, y, w, 1}, edge)
	strong(dst, "MEASUREMENTS", x, y+25, 11, muted)
	a.measurements(dst)
	if !a.readings[a.selected].hasCurrent && p.Kind != "wire" && !p.isProbe() && !p.isVoltmeter() && p.Kind != "port" {
		return
	}
	y += 138
	fill(dst, rect{x, y, w, 1}, edge)
	strong(dst, "SCOPE CHANNELS", x, y+25, 11, muted)
	for i, col := range traceColors {
		r := rect{x + i%2*108, y + 45 + i/2*40, 98, 33}
		bgColor, outline := panel, border
		hot := a.action(r, "Toggle voltage trace", func() { a.channel(i) })
		if a.Channels[i] == p.ID {
			outline = col
			bgColor = ink{R: panel.R + col.R/7, G: panel.G + col.G/7, B: panel.B + col.B/7, A: 255}
		} else if hot {
			bgColor = raised
		}
		frame(dst, r, 6, bgColor, outline)
		circle(dst, r.x+25, r.y+17, 4, col)
		mid(dst, fmt.Sprintf("CH %d", i+1), r.x+56, r.y+16, 13, col)
	}
}

func (a *app) rails(dst *screen, x, y int) {
	r := a.readings[a.selected]
	fill(dst, rect{x, y - 10, 160, 63}, panel)
	title, clr := "Supply rails", muted
	if a.seconds > 0 && r.positive-r.negative <= 1 {
		title, clr = "Supply off", gold
	}
	txt(dst, title, x, y, 13, clr)
	names := [2]string{"VS+", "VS-"}
	if a.Parts[a.selected].is555() {
		names = [2]string{"VCC", "GND"}
	} else if b := a.Parts[a.selected].Chip; b != nil && blockNames[b.Gate] != "" {
		names = [2]string{"VDD", "VSS"}
	}
	for i, volts := range []float64{r.positive, r.negative} {
		row := y + 22 + i*20
		txt(dst, names[i], x, row, 14, soft)
		number(dst, eng(volts, "V"), x+148, row, 15, white)
	}
}

func (a *app) measurements(dst *screen) {
	y := a.inspectorSection()
	p, r := a.Parts[a.selected], a.readings[a.selected]
	vlabel, ilabel := "Voltage", "Current"
	if p.hasOutput() || p.analogBlock() {
		vlabel, ilabel = "Output", "Output I"
	}
	if p.Chip != nil {
		switch p.Chip.Gate {
		case "TG":
			vlabel, ilabel = "Voltage B", "Current at B"
		case "DFF", "SR", "JK":
			vlabel, ilabel = "Output Q", "Current at Q"
		}
	}
	switch p.Kind {
	case "ammeter":
		vlabel = "Voltage drop"
	case "voltmeter", "probe":
		vlabel, ilabel = "V(+) - V(-)", "Input current"
	case "wire", "nodeVoltmeter", "nodeMeter", "nodeProbe", "port":
		vlabel = "Node voltage"
		if p.Kind == "wire" && r.hasCurrent {
			ilabel = "Current at start"
		}
		if p.Kind == "nodeMeter" {
			ilabel = "Node flow"
		}
	case "pot":
		vlabel, ilabel = "Wiper voltage", "Current at A"
	case "relay":
		vlabel, ilabel = "Coil voltage", "Coil current"
	case "transformer":
		vlabel, ilabel = "Primary V", "Primary I"
	case "thyristor":
		vlabel, ilabel = "VAK", "Anode I"
	case "triac":
		vlabel, ilabel = "MT2 - MT1", "MT2 current"
	case "NMOS", "PMOS":
		vlabel, ilabel = "VDS", "Drain I"
	case "NPN", "PNP":
		vlabel, ilabel = "VCE", "Collector I"
	}
	values := [3]string{eng(r.volts, "V"), eng(r.amps, "A"), eng(r.power, "W")}
	for i, name := range []string{vlabel, ilabel, "Power"} {
		row := y + 55 + i*29
		txt(dst, name, a.w-right+20, row, 14, soft)
		if !r.hasCurrent && i > 0 && !(i == 1 && p.Kind == "nodeMeter") {
			values[i] = "-"
		}
		number(dst, values[i], a.w-20, row+1, 15, white)
	}
}

var ledColors = [channelCount]string{defaultLEDColor, "#50E59C", "#4DA6FF", "#FF5353", "#C493FF", "#47D9F5", "#FF78BE", "#E4EF66"}
var traceColors = func() (colors [channelCount]ink) {
	for i, hex := range ledColors {
		v, _ := parseColor(hex)
		colors[i] = rgb(v)
	}
	return
}()

const resizeTip = "Drag to resize the oscilloscope"

func (a *app) layoutScope() {
	height := a.scopeHeight
	if height == 0 {
		height = min(290, a.h*30/100)
	}
	height = max(180+a.toolHeight()+a.scopeBar().extra, min(height, a.h-header-status-230))
	if a.collapsed {
		height = 46
	}
	a.canvas = rect{left, header, a.w - left - right, a.h - header - status - height}
	a.redraw = true
}

func (a *app) resizeScope(y int) {
	a.scopeHeight = max(180, min(a.h-status-y+a.resizeOffset, a.h-header-status-230))
	a.layoutScope()
}

func (a *app) toggleScope() {
	a.collapsed = !a.collapsed
	a.layoutScope()
}

func (a *app) scope(dst *screen) {
	top := header + a.canvas.h
	end := a.w - right
	fill(dst, rect{left, top, a.canvas.w, 1}, edge)
	if a.collapsed {
		icon(dst, "wave", left+29, top+25, mint)
		strong(dst, "Oscilloscope", left+49, top+24, 16, white)
		if a.armed != nil {
			txt(dst, "Trigger armed", left+180, top+24, 13, gold)
		}
		a.iconButton(dst, end-28, top+24, "plus", "Restore oscilloscope", false, true, a.toggleScope)
		return
	}
	hot := a.action(rect{left, top - 5, a.canvas.w, 12}, resizeTip, func() { a.resizing = true; a.resizeOffset = a.my - top })
	grip := border
	if hot || a.resizing {
		grip = blue
	}
	box(dst, rect{left + a.canvas.w/2 - 26, top - 1, 52, 4}, 2, grip)
	b := a.scopeBar()
	a.scopeButton(dst, b.collapseX, b.center, scopeH, "", "Minimise oscilloscope", false, a.toggleScope)
	icon(dst, "minus", b.collapseX+scopeH/2, b.center, soft)
	a.scopeButtons(dst, b)
	a.timeControl(dst, b.timeX, b.center)
	a.plot(dst)
}

const (
	scopeH    = 32
	scopeGap  = 6
	scopeTab  = 74
	scopeTime = 148
)

type scopeBar struct {
	x, center, cols, pitch, extra, timeX, collapseX int
}

func (a *app) scopeBar() scopeBar {
	// Reserve the controls first. Split leftover pixels between the outer
	// margins so every channel and every internal gap stays identical.
	const fixed = 2*(scopeTab+scopeGap) + scopeTime + scopeGap + scopeH
	available := a.w - left - right - 24 - fixed
	cols, extra := channelCount, 0
	if available/cols < scopeTab+scopeGap {
		cols, extra = channelCount/2, scopeH+scopeGap
	}
	x := left + 12 + (available%cols)/2
	pitch := available / cols
	timeX := x + 2*(scopeTab+scopeGap) + cols*pitch
	return scopeBar{x, header + a.canvas.h + 10 + (scopeH+extra)/2, cols, pitch, extra, timeX, timeX + scopeTime + scopeGap}
}

func (a *app) legendCell(ch int) rect {
	b := a.scopeBar()
	x := b.x + 2*(scopeTab+scopeGap) + ch%b.cols*b.pitch
	y := b.center - (scopeH+b.extra)/2 + ch/b.cols*(scopeH+scopeGap)
	return rect{x, y, b.pitch - scopeGap, scopeH}
}

func (a *app) legendAt(x, y int) int {
	if !a.collapsed && !a.menu && !a.unitMenu && !a.resizing && !a.dragging && !a.boxing {
		for i, id := range a.Channels {
			if id != "" && a.legendCell(i).contains(x, y) {
				return i
			}
		}
	}
	return -1
}

func (a *app) scopeLegend(dst *screen, values sample, cursor bool) {
	hover := a.legendAt(a.mx, a.my)
	for i, id := range a.Channels {
		r := a.legendCell(i)
		x, y := r.x, r.y+r.h/2
		fill(dst, rect{x - 1, r.y - 1, r.w + 2, r.h + 2}, panel)
		back, outline := bg, border
		if i == hover {
			back, outline = raised, traceColors[i]
		}
		frame(dst, r, 6, back, outline)
		if cursor && id != "" {
			name := fmt.Sprintf("CH%d", i+1)
			if r.w < 100 {
				name = fmt.Sprint(i + 1)
			}
			fitText(dst, name+" "+eng(values[i], "V"), x+r.w/2, y, 13, float64(r.w-6), traceColors[i])
			continue
		}
		if id == "" {
			id = "-"
		} else if len(a.parents) > 0 {
			if j := a.index(id); j >= 0 && a.Parts[j].Kind == "port" {
				id = a.Parts[j].pinName()
			}
		}
		labelX := x + 6
		if r.w >= 90 {
			circle(dst, x+10, y, 3, traceColors[i])
			labelX = x + 18
		}
		strong(dst, fmt.Sprintf("CH%d", i+1), labelX, y, 12, traceColors[i])
		start, end := labelX+27, x+r.w-5
		fitText(dst, id, (start+end)/2, y, 13, float64(end-start), soft)
	}
}
func (a *app) plotBounds() rect {
	top := header + a.canvas.h
	x, y := left+64, top+10+scopeH+16+a.scopeBar().extra+a.toolHeight()
	w, h := a.w-right-x-28, a.h-y-status-32
	return rect{x, y, w + 1, h + 1}
}
func (a *app) plot(dst *screen) {
	r := a.plotBounds()
	x, y, w, h := r.x, r.y, r.w-1, r.h-1
	values, age, cursor := a.cursorSample(r)
	a.scopeLegend(dst, values, cursor)
	if a.scopePanel == "Measure" {
		a.measurementRow(dst, y-16-scopeH/2)
	}
	fill(dst, rect{left, y - 10, a.canvas.w, a.h - status - y + 10}, panel)
	fill(dst, rect{x, y, w, h}, bg)
	lo, hi := 0.0, 5.0
	start, count := a.visibleHistory()
	window := a.scopeWindow()
	for ch, id := range a.Channels {
		if id == "" {
			continue
		}
		for j := range count {
			v := a.history[(start+j)%len(a.history)][ch]
			lo = math.Min(lo, v)
			hi = math.Max(hi, v)
		}
	}
	lo, hi = math.Floor(lo+1e-9), math.Ceil(hi-1e-9)
	for i := range 6 {
		py := y + i*h/5
		fill(dst, rect{x, py, w, 1}, edge)
		number(dst, fmt.Sprintf("%.3g V", hi-float64(i)*(hi-lo)/5), x-11, py, 12, muted)
	}
	for i := range 11 {
		px := x + i*w/10
		fill(dst, rect{px, y, 1, h}, edge)
		if w >= 710 || i%2 == 0 {
			label(dst, a.tickLabel(i), px, y+h+16, 12, muted, mono, text.AlignCenter)
		}
	}
	for ch, id := range a.Channels {
		if id == "" || a.filled < 1 {
			continue
		}
		// Merge straight runs, testing every sample against a subpixel
		// error bound. Restrict the allowed slope as each point arrives.
		var startX, startY, lastX, lastY float32
		var low, high float32
		const tolerance = 0.12
		a.tracePoints(ch, start, count, w, func(i int, v float64) {
			px := float32(x+w) - float32((count-1-i)*w)/float32(window)
			py := float32(y) + float32(float64(h)*(hi-v)/(hi-lo))
			if i == 0 {
				startX, startY = px, py
				low, high = -math.MaxFloat32, math.MaxFloat32
			} else {
				dx, dy := px-startX, py-startY
				slope := dy / dx
				if slope < low || slope > high {
					segment(dst, startX, startY, lastX, lastY, 2, traceColors[ch])
					startX, startY = lastX, lastY
					low, high = -math.MaxFloat32, math.MaxFloat32
					dx, dy = px-startX, py-startY
				}
				low = max(low, (dy-tolerance)/dx)
				high = min(high, (dy+tolerance)/dx)
			}
			lastX, lastY = px, py
		})
		segment(dst, startX, startY, lastX, lastY, 2, traceColors[ch])
		circle(dst, x+w, int(math.Round(float64(lastY))), 4, traceColors[ch])
	}
	a.scopeOverlay(dst, r, lo, hi, values, age, cursor)
}

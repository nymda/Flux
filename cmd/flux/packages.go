package main

import (
	"fmt"
	"math"
	"strconv"

	"flux/sim"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

const sevenSegment = "sevenSegment"

var segmentPins = []string{"a", "b", "c", "d", "e", "f", "g", "K"}
var hcParts = map[string]*sim.HCPackage{}

func icTools() []string {
	tools := []string{"ICs", timer555, "mcu"}
	for i := range sim.HCParts {
		pkg := &sim.HCParts[i]
		hcParts[pkg.Part] = pkg
		library[pkg.Part] = spec{name: pkg.Part, prefix: "U"}
		tools = append(tools, pkg.Part)
	}
	return tools
}

// Four columns keep the entire family visible even at the minimum window
// size. Read down each column in part-number order.
const hcCols = 4

func (a *app) hcLayout() (rect, int, int) {
	rows := (len(sim.HCParts) + hcCols - 1) / hcCols
	row := min(40, (a.h-header-status-60)/rows)
	w := min(246, (a.w-left-36)/hcCols)
	h := rows*row + 44
	return rect{left + 5, header + (a.h-header-status-h)/2, w*hcCols + 16, h}, row, w
}

func (a *app) hcCell(i int) rect {
	frame, row, w := a.hcLayout()
	rows := (len(sim.HCParts) + hcCols - 1) / hcCols
	return rect{frame.x + 8 + i/rows*w, frame.y + 36 + i%rows*row, w, row}
}

func (a *app) hcItemAt(x, y int) string {
	for i := range sim.HCParts {
		if a.hcCell(i).contains(x, y) {
			return sim.HCParts[i].Part
		}
	}
	return ""
}

func (a *app) hcDropdown(dst *screen) {
	b, _, w := a.hcLayout()
	frame(dst, b, 9, bar, border)
	strong(dst, "74HC series", b.x+17, b.y+18, 15, white)
	fill(dst, rect{b.x + 10, b.y + 33, b.w - 20, 1}, edge)
	for col := 1; col < hcCols; col++ {
		fill(dst, rect{b.x + 8 + col*w, b.y + 39, 1, b.h - 50}, edge)
	}
	for i, pkg := range sim.HCParts {
		r := a.hcCell(i)
		c, detail := soft, muted
		if r.contains(a.mx, a.my) || a.tool == pkg.Part {
			box(dst, rect{r.x + 3, r.y + 1, r.w - 6, r.h - 2}, 5, blueBg)
			c, detail = blue, white
		}
		strong(dst, pkg.Part, r.x+10, r.y+r.h/2, 12, c)
		txt(dst, pkg.Function, r.x+84, r.y+r.h/2, 11, detail)
	}
}

func (p part) isPackage() bool { return p.Kind == sevenSegment || hcParts[p.Kind] != nil }
func (p part) validTrace(n int) bool {
	if p.Kind == "mcu" {
		return n >= 0 && n < sim.GPIOCount
	}
	if p.Kind == sevenSegment {
		return n >= 1 && n <= 7
	}
	pkg := hcParts[p.Kind]
	return pkg != nil && n >= 1 && n <= len(pkg.Pins)
}

func (s simulation) relativePin(id string, pin, ref int) float64 {
	v, _ := s.PinVoltage(id, pin)
	g, _ := s.PinVoltage(id, ref)
	return v - g
}

// Keep multi-pin readings separate from the common two-terminal case.
// Only completed worker results update the inspector.
type packageReading struct {
	volts, amps [24]float64
}

func (a *app) measurePackage(id, model string, count, ref int) packageReading {
	if a.packageData == nil {
		a.packageData = map[string]packageReading{}
	}
	var r packageReading
	g, _ := a.sim.PinVoltage(model, ref)
	for i := range count {
		v, _ := a.sim.PinVoltage(model, i)
		r.volts[i] = v - g
		r.amps[i], _ = a.sim.Current(model, i)
	}
	a.packageData[id] = r
	return r
}

// Local coordinates follow the conventional a, b, c, d, e, f, g order.
var digitBars = [7][4]float64{
	{-1.36, -4.05, 1.36, -4.05}, {1.75, -3.62, 1.75, -.42},
	{1.75, .42, 1.75, 3.62}, {1.36, 4.05, -1.36, 4.05},
	{-1.75, 3.62, -1.75, .42}, {-1.75, -.42, -1.75, -3.62}, {-1.36, 0, 1.36, 0},
}

func (a *app) drawPackage(dst *screen, p part, b rect, at point, pins []point, outline ink, paint leadPainter, r reading) {
	u := a.grid()
	xAxis, yAxis := p.orientation().apply(point{1, 0}), p.orientation().apply(point{0, 1})
	pos := func(x, y float64) (float32, float32) {
		return float32(float64(at.X) + u*(x*float64(xAxis.X)+y*float64(yAxis.X))),
			float32(float64(at.Y) + u*(x*float64(xAxis.Y)+y*float64(yAxis.Y)))
	}
	printAt := func(s string, x, y, size float64, col ink, along bool) {
		if a.zoom <= .33 {
			return
		}
		px, py := pos(x, y)
		var opt text.DrawOptions
		opt.PrimaryAlign, opt.SecondaryAlign = text.AlignCenter, text.AlignCenter
		if along == (p.Turn%2 == 0) {
			opt.GeoM.Rotate(-math.Pi / 2)
		}
		opt.GeoM.Translate(float64(px), float64(py))
		opt.ColorScale.ScaleWithColor(col)
		text.Draw(dst, s, &text.GoTextFace{Source: mono, Size: max(1, math.Round(size*u))}, &opt)
	}
	for _, q := range pins {
		t := a.screen(q)
		end := t
		if xAxis.X != 0 {
			end.X = at.X
		} else {
			end.Y = at.Y
		}
		paint.draw(dst, q, float32(t.X), float32(t.Y), float32(end.X), float32(end.Y), 2, mint)
	}
	frame(dst, b, max(2, int(.3*u)), rgb(0x191f2c), outline)
	selected := a.selected >= 0 && a.group == nil && a.Parts[a.selected].ID == p.ID
	if p.Kind == sevenSegment {
		value, _ := parseColor(p.ledColor())
		on := rgb(value)
		for i, s := range digitBars {
			x1, y1 := pos(s[0], s[1])
			x2, y2 := pos(s[2], s[3])
			w := float32(.46 * u)
			segment(dst, x1, y1, x2, y2, w, rgb(0x303747))
			if alpha := r.segments[i]; alpha != 0 {
				on.A = alpha
				segment(dst, x1, y1, x2, y2, w, on)
			}
			c := soft
			if selected && a.pinIndex == i {
				c = mint
			}
			printAt(segmentPins[i], -2.56, float64(2*i-6), .55, c, false)
		}
		printAt("K", 2.56, 0, .53, blue, false)
		printAt(p.ID, 0, 5.75, .56, soft, false)
		return
	}
	pkg := hcParts[p.Kind]
	n := len(pins) / 2
	// Cut the notch into the pin-1 end. Its position and the pin-1 dot
	// transform with the package even when the text is kept upright.
	top := -float64(n) - .18
	cx, cy := pos(0, top)
	disk(dst, cx, cy, float32(.75*u), 0, bg)
	px, py := pos(-.75, top)
	for i := 1; i <= 20; i++ {
		angle := math.Pi * float64(i) / 20
		x, y := pos(-.75*math.Cos(angle), top+.75*math.Sin(angle))
		segment(dst, px, py, x, y, 1.4, outline)
		px, py = x, y
	}
	px, py = pos(-2.54, top+.46)
	disk(dst, px, py, float32(.13*u), 0, muted)
	if a.zoom <= .33 {
		return
	}
	for i, name := range pkg.Pins {
		side, row := -1, i
		if i >= n {
			side, row = 1, 2*n-i-1
		}
		x, y := float64(side), float64(2*row+1-n)
		c := soft
		switch name {
		case "GND", "VEE":
			c = blue
		case "VCC":
			c = gold
		case "NC":
			c = dim
		}
		if selected && a.pinIndex == i {
			c = mint
		}
		printAt(strconv.Itoa(i+1), x*2.64, y, .43, muted, false)
		printAt(name, x*1.52, y, min(.52, 2.52/float64(len(name))), c, false)
	}
	printAt(pkg.Part, 0, -.8, .7, white, true)
	printAt(p.ID, 0, float64(n)-2, .54, blue, true)
}

func (p part) packagePin(i int) (int, string) {
	if p.Kind == sevenSegment {
		return i, segmentPins[i]
	}
	pkg := hcParts[p.Kind]
	n := i / 2
	if i%2 == 1 {
		n = len(pkg.Pins) - 1 - n
	}
	return n, pkg.Pins[n]
}

func (p part) packageCount() int {
	if p.Kind == sevenSegment {
		return 7
	}
	return len(hcParts[p.Kind].Pins)
}

func (p part) pinTop() int {
	if p.Kind == sevenSegment {
		return header + 319
	}
	return header + 204
}

func (a *app) packageInspector(dst *screen, p part, x, y int) {
	if p.Kind == sevenSegment {
		txt(dst, "Forward voltage", x, y, 13, muted)
		a.valueControl(dst, p.field(false), rect{x, y + 16, 160, 36})
		a.colorControl(dst, x, y+69)
		txt(dst, "Common cathode (K)", x, y+126, 14, soft)
	} else {
		strong(dst, hcParts[p.Kind].Function, x, y, 14, soft)
		txt(dst, fmt.Sprintf("DIP-%d    / = active low", p.packageCount()), x, y+24, 13, muted)
	}
	a.iconButton(dst, x+189, y+17, "rotate", "Rotate  R", false, true, a.rotate)
	a.packageReadings(dst, p)
	for i := range p.packageCount() {
		n, name := p.packagePin(i)
		r := rect{x + i%2*106, p.pinTop() + i/2*23, 101, 22}
		a.action(r, "Measure "+name, func() { a.pinIndex = n })
	}
	a.pinChannels(dst, x, header+556, pinTrace(p.ID, a.pinIndex+1))
}

func (a *app) packageReadings(dst *screen, p part) {
	x, y := a.w-right+20, p.pinTop()
	r := a.packageData[p.ID]
	s := a.readings[a.selected]
	fill(dst, rect{x, y - 39, 207, header + 549 - y + 39}, panel)
	title := "VCC " + eng(s.volts, "V")
	if p.Kind == sevenSegment {
		title = "Total"
	}
	txt(dst, title, x, y-22, 12, soft)
	number(dst, eng(s.amps, "A"), x+136, y-22, 12, soft)
	number(dst, eng(s.power, "W"), x+206, y-22, 12, soft)
	for i := range p.packageCount() {
		n, name := p.packagePin(i)
		x, y := x+i%2*106, y+i/2*23
		if n == a.pinIndex {
			box(dst, rect{x, y, 101, 22}, 4, blueBg)
		}
		if p.Kind != sevenSegment {
			number(dst, strconv.Itoa(n+1), x+17, y+11, 11, muted)
		}
		txt(dst, name, x+21, y+11, 11, soft)
		v := r.volts[n]
		c := muted
		if v > 1 {
			c = mint
		}
		if math.Abs(v) < .005 {
			v = 0
		}
		number(dst, fmt.Sprintf("%.2f", v), x+98, y+11, 12, c)
	}
	n := a.pinIndex
	name := "Segment " + string(rune('a'+n))
	if pkg := hcParts[p.Kind]; pkg != nil {
		name = fmt.Sprintf("Pin %d  %s", n+1, pkg.Pins[n])
	}
	y += ((p.packageCount()+1)/2)*23 + 16
	strong(dst, name, x, y, 12, blue)
	number(dst, eng(r.volts[n], "V"), x+206, y, 13, white)
	txt(dst, "Pin current", x, y+21, 12, muted)
	number(dst, eng(r.amps[n], "A"), x+206, y+21, 13, white)
	strong(dst, "SCOPE CHANNELS", x, header+538, 11, muted)
}

package main

import (
	"flux/internal/firmware"
	"fmt"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// Opt in with FLUX_PREVIEW=1 on a machine with a desktop.
type preview struct {
	*app
	done bool
	err  error
}

func (p *preview) Update() error {
	if p.done {
		return ebiten.Termination
	}
	return p.app.Update()
}
func (p *preview) Draw(dst *screen) {
	if p.done {
		return
	}
	p.app.Draw(dst)
	// Check the symbol itself against a transparent target, independent of
	// the selection highlight, background grid and the simulated current.
	swatch := ebiten.NewImage(144, 48)
	led := part{Kind: "LED", LEDColor: "#20B070"}
	symbol(swatch, led, 24, 24, 10, white, mint, 0)
	symbol(swatch, led, 72, 24, 10, white, mint, 255)
	symbol(swatch, led, 120, 24, 10, white, mint, 128)
	if half := swatch.At(120, 24); half != (ink{R: 16, G: 88, B: 56, A: 128}) {
		p.done, p.err = true, fmt.Errorf("half brightness: %v", half)
		return
	}
	if off, on := swatch.At(24, 24), swatch.At(72, 24); off != (ink{}) || on != rgb(0x20B070) {
		p.done, p.err = true, fmt.Errorf("LED centres: off=%v on=%v", off, on)
		return
	}
	im := image.NewRGBA(dst.Bounds())
	dst.ReadPixels(im.Pix)
	for _, size := range []image.Point{{1360, 840}, {1120, 720}, {1920, 1080}} {
		if err := checkPartialDraw(size); err != nil {
			p.done, p.err = true, err
			return
		}
		if err := checkControls(size); err != nil {
			p.done, p.err = true, err
			return
		}
	}
	p.done = true
	p.err = savePreview("preview", im)
	if p.err != nil {
		return
	}
	{
		a := &app{}
		a.Layout(im.Bounds().Dx(), im.Bounds().Dy())
		a.open(example(6))
		a.selectOne(a.index("V1"))
		a.mx, a.my = a.w-45, a.h-14
		if !a.stepInput() {
			p.err = fmt.Errorf("dt hover failed")
			return
		}
		r := a.stepTrack()
		a.mx, a.my = r.x+r.w*2/3, r.y+10
		if !a.stepInput() {
			p.err = fmt.Errorf("dt popup lost hover")
			return
		}
		a.moveStep(a.mx)
		for range 50 {
			a.submit(maxBatch)
		}
		a.Draw(dst)
		dst.ReadPixels(im.Pix)
		if p.err = savePreview("timestep", im); p.err != nil {
			return
		}
		a.mx, a.my = 0, 0
		if a.stepInput() || a.stepOpen {
			p.err = fmt.Errorf("dt popup stuck")
			return
		}
	}
	{
		a := &app{}
		a.Layout(im.Bounds().Dx(), im.Bounds().Dy())
		a.open(mcuDemo())
		defer a.sim.Close()
		for i := range len(groups) - 3 {
			a.toggleGroup(i)
		}
		for range 175 {
			a.submit(maxBatch)
		}
		a.openEditor(0)
		a.running = true
		a.Draw(dst)
		dst.ReadPixels(im.Pix)
		if p.err = savePreview("mcu", im); p.err != nil {
			return
		}
		b := blank()
		controller(&b, point{-7, 0}, firmware.Starter, 5, 0)
		controller(&b, point{7, 0}, `function init()
    pinMode(1, INPUT_PULLUP)
end

function loop()
    print("GPIO1", analogRead(1))
    delay(1)
end`, 3.3, 0)
		a.open(b)
		defer a.sim.Close()
		for range 8 {
			a.submit(maxBatch)
		}
		a.openEditor(0)
		a.openEditor(3)
		a.Draw(dst)
		dst.ReadPixels(im.Pix)
		if p.err = savePreview("mcu-editors", im); p.err != nil {
			return
		}
		a.open(displayDemo())
		defer a.sim.Close()
		a.search = "74HC"
		for range 78 {
			a.submit(maxBatch)
		}
		if a.fault != nil {
			p.err = a.fault
			return
		}
		for i, name := range []string{"74hc", "seven-segment"} {
			a.selectOne(1 + i)
			a.redraw = true
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview(name, im); p.err != nil {
				return
			}
		}
		a.search = ""
		a.hcMenu, a.redraw = true, true
		r := a.hcCell(3)
		a.mx, a.my = r.x+10, r.y+10
		a.Draw(dst)
		dst.ReadPixels(im.Pix)
		if p.err = savePreview("74hc-menu", im); p.err != nil {
			return
		}
	}
	for _, ex := range []struct {
		index int
		name  string
	}{{4, "opamp"}, {5, "logic"}, {6, "divider"}, {7, "chip"}, {8, "cmos"}, {9, "relay"}, {10, "555"}} {
		a := &app{}
		a.open(example(ex.index))
		a.Layout(im.Bounds().Dx(), im.Bounds().Dy())
		if ex.index == 10 {
			for i := range len(groups) - 3 {
				a.toggleGroup(i)
			}
			a.selectOne(a.index("X1"))
		} else if ex.index == 9 {
			a.toggleGroup(0)
			a.toggleGroup(1)
			a.selectOne(a.index("K1"))
		} else if ex.index == 8 {
			for i := range len(groups) - 2 {
				a.toggleGroup(i)
			}
			a.selectOne(a.index("X1"))
		} else if ex.index == 7 {
			a.selectOne(a.index("X1"))
		} else if ex.index != 6 {
			_, a.scroll = a.paletteSize()
		}
		for j := range 215 {
			if ex.index == 9 && j == 80 {
				if a.readings[a.index("LP1")].alpha < 150 || a.readings[a.index("LP2")].alpha != 0 {
					p.err = fmt.Errorf("relay normally closed contact")
					return
				}
				a.operate(a.index("S1"))
			}
			a.submit(maxBatch)
		}
		if a.fault != nil {
			p.err = a.fault
			return
		}
		if ex.index == 9 && (a.readings[a.index("LP2")].alpha < 180 || a.readings[a.index("LP1")].alpha > 100) {
			p.err = fmt.Errorf("relay lamp changeover: LP1=%d, LP2=%d", a.readings[a.index("LP1")].alpha, a.readings[a.index("LP2")].alpha)
			return
		}
		a.Draw(dst)
		dst.ReadPixels(im.Pix)
		if p.err = savePreview(ex.name, im); p.err != nil {
			return
		}
		if ex.index == 10 {
			clock := a.clockBounds()
			a.submit(stepsPerTick)
			a.mx, a.my = clock.x+clock.w/2, clock.y+clock.h/2
			a.redraw = true
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("solver-timing", im); p.err != nil {
				return
			}
			cell := a.legendCell(1)
			a.mx, a.my = cell.x+cell.w/2, cell.y+cell.h/2
			a.redraw = true
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("scope-locate", im); p.err != nil {
				return
			}
			a.scopePanel, a.timing = "Measure", true
			r := a.plotBounds()
			a.mx, a.my = r.x+r.w/2, r.y+r.h/2
			a.redraw = true
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("scope-measure", im); p.err != nil {
				return
			}
			a.scopePanel = "Trigger"
			a.armTrigger()
			for i := 0; i < 40 && a.running; i++ {
				a.submit(maxBatch)
			}
			if !a.triggered || a.running {
				p.err = fmt.Errorf("555 trigger failed")
				return
			}
			a.mx, a.my = 0, 0
			a.redraw = true
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("scope-trigger", im); p.err != nil {
				return
			}
			a.scopePanel = ""
			a.notice = 0
			a.enterChip(a.index("X1"))
			for range 80 {
				a.submit(maxBatch)
			}
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("555-internal", im); p.err != nil {
				return
			}
		}
		if ex.index == 8 {
			a.enterChip(a.index("X1"))
			a.selectOne(a.index("M1"))
			for range 180 {
				a.submit(maxBatch)
			}
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if err := savePreview("nand", im); err != nil {
				p.err = err
				return
			}
			a.open(blank())
			a.choose("CMOS XOR")
			atGrid(a, point{})
			a.canvasClick(false)
			a.enterChip(a.index("X1"))
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if err := savePreview("xor-internal", im); err != nil {
				p.err = err
				return
			}
			a.open(blank())
			a.toggleScope()
			a.zoom = .85
			for j, kind := range []string{"Schmitt", "TRI", "TG", "SR", "DFF", "JK"} {
				a.choose("CMOS " + kind)
				atGrid(a, point{(j%3 - 1) * 12, j/3*12 - 7})
				a.canvasClick(false)
			}
			a.selectOne(a.index("X5"))
			a.choose("select")
			a.submit(3)
			if a.fault != nil || len(a.Parts) != 6 {
				p.err = fmt.Errorf("block placement: %v", a.fault)
				return
			}
			_, a.scroll = a.paletteSize()
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("logic-blocks", im); p.err != nil {
				return
			}
			a.enterChip(a.index("X5"))
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			if p.err = savePreview("dff-internal", im); p.err != nil {
				return
			}
		}
		if ex.index == 6 {
			a.selectOne(a.index("V1"))
			a.redraw = true
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			p.err = savePreview("sine", im)
		}
		if ex.index == 7 {
			a.enterChip(a.index("X1"))
			a.selectOne(a.index("PORT1"))
			for range 180 {
				a.submit(maxBatch)
			}
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			p.err = savePreview("inside", im)
		}
		if ex.index == 5 {
			atGrid(a, point{-8, -7})
			a.canvasClick(false)
			atGrid(a, point{3, 3})
			a.updateBox()
			if !a.boxing || !a.picked(a.index("S1")) || !a.picked(a.index("S2")) || !a.picked(a.index("U1")) {
				p.err = fmt.Errorf("selection did not include the switches and gate")
				return
			}
			a.Draw(dst)
			dst.ReadPixels(im.Pix)
			p.err = savePreview("selection", im)
		}
	}
}

func checkControls(size image.Point) error {
	a := newApp()
	a.Layout(size.X, size.Y)
	img := ebiten.NewImage(size.X, size.Y)
	defer img.Deallocate()
	draw := func() { a.redraw = true; a.Draw(img) }
	click := func(x, y int) bool {
		a.mx, a.my = x, y
		for i := len(a.targets) - 1; i >= 0; i-- {
			if a.targets[i].contains(x, y) {
				a.targets[i].click()
				draw()
				return true
			}
		}
		return false
	}
	draw()
	if !click(195, 32) || !a.menu {
		return fmt.Errorf("circuit menu did not open")
	}
	a.mx, a.my = 200, 80
	draw()
	if !a.submenu || len(a.examples) < 5 || !click(460, 80) || a.menu || a.path != "" {
		return fmt.Errorf("examples submenu failed")
	}
	a.open(example(1))
	draw()
	x := a.w - right
	if !click(x+145, 225) || !a.unitMenu || !click(x+140, header+183+4+3*30+15) || a.Parts[a.selected].Unit != "nF" {
		return fmt.Errorf("unit dropdown failed")
	}
	if !click(x+170, header+341+45+3*40+15) || a.Channels[7] != "C1" {
		return fmt.Errorf("CH8 button failed")
	}
	a.Channels = channels{"V1", "R1", "C1", "W1", "W2", "W3", "W4", "W5"}
	a.submit(30)
	draw()
	if !click(left+200, header+a.canvas.h) || !a.resizing {
		return fmt.Errorf("scope resize handle not reachable")
	}
	a.resizeScope(350)
	a.resizing = false
	draw()
	barY := a.scopeBar().center
	if !click(x-28, barY) || !a.collapsed || !click(x-28, header+a.canvas.h+24) || a.collapsed || header+a.canvas.h != 350 {
		return fmt.Errorf("scope restore failed")
	}
	row := a.plotBounds().y + scopeGap
	if !click(left+40, barY) || a.scopePanel != "Measure" || !click(left+44, row) || a.measureCh != 1 || !click(left+110, row) || !a.timing {
		return fmt.Errorf("scope measurements unreachable")
	}
	if !click(left+120, barY) || a.scopePanel != "Trigger" || !click(left+44, row) || a.triggerCh != 1 || !click(left+110, row) || a.edgeMode != 1 || !click(left+270, row) || a.edit != "trigger" {
		return fmt.Errorf("trigger settings unreachable")
	}
	a.replace, a.buffer = false, "250mV"
	if !a.commitEdit() || !click(x-70, row) || !a.running || a.armed == nil || a.armed.level != .25 || !click(x-70, row) || a.armed != nil {
		return fmt.Errorf("arming and disarming")
	}
	a.open(example(6))
	draw()
	r := a.sliderTrack()
	if !click(r.x+r.w, r.y+12) || !a.sliding || a.Parts[a.selected].Wiper != 1 {
		return fmt.Errorf("wiper control failed")
	}
	a.sliding = false
	if !click(x-71, barY) || a.scopeWindow() != samples || !click(x-185, barY) || a.scopeWindow() != 2000 || !click(x-128, barY) || a.scopeWindow() != samples {
		return fmt.Errorf("timebase buttons failed")
	}
	a.selectOne(a.index("V1"))
	draw()
	if !click(x+45, 225+secondFieldOffset) || a.edit != "frequency" {
		return fmt.Errorf("frequency control failed")
	}
	a.edit = ""
	if !click(x+145, 225+secondFieldOffset) || !a.secondUnitMenu || !click(x+140, header+183+secondFieldOffset+4+2*30+15) || a.Parts[a.selected].Frequency != .1 {
		return fmt.Errorf("frequency unit dropdown failed")
	}
	a.open(example(7))
	a.selectOne(a.index("X1"))
	draw()
	if !click(x+210, 414) || a.Parts[a.selected].Chip.sideCount("T") != 1 || !click(x+210, 476) || a.pinIndex != 1 || !click(x+75, 510) || a.edit != "pinLabel" {
		return fmt.Errorf("chip inspector controls failed")
	}
	a.buffer, a.replace = "Q", false
	if !a.commitEdit() || a.Parts[a.selected].Chip.ports()[1].Text != "Q" {
		return fmt.Errorf("port label failed")
	}
	if !click(x+90, 562) || len(a.parents) != 1 || !click(485, 33) || len(a.parents) != 0 {
		return fmt.Errorf("chip navigation failed")
	}
	a.selectOne(a.index("PR1"))
	draw()
	if !click(x+170, header+341+45+3*40+15) || a.Channels[7] != "PR1" || a.Channels[0] != "" {
		return fmt.Errorf("probe reassignment failed")
	}
	a.selectOne(a.index("AM1"))
	a.submit(1)
	draw()
	a.selectOne(a.index("T1"))
	draw()
	if !click(x+50, 220) || a.edit != "text" {
		return fmt.Errorf("label input failed")
	}
	a.edit = ""
	for i := range groups {
		if !click(45, paletteTop+i*groupHeight+14) || !a.folded[i] {
			return fmt.Errorf("collapse group %d", i)
		}
	}
	ics := len(groups) - 3
	a.toggleGroup(ics)
	row, _ = a.paletteSize()
	draw()
	if !click(176, paletteTop+(ics+1)*groupHeight+2*row+row/2) || !a.hcMenu {
		return fmt.Errorf("74HC submenu did not open")
	}
	a.hcMenu = false
	a.toggleGroup(ics)
	a.search = "595"
	draw()
	row, _ = a.paletteSize()
	if !click(80, paletteTop+groupHeight+row/2) || a.tool != "74HC595" || a.hcMenu {
		return fmt.Errorf("direct 74HC search result")
	}
	a.search = "cmos"
	draw()
	row, _ = a.paletteSize()
	if !click(80, paletteTop+groupHeight+3*row+row/2) || a.tool != "CMOS NOT" {
		return fmt.Errorf("collapsed group search")
	}
	blocks := len(groups) - 2
	if !click(180, header+73) || !a.folded[blocks] || !click(175, paletteTop+blocks*groupHeight+14) || a.folded[blocks] {
		return fmt.Errorf("restore blocks")
	}
	row, _ = a.paletteSize()
	if !click(80, paletteTop+(blocks+1)*groupHeight+2*row+row/2) || a.tool != "CMOS BUF" {
		return fmt.Errorf("expanded blocks")
	}
	if !click(45, paletteTop+blocks*groupHeight+14) || !click(45, paletteTop+(blocks+1)*groupHeight+14) {
		return fmt.Errorf("ideal heading")
	}
	row, _ = a.paletteSize()
	if !click(80, paletteTop+len(groups)*groupHeight+row+row/2) || a.tool != "BUF" {
		return fmt.Errorf("expanded ideal blocks")
	}
	// Opposite wire orientations, two different colours. The two-tone
	// pattern must continue uninterrupted across both resistor pins.
	b := blank()
	b.add(part{Kind: "power", At: point{-6, 0}, Value: 5})
	b.add(part{Kind: "wire", At: point{-6, 0}, End: point{-2, 0}, WireColor: "#FF5353"})
	b.add(part{Kind: kindResistor, Value: 1000})
	b.add(part{Kind: "wire", At: point{6, 0}, End: point{2, 0}, WireColor: "#4DA6FF"})
	b.add(part{Kind: "ground", At: point{6, 0}})
	a.open(b)
	a.once()
	draw()
	for i, q := range a.Parts[2].pins() {
		tip := a.screen(q)
		base := a.Parts[1+i*2].wireInk()
		baseCount := 0
		outward := 2*i - 1
		for offset := -6; offset < wirePeriod; offset++ {
			x := tip.X + outward*offset
			pixel := img.At(x, tip.Y)
			if offset >= 0 && pixel == base {
				baseCount++
			}
			if offset < 0 && pixel != img.At(x+outward*wirePeriod, tip.Y) {
				return fmt.Errorf("stripe discontinuity at pin %d, x=%d", i, x)
			}
			if i == 0 && pixel != base && pixel.(ink).G < 220 {
				return fmt.Errorf("dim 5 V highlight: %v", pixel)
			}
		}
		if baseCount != 2*wirePeriod/3 {
			return fmt.Errorf("pin %d: %d / %d base pixels", i, baseCount, wirePeriod)
		}
	}
	// A fixed-colour anchor must not prevent group colour edits.
	b.add(part{Kind: "LED", At: point{0, 4}, Value: 2})
	a.open(b)
	a.selectSet(map[int]bool{1: true, 2: true, 5: true}, 2)
	draw()
	owner, undo, resistor := a.sim.Circuit, len(a.undo), a.Parts[2]
	if c, ok := a.selectionColor(); !ok || c != "" || !click(x+136, header+159) {
		return fmt.Errorf("mixed selection colour control")
	}
	if a.Parts[1].WireColor != ledColors[0] || a.Parts[5].ledColor() != ledColors[0] || a.Parts[2] != resistor || len(a.undo) != undo+1 {
		return fmt.Errorf("group swatch edit")
	}
	if !click(x+52, header+169) || a.edit != "color" {
		return fmt.Errorf("group hex field")
	}
	a.buffer, a.replace = "#12ab34", false
	if !a.commitEdit() || a.Parts[1].WireColor != "#12AB34" || a.Parts[5].LEDColor != "#12AB34" || a.Parts[3].WireColor != "#4DA6FF" || a.sim.Circuit != owner {
		return fmt.Errorf("group hex edit")
	}
	a.restore(false)
	if a.Parts[1].WireColor != ledColors[0] || a.Parts[5].ledColor() != ledColors[0] {
		return fmt.Errorf("group colour undo")
	}
	a.selectSet(map[int]bool{0: true, 2: true}, 2)
	draw()
	if _, ok := a.selectionColor(); ok || click(x+136, header+159) {
		return fmt.Errorf("fixed-colour selection enabled swatches")
	}
	a.open(deviceBoard())
	a.selectOne(a.index("LDR1"))
	draw()
	if !click(r.x+r.w, r.y+12) || a.Parts[a.selected].Lux != 1e5 {
		return fmt.Errorf("illumination slider")
	}
	a.sliding = false
	a.selectOne(a.index("TR1"))
	draw()
	if !click(x+45, 225+secondFieldOffset) || a.edit != "secondary" {
		return fmt.Errorf("secondary turns control")
	}
	a.edit = ""
	b = blank()
	b.add(part{Kind: "74HC154", At: point{-6, 0}, Turn: 1})
	b.add(part{Kind: sevenSegment, At: point{9, 0}, Value: 2})
	a.open(b)
	a.selectOne(0)
	draw()
	if !click(x+159, header+215) || a.pinIndex != 23 || !click(x+195, header+600) || a.Channels[7] != "U1/P24" {
		return fmt.Errorf("DIP pin selection or scope failed")
	}
	a.selectOne(1)
	draw()
	if !click(x+161, header+202) || a.Parts[1].LEDColor != ledColors[1] {
		return fmt.Errorf("segment colour swatch")
	}
	if !click(x+57, header+212) || a.edit != "color" {
		return fmt.Errorf("segment hex input")
	}
	a.buffer, a.replace = "#20b070", false
	if !a.commitEdit() || a.Parts[1].ledColor() != "#20B070" {
		return fmt.Errorf("segment hex edit")
	}
	if !click(x+47, header+398) || a.pinIndex != 6 || !click(x+38, header+569) || a.Channels[0] != "DS1/P7" {
		return fmt.Errorf("segment pin selection or scope failed")
	}
	return nil
}

func savePreview(name string, im image.Image) error {
	f, err := os.Create("../../bin/" + name + ".png")
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, im)
}

// A retained frame must match a fresh render after changing the clock,
// the scope and the inspector. Shorter values expose stale digits.
func checkPartialDraw(size image.Point) error {
	a := newApp()
	a.scopePanel = "Measure"
	a.selected = a.index("D1")
	a.Layout(size.X, size.Y)
	dst := ebiten.NewImage(size.X, size.Y)
	defer dst.Deallocate()
	rplot := a.plotBounds()
	a.mx, a.my = rplot.x+rplot.w/2, rplot.y
	a.Draw(dst)
	a.tick += 2
	a.seconds = 0
	r := &a.readings[a.selected]
	r.volts, r.amps, r.power = 0, 0, 0
	a.pos, a.filled = 0, 0
	a.instrumentsChanged, a.readingChanged, a.traceChanged = true, true, true
	a.Draw(dst)
	partial := make([]byte, size.X*size.Y*4)
	dst.ReadPixels(partial)
	a.redraw = true
	a.Draw(dst)
	full := make([]byte, len(partial))
	dst.ReadPixels(full)
	for i, v := range full {
		if partial[i] != v {
			return fmt.Errorf("partial redraw at %v differs at (%d,%d): %d vs %d", size, i/4%size.X, i/4/size.X, partial[i], v)
		}
	}
	return nil
}

func TestPreview(t *testing.T) {
	if os.Getenv("FLUX_PREVIEW") != "1" {
		t.Skip("desktop test")
	}
	if err := os.MkdirAll("../../bin", 0755); err != nil {
		t.Fatal(err)
	}
	ebiten.SetWindowSize(1360, 840)
	p := &preview{app: newApp()}
	p.selected = p.index("D1")
	if err := runDesktop(p.app, p); err != nil {
		t.Fatal(err)
	}
	if p.err != nil {
		t.Fatal(p.err)
	}
}

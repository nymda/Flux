package main

import (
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
	for _, size := range []image.Point{{1360, 840}, {1120, 720}} {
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
	for _, ex := range []struct {
		index int
		name  string
	}{{4, "opamp"}, {5, "logic"}, {6, "divider"}, {7, "chip"}, {8, "cmos"}} {
		a := &app{}
		a.open(example(ex.index))
		a.Layout(im.Bounds().Dx(), im.Bounds().Dy())
		if ex.index == 8 {
			for i := range 5 {
				a.toggleGroup(i)
			}
			a.selectOne(a.index("X1"))
		} else if ex.index == 7 {
			a.selectOne(a.index("X1"))
		} else if ex.index != 6 {
			_, a.scroll = a.paletteSize()
		}
		for range 215 {
			a.submit(maxBatch)
		}
		if a.fault != nil {
			p.err = a.fault
			return
		}
		a.Draw(dst)
		dst.ReadPixels(im.Pix)
		if p.err = savePreview(ex.name, im); p.err != nil {
			return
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
	if !click(x-28, 375) || !a.collapsed || !click(x-28, header+a.canvas.h+24) || a.collapsed || header+a.canvas.h != 350 {
		return fmt.Errorf("scope restore failed")
	}
	a.open(example(6))
	draw()
	r := a.wiperTrack()
	if !click(r.x+r.w, r.y+12) || !a.sliding || a.Parts[a.selected].Wiper != 1 {
		return fmt.Errorf("wiper control failed")
	}
	a.sliding = false
	if !click(x-71, 376) || a.scopeWindow() != samples || !click(x-185, 376) || a.scopeWindow() != 2000 || !click(x-128, 376) || a.scopeWindow() != samples {
		return fmt.Errorf("timebase buttons failed")
	}
	a.selectOne(a.index("V1"))
	draw()
	if !click(x+45, 225+frequencyOffset) || a.edit != "frequency" {
		return fmt.Errorf("frequency control failed")
	}
	a.edit = ""
	if !click(x+145, 225+frequencyOffset) || !a.frequencyMenu || !click(x+140, header+183+frequencyOffset+4+2*30+15) || a.Parts[a.selected].Frequency != .1 {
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
	a.search = "cmos"
	draw()
	row, _ := a.paletteSize()
	if !click(80, paletteTop+groupHeight+row+row/2) || a.tool != "CMOS NOT" {
		return fmt.Errorf("collapsed group search")
	}
	if !click(180, header+73) || !a.folded[5] || !click(175, paletteTop+5*groupHeight+14) || a.folded[5] {
		return fmt.Errorf("restore blocks")
	}
	row, _ = a.paletteSize()
	if !click(80, paletteTop+6*groupHeight+2*row+row/2) || a.tool != "CMOS BUF" {
		return fmt.Errorf("expanded blocks")
	}
	if !click(45, paletteTop+5*groupHeight+14) || !click(45, paletteTop+6*groupHeight+14) {
		return fmt.Errorf("ideal heading")
	}
	row, _ = a.paletteSize()
	if !click(80, paletteTop+7*groupHeight+row+row/2) || a.tool != "BUF" {
		return fmt.Errorf("expanded ideal blocks")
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
	a.selected = a.index("D1")
	a.Layout(size.X, size.Y)
	dst := ebiten.NewImage(size.X, size.Y)
	defer dst.Deallocate()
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

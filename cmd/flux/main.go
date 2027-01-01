// Command flux is a native schematic editor and eight-channel oscilloscope.
package main

import (
	"flux/examples"
	"fmt"
	"log"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	tickRate   = 60
	tickBudget = time.Second / tickRate
	left       = 212
	right      = 246
	header     = 66
	status     = 30
	samples    = 5000
	maxParts   = 5000
)

type rect struct{ x, y, w, h int }

func (r rect) contains(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }

type target struct {
	rect
	tip   string
	click func()
}
type app struct {
	packageData map[string]packageReading
	mcuUI
	board
	selection
	parents                []parentSheet
	prefix, lastClickID    string
	lastClickTick          uint64
	lastClickPoint         point
	pinIndex               int
	clipboard              []part
	clipboardJunctions     []point
	sim                    simulation
	running                bool
	fault                  error
	history                []sample
	pos, filled            int
	undo, redo             []historyEntry
	selected               int
	tool                   string
	gateTemplate           *board
	folded                 [len(groups)]bool
	hcMenu                 bool
	stepOpen, stepDragging bool
	orientation
	sliding, sliderChanged                        bool
	secondUnitMenu                                bool
	start                                         *point
	wireOrigin                                    point
	bendLocked                                    bool
	held                                          string
	worker                                        *worker
	busy, inputsChanged                           bool
	pending, manual                               int
	seconds                                       float64
	timingStats                                   solverTiming
	partCount                                     int
	partCountText                                 string
	readings                                      []reading
	nodes                                         map[point]int
	leads                                         map[string][]connector
	nodeWires                                     map[point]int
	redraw, instrumentsChanged, indicatorsChanged bool
	traceChanged, readingChanged                  bool
	flatSamples                                   int
	tick, lastPaint                               uint64
	dragging, panning                             bool
	dragPoint                                     point
	before                                        board
	zoom                                          float64
	pan                                           point
	mx, my, w, h                                  int
	canvas                                        rect
	targets                                       []target
	menu                                          bool
	submenu, unitMenu                             bool
	examples                                      []string
	exampleScroll                                 int
	scopeHeight, resizeOffset                     int
	scopeTools
	resizing, collapsed  bool
	edit, buffer, search string
	replace              bool
	message              string
	notice               int
	hover                string
	hoverTicks           int
	hoverIndex           int
	hoverPin             bool
	scroll               int
}

func newApp() *app {
	b, err := readExample(exampleFiles(), startupExample)
	if err != nil {
		b, err = readExample(examples.Files, startupExample)
	}
	if err != nil {
		b = blank()
	}
	a := &app{board: b, selected: b.index(b.Channels[1]), zoom: 1, tool: "select", running: true}
	a.level = 2.5
	a.rebuild()
	// Populate the first trace with actual simulated samples.
	for remaining := samples + 1450; remaining > 0 && a.fault == nil; {
		n := min(remaining, maxBatch)
		a.submit(n)
		remaining -= n
	}
	return a
}
func (a *app) rebuild() {
	if !a.busy && a.sim.Circuit != nil {
		a.sim.Close()
	}
	a.syncEditors()
	a.mcuData = nil
	a.packageData = nil
	a.restartCPU = nil
	a.clearTrigger()
	a.nodes = nil
	doc := a.document()
	// Pasting a fast source or undoing an edit can require a finer step.
	if limit := stepChoices[doc.maxStepIndex()]; doc.stepUS() > limit {
		a.rootBoard().StepUS = limit
		doc.StepUS = limit
		a.info(fmt.Sprintf("Adjusted dt to %d us for the source frequency", limit))
	}
	a.sim, a.fault = doc.build()
	if n := a.sim.baseParts; n != a.partCount || a.partCountText == "" {
		a.partCount = n
		a.partCountText = fmt.Sprintf("%d parts", n)
		if n == 1 {
			a.partCountText = "1 part"
		}
	}
	a.lastClickID = ""
	a.pos, a.filled, a.flatSamples = 0, 0, 0
	a.ensureHistory()
	a.held = ""
	a.pending, a.manual = 0, 0
	a.redraw = true
	a.inputsChanged = false
	a.seconds = 0
	a.timingStats = solverTiming{}
	a.readings = make([]reading, len(a.Parts))
	a.connectLeads()
	if a.fault != nil {
		a.running = false
	} else {
		a.measure()
	}
}
func (a *app) once() {
	a.running = false
	a.manual++
	a.schedule()
}
func (a *app) restart()        { a.rebuild(); a.running = false }
func (a *app) toggle()         { a.running = !a.running && a.sim.Circuit != nil }
func (a *app) info(msg string) { a.message, a.notice = msg, 170 }
func (a *app) fit()            { a.zoom = 1; a.pan = point{} }
func (a *app) choose(tool string) {
	a.hcMenu = false
	a.tool = tool
	a.gateTemplate = nil
	if kind, ok := strings.CutPrefix(tool, "CMOS "); ok {
		a.gateTemplate = cmosGate(kind)
	} else if tool == "opamp" || tool == "comparator" {
		a.gateTemplate = cmosAmplifier(tool)
	} else if tool == timer555 {
		a.gateTemplate = cmos555()
	}
	a.start = nil
	a.bendLocked = false
	a.orientation = orientation{}
	if tool == kindDCSource || tool == "pulse" || tool == "sine" || tool == "LED" || tool == kindCapacitor {
		a.turn = 1
	}
}

// An edit belongs to the current file, even after Save As. Only undoing
// an Open or New operation should restore a different save destination.
type historyEntry struct {
	board
	switchDocument bool
}

func (a *app) remember(b board) {
	a.undo = append(a.undo, historyEntry{board: b})
	if len(a.undo) > 80 {
		a.undo = a.undo[1:]
	}
	a.redo = nil
}
func (a *app) restore(redo bool) {
	src, dst := &a.undo, &a.redo
	if redo {
		src, dst = dst, src
	}
	if len(*src) == 0 {
		return
	}
	last := len(*src) - 1
	entry := (*src)[last]
	*dst = append(*dst, historyEntry{a.board, entry.switchDocument})
	if !entry.switchDocument {
		entry.path = a.path
		entry.StepUS = a.StepUS
	}
	a.board = entry.board
	if entry.switchDocument {
		a.mcuUI = mcuUI{}
	}
	*src = (*src)[:last]
	a.choose("select")
	a.selectOne(-1)
	a.rebuild()
}
func (a *app) open(b board) {
	for len(a.parents) > 0 {
		a.leaveChip()
	}
	a.remember(a.board)
	a.undo[len(a.undo)-1].switchDocument = true
	a.board = b
	a.mcuUI = mcuUI{}
	a.scopeTools = scopeTools{level: 2.5}
	a.layoutScope()
	a.choose("select")
	a.selectOne(b.index(b.Channels[1]))
	a.search = ""
	a.scroll = 0
	a.fit()
	a.rebuild()
	a.running = false
}
func (a *app) remove() {
	i := a.selected
	if i < 0 {
		return
	}
	if a.Parts[i].Kind == "port" && a.group == nil {
		a.info("Change the pin count on the parent chip")
		return
	}
	a.remember(a.clone())
	kept := a.Parts[:0]
	for j, p := range a.Parts {
		if !a.picked(j) || p.Kind == "port" {
			kept = append(kept, p)
			continue
		}
		for ch, id := range a.Channels {
			if id == p.ID || strings.HasPrefix(id, p.ID+"/P") {
				a.Channels[ch] = ""
			}
		}
	}
	a.Parts = kept
	a.normalizeWires(nil, -1)
	a.selectOne(-1)
	a.rebuild()
}
func (a *app) rotate() {
	a.reorient(orientation{turn: 1})
}
func (a *app) reorient(o orientation) {
	if a.tool != "select" {
		if o.mirrored && (a.tool == "wire" || a.tool == "pan") {
			return
		}
		a.orientation = o.after(a.orientation)
		if a.start != nil {
			a.bendLocked = true
		}
		return
	}
	if a.selected < 0 {
		return
	}
	before := a.clone()
	a.transform(before, point{}, o)
	a.finishWires(before)
}
func (a *app) operate(i int) {
	p := &a.Parts[i]
	switch p.Kind {
	case "switch":
		p.Closed = !p.Closed
	case "button":
		a.held = p.ID
	}
	a.inputsChanged = true
	a.redraw = true
}
func (a *app) release() {
	a.held = ""
	a.inputsChanged = true
	a.redraw = true
}
func (a *app) channel(ch int) {
	p := a.Parts[a.selected]
	id := p.ID
	if p.Kind == "mcu" {
		id = pinTrace(p.ID, a.pinIndex)
	} else if p.isPackage() {
		id = pinTrace(p.ID, a.pinIndex+1)
	}
	if a.Channels[ch] == id {
		id = ""
	} else if p.isProbe() {
		for i, other := range a.Channels {
			if other == id {
				a.Channels[i] = ""
			}
		}
	}
	a.Channels[ch] = id
	a.clearTrigger()
	a.pos, a.filled, a.flatSamples = 0, 0, 0
}
func (a *app) grid() float64 {
	return a.zoom * min(float64(a.canvas.w)/33, float64(a.canvas.h-112)/14, 32)
}
func (a *app) center() point {
	return point{left + a.canvas.w/2, header + a.canvas.h/2 + 24}.add(a.pan)
}
func (a *app) screen(p point) point {
	u := a.grid()
	return a.center().add(point{int(math.Round(float64(p.X) * u)), int(math.Round(float64(p.Y) * u))})
}
func (a *app) snap() point {
	v := point{a.mx, a.my}.sub(a.center())
	return point{int(math.Round(float64(v.X) / a.grid())), int(math.Round(float64(v.Y) / a.grid()))}
}
func (a *app) magnify(f float64, cursor bool) {
	old := a.zoom
	a.zoom = max(0.1, min(2.5, a.zoom*f))
	q := point{left + a.canvas.w/2, header + a.canvas.h/2 + 24}
	if cursor {
		q = point{a.mx, a.my}
	}
	v := q.sub(a.center())
	a.pan = a.pan.add(point{int(math.Round(float64(v.X) * (1 - a.zoom/old))), int(math.Round(float64(v.Y) * (1 - a.zoom/old)))})
}
func (a *app) hit() (int, bool) {
	q := a.snap()
	m := point{a.mx, a.my}
	d := a.screen(q).sub(m)
	near := math.Hypot(float64(d.X), float64(d.Y)) <= max(7, a.grid()*0.35)
	for i := len(a.Parts) - 1; i >= 0; i-- {
		p := a.Parts[i]
		if p.Kind == "wire" {
			continue
		}
		for _, pin := range p.pins() {
			if pin == q && near {
				return i, true
			}
		}
		if a.bodyBounds(p).contains(m.X, m.Y) {
			return i, false
		}
	}
	for i := len(a.Parts) - 1; i >= 0; i-- {
		p := a.Parts[i]
		if p.Kind == "wire" && a.overlaps(p, rect{m.X - 6, m.Y - 6, 13, 13}) {
			return i, false
		}
	}
	return -1, false
}
func abs(x int) int { return max(x, -x) }

func (a *app) canvasClick(shift bool) {
	q := a.snap()
	i, pin := a.hit()
	handle := a.wireHandle()
	switch {
	case a.tool == "pan":
		a.panning = true
		a.dragPoint = point{a.mx, a.my}.sub(a.pan)
	case a.tool == "paste":
		a.pasteAt(q)
	case a.tool == "select" && handle != 0 && !shift:
		a.beginSelect(a.selected, false, handle)
	case a.tool == "wire" || (a.tool == "select" && pin && !shift):
		if a.start == nil {
			a.choose("wire")
			a.start = &q
			a.wireOrigin = point{a.mx, a.my}
			return
		}
		if *a.start != q {
			a.trackBend()
			before := a.clone()
			a.add(part{Kind: "wire", At: *a.start, End: q, Turn: a.turn})
			a.finishWires(before)
		}
		a.choose("select")
	case a.tool != "select":
		p := a.previewPart(q)
		if p.Chip != nil && p.Chip.validateTree(len(a.parents)+1) != nil {
			a.info("Maximum chip depth reached")
			return
		}
		if !a.roomFor((board{Parts: []part{p}}).size()) {
			return
		}
		before := a.clone()
		if p.Kind == "ammeter" && !a.makeMeterGap(p) {
			return
		}
		a.remember(before)
		a.add(p)
		a.selectOne(len(a.Parts) - 1)
		a.choose("select")
		a.rebuild()
	default:
		if i >= 0 && !shift && (a.Parts[i].Kind == "chip" || a.Parts[i].Kind == "mcu" || a.Parts[i].Kind == "label" || a.Parts[i].Kind == "port") {
			id := a.Parts[i].ID
			d := point{a.mx, a.my}.sub(a.lastClickPoint)
			if a.lastClickID == id && a.tick-a.lastClickTick <= 24 && max(abs(d.X), abs(d.Y)) <= 6 {
				a.lastClickID = ""
				if a.Parts[i].Kind == "mcu" {
					a.openEditor(i)
				} else if a.Parts[i].Kind == "chip" {
					a.enterChip(i)
				} else {
					a.selectOne(i)
					a.beginText("text", a.Parts[i].Text)
				}
				return
			}
			a.lastClickID, a.lastClickTick, a.lastClickPoint = id, a.tick, point{a.mx, a.my}
		} else {
			a.lastClickID = ""
		}
		a.beginSelect(i, shift, 0)
	}
}
func (a *app) setPartColor(color string) {
	changed := false
	for i := range a.pickedSet() {
		p := &a.Parts[i]
		if current := p.displayColor(); current == "" || current == color {
			continue
		}
		if !changed {
			a.remember(a.clone())
			changed, a.redraw = true, true
		}
		if p.Kind == "wire" || p.Kind == "mcu" {
			p.WireColor = color
		} else {
			p.LEDColor = color
		}
	}
}
func (a *app) commitEdit() bool {
	if a.edit == "trigger" && !a.replace {
		q, err := (quantity{base: "V", unit: "V"}).parseInput(a.buffer)
		if err != nil || math.IsNaN(q.value) || math.IsInf(q.value, 0) {
			a.info("Enter a voltage, e.g. 2.5 or -50mV. Esc cancels.")
			return false
		}
		a.level = q.value
		a.clearTrigger()
		a.notice = 0
	}
	if a.edit == "text" || a.edit == "chipName" || a.edit == "pinLabel" {
		return a.commitText()
	}
	if a.edit == "color" && !a.replace {
		v, ok := parseColor(a.buffer)
		if !ok {
			a.info("Use six hex digits, e.g. #FF5500. Esc cancels.")
			return false
		}
		a.setPartColor(fmt.Sprintf("#%06X", v))
		a.notice = 0
	}
	if (a.edit == "value" || a.edit == "frequency" || a.edit == "secondary") && a.selected >= 0 && !a.replace {
		q, err := a.Parts[a.selected].field(a.edit != "value").parseInput(a.buffer)
		if err != nil {
			a.info("Invalid value. Try 2.2u, 1k or 0.01. Esc cancels.")
			return false
		}
		if !a.applyQuantity(q) {
			return false
		}
	}
	a.edit = ""
	return true
}

var pressed = inpututil.IsKeyJustPressed

// The palette and keyboard share one list of placement shortcuts.
var placementKeys = [...]struct {
	kind string
	key  ebiten.Key
}{
	{"wire", ebiten.KeyW},
	{"power", ebiten.KeyP},
	{"ground", ebiten.KeyG},
	{kindResistor, ebiten.KeyR},
	{kindCapacitor, ebiten.KeyC},
}

func (a *app) placementShortcut(ctrl, shift bool) bool {
	if ctrl || shift {
		return false
	}
	for _, shortcut := range placementKeys {
		if pressed(shortcut.key) {
			if shortcut.key == ebiten.KeyR {
				if a.tool == "pan" || (a.tool == "wire" && a.start == nil) {
					a.choose("select")
				}
				// rotate targets the active preview, wire bend or selection.
				if a.tool != "select" || a.selected >= 0 {
					a.rotate()
					return true
				}
			}
			a.choose(shortcut.kind)
			return true
		}
	}
	return false
}

func (a *app) keyboard() {
	if a.unitMenu {
		if pressed(ebiten.KeyEscape) {
			a.unitMenu = false
		}
		return
	}
	if a.resizing || a.sliding {
		return
	}
	if pressed(ebiten.KeyEscape) {
		if a.dragging {
			a.board = a.before
			a.dragging = false
			a.before = board{}
		} else if a.boxing {
			a.selectSet(a.base, -1)
			a.boxing = false
		} else if a.tool == "select" && a.edit == "" && !a.menu {
			a.selectOne(-1)
		}
		a.menu = false
		if a.edit == "search" {
			a.search = ""
		}
		a.edit = ""
		a.choose("select")
		return
	}
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	if ctrl && !a.dragging && !a.boxing && (pressed(ebiten.KeyS) || pressed(ebiten.KeyO)) {
		if a.commitEdit() {
			a.menu = false
			if pressed(ebiten.KeyS) && ebiten.IsKeyPressed(ebiten.KeyShift) {
				a.saveAs()
			} else if pressed(ebiten.KeyS) {
				a.saveFile()
			} else {
				a.openFile()
			}
		}
		return
	}
	if a.edit != "" {
		if pressed(ebiten.KeyEnter) {
			a.commitEdit()
			return
		}
		if ctrl && pressed(ebiten.KeyA) {
			a.replace = true
		}
		r := []rune(a.buffer)
		if pressed(ebiten.KeyBackspace) && len(r) > 0 {
			if a.replace {
				r = nil
			} else {
				r = r[:len(r)-1]
			}
			a.replace = false
		}
		for _, ch := range ebiten.AppendInputChars(nil) {
			if a.replace {
				r = nil
				a.replace = false
			}
			if len(r) < a.editLimit() {
				r = append(r, ch)
			}
		}
		a.buffer = string(r)
		if a.edit == "search" {
			a.search = a.buffer
			a.scroll = 0
		}
		return
	}
	if a.menu || a.dragging || a.boxing {
		return
	}
	if !ebiten.IsKeyPressed(ebiten.KeyAlt) && a.placementShortcut(ctrl, ebiten.IsKeyPressed(ebiten.KeyShift)) {
		return
	}
	switch {
	case ctrl && pressed(ebiten.KeyA):
		all := make(map[int]bool, len(a.Parts))
		for i := range a.Parts {
			all[i] = true
		}
		a.choose("select")
		a.selectSet(all, a.selected)
	case ctrl && pressed(ebiten.KeyC):
		a.copySelection()
	case ctrl && pressed(ebiten.KeyX):
		a.cutSelection()
	case ctrl && pressed(ebiten.KeyV):
		a.startPaste()
	case a.tool == "paste" && pressed(ebiten.KeyEnter) && a.canvas.contains(a.mx, a.my):
		a.pasteAt(a.snap())
	case ctrl && pressed(ebiten.KeyZ):
		a.restore(ebiten.IsKeyPressed(ebiten.KeyShift))
	case ctrl && pressed(ebiten.KeyY):
		a.restore(true)
	case pressed(ebiten.KeySpace):
		a.toggle()
	case pressed(ebiten.KeyPeriod):
		a.once()
	case pressed(ebiten.KeyBackspace) && len(a.parents) > 0 && a.selected < 0:
		a.leaveChip()
	case pressed(ebiten.KeyDelete) || pressed(ebiten.KeyBackspace):
		if a.tool == "paste" {
			a.choose("select")
		} else {
			a.remove()
		}
	case !ctrl && pressed(ebiten.KeyY):
		a.reorient(orientation{mirrored: true})
	case !ctrl && pressed(ebiten.KeyX):
		a.reorient(orientation{turn: 2, mirrored: true})
	case pressed(ebiten.KeyV):
		a.choose("select")
	case pressed(ebiten.KeyF):
		a.fit()
	}
}
func (a *app) Update() error {
	a.tick++
	a.collect()
	oldX, oldY := a.mx, a.my
	oldBuffer := a.buffer
	a.mx, a.my = ebiten.CursorPosition()
	moved := oldX != a.mx || oldY != a.my
	if moved && a.clockBounds().contains(oldX, oldY) != a.clockBounds().contains(a.mx, a.my) {
		a.redraw = true
	}
	if moved && a.legendAt(oldX, oldY) != a.legendAt(a.mx, a.my) {
		a.redraw = true
	}
	if a.notice == 1 || (a.hover != "" && a.hoverTicks == 30) ||
		len(inpututil.AppendJustPressedKeys(nil)) > 0 ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) ||
		a.dragging || a.panning || a.boxing {
		a.redraw = true
	}
	if a.notice > 0 {
		a.notice--
	}
	if a.hcMenu {
		// The flyout covers the canvas and may overlap a Lua editor.
		// Keep the circuit running while it owns pointer and keyboard input.
		kind := a.hcItemAt(a.mx, a.my)
		a.redraw = a.redraw || (moved && kind != a.hcItemAt(oldX, oldY))
		cursor := ebiten.CursorShapeDefault
		if pressed(ebiten.KeyEscape) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
			a.hcMenu = false
		} else if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			a.hcMenu = false
			if kind != "" {
				a.choose(kind)
			}
		} else if kind != "" {
			cursor = ebiten.CursorShapePointer
		}
		if ebiten.CursorShape() != cursor {
			ebiten.SetCursorShape(cursor)
		}
		a.schedule()
		return nil
	}
	if a.stepInput() {
		if !a.stepDragging && a.focusEditor == nil {
			a.keyboard()
			if oldBuffer != a.buffer {
				a.redraw = true
			}
		}
		a.schedule()
		return nil
	}
	hadFocus := a.focusEditor != nil
	consumed := a.editorInput()
	if !hadFocus && !consumed {
		a.keyboard()
	}
	if consumed {
		a.schedule()
		return nil
	}
	if oldBuffer != a.buffer {
		a.redraw = true
	}
	inside := a.canvas.contains(a.mx, a.my)
	if moved && inside {
		a.trackBend()
	}
	_, dy := ebiten.Wheel()
	if dy != 0 {
		a.redraw = true
	}
	if a.menu && a.submenu && dy != 0 {
		a.exampleScroll = max(0, min(len(a.examples)-a.exampleRows(), a.exampleScroll-int(dy)))
	}
	if inside && !a.menu && !a.unitMenu && !a.resizing && !a.dragging && !a.boxing && dy != 0 {
		a.magnify(math.Pow(1.12, dy), true)
	}
	if a.mx < left && dy != 0 && !a.menu && !a.unitMenu {
		_, limit := a.paletteSize()
		a.scroll = max(0, min(a.scroll-int(dy*36), limit))
	}
	hover := -1
	for i := len(a.targets) - 1; i >= 0; i-- {
		if a.targets[i].contains(a.mx, a.my) {
			hover = i
			break
		}
	}
	tip := ""
	shape := ebiten.CursorShapeDefault
	if !a.collapsed && !a.menu && !a.unitMenu {
		r := a.plotBounds()
		if r.contains(a.mx, a.my) {
			shape = ebiten.CursorShapeCrosshair
		}
		if moved && (r.contains(a.mx, a.my) || r.contains(oldX, oldY)) {
			a.traceChanged, a.instrumentsChanged = true, true
		}
	}
	pin := false
	if hover >= 0 {
		tip = a.targets[hover].tip
		shape = ebiten.CursorShapePointer
	} else if inside && !a.menu && !a.unitMenu {
		i, onPin := a.hit()
		pin = onPin
		switch {
		case a.tool == "pan" || a.panning || a.dragging || a.wireHandle() != 0:
			shape = ebiten.CursorShapeMove
		case a.tool != "select" || pin || a.boxing:
			shape = ebiten.CursorShapeCrosshair
		case i >= 0:
			shape = ebiten.CursorShapePointer
		}
	}
	if a.resizing || tip == resizeTip {
		shape = ebiten.CursorShapeNSResize
	}
	if hover != a.hoverIndex || pin != a.hoverPin || (moved &&
		(pin || (inside && a.tool != "select") || (a.hover != "" && a.hoverTicks > 30))) ||
		(!inside && a.canvas.contains(oldX, oldY) && a.tool != "select") {
		a.redraw = true
	}
	a.hoverIndex, a.hoverPin = hover, pin
	if ebiten.CursorShape() != shape {
		ebiten.SetCursorShape(shape)
	}
	if tip != a.hover {
		a.hoverTicks = 0
		a.hover = tip
	} else {
		a.hoverTicks++
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		a.choose("select")
		a.menu = false
		a.unitMenu = false
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) && inside && !a.dragging && !a.boxing {
		a.panning = true
		a.dragPoint = point{a.mx, a.my}.sub(a.pan)
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && a.commitEdit() {
		if hover >= 0 {
			a.targets[hover].click()
		} else if a.menu || a.unitMenu {
			a.menu, a.unitMenu = false, false
		} else if inside {
			a.canvasClick(ebiten.IsKeyPressed(ebiten.KeyShift))
		}
	}
	down := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	if a.sliding {
		a.moveSlider(a.mx)
		a.sliding = down
		if !down {
			a.redraw = true
		}
	}
	if a.resizing {
		a.resizeScope(a.my)
		a.resizing = down
	}
	if !down && a.held != "" {
		a.release()
	}
	if a.panning {
		if !down && !ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle) {
			a.panning = false
		}
		a.pan = point{a.mx, a.my}.sub(a.dragPoint)
	}
	if a.dragging {
		a.updateDrag(down)
	}
	if a.boxing {
		a.updateBox()
		if !down {
			a.boxing = false
			a.base = nil
		}
	}
	a.schedule()
	return nil
}
func (a *app) Layout(w, h int) (int, int) {
	f := max(1.0, 1120/float64(max(1, w)), 720/float64(max(1, h)))
	width, height := int(math.Round(float64(w)*f)), int(math.Round(float64(h)*f))
	if a.w != width || a.h != height {
		a.redraw = true
		a.w, a.h = width, height
		_, limit := a.paletteSize()
		a.scroll = min(a.scroll, limit)
		a.layoutScope()
	}
	return a.w, a.h
}
func (a *app) hint() string {
	if a.notice > 0 {
		return a.message
	}
	if a.tool == "paste" {
		return fmt.Sprintf("Paste %d - Click or Enter to place - R rotates - X/Y mirror - Esc cancels", len(a.clipboard))
	}
	if a.fault != nil {
		return a.fault.Error()
	}
	if a.focusEditor != nil {
		return "Lua - Ctrl+Enter applies - Ctrl+S saves drafts - Run and Step control the circuit - Esc returns to board"
	}
	if a.edit == "value" || a.edit == "frequency" || a.edit == "secondary" || a.edit == "trigger" {
		return "Enter to apply - Esc to cancel - SI prefixes: p, n, u, m, k, M"
	}
	if a.edit == "color" {
		return "Colour - Enter #RRGGBB - Esc to cancel"
	}
	if a.edit == "text" || a.edit == "chipName" || a.edit == "pinLabel" {
		return "Enter to apply - Esc to cancel"
	}
	if a.tool == "wire" {
		if a.start != nil {
			return "Click endpoint - R changes bend - Esc cancels"
		}
		return "Click a pin or grid point to start a wire"
	}
	if a.tool == "pan" {
		return "Drag to pan - Scroll to zoom - F resets the view"
	}
	if a.tool == "ammeter" {
		return "Place in series or align both pins on a wire - R rotates - Current enters +"
	}
	if a.tool == "voltmeter" || a.tool == "probe" {
		return "Connect + to the signal and - to its reference - R rotates"
	}
	if a.tool != "select" {
		return fmt.Sprintf("Click to place %s - R rotates - X/Y mirror - Esc cancels", toolName(a.tool))
	}
	if a.group != nil {
		return fmt.Sprintf("%d selected - Ctrl+C copies - Ctrl+X cuts - R rotates - X/Y mirror - Del removes", len(a.group))
	}
	if a.selected >= 0 && a.Parts[a.selected].Kind == "wire" {
		return "Drag a handle to reconnect - R rotates - X/Y mirror"
	}
	if a.selected >= 0 && a.Parts[a.selected].Kind == "chip" {
		return "Double-click to enter - R rotates - X/Y mirror - Ctrl+C copies - Ctrl+X cuts"
	}
	if len(a.parents) > 0 && a.selected < 0 {
		return "Connect the named pins to the circuit - Backspace returns to the parent"
	}
	if a.selected >= 0 {
		return "R rotates - X mirrors across the horizontal axis - Y mirrors across the vertical axis"
	}
	return ""
}

type pacedGame struct {
	ebiten.Game
	ticker *time.Ticker
}

func (g pacedGame) Draw(dst *screen) {
	g.Game.Draw(dst)
	// Yield between input ticks even if the window is unchanged. In
	// particular, never spin at the GPU's maximum frame rate.
	<-g.ticker.C
}

func runDesktop(a *app, game ebiten.Game) error {
	// Keep the window and all graphics calls on the creating OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a.worker = newWorker()
	defer func() {
		a.worker.close()
		if a.busy {
			a.accept(<-a.worker.results)
		}
		if a.sim.Circuit != nil {
			a.sim.Close()
		}
	}()
	ebiten.SetScreenClearedEveryFrame(false)
	ebiten.SetVsyncEnabled(false)
	ebiten.SetTPS(tickRate)
	ticker := time.NewTicker(tickBudget)
	defer ticker.Stop()
	return ebiten.RunGameWithOptions(pacedGame{game, ticker}, &ebiten.RunGameOptions{SingleThread: true})
}

func main() {
	ebiten.SetWindowTitle("Flux - Circuit Simulator")
	ebiten.SetWindowSize(1360, 840)
	ebiten.SetWindowSizeLimits(900, 580, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	a := newApp()
	if err := runDesktop(a, a); err != nil {
		log.Fatal(err)
	}
}

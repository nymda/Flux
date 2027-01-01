package main

import (
	"fmt"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// Integer microseconds match the firmware clock. Zero in a document means
// the original 10 us setting, including for files written before this field.
var stepChoices = []int{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000}

func validStep(us int) bool  { return slices.Contains(stepChoices, us) }
func nyquist(us int) float64 { return 500000 / float64(us) }
func (b board) stepUS() int {
	if b.StepUS == 0 {
		return int(dt * 1e6)
	}
	return b.StepUS
}
func (b board) stepSeconds() float64 { return float64(b.stepUS()) / 1e6 }
func (b board) highestFrequency() float64 {
	peak := 0.
	for i := range b.Parts {
		p := &b.Parts[i]
		switch p.Kind {
		case "sine", "pulse":
			peak = max(peak, p.Frequency)
		case "chip":
			if p.Chip != nil {
				peak = max(peak, p.Chip.highestFrequency())
			}
		}
	}
	return peak
}
func (b board) maxStepIndex() int {
	f := b.highestFrequency()
	i := len(stepChoices) - 1
	for i > 0 && f >= nyquist(stepChoices[i]) {
		i--
	}
	return i
}

func (a *app) scopeDT() float64 {
	if a.sim.Circuit != nil {
		return a.sim.DT()
	}
	return a.rootBoard().stepSeconds()
}

// UI owns the requested setting. Only touch the solver after any previous
// batch returns, so elapsed time and captured samples use the same interval.
func (a *app) syncStep() {
	if a.busy || a.sim.Circuit == nil {
		return
	}
	step := a.rootBoard().stepSeconds()
	if step == a.sim.DT() {
		return
	}
	if err := a.sim.SetDT(step); err != nil {
		a.info(err.Error())
		return
	}
	a.pos, a.filled, a.flatSamples = 0, 0, 0
	a.timingStats = solverTiming{}
	a.clearTrigger()
	a.redraw = true
}

func (a *app) setStep(index int) {
	root := a.rootBoard()
	us := stepChoices[max(0, min(index, a.document().maxStepIndex()))]
	if root.stepUS() == us {
		return
	}
	root.StepUS = us
	if us == int(dt*1e6) {
		root.StepUS = 0
	}
	a.syncStep()
	a.redraw = true
}

func (a *app) stepBadge() rect { return rect{a.w - 106, a.h - status, 106, status} }
func (a *app) stepPanel() rect { return rect{a.w - 334, a.h - status - 118, 324, 118} }
func (a *app) stepTrack() rect {
	r := a.stepPanel()
	return rect{r.x + 20, r.y + 43, r.w - 40, 20}
}
func (a *app) stepReset() rect {
	r := a.stepPanel()
	return rect{r.x + r.w - 66, r.y + 8, 55, 24}
}
func (a *app) moveStep(x int) {
	r := a.stepTrack()
	a.setStep(int(math.Round(float64(x-r.x) * float64(len(stepChoices)-1) / float64(r.w))))
}

func (a *app) stepInput() bool {
	was := a.stepOpen
	allowed := !a.menu && !a.unitMenu && !a.dragging && !a.boxing && !a.panning && !a.resizing && !a.sliding && a.held == "" && (a.focusEditor == nil || a.focusEditor.drag == "")
	panel := a.stepPanel()
	panel.w += 10
	a.stepOpen = allowed && (a.stepDragging || a.stepBadge().contains(a.mx, a.my) || was && panel.contains(a.mx, a.my))
	if was != a.stepOpen {
		a.redraw = true
	}
	if !a.stepOpen {
		return false
	}
	a.hover = ""
	track := a.stepTrack()
	track.x -= 8
	track.w += 16
	onTrack, onReset := track.contains(a.mx, a.my), a.stepReset().contains(a.mx, a.my)
	cursor := ebiten.CursorShapeDefault
	if onTrack || a.stepDragging {
		cursor = ebiten.CursorShapeEWResize
	} else if onReset {
		cursor = ebiten.CursorShapePointer
	}
	if ebiten.CursorShape() != cursor {
		ebiten.SetCursorShape(cursor)
		a.redraw = true
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && a.commitEdit() {
		a.focusEditor = nil
		if onReset {
			a.setStep(slices.Index(stepChoices, int(dt*1e6)))
		}
		a.stepDragging = onTrack
	}
	if a.stepDragging {
		a.moveStep(a.mx)
		a.stepDragging = ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	}
	return true
}

func (a *app) drawStepPanel(dst *screen) {
	r := a.stepPanel()
	frame(dst, r, 8, raised, border)
	us := a.rootBoard().stepUS()
	strong(dst, "Simulation speed", r.x+15, r.y+20, 14, white)
	number(dst, fmt.Sprintf("dt %d us", us), r.x+242, r.y+20, 13, mint)
	reset := a.stepReset()
	c := soft
	if reset.contains(a.mx, a.my) {
		c = mint
	}
	frame(dst, reset, 5, bar, border)
	mid(dst, "Default", reset.x+reset.w/2, reset.y+12, 12, c)
	track := a.stepTrack()
	xAt := func(i int) int { return track.x + int(math.Round(float64(i*track.w)/float64(len(stepChoices)-1))) }
	y := track.y + 10
	index, limit := slices.Index(stepChoices, us), a.document().maxStepIndex()
	x := xAt(index)
	line(dst, border, 3, track.x, y, track.x+track.w, y)
	line(dst, muted, 3, track.x, y, xAt(limit), y)
	line(dst, mint, 3, track.x, y, x, y)
	for i, u := range stepChoices {
		col := soft
		if i > limit {
			col = dim
		} else if i <= index {
			col = mint
		}
		circle(dst, xAt(i), y, 3, col)
		mid(dst, fmt.Sprint(u), xAt(i), y+20, 11, col)
	}
	circle(dst, x, y, 7, mint)
	circle(dst, x, y, 3, bar)
	speed := float64(us) / (dt * 1e6)
	msg := fmt.Sprintf("%gx speed", speed)
	if limit < len(stepChoices)-1 {
		msg = fmt.Sprintf("%gx speed  -  Source limits dt to %d us", speed, stepChoices[limit])
	}
	txt(dst, msg, r.x+14, r.y+99, 12, soft)
}

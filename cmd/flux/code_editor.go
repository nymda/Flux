package main

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"flux/internal/firmware"
	"github.com/atotto/clipboard"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type codeState struct {
	src            []rune
	cursor, anchor int
}

type codeWindow struct {
	id string
	rect
	codeState
	undo, redo           []codeState
	lines                []int
	top, left, logOffset int
	message              string
	mini, full           bool
	restore              rect
	drag                 string
	origin               point
	start                rect
}

func (p part) source() string {
	if p.Draft != nil {
		return *p.Draft
	}
	return p.Program
}

func (a *app) syncEditors() {
	a.editors = slices.DeleteFunc(a.editors, func(e *codeWindow) bool {
		i := a.index(e.id)
		if i < 0 || a.Parts[i].Kind != "mcu" {
			if a.focusEditor == e {
				a.focusEditor = nil
			}
			return true
		}
		if s := a.Parts[i].source(); s != string(e.src) {
			e.codeState = codeState{src: []rune(s)}
			e.undo, e.redo = nil, nil
			e.reindex()
		}
		return false
	})
}

func (a *app) focusCode(e *codeWindow) {
	a.editors = slices.DeleteFunc(a.editors, func(other *codeWindow) bool { return e == other })
	a.editors = append(a.editors, e)
	a.focusEditor = e
	if i := a.index(e.id); i != a.selected || a.group != nil {
		a.selectOne(i)
	}
	a.choose("select")
	a.redraw = true
	a.hover = ""
}

func (a *app) openEditor(i int) {
	p := a.Parts[i]
	a.choose("select")
	a.selectOne(i)
	for _, e := range a.editors {
		if e.id == p.ID {
			e.mini = false
			a.focusCode(e)
			return
		}
	}
	c := a.canvas
	w, h := min(428, c.w-24), min(396, c.h-20)
	shift := len(a.editors) % 5 * 28
	x := c.x + 14 + shift
	if a.screen(p.At).X <= c.x+c.w/2 {
		x = c.x + c.w - w - 14 - shift
	}
	e := &codeWindow{id: p.ID, rect: rect{x, c.y + 12 + shift, w, h}, codeState: codeState{src: []rune(p.source())}}
	e.fitIn(c)
	e.reindex()
	a.focusCode(e)
}

func (e *codeWindow) fitIn(c rect) {
	if e.full && !e.mini {
		e.rect = c
		return
	}
	e.w = min(c.w, max(354, e.w))
	e.h = min(c.h, max(226, e.h))
	e.x = max(c.x, min(e.x, c.x+c.w-e.w))
	e.y = max(c.y, min(e.y, c.y+c.h-e.bounds().h))
}

func (e *codeWindow) bounds() rect {
	r := e.rect
	if e.mini {
		r.h = 34
	}
	return r
}

func (e *codeWindow) reindex() {
	e.lines = []int{0}
	for i, ch := range e.src {
		if ch == '\n' {
			e.lines = append(e.lines, i+1)
		}
	}
	e.reveal()
}

func (e *codeWindow) position() (row, col int) {
	i, exact := slices.BinarySearch(e.lines, e.cursor)
	if !exact {
		i--
	}
	return i, e.cursor - e.lines[i]
}

func (e *codeWindow) end(row int) int {
	if row+1 == len(e.lines) {
		return len(e.src)
	}
	return e.lines[row+1] - 1
}

func (e *codeWindow) offset(row, col int) int {
	row = max(0, min(row, len(e.lines)-1))
	return min(e.end(row), e.lines[row]+max(0, col))
}

const codeHeight = 19

func (e *codeWindow) rows() int { return max(1, (e.h-162)/codeHeight) }
func (e *codeWindow) cols() int { return max(1, int(float64(e.w-67)/codeWidth())) }
func (e *codeWindow) reveal() {
	row, col := e.position()
	e.top = min(row, max(e.top, row-e.rows()+1))
	e.left = min(col, max(e.left, col-e.cols()+1))
}

func (e *codeWindow) move(to int, shift bool) {
	e.cursor = max(0, min(to, len(e.src)))
	if !shift {
		e.anchor = e.cursor
	}
	e.reveal()
}

func (e *codeWindow) changed(p *part) {
	e.message = ""
	e.reindex()
	src := string(e.src)
	p.Draft = nil
	if src != p.Program {
		p.Draft = &src
	}
}

func (e *codeWindow) insert(p *part, s string) {
	if len(s) > firmware.SourceLimit {
		e.message = "Program limit: 32 KiB"
		return
	}
	lo, hi := min(e.cursor, e.anchor), max(e.cursor, e.anchor)
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	if s == "" && lo == hi {
		return
	}
	next := append([]rune(nil), e.src[:lo]...)
	next = append(next, []rune(s)...)
	next = append(next, e.src[hi:]...)
	if len(string(next)) > firmware.SourceLimit {
		e.message = "Program limit: 32 KiB"
		return
	}
	e.undo = append(e.undo, e.codeState)
	if len(e.undo) > 64 {
		e.undo = e.undo[1:]
	}
	e.redo = nil
	i := lo + utf8.RuneCountInString(s)
	e.codeState = codeState{next, i, i}
	e.changed(p)
}

func (e *codeWindow) history(p *part, redo bool) {
	from, to := &e.undo, &e.redo
	if redo {
		from, to = to, from
	}
	if n := len(*from); n > 0 {
		*to = append(*to, e.codeState)
		e.codeState = (*from)[n-1]
		*from = (*from)[:n-1]
		e.changed(p)
	}
}

func (a *app) program(e *codeWindow, apply bool) {
	p := &a.Parts[a.index(e.id)]
	e.message = ""
	if apply {
		if _, err := firmware.Compile(string(e.src)); err != nil {
			e.message = err.Error()
			return
		}
		if p.Draft != nil {
			a.remember(a.clone())
			p.Program, p.Draft = *p.Draft, nil
		}
	}
	if a.restartCPU == nil {
		a.restartCPU = map[string]bool{}
	}
	a.restartCPU[a.prefix+e.id] = true
	a.inputsChanged = true
	e.logOffset = 0
	a.redraw = true
}

func (a *app) codeKeys(e *codeWindow) {
	p := &a.Parts[a.index(e.id)]
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if pressed(ebiten.KeyEscape) {
		a.focusEditor = nil
		return
	}
	row, col := e.position()
	lo, hi := min(e.cursor, e.anchor), max(e.cursor, e.anchor)
	if ctrl {
		switch {
		case pressed(ebiten.KeyEnter):
			a.program(e, true)
		case pressed(ebiten.KeyS):
			if shift {
				a.saveAs()
			} else {
				a.saveFile()
			}
		case pressed(ebiten.KeyZ):
			e.history(p, shift)
		case pressed(ebiten.KeyY):
			e.history(p, true)
		case pressed(ebiten.KeyA):
			e.anchor = 0
			e.move(len(e.src), true)
		case pressed(ebiten.KeyC) || pressed(ebiten.KeyX):
			if lo != hi {
				if err := clipboard.WriteAll(string(e.src[lo:hi])); err != nil {
					e.message = err.Error()
				} else if pressed(ebiten.KeyX) {
					e.insert(p, "")
				}
			}
		case pressed(ebiten.KeyV):
			if s, err := clipboard.ReadAll(); err == nil {
				e.insert(p, s)
			} else {
				e.message = err.Error()
			}
		case pressed(ebiten.KeyHome):
			e.move(0, shift)
		case pressed(ebiten.KeyEnd):
			e.move(len(e.src), shift)
		}
		return
	}
	rep := func(k ebiten.Key) bool {
		n := inpututil.KeyPressDuration(k)
		return n == 1 || n > 20 && n%2 == 0
	}
	old := e.cursor
	switch {
	case rep(ebiten.KeyArrowUp):
		e.move(e.offset(row-1, col), shift)
	case rep(ebiten.KeyArrowDown):
		e.move(e.offset(row+1, col), shift)
	case rep(ebiten.KeyPageUp):
		e.move(e.offset(row-e.rows(), col), shift)
	case rep(ebiten.KeyPageDown):
		e.move(e.offset(row+e.rows(), col), shift)
	case rep(ebiten.KeyArrowLeft):
		if !shift && lo != hi {
			e.move(lo, false)
		} else {
			e.move(e.cursor-1, shift)
		}
	case rep(ebiten.KeyArrowRight):
		if !shift && lo != hi {
			e.move(hi, false)
		} else {
			e.move(e.cursor+1, shift)
		}
	case rep(ebiten.KeyHome):
		e.move(e.lines[row], shift)
	case rep(ebiten.KeyEnd):
		e.move(e.end(row), shift)
	case rep(ebiten.KeyBackspace), rep(ebiten.KeyDelete):
		if lo == hi {
			if rep(ebiten.KeyBackspace) {
				e.anchor = max(0, lo-1)
			} else {
				e.anchor = min(len(e.src), hi+1)
			}
		}
		e.insert(p, "")
		a.redraw = true
	case rep(ebiten.KeyTab):
		e.insert(p, "    ")
	case rep(ebiten.KeyEnter):
		line := string(e.src[e.lines[row]:e.cursor])
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		t := strings.TrimSpace(line)
		if strings.HasSuffix(t, " then") || strings.HasSuffix(t, " do") || strings.HasPrefix(t, "function ") || t == "else" || t == "repeat" {
			indent += "    "
		}
		e.insert(p, "\n"+indent)
		a.redraw = true
	default:
		if r := ebiten.AppendInputChars(nil); len(r) > 0 {
			e.insert(p, string(r))
			a.redraw = true
		}
	}
	if e.cursor != old {
		a.redraw = true
	}
}

func (e *codeWindow) at(x, y int) int {
	row := (y-e.y-76)/codeHeight + e.top
	if y < e.y+76 {
		row = e.top - 1
	}
	col := int(float64(x-e.x-48)/codeWidth()+.5) + e.left
	return e.offset(row, col)
}

func (e *codeWindow) resizeEdge(x, y int) string {
	if e.full || e.mini {
		return ""
	}
	s := ""
	if x < e.x+5 {
		s = "l"
	} else if x >= e.x+e.w-6 {
		s = "r"
	}
	if y < e.y+5 {
		s += "t"
	} else if y >= e.y+e.h-6 {
		s += "b"
	}
	if x >= e.x+e.w-18 && y >= e.y+e.h-18 {
		s = "rb"
	}
	return s
}

func (e *codeWindow) dragTo(pos point, c rect) {
	d := pos.sub(e.origin)
	r := e.start
	switch e.drag {
	case "select":
		e.move(e.at(pos.X, pos.Y), true)
		return
	case "move":
		r.x += d.X
		r.y += d.Y
	default:
		if strings.Contains(e.drag, "r") {
			r.w = min(c.x+c.w-r.x, r.w+d.X)
		}
		if strings.Contains(e.drag, "b") {
			r.h = min(c.y+c.h-r.y, r.h+d.Y)
		}
		if strings.Contains(e.drag, "l") {
			dx := max(c.x-r.x, min(d.X, r.w-354))
			r.x += dx
			r.w -= dx
		}
		if strings.Contains(e.drag, "t") {
			dy := max(c.y-r.y, min(d.Y, r.h-226))
			r.y += dy
			r.h -= dy
		}
	}
	e.rect = r
	e.fitIn(c)
}

func (a *app) codeClick(e *codeWindow) {
	x, y := a.mx-e.x, a.my-e.y
	e.origin, e.start = point{a.mx, a.my}, e.rect
	switch {
	case e.resizeEdge(a.mx, a.my) != "":
		e.drag = e.resizeEdge(a.mx, a.my)
	case y < 34:
		switch {
		case x >= e.w-32:
			a.editors = slices.Delete(a.editors, len(a.editors)-1, len(a.editors))
			a.focusEditor = nil
		case x >= e.w-60:
			if e.full {
				e.rect = e.restore
			} else {
				e.restore = e.rect
			}
			e.full, e.mini = !e.full, false
		case x >= e.w-88:
			e.mini = !e.mini
			if e.mini {
				a.focusEditor = nil
			}
		case !e.full:
			e.drag = "move"
		}
	case y >= 38 && y <= 68:
		for i := range codeButtons {
			if e.button(i).contains(a.mx, a.my) {
				switch i {
				case 0:
					a.program(e, true)
				case 1:
					a.program(e, false)
				case 2:
					a.toggle()
				case 3:
					a.once()
				case 4:
					p := &a.Parts[a.index(e.id)]
					e.anchor, e.cursor = 0, len(e.src)
					e.insert(p, p.Program)
				}
			}
		}
	case y >= 75 && y < e.h-82:
		e.drag = "select"
		e.move(e.at(a.mx, a.my), ebiten.IsKeyPressed(ebiten.KeyShift))
	}
}

// Capture pointer gestures over a window, leaving the rest of the board
// interactive. The worker continues to be scheduled during text editing.
func (a *app) editorInput() bool {
	if len(a.editors) == 0 || a.menu || a.unitMenu || a.dragging || a.boxing || a.panning || a.resizing || a.sliding || a.held != "" {
		return false
	}
	click := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	if e := a.focusEditor; e != nil {
		if e.drag != "" {
			e.dragTo(point{a.mx, a.my}, a.canvas)
			if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
				e.drag = ""
			}
			a.redraw = true
			return true
		}
		a.codeKeys(e)
	}
	for i := len(a.editors) - 1; i >= 0; i-- {
		e := a.editors[i]
		if !e.bounds().contains(a.mx, a.my) {
			continue
		}
		if a.hover != "" {
			a.redraw = true
			a.hover = ""
		}
		shape := ebiten.CursorShapeDefault
		switch e.resizeEdge(a.mx, a.my) {
		case "l", "r":
			shape = ebiten.CursorShapeEWResize
		case "t", "b":
			shape = ebiten.CursorShapeNSResize
		case "lt", "rb":
			shape = ebiten.CursorShapeNWSEResize
		case "rt", "lb":
			shape = ebiten.CursorShapeNESWResize
		default:
			if a.my < e.y+34 {
				shape = ebiten.CursorShapeMove
			} else if a.my < e.y+70 {
				shape = ebiten.CursorShapePointer
			} else if a.my < e.y+e.h-82 {
				shape = ebiten.CursorShapeText
			}
		}
		ebiten.SetCursorShape(shape)
		if click && a.commitEdit() {
			a.focusCode(e)
			a.codeClick(e)
			if e.mini && e.drag == "" {
				a.focusEditor = nil
			}
		}
		if dx, dy := ebiten.Wheel(); dx != 0 || dy != 0 {
			if a.my > e.y+e.h-82 {
				e.logOffset = max(0, min(63, e.logOffset+int(dy)))
			} else if ebiten.IsKeyPressed(ebiten.KeyShift) || dx != 0 {
				e.left = max(0, min(len(e.src), e.left-int((dy+dx)*4)))
			} else {
				e.top = max(0, min(max(0, len(e.lines)-e.rows()), e.top-int(dy*3)))
			}
			a.redraw = true
		}
		return true
	}
	if click || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		a.focusEditor = nil
	}
	return false
}

func (e *codeWindow) location() string {
	r, c := e.position()
	return fmt.Sprintf("Ln %d, Col %d", r+1, c+1)
}

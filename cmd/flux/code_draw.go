package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

var codeButtons = [...]struct {
	title string
	width int
}{
	{"Apply", 61}, {"Restart", 65}, {"Run", 56}, {"Step", 51}, {"Revert", 61},
}

func (e *codeWindow) button(i int) rect {
	x := e.x + 10
	for j := range i {
		x += codeButtons[j].width + 6
	}
	return rect{x, e.y + 39, codeButtons[i].width, 28}
}

var codeAdvance float64

func codeWidth() float64 {
	if codeAdvance == 0 {
		codeAdvance, _ = text.Measure("M", &text.GoTextFace{Source: mono, Size: 15}, 0)
	}
	return codeAdvance
}

func (a *app) drawEditors(dst *screen) {
	for _, e := range a.editors {
		e.fitIn(a.canvas)
		i := a.index(e.id)
		if i < 0 {
			continue
		}
		p := a.Parts[i]
		r := a.mcuData[e.id]
		name := e.id + "  /  Lua"
		if p.Text != "" {
			name += "  /  " + p.Text
		}
		if limit := (e.w - 209) / 9; len([]rune(name)) > limit {
			name = string([]rune(name)[:limit-3]) + "..."
		}
		if p.Draft != nil {
			name += " *"
		}
		title, c := r.state(a.running)
		if a.restartCPU[a.prefix+e.id] {
			title, c = "Pending", gold
		}
		outline := border
		if e == a.focusEditor {
			outline = blue
		}
		x, y, w, h := e.x, e.y, e.w, e.h
		frame(dst, e.bounds(), 8, raised, outline)
		strong(dst, name, x+13, y+17, 14, white)
		number(dst, title, x+w-101, y+18, 13, c)
		for i, s := range []string{"-", "[]", "X"} {
			mid(dst, s, x+w-74+i*28, y+17, 14, soft)
		}
		if e.mini {
			continue
		}
		fill(dst, rect{x + 2, y + 34, w - 4, 38}, panel)
		for j, b := range codeButtons {
			r := e.button(j)
			bgCol, fg := raised, soft
			if j == 0 {
				bgCol, fg = teal, mint
			}
			if j == 2 && a.running {
				b.title = "Pause"
			}
			box(dst, r, 5, bgCol)
			mid(dst, b.title, r.x+r.w/2, r.y+14, 13, fg)
		}
		if w >= 423 {
			number(dst, "Ctrl+Enter", x+w-13, y+53, 12, muted)
		}
		fill(dst, rect{x + 2, y + 72, w - 4, h - 154}, bg)
		fill(dst, rect{x + 2, y + 72, 36, h - 154}, bar)
		row, _ := e.position()
		lo, hi := min(e.cursor, e.anchor), max(e.cursor, e.anchor)
		for j := 0; j < e.rows() && e.top+j < len(e.lines); j++ {
			n := e.top + j
			y := y + 76 + j*codeHeight
			lineCol := dim
			if n == row && e == a.focusEditor {
				fill(dst, rect{x + 38, y, w - 40, codeHeight}, panel)
				lineCol = mint
			}
			number(dst, strconv.Itoa(n+1), x+32, y+9, 12, lineCol)
			start := e.lines[n] + e.left
			end := min(e.end(n), start+e.cols())
			if end < start {
				continue
			}
			px := func(i int) int { return x + 48 + int(math.Round(float64(i-start)*codeWidth())) }
			if l, r := max(start, lo), min(end+1, hi); l < r {
				fill(dst, rect{px(l), y, px(r) - px(l), codeHeight}, rgb(0x304a79))
			}
			s := string(e.src[start:end])
			col := white
			if strings.HasPrefix(strings.TrimSpace(s), "--") {
				col = mint
			}
			label(dst, s, x+48, y+9, 15, col, mono, text.AlignStart)
			if e == a.focusEditor && n == row && e.cursor >= start && e.cursor <= end {
				fill(dst, rect{px(e.cursor), y + 1, 2, 17}, mint)
			}
		}
		if count := len(e.lines); count > e.rows() {
			track := h - 165
			thumb := max(10, track*e.rows()/count)
			pos := (track - thumb) * min(e.top, count-e.rows()) / (count - e.rows())
			box(dst, rect{x + w - 8, y + 77 + pos, 4, thumb}, 2, border)
		}
		fill(dst, rect{x + 2, y + h - 82, w - 4, 55}, bar)
		message := r.Error
		if a.restartCPU[a.prefix+e.id] {
			message = ""
		}
		if e.message != "" {
			message = e.message
		}
		log, fg := r.Console, soft
		if message != "" {
			log, fg = message, red
		}
		lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
		if log == "" {
			lines = []string{"Console"}
			fg = muted
		}
		if message != "" {
			lines = lines[:1]
			width := (w - 30) / 8
			if s := []rune(lines[0]); len(s) > width {
				lines = []string{string(s[:width]), string(s[width:])}
			}
		} else {
			stop := max(1, len(lines)-e.logOffset)
			lines = lines[max(0, stop-2):stop]
		}
		for j, s := range lines {
			limit := (w - 26) / 8
			if r := []rune(s); len(r) > limit {
				s = string(r[:limit-3]) + "..."
			}
			label(dst, s, x+12, y+h-66+j*21, 13, fg, mono, text.AlignStart)
		}
		txt(dst, e.location(), x+12, y+h-13, 12, soft)
		detail := fmt.Sprintf("%s   %s", eng(a.readings[i].volts, "V"), eng(float64(r.Micros)/1e6, "s"))
		if p.Draft != nil {
			detail = "Draft - Apply to run"
		}
		number(dst, detail, x+w-23, y+h-13, 12, muted)
		for _, d := range []int{6, 10} {
			line(dst, muted, 1.3, x+w-5-d, y+h-5, x+w-5, y+h-5-d)
		}
	}
}

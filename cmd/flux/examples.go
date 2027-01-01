package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"flux/examples"
)

const startupExample = "RC pulse & LED.flx"

func blank() board { return board{Title: "Untitled circuit"} }

// Look beside the executable and one directory above bin. Re-scan on
// menu open so users can install examples without recompiling Flux.
func exampleFiles() fs.FS {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	for _, base := range []string{dir, filepath.Dir(dir), "."} {
		path := filepath.Join(base, "examples")
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return os.DirFS(path)
		}
	}
	return examples.Files
}

func readExample(files fs.FS, name string) (board, error) {
	f, err := files.Open(name)
	if err != nil {
		return board{}, err
	}
	defer f.Close()
	return decodeCircuit(f, "")
}

func (a *app) openMenu() {
	a.menu = true
	a.submenu = false
	a.exampleScroll = 0
	a.examples = nil
	entries, err := fs.ReadDir(exampleFiles(), ".")
	if err != nil {
		a.info("Could not read examples: " + err.Error())
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".flx") {
			a.examples = append(a.examples, e.Name())
		}
	}
}

func (a *app) exampleRows() int { return max(1, min(len(a.examples), (a.h-90)/34)) }

func (a *app) dropdown(dst *screen) {
	a.targets = a.targets[:0]
	frame(dst, rect{150, 57, 232, 242}, 10, bar, border)
	for i, name := range []string{"Examples", "New circuit", "Open circuit...", "Save circuit", "Save as...", "Import previous save"} {
		y := 81 + i*38
		if i > 0 {
			y += 8
		}
		r := rect{157, y - 18, 225, 36}
		hot := a.action(r, "", func() {
			if i == 0 {
				a.submenu = true
				return
			}
			a.menu = false
			switch i {
			case 1:
				a.open(blank())
			case 2:
				a.openFile()
			case 3:
				a.saveFile()
			case 4:
				a.saveAs()
			case 5:
				a.openLegacy()
			}
		})
		if hot {
			a.submenu = i == 0
		}
		if hot || i == 0 && a.submenu {
			box(dst, rect{r.x, r.y, 218, r.h}, 5, edge)
		}
		txt(dst, name, 170, y, 14, white)
		if i == 0 {
			fill(dst, rect{161, y + 23, 210, 1}, border)
		}
		if i >= 2 && i <= 4 {
			number(dst, []string{"Ctrl+O", "Ctrl+S", "Ctrl+Shift+S"}[i-2], 364, y, 12, muted)
		}
	}
	if !a.submenu {
		return
	}
	rows := a.exampleRows()
	frame(dst, rect{382, 57, 252, rows*34 + 14}, 9, bar, border)
	if len(a.examples) == 0 {
		txt(dst, "No examples found", 400, 81, 14, muted)
		return
	}
	a.exampleScroll = min(a.exampleScroll, len(a.examples)-rows)
	for i, name := range a.examples[a.exampleScroll : a.exampleScroll+rows] {
		y := 81 + i*34
		r := rect{389, y - 17, 238, 34}
		if a.action(r, "", func() {
			a.menu = false
			b, err := readExample(exampleFiles(), name)
			if err != nil {
				a.info("Example: " + err.Error())
				return
			}
			a.open(b)
		}) {
			box(dst, r, 5, edge)
		}
		label := []rune(strings.TrimSuffix(name, filepath.Ext(name)))
		if len(label) > 26 {
			label = append(label[:23], '.', '.', '.')
		}
		txt(dst, string(label), 400, y, 14, white)
	}
	if rows < len(a.examples) {
		fill(dst, rect{629, 64 + a.exampleScroll*rows*34/len(a.examples), 3, max(3, rows*rows*34/len(a.examples))}, muted)
	}
}

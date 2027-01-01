package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCircuitFiles(t *testing.T) {
	dir := t.TempDir()
	a := &app{}
	a.open(example(4))
	path := filepath.Join(dir, "Gain \u00d72.flx")
	choose := func(save bool, folder, name string) (string, error) {
		if save && !strings.HasSuffix(name, ".flx") {
			t.Fatalf("incorrect suggested filename: %s", name)
		}
		return path, nil
	}
	a.fileDialog(true, choose)
	if a.path != path {
		t.Fatal(a.message)
	}
	original := a.clone()
	data, err := os.ReadFile(path)
	if err != nil || !json.Valid(data) || strings.Contains(string(data), dir) {
		t.Fatalf("bad file: %v", err)
	}
	a.open(example(5))
	a.fileDialog(false, choose)
	if !reflect.DeepEqual(a.board, original) || a.running {
		t.Fatalf("open: %s", a.message)
	}
	a.once()
	if a.fault != nil {
		t.Fatal(a.fault)
	}
	for _, save := range []bool{false, true} {
		a.fileDialog(save, func(_ bool, folder, name string) (string, error) {
			if folder != dir || save && name != "Gain \u00d72.flx" {
				t.Fatal("did not remember file location")
			}
			return "", nil
		})
		if !reflect.DeepEqual(a.board, original) || a.seconds != dt {
			t.Fatal("cancel changed document")
		}
	}
	a.open(example(5))
	a.fileDialog(true, choose)
	b, err := loadFrom(path)
	if err != nil || !reflect.DeepEqual(b, a.board) {
		t.Fatal("replacement failed", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatal("temporary file left behind")
	}
	if flxName("demo") != "demo.flx" || flxName("circuit.FLX") != "circuit.FLX" || flxName("demo.v2") != "demo.v2.flx" {
		t.Fatal("extension handling")
	}
}

func TestSaveCurrentCircuit(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.FLX"), filepath.Join(dir, "second.flx")
	a := &app{}
	a.open(example(7))
	a.remember(a.clone())
	a.Title = "First"
	a.writeCircuit(first)
	a.restore(false)
	if a.path != first {
		t.Fatal("undo lost first save destination")
	}
	a.restore(true)
	a.openPath(first)
	a.remember(a.clone())
	a.Title = "Edited"
	a.running = true
	a.submit(1)
	a.saveFile()
	if b, err := loadFrom(first); err != nil || b.Title != "Edited" || !a.running || a.seconds != dt {
		t.Fatal("direct save interrupted simulation or lost edits", err)
	}
	a.fileDialog(true, func(bool, string, string) (string, error) { return second, nil })
	a.restore(false)
	if a.path != second {
		t.Fatal("undo reverted Save As")
	}
	a.enterChip(a.index("X1"))
	a.Title = "Nested change"
	a.saveFile()
	b, err := loadFrom(second)
	if err != nil || b.Title != "First" || b.Parts[b.index("X1")].Chip.Title != "Nested change" {
		t.Fatal("nested save", err)
	}
	if b, err := loadFrom(first); err != nil || b.Title != "Edited" {
		t.Fatal("original overwritten", err)
	}
	a.leaveChip()
	a.open(blank())
	a.restore(false)
	if a.path != second {
		t.Fatal("undo New lost document")
	}
	a.restore(true)
	if a.path != "" {
		t.Fatal("new circuit inherited destination")
	}
}

func TestFileValidationAndImport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.json")
	a := newApp()
	original := a.clone()
	for _, bad := range []string{`{`, `null`, `{}`, `{"Parts":[],"Version":10}`, `{"Parts":[{"Kind":"invalid"}]}`, `{"Parts":[],"Channels":["bad",""]}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		a.openPath(path)
		if !reflect.DeepEqual(a.board, original) || !a.running {
			t.Fatal("invalid load replaced document")
		}
	}
	a.fileDialog(true, func(bool, string, string) (string, error) { return "", errors.New("dialog failed") })
	if !strings.Contains(a.message, "dialog failed") {
		t.Fatal(a.message)
	}
	data, _ := json.Marshal(example(5))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a.openPath(path)
	if a.Title != "XOR & LED" {
		t.Fatal(a.message)
	}
	a.fileDialog(true, func(_ bool, folder, name string) (string, error) {
		if name != "old.flx" {
			t.Fatal("legacy file would be overwritten")
		}
		return filepath.Join(folder, name), nil
	})
	if old, err := os.ReadFile(path); err != nil || string(old) != string(data) {
		t.Fatal("legacy file modified")
	}
}

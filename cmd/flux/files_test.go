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

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const fileVersion = 1
const maxFileSize = 4 << 20

// These codes are part of the original .flx format. Translate only Kind,
// leaving reference designators, scope assignments and pin sides intact.
var fileKinds = map[string]string{
	"R": kindResistor, "C": kindCapacitor, "L": kindInductor, "V": kindDCSource,
	// Original one-pin meters must never short two unrelated nets on load.
	"ammeter": "nodeMeter", "seriesAmmeter": "ammeter",
	"voltmeter": "nodeVoltmeter", "differentialVoltmeter": "voltmeter",
	"probe": "nodeProbe", "differentialProbe": "probe",
}

func (b board) translateKinds(names map[string]string) {
	for i := range b.Parts {
		p := &b.Parts[i]
		if kind, ok := names[p.Kind]; ok {
			p.Kind = kind
		}
		if p.Chip != nil {
			p.Chip.translateKinds(names)
		}
	}
}

func flxName(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".flx") {
		return path
	}
	return path + ".flx"
}

func (b board) documentName() string {
	if b.path != "" {
		return filepath.Base(b.path)
	}
	return b.Title
}

func (b board) saveTo(path string) error {
	if b.size() > maxParts {
		return errors.New("too many parts")
	}
	codes := make(map[string]string, len(fileKinds))
	for code, kind := range fileKinds {
		codes[kind] = code
	}
	b = b.clone()
	b.translateKinds(codes)
	data, err := json.MarshalIndent(struct {
		Version int
		board
	}{fileVersion, b}, "", "  ")
	if len(data) > maxFileSize && err == nil {
		var compact bytes.Buffer
		err = json.Compact(&compact, data)
		data = compact.Bytes()
	}
	if err != nil {
		return err
	}
	if len(data) > maxFileSize {
		return errors.New("circuit file too large")
	}
	// Complete the new file beside the destination before replacing it.
	f, err := os.CreateTemp(filepath.Dir(path), ".flux-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func loadFrom(path string) (board, error) {
	f, err := os.Open(path)
	if err != nil {
		return board{}, err
	}
	defer f.Close()
	return decodeCircuit(f, path)
}

func decodeCircuit(f io.Reader, path string) (board, error) {
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return board{}, err
	}
	if len(data) > maxFileSize {
		return board{}, errors.New("circuit file too large")
	}
	// Version zero is the original FluxCircuit/circuit.json format.
	var doc struct {
		Version     int
		Title       string
		Channels    channels
		StepsPerDiv int
		StepUS      int
		Junctions   []point
		Parts       json.RawMessage
	}
	if json.Unmarshal(data, &doc) != nil || doc.Parts == nil {
		return board{}, errors.New("not a Flux circuit")
	}
	if doc.Version != 0 && doc.Version != fileVersion {
		return board{}, fmt.Errorf("unsupported circuit version %d", doc.Version)
	}
	b := board{Title: doc.Title, Channels: doc.Channels, StepsPerDiv: doc.StepsPerDiv, StepUS: doc.StepUS, Junctions: doc.Junctions, path: path}
	if err = json.Unmarshal(doc.Parts, &b.Parts); err != nil {
		return board{}, errors.New("invalid component list")
	}
	b.translateKinds(fileKinds)
	if err := b.validateTree(0); err != nil {
		return board{}, err
	}
	if b.size() > maxParts {
		return board{}, errors.New("too many parts")
	}
	for i, p := range b.Parts {
		if doc.Version == 0 && p.Kind == "opamp" {
			b.Parts[i].Value = 0
		}
	}
	if err := b.prepareSheets(); err != nil {
		return board{}, err
	}
	if b.size() > maxParts {
		return board{}, errors.New("too many wire segments")
	}
	if _, err = b.build(); err != nil {
		return board{}, err
	}
	return b, nil
}

func (b *board) prepareSheets() error {
	if b.StepsPerDiv != 0 && !slices.Contains(timebases, b.StepsPerDiv) {
		return errors.New("invalid scope time scale")
	}
	for _, id := range b.Channels {
		if base, pin, ok := parsePinTrace(id); ok {
			if i := b.index(base); i >= 0 && b.Parts[i].validTrace(pin) {
				continue
			}
		}
		if id != "" && b.index(id) < 0 {
			return errors.New("unknown scope channel component")
		}
	}
	for i, p := range b.Parts {
		// Older pulse sources had a fixed 50 Hz waveform.
		if p.Kind == "pulse" && p.Frequency == 0 {
			b.Parts[i].Frequency = defaultFrequency
		}
		if p.Chip != nil {
			if err := p.Chip.prepareSheets(); err != nil {
				return err
			}
			p.recognizeOldGate()
		}
	}
	b.normalizeWires(nil, -1)
	return nil
}

func (a *app) saveTo(path string) error { return a.document().saveTo(path) }

func (a *app) saveFile() {
	path := a.rootBoard().path
	if !strings.EqualFold(filepath.Ext(path), ".flx") {
		a.saveAs()
		return
	}
	a.writeCircuit(path)
}

func (a *app) saveAs()   { a.fileDialog(true, chooseCircuit) }
func (a *app) openFile() { a.fileDialog(false, chooseCircuit) }

func (a *app) fileDialog(save bool, choose func(bool, string, string) (string, error)) {
	a.redraw = true
	dir, name := "", ""
	root := a.rootBoard()
	if root.path != "" {
		dir = filepath.Dir(root.path)
	}
	if save {
		name = root.documentName()
		if strings.EqualFold(filepath.Ext(name), ".json") {
			name = strings.TrimSuffix(name, filepath.Ext(name))
		}
		name = flxName(name)
	}
	path, err := choose(save, dir, name)
	if err != nil {
		a.info("File dialog: " + err.Error())
		return
	}
	if path == "" {
		return
	}
	if !save {
		a.openPath(path)
		return
	}
	a.writeCircuit(path)
}

func (a *app) writeCircuit(path string) {
	a.redraw = true
	if err := a.saveTo(path); err != nil {
		a.info("Could not save: " + err.Error())
		return
	}
	root := a.rootBoard()
	root.path = path
	a.info("Saved " + root.documentName())
}

func (a *app) openPath(path string) {
	b, err := loadFrom(path)
	if err != nil {
		a.info("Could not open: " + err.Error())
		return
	}
	a.open(b)
	a.info("Opened " + b.documentName())
	if strings.EqualFold(filepath.Ext(path), ".json") {
		for _, p := range b.Parts {
			if p.Kind == "opamp" {
				a.info("Old op-amp model: connect VS+ and VS- before running")
				break
			}
		}
	}
}

func (a *app) openLegacy() {
	dir, err := os.UserConfigDir()
	if err != nil {
		a.info("Could not locate old save")
		return
	}
	path := filepath.Join(dir, "FluxCircuit", "circuit.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		a.info("No previous Flux save found")
		return
	}
	a.openPath(path)
}

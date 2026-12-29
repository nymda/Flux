package main

import (
	"flux/sim"
	"math"
	"testing"
)

func TestCapOscillator(t *testing.T) {
	// Keep a snapshot so further edits to the user's file cannot silently
	// change the regression or its expected voltages.
	b, err := loadFrom("testdata/mos-oscillator.flx")
	if err != nil {
		t.Fatal(err)
	}
	s, err := b.build()
	if err != nil {
		t.Fatal(err)
	}
	// The gate draws no current, and there is no return from ground to
	// the supply. M1 and the LED must carry zero current. Compare with
	// the isolated RLC network referenced at the negative supply.
	button := sim.NewButton("B1", "high", "plus")
	ref, err := sim.New(dt, sim.NewVoltageSource("V1", "plus", sim.Ground, 5),
		sim.NewInductor("L1", "high", "low", 1), sim.NewResistor("R1", "low", sim.Ground, 100),
		sim.NewCapacitor("C1", "low", "tap", 15e-6), sim.NewResistor("R2", "tap", "high", 10), button)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 40000 {
		pressed := i%20000 >= 100 && i%20000 < 3100
		s.models["B1"].(*sim.Button).Pressed = pressed
		button.Pressed = pressed
		if err := ref.Step(); err != nil {
			t.Fatal(err)
		}
		if err := s.Step(); err != nil {
			t.Fatalf("step %d: %v - L %g C %g D1 %g D2 %g", i, err, s.volts("L1"), s.volts("C1"), s.volts("D1"), s.volts("D2"))
		}
		for j, node := range []string{"high", "low", "tap", "plus"} {
			want, _ := ref.Voltage(node)
			id := [...]string{"W1", "W7", "W10", "W3"}[j]
			if got := s.volts(id); !(math.Abs(got-want) < 1e-8) {
				t.Fatalf("step %d %s: %g V, want %g V", i, id, got, want)
			}
		}
		for _, id := range []string{"M1", "D1", "D2", "R3"} {
			current, ok := s.Current(id, 0)
			if !ok || current != 0 || s.volts(id) != 0 {
				t.Fatalf("step %d: %s has %g A, %g V", i, id, current, s.volts(id))
			}
		}
	}
}

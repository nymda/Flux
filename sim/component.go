// Package sim solves small lumped analog circuits in SI units. A Circuit owns
// one simulation timeline. Change inputs between calls to Step, on the same
// goroutine. Construct a new Circuit to change topology.
package sim

import (
	"errors"
	"math"
)

// Ground is the reference node. Other node names are arbitrary strings.
const Ground = "0"

// Component implementations usually embed Base. Stamp describes the device's
// equations at a trial solution. It can be called many times per step and must
// not advance state or perform I/O.
type Component interface {
	Definition() Base
	Validate() error
	Stamp(*Stamp)
}

// Stateful is optional for devices with private state beyond pin voltages and
// branch currents. Commit is called exactly once after a successful solve.
type Stateful interface {
	Commit(*Stamp)
	Reset()
}

// Base describes the fixed topology of a component. Branches reserves extra
// current unknowns for voltage-defined elements.
type Base struct {
	ID                             string
	Nodes                          []string
	Branches                       int
	expectedPins, expectedBranches int
}

func (b Base) Definition() Base { return b }
func (b Base) Validate() error  { return nil }

func pair(id, a, b string) Base { return Base{ID: id, Nodes: []string{a, b}, expectedPins: 2} }
func series(id, a, b string) Base {
	base := pair(id, a, b)
	base.Branches, base.expectedBranches = 1, 1
	return base
}
func triple(id, a, b, c string) Base { return Base{ID: id, Nodes: []string{a, b, c}, expectedPins: 3} }

func finite(x float64) bool { return !math.IsInf(x, 0) && !math.IsNaN(x) }
func positive(values ...float64) error {
	for _, v := range values {
		if !finite(v) || v <= 0 {
			return errors.New("expected a finite positive parameter")
		}
	}
	return nil
}

// Stamp refers to local, zero-based pin and branch numbers. It is valid only
// during the current callback. Positive current flows into a device pin.
// Time (the proposed end of the step) and DT are read-only, in seconds.
type Stamp struct {
	Time, DT            float64
	pins                []int
	first               int
	x, old, older, next []float64
	secondOrder         bool
	delayed, idle       bool
	pathDirection       float64
	iteration           int
	matrix              [][]float64
	wide                [][]wide
	currents            []float64
	limits              []junctionLimit
}

func (s *Stamp) V(a, b int) float64 { return s.x[s.pins[a]] - s.x[s.pins[b]] }
func (s *Stamp) logicVoltage(a, b int) float64 {
	if s.delayed {
		return s.OldV(a, b)
	}
	return s.V(a, b)
}
func (s *Stamp) OldV(a, b int) float64   { return s.old[s.pins[a]] - s.old[s.pins[b]] }
func (s *Stamp) Branch(i int) float64    { return s.x[s.first+i] }
func (s *Stamp) OldBranch(i int) float64 { return s.old[s.first+i] }

// derivative returns a linear approximation to dy/dt = gain*y + offset.
// Backward Euler needs one sample; BDF2 needs two accepted samples.
func (s *Stamp) derivative(old, older float64) (gain, offset float64) {
	if s.secondOrder {
		return 1.5 / s.DT, (0.5*older - 2*old) / s.DT
	}
	return 1 / s.DT, -old / s.DT
}

// VoltageDerivative returns coefficients for d(Va-Vb)/dt = gain*(Va-Vb) + offset.
func (s *Stamp) VoltageDerivative(a, b int) (gain, offset float64) {
	return s.derivative(s.OldV(a, b), s.older[s.pins[a]]-s.older[s.pins[b]])
}

// BranchDerivative returns coefficients for dI/dt = gain*I + offset.
func (s *Stamp) BranchDerivative(i int) (gain, offset float64) {
	return s.derivative(s.OldBranch(i), s.older[s.first+i])
}

func (s *Stamp) flow(a, b int, amps float64) {
	s.currents[a] += amps
	s.currents[b] -= amps
}

func (s *Stamp) add(row, col int, v float64) {
	if s.wide == nil {
		s.matrix[row][col] += v
	} else {
		s.addWide(row, col, v)
	}
}

func (s *Stamp) addWide(row, col int, v float64) {
	s.wide[row][col] = s.wide[row][col].add(wide{hi: v})
}

// Current adds an independent current from pin a to pin b.
func (s *Stamp) Current(a, b int, amps float64) {
	if s.matrix == nil {
		s.flow(a, b, amps)
		return
	}
	rhs := len(s.x)
	i, j := s.pins[a], s.pins[b]
	if i == j {
		return
	}
	s.add(i, rhs, -amps)
	s.add(j, rhs, amps)
}

// Transconductance adds a current from a to b equal to g * (Vc - Vd).
func (s *Stamp) Transconductance(a, b, c, d int, g float64) {
	if s.matrix == nil {
		s.flow(a, b, g*s.V(c, d))
		return
	}
	i, j, k, l := s.pins[a], s.pins[b], s.pins[c], s.pins[d]
	if i == j || k == l {
		return
	}
	s.add(i, k, g)
	s.add(i, l, -g)
	s.add(j, k, -g)
	s.add(j, l, g)
}

func (s *Stamp) Conductance(a, b int, g float64) {
	s.Transconductance(a, b, a, b, g)
}

// Series constrains Va - Vb = volts + ohms * Ibranch for a branch from a to b.
func (s *Stamp) Series(a, b, branch int, volts, ohms float64) {
	if s.matrix == nil {
		s.flow(a, b, s.Branch(branch))
		return
	}
	i, j, k := s.pins[a], s.pins[b], s.first+branch
	s.add(i, k, 1)
	s.add(j, k, -1)
	s.add(k, i, 1)
	s.add(k, j, -1)
	s.add(k, k, -ohms)
	s.add(k, len(s.x), volts)
}

type junctionLimit struct {
	a, b       int
	knee, step float64
}

// LimitForward damps Newton proposals that would overdrive an exponential
// junction. Reverse bias and the low-current region can be crossed in one go.
func (s *Stamp) LimitForward(a, b int, knee, step float64) {
	if s.matrix != nil {
		s.limits = append(s.limits, junctionLimit{s.pins[a], s.pins[b], knee, step})
	}
}

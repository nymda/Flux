package sim

import (
	"errors"
	"math"
)

// Transformer: pins P1, P2, S1, S2, with the dots at P1 and S1.
// Both currents enter their dotted end. Finite winding losses and
// leakage inductance permit shorted windings and DC excitation.
type Transformer struct {
	Base
	PrimaryTurns, SecondaryTurns float64
}

func NewTransformer(id, p1, p2, s1, s2 string, primary, secondary float64) *Transformer {
	// Two winding currents and one shared core flux in mWb.
	return &Transformer{Base{ID: id, Nodes: []string{p1, p2, s1, s2}, Branches: 3, expectedPins: 4, expectedBranches: 3}, primary, secondary}
}
func (t *Transformer) Validate() error {
	for _, n := range [...]float64{t.PrimaryTurns, t.SecondaryTurns} {
		if !finite(n) || n < 1 || n > 1e5 || n != math.Trunc(n) {
			return errors.New("turn count must be an integer from 1 to 100000")
		}
	}
	return nil
}
func (t *Transformer) Stamp(s *Stamp) {
	if s.matrix == nil {
		s.flow(0, 1, s.Branch(0))
		s.flow(2, 3, s.Branch(1))
		return
	}
	// V = R*I + L_leak*dI/dt + N*dPhi/dt. The flux history uses the
	// same integration scheme as the winding currents, even at the knee.
	const milli = 1e-3
	const leakage = 5e-9 // H/turn^2
	k := s.first + 2
	gf, of := s.BranchDerivative(2)
	for j, n := range [...]float64{t.PrimaryTurns, t.SecondaryTurns} {
		g, o := s.BranchDerivative(j)
		l := leakage * n * n
		s.Series(2*j, 2*j+1, j, l*o+n*milli*of, .002*n+l*g)
		s.add(s.first+j, k, -n*milli*gf)
		s.add(k, s.first+j, n)
	}
	// Np*Ip + Ns*Is = F(Phi). Continuous, odd magnetization curve
	// for a generic 1 cm^2 core with a 1.4 T knee. Beyond the knee the
	// differential permeability falls close to that of air. Constant
	// excitation then quickly settles to winding I*R with dPhi/dt = 0.
	const kneeFlux = .14         // mWb
	const normal = milli / 25e-6 // ampere-turns/mWb
	const saturated = milli / 3e-9
	flux := s.Branch(2)
	if math.Abs(flux) <= kneeFlux {
		s.add(k, k, -normal)
	} else {
		s.add(k, k, -saturated)
		s.add(k, len(s.x), (normal-saturated)*math.Copysign(kneeFlux, flux))
	}
}

// Relay is an isolated SPDT changeover contact with an RL coil.
// Pin order: A1, A2, common, normally closed, normally open.
type Relay struct {
	Base
	RatedVolts   float64
	picked, next bool
	timer        float64
}

func NewRelay(id, a1, a2, common, nc, no string, ratedVolts float64) *Relay {
	return &Relay{Base: Base{ID: id, Nodes: []string{a1, a2, common, nc, no}, Branches: 1, expectedPins: 5, expectedBranches: 1}, RatedVolts: ratedVolts}
}
func (r *Relay) Validate() error   { return positive(r.RatedVolts) }
func (r *Relay) coilOhms() float64 { return r.RatedVolts * r.RatedVolts / .25 }
func (r *Relay) Stamp(s *Stamp) {
	ohms := r.coilOhms()
	l := ohms * .001
	gain, offset := s.BranchDerivative(0)
	s.Series(0, 1, 0, l*offset, ohms+l*gain)
	on, off := 3, 4
	if r.next {
		on, off = off, on
	}
	s.Conductance(2, on, 1/.05)
	s.Conductance(2, off, 1e-12)
}
func (r *Relay) Commit(s *Stamp) {
	// Publish the contacts that actually carried this step's currents.
	// A timer expiring now changes the following solve.
	r.picked = r.next
	drive := math.Abs(s.Branch(0)) * r.coilOhms() / r.RatedVolts
	delay := .005
	if r.picked {
		delay = .002
	}
	if (!r.picked && drive >= .7) || (r.picked && drive <= .3) {
		r.timer += s.DT
		if r.timer >= delay {
			r.next = !r.picked
			r.timer = 0
		}
	} else {
		r.timer = 0
	}
}
func (r *Relay) Picked() bool { return r.picked }
func (r *Relay) Reset()       { r.picked, r.next = false, false; r.timer = 0 }

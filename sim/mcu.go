package sim

// MCU pins are VIN, GPIO0 through GPIO13, GND. All GPIO voltages are
// relative to this package's GND, which need not be the circuit reference.
const GPIOCount = 14
const mcuGround = GPIOCount + 1

type PinMode uint8

const (
	Input PinMode = iota
	InputPullup
	InputPulldown
	Output
	OpenDrain
	Analog
)

type GPIO struct {
	Mode PinMode
	High bool
	// PWM is a duty in 1/256 units, zero disables the timer.
	PWM uint8
}

type Inputs struct {
	Volts  [GPIOCount]float64
	High   [GPIOCount]bool
	Micros int64
}

// Firmware receives a copy of the just-accepted inputs. Start and Finish
// let multiple controllers run concurrently between electrical solves.
type Firmware interface {
	Start(Inputs)
	Finish() [GPIOCount]GPIO
	Reset()
}

type MCU struct {
	Base
	CPU     Firmware
	Pins    [GPIOCount]GPIO
	Inputs  Inputs
	Powered bool
	boot    float64
}

func NewMCU(id string, pins []string, cpu Firmware) *MCU {
	return &MCU{Base: Base{ID: id, Nodes: pins, expectedPins: GPIOCount + 2}, CPU: cpu}
}

func (m *MCU) Reset() {
	if m.CPU != nil {
		m.CPU.Reset()
	}
	m.Powered = false
	m.Inputs = Inputs{}
	clear(m.Pins[:])
}

func (m *MCU) Stamp(s *Stamp) {
	// Small quiescent load gives an open supply a DC return.
	s.Conductance(0, mcuGround, 1e-6)
	for i, p := range m.Pins {
		n := i + 1
		s.Conductance(n, mcuGround, 1e-8)
		switch p.Mode {
		case InputPullup:
			s.Conductance(n, 0, 1.0/40000)
		case InputPulldown:
			s.Conductance(n, mcuGround, 1.0/40000)
		case Output, OpenDrain:
			if !p.High {
				s.Conductance(n, mcuGround, 1.0/30)
			} else if p.Mode == Output {
				s.Conductance(n, 0, 1.0/30)
			}
		}
	}
}

func (m *MCU) Commit(s *Stamp) {
	vin := s.V(0, mcuGround)
	if m.Powered && vin < 2.5 {
		m.Reset()
	}
	if !m.Powered && vin >= 2.7 {
		m.Powered, m.boot = true, s.Time
	}
	for i := range m.Inputs.Volts {
		v := s.V(i+1, mcuGround)
		m.Inputs.Volts[i] = v
		if !m.Powered || v <= vin*.3 {
			m.Inputs.High[i] = false
		} else if v >= vin*.7 {
			m.Inputs.High[i] = true
		}
	}
	if m.Powered && m.CPU != nil {
		m.Inputs.Micros = int64((s.Time-m.boot)*1e6 + .5)
		m.CPU.Start(m.Inputs)
	}
}

func (m *MCU) finish() {
	if m.Powered && m.CPU != nil {
		m.Pins = m.CPU.Finish()
		for i, p := range m.Pins {
			if p.PWM != 0 {
				m.Pins[i].High = m.Inputs.Micros%1000*256 < int64(p.PWM)*1000
			}
		}
	}
}

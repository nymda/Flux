// Package firmware runs one sandboxed GopherLua interpreter per powered MCU.
package firmware

import (
	"context"
	"fmt"
	"math"
	"strings"

	"flux/sim"
	lua "github.com/yuin/gopher-lua"
)

const Starter = `function init()
    pinMode(0, OUTPUT)
end

function loop()
    digitalWrite(0, HIGH)
    delay(5)
    digitalWrite(0, LOW)
    delay(5)
end
`

const Instructions = 100
const SourceLimit = 32 * 1024

type Status struct {
	Console, Error string
	Wake           int64
}

// CPU belongs to the electrical worker. Only the private machine and its
// Lua state live on the firmware goroutine. Channels transfer values, never
// references to mutable circuit data.
type CPU struct {
	Source string
	Status
	run     *machine
	waiting bool
	pins    [sim.GPIOCount]sim.GPIO
}

type reply struct {
	Status
	pins [sim.GPIOCount]sim.GPIO
}

type machine struct {
	context.Context
	in   chan sim.Inputs
	out  chan reply
	done chan struct{}
	sim.Inputs
	reply
	left, checks int
	state        *lua.LState
	stopping     bool
}

func (c *CPU) Reset() {
	if c.run != nil {
		close(c.run.in)
		<-c.run.done
	}
	*c = CPU{Source: c.Source}
}

func (c *CPU) Start(in sim.Inputs) {
	if c.Error != "" || in.Micros < c.Wake {
		return
	}
	if c.run == nil {
		c.run = &machine{Context: context.Background(), in: make(chan sim.Inputs), out: make(chan reply), done: make(chan struct{})}
		go c.run.execute(c.Source)
	}
	c.waiting = true
	c.run.in <- in
}

func (c *CPU) Finish() [sim.GPIOCount]sim.GPIO {
	if c.waiting {
		r := <-c.run.out
		c.Status, c.pins, c.waiting = r.Status, r.pins, false
	}
	return c.pins
}

func (m *machine) resume() {
	input, ok := <-m.in
	if !ok {
		m.stopping = true
		panic("MCU stopped")
	}
	m.Inputs, m.left, m.Wake = input, Instructions, 0
}

func (m *machine) suspend(us int64) {
	m.Wake = m.Micros + us
	m.out <- m.reply
	m.resume()
}

// GopherLua 1.1.2 calls Done just before each bytecode instruction.
// Parking here preserves the Lua stack even inside a non-yielding loop.
func (m *machine) Done() <-chan struct{} {
	if m.left == 0 {
		m.suspend(0)
	}
	m.left--
	m.checks++
	if m.checks%2048 == 0 {
		checkMemory(m.state)
	}
	return nil
}

func (m *machine) execute(source string) {
	defer close(m.done)
	defer func() {
		if err := recover(); err != nil && !m.stopping {
			m.Error = short(fmt.Sprint(err), 512)
			if m.Error == "" {
				m.Error = "Lua execution stopped"
			}
			clear(m.pins[:])
			m.out <- m.reply
		}
	}()
	m.resume()
	proto, err := Compile(source)
	if err != nil {
		panic(err)
	}
	l := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 64, RegistrySize: 2048})
	defer l.Close()
	m.state = l
	m.install(l)
	l.SetContext(m)
	call := func(f lua.LValue) {
		if err := l.CallByParam(lua.P{Fn: f, Protect: true, NRet: 0}); err != nil {
			panic(err)
		}
	}
	call(l.NewFunctionFromProto(proto))
	for _, name := range []string{"init", "loop"} {
		if l.GetGlobal(name).Type() != lua.LTFunction {
			panic("Missing function " + name + "()")
		}
	}
	call(l.GetGlobal("init"))
	for {
		start := m.Micros
		call(l.GetGlobal("loop"))
		// Avoid adding a whole step to the last delay in a blink cycle.
		if m.Micros == start {
			m.suspend(0)
		}
	}
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func integer(l *lua.LState, index, limit int) int {
	n := float64(l.CheckNumber(index))
	if n != math.Trunc(n) || n < 0 || n > float64(limit) {
		l.ArgError(index, fmt.Sprintf("expected an integer from 0 to %d", limit))
	}
	return int(n)
}

func (m *machine) install(l *lua.LState) {
	// Copy only explicitly approved functions into a fresh environment.
	lua.OpenBase(l)
	lua.OpenMath(l)
	l.SetTop(0)
	env := l.NewTable()
	for _, name := range strings.Fields("math assert error ipairs pairs next tonumber tostring type select _VERSION") {
		env.RawSetString(name, l.GetGlobal(name))
	}
	l.Replace(lua.GlobalsIndex, env)
	l.Env = env
	for _, name := range []string{"random", "randomseed"} {
		l.SetField(l.GetGlobal("math"), name, lua.LNil)
	}
	for i, name := range []string{"INPUT", "INPUT_PULLUP", "INPUT_PULLDOWN", "OUTPUT", "OPEN_DRAIN", "ANALOG"} {
		l.SetGlobal(name, lua.LNumber(i))
	}
	l.SetGlobal("HIGH", lua.LNumber(1))
	l.SetGlobal("LOW", lua.LNumber(0))
	pin := func() int { return integer(l, 1, sim.GPIOCount-1) }
	reg := func(name string, f func(*lua.LState) int) { l.SetGlobal(name, l.NewFunction(f)) }
	reg("pinMode", func(l *lua.LState) int {
		m.pins[pin()] = sim.GPIO{Mode: sim.PinMode(integer(l, 2, int(sim.Analog)))}
		return 0
	})
	reg("digitalWrite", func(l *lua.LState) int {
		p := &m.pins[pin()]
		if p.Mode != sim.Output && p.Mode != sim.OpenDrain {
			l.RaiseError("set pinMode to OUTPUT or OPEN_DRAIN before writing")
		}
		p.PWM = 0
		if b, ok := l.Get(2).(lua.LBool); ok {
			p.High = bool(b)
		} else {
			p.High = integer(l, 2, 1) == 1
		}
		return 0
	})
	reg("analogWrite", func(l *lua.LState) int {
		i, d := pin(), integer(l, 2, 255)
		p := sim.GPIO{Mode: sim.Output, High: d == 255}
		if d < 255 {
			p.PWM = uint8(d)
		}
		m.pins[i] = p
		return 0
	})
	reg("digitalRead", func(l *lua.LState) int {
		v := lua.LNumber(0)
		if m.High[pin()] {
			v = 1
		}
		l.Push(v)
		return 1
	})
	reg("analogRead", func(l *lua.LState) int { l.Push(lua.LNumber(m.Volts[pin()])); return 1 })
	reg("micros", func(l *lua.LState) int { l.Push(lua.LNumber(m.Micros)); return 1 })
	reg("millis", func(l *lua.LState) int { l.Push(lua.LNumber(m.Micros / 1000)); return 1 })
	for name, scale := range map[string]float64{"delay": 1000, "delayMicroseconds": 1} {
		reg(name, func(l *lua.LState) int {
			us := scale * float64(l.CheckNumber(1))
			if !(us >= 0 && us <= 1e15) {
				l.ArgError(1, "invalid delay")
			}
			m.suspend(int64(math.Ceil(us)))
			return 0
		})
	}
	reg("yield", func(*lua.LState) int { m.suspend(0); return 0 })
	reg("print", func(l *lua.LState) int {
		var line strings.Builder
		for i := 1; i <= l.GetTop() && line.Len() < 256; i++ {
			if i > 1 {
				line.WriteByte(' ')
			}
			v := l.Get(i)
			if v.Type() == lua.LTTable || v.Type() == lua.LTFunction {
				line.WriteString(v.Type().String())
			} else {
				line.WriteString(short(v.String(), 256))
			}
		}
		m.Console += short(strings.ReplaceAll(line.String(), "\r", ""), 256) + "\n"
		for len(m.Console) > 4096 || strings.Count(m.Console, "\n") > 64 {
			_, m.Console, _ = strings.Cut(m.Console, "\n")
		}
		return 0
	})
	reg(concatName, concat)
}

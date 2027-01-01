package firmware

import (
	"strings"
	"testing"

	"flux/sim"
)

func TestBlink(t *testing.T) {
	c := CPU{Source: Starter}
	defer c.Reset()
	for i := range 3200 {
		c.Start(sim.Inputs{Micros: int64(i * 10)})
		p := c.Finish()[0]
		if c.Error != "" || p.Mode != sim.Output || p.High != (i/500%2 == 0) {
			t.Fatal(i, p, c.Error)
		}
	}
}

func TestBoundedPrograms(t *testing.T) {
	for _, tc := range []struct{ source, fail string }{
		{`function init() while true do end end function loop() end`, ""},
		{`function init() end function loop() end`, ""},
		{`function init() error("broken") end function loop() end`, "broken"},
		{`function init() end function loop() local x="x"; while true do x=x..x end end`, "string limit"},
		{`local x={} function init() end function loop() local i=0 while true do i=i+1;x[i]=1 end end`, "memory limit"},
		{`function init() end function loop() print(os.time()) end`, "nil"},
		{`function init() end function loop() digitalWrite(14,1) end`, "0 to 13"},
		{`function init() end function loop() pinMode(0,OUTPUT);digitalWrite(0,1);error("pin") end`, "pin"},
		{`function init( `, "program"},
	} {
		c := CPU{Source: tc.source}
		for i := range 1400 {
			c.Start(sim.Inputs{Micros: int64(i * 10)})
			if p := c.Finish(); p[0].Mode != sim.Input {
				t.Fatal("failed to release output")
			}
		}
		got := c.Error
		c.Reset()
		if (tc.fail == "" && got != "") || !strings.Contains(got, tc.fail) {
			t.Errorf("%s: got %q want %q", tc.source, got, tc.fail)
		}
	}
}

func TestEnvironment(t *testing.T) {
	c := CPU{Source: `function init()
	assert(not os and not io and not debug and not package and not loadstring)
	assert(not load and not loadfile and not require and not dofile and not _G and not getfenv)
	for i=1,100 do print("id="..i, math.floor(3.14)) end
end
function loop() end`}
	defer c.Reset()
	for i := range 100 {
		c.Start(sim.Inputs{Micros: int64(i * 10)})
		c.Finish()
	}
	if c.Error != "" || strings.Count(c.Console, "\n") != 64 || !strings.HasSuffix(c.Console, "id=100 3\n") {
		t.Fatal(c.Status)
	}
}

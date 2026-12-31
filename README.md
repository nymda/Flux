# Flux circuit simulator

Vibe-Coded circuit simulator. Quite feature-rich and very fast.  
More an experiment into agentic programming than anything else.  

Almost everything here was written by GPT 6.3 Astra, in a mix of medium and high effort modes.  
The rest of this read-me is also GPT generated and has not been proofread.  
The program compiles and runs on Windows. It should be cross-platform compatible but this is untested as of yet.  

The code is not remotely human friendly, containing a huge amount of magic numbers and single-letter variable names.  

---

Open **`bin\Flux.exe`** on Windows. The first circuit applies a 50 Hz pulse to an RC network with an LED load. Click **S1** to disconnect the source, then watch the capacitor voltage on channel 2. Click the circuit name and hover over **Examples ->** to open the sideways menu. Press **Run** after choosing an example. **New circuit** starts a blank schematic.

- [**Op-amp gain x2**](bin/opamp.png): Compare the 2 V pulse on CH 1 with the amplified 4 V output on CH 2. V2 and V3 provide +6 V and -6 V. Reduce V2 to 3 V to see the positive peaks clip.
- [**CMOS NAND**](bin/cmos.png): Toggle S1 and S2. The LED turns off when both switches are closed. Compare the 5 V supply with the loaded output voltage and watch the supply current. Double-click the gate to [inspect its four MOSFETs](bin/nand.png).
- [**XOR & LED**](bin/logic.png): The original Ideal XOR lights the LED when exactly one switch is closed.
- [**Sine divider**](bin/divider.png): Run the example and drag RV1's wiper. Compare the 100 Hz input on CH 1 with the loaded wiper voltage on CH 2. Select V1 to change the frequency.
- [**Relay lamps**](bin/relay.png): Run the example and click S1. A 5 V coil switches a separate 12 V lamp circuit. Watch LP1 fade as LP2 warms up. CH 1 shows the coil voltage, CH 2 and CH 3 the lamp voltages. D1 provides a path for coil current when S1 opens.
- [**555 astable**](bin/555.png): CH 1 shows the output driving the LED. CH 2 shows C1 charging and discharging between 1/3 and 2/3 of the supply. Double-click X1 to [inspect the timer](bin/555-internal.png), then open X3 to see the latch.
- [**Nested divider**](bin/chip.png): With S1 closed, the 5 V supply drives a divider at about 2.5 mA. The meter and CH 1 show about 2.5 V. Double-click Divider, then Series, to edit the upper resistor. Change it to 3 kOhm and return to see about 1.25 V.

The [examples folder](examples) holds the editable `.flx` files. Add a file and reopen the menu to see it. Flux looks for `examples` beside the executable, then one directory above it, then in the working directory. A standalone executable includes a copy of the shipped files. Opening a menu example starts a separate document.

The `sim` package uses only the Go standard library. The native desktop editor in `cmd/flux` uses [Ebitengine](https://ebitengine.org/) for windowing, drawing and input. It runs without a browser, web server or JavaScript runtime.

## Editor

- **Place:** Choose a part on the left or press `P` for Power, `G` for Ground or `C` for Capacitor. With nothing selected, press `R` to start placing a resistor. With a selection or placement preview, `R` rotates it. Click the grid to place the part. The [component library](bin/preview.png) shows shortcuts beside the part names.
- **Component groups:** Click a heading to collapse or expand it. The order is Labels & Meters, Basic, Input & Output, Diodes, Transistors, Thyristors, Blocks and Blocks - Ideal. Search includes collapsed groups. Clearing the search restores the previous arrangement. Group settings last for the current session.
- **Mirror:** Press `Y` to reflect across the horizontal axis (top to bottom) or `X` across the vertical axis (left to right). Both work on a selection, a new part or a paste preview. Groups use the active item as the pivot. When a single part flips in place and two pins swap positions, wires stay at those positions.
- **Ground:** Without a Ground or Power symbol, the editor uses the second terminal of the first DC, sine or pulse source as 0 V and identifies it in the status bar. Each disconnected island receives its own local reference. Absolute voltages between unconnected islands have no physical meaning. Open pins stay highlighted and simulation continues. The automatic references leave saved wiring untouched.
- **Power:** Choose Power under Basic for a single terminal at a fixed voltage relative to ground. Set a positive or negative voltage in the inspector. The default is +5 V. Power supplies provide their own ground reference. Click the free end of the stem to connect Power or Ground. Existing ground connections keep their saved positions.
- **Connect:** Click a pin and then an endpoint. Use `W` to start anywhere. Move left or right first for a horizontal first leg, up or down for a vertical one. The first direction locks after three pixels. `R` overrides the bend. The legs are independently editable. Collinear wires merge when they overlap or meet end to end in the same colour. The merged wire keeps the earliest wire's colour and retains scope assignments. Pins and wire endpoints on a wire connect to it. Plain crossings stay separate. Dots mark junctions and amber rings mark open pins.
- **Wire colour:** Select a wire and click a swatch or type `#RRGGBB` in the inspector. The default mint is `#55E6BD`. The colour follows the wire when you copy, bend or save it.
- **Wire animation:** A fine two-tone stripe travels with conventional current. The wire stays the same width. More current moves the stripe faster, on a compressed scale. Contrast increases with absolute voltage relative to ground. A faint stripe keeps current visible on a 0 V return. Pausing freezes the stripes. Currents below 100 pA stay still.
- **Component leads:** Each lead takes its connected wire's colour and continues the moving pattern up to the symbol. At a junction the lead follows its own pin current. If several colours meet at a pin, Flux prefers the wire that extends straight out from the symbol, then the first connected wire in the schematic. Pins touching directly can show flow without a wire.
- **Branches:** The inspector shows current at the wire's start, positive toward its end. At a junction the bands on each side follow the local current. Flux uses device pin currents and Kirchhoff's current law across the whole circuit, including subcircuit pins. Within a loop of ideal wires the current split is indeterminate. These segments stay still and their current reads `-`.
- **[Select several items](bin/selection.png):** Press `V` and drag from empty space in either direction. The rectangle selects parts and wire segments it touches. Shift-drag another rectangle to extend the selection. Shift-click toggles individual items, including switches and buttons, without operating them. Click empty space or press Esc to clear the selection.
- **Edit a group:** Drag a highlighted body or wire to move the group. `R` rotates it by 90 degrees around the active item; `Delete` removes it. Choose a swatch or enter `#RRGGBB` to recolour all selected wires and LEDs together. The inspector shows `Mixed` for different colours and `N/A` when the selection contains no wires or LEDs. Each group edit is one undo action. Esc cancels a drag.
- **Copy and paste:** Select the parts and wires you want, or press `Ctrl+A` for the whole schematic. `Ctrl+C` copies the selection to the Flux clipboard. `Ctrl+V` previews it at the pointer. Move over the canvas, optionally rotate with `R`, then click or press Enter to place it. Esc cancels. Each paste uses new IDs and keeps the copied values, switch positions, colours and relative geometry. One `Ctrl+Z` undoes the whole paste. The clipboard works across circuits in the same running instance of Flux.
- **Move wires:** Drag a wire segment to translate both ends, or select the wire and drag one square handle to reconnect just that end. A wire moved by itself can disconnect from its old pins. When moving a component, attached wire endpoints follow its pins. `R` rotates a selected wire around its start.
- **Edit:** Select a part, click its value, type a number and press Enter. A bare number uses the selected unit. Changing the dropdown keeps the number and changes the physical value: `2.2 uF` becomes `2.2 nF` if you choose `nF`. Explicit suffixes such as `470 Ohm`, `2.2k`, `100n`, `4.7uF` or `50mV` override the dropdown. Drag to move; `Delete` removes the selection. `Ctrl+Z` and `Ctrl+Y` undo and redo schematic changes. Topology edits and ordinary value changes restart the simulation history. Pulse and sine sources and the variable resistor support live edits.
- **Pulse source:** Set amplitude and frequency in the inspector. The default pulse alternates between 5 V and 0 V at 50 Hz with a 50% duty cycle. Frequency edits preserve phase and accept positive values below 50 kHz. Select the pulse source to see `+` and `-` on its pins. The sine source has no polarity labels.
- **[Sine source](bin/sine.png):** Under Basic, choose Sine source. Set peak voltage and frequency in the inspector. Defaults are 5 V peak (10 V peak-to-peak) and 50 Hz, with no DC offset. Frequency edits preserve phase. The 10 us timestep requires a positive frequency below 50 kHz. For a smooth trace, allow at least 20 samples per cycle (5 kHz or lower).
- **Variable resistor:** Choose Variable resistor under Basic or search for `pot`. Set the total resistance between A and B (default 10 kOhm). Drag the slider from A (0%) to B (100%) in 1% steps. The rotating line shows the position of W, initially halfway. The inspector and scope report W relative to ground. The current reading is into A. Each slider drag is one undo action.
- **Light and temperature:** Select a photoresistor or photodiode to adjust illumination from 0 to 100000 lx. The photoresistor gets less resistive in brighter light. Reverse-bias the photodiode to measure photocurrent, or use it as a small photovoltaic source. The NTC thermistor slider covers -50 to 150 C. Slider changes take effect on the next simulation batch and preserve scope history.
- **Thyristors:** Drive the SCR gate positive relative to K. The TRIAC accepts either gate polarity relative to MT1. Use a gate resistor to limit current. Both switches latch while the main current exceeds the holding current. The DIAC triggers at its breakover voltage in either direction.
- **Spark gap:** Drag the live breakdown slider from 1 V to 100 kV, or type an exact positive voltage. Breakdown starts a check of available current. The spark appears only if the conducting path carries at least 1 mA. The arc can persist below the firing voltage until current falls below 1 mA. Use a series resistance to limit discharge current.
- **Transformer:** Set primary and secondary turns separately (1 to 100000 each). The dots at P1 and S1 mark matching polarity. Try a 5 V peak, 50 Hz sine across P1-P2. With 500:250 turns, a differential probe across S1-S2 reads about 2.5 V peak. DC produces a switching transient that decays as flux settles. Saturation can cause high primary current. Absolute turn counts, voltage and frequency all affect saturation.
- **SPDT relay:** Connect the coil to A1 and A2. The moving contact connects COM to NC at rest and COM to NO after pickup. Set the coil's rated DC voltage in the inspector. Select the relay to identify its pins.
- **Lamp:** Set rated voltage and power (default 5 V, 1 W). Current in either direction heats the filament. Cold filaments initially draw more current. The glow builds and fades with temperature.
- **Operate:** Click a switch or hold a push button while running. Shift-drag moves either control. Space runs or pauses; `.` pauses and advances one 10 us step. Reset pauses at zero. While running, the editor targets 600 steps per second, deliberately slower than real time.
- **Diodes:** The bar marks the cathode. Set the forward voltage for rectifier and Schottky diodes or the reverse breakdown voltage for a Zener. Use a series resistor to limit current.
- **LEDs:** Select an LED to see its anode (A) and cathode (K). Click a colour swatch or enter `#RRGGBB` in the inspector. Each LED saves its own colour; older schematics default to amber. The centre's opacity is proportional to forward current: transparent at zero or reverse current, 50% at 5 mA and fully opaque at 10 mA and above. The outline stays visible. The display uses the latest completed current reading. The electrical model can still conduct more than 10 mA; use a series resistor.
- **Amplifiers:** Search `opamp` or `comparator`. Both CMOS blocks need **VDD** (top) and **VSS** (bottom). For a single supply connect VSS to ground. For split supplies connect VSS to the negative rail and ground the midpoint. The upper left input is `+` and the lower left input is `-` before rotation. Use negative feedback for linear amplification. The comparator drives toward VDD when `+` exceeds `-` and toward VSS when `+` is lower. The inspector shows the rail voltages, output voltage, current into the output and total absorbed power.
- **Logic:** Blocks contains the real op-amp, comparator and CMOS gates. Blocks - Ideal contains the ideal op-amp and ideal gates. Both sets include the buffer, NOT, AND, NAND, OR, NOR, XOR and XNOR. Search `logic` for both sets or `CMOS` for the transistor circuits.
- **ICs - 555 timer:** The eight pins follow DIP numbering viewed from above. Connect 1 GND and 8 VCC. Tie 4 /RST to VCC for normal operation. Pull it low to force 3 OUT low and turn on the 7 DIS discharge transistor. Otherwise, taking 2 TRIG below half the voltage on 5 CTRL sets the output high. With TRIG released, raising 6 THR above CTRL clears it. CTRL defaults to 2/3 VCC. All references are relative to pin 1.
- **555 timing:** For a one-shot, connect THR and DIS to an RC junction, with R to VCC and C to ground. Pulse TRIG low briefly. The high interval is approximately `ln(3)*R*C`. For repeated pulses, use the astable example: R1 from VCC to DIS, R2 from DIS to TRIG and THR, C1 from TRIG and THR to ground. High and low intervals are approximately `ln(2)*(R1+R2)*C1` and `ln(2)*R2*C1`. Use intervals much longer than the 10 us simulation step. The CMOS latch uses one step of feedback delay.
- **Measure:** Select a component and click **CH 1** through **CH 8** to assign or remove a voltage trace. Trace colours match the LED swatches. Drag the scope's top edge to resize it. Click the far-right `-` to hide the plot and `+` to restore the previous height. Recording continues while hidden. A wire, wiper or amplifier output shows its voltage relative to ground. The transformer, relay, SCR and TRIAC show P1-P2, A1-A2, A-K and MT2-MT1 respectively. Other parts show the first pin relative to the last pin. Current is positive into pin 0. Power includes every pin.
- **[Locate a trace](bin/scope-locate.png):** Hover over an assigned channel in the scope header to highlight its component or wire on the current sheet in the trace colour. Move away to clear the highlight. Your selection stays unchanged.
- **[Scope cursor](bin/scope-measure.png):** Hover over the recorded waveform to see each channel's voltage in the colour-coded legend. The line snaps to the nearest sample. The time below it is relative to the newest sample at the right edge. Move off the plot to restore the signal names.
- **Scope measurements:** Click **Measure** below the schematic. Click the channel button to cycle through assigned traces. Click **Voltage** to switch from minimum, maximum, peak-to-peak and RMS (including DC) to **Timing**. Timing reports frequency, duty cycle, high time and low time for the last complete cycle, using crossings halfway between the visible minimum and maximum. Increase time per division if the view contains too few edges. Click **Measure** again to close.
- **[Single-shot trigger](bin/scope-trigger.png):** Click **Trigger**, select the channel, cycle through Rising, Falling or Either, and enter the level in volts (e.g. `2.5` or `-50mV`). **Arm + run** starts or continues simulation. The entire circuit pauses at the first matching crossing, even with the scope hidden. The last sample is the first one at or beyond the level. Use **Run** to continue freely or **Arm + run** to catch the next crossing. **Disarm** cancels the trigger and leaves the simulation running. Changing trigger settings, changing trace assignments, switching sheets or rebuilding the circuit clears the trigger.
- **Time per division:** Use `-` and `+` beside the scale to choose from 10 us/div to 100 ms/div. Click the scale itself to restore 5 ms/div (50 ms across ten divisions). The newest sample stays at the right. Expanding the window keeps the available history and leaves space for new samples. The setting is saved in the `.flx` file. Older circuits open at 5 ms/div.
- **Navigate:** `V` selects, Esc cancels, the mouse wheel zooms down to 10%, middle drag pans and `F` restores the original view. The editor hides grid dots, junction markers and part labels at 33% zoom or below.
- **Save and open:** `Ctrl+S` opens the Windows Save As dialog. Choose a folder and filename; Flux adds `.flx` and asks before replacing an existing file. `Ctrl+O` opens a circuit. The folder and disk buttons offer the same actions. A `.flx` file stores a versioned JSON schematic including selected units, explicit junctions and eight scope assignments. Older two-channel files and bent wires load automatically. Simulation history and the clipboard are transient. Save before changing examples or closing.
- **Older circuits:** Choose **Import previous save** from the circuit menu to open `%APPDATA%\FluxCircuit\circuit.json`, or choose the legacy JSON filter in Open. Save a new `.flx` copy to keep the original. Real op-amps in old schematics now require wiring both supply pins; the old fixed swing setting is ignored.

## CMOS and ideal gates

- **CMOS:** Connect VDD (top) to +5 V and VSS (bottom) to ground for a typical circuit. Drive A and, where present, B on the left. Y is the output on the right. Use a pull-up or pull-down resistor with a switch so the input always has a defined voltage. The MOSFETs draw current from the connected rails, and a load changes the output voltage.
- **Gate symbols:** CMOS gates share the ideal gates' outlines and signal pin positions, with additional `+ VDD` and `- VSS` terminals. Recognized gates from older files use longer leads to preserve their wiring. CMOS blocks have fixed pin counts. You can still edit the circuitry inside and change pin counts on your own subcircuits.
- **CMOS amplifiers:** Double-click an op-amp or comparator to inspect the output stage. Double-click either input pair to see the differential transistors, current mirrors and bias resistor. Both designs use 22 MOSFETs and a push-pull output. The op-amp adds a 2.2 nF Miller compensation capacitor. The comparator omits it for faster switching. These are generic circuits. Gain, swing, response time and supply current depend on bias, supply voltage and load. Both output devices can conduct near mid-supply, drawing substantial current.
- **Inspect a gate:** Double-click to enter the subcircuit. The internal scope starts with Y on CH 1, A on CH 2 and B on CH 3 when present. Select a transistor to inspect its current or edit its threshold. Each placement and pasted copy can be edited independently. Inside a [CMOS XOR](bin/xor-internal.png), double-click any NAND to inspect its transistors.
- **Construction:** The NOT gate uses one PMOS and one NMOS. The buffer uses two inverters. NAND and NOR use complementary series and parallel networks. AND and OR add an output inverter. XOR uses four nested NANDs and XNOR uses four nested NORs. These circuits inherit the existing 1.5 V default transistor threshold and generic MOSFET model, which omits parasitic capacitances and device-specific timing.
- **Ideal:** Existing saved gates keep their original wiring and behavior. The inspector sets the high level (default 5 V). The switching threshold is half this level. The output uses a 25 Ohm driver with an internal ground reference.

## Labels and meters

The **Labels & Meters** palette contains four objects. The text scales with the grid and follows the editor's 33% zoom visibility rule. Rotate or mirror the instruments to reposition their pins.

- **Label:** Place a note anywhere. Double-click it or use the inspector to edit the text. Labels have no pins and cannot join wires.
- **Voltmeter:** Connect `+` to the signal and `-` to your chosen reference. The display shows the instantaneous difference `V(+) - V(-)`. Wire it in parallel with the part you want to measure. The input resistance is 10 MOhm.
- **Ammeter:** Connect both pins in series with the branch you want to measure. Current entering `+` reads positive. Current entering `-` reads negative. The meter has a 10 mOhm shunt, so it introduces a small voltage drop. The inspector shows this drop, current and power. Connecting the meter directly across a supply creates a near short circuit.
- **Insert into a wire:** Choose Ammeter and align both pins on one straight wire, away from taps. Press `R` for a vertical wire. Clicking opens a gap for the meter and keeps the wire colour. `Ctrl+Z` restores the original wire. Older files keep their one-pin node meters to preserve wiring. Replace those with new ammeters to read individual branches.
- **Scope probe:** Plots `V(+) - V(-)` with a 1 MOhm input. Each probe has its own reference. The probe uses the first free channel and shows its number and colour on the board. Select the probe and click a channel in the inspector to change it. Clicking its current channel disconnects the trace. `CH -` means no assignment. When all channels are occupied, new probes start unassigned. Direct component and wire assignments are still supported.
- **Floating measurements:** Neither instrument grounds its reference pin. For example, connect the pins across a resistor in a floating AC circuit. Swapping them reverses the sign. For a ground-referenced measurement, connect `-` to Ground. Both instruments draw a small current between their pins, which can affect high-resistance circuits. Older files retain their original single-pin, ground-referenced instruments.

## Subcircuits

1. Choose **Subcircuit** under Basic and place the square chip. Set its name and optional label in the inspector.
2. Use `-` and `+` for each side to set 0 to 12 pins. The default is two pins on each of the left and right sides. The controls follow the visible sides after rotation or mirroring. Set the counts before wiring when possible: resizing can move terminals. Removing a pin leaves its wiring on the board.
3. Use `<` and `>` to select a pin and enter a label. The selected pin name is highlighted on the chip. An empty label restores its original identifier (for example, `L1`).
4. Double-click the chip or choose **Edit subcircuit**. [Inside the chip](bin/inside.png), wire components to the matching named terminals. These terminals can be moved, rotated or relabelled. Add and remove them using the parent chip's pin counts. Place another subcircuit here to nest it.
5. Click **< Back** to return one level, or press Backspace with no selection. The whole circuit continues running across views. Each sheet has its own scope channels and timebase. Changing sheets starts a fresh trace. Editing the wiring or ordinary component values restarts the whole simulation.

Chips share ground and simulation time. Internal part IDs and grid coordinates are local to each instance. `Ctrl+C` and `Ctrl+V` copy a chip with independent contents, including nested chips. Undo works on the current sheet; after returning, its edits can be undone together from the parent. Saving from any level writes the entire document, including all embedded chip definitions. The editor allows 32 nested levels and 5,000 parts across the document.

## Performance and timing

The desktop runs the solver on a dedicated Go worker within the same process. The UI collects completed batches without waiting and draws from saved measurements. It requests ten `Step()` calls per input tick and allows up to 30 steps in one batch to catch up. If the solver falls behind, simulated time progresses more slowly. Each step still covers 10 us. A pause allows the current batch to finish. Replacing or resetting the circuit discards outstanding results from the old circuit.

The UI handles input at up to 60 Hz. Changing instruments normally refresh at 30 Hz; when only the clock changes it refreshes at 10 Hz. Paused, unchanged frames reuse the previous image. The scope starts with 5,000 samples per channel and expands on demand to 100,000. It records every step. For dense traces, the renderer keeps the minimum and maximum within each group of samples that fits in one pixel. It merges straight runs within 0.12 vertical pixels. A GPU shader draws antialiased lines, circles and rounded boxes.

## Build and test

See the [electrical audit](ELECTRICAL_AUDIT.md) for model checks, fixes and limitations.

From `Work`, with Go 1.25 or later:

```powershell
# For a standard Windows install if go.exe is missing from PATH:
$env:Path = "C:\Program Files\Go\bin;$env:Path"

go test ./...
go vet ./...
go run ./cmd/flux
go build -trimpath -ldflags="-H=windowsgui -s -w" -o bin/Flux.exe ./cmd/flux
```

`go test ./sim` runs the library tests independently. They include analytical RC, RL and LC responses, both transistor polarities, a CMOS inverter, op-amp feedback and slew, comparator thresholds, gate truth tables, current and power balance, and failed-step recovery. `cmd/flux` tests cover example circuits, schematic serialization, placement, selection rectangles, wire handles, group editing and undo. To render the screenshots in `bin`, run `$env:FLUX_PREVIEW='1'` followed by `go test -count=1 ./cmd/flux` in a graphical session.

`TestCapOscillator` replays two button cycles from a fixed copy of the MOSFET oscillator in `cmd/flux/testdata`. Four fuzz targets vary component values, switch timing, timestep, part order and return paths. They check the RLC response against independent equations, current balance through actual loads, and absolute voltage with weak ground connections. Run each target separately:

```powershell
foreach ($case in 'Open','Loaded','WeakReturn','MOSReturn') {
    go test ./sim -run '^$' -fuzz "^Fuzz${case}Oscillator$" -fuzztime=15s
}
```

The desktop test checks three LED opacities and compares partial redraws with fresh renders at two window sizes. Worker tests compare scope samples with sequential steps and replace a circuit during a deliberately blocked solve. To exercise native Save As, Open and cancellation using a temporary circuit, set `$env:FLUX_DIALOG_TEST='1'` and run `go test -count=1 -run '^TestNativeDialogs$' ./cmd/flux` separately on Windows, then remove the variable. To measure performance in PowerShell, run the meter separately from the preview:

```powershell
Remove-Item Env:FLUX_PREVIEW -ErrorAction SilentlyContinue
go test ./cmd/flux -run '^$' -bench ExampleStep -benchmem
$env:FLUX_METER = 'running'  # or 'paused' or 'dc'
go test -count=1 -v -run '^TestDesktopMeter$' ./cmd/flux
Remove-Item Env:FLUX_METER
```

The meter opens a 1360x840 window, warms up for 30 frames and reports five seconds of frames, redraws, steps and Go memory statistics. Windows working set and process CPU time are separate OS measurements. For race testing with MinGW on Windows, use `go test -race -ldflags '-linkmode=external' ./...`.

## Using the library

Part IDs must be unique. Node names are arbitrary nonempty strings; `"0"` (`sim.Ground`) is the reference. Connect components by reusing a node name or by adding `sim.NewWire` between two names. All parameters use SI units.

```go
package main

import (
    "fmt"
    "log"

    "flux/sim"
)

func main() {
    supply := sim.NewVoltageSource("V1", "in", sim.Ground, 5)
    c, err := sim.New(1e-6, supply,
        sim.NewResistor("R1", "in", "out", 1000),
        sim.NewCapacitor("C1", "out", sim.Ground, 1e-6),
    )
    if err != nil { log.Fatal(err) }
    for range 1000 {
        if err := c.Step(); err != nil { log.Fatal(err) }
    }
    v, _ := c.Voltage("out")
    i, _ := c.Current("R1", 0)
    fmt.Printf("%.3f ms: %.4f V, %.4f mA\n", c.Time()*1e3, v, i*1e3)
}
```

This gives about **3.16 V** after one time constant. `Voltage`, `PinVoltage`, `Current` and `Power` return a value and a validity flag. Ideal wire currents are unavailable because wire contraction removes their individual branches. To measure a branch current, place a zero-volt source in series.

Each `Step` advances the whole circuit by `DT()` seconds. A failed step leaves time, committed device state, and readings unchanged. Errors include `ErrSingular` (check ideal voltage loops and ideal amplifier feedback), `ErrConvergence` and `ErrNonFinite`. `Reset()` restores zero energy and time while keeping input settings. Change `Volts`, `Closed`, or `Pressed` between calls. `VoltageSource.Waveform` optionally supplies a pure function of simulated time in seconds. Use one goroutine per circuit and separate stateful model instances for independent runs. Rebuild for topology changes.

### Models and accuracy

`sim/circuit.go` contracts wires and assigns modified nodal analysis equations. Circuits made entirely of built-in linear devices need one matrix solve per step. Nonlinear devices and custom components use damped Newton iteration. Both paths compute pin currents at the final solution before committing state. `sim/solve.go` uses dense Gaussian elimination with partial pivoting. This targets small circuits. It has quadratic matrix storage and cubic worst-case solve time.

`sim/topology.go` finds independent islands and passive branches with no return path. These branches carry zero current and, with zero initial energy, drop zero volts. The MOSFET gate is insulated. If the drain-source path has no return, the channel, body diode and leakage together require zero drain-source voltage. A second return path, even a very high resistance, keeps the full transistor equations active.

When elimination loses significant digits or Newton updates stall, Flux can reassemble and solve the equations with two `float64` values per coefficient. This preserves small leakage currents alongside much larger conductances. The extra matrix is allocated on demand and reused. Difficult nonlinear steps can also retry with damping and temporary conductance to ground. The final solve removes the temporary conductance before advancing time.

`sim.New` uses backward Euler. `sim.NewWithMethod(dt, sim.BDF2, parts...)` uses a backward Euler startup followed by second-order backward differentiation, useful for reducing numerical damping in resonant circuits. Both use fixed steps. Start with a step much shorter than the fastest time constant and compare with a second run at half that step. There is no automatic DC operating-point solve or adaptive error control.

| Device | Pin order | Model |
| --- | --- | --- |
| Resistor, capacitor, inductor | a, b | Ideal R, C, L; initially zero voltage on C and zero current in L |
| Wire | a, b | Exact node alias |
| Voltage source | positive, negative | Ideal DC or time-dependent voltage |
| `NewSineSource(id, plus, minus, peakVolts, hertz)` | positive, negative | Zero-offset sinusoid. Set `Hertz` and `PeakVolts` between steps. Reset starts at phase zero. |
| `NewPulseSource(id, plus, minus, highVolts, hertz)` | positive, negative | 50% duty cycle, high for the first half and zero for the second. Set `Hertz` and `HighVolts` between steps. |
| `NewPotentiometer(id, a, wiper, b, ohms, position)` | A, W, B | Linear taper. `Position` ranges from 0 to 1. `Ohms` sets the track resistance. `ContactOhms` defaults to 0.01 Ohm between the tap and W, including at the stops. |
| Switch, button | a, b | 10 mOhm closed, 1 TOhm open by default |
| `NewPhotoresistor(id, a, b, ohmsAt10Lux, lux)` | a, b | Inverse power law with exponent 0.75, capped at the resistance at 0.01 lx. |
| `NewPhotodiode(id, a, k, ampsAt1000Lux, lux)` | A, K | Silicon junction with a parallel light-dependent current from K to A. Editor default 50 uA at 1000 lx. |
| `NewThermistor(id, a, b, ohmsAt25C, celsius)` | a, b | NTC beta law, 3950 K default. Externally set temperature, no self-heating. |
| `NewThyristor(id, a, k, g, triggerAmps)` | A, K, G | Positive gate, 5 mA holding current. On-state drop 0.85 V plus 0.2 Ohm. |
| `NewTRIAC(id, mt2, mt1, g, triggerAmps)` | MT2, MT1, G | Bidirectional gate and main path, 10 mA holding current. On-state drop 1 V plus 0.25 Ohm. |
| `NewDIAC(id, a, b, volts)` | a, b | Symmetric breakover, 2 mA holding current, 5 Ohm dynamic resistance. |
| `NewSparkGap(id, a, b, volts)` | a, b | 10 POhm off resistance. Symmetric firing, 1 mA holding current, 1 Ohm arc resistance plus the lesser of 15 V and 15% of breakdown. |
| `NewTransformer(id, p1, p2, s1, s2, primaryTurns, secondaryTurns)` | P1, P2, S1, S2 | Shared flux with a 0.14 mWb saturation knee. Core inductance factor 25 uH/turn^2 below the knee, 3 nH/turn^2 beyond. Each winding adds 5 nH/turn^2 leakage and 2 mOhm per turn. |
| `NewRelay(id, a1, a2, common, nc, no, ratedVolts)` | A1, A2, COM, NC, NO | 0.25 W coil, 1 ms electrical time constant. Pickup above 70% rated current for 5 ms; release below 30% for 2 ms. Contacts switch between 50 mOhm and 1 TOhm without bounce. |
| `NewLamp(id, a, b, volts, watts)` | a, b | Cold resistance 1/12 of rated hot resistance. Thermal inertia with conductive and radiative losses. Brightness saturates at rated temperature. No burnout. |
| Rectifier (`NewRectifier`) | anode, cathode | Silicon junction, 0.7 V at 10 mA in the editor |
| Schottky (`NewSchottky`) | anode, cathode | Lower forward drop and higher reverse leakage, 0.3 V at 10 mA in the editor |
| Zener (`NewZener`) | anode, cathode | Silicon forward junction with a reverse breakdown knee, 5.1 V at 5 mA in the editor |
| LED (`NewLED`) | anode, cathode | Shockley junction calibrated at the specified forward voltage and 10 mA by default |
| NPN, PNP | collector, base, emitter | Ebers-Moll, adjustable transport saturation current and forward/reverse gains |
| NMOS, PMOS | drain, gate, source | Enhancement square law, channel-length modulation, bulk tied to source, body diode |
| Ideal op-amp | output, +, -, ground | Infinite gain and input impedance, zero output impedance, unlimited swing; enforces equal input voltages |
| Real op-amp | output, +, -, VS+, VS- | Gain 100,000, 1 MHz gain-bandwidth product, 0.5 V/us slew rate, 2 MOhm differential input and 50 Ohm output |
| Comparator | output, +, -, ground | Push-pull 0/5 V output through 25 Ohm, optional hysteresis |
| Ideal logic gates | output, A, optional B, ground | Combinational 0/5 V outputs through 25 Ohm, switching at 2.5 V by default |

The SCR, TRIAC, DIAC and spark gap test switching conditions within the proposed step. The solver recalculates currents with the new path before committing the step. A maintained gate can build current through an inductor before the SCR or TRIAC reaches holding current. Choose a timestep shorter than the shortest trigger pulse. The illumination models assume a fixed light spectrum.

Use `sim.NewIdealOpAmp(id, plus, minus, out)`, `sim.NewOpAmp(id, plus, minus, out, vPos, vNeg)` or `sim.NewComparator(id, plus, minus, out)`. Existing files keep their standalone op-amp and comparator models for compatibility. New CMOS placements use the transistor circuits in `cmd/flux/amplifier.go`. The ideal driver idles for open or shorted inputs. Driven inputs require feedback that can equalise their voltages. Contradictory ideal constraints can be singular.

The real op-amp uses backward Euler for the dominant pole, with drive relative to the supply midpoint. The live rail voltages limit the drive before the 50 Ohm output resistance. Sourcing current comes from VS+ and sinking current returns to VS-. A 24 kOhm load between the rails approximates standby current. Each input has a 2 GOhm leakage path to each rail. At 1 V of supply span or less, including reversed rails, the driver turns off. Its conductance ramps up between 1 V and 1.2 V so a weak supply can settle under load. This generic model omits common-mode limits, short-circuit protection, reverse-polarity damage and overload recovery. Use a smaller library timestep to resolve fast signals.

For ideal gates, use `sim.NewLogicGate("U1", sim.XOR, "out", "a", "b")` or `sim.NewLogicGate("U2", sim.NOT, "out", "in")`. The other kinds are `sim.Buffer`, `sim.AND`, `sim.NAND`, `sim.OR`, `sim.NOR` and `sim.XNOR`. Gate inputs at or above threshold count as high. Comparator inputs at equality give a low output by default; set `Comparator.Hysteresis` to a positive width in volts to retain the previous level inside the band. Drivers normally settle within one step. If zero-delay feedback keeps toggling, the affected drivers retry using the previous step's inputs. The resulting delay is one timestep, so oscillation frequency can depend on `DT()`.

The ideal op-amp, ideal gates and comparator retain an internal ground reference. Ideal gate and comparator inputs have a 1 GOhm path to ground. An unconnected ideal gate input therefore settles low. The real op-amp power reading includes both external supply pins. The CMOS schematics in `cmd/flux/cmos.go` compile to ordinary NMOS, PMOS and wire models.

`LED.Brightness(amps)` returns a relative light output from 0 to 1 using `ReferenceAmps` as full scale. The linear approximation represents emitted light; it does not model human visual perception or individual LED efficiency curves.

All four diode constructors take `(id, anode, cathode, volts)`. Supply a positive reverse breakdown magnitude for the Zener and a positive forward voltage for the others. The semiconductor models use a fixed 300 K thermal voltage, with a linear extension of the exponential at extreme bias. MOS channels and diodes include a 1 pS leakage conductance. Only the Zener models reverse breakdown. These generic models omit parasitic capacitances, reverse recovery, self-heating and device-specific fitting. Accuracy depends on the model and step size. No datasheet library or microcontroller runtime is included.

### Adding components

Embed `sim.Base` in a type in its own file, populate `ID`, `Nodes` and any extra `Branches`, and implement `Stamp(*sim.Stamp)`. Override `Validate()` to reject invalid parameters. Pin and branch indices are local and zero-based. For example, an independent current source can live in another Go package:

```go
type Bias struct {
    sim.Base
    Amps float64
}

func (b *Bias) Stamp(s *sim.Stamp) {
    s.Current(0, 1, b.Amps)
}
```

The solver can call `Stamp` repeatedly for the same proposed time. Use `V`, `OldV`, `Branch`, `OldBranch` and the derivative helpers to read the trial solution and accepted history. Add equations with `Current`, `Conductance`, `Transconductance` or `Series`. For private state implement `sim.Stateful`: `Commit` runs once on success, `Reset` initializes the device. A future interpreted controller could sample pins and advance its program in `Commit`, then drive the next step from cached outputs. No interpreter should execute inside Newton iteration.

To expose a new part in the editor, register its settings, pin geometry and model construction in `cmd/flux/board.go`, add its palette entry in `panels.go` and draw its symbol in `schematic.go`. Other frontends can import `flux/sim` without these files.

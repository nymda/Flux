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
- [**Nested divider**](bin/chip.png): With S1 closed, the 5 V supply drives a divider at about 2.5 mA. The meter and CH 1 show about 2.5 V. Double-click Divider, then Series, to edit the upper resistor. Change it to 3 kOhm and return to see about 1.25 V.

The [examples folder](examples) holds the editable `.flx` files. Add a file and reopen the menu to see it. Flux looks for `examples` beside the executable, then one directory above it, then in the working directory. A standalone executable includes a copy of the shipped files. Opening a menu example starts a separate document.

The `sim` package uses only the Go standard library. The native desktop editor in `cmd/flux` uses [Ebitengine](https://ebitengine.org/) for windowing, drawing and input. It runs without a browser, web server or JavaScript runtime.

## Editor

- **Place:** Choose a part on the left or press `P` for Power, `G` for Ground or `C` for Capacitor. With nothing selected, press `R` to start placing a resistor. With a selection or placement preview, `R` rotates it. Click the grid to place the part. The [component library](bin/preview.png) shows shortcuts beside the part names.
- **Component groups:** Click a heading to collapse or expand it. The order is Labels & Meters, Basic, Input & Output, Diodes, Transistors, Blocks and Blocks - Ideal. Search includes collapsed groups. Clearing the search restores the previous arrangement. Group settings last for the current session.
- **Mirror:** Press `Y` to reflect across the horizontal axis (top to bottom) or `X` across the vertical axis (left to right). Both work on a selection, a new part or a paste preview. Groups use the active item as the pivot. When a single part flips in place and two pins swap positions, wires stay at those positions.
- **Ground:** Without a Ground or Power symbol, the editor uses the negative terminal of the first DC, sine or pulse source as 0 V and identifies it in the status bar. Each disconnected island receives its own local reference. Absolute voltages between unconnected islands have no physical meaning. Open pins stay highlighted and simulation continues. The automatic references leave saved wiring untouched.
- **Power:** Choose Power under Basic for a single terminal at a fixed voltage relative to ground. Set a positive or negative voltage in the inspector. The default is +5 V. Power supplies provide their own ground reference. Click the free end of the stem to connect Power or Ground. Existing ground connections keep their saved positions.
- **Connect:** Click a pin and then an endpoint. Use `W` to start anywhere. Move left or right first for a horizontal first leg, up or down for a vertical one. The first direction locks after three pixels. `R` overrides the bend. The legs are independently editable. Touching or overlapping wires on the same line merge, retaining scope assignments. Pins and wire endpoints on a wire connect to it. Plain crossings stay separate. Dots mark junctions and amber rings mark open pins.
- **[Select several items](bin/selection.png):** Press `V` and drag from empty space in either direction. The rectangle selects parts and wire segments it touches. Shift-drag another rectangle to extend the selection. Shift-click toggles individual items, including switches and buttons, without operating them. Click empty space or press Esc to clear the selection.
- **Edit a group:** Drag a highlighted body or wire to move the group. `R` rotates it by 90 degrees around the active item; `Delete` removes it. Each group edit is one undo action. Esc cancels a drag.
- **Copy and paste:** Select the parts and wires you want, or press `Ctrl+A` for the whole schematic. `Ctrl+C` copies the selection to the Flux clipboard. `Ctrl+V` previews it at the pointer. Move over the canvas, optionally rotate with `R`, then click or press Enter to place it. Esc cancels. Each paste uses new IDs and keeps the copied values, switch positions, colours and relative geometry. One `Ctrl+Z` undoes the whole paste. The clipboard works across circuits in the same running instance of Flux.
- **Move wires:** Drag a wire segment to translate both ends, or select the wire and drag one square handle to reconnect just that end. A wire moved by itself can disconnect from its old pins. When moving a component, attached wire endpoints follow its pins. `R` rotates a selected wire around its start.
- **Edit:** Select a part, click its value, type a number and press Enter. A bare number uses the selected unit. Changing the dropdown keeps the number and changes the physical value: `2.2 uF` becomes `2.2 nF` if you choose `nF`. Explicit suffixes such as `470 Ohm`, `2.2k`, `100n`, `4.7uF` or `50mV` override the dropdown. Drag to move; `Delete` removes the selection. `Ctrl+Z` and `Ctrl+Y` undo and redo schematic changes. Topology edits and ordinary value changes restart the simulation history. The sine source and variable resistor support live edits.
- **[Sine source](bin/sine.png):** Under Basic, choose Sine source. Set peak voltage and frequency in the inspector. Defaults are 5 V peak (10 V peak-to-peak) and 50 Hz, with no DC offset. Frequency edits preserve phase. The 10 us timestep requires a positive frequency below 50 kHz. For a smooth trace, allow at least 20 samples per cycle (5 kHz or lower).
- **Variable resistor:** Choose Variable resistor under Basic or search for `pot`. Set the total resistance between A and B (default 10 kOhm). Drag the slider from A (0%) to B (100%) in 1% steps. The rotating line shows the position of W, initially halfway. The inspector and scope report W relative to ground. The current reading is into A. Each slider drag is one undo action.
- **Operate:** Click a switch or hold a push button while running. Shift-drag moves either control. Space runs or pauses; `.` pauses and advances one 10 us step. Reset pauses at zero. While running, the editor targets 600 steps per second, deliberately slower than real time.
- **Diodes:** The bar marks the cathode. Set the forward voltage for rectifier and Schottky diodes or the reverse breakdown voltage for a Zener. Use a series resistor to limit current.
- **LEDs:** Select an LED to see its anode (A) and cathode (K). Click a colour swatch or enter `#RRGGBB` in the inspector. Each LED saves its own colour; older schematics default to amber. The centre's opacity is proportional to forward current: transparent at zero or reverse current, 50% at 5 mA and fully opaque at 10 mA and above. The outline stays visible. The display uses the latest completed current reading. The electrical model can still conduct more than 10 mA; use a series resistor.
- **Amplifiers:** Search `opamp` or `comparator`. The upper left input is `+` and the lower left input is `-` before rotation. Connect negative feedback for the ideal model. For the real model, wire **VS+** (top) and **VS-** (bottom) to your supplies. For a single supply, connect VS- to ground. For split supplies, connect VS- to the negative rail and ground the midpoint. The inspector shows both rail voltages while running. The comparator drives high when `+` exceeds `-`.
- **Logic:** Blocks contains the real op-amp, comparator and CMOS gates. Blocks - Ideal contains the ideal op-amp and ideal gates. Both sets include the buffer, NOT, AND, NAND, OR, NOR, XOR and XNOR. Search `logic` for both sets or `CMOS` for the transistor circuits.
- **Measure:** Select a component and click **CH 1** through **CH 8** to assign or remove a voltage trace. Trace colours match the LED swatches. Drag the scope's top edge to resize it. Click the far-right `-` to hide the plot and `+` to restore the previous height. Recording continues while hidden. A wire, wiper or amplifier output shows its voltage relative to ground. Other parts show the first pin relative to the last pin. Current is positive into pin 0. Power includes every pin.
- **Time per division:** Use `-` and `+` beside the scale to choose from 10 us/div to 100 ms/div. Click the scale itself to restore 5 ms/div (50 ms across ten divisions). The newest sample stays at the right. Expanding the window keeps the available history and leaves space for new samples. The setting is saved in the `.flx` file. Older circuits open at 5 ms/div.
- **Navigate:** `V` selects, Esc cancels, the mouse wheel zooms down to 10%, middle drag pans and `F` restores the original view. The editor hides grid dots, junction markers and part labels at 33% zoom or below.
- **Save and open:** `Ctrl+S` opens the Windows Save As dialog. Choose a folder and filename; Flux adds `.flx` and asks before replacing an existing file. `Ctrl+O` opens a circuit. The folder and disk buttons offer the same actions. A `.flx` file stores a versioned JSON schematic including selected units, explicit junctions and eight scope assignments. Older two-channel files and bent wires load automatically. Simulation history and the clipboard are transient. Save before changing examples or closing.
- **Older circuits:** Choose **Import previous save** from the circuit menu to open `%APPDATA%\FluxCircuit\circuit.json`, or choose the legacy JSON filter in Open. Save a new `.flx` copy to keep the original. Real op-amps in old schematics now require wiring both supply pins; the old fixed swing setting is ignored.

## CMOS and ideal gates

- **CMOS:** Connect VDD (top) to +5 V and VSS (bottom) to ground for a typical circuit. Drive A and, where present, B on the left. Y is the output on the right. Use a pull-up or pull-down resistor with a switch so the input always has a defined voltage. The MOSFETs draw current from the connected rails, and a load changes the output voltage.
- **Gate symbols:** CMOS gates share the ideal gates' outlines and signal pin positions, with additional `+ VDD` and `- VSS` terminals. Recognized gates from older files use longer leads to preserve their wiring. User-created subcircuits and gates with custom pin counts use square chip outlines.
- **Inspect a gate:** Double-click to enter the subcircuit. The internal scope starts with Y on CH 1, A on CH 2 and B on CH 3 when present. Select a transistor to inspect its current or edit its threshold. Each placement and pasted copy can be edited independently. Inside a [CMOS XOR](bin/xor-internal.png), double-click any NAND to inspect its transistors.
- **Construction:** The NOT gate uses one PMOS and one NMOS. The buffer uses two inverters. NAND and NOR use complementary series and parallel networks. AND and OR add an output inverter. XOR uses four nested NANDs and XNOR uses four nested NORs. These circuits inherit the existing 1.5 V default transistor threshold and generic MOSFET model, which omits parasitic capacitances and device-specific timing.
- **Ideal:** Existing saved gates keep their original wiring and behavior. The inspector sets the high level (default 5 V). The switching threshold is half this level. The output uses a 25 Ohm driver with an internal ground reference.

## Labels and meters

The **Labels & Meters** palette contains four objects. The text scales with the grid and follows the editor's 33% zoom visibility rule. The instruments use a single pin and draw no current. Rotate or mirror them to put the connector on another side.

- **Label:** Place a note anywhere. Double-click it or use the inspector to edit the text. Labels have no pins and cannot join wires.
- **Voltmeter:** Displays the connected node's voltage relative to ground.
- **Ammeter:** Displays the magnitude of total current flowing through the connected node. A node can have several branches. If 6 mA enters a junction and splits into 2 mA and 4 mA, the meter shows 6 mA anywhere on that net. All connected ground symbols belong to one net. To see a single branch's signed current, select the component in that branch and read its inspector.
- **Scope probe:** Uses the first free channel and shows its number and colour on the board. Select the probe and click a channel in the inspector to change it. Clicking its current channel disconnects the trace. `CH -` means no assignment. When all channels are occupied, new probes start unassigned. Direct component and wire assignments are still supported.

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
| `NewPotentiometer(id, a, wiper, b, ohms, position)` | A, W, B | Linear taper. `Position` ranges from 0 to 1. `Ohms` sets the track resistance. `ContactOhms` defaults to 0.01 Ohm between the tap and W, including at the stops. |
| Switch, button | a, b | 10 mOhm closed, 1 TOhm open by default |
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

Use `sim.NewIdealOpAmp(id, plus, minus, out)`, `sim.NewOpAmp(id, plus, minus, out, vPos, vNeg)` or `sim.NewComparator(id, plus, minus, out)`. The ideal driver idles for open or shorted inputs. Driven inputs require feedback that can equalise their voltages. Contradictory ideal constraints can be singular.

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

# Flux electrical audit - 2026-12-30

Scope: the native editor, `sim` library, editable CMOS blocks, instruments and shipped examples. References were circuit equations, conservation laws, device operating regions and expected switching behavior. These are numerical checks of generic models. No hardware or manufacturer-specific calibration data was used.

## Findings and fixes

| Issue | Reproduction and correction | Regression |
| --- | --- | --- |
| Spark shown without sustainable current | A 1200 V source through 10 MOhm can supply at most 120 uA. The 1000 V gap reported conduction with only 1.20 nA flowing. Flux now solves a trial arc and accepts it only at 1 mA or more. Dry-gap resistance is 10 POhm, keeping leakage at or below 10 pA across the slider range. | `TestArcRequiresCurrent`, `TestSparkIndicatorAndWires` |
| Transformer appeared to pass DC | The old 500-turn primary had 25 H, 1 Ohm and no saturation. With 5 V DC, the open 250-turn secondary still measured 2.48753 V at 100 ms. Added a shared, saturating magnetic flux and separate copper and leakage terms. At 100 ms the secondary is now below 1 nV with the same drive. | `TestTransformerDC`, `TestTransformerAC`, `TestTransformerBridge` |
| Switching state could disagree with current | The SCR, TRIAC, DIAC and gap previously scheduled firing for the next step. Weak sources could alternately trigger and release. Flux now solves the changed circuit at the same time, checks signed current and rejects unsustainable paths before publishing readings. Rejected polarities are blocked for the rest of that step. | `TestSwitchingDevices`, `TestBreakoverHoldingAndPolarity`, `TestArcFailurePreservesState` |
| Inductive gate-drive edge case | The first version of the current check blocked SCR and TRIAC startup with a 100 mH load. Current rises only about 0.4 mA in 10 us. A maintained gate now permits this buildup. Removing the gate requires sufficient main current to stay latched. | `TestGateDriveWithInductiveLoad` |
| Relay indication one step early | At step 620 the relay indicated NO while NC still carried 119.94 mA. The published position now matches the contacts used in that solve. | `TestRelayContactTiming` |
| Missing idle output current | An idle ideal amplifier with its output externally held at 10 V stamped a 10 pA reference current but reported zero. The same conductance now contributes to the measured pin currents and power. | `TestIdleIdealDriverCurrent` |
| Windows dialog test timed out | The test could send a single command before the Save dialog was ready. The test waits for a visible, enabled button in its own process and retries the command. Native Save, Open and Cancel passed on rerun. | `TestNativeDialogs` |
| Formatting | Corrected a pre-existing spacing discrepancy in `cmd/flux/connectors.go`. | `gofmt -l` |

## Transformer measurements

The model uses `V = R*I + L_leak*dI/dt + N*dPhi/dt` for each winding. The sum of signed ampere-turns determines the common flux. A generic 1 cm^2 core reaches its knee at 1.4 T (0.14 mWb). The inductance factor falls from 25 uH/turn^2 to 3 nH/turn^2 beyond that knee. Each winding has 2 mOhm/turn resistance and 5 nH/turn^2 leakage inductance.

| Excitation | Expected | Measured |
| --- | --- | --- |
| 5 V DC, 500:250, open secondary | Initial induced voltage near 2.5 V; steady secondary voltage approaches zero | 2.49910 V at 1 ms; below 1 nV at 100 ms |
| Same, 100 Ohm load | Some voltage loss; no sustained secondary power | 2.48050 V at 1 ms; below 1 nV at 100 ms |
| 4 V peak, 50 Hz, 500:250, 500 Ohm load | Ideal 1.41421 V RMS, reduced by winding losses | 1.41181 V RMS; 4.001 mW input, 3.986 mW output |
| Same AC drive and load, 250:500 | Ideal 5.65685 V RMS, reduced by winding losses | 5.62197 V RMS; 63.635 mW input, 63.213 mW output |
| 10 V peak, 50 Hz, 500:250, silicon bridge, 100 uF and 1 kOhm | Both half-cycles charge the reservoir below the 5 V secondary peak | Both diode paths exceeded 10 mA peak; output stayed above 3 V during the third cycle |

The DC tests cover both polarities, reversal, reset and both backward Euler and BDF2 at 10 us. A 5 V ideal source eventually drives 5 A through the default 1 Ohm primary. This is 25 W of copper loss. Applying DC to a real transformer can overheat it. Setting an ideal supply to 0 V shorts the primary; stored energy then produces a reverse transient and a small decaying tail. The open-secondary test measured -0.569 V after 1 ms and -5.52 mV after 100 ms in that case.

## Component review

| Parts | Expected behavior and checks | Result |
| --- | --- | --- |
| Wire, ground, power, DC source, resistor | Common potential along ideal nets, independent floating references, Ohm's law, signed branch currents and source/load power balance. Ambiguous ideal-wire loops stay stationary. | Pass |
| Sine and pulse sources | Amplitude, polarity, frequency, half-period pulse edges, phase continuity after edits and reset. | Pass |
| Capacitor, inductor | RC and RL response at one time constant near 63.2%, LC resonance, damping, charge storage and current continuity. | Pass |
| Potentiometer | Linear divider, loaded Thevenin resistance, both end stops, rheostat wiring and wiper contact. | Pass |
| Switch and button | Open leakage, closed resistance, make/break under load and repeated oscillator cycles. | Pass |
| Rectifier, Schottky, Zener and LED | Forward calibration at 10 mA, reverse leakage, Zener knee at 5 mA, LED polarity and brightness saturation. | Pass |
| Photoresistor, photodiode, thermistor | Decreasing LDR and NTC resistance with light and heat, reference resistances, reverse photocurrent and photovoltaic power. A 50 uA photocurrent into 1 kOhm produced about 50 mV. | Pass |
| NPN and PNP | Forward gain, saturation, cutoff, mirrored signs, pin current sum and power balance. | Pass |
| NMOS and PMOS | Threshold, linear and saturation behavior, insulated gates, body-diode polarity and floating channels. | Pass |
| SCR, TRIAC and DIAC | Gate polarity, holding and extinction, inductive buildup, bidirectional breakover, insufficient current and reset. | Pass after fixes |
| Spark gap | Weak-source rejection, switch disconnection, sustained arc, extinction, polarity reversal, reset and failed-step recovery. A 1 nF capacitor charging from 1200 V through 5 MOhm produced three discharges in 30 ms, consistent with the roughly 9 ms recharge time. | Pass after fixes |
| Transformer | See DC, AC, isolation, rectification and power checks above. | Pass after fix |
| SPDT relay | RL coil buildup, delayed pickup and release, hysteresis, isolated contacts and agreement between symbol and current. | Pass after fix |
| Filament lamp | 5 V, 1 W lamp draws 2.4 A cold and approaches 0.2 A hot. Reverse polarity heats it equally. Afterglow decays following removal of power. | Pass |
| Ammeter, voltmeter, scope probe, legacy instruments | Signed shunt current, differential polarity through a floating AC cycle, finite input loading, node references and file compatibility. | Pass |
| Ideal, legacy and CMOS op-amps and comparators | Feedback gain, loading, input and supply currents, slew and clipping where modeled, comparator thresholds, hysteresis and rail operation. | Pass after idle-current fix |
| Ideal and CMOS BUF, NOT, AND, NAND, OR, NOR, XOR and XNOR | Truth tables, loading, supply pins, nested implementations and logic feedback. | Pass |
| Subcircuits, ports and labels | Pin mapping, common ground, independent copies, nested measurements and save/load. Labels add no electrical element. | Pass |

## Verification log

Windows amd64, Go 1.27.5. The original tests passed before the fixes; the new regressions reproduced the reported behavior.

- `go test -count=1 ./...`, `go vet ./...`, formatting and Git whitespace checks passed.
- `go test -race -count=1 -ldflags '-linkmode=external' ./...` passed.
- Coverage: 94.7% of simulation statements and 86.5% of desktop statements with the graphical preview enabled. Native dialogs ran separately.
- All four 15-second oscillator fuzz runs passed with two workers each: open 12234, loaded 6432, weak return 15367, MOS return 7206. Total 41239 executions.
- All nine shipped example benchmarks reported 0 B and 0 allocations per step. Five-second desktop meter runs: running 3010 steps, DC 3000 steps, paused 0 steps and 0 redraws.
- Rebuilt `bin/Flux.exe`, launched the native window, verified it responded and closed the smoke-test instance.

## Follow-up - CMOS 555 timer

The eight-pin timer expands into 63 MOSFETs and five resistors. Two complementary-input comparators share a three-resistor divider. A reset-dominant CMOS latch controls the push-pull output and open-drain discharge transistor. Only the two MOSFETs in the latch feedback inverter use the previous step's gate-source voltage. This introduces a 10 us propagation delay at the desktop timestep. The divider uses 100 kOhm per section and reset has a weak 1 MOhm pull-up. This is a generic CMOS implementation, without manufacturer-specific delay, offset or current-limit calibration.

| Test | Calculated or expected | Measured |
| --- | --- | --- |
| One-shot, 10 kOhm, 1 uF | ln(3) RC = 10.986 ms | 10.980 ms |
| Astable high, 10 kOhm + 22 kOhm, 220 nF | 4.880 ms | 4.890 ms |
| Astable low, 22 kOhm, 220 nF | 3.355 ms | 3.380 ms |
| Astable switching levels at 5 V | 1.667 V and 3.333 V | Within 30 mV after startup |

`Test555Logic` checks the trigger and threshold on both sides of the trip points, latch retention, reset priority, trigger priority and discharge at 3.3, 5 and 12 V. `Test555Control` checks external CTRL drive at 2.5 V, with trip points near 1.25 and 2.5 V. `Test555Package` checks floating placement, DIP numbering, loaded output current, power and nested editing. `Test555Astable` compares the shipped circuit to the test fixture and verifies repeated cycles after a save/load round trip. `Test555Monostable` checks pulse width and subsequent discharge.

## Follow-up - Editable CMOS blocks

All six Blocks templates expand to MOSFETs, wires and, for storage, weak startup bias resistors. Tests cover placement with open pins, file round trips and operation with VSS = -1.65 V and VDD = +1.65 V. The simulations use generic MOSFETs with 0.7 V thresholds.

- `TestSchmittSweep`: a non-inverting complementary feedback circuit switched at 3.325 V rising and 1.675 V falling on 5 V, and 2.1945 V rising and 1.1055 V falling on 3.3 V. Each sweep used 200 increments per direction and a 10 kOhm load.
- `TestLogicStorage` and `TestSRBothAsserted`: verified set, reset, hold, the invalid simultaneous SR input, D capture and JK truth table. A sampled feedback input breaks each regenerative loop. On SR reset, Q falls in the current step and /Q rises in the next.
- `TestClockDivider`: with /Q wired to D or both JK inputs high, Q toggled on each of 60 rising edges and held on falling edges.
- `TestCMOSSwitches`: checked the tri-state output and both directions through the transmission gate against a 10 kOhm pull resistor. The transmission gate uses opposed pairs to block the discrete MOSFET body diodes when disabled. Tested enabled errors were below 50 mV and disabled pull-voltage errors below 10 uV.

The one-step feedback delay is 10 us at the desktop timestep. These checks cover logic operation, not physical metastability, nanosecond timing or manufacturer-specific setup and hold guarantees.

## Follow-up - Lua MCU

- `TestMCUDrivePower`: checked a 3.3 V span above a 1.2 V local ground. A 300 Ohm load on a HIGH output measured 3.00 V above local ground and about 10 mA from VIN. Verified brownout hysteresis, reboot, simulation reset and the one-step output delay.
- `TestMCUDemo` and `TestMCUInputsPWM`: verified the LED and P0 scope trace over a full 10 ms blink period, internal pulls, open-drain release and sinking, analogue readings, digital hysteresis and 100 high samples in 200 steps at half-duty PWM.
- `TestMCUCommunication`: a 5 V controller drives a 3.3 V controller while two others run an infinite loop and a failing script. Verified independent program replacement during a worker batch and reset with a result outstanding.
- `TestMCUNestedScopeAndOverload` and `TestMCUWindowsAndFiles`: checked shorted GPIO current, nested traces, two editor windows, syntax errors, drafts, copying, rotation and file round trips.

The GPIO driver is a switched resistance to the local supply rail. The MCU omits protection diodes, permanent damage, ADC quantization and instruction-dependent supply current. PWM edges and delays have the resolution of the electrical timestep. Firmware runs only after a successful electrical solve.

## Follow-up - 74HC packages and common-cathode display

- `TestHCCatalog` exercises every package both floating and powered, then resets it. `TestHCGates` checks every input combination on each gate and tests hysteresis.
- `TestHCDataPaths`, `TestHCDecoders`, `TestHCRegisters` and `TestHCClockEdges` check physical pin assignments, logic vectors, active-low controls, latching, shifting and counting. The [74HC4511](https://assets.nexperia.com/documents/data-sheet/74HC_HCT4511.pdf) follows the open 6 and 9 patterns in table 3. BCD codes 10-15 blank the display.
- `TestHCLoadedRails` checks a 3.3 V supply above a 1.2 V ground, a loaded push-pull output, high impedance, open-drain behaviour, analogue switching and power loss. `TestHCAnalogMux` routes a 1.07 V signal from the common terminal through each selectable path into 1 kOhm, yielding 1 V on the selected load.
- `TestSevenSegmentJunctions` checks 10 mA per segment at the rated voltage, 70 mA returning through K and zero current with K floating. `TestHCDisplayDemo` runs the Lua counter through all ten digits and back to zero, checks each segment and the sum of currents, then saves and reloads the colour, orientation and scope assignments.

Package logic advances at the accepted electrical timestep. Delays, startup values, driver impedances, leakage and thresholds are generic approximations. The model omits setup and hold violations, switching transients, analogue signal clamping and current-dependent damage. The desktop displays the last completed brightness sample, so rapid multiplexing can appear to flicker or skip digits.

## Limits

The transformer is a generic low-voltage core with a piecewise linear saturation curve. It omits hysteresis, eddy-current loss, winding capacitance and thermal failure. Changing both turn counts at a fixed ratio changes the saturation margin. The spark model approximates a sustained arc with a fixed current threshold. Gas composition, electrode geometry, ionization and sub-step discharge peaks are unresolved. The desktop shows the latest completed sample, so a discharge shorter than a batch can be missed visually. The scope records each simulation step.

The other generic models retain the limits documented in `README.md`, including ideal sources, finite numerical leakage, simplified semiconductor curves, a fixed illumination spectrum, no relay bounce and no filament burnout. The tests cover representative operating points. Contradictory ideal constraints and arbitrary unsupported parameter extremes can still make a circuit unsolvable.

# Ring PCB — audit 1 (`ring.kicad_pcb`)

**Date:** 2026-11-22 · **Board:** SHA-256 `69489A2B…`, 600,807 B · 52 footprints / 216 pads / 39 nets
· 493 track segments (394.7 mm) / 77 vias (40 through + 37 microvia) / 163 zones · 4-layer 0.260 mm PI flex.
**Result of the automated gates:** PCB DRC **0 violations / 0 unconnected**, ERC **0/0/0**, schematic
netlist ↔ board pad nets **174/174 exact match** (no missing, no renamed, no extra).

**Method.** (1) full-footprint dump with position/layer/rotation/pads/graphics; (2) off-board and
edge-proximity test on pads and bodies; (3) pad→net extraction vs `kicad-cli sch export netlist`;
(4) via/track census by size, layer and position, including a bend-band test against the four
mechanical bend spans; (5) zone census (In1 islands/mesh, B.Cu land, tongue plates); (6) rule check
against the project's `design_settings` and the fab capability (0.075 width, 0.1 laser drill);
(7) power/RF/enclosure reasoning against the datasheets and the design notes.
Everything below is either measured from the file or marked **verify**.

## Scoreboard

| Severity | Count | Meaning here |
|---|---|---|
| Critical | 1 | could injure or stop the build; must be resolved before charging a production cell |
| High | 9 | will bite in assembly, qualification or the field |
| Low | 8 | real but bounded; fix when convenient |
| Nit | 5 | cosmetics / documentation drift |
| Improvement | 6 | headroom left on the table |
| Well-Done | 13 | things that are genuinely right and should not be "fixed" |

**Status of the 23 actionable rows (Critical/High/Low/Nit):** **8 done or closed** (`D3` off the edge, the `BAT1` pitch, `TP2` over `U5`, the load-vs-rating policy, the three bend vias, the project minimums, the docs drift, the panel fiducials), **10 accepted** (`TH1` thermal path pending the DVT step test, `J1` offset, `J1` mask-open, the split RGB resistors, the IR current spread, the no-silk decision, the edit-workflow hazard, **ESD and input OVP — dock-side**, **no rail test points — probe pads**), **5 open** (the F.Cu dock window, `Y1` load caps, `BAT1`'s origin, net naming, the `PogoPad_2x24` description).

## Findings

| Severity | Title | Risk | Remediation | Status |
|---|---|---|---|---|
| **Critical** | Power · `TH1` is the charger's only thermal protection and its coupling to the cell is unverified | `U1` (BQ25101) has **no enable pin**: TS is the only way it can stop or reduce charging. `TH1` sits on the tongue at (44.0, 4.0), ~5.5 mm east of the cell's east end in the flat frame; the `/TS_NTC` plate (F.Cu, x 40.0–44.75) is the intended thermal contact. If the tongue does not actually press the pouch, the cell charges with **no temperature limit** — the one failure mode that damages a LiPo | Verify on the first mechanical build that the tongue/plate contacts the pouch (thermal camera or a 10 °C step response on TH1). If the contact is not positive: bond the tongue to the pouch with a thin thermally-conductive adhesive, or move `TH1` onto the cell-side. Do **not** rely on the MCU (it can read the NTC but cannot stop the charger) | accepted · verify DVT |
| **High** | Assembly · fiducials | Tried on the flex 2026-11-22, then **removed**: a full-grid scan (0.1 mm, copper + component bodies) found no spot near `J1`/BAT for a 1 mm opening, so the three landed at the antenna end — and `FID1` would have been floating copper 5 mm from the radiator. Legal (outside the keep-out, < 0.1 dB) but not worth carrying | **Panel/carrier fiducials only:** 3 global + per-side local on the panel frame; the flex is assembled on a carrier anyway. Library parts kept for the panel drawing | **closed — panel-level (2026-11-22):** PCBWay panelises this 45 × 8 mm flex anyway and adds the panel fiducial set; the single board carries none by design (`FID1` would have been floating copper 5 mm from the radiator) |
| **High** | ~~Mechanical · `D3` (RGB LED) body is 0.12 mm from the board edge~~ | Body spans y 6.18–7.88; the edge is at y 8.00. Rout/laser edge tolerance is ±0.1 mm and the coverlay window must also fit — a window that touches the cut edge can delaminate or fail inspection | Move `D3` to y ≤ 6.90 (≥ 0.25 mm body clearance) and re-route the four 0201 links; it is otherwise unconstrained (the LED is a light emitter, not a structural part) | done |
| **High** | ~~Mechanical · `BAT1` pad pitch (4.5 mm) vs the cell's tab pitch (3.3 mm)~~ | Cell spec: 2 tabs 1.5 × 3 mm, 1.8 gap / **3.3 pitch**. The board's pads are at y 1.75 and 6.25 → 4.5 mm apart. The tabs must splay 1.2 mm to land | **Verify** against the cell drawing; if the tabs cannot splay, move the pads to y ≈ 2.35/5.65 (3.3 pitch, same centre) or add a short flex tail. Splaying risks a tab-to-pouch short | **done 2026-11-22** — the delivered cell measured **1.5 wide / ~1.8 gap / ~2.2 long = 3.3 mm centres**; pads moved to **y 2.35 / 5.65** (pair centre stays 4.0) and the tongue narrowed to **1.50 mm**, centred on the pair. DRC 0 / 0 |
| **High** | Integration · the new F.Cu dock pads need a shell window, and their reachability is unproven | `J1`'s F.Cu pads at (29.18, 1.80/6.20) are under the outer face. Unless the shell has an opening there, they are dead copper; if the cell/stack sits over that area, a pogo pressing them loads the cell | Confirm with the shell model; if the outer face is closed, either cut a 3.0 × 6.0 mm window or drop the F.Cu duplicate. Do not press a F.Cu pad onto the cell | open · verify |
| **High** | Power · no ESD protection on the dock contacts | `/5V_IN` sees only `Q3` (P-FET) and `DZ1` (BZX585-C5V6, 300 mW) *behind* it. An 8 kV contact discharge on a user-reachable pogo pad stresses the FET's channel/body diode and the 5.6 V die | Add a 5 V TVS/ESD array at `/5V_IN` (0402, e.g. PESD5V0S1BA) or a 0603 bidirectional clamp; keep the stub <2 mm | **accepted — dock-side (2026-11-22):** the dock's pogo pins carry the TVS/ESD array (clamp ≤ 6 V, low capacitance) and a series element, so the ring is clamped whenever it is mated; unmated, the pad is left to `DZ1` (40 W / 100 µs) |
| **High** | Power · no fuse or real OVP on the dock input | A 6–9 V supply on the pogo pads (wrong dock, bench supply) forward-biases `DZ1`, which is a 300 mW zener — it will fail short or open and may take `U1` with it | Series PPTC (0501 size) plus a proper OVP clamp, or a keyed dock that physically cannot present >5.5 V. At minimum document "5 V only" on the dock | **accepted — dock-side (2026-11-22):** the dock is the only source, so its output is what gets protected — series PPTC + an OVP that keeps the open-circuit voltage **≤ 5.5 V** (charge current is only 10 mA, so the parts stay small). `DZ1` (BZX585-C5V6, 300 mW) stays the ring's last-resort clamp |
| **High** | ~~Test · `TP2` (/RESET) sits over `U5`'s pads~~ | Probing presses the flex onto an unbacked 14-pin LGA; a slip can crack the IMU or the probe pad | Move `TP2` ≥2 mm from `U5`'s land (there is free B.Cu to the west), or specify a pogo jig that supports the back side | **closed — not a finding** (measured 2026-11-22): `TP2` is at (15.36, 7.26). Its nearest pads are `J2` (1.28 mm centre, 0.28 mm copper gap), `C16` (1.48 mm) and `U7` (1.84 mm); `U5`'s nearest pad is **7.41 mm** away, so a probe on `TP2` cannot load the IMU |
| **High** | Clock · `Y1` is **7.3 mm** from `U7`'s XC pins with no local load capacitors (internal CTUNE only) | 38.4 MHz crystal, **CL = 8 pF**. Measured 2026-11-22: `/XC1` 7.26 mm / `/XC2` 7.28 mm of 0.2 mm track, no vias, **In1 GND zone covers 26/26** outline samples of both runs (50 µm below B.Cu), though its *fill* is 45° mesh (≈⅔ copper) through bend 2 and solid east of x 19.82; F.Cu pour cut away above, nearest other net 0.39 mm (`GND`) then `/I2C_SCL` 0.40 mm. Board stray ≈ **1.3 pF** per line (trace 0.7 — 4.3 mm over bend-2 mesh, 3.0 mm solid — + `Y1` pad 0.43 + `U7` pad 0.10), so CTUNE must supply **≈6.7 pF**. At ≈25 ppm/pF an untrimmed 1.5 pF is **≈33 ppm** — on top of the crystal's own ±10 ppm against BLE's ±50 ppm. | **(1)** set and document the HFXO CTUNE for CL = 8 pF total; **(2)** measure the carrier on the first build and trim to **±10 ppm**; **(3)** ~~fit a second GND via in `Y1` pad 2~~ — **done 2026-11-22** (22.000, 7.000, DRC 0 / 0). No guard traces and no extra plane needed (see below) | open · needs first-article frequency |
| **High** | ~~Power · average load vs the cell's continuous rating~~ | Measured-budget estimate at the cell: **beacon ≈ 3.4 mA** (IR 2.9 + IMU 0.3 + MCU/radio 0.06 + LEDs 0.2) → **≈ 6 h** on 22 mAh; **everything-on ≈ 7–10 mA** (radio streaming 3.1 + IR 2.9 + IMU 0.3 + LEDs 0.5) → **≈ 2–3 h**, which is where the cell's 11 mA continuous limit is reached | Keep the beacon profile (IR duty is the lever: 6.67 % → 2.9 mA at the cell); set the BLE interval so the radio stays ≤ 1 mA average, and treat runtime as 4–6 h beacon / 2–3 h streaming | **closed 2026-11-22 — policy:** IR is **not activated while docked** (so charging never adds the 2.9 mA IR load) and the BLE interval is **≥ 10 s (0.1 Hz max)**, keeping the radio average near 0.1 mA. Beacon duty remains the runtime lever |
| **Low** | ~~Mechanical · three vias sit in the bend transition (23.848 / 34.533 / 34.620)~~ | They are 0.01–0.1 mm inside the mechanical bend span, in the solid-copper sliver between the island edge and the mesh trim. A plated hole is a stress riser in a fold | Move them 0.2–0.3 mm onto the island copper (the nets are 3V, GND and Net-(U8-BAT); all three sit on solid fill) | closed · no change |
| **Low** | Mechanical · `J1`'s F.Cu pads are 0.15 mm off-axis from B.Cu | Dock geometry differs by 0.15 mm between faces; a fixture that references one face will be 0.15 mm off on the other | Accept (2.4 mm pads, far below any pogo tolerance), or shift the whole `J1` footprint 0.15 mm left so both faces align | accepted |
| **Low** | Mechanical · both `J1` faces are mask-open at the same spot | Bare ENIG on the outer face as well as the bore face: two skin/dock-contact areas, plus a mask window on each side of a 0.26 mm flex | Intended by design — but record it in the shell/coverlay notes so the coverlay artwork opens both sides and the shell window matches | accepted |
| **Low** | Documentation · `BAT1`'s footprint origin is at (50.39, 4.20), outside the 45 mm board | The cell body graphic spans x 39.3–67.3; any tool that trusts the footprint origin (3D, CPL, assembly drawing) puts the cell outside the ring | Keep `BAT1` out of the CPL (it already is) and fix the origin for 3D/assembly so the cell body sits where the cell is; or replace it with a drawing-only footprint | open |
| **Low** | RF · `D3`'s three series resistors are split across layers (`R14`/`R15` on B.Cu, `R16` on F.Cu) | Each channel needs a via; the LED sits at the antenna end of the strip and its return currents share the In1 plane with the RF | Accept. If you ever chase radiated noise, put all three on F.Cu next to `D3` | accepted |
| **Low** | Power · IR LED current is set by `(3.0 − Vf)/24 Ω` | ≈56–64 mA over the LED's Vf spread and temperature (±10 %), and the rail is the MCU's 3 V LDO | Accept (an IR *data* link with AGC at the receiver), or make it a 2-transistor current sink; firmware can trim the PWM duty to compensate | accepted |
| **Low** | Test · no test points for 3.8 V / 3 V / 5 V / GND | Bring-up and field diagnosis need to probe the rails; `TP1` was removed with the dome | Add four 0.8 mm pads (mask-open, no paste) on the tongue or the charger island | **accepted — already covered (2026-11-22):** every via is coverlay-tented (0 of 76 mask-open), but the existing bare pads are bigger than any test point would be: **`J1.1` = `/5V_IN` and `J1.2` = `GND`, 2.4 × 2.4 mm on *both* faces** (so the dock can press one side while you probe the other), **`J2.1` = 3 V and `J2.4` = `GND`**, Ø1.0, **`BAT1.1` = 3.8 V**, 2.0 × 2.0, **`U7`'s exposed pad = `GND`**, 3.85 × 3.85, and `D1.1` = 3 V, 1.25 × 1.70. Only the post-FET `5V` and `/VBAT_SENSE` need a component pad (`DZ1.1`/`C1.1`, `R1.2`). `/5V_IN` reads `5V` within ~2 mV at the 10 mA charge current |
| **Low** | Assembly · no silkscreen anywhere (by design) | An assembler that expects silk for orientation has nothing to see; the Fab layers carry the refs | Send the F.Fab/B.Fab layers with the fab package and state "no silk by design" in the notes (already in `pcb-v2.md`) | accepted |
| **Nit** | ~~Rules · `min_track_width` 0.05 is looser than the process~~ | A future 0.06 mm track or 0.06 mm gap would pass DRC and fail the fab (0.075/0.075 capability). `min_clearance` is 0.1 (stricter than the netclass, therefore inert) | Set the project minimums to the process: track 0.075, clearance 0.075, copper-edge 0.2, annulus 0.1 | done |
| **Nit** | Naming · `5V` vs `/5V_IN`, `3.8V` vs `Net-(U8-BAT)` | Two rails, four names; firmware and docs mix them ("battery", "cell", "3.8V") | Rename in the schematic: `/5V_IN` → `VBUS_IN`, `5V` → `VBUS`, `3.8V` → `VBAT`; keep `Net-(U8-BAT)` as the protector sense only | open |
| **Nit** | ~~Documentation drift · `pcb-v2.md` claims "4 unplaced parts", "six RGB nets unrouted", "219 pads", "48 placements", "469 segments"~~ | All five are stale; the parts are placed and routed, the board has 216 pads and 498 segments | Re-pin the stats block and delete the stale "unplaced/unrouted" wording (one pass over §13/§9) | partly done |
| **Nit** | Library · `PogoPad_2x24` still describes a single-side pad | The library copy now has 4 pads (2 per side) but the description/3D model are unchanged | Update `descr` to "2× pogo target pad, both faces" and drop or note the 3D model | open |
| **Nit** | Workflow · the board is edited outside KiCad while it may be open in the GUI | A GUI save silently reverts the external edits (this has already been the case twice today) | Close/reload the board before any GUI session; keep the `.bak-*` trail as now | accepted |
| **Improvement** | ~~RF · no local 3 V bulk at the IR emitter~~ | **closed 2026-11-22, measured:** `C7` (22 µF, 0402) is **1.74 mm** (copper gap) from `D1` and **2.09 mm** from `R7`; `C15` (100 nF, 0402, on 3 V) sits **0.38 mm** from `R7`. The bulk-plus-decoupling pair the finding asked for is already there | — | **closed** |
| **Improvement** | ~~Power · 1.8 V DC-DC loop is long~~ | **corrected 2026-11-22:** `L2.2` (1.8 V) to `C14.1` is **1.64 mm** of copper gap (2.69 mm pad centres) and to `C13.1` **2.52 mm** (3.51 mm); the earlier "5.7 mm" was wrong. A ~2 mm loop is fine for a 1.8 V buck | — | **closed** |
| **Improvement** | Assembly · fiducial + panel plan not in the fab package | See High above; the fab package is otherwise complete (Gerbers, 3 drills, BOM, CPL, DNP) | Add the fiducial plan to `fab/` and mention the panel in the quote request | open |
| **Improvement** | RF · antenna match is still the JTI EVB starter | Untuned on a 39 × 8 mm ground: the top BLE channels (2470+) will fade first; expected 0.5–2 dB | Tune on the first assembled, *worn* unit (§6 of `antenna-notes.md`); keep the 0603 shelf | open |
| **Improvement** | RF · mesh windows under the `/ANT` run are still 0.75 mm | Only matters if the 0.50 mm solid ribbon is ever removed; the fallback is a 0.3 mm local window | Leave as is; the fallback is documented | open |
| **Improvement** | Power · no way to isolate the cell for shipping | With the ship-mode switch removed, the board is "alive" from the moment the cell is soldered: the LDO and MCU run until UVP | Either accept (recycle from dock, as decided) or add a 0-Ω/solder-jumper in the cell lead for the first build | open |
| **Well-Done** | Gate status · DRC 0/0, ERC 0/0/0, 174/174 netlist match | The two failure classes that matter (a floating net, a clearance DRC would catch at the fab) are both clean, on a board this dense | Keep running both after every edit; never accept a "pre-existing" DRC line | open |
| **Well-Done** | Power · battery protection on-board (`U8` BQ29702 + `Q2` dual FET, R11/C18/R12 filter) | A bare 2-wire cell is acceptable: OVP/UVP/OCD/SCD all live on the flex, and the FETs are in the negative path | Do not "simplify" this away; it is what makes the cheap cell legal | open |
| **Well-Done** | Power · reverse polarity `Q3` + `DZ1` | A reversed dock is blocked by the P-FET before the clamp, so `U1`/`C1` see nothing | Keep; the FET is the right part for 200 mΩ at 5 V | open |
| **Well-Done** | Ground · In1 strategy: solid islands + 45° mesh in the six bend bands, distinct priorities, three stitches | The ICs and the match keep a plate reference, the folds stay compliant, and it is one net (DRC 0 unconnected) | Don't merge the zones again; the phase problem is inherent to per-zone hatch | open |
| **Well-Done** | RF · antenna keep-out 5.5 × 2.6 with two per-layer rule areas; `ANT1.2` NC with the JTI evidence | The single most common chip-antenna mistake (copper under the radiator) is structurally impossible | Keep the rule areas; do not widen the keep-out | open |
| **Well-Done** | RF · feed impedance measured and tracked (`code/rf-sim`, 2.8 % validated) | The bend-1 mesh cost was found and fixed with a 0.50 mm ribbon (−9.8 → −18…−20 dB) instead of guesswork | Re-run `feed_cascade.py` after any `/ANT` edit | open |
| **Well-Done** | ~~Assembly · via-in-pad on the shunt grounds, filled + capped~~ | The match's ground return is short and the pads stay flat for the pick-and-place | **confirmed in writing 2026-11-24:** *"We will fill vias in pads with copper and capped"* — the copper-paste fill + cap is **IPC-4761 Type VII** in substance and covers all 50 in-pad vias, `U5` 1/7 (0.25 mm land on a 0.30 mm hole) included. Details in `pcbway-order.md` §1 | **closed 2026-11-24** |
| **Well-Done** | Assembly · tag-pad SWD (`J2`, 4 × Ø1.0, 1.27 pitch, no paste) | No connector height, no paste, no part to lose; a pogo jig programs it | Keep; add the jig to the test plan | open |
| **Well-Done** | RF · π shelf with 0603 lands and C0G/high-Q parts | Tunable with a soldering iron, not a respin; the 2.7 nH shunt was correctly renamed from `C11` | Don't shrink to 0402 — the shelf needs to be reworkable | open |
| **Well-Done** | Documentation · changelog + SHA pinning + backups | Every geometry change is dated, reasoned and reversible (14 backups in the project) | Keep; it is why this audit could be fact-based | open |
| **Well-Done** | Rules · 0.075/0.15/0.20 widths only, 0.30 retired everywhere | The old 0.30 rule cannot creep back in through a class or a pattern | Add the "no 0.30" check to the pre-fab script | open |
| **Well-Done** | Power · 14 explicit `unconnected-*` nets | No accidental floaters: every unused MCU pin is deliberately NC and ERC agrees | Keep the convention | open |
| **Well-Done** | Mechanical · no part centre inside a bend band; island copper pulled clear of the mesh | The folds only carry copper and thin crossings, which is what the mesh is for | Keep the "no via in a mesh band" rule (three vias in the *transition* sliver are the only near-miss, see Low) | open |

## Step-by-step trail (what was checked, and the result)

1. **Footprints** — 52 = 31 F.Cu / 21 B.Cu; all placed; no part centre inside a bend band; `D3`,
   `R14`–`R16` are placed and routed; no fiducials on the flex (the panel carries them).
2. **Off-board test** — only `BAT1`'s *origin* (50.39) and its body graphic are outside the 45 mm
   outline (planning reference, not copper). `C12`'s reported edge cross was its graphics (courtyard
   and reference text), not copper: its pads at x 0.55–1.45 are inside.
3. **Edge proximity** — `D3` body 0.12 mm, `U7` courtyard 0.16 mm, `J2` body 0.22 mm from the edge;
   all *copper* is ≥0.2 mm (DRC `copper_edge_clearance` clean).
4. **Pad→net vs schematic** — 174 nodes on both sides, zero differences, zero renames.
5. **No-connect census** — 14 pads: `ANT1.2`, `U8.1`, `U7.5/.6/.16/.17/.18/.21/.27/.28/.29/.37/.38/.39`.
6. **Track census** — 0.075 × 272, 0.15 × 221, 0.20 × 11 (crystal nets only); no 0.30. Layers: F 211 / B 208 /
   In1 42 / In2 43 segments.
7. **Via census** — 35 × 0.30/0.10 microvia, 38 × 0.60/0.30, 1 × 0.35/0.15, 1 × 0.40/0.20 (`J1` pad tie); the
   three near the bend transitions are outside the zone-derived spans (see Low, closed).
8. **Zones** — 12 In1 GND pieces (5 solid islands + 6 mesh bands + the `/ANT` ribbon),
   1 B.Cu land, the tongue `/TS_NTC` plate; 2 keep-out rule areas.
9. **Rules vs process** — the project minimums *were* 0.05/0.05, looser than the 0.075/0.075
   process; **now set to 0.075/0.075** (Nit, fixed); `min_microvia` 0.30/0.10 and `min_via_annular` 0.10 match what is used.
10. **Power topology** — dock `/5V_IN` → `Q3` → `5V` → `U1` (BQ25101, ISET 13.3 k = 10.15 mA,
    no enable) → `3.8V` (cell) → `U4` (TPS7A0230) → `3V`; protector `U8` + `Q2` in the negative
    path; sense `R1`/`R2`, protector filter `R11`/`C18`/`R12`.
11. **RF topology** — `U7.14` → In2 9.77 mm → via (4.21, 7.30) → F.Cu 3.22 mm → `L1` → node →
    `ANT1.1`; shunts `C12`/`L3`; In1 solid under the whole run (ribbon + 3V reroute).
12. **Battery** — 2-wire cell on `3.8V`/`/BAT-`, protector on-board, no NTC in the cell, thermal
    sense via `TH1` on the tongue (Critical above).
13. **Assembly** — 36 pads with paste-side parts on both faces; CSP paste 0.23 mm round; J1 has no
    paste (contacts); no silkscreen; **no fiducials on the flex** — the panel/carrier set is still
    required (High).
14. **Docs** — `pcb-v2.md` is unusually complete but has drifted in the stats block (Nit).

## Resolution log (same day)

| finding | action | status |
|---|---|---|
| **Critical** · `TH1` thermal path | owner's position: the cell is pressed/taped to the tongue, the charger regulates 4.2 V CV and the protector adds its own OVP behind it; no firmware control needed | **accepted** — prove the contact with a 10 °C step response on `TH1` at DVT (tape + cell-shell press is enough if the step shows) |
| **High** · `D3` 0.12 mm from the edge | `D3` moved **0.15 mm inboard** (y 7.0344 → 6.8844) together with its four pad tracks, and the `Net-(D3-GA)` layer-change via moved 0.10 mm west (8.677 → 8.577) to keep its corner clearance | **fixed** — body now **0.266 mm** from the edge; DRC 0/0 after refill |
| **Low** · 3 vias "in the bend transition" | **not moved, and no boundary change needed.** `sync_pcb.py` derives the bend spans from the board's **zone strips** — 4.81–8.39, 15.92–19.82, **24.23–27.87**, **30.80–34.29** — and the three vias are *outside* them (23.848 < 24.23; 34.533/34.619 > 34.29). `build_inner_shell.py` is a uniform R10.75 cylinder driven by `const RING` + part positions, with no gap list. The numbers that flagged them (23.82 / 34.63) are the doc's *forming budget*, which no script reads; `pcb-v2.md` §2 now shows both columns. They are also junction vias whose neighbours sit on the clearance limit (`/5V_IN` at 23.85; `R11`/`U8.V-` at 34.6) | **closed, no change** |
| **High** · fiducials | three 0.5 mm fiducials were added, DRC-checked, then **removed**: no room near `J1`/BAT, and the only F.Cu spot put floating copper 5 mm from the radiator | **closed — panel set** (the carrier must carry 3 global + per-side local fiducials) |
| **Nit** · project minimums | `min_track_width` 0.05 → **0.075**; `min_clearance` 0.1 → **0.075** (it was 0.1, not 0.05 — stricter than the netclass, so it was inert) | **fixed** — DRC re-run with the new floors: **0 violations / 0 unconnected** |
| **High** · `BAT1` pitch | pads 4.5 → **3.3 mm** pitch (y 1.75/6.25 → **2.35/5.65**, centre unchanged); the tab `F.Fab` rects, courtyard and the two `3.8V` B.Cu track ends moved with pad 1; library re-synced. Then the tongue was narrowed **2.00 → 1.50 mm**, still centred on the pair (y 3.25–4.75), and the `F.Cu` cell-contact plate reshaped to 4.75 × 1.10 mm (0.200 mm off each edge) | **done** — the owner re-routed the `5V` feed and the pad-2 GND via; **DRC 0 / 0** |
| **High** · `TP2` over `U5` | measured instead of assumed: `TP2` (15.36, 7.26) is 1.28 mm from `J2`, 1.48 mm from `C16`, 1.84 mm from `U7` — and **7.41 mm** from `U5`'s nearest pad | **closed — not a finding** |
| **High** · average load vs rating | owner's policy: **no IR while docked**, **BLE interval ≥ 10 s (0.1 Hz max)** | **closed — policy** (beacon runtime 4–6 h stands) |
| **High** · `Y1` clock | owner asked whether an **In2 GND plane under the run** would help. **No** — In2 is 25 µm from B.Cu vs In1's 50 µm, so it would roughly *triple* the per-line stray (≈1.3 → 4 pF, ≈70 ppm more to trim) and at 0.0009 λ there is no return-path or coupling problem to fix. The layout is already right (solid In1 below, pour cut above); only the CTUNE/documentation step and the first-article frequency measurement are missing | **layout accepted, row stays open** |
| **High** · `Y1` clock — solid In1 ribbon under the run? | measured the fill: only 28/41 and 27/41 sample points on each trace sit over filled In1 copper inside bend 2 (0.25 mm voids / ~0.7 mm pitch). **Rejected**: a 0.25 mm aperture is 0.003 % of a wavelength at 38.4 MHz, so the mesh is electrically solid; a ribbon would add ≈0.4 pF (≈10 ppm) and stiffen a 13.2° fold for no measured gain — unlike the bend-1 `/ANT` ribbon, which bought −9.8 → −18…−20 dB | **no change** |
| **High** · `Y1` clock — external load capacitors? | prototyped as `C19`/`C20` (13 pF 0201 DNP, `/XC1`–`GND` and `/XC2`–`GND`), DRC'd and then **reverted**. They do not remove the trim — CL is a total and CTUNE sets it, while a ±5 % 13 pF cap adds ≈±16 ppm of its own; the only legal space was 1.6–2.4 mm east because the crystal courtyard and `C10` fill the near field (the trial hit a courtyard overlap and a pad-to-pad mask bridge). **CTUNE alone is the intended mechanism**; caps only if the datasheet says the bank cannot reach ≈6.7 pF | **no change** |
| **High** · invalid via layer pair (In1→B.Cu) | the 9 antenna-ground microvias were **In1.Cu→B.Cu**, which a 1+2+1 laser build cannot drill (only F→In1 and In2→B). Replaced with **through 0.35/0.15** at y 3.95 ×6; of the y 2.95 row, two moved to x 0.60 / 1.50 (clear of the `Net-(ANT1-FEED)` copper) and one dropped. Drill sets 4 → **3** (PTH 49, F→In1 16, In2→B 10), vias 76 → **75**, in-pad 50 | **fixed 2026-11-22** — DRC 0 / 0, ERC 0 / 0 / 0, package re-cut |

Board after the fixes: SHA-256 `6BD25F84…`, 596,124 B · 504 segments (396.3 mm) · 75 vias
(40 through + 35 microvia) · 163 zones · 52 footprints / 216 pads.

## Before fab, in order

1. ~~`D3` inboard ≥0.25 mm~~ — done (0.266 mm).
2. `TH1` ↔ pouch contact — prove it (Critical, accepted).
3. Fiducials — **panel/carrier set** (nothing on the flex; the library parts are ready).
4. ~~`BAT1` pad pitch vs cell tabs~~ — done: **3.3 mm** pitch (y 2.35 / 5.65), tongue **1.50 mm** wide, centred on the pair.
5. Shell window for the F.Cu dock pads (High, verify).
6. ~~ESD + input protection on `/5V_IN`~~ — **dock-side** (accepted): TVS on the dock's pogo pins, PPTC + OVP keeping the dock ≤ 5.5 V open-circuit.
7. ~~Bend-transition vias~~ — closed, they are outside the mesh.
8. ~~Rules: set 0.075/0.075~~ — done.
9. Re-run DRC + ERC + netlist after 3–6 and re-pin the SHA in `pcb-v2.md`.

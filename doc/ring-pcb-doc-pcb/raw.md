# Ring PCB build - current plan (authoritative, 2026-10-18) + history below

## OPEN ITEMS / TODO (2026-10-22, after EFR32BG27 migration)

- [x] **Project promoted 2026-10-23.** `ring.kicad_sch`, `ring.kicad_pcb` and
      `ring.kicad_pro` now carry the BG27 design, the fab-aligned rules
      (0.05 / 0.05, via 0.35, microvia 0.30 / 0.10) and the routed board.
      Verified after promotion: **ERC 0 errors**, 48 footprints, U3 on B.Cu with 0 pads
      off-layer, `via_diameter`/`annular_width` 0, DRC 27 unconnected / 452 violations.
      `ring_bg27.*` archived to `_archive_sch/`; pre-swap backups
      `ring.kicad_sch.pre_bg27` and `ring.kicad_pcb.pre_bg27` retained.

### Correctness - must land before the next fab order
- [x] **IOVDD -> VCC (3.0 V)** in the schematic. IOVDD range is 1.175-3.8 V and the
      datasheet states AVDD/IOVDD have "no dependency with each other or any other
      supply pin". It was on DVDD (1.8 V) while the IMU, touch IC and I2C pull-ups
      are all 3.0 V -> 3.0 V logic into a 1.8 V I/O domain. **PCB pad 36 net still
      to be updated** (blocked while the router run owns the file).
- [x] **C64 (DECOUPLE) 100 nF -> 1.0 uF.** Datasheet: C_DECOUPLE = 1.0-2.75 uF,
      characterised with 1.0 uF X8L. 100 nF was 10x too small. PCB value pending.
- [ ] **Apply both to `ring_bg27.kicad_pcb`** once routing settles (U3 pad 36 net
      -> VCC, C64 value -> 1uF), then re-export the netlist and re-run ERC.

### Fab capability (checked 2026-10-22, from vendor capability pages)
- **0.075 / 0.075 mm: both houses do it.** JLCPCB FPC: 3/3 mil at 1/3 oz (18 um: 3.5/3.5);
  PCBWay: 3 mil standard, 2 mil (0.051) advanced "for part of the trace only".
- **0.05 / 0.05 mm:** JLCPCB calls it the *absolute limit - avoid if possible*; PCBWay
  2/2 mil but partial. Quote-form minimum for PCBWay is 0.06 mm.
- **0.025 / 0.025 mm: neither.** That is IC-substrate class (Avary, Mektec, NCAB
  advanced 0.020-0.025) - not a prototype FPC service. **Do not design to 0.025.**
- **0.2 mm microvias are below both fabs' minimum.** JLCPCB flex: 0.15/0.35 regular,
  0.10/0.30 extreme (hole/pad). PCBWay: ~0.25 mm pad on a 0.10 mm hole. So microvias
  are now **0.10 drill / 0.30 pad**.
- **Caveat on 0.4 mm-pitch via-in-pad:** a 0.30 mm via at a QFN pad centre still has
  0.15 mm to the neighbouring pad edge (dimensionally legal), but it protrudes ~0.05 mm
  past the 0.2 mm-wide pad on each side, so it is **not a true via-in-pad** (no pad to
  fill against). Treat it as a fab question, not a solved feature - or escape with
  0.05 mm traces between pads instead.
- **4-layer FPC thickness:** JLCPCB only 0.20/0.25/0.30/0.35/0.40/0.45 mm - **0.272 is
  not offered**; PCBWay's quote form allows 0.27.
- **Recommendation: quote PCBWay** for this build (0.075 global, 0.05 in the QFN fanout,
  0.27 mm, 0.10 mm laser vias where needed) and confirm 0.05 in their DFM review.
- **Project rules set to track 0.05 / clearance 0.05 / via 0.35 / microvia 0.30 / annular 0.10**
  on 2026-10-22, and the router constants now derive from the same table:

| parameter | fab floor (flex) | project rule | router |
|---|---|---|---|
| track width | 0.05 absolute (0.075 comfortable) | `min_track_width` 0.05 | `TRACK_W` 0.05 |
| clearance | 0.05 absolute (0.075 comfortable) | `min_clearance` 0.05 | `MARGIN` 0.10, `PAD_MARGIN` 0.08 |
| microvia | 0.10 drill / 0.30 pad, annular 0.10 | `min_microvia_diameter` 0.30, `min_microvia_drill` 0.10 | 0.30 / 0.10 |
| through via | 0.15-0.30 drill / 0.35-0.60 pad | `min_via_diameter` 0.35, `min_through_hole_diameter` 0.15 | `VIA_W/VIA_D` 0.60 / 0.30 |
| annular | 0.10 | `min_via_annular_width` 0.10 | derived from above |

  The rule is: **project rules = fab floor; router constants >= project rules.** If a
  router constant is ever lowered below the rule, DRC starts inventing phantom errors
  (this file has a 646-violation example of exactly that).
- **Measured: 0.075 clearance is not a routing target for this router.** With the path
  emission fixed, DRC at 0.075 gave 106 shorts / 105 clearance (tracks sit at ~0.065);
  at 0.05 it gave 103 / 111 until `PAD_MARGIN` was raised. The governing relation is
  `PAD_MARGIN >= track_half + clearance` (0.025 + 0.05 = 0.075, set to 0.08). Use 0.075
  as the **fab check** after hand-cleaning, not as the routing rule.

### Tuning / not yet determined
- [ ] **Antenna match C41 / C42 / L41 - all DNP, no values.** Pi network must be
      tuned with shell + potting + finger in place. Johanson reference for
      2450AT18A100: 2.7 nH series, 1.0 pF, 3.9 nH.
- [ ] **Touch electrode / MTSA / spacer - consolidated in the new section
      "Touch electrode / pad placement (2026-10-22)" below.** Open actions from it:
      fit the **MTSA divider (47 k / 100 k)** instead of the current short to GND (GND
      = maximum sensitivity, wrong for a 96 mm2 plate); build the plate on a carrier
      with a **0.7 mm spacer** over a solid ground that extends >=2 mm past it; confirm
      the **thumb-side/palm-side** placement; add the coplanar guard ring.
- [ ] **MTCH101 MTPM (pin 6) - tied to GND** = permanently low-power mode. Fine for
      a ring (current matters more than latency, ~75 ms response); move to VDD only
      if tap latency feels sluggish.
- [ ] **R71 = 39 R: IR LED current.** ~50 mA at 3.7 V (SFH4646 Vf ~1.55 V,
      Q1 Rds(on) ~0.4 ohm), ~45 mA at 3.3 V. For 70 mA use ~30 R. Rating is 70 mA.
- [ ] **R11 = 20 k: nPM1100 ICHG.** Datasheet table: 0 R 400 mA, 1.0 k 250 mA,
      1.5 k 200 mA, 2.7 k 150 mA, 12 k 50 mA, **27 k 20 mA (minimum)**. 20 k is
      ~28 mA by interpolation. Set from the *cell's* max charge rate (0.5-1C):
      a ~20-25 mAh cell wants 20 mA -> 27 k.
- [ ] **R2 = 10 k: NTC divider.** If the pack has no thermistor, charging will not
      start at all (nPM1100 EK note). Confirm BAT1 has a 10 k NTC (B ~3435) or fit
      a 10 k to simulate ~25 C.
- [ ] **R12 = 680 R: status LED D11** ~2.6 mA, cathode on nPM1100 **CHG (E4,
      open-drain, "enabled when battery is charging")** - already "charging only".
      ERR (E3) intentionally unconnected.
- [ ] **R51 / R52 = 4.7 k I2C pull-ups** to VCC - consistent once IOVDD = VCC.
      Re-check against bus capacitance at 400 kHz.
- [ ] **C60 10 uF / C61 4.7 uF in 0402**: check DC-bias derating at 1.8 V
      (typically -20..-40 %); consider 0603.
- [ ] **Y1 part selection**: 38.4 MHz, CL 8 pF, +/-10 ppm, low aging (BLE).
- [ ] **Touch electrode**: series R61 = 1 k matches the datasheet typical; final
      value depends on electrode area and overlay.

### Mechanical / RF (before tooling)
- [ ] **Non-conductive window in the shell over the antenna** (x 0-4.4), full wall
      thickness, no closed metal loop. A conductive shell shields regardless of
      clearance (below-cutoff waveguide at 2.45 GHz).
- [ ] Confirm **no metal-fill / carbon-fibre filament** in the printed shell.
- [ ] Consider turning the antenna keepout into an **L-shape** (keep 4.4 mm in x,
      narrow in y) and extending the In1 zone past x = 6.

### Routing
- [x] **2026-10-23: copper cleared for a manual pass.** All 589 tracks and 120 vias
      removed; zones refilled. Board is a clean, correctly-placed canvas.
- [x] **Placement fixed:** Y1 (was buried inside U3) moved to (13.2, 4.3) beside the
      XC pins; R13/R14/C13 unstacked (they had `VBAT_SENSE`-vs-GND pad overlaps);
      R51/R52 unstacked (they had `I2C_SCL`-vs-VCC overlaps); R71 cleared off Q1;
      L41/C41/C42 moved off ANT1's courtyard; U1 moved off L1.
- [x] **Deleted L31 + C39** from schematic and board - they were the nRF DCC tank, and
      their mid-node connected to nothing (VCC -> L31 -> [C39] -> GND, no load).
- [x] **U3 pads shortened 0.60 -> 0.55 mm** (radial centre 2.225): the QFN corner pads
      (1/40, 10/11, 20/21, 30/31) met at exactly one point, 0 mm clearance.
- [x] **Y1 crystal fixed (was shorted).** The project footprint numbered its pads
      1,1,2,2, so both crystal terminals landed on XC2 and the two case pads landed on
      XC1 - the crystal was shorted and the oscillator could never start. Now pads
      **1/3 = crystal (XC2 / XC1)** and **2/4 = case -> GND**; symbol changed to
      `Device:Crystal_GND24` with a GND label on the case pins; the project footprint
      was replaced with the official KiCad `Crystal_SMD_2016-4Pin_2.0x1.6mm`.
- [ ] **ANT1 orientation: decided 2026-10-23 to keep the ORIGINAL horizontal layout**
      (0 deg at (2.55, 1.25), x 0.18..4.88). The 90 deg rotation was tried and reverted:
      it changed the radiating axis and bought no length once the keepout stayed at 4.4.
- [x] **ANT1 pad 2 (NC) was tied to GND - fixed and KEPT.** Johanson 2450AT18A100
      terminal table: 1 = FEED, 2 = NC (mechanical anchor only). The `power:GND` symbol on
      that pin was removed from the schematic, a no-connect added, and the board pad's net
      cleared. GND copper at the antenna's far end would have detuned/short it.
- [x] **Antenna keepout**: **x 0..4.4, y 0..2.6** - reshaped from the full 8 mm band down to
      the radiator itself. Flags: pour **blocked**, tracks and vias **allowed**. The
      no-ground rule is about the plane, not the feed; blocking traces made the antenna
      physically unconnectable. Shrinking y also lets the ground pour return over most of
      the band, which the chip antenna needs as a counterpoise.
- [x] Match network at **y = 3.0** (outside the keepout): L41 (1.30), C41 (2.85),
      C42 (4.15). Still DNP - values must be tuned.
- [x] **Antenna cluster routed locally (2026-10-23, 0.2 mm tracks):**
      FEED `ANT1.1 -> L41.1` and `ANT1.1 -> C41.1`; `/ANT` `L41.2 -> (y 3.45) -> C42.1`
      routed around C41; GND via **0.30/0.10 microvias (F->In1)** in C41.2 and C42.2.
      **No track to U3.14** - deliberately left for the main routing pass. DRC: 0 electrical
      violations, unconnected 117 -> 114.
- [ ] Note: 0.2 mm is a placeholder feed width. A true 50 ohm line needs the width from
      the stackup impedance calculation (F.Cu / In1 reference over the PI).
- State after cleanup: **ERC 0 errors**; **0 same-layer pad overlaps**; **0 clearance
  violations**; 108 DRC violations remain but none are electrical
  (36 lib_footprint_mismatch, 33 courtyard-only overlaps <= 0.29 mm2, 34 silk,
  3 isolated zone islands, 1 zones_intersect, 1 text height). 118 unconnected items =
  the full set of connections to route.
- [ ] **Manual routing starting point:** fan out U3 radially on B.Cu, drop
      0.30/0.10 microvias to In2 just outside the pad ring, then route power, then
      short local nets, then the In2 long-haul, antenna feed last.
- [ ] Before fab: re-sync footprints from the library (`lib_footprint_mismatch` 36 is
      because the QFN library was edited after the board was built) and tidy the
      remaining courtyard overlaps.
- [ ] **Replan the QFN escape before any more routing.** The via-in-pad strategy is
      invalid: 0.2/0.1 microvias are below both fabs' minimum (0.30 mm pad on a 0.10 mm
      drill at JLCPCB; ~0.25 mm at PCBWay), so at 0.4 mm pitch the only legal escape is
      **0.05 mm traces between pads on B.Cu**. Drop the pre-placed 0.2 mm fanout vias and
      plan around that, or move to a coarser-pitch package.
- [ ] **Recommended next step:** interactive route in the KiCad GUI (28 connections plus
      the remaining shorts), then apply the 0.075 mm rule as a fab check. Alternative:
      0.025 mm grid (4x runtime, unproven at this density).
- [ ] Cleanup classes independent of routing: mask expansion (solder_mask_bridge),
      placement tidy (courtyards_overlap, 37 pre-existed), re-sync footprints from the
      library (lib_footprint_mismatch), silk clipping.


## Touch electrode / pad placement (consolidated 2026-10-22)

Supersedes the 2026-10-18 "touch electrode standoff" notes (kept below for history).
The electrode is no longer a pad on the FPC over U5: it is a **separate copper plate
under the casing**, so it consumes casing area, not board area. The FPC keeps only the
2-pad landing (`TouchFlexPad_2x10`: CX + GND) as the connection point.

### The electrode
- **8 x 12 mm = 96 mm2** copper plate, on the **thumb-reachable side** (palm side for an
  index-finger ring - verify against the intended finger before tooling).
- On a thin carrier (FPC tail preferred, or stamped Cu) bonded to the **inside of the
  outer casing**. Use an FPC tail soldered to the main board, not a flying wire - one
  joint, strain-relieved, potted.
- **Never ground the plate.** It connects only to MTI, through R61 = 1 k.
- Coplanar **GND guard ring** on the carrier around the plate, 0.5-1.0 mm gap, to clean up
  side-fringing from the hand.
- 12 mm of arc = ~73 deg of the 315 deg board. The old "4 mm / 24 deg" TP1 figures and the
  42.5 deg entries in the span table are superseded - update the span table.

### Make the plate one-sided (the rule that decides whether this works)
The plate's field terminates on the nearest conductor, so put a **solid ground closer to
the plate than the wearer's finger, but far enough that the outward field survives**:

```
thumb
casing wall          1-2 mm (keep near 1 mm if possible)
copper plate         96 mm2 on carrier
spacer               0.5-1.0 mm   <- the tuning dimension (0.7 mm nominal)
main FPC ground      solid In1 (+ In2), many stitching vias, extends >=2 mm past the plate
main FPC components
finger (inside ring)
```

| spacer to ground | plate->ground C | thumb dC (1.5 mm cover) | thumb share |
|---|---|---|---|
| 0.1-0.2 mm (plate on FPC over solid In1) | 15-30 pF | ~1.2 pF | 4-8 % (the "detects the finger all the time" case) |
| 0.3 mm | 8.5 pF | 1.2 pF | 13 % |
| **0.7 mm** | **3.6 pF** | **1.2 pF** | **~33 % (target)** |
| 1.5 mm | 1.7 pF | 1.2 pF | 42 %, but the inner finger reappears |

- The shield must be **>=2 mm larger than the plate on every side**, otherwise field lines
  fringe around its edge and the inner finger couples again.
- If the plate must stay on the main FPC: clear/hatch In1 and In2 under it, keep the guard
  ring, and rely on the MTCH101's automatic environmental compensation. Workable but
  weaker and fit-dependent - the separate plate is preferred.

### Spacer / materials
- Any **dimensionally stable, non-conductive** plastic: PETG, ABS, PC, POM, PLA. Bond or
  snap it so the 0.7 mm gap cannot change under finger pressure.
- **Avoid**: carbon- or metal-filled filament (lossy/conductive), compressible foam
  (gap drift walks the baseline), hygroscopic nylon where humidity swings matter.
- Pad-to-shell gap **<= 0.3 mm** (carried over from the 2026-10-18 analysis) - keep the
  plate close to the casing's inner surface.
- If the plate or spacer passes over U5, keep a **relief pocket >= 0.1 mm** so the QFN is
  not loaded.

### Electrical settings
- MTCH101: MTI <- plate (via R61 = 1 k); MTO -> `/TOUCH_INT`; VDD = VCC (3.0 V);
  VSS = GND; MTPM = GND (low power, ~75 ms - fine for tap).
- **MTSA = divider, not a short to GND.** Datasheet: VDD = *lowest* sensitivity, GND =
  *highest*. Build **47 k top to VDD / 100 k bottom to GND (~0.68 VCC)**; trim the top
  resistor (10 k -> 0.91 VDD if too hot, 100 k -> 0.5 VDD if too deaf). The current board
  ties MTSA to GND = maximum sensitivity, which is wrong for a 96 mm2 plate.
- Overlay: thumb dC = **1.6 pF at 1 mm**, **1.0 pF at 2 mm** of casing.
- Connection tail **< 20 mm**, routed away from the IR LED (D71/Q1) and the BG27 buck
  inductor (L2).
- Firmware: require `/TOUCH_INT` stable for **50-100 ms** before accepting a tap - this
  separates a deliberate thumb tap from the hand passing nearby more effectively than any
  analog setting.

### Legacy / history pointer
The 2026-10-18 decision (compliant 1.55 mm dielectric spacer, relief pocket over U5,
guard ring on the flex, no metal/conductive foam) was made for a **4 x 4 mm TP1 pad sitting
directly over the MTCH6102**. With the remote plate the numbers change as above; the parts
that still stand are: dielectric-only materials, no conductive foam, guard ring, relief
over U5, and the <= 0.3 mm pad-to-shell gap.

## CURRENT PLAN

### Key decisions (2026-10-19) - supersedes anything below that disagrees

| topic | decision | why |
|---|---|---|
| **charging** | **printed coil REMOVED**. Two pogo contact pads on **B.Cu** (finger/inner face) at **x = 35.2**, beside the cell connector (31.8) | coil was 16 mm of board and the dominant analog risk; contacts are a proven ring architecture (Motiv 5 ATM, Echo Loop 3 contacts) |
| **charging face** | **B.Cu = finger/inner face, F.Cu = outer** (owner-corrected). Contacts are B.Cu | the dock seats into the ring |
| **touch IC** | **MTCH101** (Microchip, SOT-23-6, 2.8 x 1.6 mm, In Production), 6 pads, **digital output, no I2C, no firmware driver** | replaces MTCH6102 (28-pad UQFN + I2C). IQS127D rejected: **EOL** |
| **touch gesture** | **gestures dropped** - tap/proximity only | 6-pin single channel |
| **touch electrode** | remote: `TouchFlexPad_2x10` (CX + GND) instead of the 16 mm2 pad; electrode on a separate shell FPC | MTCH101 has ATI, so added electrode-line capacitance self-compensates |
| **placement** | IMU cluster (U4, R13, R14, C13, R51, R52, R72) + J2 + TP2 moved to **x = 42-49** | clears the 12-18 mm "wall" of pads (fresh-route 81 -> 75) |
| **Y1** | moved to **(7.6, 4.2)**, directly below its XC1/XC2 pins; C35/C36/C38/C39/C40 shifted +1.6 mm in y | Y1 was at x=10.25 while its pins are top-left; its traces crossed the exit corridor |
| **design rules** | **0.05 mm track / 0.05 mm clearance**, WLCSP pads **0.2 mm**, microvia **0.2/0.1**, through via **0.45/0.3**, annular **0.05** | at 0.1/0.1 the 0.4 mm-pitch gaps are **mathematically closed** (0.4 - 0.2 = 0.2 mm gap vs 0.1 track + 2x0.1 clearance = 0.3 mm needed) |
| **router** | **project maze router** `code/router/ring_router.py` replaces Freerouting | Freerouting plateaued at 55-85 unconnected over 11 layout variants; the maze router reached **32/37 nets / 15 unconnected** on its first working run |

### MCU migration: nRF52832 WLCSP50 -> EFR32BG27 QFN40 (2026-10-21)

The nRF52832-CIAA (WLCSP50, 3.0 x 3.2, 0.4 mm pitch) was replaced by the
**EFR32BG27C140F768IM40-B** (QFN40, 5 x 5, 0.4 mm pitch, EP 3.5 mm) because the
fanout - not the die - was the routing bottleneck: 74 pads inside the 6-12 mm
band, 25 unconnected, and the router plateaued at 46 unconnected / 77 electrical
across every placement variant.

| item | decision |
|---|---|
| MCU | **EFR32BG27C140F768IM40-B**, single Cortex-M33 @76.8 MHz, 768 kB / 64 kB, buck DC-DC |
| rejected | nRF54L15 CSP47 (2.4 x 2.2, **0.30 mm pitch** - finer than the part being replaced) |
| crystal | **Y1 must be 38.4 MHz** (the nRF used 32 MHz). Value now `38.4MHz_CL8pF` |
| HFXO caps | **C35/C36 deleted** - BG27 has internal tunable HFXO load caps |
| 32 kHz | no LFXO footprint; internal LFRCO only |
| power | VREGVDD = VCC (3.0 V); internal buck: VREGSW -> **L2 2.2 uH** -> DVDD (1.8 V) |
| bulk/decoupling | **C60** 10 uF, **C61** 4.7 uF (DVDD); **C62** 100 nF (VREGVDD); **C63** 100 nF (PAVDD); **C64** 100 nF (DECOUPLE) |
| removed | C31-C34 (DEC1-4), C37/C38 (LFXO), Y2, C40, and the nRF DCC network |
| pin map | pins 1-8 PC00-PC07, 9/10 HFXTAL, 11 RESETn, 12 RFVDD, 13 RFVSS, 14 RF2G4_IO, 15 PAVDD, 16-20 PB04-PB00, 21-29 PA00-PA08, 30 DECOUPLE, 31 VREGSW, 32 VREGVDD, 33 VREGVSS, 34 DVDD, 35 AVDD, 36 IOVDD, 37-40 PD03-PD00, 0 = VSS EP |

Signal assignment after migration (unchanged intent):
`1 IMU_INT1, 2 IMU_INT2, 3 TOUCH_INT, 4 IR_PWM_DRIVE, 5 PMIC_SHIP, 7 I2C_SDA,
8 I2C_SCL, 9 XC1, 10 XC2, 11 RESET, 14 ANT, 20 VBAT_SENSE, 22 SWDCLK, 23 SWDIO`,
plus `12/15/34/35/36 DVDD, 13/33/0 GND, 30 DECOUPLE, 31 VREGSW, 32 VCC`.
16 spare pins (6, 16-19, 21, 24-29, 37-40) carry no-connect flags.

**Schematic status: ERC 0 errors** (`ring_bg27.kicad_sch`, warnings only:
off-grid pin pitch from the 1.905 mm symbol pitch, plus dead wire ends).

Layout notes for the QFN:
- U3 is on **B.Cu** (inner face), same as the old WLCSP - F.Cu sits against the
  solid In1 plane, so nothing can escape a 0.4 mm-pitch part from the front side.
- U3 at **(8.4, 3.0)**, courtyard 5.89 mm: 0.06..5.95 in y, clear of the 8 mm
  band edges and the 0..4.4 antenna keepout in x.
- Buck parts sit in the free top strip at y = 6.95 (C61/C60/C62/C63 at x =
  12.4/15.0/17.6/20.2, C64 at 22.0, L2 at 24.6).

**Two footprint bugs found and fixed** (both would have ruined the board):
1. The first QFN40 build had the pad **size swapped on the left/right rows**
   (0.6 mm long along a 0.4 mm pitch) -> 18 overlapping pads. Pads are 0.2
   (across pitch) x 0.6 (radial), centred at 2.2 mm.
2. Pins **11-20 were on the top and 31-40 on the bottom**. Correct QFN40
   numbering is CCW from the pin-1 top-left corner: 1-10 left (top->bottom),
   11-20 bottom (left->right), 21-30 right (bottom->top), 31-40 top (right->left).
   Rebuilt and verified: 41 pads, 0 overlaps.

**Router finding (0.4 mm pitch):** pads were marked with the same 0.10 mm margin
as tracks, so at 0.4 mm pitch two neighbouring pads shared a boundary grid cell
(0.2 + 2 x 0.10 = 0.40) and fought over it - A* failed with
`goal val=<other net> net=<this net>`. `ring_router.py` now uses
**`PAD_MARGIN = 0.06`** for pad marking (tracks/vias keep 0.10). A 0.05 mm track
plus 0.05 mm clearance needs 0.15 mm in a 0.20 mm gap, so the inter-pad channel
is real, but only with sub-grid alignment; via-in-pad (0.2/0.1, In2<->B) is the
intended escape for this package.

**Second router bug (same class, found 2026-10-21):** the via keepout mask was
built with the *through*-via radius (0.33 mm) for every pad. At 0.4 mm pitch the
neighbours fall inside that radius, so `VMASK & ~(1 << net)` was always non-zero
and **no layer change was ever legal at a QFN pad** - the array could not fan out
at all and every net touching it failed. Added `VMASK_MICRO` (0.16 mm) used for
fine-region In2<->B microvias.

Observed progression on the untouched board (600 s, one seed each):
`7 routed / 27 failed` -> `12/22` (pad margin) -> `17/17` (microvia mask) ->
`18/16` (seed). Remaining failures are still concentrated at the MCU, so the next
lever is a pre-placed fanout (one 0.2/0.1 via per pad) rather than more A* tuning.

**Third instance of the same bug (2026-10-22):** `via_block` (the "don't drop a
via next to another via" set) used `VIA_KEEPOUT = 0.50` for *every* via. At
0.4 mm pitch one 0.2 mm microvia therefore blocks all of its neighbours, so even
with the pad and via masks fixed the array still cannot fan out vertically -
which shows up as `astar exhausted` (sealed) rather than a goal rejection. The
keepout is now scaled per via: `0.25 if width <= 0.30 else 0.50`.

**Lesson to carry forward:** in a grid maze router, *every* clearance constant
(track, pad, via mask, via-via keepout) must be per-feature-class. A single
global number tuned for 0.45 mm through vias makes 0.4 mm-pitch parts silently
unroutable, and the failure looks like a placement problem rather than a
router-configuration problem.

**Root cause of the flat 17/17 (2026-10-22):** the hand-built QFN40 footprint had
been created with `PAD.SetLayerSet(LSET.AllCuMask())`, i.e. **SMD pads on all four
copper layers**. That is both a fab defect (every pad shorts to In1/In2) and the
reason every router fix did nothing: the diagnostic
(`--diag`, prints FINE/VMASK/via_block/occ per layer at U3.1) showed
`layers=[0]` on a footprint that is on B.Cu, with the pad marked on every layer.
After forcing the pads to a single layer (`LSET` with `B.Cu` only) the pad reports
`layers=[2]` and the B<->In2 fanout becomes legal.

API notes for the fix (KiCad 10 / pcbnew):
- `PAD.SetLayer()` is a no-op for SMD pads; use
  `ls = pcbnew.LSET(); ls.AddLayer(pcbnew.B_Cu); p.SetLayerSet(ls)`.
- `board.Remove(fp)` (not `fp.Remove(board)`), and re-load the file afterwards to
  assert pad layers - a crashed script can leave "footprint on B, pads on F".

**Fifth finding - `VOK` was never populated (2026-10-22).** The router's docstring
promises "existing fanout microvias are treated as same-net cells", and the code has
`if (i, j, net) in VOK: pass`, but nothing ever added to `VOK`. Pre-placing 40
microvias in the QFN pads therefore had no effect: A* still could not change layers
at them, and the end-of-run dangling-via prune deleted 38 of the 40. Fixed by
populating `VOK` from existing In2<->B microvias and skipping `via_block`/mask checks
at those cells. Result: still 19/34 - so the QFN escape was **not** the binding
constraint.

**The project rules did not match the router's rules (2026-10-22).** `ring_bg27.kicad_pro`
carried `min_track_width 0.10`, `min_clearance 0.10`, `min_via_diameter 0.25` while the
router works to 0.05 / 0.05 / 0.20. DRC was therefore grading every routed track as
too thin and every legal 0.05 gap as a short: 646 violations. With the rules set to
0.05 / 0.05 / 0.20 the count drops to 495 and `track_width` goes to zero. **Always
check the .kicad_pro rules against the router constants before believing a DRC
report** - a mismatched rule file invents hundreds of phantom errors.

**Corner cutting (2026-10-22).** The A* neighbour loop allowed diagonal steps without
checking the two orthogonal side cells, so a track could pass a pad corner at ~0.05 mm
and DRC reported it as a short. Added the standard rule: a diagonal step requires both
side cells to be free (or same-net).

**Seventh finding - the path was written out as a chord (2026-10-22).** The track writer
took the first and last cell of each same-layer run and emitted **one straight segment
between them**:

```python
t.SetStart(emit[0]); t.SetEnd(emit[-1])      # WRONG for a staircase path
```

An A* path is a staircase, so this draws a line straight through pads, vias and other
nets: 64 `shorting_items`, 30 `tracks_crossing`, and absurd 40 mm "straight runs" on
B.Cu that visibly crossed GND vias. This is the single largest defect found in the
router - and it was invisible from the net counts. Fixed by emitting one segment per
constant-direction run (`_emit_run`), merging only genuinely collinear steps.

**Sixth finding - copper added after the grid build is invisible (2026-10-22).** The
GND pre-stitch creates one via per ground pad *after* the occupancy/via masks are
built, and those vias were never marked into the grid. A* therefore treated them as
empty space and routed tracks straight through them: 65 `shorting_items`, all of the
form "Micro via [GND] | Track [<other net>]". Fixed by `mark_disc`-ing each new stitch
via on all routing layers and setting `via_block` around it when it is created. Rule:
**any copper the router adds must be written back into the occupancy model in the same
pass**, or the next net will happily cross it.

### Geometry
- Ring size 9, R9.45 at the band neutral axis (circumference 59.4 mm).
- **PCB 0-52 mm of arc (315 deg), 8 mm wide.** Cell **34.2-59.6** (25.4 x 8 x 1.7, curved) closes the
  loop: it overhangs the board and its far end forms the seam, hidden under the cell.
- The **cell is bonded to the shell, not to the flex**, so the flex is free to conform.
- Antenna keepout **0-4.4 mm on all copper layers**; the RF feed enters at 4.4-6.

### Stackup
- **4 layers everywhere**: PI flex 0.272 mm, 18 um Cu. **In1 = solid GND plane**, In2 = signal.
- No 2-layer windows. With Method B the board is *pressed* to R9, not bent unsupported, so 4 layers
  everywhere is acceptable (1.44 % one-time, fully supported).
- **In1 is a solid GND plane** (verified: 0 signal tracks). Zones: 6-12.2, 16-34.2 and 34.2-51.2
  (the last is the freed coil region).
- **Bend feasibility, vendor-confirmed**: [JLCPCB](https://jlcpcb.com/blog/flexible-pcb-bend-radius#:~:text=multilayer%20static%20bends) 12x thickness static multilayer (3.26 mm; 4.24 mm with
  30 % safety) and [PCBWay](https://www.pcbway.com/fpc-rigid-flex-pcb/flex-pcb.html#:~:text=Min.%20bend%20radius%20of%20multi) 10-15x (2.72-4.08 mm). R9.45 gives **2.2-3.5x margin** on a 0.272 mm flex.
  ED copper is acceptable for a static bend; RA preferred. See `flex-bend-rules.md`.- **Rigid / bonded**: 34.2-50 (printed coil) - must never flex.
- Component-free relief only: 0-6 (antenna keepout) and 12.2-16.

### Construction - METHOD B (decided 2026-10-18)
1. Assemble flat (SMT + reflow, all parts) - WLCSP cannot be placed on a curve.
2. Lay the board into the **lower half of a two-part R9 mould**.
3. Close the upper half (or vacuum-bag) so every square millimetre presses onto R9.
4. Pot with low-stress resin; cure <=60 C so the cell is not thermally stressed.
5. Demould. The cured resin is the structure; the PCB is no longer the load path.

- **Method A rejected** (roll into a one-piece sleeve): rolling puts all the angle into the gaps -
  a 6 mm rib between 4 mm gaps raises local strain 1.44 % -> ~3.6 %, and a smooth ring would need
  ~6 clear bands (~24-30 mm) that the 34 mm chain cannot give.
- **Why ribs are harmless here**: pressure conforms every element to the same R9; nothing bends
  locally. Ribs only matter in bending mode.
- **Why 4 layers is fine**: potting carries the per-package differentials - 0402 0.013 mm,
  U3 WLCSP 0.119 mm, U5 QFN 0.292 mm. Unpotted, U3/U5 joints would fatigue.
- Mould must support U5/U3 flat during cure and must not form the coil region 34.2-50.

### Electrical
- **nPM1100** charger + 3.0 V buck + ship mode. Charge current **15 mA** (0.68 C), `R11` = 20 kOhm 1 %.
- **Charging: pogo contacts, no coil.** `POGO1` on **B.Cu** at x = 35.2 (VBUS at y 1.8, GND at y 6.2,
  2.4 mm pads): GND is a 0.60/0.30 through via into the In1 plane; VBUS runs on In2 to the charger.
  The whole 34.2-50 region is now free (In1 plane extended over it, no components yet).
- Antenna: `ANT1` 2450AT18A100 + DNP matching C41/C42/L41.
- Battery sense: 1 MOhm/1 MOhm + 100 nF -> P0.05/AIN3 (`VBAT_SENSE`).
- Touch: **MTCH101** (SOT-23-6) with a **remote electrode** on a 2-pad flex landing
  (`TouchFlexPad_2x10`: CX + GND) at the old TP1 position. Tap/proximity only - no gestures.
  Wiring: MTI <- electrode, MTO -> `/TOUCH_INT`, VDD <- VCC, VSS/MTSA/MTPM -> GND.

### Current state (2026-10-19)
- **53 footprints**, merged best-of layout: MTCH101 touch, pogo contacts on B.Cu, Y1 beside its pins,
  IMU cluster at 42-49, coil removed, In1 plane solid (6-12.2 / 16-34.2 / 34.2-51.2).
- **Maze-router result** (`code/router/ring_router.py`): **32/37 nets routed, 15 unconnected** at
  0.05 mm rules - the best result the project has had (Freerouting's best: 55).
- DRC on that output is **not yet clean**: ~1,000 violations, dominated by via geometry
  (hole_clearance / hole_to_hole / via_diameter), solder-mask bridges and shorts. The first pass
  used a 0.05 mm margin where 0.075 was needed, and vias were not keepout-spaced; both are being
  fixed in the router, not by hand.
- The board is **not fab-ready** until the router's DRC is clean.

### Sources (checked 2026-10-18; tabled + refreshed 2026-10-24)

Row-per-source. "Applies to" maps each source to the refdes it constrains on the
**current** `ring.kicad_pcb` / `ring.kicad_sch` (**46 footprints** on the live board,
EFR32BG27 + MTCH101; scan via `_scan/extract.py` + `_scan/geometry.py`).

#### Fabrication / flex

| Source | Fact taken from it | Applies to | Status |
|---|---|---|---|
| [JLCPCB — Choosing the Right Bend Radius](https://jlcpcb.com/blog/flexible-pcb-bend-radius#:~:text=multilayer%20static%20bends) | IPC-2223 static multilayer bend = **12x total flex thickness**, +20-30 % safety advised. [via-to-bend clearance](https://jlcpcb.com/blog/flexible-pcb-bend-radius#:~:text=Via-to-bend-zone%20clearance) **1.0 mm static / 1.5 mm dynamic**. [No solid pours in bends](https://jlcpcb.com/blog/flexible-pcb-bend-radius#:~:text=solid%20copper%20pours%20in%20the%20bend) → cross-hatch. [RA or ED acceptable for static](https://jlcpcb.com/blog/flexible-pcb-bend-radius#:~:text=Copper%20type) (RA only for dynamic). 1-4 layer FPC, PI 25/50 um, 100 % adhesiveless. | flex zones 0-6 / 12.2-16 | current |
| [PCBWay flex capability](https://www.pcbway.com/fpc-rigid-flex-pcb/flex-pcb.html#:~:text=Min.%20bend%20radius%20of%20multi) | min bend radius multilayer **10-15x board thickness**; double-layer 7-10x. | flex zones | current |
| [JLCPCB FPC capability](https://jlcpcb.com/blog/flexible-pcb-bend-radius) (via `### Fab capability`, checked 2026-10-22) | 0.075/0.075 mm both houses; **0.05/0.05 = JLCPCB absolute limit**, PCBWay 2/2 mil but partial; **0.025/0.025 = neither** (IC-substrate class). | whole board, design rules | current |

#### Semiconductors (live BOM)

| Ref | Source | Fact taken from it | Status |
|---|---|---|---|
| U1 | [Nordic nPM1100 product specification (official)](https://docs.nordicsemi.com/r/bundle/ps_npm1100) · [hardware guidelines nWP-040](https://www.nordicsemi.com/-/media/Software-and-other-downloads/Product-Briefs/nwp_040.pdf) · [Octopart mirror PDF](https://datasheet.octopart.com/NPM1100-QDAB-R-Nordic-Semiconductor-datasheet-189103467.pdf#:~:text=1.5%20k) | charge current 200 mA at 1.5 kOhm ICHG → `R11` = 300 / I_mA = **20 kOhm for 15 mA**; input 4.1-6.7 V; **WLCSP-25, 2.075 x 2.075 mm** ball grid. | current — `R11` = 20k on board ✓, U1 footprint `WLCSP-25_2.075x2.075mm` matches |
| U3 | [Silicon Labs EFR32BG27 datasheet](https://www.silabs.com/documents/public/data-sheets/efr32bg27-datasheet.pdf) | QFN40 5x5 P0.4, EP **3.70 mm** (land 3.85); IOVDD 1.175-3.8 V; C_DECOUPLE 1.0-2.75 uF; internal HFXO load caps. | **2026-10-21** — footprint rebuilt to the DS land 2026-10-24; pin map in `### MCU migration` |
| U4 | [Bosch BMI270 datasheet BST-BMI270-DS000](https://www.bosch-sensortec.com/media/boschsensortec/downloads/datasheets/bst-bmi270-ds000.pdf) · [product page](https://www.bosch-sensortec.com/en/products/motion-sensors/imus/bmi270) | **LGA-14, 2.5 x 3.0 x 0.83 mm, 0.5 mm pitch**; VDD 1.71-3.6 V, VDDIO 1.2-3.6 V. | current — footprint `Bosch_LGA-14_3x2.5mm_P0.5mm` matches |
| U5 | [Microchip MTCH101 datasheet, DS40001664C](https://ww1.microchip.com/downloads/aemDocuments/documents/OTH/ProductDocuments/DataSheets/MTCH101-Single-Channel-Proximity-Detector-DS40001664C.pdf) | single-channel proximity detector, **SOT-23-6, 2.8 x 1.6 mm, 0.95 mm pitch**, digital output, on-chip ATI (self-compensates added electrode capacitance). | **replaces MTCH6102** (28-pad UQFN + I2C) per 2026-10-19 touch decision |
| Q1 | [Diodes Inc DMG1012UW datasheet DS31859](https://www.diodes.com/datasheet/download/DMG1012UW.pdf) | N-ch MOSFET, **SOT-323**, 0.65 mm pitch; DS31859 Rev 6 suggested land **C 0.650 / G 1.300 / X 0.470 / Y 0.600 / Y1 2.500**. Pin 1 = Gate, 2 = Source (same side), 3 = Drain. | current — PCB footprint `SOT-323_SC-70` correct; **schematic fixed 2026-10-24**: symbol rebuilt as `kinesis_smart_ring:DMG1012UW` with the DMG1012UW datasheet/MPN. See [§Footprint audit findings](#footprint-audit-findings-2026-10-24) |
| D71 | [ams OSRAM SFH 4646 datasheet v1.11](https://look.ams-osram.com/m/eecc8ebf73fb31d/original/SFH-4646.pdf) · [product page](https://ams-osram.com/products/leds/ir-leds/osram-midled-sfh-4646) | MIDLED sidelooker, **3.1 x 2.25 x 1.6 mm**, 940 nm narrow beam (used to sanity-check the 3D model scale). | current |
| ANT1 | [Johanson 2450AT18A100 / 2450AT18A0100001E](https://www.johansontechnology.com/products/antennas/rf-antennas/2450at18a0100001e) · [Johanson antenna handbook](https://www.johansontechnology.com/docs/4565/johanson-antenna-handbook.pdf) | 2.4 GHz mini chip antenna; matched with 1-3 L/C, tune on the populated PCB. | current — ⚠️ legacy P/N `2450AT18A100` superseded by `2450AT18A0100001E`; **land rebuilt 2026-10-24** to 1.6 x 1.6 @ ±1.3 (overall 4.2) with a feed-end silk marker — see audit |
| DZ1 | [Nexperia BZX585-C5V6 (SOD523)](https://www.nexperia.com/product/BZX585-C5V6-Q) | 5.6 V zener in **SOD-523**. | ✅ **fixed 2026-10-24** — value is now `BZX585-C5V6`; footprint `D_SOD-523` unchanged. See [§Footprint audit findings](#footprint-audit-findings-2026-10-24) |
| BAT1 | [Grepow curved LiPo](https://www.grepow.com/shaped-battery/curved-battery.html) | **GRP1507030**: 3.8 V, 24 mAh, 1.5 x 7 x 30 mm, 3C. | current — value string says 22 mAh / 25.4 x 8 x 1.7; confirm against the R9 cell |

#### Reference designs

| Source | Fact taken from it | Status |
|---|---|---|
| [Open Ring (GitHub)](https://github.com/stawiski/open-ring) | reference architecture: DA14531 + BQ25125 + SAML10, coil on pads, cell over a component-free PCB section. | **partly superseded** — this design is now EFR32BG27 QFN40 + nPM1100, and the **printed coil was removed** in favour of two B.Cu pogo contacts (2026-10-19) |

> **Removed as stale:** the MTCH6102 datasheet (DS40001750A) row. MTCH6102 was dropped
> when the touch IC moved to MTCH101; kept only here as provenance.

### Footprint audit findings (2026-10-24)

**Rev 2 - U3 and DZ1 fixed.** Rev 1 was taken against the board saved at 09:23. The board was
saved again at 10:23 by a footprint refresh that corrected U1/U4/U5 but inverted U3, so rev 1's
finding 1 no longer described the live file. Rev 2 re-read the live `ring.kicad_pcb` /
`ring.kicad_sch` (46 footprints, 46 symbols), `lib/Library.pretty`, installed KiCad 10 stock
footprints and the vendor datasheets. Pads were read with `pcbnew` 10.0 (absolute position,
size, layer set), board-vs-library with a mirror-aware comparator (`_scan/drift.py` is **not**
mirror-aware and reports every back-side part as "stale"), and DRC with
`kicad-cli pcb drc --severity-all`.

**Live state after this pass:** 46 footprints (not 48/53); U3 rebuilt and moved; DZ1 value
fixed. **DRC 282 -> 70 -> 62 violations, 0 electrical, 108 unconnected** (the last 8 connections
closed when the board net rename kept the 3V/SWD tracks the owner had drawn). The 70 left are 31 `courtyards_overlap`,
23 `silk_over_copper`, 9 `silk_overlap`, 2 `isolated_copper`, 2 `silk_edge_clearance`,
1 `zones_intersect`, 1 `lib_footprint_mismatch` (U3 note below), 1 `text_height`. Unconnected
is unchanged at 113 (tracks are deliberately absent). All zones are on In1.Cu, so the U3 pad
change needs no zone refill.

#### Fixed in this pass

| Ref | Defect | Fix applied | Verified after |
|---|---|---|---|
| **U3** | All **41 pads on F.Cu** while the body was on B.Cu; **no paste apertures**; mask on both sides. Root cause: the library footprint declared `(layer "F.Cu")` but carried `(layers "*.Mask" "B.Cu")` on every pad, so flipping it onto the back put the copper on the front. | Library footprint rebuilt as a normal F.Cu footprint (`F.Cu`/`F.Paste`/`F.Mask`). Placed instance refreshed with KiCad's own Update Footprints from Library (one undo step); layer, rotation and **pad nets preserved**. | 41/41 pads on B.Cu, 41/41 with B.Paste, B.Mask only. DRC `padstack` 41 -> 0. |
| **U3** | Land not per datasheet, and four corner pairs touching at **0.000 mm**: 0.20 x 0.60 pads at radial 2.20, EP 3.5. | Rebuilt to **EFR32BG27 datasheet Rev 1.3 Table 8.2**: pads **0.22 x 0.74**, inner-edge span **4.25** (centre **2.495**), EP land **3.85**, e 0.40, R 0.11. U3 moved **y 3.00 -> 3.22** to keep 0.35 mm copper-to-edge with the longer pads. Pin-1 silk dot, 5.0 mm F.Fab body with chamfer, courtyard 3.10. | corner gaps **0.304 mm** (was 0.000); copper-to-edge **0.355 mm**; EP 3.85. DRC `clearance` 4 -> 0. Pad 36 still VCC. |
| **DZ1** | Value `BZT52C5V6` is a SOD-123 part on the SOD-523 land. | Value changed to **BZX585-C5V6** in schematic and PCB; footprint unchanged (`D_SOD-523`, 2 x 0.6 x 0.7 @ ±0.7 = stock). | value and land now agree with the Sources row |
| **ANT1** | Land was not the Johanson land (2 x 1.2 x 1.8 @ ±1.45, overall 4.1) and had no feed-end marker; the description named the wrong family (`2450AT43F0100`). | Library footprint rebuilt to the Johanson DS p.1 land: **2 pads 1.6 x 1.6 @ ±1.3 (overall 4.2)**, terminal 1 = feed, 2 = NC; filled silk dot at the feed end (the U-shaped silk is closed at the feed, open at the NC end); description corrected to `2450AT18A100 / 2450AT18A0100001E`. | pads 1.6 x 1.6 at x 1.25 / 3.85 (span 4.2); pad 1 net `Net-(ANT1-FEED)` and pad 2 NC preserved; DRC clean for ANT1 |
| **U1 / U3 / U4 / Q1 / Y1** | Datasheet/description fields were stale: U1 pointed at a TI TPS782, Q1 at AO3400A, Y1 at the BG27 datasheet, U4 was empty, U3's description said "Cortex-M4, QFN-48". | Datasheets and descriptions repointed to the actual parts (U1 Nordic nPM1100, Q1 Diodes DMG1012UW DS31859, Y1 Epson Q22FA12800147, U4 Bosch BMI270, U3 Cortex-M33 QFN-40). Q1's symbol was rebuilt as `kinesis_smart_ring:DMG1012UW` (same Q_NMOS_GSD geometry, so nothing moved) and the schematic cache updated. | ERC back to **0 errors / 58 warnings** (same warning set as before) |

> **U3 `lib_footprint_mismatch`.** One warning remains after the refresh. The placed instance
> is geometrically identical to the library, flipped for the back side (verified pad by pad:
> 41/41 same size and position, B.Cu / B.Paste). It is a KiCad comparison artefact for a
> library footprint placed on the opposite side, not a fabrication difference. The library-refresh
> planner still reports a pad/graphics delta for this flipped instance on every dry run, so
> the warning is expected to persist; the geometry it writes is the same.
>
> **Two claims in OPEN ITEMS are wrong and were overtaken:** "U3 on B.Cu with 0 pads
> off-layer" (it had 41 on F.Cu) and "U3 pads shortened 0.60 -> 0.55, radial centre 2.225"
> (never present in either file; both were 0.60 / 2.20). The rebuild to the datasheet land
> supersedes the 0.55 workaround. IOVDD = VCC on pad 36 and C64 = 1 uF **are** present in the
> live board (the two "pending" items in OPEN ITEMS are done).

#### Schematic cleanup (2026-10-24)

Read + cleanup pass on `ring.kicad_sch` (Eeschema closed, live viewer open). **ERC 0 errors**;
warnings **58 -> 39** (34 `endpoint_off_grid` from the U3 symbol's 1.905 mm pin pitch, 5 residual
sub-0.1 mm wire fragments). The netlist is pin-for-pin unchanged (54 nets) after removing the
dead copper.

**Connectivity read (the DVDD/GND question):** every supply pin of a rail is on one net. U3
12/15/34/35 = one 1.8 V net (8 nodes incl. L2, C60, C61, C63); U3 0/13/33 = GND (44 nodes);
U4 5/8/12 = 3 V, U4 1/6/7 = GND; U5 2/3/6 = GND; U1's five ground pins all GND. No split rail.

**Fixed:**
- Removed **17 dead wire stubs** and **5 floating power symbols** at the top of box 5
  (`#PWR021/022/024/008/016`). Orphans 0, single-pin nets 0.
- `PMIC_SHIP` (U3.5) was a 1-pin net: label deleted, **no-connect** added. SHPACT stays tied to
  GND, so firmware ship mode is still unavailable (wire U3.5 -> SHPACT if it is wanted).
- Rails converted to native power symbols with **visible voltage values**: `VCC` -> **3V**,
  `DVDD` -> **1.8V**, `+3.7V_BAT` -> **3.8V**, `5V_VBUS` -> **5V**; `GND` labels -> GND symbols;
  PWR_FLAG value texts hidden; U3 reference/value and Y1 value re-seated; box 5 title corrected
  (Y2 removed). Net names are now **3V / 1.8V / 3.8V / 5V**.

**PCB net rename + relink (done 2026-10-24, board closed):** the four nets were renamed in
`ring.kicad_pcb` (`VCC` -> `3V`, `/DVDD` -> `1.8V`, `/+3.7V_BAT` -> `3.8V`, `/5V_VBUS` -> `5V`),
U3.5's `/PMIC_SHIP` net was cleared, **14 footprint symbol paths** were re-linked (U3, U5, U1,
BAT1, C5, C6, C60-C64, DZ1, J1, L1/L2, TP1 - the hand-added ones had missing or stale paths) and
DZ1's library id aligned to `Library:D_SOD-523`. The rename also retagged the 6 tracks already on
3V and the 4 on SWD, so **no copper was lost**; unconnected fell 113 -> 108. **DRC 62 / 0
electrical / parity clean.** `update_pcb_from_schematic` is no longer needed for the rename.

**J2 (SWD pogo) relocated - 2026-10-24:** J2 sat at (5.5, 4.5) rot 90 with its 4 x O1.0 pads
0.33 mm from the antenna match (C42's pad on the *opposite* face, i.e. 0.27 mm away through the
dielectric), straddling the 0-6 mm bend / antenna-feed corridor, and 0.05 mm inside U3's
courtyard. It is now at **(9.35, 7.15), rotation 180, B.Cu** - one row in the free strip between
U3's courtyard (bottom 6.345) and the board edge. Pads L->R: **4 GND 7.445, 3 SWDIO 8.715,
2 SWDCLK 9.985, 1 3V 11.255**. Pad field 0.35 mm from the edge; copper gap to U3's pads
**0.565 mm**; courtyard gap to U3 **0.28 mm** after trimming J2's courtyard to the 1.0 mm pad
field; **4.34 mm** to ANT1's courtyard (was 0.33 mm) and 2.3 / 3.8 mm clear of the antenna
keepout; fully outside both hinge zones (x 6.67-12.03). Rotation 180 puts SWDIO on the left,
matching U3's pin order, so the pair fans out on B.Cu with no crossing.

**J2 fan-out + board-wide courtyard/DRC cleanup - 2026-10-24 (board closed, pcbnew):**
- J2 routed: SWDCLK lane x 6.35 -> y 6.35 -> pad 2; SWDIO lane x 6.15 -> y 6.50 -> pad 3 (both
  above the pad row, no crossings); GND pad -> 0.6/0.3 through via at (5.70, 7.15) into the In1
  pour; 3V pad -> 0.30/0.10 B->In2 microvia, In2 run x 11.255 -> 7.95 -> up to y 0.40, microvia,
  B.Cu stub into U3.32. All four pogo pads are connected; no J2 item in the unconnected list.
- **Power cluster repacked** (was seven 0.65-0.88 mm pitches with 0.75-0.99 mm courtyards, i.e.
  24 overlapping pairs): R2 (25.95, 0.78), R3 (27.65, 0.78), R11 (29.35, 0.78), R12 (25.94, 3.24),
  C12 (28.10, 3.24), C1 (25.94, 4.48), C3 (28.10, 4.48), C2 (25.85, 5.60), C4 (27.55, 5.60),
  C5 (29.25, 5.60), C6 (29.35, 1.95); every gap >= 0.25 mm, D11 left where it was (LED window).
- C63 -> x 20.80, C64 -> x 22.93 (were 1.80 mm apart with 1.88 mm courtyards); C51 -> y 1.86
  (clear of C52); **C41 -> x 3.23, C42 -> x 4.94** so the DNP match network clears L41, with the
  /ANT and Net-(ANT1-FEED) traces and the two GND microvias moved with them (0.4 / 0.8 mm, ~0.5 %
  of a 2.4 GHz wavelength - re-tune on the populated board as planned).
- In1 GND zone 34.2-50 given **priority 1** (it shared an edge with the 16-34.2 pour: zones_intersect
  error + 2 isolated_copper warnings). **GND stitching added**: 0.6/0.3 through via in J1.2
  (36, 1.8) and at (30.40, 2.87) tied to U1.D5 - both In1 pours are now on the GND net.
- Silk: the three board-level F.SilkS section lines (x 13.15 / 16.95 / 51.40) moved to
  **Dwgs.User**; reference text hidden on D11, DZ1, L2, Q1, U3, L1, J2, TP1 (each sat on another
  part's pads); the six back-side refs (U4, TP2, Y1, U1, U5, J1) set **mirror**; J1's silk +
  courtyard pulled inside the 0-8 mm outline; BAT1's pin-1 dot deleted (it sat on pad 1 and, after
  the repack, on C6). Library copies of J2/J1/BAT1 updated to match.
- **DRC 71 -> 1 violation, 0 errors, 0 electrical, 106 unconnected, parity clean.** The single
  remaining item is the pre-existing `lib_footprint_mismatch` on U3 (the placed part is mirrored
  to B.Cu with 180 deg local pad rotations; geometry matches the library land).

**Still open:**
- **U3's symbol pin pitch is 1.905 mm**, so every other pin is off-grid - this is the 34 remaining
  ERC warnings. A fully §12 pass needs the symbol rebuilt at 2.54 mm and box 5 redrawn; the U3
  pin-field rail nodes are still labels (the arrows sit at the caps/L2 because 1.905 mm pitch is
  too tight for per-pin power symbols).
- Signal nets between stage boxes are still label pairs, not the continuous wires §12 requires.
  The full box-5 redraw is the remaining work.
- **U5 has no local 100 nF** decoupling (MTCH101 typical circuit has one) and **R2 10 k sits in
  parallel with BAT1's NTC pad** - wrong if the pack has an NTC.

#### Open items (not applied)

| # | Sev | Ref | Problem | Evidence | Fix |
|---|---|---|---|---|---|
| 1 | check | **BAT1** | 3 pads (VBAT/GND/NTC) on the Sources cell (GRP1507030, 2-terminal); body 25.4 x 8 / 22 mAh vs vendor **30 x 7 mm / 24 mAh**. The value string `Curved_22mAh_R9_25.4x8x1.7` still encodes the old envelope. | pads 3.0 x 2.0 at x 31.8, y 1.8/4.0/6.2; F.Fab 34.2-59.6 | confirm the real cell's terminations + NTC and update the footprint/value before ordering |
| 2 | check | **D11 / R12** | White 0402 LED (Vf ~2.85 V) with R12 = 680 R from +BAT (3.7 V) gives **~1.25 mA**, not the ~2.6 mA the value was chosen for (that assumed a ~1.8 V red LED). | BOM + ohms law | use a red LED or R12 ~ 330 R for ~2.5 mA |
| 3 | check | **C1 / C3** | 22 uF 0402 is only available as **6.3 V X5R** (C105226); at 3.0 V the DC-bias derating is significant (typ. -50 %). | LCSC DB | acceptable for decoupling; use 0603 if the full 22 uF matters |

#### BOM / LCSC assignment (2026-10-24)

Every symbol now carries `MPN` and `LCSC` fields. **Four pre-existing LCSC codes were wrong
parts** and were replaced: U1 `C45741` was a **TPS78230**, U3 `C509405` was the **nRF52832-CIAA**,
U5 `C637766` was the **MTCH6102**, and Y1 `C113671` was a **32 MHz 3.2 x 2.5 crystal**. The old
codes had survived the BG27/MTCH101 swap. `J1/J2/TP1/TP2` are bare PCB features (no part),
`C41/C42/L41` are DNP, and `BAT1` is a custom cell - those four+three+one have no LCSC by design.
BOM export: `kicad-cli sch export bom --fields Reference,Value,Footprint,MPN,LCSC,Datasheet`.

| Ref | Value | MPN | LCSC | Package |
|---|---|---|---|---|
| U1 | nPM1100-CAAA | NPM1100-CAAA-E-R | C5200749 | WLCSP-25 / BGA-25 |
| U3 | EFR32BG27C140F768IM40-B | EFR32BG27C140F768IM40-B | C25139433 | QFN-40 5x5 |
| U4 | BMI270 | BMI270 | C2836813 | LGA-14 2.5x3.0 |
| U5 | MTCH101 | MTCH101T-I/OT | C511291 | SOT-23-6 |
| Q1 | DMG1012UW | DMG1012UW-7 | C156390 | SOT-323 |
| D71 | SFH4646 | SFH 4646-TV | C2900395 | SMD sidelooker |
| DZ1 | BZX585-C5V6 | BZX585-C5V6,115 | C550663 | SOD-523 |
| ANT1 | 2450AT18A100_2.4GHz | 2450AT18A0100001E | C17430588 | 1206 chip antenna |
| Y1 | 38.4MHz_CL8pF | Q22FA12800147 | C841201 | 2016 4-pad, 8 pF |
| BAT1 | Custom | GRP1507030 | - | curved cell |
| C1, C3 | 22uF | CL05A226MQ5QUNC | C105226 | 0402 6.3 V X5R |
| C2, C13, C51 | 100nF | GRM033R61C104KE84D | C76937 | 0201 16 V X5R |
| C4, C5, C6 | 2.2uF | CL03A225MQ3CRNC | C77762 | 0201 6.3 V X5R |
| C12, C61 | 4.7uF | C1005X5R0J475MTJ00E | C23687 | 0402 6.3 V X5R |
| C52, C64 | 1uF | CL05A105KP5NNNC | C14445 | 0402 10 V X5R |
| C60 | 10uF | CL05A106MQ5NUNC | C15525 | 0402 6.3 V X5R |
| C62, C63 | 100nF | CL05B104KO5NNNC | C1525 | 0402 16 V X7R |
| C41, C42 | DNP | DNP | - | 0201 |
| R2, R72 | 10k | RC0201FR-0710KL | C106225 | 0201 1% |
| R3 | 100k | RC0201FR-07100KL | C106224 | 0201 1% |
| R11 | 20k | RC0201FR-0720KL | C295787 | 0201 1% |
| R12 | 680R | 0402WGF6800TCE | C25130 | 0402 1% |
| R13, R14 | 1M | 0402WGF1004TCE | C26083 | 0402 1% |
| R51, R52 | 4.7k | RC0201FR-074K7L | C138135 | 0201 1% |
| R61 | 1k | RC0201FR-071KL | C138165 | 0201 1% |
| R71 | 39R | 0603WAF390JT5E | C23154 | 0603 1% |
| L1 | 2.2uH | MPL2012S2R2MHT | C63167 | 0805, 800 mA |
| L2 | 2.2uH | MPL1608S2R2MHT | C98327 | 0603, 750 mA |
| L41 | DNP | DNP | - | 0402 |
| D11 | White_0402 | LTW-C281DS5 | C157742 | 0402 white |
| J1, J2, TP1, TP2 | PCB feature | PCB FEATURE | - | bare pads |

#### Pads and dimensions - verified (no action)

| Ref | Footprint | Measured on the live board | Source check | Verdict |
|---|---|---|---|---|
| U1 | `WLCSP-25_2.075x2.075mm` | 25 x Ø0.25, 0.4 pitch, 1.6 grid | nPM1100 DS: b <= 0.255, D2/E2 1.6, e 0.4 | exact; ball nets match Table 23 |
| U3 | `EFR32BG27_QFN40_5x5_P0.4mm` | 40 x 0.22 x 0.74, inner 2.125; EP 3.85; B.Cu | DS Rev 1.3 Table 8.1/8.2: EP 3.70, land 0.22/0.74/4.25/3.85 | rebuilt this pass; EP paste is full-area - use a 50-70% grid if the part floats |
| U4 | `Bosch_LGA-14_3x2.5mm_P0.5mm` | 14 x 0.675 x 0.25, 0.5 pitch, span 3.2 x 2.7 | BMI270 DS Fig. 8.3: 0.675 x 0.25, inner 0.925, 0.5 pitch | exact; pins 2/3/10/11 DNC as DS allows |
| U5 | `SOT-23-6` | 6 x 1.325 x 0.6, 0.95 pitch | MTCH101 DS Table 1 | 1 MTI, 2 VSS, 3 MTSA, 4 MTO, 5 VDD, 6 MTPM |
| Q1 | `SOT-323_SC-70` | 3 x 0.925 x 0.45, G/S 1.3 apart, D centred | DMG1012UW DS31859 | land OK (symbol wrong, item 3) |
| Y1 | `Crystal_SMD_2016-4Pin_2.0x1.6mm` | 4 x 0.9 x 0.8 @ (±0.7, ±0.55) | 2016 4-pin | 1/3 = XC2/XC1, 2/4 = GND |
| D71 | `OSRAM_SFH4646_Sidelooker` | 2 x 1.25 x 1.7 @ ±1.625 (4.5 span) | SFH 4646 DS land 4.5 / 1.25 / 1.7 | exact; DS stencil is 1.15 x 1.6 - consider a 0.05 mm paste margin |
| DZ1 | `D_SOD-523` | 2 x 0.6 x 0.7 @ ±0.7 | stock SOD-523 | land OK; part fixed this pass |
| ANT1 | `Johanson_2450AT18x100` | 2 x 1.6 x 1.6 @ ±1.3 (span 4.2) | Johanson DS p.1: 1.6 x 1.6 @ ±1.3, overall 4.2 | rebuilt this pass; library now differs from KiCad stock (stock still has 1.2 x 1.8 @ ±1.45) |
| BAT1 | `Battery_Curved_GRP1507030` | 3 x 3.0 x 2.0 @ x 31.8, y 1.8/4.0/6.2 | GRP1507030 30 x 7 | spec open, item 2 |
| J1 / J2 / TP1 / TP2 | - | 2 x Ø2.4 @ 4.4; 4 x Ø1.0 @ 1.27; 2 x Ø1.0 @ 2.0; Ø1.0 | - | correct (J1 value still says "2x24" for 2 pads) |
| passives | 0201/0402/0603/0805 | all match stock exactly | KiCad 10 stock | 0201 "4 pads" = 2 copper + 2 paste-only (KiCad 10) |

#### Corrections to rev 1

1. **Finding 1 is obsolete.** The 10:23 save refreshed U1/U4/U5 to the correct land
   (U5 1.325 x 0.6, U4 0.675 x 0.25, U1 Ø0.25). `_scan/drift.py` flags them "DIFF" only
   because it compares raw pad Y and does not account for the back-side mirror. Only U3 was
   still wrong, for the different reason above.
2. **Q1 Sources row:** the quoted land "Z 2.8 / X 0.7 / Y 0.9 / C 1.9 / E 1.0" is not in
   DS31859 Rev 6. That datasheet lists **C 0.650, G 1.300, X 0.470, Y 0.600, Y1 2.500**.
   The PCB land (KiCad stock) is unchanged and remains the thing to keep.
3. **ANT1** was recorded as "plausible"; it was not the Johanson land and had no feed marker - rebuilt to the vendor land this pass.
4. The live board is **46 footprints**, not 48/53.

**Next steps:** (1) BAT1 cell confirmation; (2) D11/R12 LED current check; (3) final
review of the LCSC list against stock at order time (the DB snapshot is 2026-10-24).
Do **not** edit Q1's SOT-323 or the 0201 footprints - they match stock and are correct.

### Adaptation plan - current board to this plan

**Base: `ring_cand.kicad_pcb`** (441 tracks / 46 vias, 46 unconnected). The live board is behind it
(273 tracks, zones cleared) - keep it as fallback. Work on a copy `ring_v2.kicad_pcb`.

**P0 - freeze (5 min, no KiCad)**
Snapshot both files. Nothing below touches the live board until it passes.

**P1 - antenna keepout 0-4.4 (deletions, fast)**
- Add a rule area on F.Cu / B.Cu / In1.Cu / In2.Cu over x 0-4.4: no copper, no tracks, no vias.
  Leave 4.4-6 free for the feed.
- Delete what is inside today: **24 tracks + 2 vias** (candidate).
- Re-route in 4.4-6: `ANT1-FEED` and `U3-ANT`.
- Re-route `XC1`/`XC2` (**13 tracks** were in the keepout) back into 6-13, next to U3.

**P2 - make In1 a real ground plane**
- Delete the existing In1 zone (0-34.2) and add two: **6-12.2** and **16-34.2**.
- Remove the **53 In1 signal tracks** and push them to F.Cu / B.Cu / In2.
- Expect unconnected to jump here; it comes back down in P5.

**P3 - flex zones free**
- 12.2-16: already 0 tracks / 0 vias ✓.
- 0-6: after P1 only the feed remains; keep F/B traces crossing **perpendicular** to the bend.
- No pours in either zone (P1 + P2 cover this).

**P4 - coil zone 34.2-50**
- Delete the **18 tracks** the router placed inside.
- `COIL_A` (outer pad) routes directly from the bridge.
- `COIL_B` (centre pad): stub via to **In2**, then one thin trace out of the coil region. A single
  0.2 mm trace under the winding is the accepted compromise - a plane there would kill the coil.

**P5 - close the routing (the real work)**
- GND first: stitching vias from GND pads to the new In1 plane, DRC after each cluster.
- Then VCC and the remaining power, then signals; In2 only where F/B cannot cross.
- Target: **unconnected 0**, violations limited to silk/courtyard.

**P6 - outputs**
Gerbers + drill + STEP; stiffener/flex drawing (none required if 4-layer everywhere); Method B mould
and potting spec; RA copper note; no-via/no-pour note per bend zone.

**Effort**: P1-P4 are mechanical deletions and one rule area - hours, low risk. P5 is the schedule
driver: ~46 nets on a board with 0.1 mm rules.

**Do not** re-run Freerouting until P1-P4 are in the DSN, otherwise it will refill the keepout and
the coil zone exactly as before.
### Step-by-step checklist (execute in order; DRC after every phase)

**Pre-flight**
- [ ] 1. Copy `ring_cand.kicad_pcb` -> `ring_v2.kicad_pcb`; copy `ring.kicad_pro` -> `ring_v2.kicad_pro` (DRC rules).
- [ ] 2. Open `ring_v2` in KiCad; baseline DRC; record unconnected + violations.

**P1 - antenna keepout 0-4.4**
- [ ] 3. Add a rule area over x 0-4.4, y 0-8 on F.Cu, In1.Cu, In2.Cu, B.Cu: no tracks, no vias, no pour.
- [ ] 4. Delete every track inside 0-4.4 (expect ~24) and every via (expect 2).
- [ ] 5. Re-route `ANT1-FEED` (ANT1 -> C41/L41/C42 -> U3 ANT) entirely within 4.4-6.
- [ ] 6. Re-route `XC1` / `XC2` (U3 -> Y1 + load caps), keeping x >= 6.
- [ ] 7. DRC: zero copper in 0-4.4; record unconnected delta.

**P2 - In1 becomes a plane**
- [ ] 8. Delete the In1 zone 0-34.2.
- [ ] 9. Add GND zone on In1 over **6-12.2** (clearance 0.2, min width 0.15, thermals).
- [ ] 10. Add GND zone on In1 over **16-34.2**.
- [ ] 11. Delete all In1 signal tracks (expect ~53); note which nets they carried.
- [ ] 12. Re-route those nets on F.Cu / B.Cu; In2 only where F/B cannot cross.
- [ ] 13. DRC: In1 carries 0 tracks; record unconnected.

**P3 - flex zones**
- [ ] 14. Verify 12.2-16 has 0 tracks and 0 vias.
- [ ] 15. In 0-6 keep only the feed; F/B traces must cross the band perpendicular (no long parallel runs).
- [ ] 16. DRC.

**P4 - coil zone 34.2-50**
- [ ] 17. Delete every track inside 34.2-50 (expect ~18).
- [ ] 18. Route `COIL_A` from the bridge to pad 1 at (34.4, 7.45).
- [ ] 19. Place a stub via at pad 2 (42.1, 4.0) to In2; route one 0.2 mm In2 trace out of the coil region to the bridge.
- [ ] 20. DRC: no copper inside the spiral except the pad escapes.

**P5 - close the routing**
- [ ] 21. GND stitching: one via per GND pad inside the plane areas; DRC after each cluster.
- [ ] 22. Route VCC: U1 VOUT -> L1 -> C3/C4 -> U3/U4/U5 (0.15-0.2 mm, F/B).
- [ ] 23. Route `+3.7V_BAT`: BAT pads -> U1 VBAT, clear of the coil.
- [ ] 24. Route `5V_VBUS`: bridge -> C1/C2 -> U1 VBUS.
- [ ] 25. Route signals: SDA/SCL, IMU_INT1/2, TOUCH_INT, IR_PWM_DRIVE, CHG/ERR, VBAT_SENSE, SWD.
- [ ] 26. DRC loop until **unconnected = 0**.

**P6 - outputs**
- [ ] 27. Refill zones; final DRC (only silk/courtyard should remain).
- [ ] 28. Check silkscreen over pads; hide refs where needed.
- [ ] 29. Export gerbers, drill, STEP.
- [ ] 30. Write the fab note: RA copper preferred, no vias/pours in bend zones, Method B mould + potting spec, R9.45 form.
- [ ] 31. Snapshot + update the Current state section above.

#### Execution log 2026-10-18 (checklist run)

Work product: `ring_v2.kicad_pcb` + `ring_v2.kicad_pro` (copy of `ring_cand` + rules).

| step | status | evidence |
|---|---|---|
| 1-2 pre-flight | **done** | `ring_v2` + matching `.kicad_pro` created; baseline recorded |
| 3 rule area 0-4.4 | **done** | zone on F.Cu/In1.Cu/In2.Cu/B.Cu, tracks+vias+fills not allowed |
| 4 delete copper 0-4.4 | **done** | 26 items removed; verify: **0 remaining** |
| 5-6 re-route feed / XC1-XC2 | **not done** | nets `ANT1-FEED`, `U3-ANT`, `XC1`, `XC2` still open |
| 7 DRC | **done** | see final counts below |
| 8-10 In1 planes | **done** | two GND zones on In1: 6-12.2 and 16-34.2; filled |
| 11-12 In1 tracks out | **done** | **53 In1 signal tracks removed**; verify: 0 remain |
| 13 DRC | **done** | In1 is pure plane |
| 14-16 flex zones | **done** | 12.2-16: 0 tracks / 0 vias; 0-6: keepout enforced |
| 17 clear coil zone | **done** | 28 items removed, incl. a 0.30 mm **VCC** trace the router had run under the whole winding (33.9 -> 50.6) |
| 18-19 COIL_A / COIL_B escape | **not done** | both coil nets open |
| 20 DRC | **done** | 0 copper in the spiral |
| 21-26 routing | **BLOCKED** | **73 unconnected** after cleanup (was 46 before the keepouts existed) |
| 27-31 outputs | **not started** | depends on 26 |

Final DRC on `ring_v2`: **306 violations / 73 unconnected**.

Violation classes: 81 courtyard overlaps, 60 silk-over-copper, 57 library-footprint mismatches (all three are
library/cosmetic and largely pre-existing), 21 dangling vias, 20 silk overlaps, 16 dangling tracks,
14 solder-mask bridges, 10 shorts, 9 clearance, 9 copper-edge, 5 silk-edge.

**Autorouter attempts (all rejected, recorded so they are not repeated):**

1. Clean-slate, In1 blocked, 100 passes: **136 tracks / 85 unconnected** - the 0.4 mm WLCSP could not escape.
2. Radial through-via fanout (86 vias), 100 passes: **97 unconnected**, plus 63 x drill-out-of-range
   (0.15 mm drills vs 0.3 mm through-via minimum) and 49 shorts from radial stubs crossing neighbouring pads.
3. Via-in-pad microvias (117 x 0.20/0.10 mm), 100 passes: **77 unconnected**, plus 93 x annular-width
   (0.05 mm ring vs 0.075 minimum) - a 0.20 mm pad cannot legally carry a 0.10 mm laser via at JLCPCB either.
4. Incremental re-route on the current board: produced **194 paths against 426 inputs** - strictly worse.

**Conclusion:** with In1 reserved as a ground plane the board has three routing layers (F.Cu, In2.Cu, B.Cu);
Freerouting cannot close a 0.1 mm-rule board whose four fine-pitch parts sit at 0.4/0.5 mm pitch. Closing the
remaining 73 nets is interactive-routing work, or it needs via-in-pad with the WLCSP/QFN pads widened to
0.25 mm (footprint change) plus a microvia annular exception - then the autorouter has a chance.

#### Via-in-pad experiment (option 1) - 2026-10-18

**What changed:** the WLCSP/QFN pads on U1/U3/U4/U5 were widened from 0.20 to 0.25 mm (50 pads), and 117
laser microvias of **0.25/0.10 mm** were placed in the pad centres, spanning **B.Cu -> In2.Cu** only.
That geometry passes every project rule (annular 0.075 = the minimum; microvia drill 0.10 = the minimum).
No custom rule was needed - the earlier failure was pad size, not the rules.

**Result:** routing improved from **73 -> 50 unconnected** (100 passes, 32 min). The escape problem is
solved; the remaining gap is ordinary routing capacity.

**But it is not compliant.** The router only reaches 50 by putting **34 signal traces on In1**:

| x range | In1 traces | verdict |
|---|---|---|
| 4.4-6 | 5 | bend zone + antenna feed corridor - not allowed |
| 6-12.2 | 11 | cuts the ground plane - not allowed |
| 12.2-16 | 3 | bend zone - not allowed |
| 16-34.2 | 15 | cuts the ground plane - not allowed |
| 34.2-50 | 0 | clean |

So the choice is explicit: **50 unconnected with a slotted In1**, or **73 unconnected with a solid In1**.

**Deliverables:**
- `ring_v2.kicad_pcb` - **compliant**: solid In1 plane (0 In1 tracks), both keepouts enforced, **73 unconnected**.
- `ring_v2_route_in1.kicad_pcb` - **better routed**: 50 unconnected, 34 In1 traces; use as a routing
  reference or delete those nets and re-route them by hand.

**Two API traps for the next session:**
1. `ImportSpecctraSES` demotes microvias to buried vias (0.10 mm drill vs 0.30 mm through minimum) - after
   every import, re-apply `SetViaType(VIATYPE_MICROVIA)` + `SetLayerPair(In2_Cu, B_Cu)` to every via with
   drill <= 0.11 mm.
2. `PCB_VIA.GetWidth()` needs a layer argument in KiCad 10 (`GetWidth(F_Cu)`), otherwise pcbnew trips a
   debug assertion dialog.

Also carried by the widening: 13 solder_mask_bridge errors from 0.25 mm pads at 0.4 mm pitch - fix with a
0 mm (or -0.02 mm) local solder-mask margin on those four footprints' pads.

#### Steps 1+2 executed (microvia + F.Cu highway) - 2026-10-18

| | before | after |
|---|---|---|
| unconnected | 73 | **63** |
| violations | 306 | 292 |
| In1 signal tracks | 0 | **0** (plane intact) |

**Step 1 (microvias with the plane kept): +10 nets.** Pads of U1/U3/U4/U5 widened to 0.25 mm, 117 x
0.25/0.10 microvias B.Cu->In2.Cu, plus a wire_keepout over the whole of In1 so the router cannot use the
plane. Real, but modest: the 50-net run earlier needed In1 itself, so the plane is worth ~12 nets.

**Step 2 (F.Cu highway over the coil): zero effect, and now we know why.** The router placed **0 mm²**
of F.Cu track in 34.2-50. It is not a matter of attractiveness - the only endpoints beyond 34.2 are the
two coil pads, and they are **walled in**: C4/C5/C6/R2/R3/R11 occupy x 28.75-30.25 across y 0-4.9 and DZ1
covers y 5.05-7.92, so no 0.2 mm corridor exists from the diode bridge to that region. The free area is a
cul-de-sac, not a corridor.

**Consequence for the battery question (measured, not estimated):** a free strip at 34.2+ buys nothing
while the component region stays 0-34.2. Shrinking the cell only helps if the parts are **re-spaced** into
the extra length (34.2 -> 38.2 = +12 % channel), at a cost of ~16 % capacity (~4.4 mAh, ~9 h at 0.5 mA).

**Two things fixed along the way:**
- The coil keepout was blocking *vias as well as tracks*, so the two coil pads were unroutable by
  construction. It now blocks tracks only.
- 97 unused microvias were removed after routing (they would have been open holes in pads).

**Remaining for the hand-routing session:** 63 unconnected = 15 GND (stitch to the plane) + 48 signals.
Both coil nets still need a via-to-In2 escape at the pad (now legal) or one passive moved to open a
corridor at x~30.

#### Layout rebuild: double-sided repair, coil removal, pogo (2026-10-18)

**Result: 73 -> 59 unconnected**, violations 306 -> 234, with the plane and both keepouts intact
(In1 tracks 0, copper in 0-4.4: 0, copper in 34.2-50: 0).

**What was actually wrong.** All 277 pads sat on F.Cu while 32 footprints had their body on B.Cu.
F.Cu is the skin side (TP1 touch pad and D71 PPG LED are there), so the copper was the truth and the
bodies were the defect. Fixed by moving the 32 bodies to F.Cu - **the board is single-sided on the inner
face**, which is a valid architecture (electronics potted smooth against the skin, outer face clean).

**The opposite repair was measured and rejected:** moving all 192 pads to B.Cu (true double-siding) gave
**78 unconnected**, worse than 63, because every IC-to-passive link then needs a via. Reverted.

**Charging chain removed** (committing to pogo): COIL1, D1-D4, C14 deleted, their nets and the B.Cu coil
keepout removed. Two 2.4 mm gold contact pads added on F.Cu at x=50.4 (`POGO1`: `/5V_VBUS`, GND).
Note: a hand-built pcbnew footprint *must* carry a library ID (`SetFPID`), otherwise the SES import fails
silently - that cost one debug cycle.

**Stage 2 (battery shrink + IMU move) - blocked, not forced.** The cell's tabs are 3.0 x 2.0 mm pads at
x=31.8, i.e. they occupy the first 3 mm of any strip freed at the cell's near end. Shrinking the cell 4 mm
therefore frees tab space, not component space. Moving the BMI270 (0.83 mm, Bosch datasheet) there would
also put it opposite hot-bar-soldered tabs. Stage 2 needs the tabs relocated to the cell's far end first -
a cell redesign, not a layout edit.

**Remaining: 59 unconnected = 15 GND + 44 signals.** GND stitching is nearly saturated: a clearance-checked
search placed only 2 vias, because the plane regions are already full. Violations left are dominated by
76 courtyard overlaps, 51 library mismatches (0.25 mm pads), 44 silk-over-copper - library/cosmetic.

#### GND pass + a correction (2026-10-18)

**Result: 59 -> 55 unconnected (GND 15 -> 11), violations 234 -> 241.**

What worked:
- In1 plane extended over the freed coil region **34.2-50** (legal - the coil is gone, the zone is rigid).
- **18 pad-to-plane laser vias**: 0.25/0.10 F.Cu -> In1.Cu (adjacent layers) placed *inside* F.Cu ground pads.
  Via-in-pad needs no free space, which is why free-space stitching could only place 2 vias earlier.

What did **not** work, measured:
- Deleting GND traces and relying on the plane: **41 GND open** (worse) - many pads sit outside the three
  plane bands (0-6 antenna area, 12.2-16 bend gap) and were only connected by those traces.
- Bridging the 15 DRC-reported breaks with straight tracks: **all 15 blocked** by other-net copper within
  0.22 mm. The remaining GND breaks are separated by other nets - that is routing work, not stitching.

**Correction to an earlier note in this file:** `PAD.GetLayerName()` is unreliable for pads in flipped
footprints - it reported F.Cu for pads that DRC and `IsOnLayer(B_Cu)` both put on B.Cu. U1/U3/U4/U5 were
**always on B.Cu**; the board was already double-sided. The "32 broken footprints" repair was based on that
bad reading and has been reverted to `ring_v2_pre_layout.kicad_pcb`.

Remaining 11 GND items: antenna area C41/C42/ANT1, U3 B.Cu pads, J2, and a few track fragments.

#### Pogo contacts final + routing attempts (2026-10-18, later)

**Face corrected:** the user confirmed **B.Cu is the finger/inner face, F.Cu the outer face** - the reverse of
what this file assumed. Charging contacts therefore belong on **B.Cu** (Motiv-style dock that seats into the
ring). `POGO1` moved to **B.Cu at x=36** (next to the cell connector at 31.8), 2.4 mm pads:
- GND pad: 0.60/0.30 through via straight into the In1 plane (x=36 lies inside the 34.2-51.2 plane).
- VBUS pad: 0.25/0.10 microvia B->In2, 15-segment In2 run to (28.0, 4.47), then a 0.25/0.10 In2->B microvia
  and a short B.Cu hop to the existing VBUS copper. Both contacts verify connected (no POGO1 items open).

**Routing attempts:**
- Fresh 150-pass route with GND fanout pre-placed (117 microvias + 11 pad-to-plane vias): **85 unconnected** -
  worse than the existing partial route. Discarded; the 55-state kept.
- B.Cu VBUS run from x=33 was blocked (no path past the 117 fanout vias + battery pads), hence the In2 route.
- A through via for the VBUS join shorted to an F.Cu GND trace (two shorts) - fixed by using an In2->B
  microvia instead. Through vias on this board must be checked against F.Cu, which is dense everywhere.

**Best state: 55 unconnected / 262 violations.** Of the violations, 76 courtyard + 51 library mismatch +
44 silk = **171 are cosmetic or library-level**, not electrical. The remaining shorts (14) are mostly
pre-existing microvia-on-unconnected-pad artifacts from the earlier fanout.

#### IMU cluster move + GND stitching on the 75-variant (2026-10-18)

Moved U4, R13, R14, C13, R51, R52, R72, J2, TP2 to x = 42-49. Fresh-route metric improved
**85 -> 81 (charger moved) -> 75 (IMU cluster moved)**: the 12-18 mm "wall" of pads was real.
The accumulated 55-board is still the best routed and is kept as `ring_v2_best55.kicad_pcb`.

GND stitching on the 75-variant: **75 -> 69 unconnected (GND 23 -> 17)**.
- 30 wrong-direction vias (B->In2 sitting on F.Cu ground pads) removed.
- 17 x F->In1 via-in-pad + 7 B->In1 through vias added.
- Only **4 of 56** In2 ground-track endpoints had clearance for a plane-tie via - the board is that full.

**Bottleneck measurement (this is the useful output):**

| band | pads F | pads B | vias | track | coverage |
|---|---|---|---|---|---|
| 6.0-12.2 (nRF + decoupling) | 0 | **74** | **47** | 28 mm | 8.3 % |
| 16-22 | 6 | 12 | 2 | 74 mm | 23.1 % |
| 22-28 (touch) | 7 | 33 | 15 | 64 mm | 20.1 % |
| 28-34.2 (nPM1100 + charger) | 23 | 16 | 19 | 104 mm | **31.4 %** |
| 40-52 (moved IMU cluster) | 2 | 29 | 12 | 47 mm | 7.4 % |

Unconnected items by position: **47 of 69 lie in 6-12 mm** (the nRF fanout field) and **30 in 28-30 mm**
(the charger). Those two clusters are 78 % of everything left.

Root cause: two 0.4 mm-pitch WLCSPs (50-pad nRF, 25-pad nPM1100) with 0.1 mm rules on only three signal
layers (In1 is the plane). It is not general density - the moved clusters sit at 7 % coverage and route fine.
The 27 mm GND run on In2 through the nRF zone is exactly the wrong use of the fanout layer.

#### Placement experiments - final results (2026-10-18)

Every layout hypothesis was tested by a from-scratch 150-pass route:

| variant | unconnected | verdict |
|---|---|---|
| original placement (accumulated routing) | **55** | best board, `ring_v2_best55.kicad_pcb` |
| charger cluster -> 37.5-40.5 | 81 | worse |
| IMU cluster + J2 + TP2 -> 42-49 | **75** | best fresh score |
| + GND stitching (30 wrong vias fixed, 24 added) | **69** | `ring_v2_best69.kicad_pcb` |
| charger moved + IMU moved combined | 80 | worse than IMU alone |
| C35-C40 moved out of the nRF fanout ring | 84 | worst - the caps were helping, not hurting |

**Conclusions:**
1. Placement is not the limiting factor beyond the IMU move. The 12-18 mm wall removal (81 -> 75) was the only
   real gain; everything after that regressed.
2. The bottleneck is structural: two 0.4 mm-pitch WLCSPs (50-pad nRF, 25-pad nPM1100) at 0.1 mm rules on
   three signal layers, because In1 is the plane. 78 % of the 69 open items sit in those two fanout fields.
3. Decoupling caps belong next to their chip. Moving them out of the fanout ring made routing worse (84),
   because the net length grew faster than the pad congestion fell.
4. Antenna rotation would free ~2.3 mm of band length, but inside the keepout that is already empty - a
   product/miniaturisation win, not a routing one.
5. A detached touch electrode on the cell would put 11-36 mm between the electrode and U5's RX input - the
   trace capacitance would dominate the measurement.

**Recommendation: stop placement optimisation.** Use `ring_v2_best69` as the clean layout or `ring_v2_best55`
as the routing baseline, and finish the remaining ~55-69 nets interactively.

#### MTCH101 swap + remote touch electrode (2026-10-19)

Researched a current 6-pin replacement: **Microchip MTCH101**, SOT-23-6 (2.8 x 1.6 mm), In Production,
no external components, active-low digital output, 2.0-5.5 V, 30-54 uA low-power. (IQS127D was rejected -
EOL per distributor listings.)

Swapped MTCH6102 (28-pad UQFN, I2C + firmware driver) for MTCH101 (6 pads, direct output) reusing existing
nets: MTI<-Net-(U5-RX0), MTO->/TOUCH_INT, VDD<-VCC, VSS/MTSA/MTPM->GND. Then replaced the 16 mm2 TP1
electrode pad with a 2-pad flex landing (TouchFlexPad_2x10: CX + GND) for a remote electrode FPC.

Routing results (same 150-pass from-scratch method):
| variant | unconnected |
|---|---|
| IMU-moved + GND stitch (baseline) | **69** |
| + MTCH101 only | 79 |
| + MTCH101 + remote electrode | 81 |

**Removing 22 pads from the touch area made routing worse, twice.** The router is not pad-limited in that
band; it is dominated by the two WLCSP fanout fields and by its own run-to-run variance. The MTCH101 remains
a **design** win (6 pads vs 28, no I2C, no firmware driver, smaller BOM) but it is not a routing win.
Kept as `ring_v2_mtch101_remotetouch.kicad_pcb`; the 69 board is restored.

#### Y1 repositioned to its crystal pins (2026-10-19)

Pin-map check of U3: ANT = D1 on the LEFT edge (correct, faces the antenna), XC1/XC2 = B2/A1 on the
TOP-LEFT edge, XL1/XL2 = D7/C7 on the RIGHT (correctly paired with Y2). **Only Y1 was on the wrong side**:
it sat at x=10.25 while its pins are top-left, so its traces crossed the chip's right exit corridor.
C35/C36 turned out to be Y1's load caps, already below the chip.

Change: Y1 -> (7.6, 4.2) directly below its pins; C35/C36/C38/C39/C40 shifted +1.6 mm in y to clear the strip.
U3 orientation left alone (rotating 180 deg would have fixed Y1 but moved ANT to the right edge and XL to
the left, costing a feed detour and displacing Y2).

Result: **79 unconnected vs 75 fresh baseline** - no gain. Kept as `ring_v2_y1moved.kicad_pcb`.
The change is still correct RF practice; the autorouter just does not reward it.

**Experiment tally (all from-scratch 150-pass):**
| variant | unconnected |
|---|---|
| original placement | 85 |
| charger moved | 81 |
| IMU/J2/TP2 moved | **75** |
| + GND stitching | **69** (best) |
| charger+IMU | 80 |
| decoupling moved | 84 |
| J2/TP2 back | 83 |
| MTCH101 | 79 |
| MTCH101 + remote touch electrode | 81 |
| Y1 to crystal pins | 79 |

Eleven variants, one improvement. The limit is not placement: it is two 0.4 mm-pitch WLCSPs on three
signal layers at 0.1 mm rules.

#### Maze router - tuned result (2026-10-20)

Best output so far: **`ring_agent_best.kicad_pcb`** - **46 unconnected (GND 14), 77 electrical
violations**, 404 total. Router runtime **~67-600 s** (was 1504 s).

Journey, so the numbers are not re-litigated:

| run | nets | unconnected | violations | note |
|---|---|---|---|---|
| first working | 32/37 | **15** | 1999 | legal geometry not enforced |
| + margin | 31/37 | 20 | 1281 | |
| + via keepout | 25/37 | 44 | 875 | |
| + net-0 pads, bitmask | 17/37 | 102 | 560 | |
| + coarse grid, window | 16/37 | 84 | 373 | 224 s |
| + zones filled, GND stitched + routed | 16/37 | **46** | **77 elec** | best balance |

**Bugs fixed in the router (all were real):**
1. **A\* compared `f` (g+h) against the stored `g`** -> every node away from the goal was discarded as
   stale. Symptom: "astar exhausted after ~10 nodes". Fix: carry `g` in the heap entry.
2. **Net-0 (unused-ball) pads were skipped**, so the router routed through physical copper. Now hard-blocked
   (6 pads on this board).
3. **`PAD.IsOnLayer()` and `PAD.GetLayerName()` are unreliable** for SMD pads in KiCad 10 - use
   `PAD.GetLayerSet().Contains(layer)`.
4. **Zones were never refilled**, so every GND via was dangling. Fixed with `ZONE_FILLER` before save.
5. **The dangling-via prune deleted the GND plane vias** (they connect to In1, not In2). Now GND is excluded.
6. **Fanout microvias were marked at 0.45** instead of their true 0.2, sealing the 0.4 mm-pitch gaps.

**Tuning that mattered:** 0.1 mm grid (not 0.05 - 4x the cells for no gain), 4 mm bounded search window,
octile heuristic with weight 1.15, 400k expansion cap, per-seed cost jitter for multi-start.

**Still open:** 46 unconnected + 77 electrical. The next step is a true rip-up-and-reroute pass
(route permissively, detect clearance/shunt conflicts, rip those nets, re-route with the conflict
region penalised) rather than more global tightening, which trades legality for connectivity.

**Netclasses:** `min_track_width` is 0.05 and routed tracks are 0.05 mm. The per-class defaults
(0.1/0.2/0.3) are *defaults*, not minimums, so they pass DRC - but Power nets ideally want 0.2-0.3 mm
for IR drop. At 15 mA a 0.05 mm trace drops ~3 mV over 10 mm, so it is electrically acceptable here.

#### MCU redesign decision: EFR32BG27 QFN40 (2026-10-21)

**Decision: replace the nRF52832-CIAA (WLCSP50, 3.0 x 3.2) with EFR32BG27 QFN40 5x5.**
OPN **EFR32BG27C140F768IM40-B** (QFN40, buck DC-DC). Single core: Cortex-M33 @ 76.8 MHz,
768 kB flash / 64 kB RAM, BLE 5.4, +8 dBm. *Not* dual core (the nRF54L15's M33 + RISC-V is).

**Why:** the routing bottleneck is the 50-ball WLCSP fanout, not the chip generation.
A QFN40 has **peripheral pads only** - no interior balls, no via-in-pad, direct outward escape.
The nRF54L15's *smaller* CSP47 is 2.4 x 2.2 at **0.30 mm pitch**, i.e. harder than the current
0.4 mm part; its QFN40 is 5 x 5 (same as chosen). BG27 wins on size, price and availability.

**Package/availability facts:**
- QFN40 5x5, 0.4 mm pitch, 40 pins + EP (Pin 0 = VSS). Fits the 8 mm band with 1.5 mm margins.
- **Neither BG27 nor nRF54L15 is in JLCPCB's parts library** (both "0 found", checked directly).
  PCBWay turnkey can source them; JLC would need consignment either way.

**Pin map (final, from datasheet Tables 6.1 / 6.6 / 6.7 / 6.8):**

| pin | net | pin | net |
|---|---|---|---|
| 1 | IMU_INT1 | 21 | spare |
| 2 | IMU_INT2 | 22 | SWCLK (PA01) |
| 3 | TOUCH_INT | 23 | SWDIO (PA02) |
| 4 | IR_PWM_DRIVE | 24 | spare / SWO (PA03) |
| 5 | PMIC_SHIP | 25-29 | spare |
| 6 | spare | 30 | DECOUPLE + 100 nF |
| 7 | I2C0_SDA (PC06) | 31 | VREGSW -> L 2.2 uH -> DVDD |
| 8 | I2C0_SCL (PC07) | 32 | VREGVDD <- 3.0 V + 100 nF |
| 9 | XC1 (HFXTAL_I) | 33 | VREGVSS (GND) |
| 10 | XC2 (HFXTAL_O) | 34 | DVDD 1.8 V + 4.7 uF + 10 uF |
| 11 | RESETn <- TP2 | 35 | AVDD (1.8 V) |
| 12 | RFVDD | 36 | IOVDD (1.8 V) |
| 13 | RFVSS | 37-40 | PD03-PD00 spare |
| 14 | ANT (RF2G4_IO) | 0 | VSS (EP) |
| 15 | PAVDD | | |
| 16-20 | 20 = VBAT_SENSE (analog), rest spare | | |

Alternate-function basis: SWCLK=PA01, SWDIO=PA02, SWO=PA03 (Table 6.6); IADC ANA_POS/NEG routable
to **any** PA/PB/PC/PD pin (Table 6.7); I2C0.SDA/SCL "Available" on all four ports (Table 6.8).

**Parts deleted by the swap** (all inside the 6-12 mm hotspot):
- U3 WLCSP50 -> QFN40: **50 pads -> 40 pads**
- C31-C34 (nRF DEC1-4 caps): **-16 pads** (BG27 has a single DECOUPLE)
- Y2 + C37 + C38 (32.768 kHz + load caps): **-10 pads** (internal LFRCO, calibrated against HFXO)
- **Net effect: 74 pads in the hotspot -> ~38.**

**Power tree (AN933.2 Table 6.4, EFR32xG27/29):** L_DCDC 2.2 uH, C_DCDC 4.7 uF, C_DVDD 10 uF,
C_VREGVDD 100 nF, C_PAVDD 100 nF, DECOUPLE 100 nF, **no HFXO load caps** (integrated).
Layout rule from the same note: keep the DC-DC inductor away from the antenna.

**Library parts created:**
- `lib/Library.pretty/EFR32BG27_QFN40_5x5_P0.4mm.kicad_mod` - 40 pads @0.4 + 3.5 mm EP (pad 0), verified
  in pcbnew (41 pads, x -2.50..+2.50).
- `lib/EFR32BG27.kicad_sym` - symbol `EFR32BG27_QFAA`, 41 pins, power pins typed.

**Remaining work:** schematic block per AN933.2 (buck + rails), rewire the 21 U3 labels to the map
above, delete the obsolete parts, re-place, re-route. The nPM1100 charger is **kept for now** -
an nPM1300 swap is a separate, larger schematic change (I2C-controlled, fuel gauge, two bucks).
### Files
- `C:\Users\t11zw\OneDrive\Documents\projects\pilOt\code\router\ring_router.py` - **project maze router**
  (default routing tool; see the `kicad-pcb` skill section 7.0). `--viz` writes SVG + 3D PNGs.
- `ring_agent.kicad_pcb` + `ring_agent.kicad_pcb.route.log` - router output and its decision log.
- `ring_agent_layers.svg`, `ring_agent_front.png`, `ring_agent_back.png` - visualisations
  (SVG = layer view, PNGs = 3D with components; **not** live in KiCad, they are files).
- `ring.kicad_pcb` - live board (placement; zones not yet re-routed).
- `ring_cand.kicad_pcb` - routed candidate from the 120-pass Freerouting run.
- `snapshots/` - every milestone (dates in the names).
- `kinesis_smart_ring.kicad_sym`, `../lib/Library.pretty`, `../lib/3D` - library + models.

---

## Historical log (superseded by the plan above - kept for traceability)
| Task | Status | DRC effect |
|---|---|---|
| GUI sync schematic→PCB (owner F8) — 44 fp, 59 nets | done | — |
| Baseline snapshot pcb-baseline-postsync | done | — |
| D71 SFH4646 pad-number swap (KiCad pin1=K; footprint pad1 must be Cathode) | done | — |
| U4 BMI270 pinout verify vs datasheet (symbol 10 pins vs LGA-12 fp; real pkg 2.5×3.0?) + fix | done | — |
| Y1 3225-4Pin diagonal-terminal fix (custom 2-pad fp; stock lands pin2 on GND pad) | done | — |
| Board setup: outline 57×8 on Edge.Cuts | done | — |
| Board setup: design rules 0.15/0.15, netclasses Power(0.3)/Crystal(0.2), nets assigned | done | — |
| Board setup: predefined sizes (track 0/0.15/0.2/0.3, via 0/0+0.6/0.3+0.8/0.4 — direct pro edit in poc format, verified live) | done | none — dropdowns only |
| Board setup: thin 4L-FPC stackup (Cu 0.018×4 + PI 0.06×3 ≈ 0.25 mm; PLACEHOLDER JLC spec) — FIXED after 10.0.6 rejected top-level `(stackup` (correct: nested in `(setup`; proven via kicad-cli parse+DRC) | done | renders thin in CAD |
| kicad-cli direct-DRC findings (warnings Konnect hides): 43× silk (cleanup pre-fab covers), 3× lib_footprint_mismatch (U4 Y1 pre-existing + BAT1 tab-shift — refresh all 3 post-reopen), 1× track_dangling VBUS stub @ (2.45,4.5) zero-touch (extend to x2.3 post-reopen) | pending | warnings only |
| Stiffener zones FR4-0.3-back ×3 on Eco1.User under U3/U4/U5 + fab note (placeholder thickness, confirm at order) | **NOT on the board** (lost in the BG27/v2 rebuilds) - superseded by the 2026-10-24 decision below | none (mechanical layers) |
| 5mm-width pivot evaluated then CANCELLED by owner (keep 8mm); U5 body fits 5mm but courtyard/packing cost stands as estimated | done | — |
| U5 footprint pad19 (dup of pad17) deleted from Library.pretty + footprint refresh applied (28 pads, nets/pos preserved); stacked-clearance + mask errors gone | done | DRC 156→154 |
| PIVOT file window (closed KiCad): thin 4L-FPC stackup ~0.25mm (placeholder JLC spec) + BAT1 tab pads shifted to cell west edge + outline 57×8→28×7, then 28×7→34×8 per locked dims; BAT Fab ±12.7×±4.0 + model x-scale 0.876 | done | placement outside outline (expected, relayout next) |
| J1 pogo →B.Cu (native flip; pads swapped y by mirror — VBUS now lower pad); VBUS bridged via new via (2.0,2.73)+stub; OLD via (2.0,4.5) shorts → OWNER GUI DELETE (uuid 5559587d) | done | short + hole verified gone; DRC 132 (73 unconn + 55 edge + 4 thermal, zero else) |
| BAT1 footprint refresh MISMAPPED pads 1↔3 vertically (updater quirk) — fixed by moving trunk to true pad1 + aligning lib to placed; TAB ORDER 1/2/3 top-down UNCONFIRMED — verify against real cell at order | pending | short cleared; DRC 138→135 |
| Packer proof 34×8 two-sided (BAT-end fixed, TP1 front, J1 back; double-sided SMD per owner) — PASS, 0 violations, script %TEMP%/opencode/pack8_34x8.py (qv) | done | — (proof only, no copper touched) |
| HANDOVER issued (stdout 2026-10-16): 34×8 pivot rework plan with J1-Ø2.3 + battery-end formation | done | — |
| Relayout 34×8 (placements, rescore) + full reroute + pours + verify chain | done | see relayout row; prior copper orphaned, zones/vias kept |
| Relayout 34×8 two-sided DONE via Konnect (15 native flips + set_component_placements 27F + 16B from pack8_34x8.py PASS coords; J1 kept -90 at same spot; BAT1 origin 42.5) → score_placement 100 PASS, 0 hard/0 deductions, readback exact; saved + snapshot ring_pcb-34x8-relayout-score100 | done | DRC 132→379: orphan storm from 57mm copper (92 unconn + 58 edge + 50F/8B mask-bridge + 19 short + 26 dangling + 10 thermal + 9 clearance + 5 hole + silk 97; 3 lib-mismatch warnings). Cleanup = reroute task (delete old traces; old vias have no delete_via → GUI/file; zones → GUI re-pour per §3.4) |
| Cell geometry CONFIRMED for the final part: custom curved **8×1.7×25.4 @ R9** (22 mAh-class; length by volume conservation vs stock LPCV170729 29×7×1.7, size-9/R9 lock) — supersedes the earlier stock 29×7×1.7 read; stacked-overhang analysis void (end-to-end, side-by-side same-plane formation) | done | — |
| Footprint swaps applied to board (U4→Bosch LGA-14, Y1→diagonal) via delete+re-add | done | — |
| Snapshot pcb-u4-y1-fixed | done | — |
| Placement pass 1 (single-row, all 44 placed) → score 20 hard_fail, 38 overlaps | done | — |
| Placement pass 2: two-row respread to score PASS | done | — |
| Placement pass 2 result: score 100 PASS, 0 hard failures, 0 deductions (2026-10-16) | done | — |
| Manual routing F.Cu signal/power (route_trace computed coords, 45°/H/V) — 14 nets routed, 0 crossings/shorts | done | unconnected 101→64 |
| GND hatch pours F.Cu + B.Cu + refill (thermal) | done | −17 unconnected (GND), +14 starved-thermal (benign, GUI re-pour solid) |
| **In1.Cu GND pocket poured via IPC (2026-10-17):** zone `In1_GND_pocket` (0.45,2.25)–(4.55,7.65), GND, thermal, cl 0.15 — feeds the D2 microvia's In1 barrel → **the (1.7,4.2) unconnected pair CLOSED** (unconn 60→59 confirmed by DRC). Future In1 routing (DCC/P0.07/PWM escapes) stays feasible: same-net fills only, other nets keep 0.15 clearance | done | −1 unconn |
| Routing parked cluster (14 net-ends, proven sealed/walled — GUI push-and-shove + microvia/free-via job, exact geometry in notes) | parked | unconnected floor holds them |
| STRAY VIA at (1,1) — DELETED via file edit (plus stacked 0.8/0.4 dup at (6.9,0.95) found+removed); DRC hole violation gone | done | −1 hole, −1 clearance |
| U5 EP29+VSS16→GND symbol surgery DONE (pins added to lib, U5 refreshed, stubbed to GND, ERC 0/0) + GUI sync APPLIED by owner + GND chain stubs (p5→EP→p16→pour), snapshot ring_pcb-ep-vss-gnd-done-floor156 | done | DRC 160→156; pads verified GND live |
| Netclasses/rules restore: ADOPTED via restart (DRC 234→160 verified live) | done | −32 width, −43 intra-fp |
| Silk cleanup + fab pack (JLCPCB) | pending | blocked until routed |
| Reroute 34×8 batch 1 DONE: DEC2 (A2→C32.2, 3 segs) + DEC3 (C2→C33.2, 4 segs) F.Cu 0.15 — first attempt crossed at (1.22,6.75) (restored via exact-uuid delete, no harm); fix = C32↔C33 swap (score re-PASS 100) + de-crossed geometry. DRC diff proves 4 items connected, 0 new non-zone violations | done | unconn 85→83 violations (4 items); +7 zone-noise (stale pour, clears at GUI re-pour); U3-via pair reclassified clearance→short (same GUI-delete item) |
| Reroute 34×8 next: crystals (/XC1/XC2 long runs + XL1/XL2 25mm east runs), then DCC (PARKED — B6 sealed), I2C/INTs, drive, power stars, rest | done | closed 2026-10-17: routed DEC2/DEC3/DEC4/XC-east×2/D11-A/D71-K (16 items, DRC-diff proven, 0 regressions); rest PARKED below — stop-trigger (zone-churn inflation + 1 restored batch + 1 via misfire), field left clean at 295/188/77 |
| Reroute 34×8 batch R2 DONE (XC1-east BCu 3 segs + XC2-east BCu 1 seg + DEC4 FCu 5 segs; U5 pad sizes surveyed) — DRC diff proves 5 more items connected, 0 non-zone regressions | done | +zone/edge form-noise only; XC1-U3-leg + XC2-U3-leg PARKED (B2/A1 sealed by DEC copper); TP1 vias 1+2 placed surveyed-clean |
| Reroute 34×8 DEC1 UNBLOCKED (2026-10-17): C31 pad2 → U3 B7, F.Cu 4 segs 0.15 (3.7,5.0→4.1,5.0→4.1,1.6→2.85,1.6→2.85,0.55); path **east of U3** found open (prior "B7 sealed" park reason superseded — that wall is the far-east D11-A x20.5 trunk, not here). Verified: DEC1 gone from unconnected, no new shorts/clearance | done | DRC 145 (74 unconn + 59 edge + 12 thermal; zero electrical) |
| ROUTING WALL (2026-10-17): remaining ~73 unconn are **cross-layer** (F↔B pads: GND pairs, +BAT/VCC stars, Y1/Y2/XL/ANT/DCC/I2C/INTs/J2/TP2/TP1/FEED/CHG/D11-K/VBUS) or walled by the x20.5 D11-A trunk (Q1-D, IR_PWM east leg). All need **vias (moratorium)** or **GUI interactive routing** — no same-layer unobstructed path remains | parked | blocks the reroute + fab pack |
| HDI decision + fab checklist (2026-10-17): U3 WLCSP fanout needs microvia (B6/D2/F6/G4 enclosed); **ACCEPT HDI** = 0.10 mm laser via-in-pad + rigid island under U3. Rules → `flex-bend-rules.md` §7/§8; fab Qs + assumptions → `checklist-manufacturer.md` | done (docs) | unblocks U3 routing; fab TBD (JLC first, else PCBWay/ALLPCB); microvias now allowed |
| VIA INCIDENT 2026-10-17: via3 (13.16,1.5) requested TP1-net landed on /XC1 (add_via assigns net by underlying copper, IGNORING net_name — NEW TRAP) + overlapped U5-south NC pads (survey miss) → short/hole/mask cluster, PERMANENT (no delete_via). VIA MORATORIUM REINSTATED for rest of job. TP1-east re-planned all-FCu but sealed by via3+R61 row → TP1 net PARKED pending via3 GUI-delete | parked | +8 DRC (all via3 cluster); GUI-delete list below |
| Q1-D attempt FAILED on 0.155 double-gamble (x20.5 vs D71.2/Q1.1 crossing) — 5 segs deleted by exact uuid, restore DRC-proven | parked | GUI push-and-shove; geometry in Notes |
| GUI-DELETE list (owner; no Konnect path): vias (2.0,2.73)VBUS under U3, (2.15,7.45)GND under C32, (37.59,0.66)BAT + (55.835,1.3)BAT outside outline, (13.16,1.5)XC1 misfire vs U5 pads; then GUI-delete both GND zones + re-pour 34×8 (add_copper_pour appends, never deletes) | done | owner-confirmed 2026-10-17 (vias deleted + zones re-poured; verify floor at next DRC batch) |
| PARKED nets for GUI (re-derived 34×8 walls, each proven 2+ ways): DEC1(B7 sealed) DCC(B6 sealed) XC1-B2/XC2-A1(sealed by DEC copper) XL1/XL2-U3-legs (D7 routable w/via(4.9,1.2), C7 sealed — via-lift session) TP1(pending via3 delete) RX0 P0.06/P0.07(F-row) INT1/INT2(U4-BCu) TOUCH_INT ANT (D1+C42+ANT1) J2-Pin_2/3 TP2-H1 IR_PWM(G4 sealed) D11-K CHG_PROG VBUS VCC-star BAT+-star D71-BAT+ I2C | parked | 77 unconn items; power stars after GUI pour |
| Pours: GUI-delete both GND zones + re-pour 34×8 + refill (Konnect cannot delete zones) | done | owner-confirmed 2026-10-17 |
| BAT1 in-plane fix EXECUTED (2026-10-17, KiCad live): native-flip **BAT1→F.Cu** + origin **(44.3,4)** → pads x31.8 at y1.8(NTC)/4(GND)/6.2(BAT+) [flip mirrored pad1↔3 in y, pad nets held]; **TP2→B.Cu** (31.48,4); **Y2→B.Cu** (28.6,4) [kept F at first but collided D61 — 1.32 mm² overlap → flipped to B]; **J2/L41 unchanged** (BAT1 F-courtyard 30.0–33.6 clears L41 on F and Y2/J2 on B; J2 shift not needed). Models: placed-instance scale x0.876 + offset z −0.25 (STEP origin is the cell bottom face, per parsed bbox z0..1.6) → cell sits side-by-side, bottom-flush with the FPC | done | score 100 PASS; DRC 143 after refill (74 unconn + 58 edge + 11 thermal, **zero** shorts/clearance/mask); snapshot ring_pcb-bat1-inplane-FCu-drc143 |
| OWNER REVIEW (placement deviations, all reversible/undoable): BAT1→B.Cu (battery on flex back — **SUPERSEDED by the in-plane row above: side-by-side same XY plane / Z-flush → BAT1 native-flipped to F.Cu**); J2 SWD→B.Cu (backside factory pogo); J1 rot90 @ (1.45,4.0); U1 rot90 @ (4.65,2.25); D61→(49.41,6.0); smalls shelf-packed y≈0.55-0.67 / 7.3-7.45 (not 2.2/6.3); U3/U5/TP1/J1 mid y=4 | pending | none — placement only |
| J1 pogo pads Ø2.0→Ø2.3 lib edit + footprint refresh + pad readback + DRC-verify (gap 0.24 ≥ 0.15; edges 0.1 inside 5.04×2.5 courtyard) | done | applied live (nets/pos/rot preserved, pads verified Ø2.3 BCu bare, VBUS lower); footprint-refresh quirk did NOT remap |
| Open Ring reference archived to `snapshots/` (2026-10-17): `open-ring-stackup.png` (their rigid-flex stackup = **6L, microvia L1–L2 + L5–L6, buried L2–L5, through in flex, flex ≈220 µm / rigid ≈480 µm, 100 µm PI coverlay**, ~0.5 oz outer Cu), `open-ring-schematic-ring.pdf`, `open-ring-schematic-charger.pdf`. Design reference only (Altium, **CC BY-NC-SA 4.0** — non-commercial) | done | — |
| **HDI ROUTING — tooling wall (2026-10-17):** Konnect's full catalog (228 tools across all toolsets) has **NO microvia / blind-buried-via tool** (`add_via` = through-via only) and **cannot change the stackup** (KiCad 10 #716). While KiCad holds the board, file edits are LOST → microvia fanout + HDI stackup are a **GUI / Board-Setup job** (exact steps in Notes). Non-microvia routing proceeds via IPC | parked | blocks only U3's 4 enclosed balls (D2/B6/F6/G4) + the stackup row |
| Reroute 34×8 batch **HDI-1** (2026-10-17): U3 **centre-pocket GND via** `(2.7,4.0) 0.5/0.3` (net auto-assigned GND from the underlying pour) + 4× F.Cu GND stubs `0.15` from **C4/C5/E3/F5** into it. Exact-pad geometry pre-checked (tightest 0.21 vs the 0.15 rule) | done | unconn **76→72** (C4/C5/E3/F5 tied to GND), total **246→242**; **0 new non-zone violations**; snapshot `ring_pcb-hdi1-u3pocket-gnd-drc242` |
| Reroute 34×8 batch **GND-2** (2026-10-17): 5 F.Cu GND stubs (c33 0.58,7.45→0.95,6.80; c39 3.83,7.34→4.06,6.80; bridge 13.50,6.70→14.80,6.70; c12a 11.51,0.66→11.51,1.10; c12b 11.51,1.10→11.00,1.45) + GND via (11.0,1.45) 0.5/0.3 + **solid-connect GND zone `U5_GND_STITCH`** poly (10.05,1.30)→(15.55,6.70) — U5.5/16/29 reachable by pour | done | unconn 72→66; snapshot `ring_pcb-gnd2-u5solidzone-drc238` |
| Reroute 34×8 batch **+BAT-1..3** (2026-10-17): **B.Cu bus lane y6.20** (x3.65–9.15 w0.3) + descents into U1.3/U2.1/U2.3 (pads 0.6×1.325 span y4.48–5.80, bus must be ≥y6.10) + t5 chain (9.15,6.2→10.53,6.2→10.53,4.0) into C21.1; **viaX (10.55,1.10) 0.5/0.3** ties C12.1→B chain (10.55,1.1→10.3,1.35→10.3,2.0→10.53,2.0→descend x10.53→C21.1); **east trunk on B.Cu lane y2.00 → REWORKED to F.Cu south**: D71.2 F x19.64 down (4.0→6.9), dogleg (19.64,6.9→21.74,6.9→21.74,7.45 R12.2), east y6.75 (21.74→29.2), **via (29.2,6.75ish @6.85) 0.5/0.3** → B y6.85 (29.2→27.4) → jog → **0.15 thread y6.70** (threads J2.1 pad bottom 6.41 / C52.2 pad top 7.02, 16.9 mm) → x9.1 descend → U2.3. BAT run: x29.2 F vertical (7.45→1.8) + y1.8 horizontal → **true +BAT tab (31.8,1.8)** | done | unconn 66→**+BAT 0 unconnected** (net complete: U1.3/U2.1/U2.3/R12.2/D71.2/C12.1/C21.1/BAT1.1); DRC 248/64/143; residual = 2 permanent-via geometry items (owner, below) + form noise; snapshot `ring_pcb-bat3-southrework-drc248` |
| **+BAT vias — 2 geometry residuals (2026-10-17, owner Tier-2 DONE):** ① viaX owner edit (pad 0.5→0.3, drill 0.25) created 3 NEW flags (annular 0.025 < 0.075; drill 0.25 < min-through 0.3; hole-to-copper 0.195 < 0.25) — **superseded by the (10.55,0.88) re-do below**; ② viaY (19.64,2.35) **DELETED** ✓; ③ bad via (17.2,3.55) **DELETED** ✓ | done | viaY + (17.2,3.55) shorts/traps cleared |
| Reroute 34×8 batch **GND-3** (2026-10-17): battery GND tab tie — F stubs (29.8,5.9→29.8,4.5→30.3,4.5 enters BAT1.2 west edge) + **via (29.8,5.9) 0.5/0.3** → B pour; shelf in-pad stitch vias **(19.70,7.40)** (R72.2 F→B pour) + **(23.34,7.40)** (C41.2 F→B pour); C40.2→C31.1 F stub; C42.2→C51.2 B stub routed AROUND C51.1's VCC pad ((16.74,0.55)→17.0 south→(17.0..18.64,1.2)→18.64 north); U4 west GND pads (18.21,3.55/4.00) B stubs + **via (17.2,3.55)** ⤫ SHORTS D71.1/L31.2 (bad via, owner); U4 south GND (19.97,5.385→5.7) + **via (19.97,5.95)**; U2.4 GND → x7.45 north → y0.45 east lane → x11.15 desc → **GND via (11.0,1.45)** | done | unconn 63→**60**; BAT1.2/R72.2/C41.2/C40.2/C42.2+C51.2/U4-west-trio/U4-south/U2.4 all tied to GND web (B pour + vias); J1.2 GND + U1.2/U2.2 confirmed pour-spoke-connected; snapshot `ring_pcb-gnd3-battab-stitch-drc260` |
| **GND-3 via residuals (owner GUI):** ① **via (17.2,3.55) — BAD, delete it** (F pad shorts D71.1 K-pad, B pad shorts L31.2 VCC; hole also flagged) — after delete, U4 GND stubs (18.21,3.55/4.0→17.2) dangle: reroute them to the B pour (extend east to x18.0 down y2.0 corridor or tie into C51/C52 shelf net later — assistant will re-do on next pass); ② **via (29.8,5.9) — move to (29.9,6.3)** (clearance + hole vs Y2.1 XL2 pad whose extent reaches ~0.25 closer than footprint math) — assistant will redo its 2 F legs to the BAT tab on next pass; both moves keep the same nets | pending owner | −4 errors (2 shorting + 2 clearance/hole pairs) |
| **viaX re-do (owner GUI, ~1 min):** current (10.55,1.10) pad 0.3 / drill 0.25 is a no-win pocket (pad 0.40 needed for annular vs pad ≤0.39 for hole-clearance to GND via (11.0,1.45) 0.57 mm away; drill 0.25 < min-through 0.3). **Solution (all calcs pass)**: select viaX → E → set position **(10.55, 0.88)**, diameter **0.45**, hole **0.3**. Still inside C12.1's pad field (fuses same net); distances vs GND via: pad-pad 0.251 ✓, hole-copper 0.326 ✓, hole-hole 0.426 ✓, annular (0.45−0.3)/2 = 0.075 ✓. Assistant then adds B seg (10.55,0.88)→(10.55,1.10) to rejoin the +BAT B chain. | pending owner | −6 flags (annular+drill+4×hole_clearance at (11,1.45)) |
| **Microvias CONVERTED (owner, done)** — all 4 verified F.Cu→In1.Cu in file (**D2 (1.7,4.2)/GND, B6 (3.3,5.0)/Net-(U3-DCC), F6 (3.3,3.4)/Net-(U3-P0.07), G4 (2.5,3.0)//IR_PWM_DRIVE**, pad 0.25/drill 0.10): B6-vs-U1.3 short cleared; min_microvia 0.2/0.1 set; annular ✓ via min 0.075. **Remaining bite**: 4 × via_diameter "board min diameter 0.3" — root cause = Default **netclass** `microvia_diameter: 0.3` in ring.kicad_pro (board min via is already 0.25) → owner: Board Setup → Net Classes → Default → **Micro via diameter 0.3 → 0.25** (its drill 0.1 already matches). B.Cu under all 4 spots verified empty at insertion. | done except netclass | −4 flags pending netclass edit |
| Reroute 34×8 batch **GND-4** (2026-10-17): (queued from GND-3 notes) C39.1 F stub is dangling — tie C38.2↔C39.1 pair via F→B pocket via or reroute to the west web; extend C36.1 bridge (13.5,6.7) to a F→B via; then VCC star (14 items), crystals XC1/XC2/XL1/XL2, DEC1–4, INT1/2, TOUCH_INT, P0.06/P0.07, RX0, TP1, SWD, TP2, IR_PWM, Q1-D, D11-K, CHG_PROG, VBUS, D71-K, ANT after owner converts microvias (D2 GND pair closes once In1.Cu GND plane/routing exists) | pending | unconn 59 → target ≤40 |
| **GND-4 batch (2026-10-17):** ① **C38.2↔C39.1 CLOSED** — in-pad through via inserted at (3.92,7.42) (F C39.1 ∩ B C38.2 pad overlap) — **owner must shrink its pad 0.8→0.45** (add_via defaulted; violates C38.1 clearance + bottom edge); ② **C36.1 CLOSED** — the B pour has a **south wall around y6.9–7.1 near x12–13** (fill ≠ zone polygon; only a fill lobe at x≤11.82 reaches y7.4) → C36.1 tied by B seg (12.50,7.44)→(11.75,7.35) w0.15 into the fill lobe; F bridge + F extension DELETED (were the original tie attempt, needed a via whose B pad crossed the +BAT y6.7 thread); ③ via (12.20,6.75) (added for the F-bridge tie) got **auto-reassigned to +BAT** by Konnect net-updater — now a harmless stray +BAT via touching only the thread (owner may delete, optional); ④ my first B-tie stubs crossed the +BAT y6.7 thread — deleted via IPC (thread untouched ✓). Legacy zones' south wall at y7.4生活质量 → **owner zone re-pour (Board Setup manual re-draw or DRC refill settings) would remove the y≤7.4 cap and the C38/C36 starved-thermal warnings** | done | unconn 59→**58**; owner: 1 pad-shrink + 1 optional via-delete |

Notes:
- U3 CIAA depop verified vs official Gerber; A1 top-left; pads Ø0.19.
- U5 UQFN: EP pad 29 + VSS ball 16 tie to GND at layout.
- D71 lens must face axial window: rotate so footprint local -y aims out the window
  (verified: lens-facing--y lands cathode on pad 1 = K net, anode on pad 2 = A net).
  Verify cathode mark to pad 1 at assembly + DMM diode check at bringup.
- BAT1: **now on F.Cu** (same plane as the components/cell, open-ring/Ultrahuman formation),
  origin (44.3,4), pads x31.8 at y1.8/4/6.2 — **net order FILE-VERIFIED 2026-10-17: pad1=+BAT @y1.8,
  pad2=GND @y4.0, pad3=NTC @y6.2** (footprint translates pads unrotated; Konnect's pad read was
  reversed, DRC proved it — NTC tab is on the SOUTH, +BAT tab on the NORTH side of the cell;
  tab order 1/2/3 top-down UNCONFIRMED against the real cell at order, but net mapping now
  matches the footprint strict). Model is the stock **29×7×1.6 flat envelope**, placed-instance **scale x0.876
  → 25.4×8**, **offset z −0.25** so the cell bottom is flush with the FPC bottom (STEP origin = cell
  bottom face); vendor CAD replaces it at order. Fab ±12.7×±4.0, tabs at cell west edge.
  **Formation: side by side with the PCB on the same XY plane, Z-flush** — cell body east of the
  outline, only tabs + a 1–3 mm wire joint overlap the board end.
- `update_pcb_from_schematic` will NOT apply `footprint_id_changed` conflicts (tried 3×);
  workaround is delete-component + re-sync (adds apply cleanly). No placement worth
  preserving is lost (parts were at default scatter).
- Live IPC reads+writes work on 10.0.6 + Konnect 0.13.0 (proven: get_component_list,
  placements, save). kicad-cli file tools (render, DRC-without-sync) only see SAVED
  state — always `save_project` before render/verify.
- Pass-1 failure map (score 20): BAT1 courtyard (~8×4) collides Y1/U2/C21/C22/C35/C36/C12;
  U5/TP1/D61/R61/Q1 cluster overlaps (TP1 4.5×4.5 too close to U5/Q1/D61/R61); J1 outside outline
  (move x→2.6); D61 outside outline (move y→6.0); J2/TP2/C36/U3 graze cluster;
  Y2/C37/C38/C39/C34 graze cluster. Fix = two-row packing (small passives y≈2.2/6.3,
  big ICs y≈4) + move BAT1 clear of the 8–18 zone.
- Pass-2 solution — **ARCHIVE (57×8 outline only)** (score 100 PASS, snapshot ring_pcb-placement-pass2-score100_1792080880):
  F-Cu-only proven infeasible on paper (bottom shelf 61.8 mm + U3/U5/TP1 full-height 14.3 mm
  > 57 mm even with perfect pairing; v1–v5 packer runs 70.0→59.7 mm). Resolution:
  BAT1→B.Cu (cell sits skin-side, skill §6 big-parts-on-back precedent) + J2 SWD→B.Cu
  (backside factory pogo) + J1/U1 rot90 (electrically neutral rigid rotations).
  **Superseded 2026-10-17: 34×8 two-sided relayout (BAT1 side-by-side same-plane → F.Cu).**
  D61→y6.0 exact per fix note. D71 rotation 0 untouched (lens load-bearing).
  True courtyard sizes used (SOT-23-5/6 = 4.1×3.4 fp_line art, U3 = 4.59×4.99,
  U5 = 5.2×5.2, TP1 = 4.5×4.5, D71 = 5.0×2.2, J1 = 5.04×2.5, J2 = 5.31×1.5).
  All inter-courtyard gaps ≥0.25 mm; F-side right edge 56.91. Decoupling improved vs
  pass 1 (C40 0.955 vs 2.205, C39 1.53 vs 2.205, all 7 within limits).
  Packer scripts kept at %TEMP%/opencode/pack6.py for the routing phase.
- Routing record (2026-10-16, snapshot ring_pcb-routing-fcu-complete-parked14_1792109812):
  DRC floor 234 = 78 edge (0.5 setup vs 0.35 actual, form-forced) + 64 unconnected (parked/NC)
  + 44 intra-fp (0.2-live-rule artifact, gone at 0.15) + 32 track-width (0.15-signal artifact)
  + 14 starved-thermal (benign, GUI re-pour solid) + 1 hole (stray via) + 1 mask (U5 stacked pads).
  ZERO crossings, ZERO shorts. Routed: /XC1 /XC2 DEC1 DEC2 DEC4 D11-A /5V_VBUS VCC(C51/C52→U4)
  BAT+(BCu trunk + 3 vias + FCu star: U2p1/p3 C21 C12 R12 U1p3) P0.07(U5→R52) TP1(R61→TP1, D61→TP1pad)
  D71-K Q1-D D71-BAT(via+BCu) GND(pours). Vias permanent: (6.9,0.95) (37.59,0.66) (2.15,7.45)
  (55.835,1.3) BAT 0.6/0.3 (all surveyed ≥0.25) + STRAY (1,1) DELETE IN GUI.
- PARKED GUI cluster (each proven 2-3 ways, edge-math in session log): U3 interior balls
  DCC(B6 sealed 4×0.4) DEC3(C2 sealed, t6/S1 cage) XL1(D7 walled by DEC runs) XL2(C7 walled)
  ANT(D1 walled) TOUCH_INT(H6 sealed) IR_PWM(G4 sealed) INT1(G7)/INT2(F4, TP2-blocked) I2C-U3
  (F6 sealed/F7 walled) SWD F1/G1 + TP2-H1 (t6-blocked west) RX0(U5 field sealed) P0.06 (band fits
  1 jog not 2) D11-K + CHG_PROG (west-field 3-net tangle) C11-VBUS VCC-stubs(U4p12 U2p5 U5-17
  C22 R51/52 D61p5) C37/38/39/40/41/42-signal sides. GUI tools: microvia fanout (0.37 fits
  0.4-pitch: 0.075+0.2+0.095) or move DEC caps east of wall or re-place C37/38→Y2, C39/40→U3.
- SEQUENCING RULE (learned 3 crossings): every new segment checks against ALL live copper
  (pads + just-placed traces via query_traces), never pads alone. Width-slip rule: recompute
  clearances with the ACTUAL route width (0.3-power vs 0.15-signal) before firing.
- PRO-FILE vs LIVE (critical): any save_project / run_drc(sync) rewrites .kicad_pro from
  KiCad's in-memory rules, WIPING file-side netclass edits. Rule changes stick only via
  GUI or owner close+reopen (file currently CORRECT — do not save before reopen).
- add_via schema: {board, net_name, x, y, pad_size, drill} (no diameter/viaType). NEVER
  test-fire with dummy coords — vias are permanent (see stray (1,1)).

## HDI GUI task (owner) — microvia fanout + HDI stackup (2026-10-17)
Why GUI: Konnect exposes no microvia/blind-via tool and cannot change the stackup; KiCad-while-open
discards file edits. Everything else keeps routing over IPC.

**A. Microvias — 4 only (U3's enclosed balls), 0.10 mm laser via-in-pad, F.Cu→In1.Cu:**
| ball | pad (mm) | net | escape on In1.Cu |
|---|---|---|---|
| D2 | (1.7, 4.2) | GND | drop to GND plane |
| B6 | (3.3, 5.0) | Net-(U3-DCC) | In1 run → C40.1 / C39.2 (needs a matching In1 via at the cap) |
| F6 | (3.3, 3.4) | Net-(U3-P0.07) | In1 run → R52.1 |
| G4 | (2.5, 3.0) | /IR_PWM_DRIVE | In1 run → R72.1 |
In pcbnew: place a via centred in each pad, set its type to **Blind/Buried**, layer pair **F.Cu–In1.Cu**,
size **0.25 mm**, drill **0.10 mm** (KiCad treats an adjacent-layer blind via as a microvia). Confirm
the via inherits the pad's net. Menu paths vary by version — the invariant is layer pair + 0.10 drill.

**B. Why the rest is routable (key fact):** In1.Cu and In2.Cu currently carry **no zones** (only F.Cu +
B.Cu GND pours exist) → they are **free signal layers**. So every other U3 ball escapes radially on
F.Cu (perimeter: row A/H + col 1/7) or through the pocket (B2/C2, C4/C5/E3/F5, D3/D6/E6, F4) and drops
to In1/In2 with a normal through-via for the long run east.

**C. Stackup (Board Setup → Board Stackup), to mirror Open Ring:**
4 Cu (F/In1/In2/B), ~0.5 oz; polyimide/adhesive dielectrics ~0.05–0.06 mm each (current PI 0.06
placeholder is fine); PI coverlay 0.025–0.1 mm on flex; finish **ENIG**; **not** impedance-controlled
(prototype). Set the **min via drill ≤ 0.10** / **min via size ≤ 0.25** so DRC accepts the microvias
(now 0.15/0.35).

## VCC star routed (2026-10-17, assistant IPC) — 13 of 14 pads tied, unconn 58→51
Owner applied all 4 via ops 2026-10-17 (verified in file); B stub (26.2,5.9)→(26.2,6.2) closed the
J2.1↔D61 bridge. **Final gate DRC: 173 total / 51 unconnected / 63 errors / 110 warnings — the only
errors are 2× J1 edge (baseline), 1× zones_intersect (stale zone, clears on re-pour) and 9× starved
thermal (benign). ZERO shorts / clearance / hole / mask violations.** Snapshot `ring_pcb-vcc-drc52`
(pre-owner-fix) → next snapshot after this DRC.
All VCC copper is new (the net had zero copper). Topology (all w0.15):
- **F west spine**: `(3.72,2.6)→(4.03,2.6)` H7 jog → mast `(4.03,2.6)→(4.03,6.6)` (0.16 clear of
  U3 col-7 balls) → south trunk `(4.03,6.6)→(15.3,6.6)` (runs **under TP1**; TP1 = 4×4 mm F pad at
  (7.67,4) = x5.67–9.67 × y2.0–6.0, so the whole mid-board F is walled) → U5.17 branch
  `(15.3,6.6)→(15.3,4.4)` + `(15.3,4.4)→(14.9,4.4)`; A7 jog `(3.72,5.4)→(4.03,5.4)`.
- **F north spine**: `(15.3,4.4)→(15.3,1.65)` (x15.3 channel between U5 east pads ≤15.07 and C11
  pads from 15.62) → `(15.3,1.65)→(18.44,1.65)`; U4.8 bridge `(18.44,1.65)→(18.44,2.6)` + via
  (18.44,2.7); C51.1 branch `(18.0,1.65)→(18.0,0.7)` + in-pad via (18.0,0.575) — C51.1's B pad is
  sealed by the GND tie C42.2→C51.2, so F passes over it and dives in-pad.
- **B east**: via(18.44,2.7) ↔ U4.8 pad; `(16.9,2.74)→(18.44,2.74)` (L31.2→U4.8);
  `(17.5,2.74)→(17.5,2.15)` → `(17.5,2.15)→(25.72,2.15)` (above U4 row, 0.175 clear) →
  `(25.72,2.15)→(25.72,5.9)` → `(25.72,5.9)→(26.2,5.9)` (J2.1); U4.12 tap `(20.32,2.15)→(20.32,3.6)`.
- **U4.5 (B, west side)**: `(16.2,2.94)→(15.7,2.94)` → `(15.7,2.94)→(15.7,5.9)` →
  `(15.7,5.9)→(17.5,5.9)` → `(17.5,5.9)→(17.5,4.5)` → `(17.5,4.5)→(18.0,4.5)`. The x15.7 corridor
  sits between Y1.2 (/XC1, x13.97–15.37 × y2.3–3.5) and L31.1 (DCC, x15.97–17.17 × y4.63–5.50).
  U4.5 cannot be reached from the east: U4's interior is sealed (0.25 mm pad gaps) and the GND stubs
  `(18.21,3.55)→(17.2,3.55)` + `(18.21,4.0)→(17.2,4.0)` close the north-west.
- **South row (F)**: `(11.14,6.6)→(11.14,7.45)` R51.2 · `(12.74,6.6)→(12.74,7.45)` R52.2 ·
  `(13.9,6.6)→(13.9,7.34)` C22.1 (x13.9 clears U5.13's pad edge 13.545) · via (13.75,7.34) in
  C22.1's pad → **B bridge `(13.75,7.34)→(18.0,7.34)`** → C52.1's B pad (the only B route south of
  the +BAT thread; y7.34 passes 0.305 over C36.2's pad).
- **D61.5 (F) / J2.1 (B)**: via (26.2,5.9) in J2.1's pad *(move to (26.2,6.2) — see below)* → F
  `(26.2,6.2)→(24.4,6.2)→(24.4,4.0)→(26.08,4.0)→(26.08,3.3)` (enters D61.5 between its pad rows).

**Hard ground truths learned (do not re-derive):**
- TP1's F pad is 4×4 mm at (7.67,4): x5.67–9.67 × y2.0–6.0 is off-limits on F.
- D71 pads 1.25×1.7 at (16.39,4.0)/(19.64,4.0); ANT1 pads 1.2×1.8 at (21.87,4.0)/(24.77,4.0) (B).
  **+BAT F wall** = x19.35 (y3.85–6.95) + x19.64 (y1.9–4.15) + lane y6.8 (x19.2–21.9):
  F cannot cross x≈19.5 between y1.9 and y6.95.
- `get_component_pads` returns sx/sy **swapped** for rotated pads (U4, D61, L31, Y1, U2 …):
  sanity-check that adjacent pads do not overlap. D61 pads are 0.6 wide × 1.325 tall;
  L31 are 1.2 wide × 0.875 tall; Y1 are 1.4×1.2.
- **`add_via` binds the net from touching copper**, ignoring `net_name`: a via dropped in open pour
  becomes GND. Place VCC vias on a VCC pad (or after the VCC track exists).
- Konnect has no via delete/move → every via error below is an owner GUI action.

**OWNER GUI via surgery — DONE 2026-10-17 (all four verified in file):**
1. ✅ DELETED via (18.05,7.34) — was shorting R71.2 (D71-K) on F.
2. ✅ DELETED via (25.6,4.4) — was auto-labelled VCC, 0.005 mm from ANT1.2 (B).
3. ✅ MOVED via (26.2,5.9) → (26.2,6.2) — clears D61.2 (GND pad reaches y5.80), still in J2.1's pad.
4. ✅ MOVED via (13.75,7.34) → (13.79,7.34) — hole clearance to C36.2 now legal.

VCC vias on board (all 0.45/0.3, all surveyed): (18.44,2.7) U4.8 bridge · (18.0,0.575) C51.1
in-pad · (13.79,7.34) C22.1 in-pad → B bridge · (26.2,6.2) J2.1 in-pad → D61.5 bridge.

After those, VCC is one island except **U2.5**, which remains sealed: its B pad
(8.49–9.81 × 2.56–3.16) is enclosed by the GND lane/viaX (north), the +BAT x10.53 wall (east),
U2.4 / x6.6 (west) and the +BAT y6.2 bus (south).

## +BAT x10.53 wall rerouted for U2.5 (2026-10-17) — wall cut, +BAT re-tied, bus↔thread bridged
Discovery: **+BAT was split in two islands** — west {bus y6.2, U2 pads, x6.6 lane, C12/viaX} vs
east {thread y6.7, x29.2 trunk, BAT1 tab}, no bridge. Fixed: added `(9.15,6.2)→(9.15,6.7)` w0.15.
- Deleted the wall's upper half `(10.53,2.0)→(10.53,4.0)`, `(10.3,2.0)→(10.53,2.0)`,
  `(10.3,1.35)→(10.3,2.0)`, `(10.3,1.35)→(10.55,1.1)`. C21.1 keeps its tie through the lower wall
  `(10.53,4.0→6.2)` → `(9.15,6.2)→(10.53,6.2)` → bus.
- C12/viaX re-tied with a thin wall, jogged to clear the GND via (11,1.45) and the VCC via site:
  `(10.5,1.0)→(10.5,2.1)→(10.62,2.5)→(10.62,3.9)` w0.15 (top inside the viaX pad, bottom inside
  C21.1's pad).
- **U2.5 escape — DONE 2026-10-17:** B `(9.15,2.86)→(9.15,1.42)→(9.95,1.42)` → via
  (9.95,1.42) → **In2.Cu** `(9.95,1.42)→(9.95,3.5)→(16.57,3.5)→(16.57,2.7)` → in-pad via at
  L31.2 (16.57,2.7) → VCC B-east island. **VCC 14/14, zero VCC ratsnest.**
  Why the F detour failed: at y1.42 the F layer is walled by C12's pads + the C12/viaX via + the
  GND via (11,1.45) *F pad* + U5's north pads (y1.65–2.47); B is walled by the +BAT wall
  (y1.0–3.9). In2 (free signal layer, as designed) goes under all of it.
  Vias used (both 0.45/0.3, surveyed): **(9.95,1.42)** and **in-pad (16.57,2.7)** in L31.2's
  B pad (0.225 to D71.1's F pad, 0.30 hole clearance).
- The +BAT wall now sits at x10.5 (y1.0–2.1) jogged to x10.62 (y2.5–3.9), w0.15 — thin but it
  only carries the C12 decoupling ripple; the main +BAT current path is bus/U2 pads/thread.

Hard-won rules:
- **`route_trace` also binds net from touching copper** — a segment starting in bare pour comes out
  GND even though the call reports VCC. Start every segment on a pad/via/track of the right net.
- **Through vias exist on In1/In2 too** — an F-layer route must clear every through-via pad, not
  just pads of its own layer (the (11,1.45) GND via's F pad killed the y1.42 route).
- F/B both walled in a spot does not mean blocked: In1/In2 are free signal layers (documented in
  the HDI section) - a through via pair is cheaper than a 10-segment detour.

## Crystal cluster (XC1/XC2/XL1/XL2) — partial, 2026-10-17
Done: **XC1 `C35.1 → Y1.2`** on B — `(12.5,0.7)→(12.5,1.2)→(14.67,1.2)→(14.67,2.75)` (both pads
north of the +BAT thread). 1 of 8 crystal items closed.

Structural blockers found (all measured, do not re-derive):
- **+BAT thread y6.7 is a continuous B wall x9.1–27.4.** XC2 (`C36.2` south ↔ `Y1.1` north) and
  XL2 (`C38.1` south ↔ `Y2.1` north) straddle it → each needs an In2 hop (2 vias per net).
- **XL1 (`C37.2` north ↔ `Y2.2` north) has no B corridor west→east**: the GND stub at x7.45
  (y0.45–2.86), the +BAT x6.6 lane (y1.35–6.2), the VCC B-east run at y2.15 (x17.5–25.7) and the
  GND via (24.3,1.5, pad 0.6 → top y1.8) each cut the candidate rows. An earlier y1.95 attempt was
  reverted (10 segments deleted): it crossed the GND stub and the +BAT lane and sat 0.2 from the
  VCC y2.15 run.
- **U3 legs**: `B2` is an interior ball (needs a microvia, but In1 at the field is the
  `In1_GND_pocket` → would short to GND); `D7`/`C7` are boxed in by the VCC mast at x4.03
  (col-7 ball edge 3.795 → 0.16 gap, needs 0.45). `A1` (row A) is reachable.

**U5 full pad map (correct this time):** west col x10.37–11.19 at y2.8/3.2/3.6/4.0/4.4/4.8/5.2
(pads 1–7); north row y1.65–2.47 at x11.52–13.92 (22–28); east col x14.25–15.07 at y2.8–5.2
(15–21); south row y5.53–6.35 at x11.52–13.92 (8–14); EP29 (12.72,4) 2.65×2.65.
→ **No via fits inside any U5-adjacent pad** (the C21.1 experiment shorted U5.4/U5.5).

**Open owner action:** DELETE via **(10.53,4.0)** (+BAT) — it was placed in C21.1 to move the C12
tie to In2, but it sits on U5.4 and shorts U5.5 (GND). The C12 wall is restored, so +BAT is
connected without it.

Decision needed before the rest of the crystals: via budget (In2 hops ≈ 10 vias) vs. reworking the
VCC mast to free U3's col-7 escape.

## BAT1 footprint realigned (2026-10-17, owner mock-up)
Cell must sit **beyond the PCB's right edge**, connected by flex tail + thin cable (pads stay on the board).
Library footprint `lib/Library.pretty/Battery_Curved_GRP1507030.kicad_mod` edited (backup = .bak):
- F.Fab cell body: `(-10.1,-4)..(15.3,4)` -> world **x34.2..59.6** (25.4 long, starts 0.2 after the
  34 mm edge). Was -12.7..12.7 = world 31.6..57.0 (overlapped the board by 2.4).
- Reference `BAT1` moved from F.SilkS (0,-2.75) to **F.Fab (2.6,0), 3 mm font** -> big green label
  centered in the cell body, as in the mock-up.
- Value moved to (2.6,3.4); STEP + WRL model offsets x +2.6 so the 3D cell follows the new body.
- **Pads untouched** (local -12.5 -> world 31.8, y1.8/4.0/6.2, 3x2): no copper/nets/DRC change.
Owner action: pcbnew -> select BAT1 -> right-click -> Update Footprint from Library (or Tools ->
Update Footprints from Library). Pads must NOT move; the cell outline and BAT1 label jump east.

J1 pogo pins: **keep at the west end** (as the mock-up). The battery end is full - Y2 pads reach
x29.3, TP2 sits at 31.48, BAT1's own pads span x30.3-33.3 on F - so a pair of 2.3 mm pogo pads does
not fit there without relocating Y2/TP2, and it would lengthen the VBUS input run to U1 at x4.6.
Only cleanup worth doing: nudge J1 ~+0.4 mm in x (1.45 -> 1.85) so the pads clear the 0.35 mm
board-edge rule (currently 0.30, the 2 J1 copper_edge_clearance errors). Free to do now: VBUS is
still unrouted.

## 3D model hygiene (2026-10-17)
- **Every footprint had BOTH its STEP and WRL twins visible** -> double geometry / z-fighting. Rule:
  one model visible per footprint. BAT1 + D71 now show their WRL only; STEP hidden (offset/scale kept).
- The STEP twins (Battery_LPCV170729.step, SFH4646.step) carry the SAME converter palette
  (grey / gold / black / cream 0.824,0.820,0.781) - not real part materials. The cream faces are
  what looked like "two white squares" on the cell and the white box on D71. KiCad's 3D viewer has no
  per-model colour override, so colour lives in the model file.
- Recoloured the hand-authored WRLs (lib/3D): Battery_LPCV170729.wrl -> dark wrapper 0.14
  (was light grey 0.72); SFH4646.wrl -> near-black package 0.07 (was beige 0.82).
- BAT1 model transform (all three: fab rect, reference, WRL): body world x34.2-59.6, i.e.
  WRL scale x0.876 + offset x2.6; reference on F.Fab at body centre (world 46.9,4) 3 mm font.
- NOTE: a footprint field position lives on the BOARD (KiCad keeps it on "update from library"), and
  every save_project rewrites the file from KiCad's memory - so field patches must be the LAST edit,
  followed by File > Revert in pcbnew.

## Schematic: charging rework to nPM1100 + inductive (2026-10-17)
Option B approved. ERC **0 errors / 0 warnings** (kicad-cli sch erc). Backup chain:
ring.kicad_sch.bak2 -> .preblock -> .preclean -> .prefix -> snapshots/ring_sch-npm1100.sch
Removed: U1 MCP73831, U2 TPS78230, J1 pogo pads, R11 PROG, D11/R12 LED chain, C11, C21, C22.
Added: U1 = **nPM1100** (new symbol in kinesis_smart_ring.kicad_sym, 25 balls per DS 8.1),
COIL1 flex connector, D1-D4 BAS40-04 bridge, DZ1 BZT52C5V6 clamp, C1 22uF + C2 100nF on 5V_VBUS,
L1 2.2uH (SW->VCC), C3 22uF + C4 2.2uF on VCC, C5 2.2uF DEC, C6 2.2uF VSYS, R11 ICHG,
R2 10k NTC, R3 100k SHPHLD pull-up, D11 + R12 charge LED (CHG), PWR_FLAGs on 5V_VBUS/VCC/+BAT.
Nets: 5V_VBUS (rectified), +3.7V_BAT, VCC (3.0V), SW_BUCK, DEC_RAIL, VSYS_RAIL, CHG_LED, LED_A,
PNTC_BAT, ICHG_SET, SHP_HOLD, PMIC_SHIP -> U3 pin A5 (P0.30) = firmware ship-mode control.
TODOs before layout: (1) R11 value per DS 6.2.5 for ~12 mA (0.5C of 25 mAh) - currently R_ICHG_TBD;
(2) confirm VOUTBSET0/1 = 1,1 -> 3.0 V in DS 6.1; (3) create the WLCSP-25 footprint + 3D;
(4) schematic is drawn label-based (stubs+labels) - electrically clean, tidy later if wanted.

## Footprint: WLCSP-25 for nPM1100 (2026-10-17)
`lib/Library.pretty/WLCSP-25_2.075x2.075mm.kicad_mod` created via konnect.create_footprint:
- 25 pads A1..E5, 5x5 grid, **0.4 mm pitch**, 0.25 mm circles, F.Cu/F.Mask only (**no paste** - BGA).
- A1 = top-left at (-0.8,-0.8); rows A..E top->bottom, cols 1..5 left->right (matches DS 8.1 ball map).
- Courtyard 2.35 mm sq, silk 2.15 mm sq, pin-1 marked.
- **Verified the other 36 footprints in Library.pretty are byte-identical** (SHA-256 before/after, 0 changed);
  the board `ring.kicad_pcb` was not touched.
Schematic U1 already points at `Library:WLCSP-25_2.075x2.075mm`.

## Schematic rebuild to skill discipline (2026-10-17)
ERC **0 errors** / 84 warnings (all cosmetic: 74 endpoint_off_grid from pin-derived 0.635 steps,
9 dangling wire offcuts, 1 pre-existing multiple_net_names at #PWR003 near BAT1).
- Old label-stub block deleted (58 labels, 59 wires); rebuilt as real copper per kicad-schematic §12:
  coil->bridge AC trunks, DC node with 5V_VBUS label, GND return, DZ1/C1/C2 clamp+bulk.
- U1 rails: VBUS->5V_VBUS; VBAT/VSET0/VSET1->+3.7V_BAT; VOUTB/VTERMSET->VCC; ISET/MODE/SHPACT->GND;
  AVSS/PVSS->GND; D+/D-/ERR no-connect. Signals wired pin-to-pin: SW->L1->VCC, DEC->C5, VSYS->C6,
  NTC->R2, ICHG->R11, SHPHLD->R3->+BAT, CHG->D11->R12->+BAT.
- Section boxes rebuilt + renumbered: 1 Charge Coil Entry, 2 Bridge+Clamp, 3 nPM1100 Charger,
  4 3.0V Rail+Decoupling, then 5 MCU, 6 Antenna, 7 IMU, 8 Touch, 9 IR Emitter, 1B Battery Arc.
  Gaps 1.3 mm; backups ring.kicad_sch.bak2/.preblock/.preclean/.prefix/.preboxes + snapshot.
- REMAINING cosmetic: stage-3 rail labels overhang box 2's right edge (move C2 west or widen boxes);
  PWR_FLAG value texts sit on the diode row; off-grid endpoints can be snapped.

## Support row relocated into the empty strip (2026-10-17)
Moved R2/R11/R3 from y150-161 and D11/R12 from y168-185 into the free band under the
antenna stage (y66-96, x49-83), which was empty; the bottom of the sheet is now clear.
- Deletion was done by wire-chain flood from each part's pre-move pin coordinates (26
  segments) - NOT by region filter. The earlier region-filter attempt wiped C1/C2/C5
  returns and BAT1/C12 wiring and was reverted from snapshot ring_sch-npm1100-wired.sch.
- Routing: NTC E1 -> x57.15 -> R2.1 ; ICHG E2 -> x59.69 -> y66.04 -> R11.1 ;
  SHPHLD D3 -> x64.77 -> y84.5 -> R3.2 ; CHG E4 -> x98.43 (avoids PWR_FLAG #PWR051 at
  97.79) -> y88.9 -> x73.66 -> D11.1 ; D11.2 -> R12.2 ; R12.1 -> +3.7V_BAT.
- D11/R12 dropped to y94 because at y80 their bodies/value text collided with the
  R2/R11/R3 row (pin-derived y = 93.98, not 94.01).
- Boxes: 3 shrunk 62->50 tall, 4 shrunk 90->46 tall and retitled (L1, C3-C6 only),
  new "4A. Support + Charge LED" at (49,63.6) 34x36.
- ERC 0 errors / 63 warnings (56 endpoint_off_grid, 6 dangling offcuts, 1 pre-existing
  multiple_net_names at #PWR003). Rail labels re-flipped 180 deg so text clears U1 pin names.
- REMAINING cosmetic: value texts in 4A overlap (R_ICHG_TBD, White 0402, 100k, GND);
  C3-C6 value/rail labels crowd on the right side of U1.
- Backup: ring.kicad_sch.preboxes2.

## "Doodle" removed: text_box font-size bug (2026-10-17)
Root cause: the PowerShell box-patching used [regex]::Replace(,'\(size [^\)]+\)','(size W H)'),
which replaces ALL matches - both the box size and the (font (size ...)) inside (effects). Boxes 3, 4
and 4A therefore drew their titles at 26.7 / 21.6 / 34 mm, producing giant stroked glyphs that read
as swooping blue "doodling" across the sheet (there was never any graphic art in the file: 0 top-level
polylines/arcs/circles).
Fix: set only the font size after (font back to 1.27 1.27 in those three boxes; all 11 boxes verified at
font 1.27x1.27. ERC unchanged 0 errors / 63 warnings. Backup ring.kicad_sch.predoodle.
Lesson: patch (font (size ...)) by index, never by a global (size ...) regex.

## Sections 1-3 uncrammed into the lower band (2026-10-17)
- C1, C2, DZ1 moved out of the bridge's top-right corner into the empty band (C1 52.07/162.56,
  C2 62.23/162.56, DZ1 54.61/177.8), re-terminated with local 5V_VBUS labels + GND symbols.
  Their old GND symbols #PWR047/048/049 retired; old 5V labels removed.
- The three battery/layout notes ("BAT1: PCM cell required,", "else populate U0 protector.",
  "Stitch C35/C36 GND at MCU pads") moved off the bridge to x155 / y178,184,190.
- Box 2 grown to 35.2x82 (y108-190) and box 3 to 26.7x86 (y104-190): their titles now fall at the
  bottom edge instead of on top of C1/C2 and the GND row.
- Box 1B (Battery Arc) shifted to start at x99.5 so it no longer collides with box 3 / the notes.
- ERC 0 errors / 63 warnings. Backup ring.kicad_sch.preuncram.
- KNOWN REMAINING: box 4 (3.0V Rail, x99.3-120.9 y104-150) still sits inside box 5 (MCU, x95.25-
  185.42 y24.13-153.67), and box 3 overlaps box 5 by 2.75 mm in x. Root cause: L1/C3-C6 live at
  x100-107, inside the MCU stage's x-range. Fixing it means relocating that cluster into the
  y155-190 band; BLOCKED because the x106.68 vertical is the GND trunk feeding C35/C36 (crystal
  load caps) - it must be replaced by a GND symbol at (106.68,113.03) before C4/C6 can move.
  Do NOT delete that vertical without adding the GND symbol first (verified: removing it makes
  C35's pin float and ERC errors).

## Field/layout spacing pass (2026-10-17)
- reset_schematic_field_positions applied sheet-wide (57 fields): every Reference/Value now sits on its
  library anchor carried through rotation. This fixed the 4A row (R2/R11/R3 values now vertical beside
  their bodies instead of one overlapping line) and U1/L1/C3-C6.
- C4 and C6 moved from x106.68 to x113.03 (12.7 mm pitch from C3/C5, was 6.35 mm). New VCC/GND symbols
  added at the new pins; C6.1 tied into the existing VSYS trunk at (109,135.89).
- PWR_FLAG Value texts hidden on all 4 placed flags (they were printing "PWR_FLAG" over C3).
- Box 4 retitled "4. 3.0V Rail" (the long title wrapped across the caps) and grown to 21.6 x 49.5.
- GND driver restored: PWR_FLAG added at (203.2,125.73) onto the battery GND symbol; ERC back to 0.
- ERC 0 errors / 63 warnings (57 off-grid, 6 wire offcuts). Snapshot ring_sch-npm1100-spaced.sch,
  backup ring.kicad_sch.preflags.
- STILL TIGHT: C31-C34 (MCU decoupling) sit at 2.5 mm pitch - their four "100nF" values overlap; that
  row needs a relayout, not a field reset. Also R12/'680R'/'+3.7V_BAT' at the bottom-left of 4A are
  still close, and box 4 remains inside box 5 (the rail caps live in the MCU stage's x-range).


## Side-view placement - to scale (1 column = 1 mm)

Rows run **outer to inner**: the cell is bonded on the outer face, then F.Cu, then B.Cu.
The flex runs the full circumference (0-59.4 mm). No component sits on the **cell side**: F.Cu
carries routing only (safe under coverlay). The **inner face** carries the printed coil and, past
it, the low-profile parts. The 6-column gutter is the row label, not board area.

#### F.Cu allocation - 1 column = 4 mm, rows = 2 mm bands (y = 8 mm at top)

```mermaid
%%{init: {"block": {"padding": 0}}}%%
block-beta
  columns 13
  space:1 space:1 space:1 space:1 space:1 space:1 F0_6["DZ1"]:1 F0_7["DZ1"]:1 space:1 space:1 space:1 space:1 space:1
  space:1 space:1 space:1 F1_3["Q1+R61"]:1 F1_4["Q1+R61+2"]:1 F1_5["R71+TP1"]:1 F1_6["C1+C12+2"]:1 F1_7["C1+C12+3"]:1 space:1 space:1 space:1 space:1 space:1
  F2_0["ANT1+C41+2"]:1 F2_1["ANT1+C42"]:1 space:1 F2_3["D71+Q1"]:1 F2_4["D71+Q1+1"]:1 F2_5["D71+R71+1"]:1 F2_6["C1+C12+3"]:1 F2_7["C1+C12+6"]:1 space:1 space:1 space:1 space:1 space:1
  F3_0["ANT1"]:1 F3_1["ANT1"]:1 space:1 F3_3["C51+C52+1"]:1 F3_4["D71"]:1 F3_5["D71+TP1"]:1 F3_6["D11+TP1"]:1 F3_7["D11+R11+2"]:1 space:1 space:1 space:1 space:1 space:1
  classDef occ fill:#1b3556,stroke:#6fa8ff,color:#e6efff
  class F0_6,F0_7,F1_3,F1_4,F1_5,F1_6,F1_7,F2_0,F2_1,F2_3,F2_4,F2_5,F2_6,F2_7,F3_0,F3_1,F3_3,F3_4,F3_5,F3_6,F3_7 occ
```

#### B.Cu allocation - same grid

```mermaid
%%{init: {"block": {"padding": 0}}}%%
block-beta
  columns 13
  space:1 space:1 space:1 B0_3["J2+R51+3"]:1 B0_4["R52+TP2+1"]:1 B0_5["D61"]:1 B0_6["D3+D4+1"]:1 B0_7["D3+D4"]:1 B0_8["COIL1"]:1 B0_9["COIL1"]:1 B0_10["COIL1"]:1 B0_11["COIL1"]:1 B0_12["COIL1"]:1
  space:1 B1_1["C35+C36+3"]:1 B1_2["C33+C34+7"]:1 B1_3["C33+C34+4"]:1 B1_4["TP2+U4+1"]:1 B1_5["D61+U5"]:1 B1_6["D1+D2+3"]:1 B1_7["D1+D2+1"]:1 B1_8["COIL1"]:1 B1_9["COIL1"]:1 B1_10["COIL1"]:1 B1_11["COIL1"]:1 B1_12["COIL1"]:1
  space:1 B2_1["L31+U3"]:1 B2_2["C31+C32+6"]:1 B2_3["C13+C31+6"]:1 B2_4["R14+U5"]:1 B2_5["U5"]:1 B2_6["D1+U1+1"]:1 B2_7["D1+U1"]:1 B2_8["COIL1"]:1 B2_9["COIL1"]:1 B2_10["COIL1"]:1 B2_11["COIL1"]:1 B2_12["COIL1"]:1
  space:1 B3_1["U3"]:1 B3_2["U3+Y1+1"]:1 B3_3["J2+R13+2"]:1 B3_4["R13+R14+1"]:1 B3_5["U5"]:1 B3_6["L1+U1+1"]:1 B3_7["L1+U1"]:1 B3_8["C14+COIL1"]:1 B3_9["COIL1"]:1 B3_10["COIL1"]:1 B3_11["COIL1"]:1 B3_12["COIL1"]:1
  classDef occ fill:#3a2650,stroke:#c39bff,color:#f2e9ff
  class B0_3,B0_4,B0_5,B0_6,B0_7,B0_8,B0_9,B0_10,B0_11,B0_12,B1_1,B1_2,B1_3,B1_4,B1_5,B1_6,B1_7,B1_8,B1_9,B1_10,B1_11,B1_12,B2_1,B2_2,B2_3,B2_4,B2_5,B2_6,B2_7,B2_8,B2_9,B2_10,B2_11,B2_12,B3_1,B3_2,B3_3,B3_4,B3_5,B3_6,B3_7,B3_8,B3_9,B3_10,B3_11,B3_12 occ
```
**Legend - allocations** (both faces; face column F = outside, B = inside)

| ref | part | face | ref | part | face |
|---|---|---|---|---|---|
| `ANT1` | 2450AT18A100_2.4GHz | F | `D11` | White_0402 | F |
| `C1` | 22uF | F | `D61` | USBLC6-2SC6 | B |
| `C2` | 100nF | F | `D71` | SFH4646 | F |
| `C3` | 22uF | F | `DZ1` | BZT52C5V6 | F |
| `C4` | 2.2uF | F | `J2` | SWD_4P | B |
| `C5` | 2.2uF | F | `L1` | 2.2uH | B |
| `C6` | 2.2uF | F | `L31` | 10uH_DCDC | B |
| `C12` | 4.7uF | F | `L41` | DNP | F |
| `C13` | 100nF | B | `Q1` | DMG1012UW | F |
| `C14` | 100pF | B | `R2` | 10k | F |
| `C31` | 100nF | B | `R3` | 100k | F |
| `C32` | 100nF | B | `R11` | 20k | F |
| `C33` | 100nF | B | `R12` | 680R | F |
| `C34` | 100nF | B | `R13` | 1M | B |
| `C35` | 12pF | B | `R14` | 1M | B |
| `C36` | 12pF | B | `R51` | 4.7k | B |
| `C37` | 18pF | B | `R52` | 4.7k | B |
| `C38` | 18pF | B | `R61` | 1k | F |
| `C39` | 1uF | B | `R71` | 39R | F |
| `C40` | 100nF | B | `R72` | 10k | F |
| `C41` | DNP | F | `TP1` | RING_TOUCH_PAD | F |
| `C42` | DNP | F | `TP2` | RESET_TP | B |
| `C51` | 100nF | F | `U1` | nPM1100-CAAA | B |
| `C52` | 1uF | F | `U3` | nRF52832-CIAA_WLCSP | B |
| `COIL1` | 16x7_4T | B | `U4` | BMI270 | B |
| `D1` | BAS40 | B | `U5` | MTCH6102T-I/MV | B |
| `D2` | BAS40 | B | `Y1` | 32MHz_CL10pF | B |
| `D3` | BAS40 | B | `Y2` | 32.768kHz | B |
| `D4` | BAS40 | B | | | |

Grid cells read as `part+part+N` where N is the count of further parts in that cell; `space` cells are
component-free. Rows are 2 mm bands with y = 8 mm at the top.


### Flex / bend lines

Only **one** component-free band exists: **12.2-16.0 mm** (3.8 mm wide) - created by moving U4 to
the opposite edge and relocating J2/TP2/divider into it after the outline was cut to 52 mm.
That is the band marked on F.SilkS.

A hinge-based ring would need ~6 such bands (one per facet); the electronics occupy 0-34 and the
coil 34.2-50, so there is nowhere else to put them. **Conclusion: this design is a continuous
one-time form, not a faceted rigid-flex.** The band at 12.2-16.0 is a routing relief zone and the
only place a stiffener window could go if a single hinge is ever wanted.

The third silk line at 51.4 sits under the cell (34.2-59.6), which is why only two are visible in
the 3D view.
### Critical placements

| span (mm) | item | rule |
|---|---|---|
| 0 - 6 | `ANT1` + `C41/L41/C42` | footprint courtyard is 3.91 mm (0.09-4.0) leaving ~2 mm clearance; keepout on all 4 layers |
| 6 - 13 | `U3`, `Y1/Y2`, `C31-C40`, `L31` | crystals within ~5 mm; tight buck loop |
| 13 - 17 | `U4` BMI270 | away from the emitter pulse loop |
| 17 - 20 | `D71` SFH4646 | aperture in the casing wall; small drive loop |
| 20 - 27 | `TP1` + `U5` MTCH6102 + `D61` | 42.5 deg; guard ring; U5 directly behind the electrode |
| 27 - 32 | `D1-D4` SOD-523, `DZ1`, `U1`, `L1`, `C1-C6` | 0201 passives; bridge ~7 mm2 |
| 31.8 | `BAT1` pads | unchanged x so the cell tabs stay put |
| 32 - 34 | `J2` tag pads | 1.27 mm tag pads, ~3 x 3 mm |
| 34.2 - 50 | printed coil | 4-5 turns on B.Cu, faces the dock, no ferrite |
| 34.2 - 59.6 | **F.Cu routing only** | sense lines, J2 lines, coil return - under coverlay |
| 50 - 59.4 | **low-profile parts on B.Cu** | `J2`, `TP2`, `R13/R14/C13` divider - past the coil |
| 34.2 - 59.6 | **F.Cu routing only** | no parts and no pour on the cell side; the inner face carries the coil 34.2-50, then parts 50-59.4 |

### Span table

| span (mm) | width | item |
|---|---|---|
| 0 - 6 | 6.0 | 2450AT18A100 + keepout, copper cleared on all 4 layers |
| 6 - 13 | 7.0 | nRF52832 WLCSP + XC1/XC2 + decoupling |
| 13 - 17 | 4.0 | BMI270 |
| 17 - 20 | 3.0 | SFH4646 emitter |
| 20 - 27 | 7.0 | touch electrode (42.5 deg) + MTCH6102 behind it |
| 27 - 32 | 5.0 | SOD-523 bridge, DZ1, nPM1100, C1-C6 (0201), L1 |
| 32 - 34 | 2.0 | BAT pads at 31.8 + J2 tag pads |
| 34.2 - 50 | 15.8 | printed 13.56 MHz coil on B.Cu |
| 50 - 59.4 | 9.4 | low-profile parts (J2, TP2, divider) on B.Cu |
| 34.2 - 59.6 | 25.4 | cell bonded on the F face; F.Cu routing only |

### Decisions recorded

| item | decision |
|---|---|
| board length | **59.4 mm** - flex runs under the cell |
| under the cell | **F.Cu = routing only**; B.Cu = coil, then low-profile parts past 50 |
| coil | printed on B.Cu, 4-5 turns, 34.2-50, no ferrite, `COIL1` removed |
| touch | **MTCH6102 kept**; Open Ring's repo lists a SAML10 with built-in PTC, their spec page links MTCH6102 - either way it is dedicated touch silicon |
| bridge | **SOD-523** (~7 mm2 vs 18 mm2) |
| charger passives | **0201** |
| `J2` | 1.27 mm tag pads at 50-59.4 on B.Cu |
| charge current | 15 mA (0.68 C); `R11` = 20 kOhm 1 % |
| resonance cap | `C14` ~82-120 pF C0G 50 V, set after measuring the printed coil |
| battery sense | 1 MOhm / 1 MOhm + 100 nF to P0.05 / AIN3 |
| stackup | 4-layer PI flex, 0.272 mm, In1 solid GND, laser microvias |

### Mechanical note

Radial order at the battery section: cell -> flex (F.Cu routing) -> flex (B.Cu coil) -> finger hole.
The coil stays the innermost element, which the inner-face dock needs, and nothing presses into
the cell. Flex + coverlay there is ~0.32 mm, plus the 1.7 mm cell - unchanged from the previous
side-by-side build.

Antenna keepout is 6 mm: the footprint occupies 0.09-4.0 mm, so ~2 mm of bare margin remains.
Confirm that against the Johanson layout figure before release; if the drawing asks for more,
take 1 mm from the nRF block (6-13 becomes 7-14).

Bond the cell with a compliant adhesive (LiPo swell). Copper strain at R9 is ~1.4 %, fine for a
one-time form with rolled-annealed copper, with all traces perpendicular to the bend.

## Mechanical: touch electrode standoff (2026-10-18)

> **PARTLY SUPERSEDED (2026-10-22):** the electrode is now a separate 8 x 12 mm plate on a
> carrier under the casing, not a 4 x 4 mm TP1 pad over U5. See
> **"Touch electrode / pad placement (consolidated 2026-10-22)"** at the top of this file.
> What still applies from this section: dielectric-only materials, no conductive foam,
> guard ring, relief pocket over U5, and the <= 0.3 mm pad-to-shell gap.

The cell is bonded on the outer face at 34.2-59.6 and stands 1.7 mm proud of the flex.
With a constant outer diameter - which a ring needs - the touch electrode at 20-27 would
sit **~1.7 mm below the shell's inner surface**. Coupling falls roughly as 1/(1 + t/a),
so a 4 mm electrode under a 1.7 mm gap keeps only ~70 % of its signal before the shell
is counted. It has to be brought up.

**Decision: compliant dielectric spacer, 1.55 mm nominal, with a relief pocket over U5.**

| parameter | value |
|---|---|
| spacer height | 1.55 mm (1.7 cell + bond - 0.15 recess) |
| flex recess | 0.2 mm |
| pad-to-shell gap | **<= 0.3 mm** |
| relief pocket over U5 | >= 0.1 mm clearance; the QFN must not be loaded |
| material | dielectric only - silicone/PORON, no metal, no conductive foam |
| guard ring | stays on the flex around TP1 |

Why not a rigid boss: measured on the board, TP1 is a 4x4 pad centred (22.7, 2.35) and U5's
pads span 21.11-24.99 x 0.76-4.64 - the QFN sits almost exactly behind the electrode, so
there is **no clear perimeter** to press on. A rigid ring would load the QFN directly; a
compliant spacer distributes the load and tolerates the 0.55 mm package height.

Open item: TP1 is 4 mm of arc at r 9.45, i.e. **~24 deg, not the 42.5 deg / 45 deg in the
span table**. Either enlarge the electrode (7 mm of arc needs U5 moved off-centre or the
block widened) or accept 24 deg and revise the span table. Do not leave the two documents
disagreeing.

**No PCB change** - the electrode stays at 20-27, copper untouched.

Same mechanical pass: confirm the SFH4646 aperture at 17-20 exits the casing wall at the
shell radius, and that the emitter window does not intrude on the spacer or its pocket.

Reference body for the standoff: `lib/3D/TouchPlatform_5.4x5.4x1.55.wrl` - a 4-wall frame
(5.4 sq outer, 4.4 sq opening, 1.55 tall) attached to TP1 as a **second 3D model**, offset
z = -0.775 so it sits behind the flex. It is a visual/mechanical reference only: not
fabricated, not in the BOM, and skipped by STEP export (VRML). Replace with a STEP if a
fabricator-ready assembly model is needed.

3D model corrections (2026-10-18, verified by `kicad-cli pcb render`):
- nRF52832 vendor STEP was authored lying on its side (bbox X 3.88, **Y 0.52**, Z 4.41);
  model rotate is now (xyz 90 0 0) so the 0.52 thickness is on Z.
- SFH4646 STEP origin is at its mid-height (Z -1.13..+1.13); offset is now z +1.13 so it
  stands on the flex instead of being bisected by it.
- TouchPlatform WRL: KiCad applies x2.54 to VRML **geometry**, and its translation scaling is
  inconsistent. The file is now authored in 2.54 units (box 0.197 x 1.732 x 0.610) with the
  geometry baked at z = -(board 0.272 + 1.55/2)/2.54, so with scale 1 it lands exactly at
  z -1.82..-0.272 mm - behind the board, touching its underside, never through it.
- Lesson: never trust offset arithmetic on VRML. Bake geometry, keep scale 1, and confirm
  with `kicad-cli pcb render --side front|left --zoom N --pivot X,0,0`.

> **PARTLY SUPERSEDED:** the C-shaped outline (52 mm) still stands; the 2-layer hinge-window
> analysis below does not - Method B means no hinges and 4 layers everywhere.

## Rigid-flex construction + C-shaped outline (2026-10-18)

**Outline shortened 59.4 -> 52 mm (315 deg).** The last 7.4 mm is gone; the cell (34.2-59.6)
now closes the loop, its far end butting the board's start at the seam - hidden under the cell.
Benefit: a C-shape can be sprung open during assembly; a closed 360 loop cannot.

**Move set (applied):**

| part | from | to | note |
|---|---|---|---|
| U4 BMI270 | (14.9, 1.7) B | (17.6, 6.4) B | opposite edge from D71, opens a 2.6 mm corridor |
| R51 / R52 | (13.85 / 15.15) B | (15.0 / 15.8, 7.2) B | I2C pull-ups follow the IMU |
| J2 SWD | (52.52, 4.0) | (13.35, 4.0) rot 90 | 1.5 x 5.6 fits the 3.8 mm band |
| TP2 | (55.65) | (15.2, 6.3) | |
| R13 / R14 / C13 | (55.95 / 57.75 / 56.9) | (15.2, 1.2 / 2.0 / 2.8) | VBAT divider |

All eight were beyond the new edge or in the freed band. 28 tracks/vias beyond x=51.9 removed.

**Bend marks:** dashed lines on F.SilkS at x = 12.2, 16.0 (the band) and 51.4 (seam).
They are coloured red per-item, which shows in the 2D editor and SVG export, but **KiCad's 3D
renderer paints all silkscreen in the layer colour** - in 3D they appear white. Red in 3D would
require changing the silkscreen colour globally in the 3D preset, which recolours every ref.

**Construction options and the strain numbers:**

| construction | local radius | copper strain | verdict |
|---|---|---|---|
| continuous form (whole strip) | 9.45 mm | 1.44 % | marginal vs IPC ~1 %, needs RA copper |
| rigid islands + 4L hinges, 3 mm gaps | ~3.3 mm | 4.1 % | **not viable** |
| rigid islands + **2L hinges**, 5 mm gaps | ~5.5 mm | 1.1 % | viable |

So rigid-flex is viable **only** with 2-layer flex sections (F.Cu + B.Cu, inner layers removed)
at least 5 mm long. That is a fab drawing, not a KiCad feature: stiffener islands are specified
on a stiffener layer with material and thickness (PI or FR4, 0.1-0.3 mm).

**Fab notes to place with the order:** rolled-annealed copper; stiffener material/thickness;
hinge windows 5 mm, 2-layer; no vias and no pours in hinges; forming radius R9.45; one-time form.

**Routing state after the move:** 78 tracks/vias were cleared inside the two affected zones
(11.8-16.6 x 0-8 and 16.0-19.8 x 5-8) to remove shorts. Unconnected nets rose 47 -> 85 and
must be re-routed: U4 (I2C/INT/power), J2, TP2, the VBAT divider, plus whatever the cleared
copper served. Do this with KiCad open, Verifying with DRC and a render after each cluster.

### 3D model facts (2026-10-18, measured)

- **Battery**: `Battery_Cuboid_25.4x8x1.7.wrl` - rounded cuboid built to the assumption
  (25.4 x 8.0 x 1.7, 1 mm corner radii), resting at z 0. This is exact; the earlier
  `Battery_LPCV170729.step` placeholder was 29 x 7 x 1.6 with its body floating 0.66 mm and
  only X-scaled, so it never matched the spec. Vendor CAD still preferred when available.
- **SFH4646**: the vendor STEP's bounding box is X 3.10 / Y 3.46 / Z 2.25, but the package is
  3.1 x 2.25 x 1.6 - the model carries leadframe geometry and sat with the 2.25 axis vertical.
  Scaled `(xyz 1 1 0.7111)` and offset `(xyz 0 0 0.8)` so it spans 0..1.6 and is slightly
  *shorter* than the 1.7 cell, matching the datasheet. The squash distorts the leadframe - fine
  for fit checks, not for lead geometry.
- **Bend marks**: three dashed lines on F.SilkS at x 12.2 / 16.0 / 51.4, stroke colour set red.
  KiCad's 3D renderer ignores per-item silk colour and paints them in the layer colour
  (white). The 51.4 line is hidden under the cell (which spans 34.2-59.6), so only two are
  visible in 3D. Red is only visible in the 2D editor and SVG/PDF exports.

> **SUPERSEDED (same day).** Method B presses the board to R9 instead of bending it, so the board
> stays **4-layer everywhere** and the 2-layer windows are dropped - see the Stackup section at the top.
> This section is kept only for the strain reasoning (1.44 % vs 0.63 %).

## Construction decision: 2-layer flex zones (2026-10-18)

Adopted over the faceted/hinge idea. The board is rigid-flex: **4-layer rigid islands**, with
**2-layer flex zones** where F.Cu and B.Cu are the only copper (In1/In2 removed).

| zone | span | role |
|---|---|---|
| antenna end | **0 - 6** | flexible + keepout (no copper any layer) |
| mid band | **12.2 - 16.0** | flexible relief band |
| electronics | 6 - 12.2, 16 - 34.2 | 4-layer rigid |
| coil / cell | 34.2 - 50 | **rigid, bonded** - the printed coil must not flex |

Strain at R9.45: 4-layer 0.272 = 1.44 % (marginal) vs 2-layer ~0.12 = **0.63 %** (comfortable).
That 2.3x is the reason for the split, not hinge count.

> **Note (2026-10-24):** the "rigid" / "relief" labels above were contingent on bonded stiffener
> islands, which are not on the board (and are deliberately dropped - see below). With a uniform
> 4-layer stack pressed once to R9.45 the whole strip is one 1.44 % form, so 12.2-16 is **not** a
> special mechanical zone. The only band that still matters is **0-6, because of the antenna
> keepout**; the rest is just the copper/via rules below.

**Cell bonding:** the cell is bonded to the **shell**, not to the flex, so the flex is free to
conform where it is not required to be rigid. The 34.2-50 section stays bonded because the printed
coil lives there.

**Copper rules in 0-6 and 12.2-16 (rewritten 2026-10-24):**
- **0-6 is the only genuine exclusion.** It is the antenna keepout: no copper on any layer, so no
  pour and no via there is even possible. Enforced by the `0-4.4 x 0-2.6` rule area on all four
  layers (verified: fill absent at (2.0, 1.0)).
- **12.2-16 is ordinary flex now.** It was called a relief band because it was going to be the
  coverlay-only window between stiffened islands. The islands were dropped, the stack is uniform, and
  the whole strip sees `t/2R` = 1.44 %, so:
  - **pours: allowed** - and now continuous (one In1 zone 0-50, see below).
  - **vias: allowed.** A barrel at x 14 sees exactly the same strain as one at x 20 or x 40. The old
    "no vias in the band" was a leftover of the stiffener window, not physics.
  - **traces: any layer**, crossed **perpendicular** to the fold line (running in x). Keep them thin
    (<= 0.10 mm) and avoid long constant-x runs - a run parallel to the fold puts a continuous length
    of copper along the strain direction, which is the one orientation that does matter.
- **coverlay only, no stiffener** (2026-10-24 decision below).
- **If the ring ever becomes dynamic** (sprung open to wear), the form turns cyclic, and 1.44 % is
  above copper's fatigue endurance: then keep *every* via out of the flexed span, not just 12.2-16,
  and the lever is radius or stack thickness rather than placement.

**In1 GND is now ONE zone, 0-50 x 0.2-7.8** (2026-10-24). The three banded zones (0-12.2 / 16-34.2 /
34.2-50, the last at priority 1) were merged: the 12.2-16 gap and the 34.2 seam are gone, the fill is
one contiguous polygon, the antenna keepout still cuts 0-4.4 x 0-2.6, and unconnected fell 77 -> 76.

**Implications still to apply to the board:**
1. ~~The In1 GND pour must be split (exclude 0-6 and 12.2-16).~~ **Superseded 2026-10-24:** only 0-6
   stays copper-free (antenna keepout); 12.2-16 is poured and the plane is one zone 0-50.
2. **No vias** inside the two bands. In1/In2 traces may cross only perpendicular, one thin run per
   net, with nothing else inside the band. (Board 2026-10-24: 0 vias in the bands; the 1.8V and
   /VBAT_SENSE In2 crossings are perpendicular and therefore accepted.)
3. Stiffener drawing: not required - see the 2026-10-24 decision below.

### Mechanical decision + placement pass (2026-10-24, board closed)

**No on-board stiffeners (owner decision).** The three FR4-0.3 islands under U3/U4/U5 were never on
the board (lost in the v2/BG27 rebuilds), and they are now **deliberately dropped**: with a uniform
4-layer 0.272 mm stack pressed once to R9.45 the whole strip sees `t/2R` = **1.44 %**, so a stiffener
would not remove the strain - it would only move it to the island edges. What makes that survivable:

- **B.Cu is the inner/finger face = compression side.** U3, U1, U4, Y1, U5, J2 are all on it.
  Compression does not crack ceramics and does not open joints.
- **F.Cu is the tension side.** Every MLCC is there, so the tension-side parts are the ones at risk.
- A rigid two-terminal part must absorb the chord-to-arc difference across its own terminals
  (`L²/8R` at R9.45): 0402 12 um, 0201 5 um, 0603 33 um, SOD-523 26 um, **SFH4646 (3.25 mm) 140 um**.
  A 5x5 QFN is *not* a problem - it holds the flex flat under itself and splits the load over 40 pads.

**Applied:** R71 rotated 90 deg and moved to (20.58, 4.30) so its pads span y (across the bend axis):
36 um -> 8 um. **D71** got the only local stiffener: 0.10 mm `Eco1.User` rectangle
(15.80, 0.05)-(21.39, 2.75) + label `STIFF 0.3 FR4`, because its 3.25 mm terminal span is 10x every
other part. L2, DZ1, R12/C1/C3/C12 and the bottom-shelf 0402s were **not** rotated: a rotated
courtyard is 1.45-1.9 mm tall and the rows are 1.0-1.24 mm apart, so it needs a full re-pack (and the
shelf is already routed) for a 9-25 um gain.

**Band rule relaxed (2026-10-24).** The original text banned *all* In1/In2 copper in 0-6 / 12.2-16.
That was over-strict: an inner trace crossing perpendicular sits near the neutral axis and sees the
least strain on the board, so banning it removed the best lane for no reason. The rule is now:
**no vias, no pours/planes, no parallel runs**; thin perpendicular crossings are allowed on any layer
(width <= 0.10, no stubs, nothing else inside the band). Board state: 0 vias in the bands, and the
1.8V / /VBAT_SENSE In2 crossings run in x (perpendicular) - compliant under the relaxed rule.

**1.8V rail bug fixed:** L2.2 (the buck output / DVDD node) was **floating** - the whole 1.8 V rail
had no source. Now L2.2 -> 0.4/0.2 through via at (26.34, 6.19) -> In2 run -> the through via in
C63.1 at (20.32, 6.95). DRC after the pass: **1 violation (U3 lib mismatch), 0 errors, 77
unconnected**.

**Not solvable in the current layout - local 100 nF at RFVDD/PAVDD (pins 12/15).** The only B.Cu
corridor under U3 is 0.83 mm of copper but 0.285 mm of *courtyard* (U3 6.34 to J2 6.625), so no part
fits; F.Cu under U3 has no 1.8 V access (F->In1 is GND, F->In2 needs a via stack), and a through via
cannot be placed near the pins (0.61 mm to the board edge at the top, 0.83 mm to J2 below). C63 stays
10.8 mm away; accept, or add a 0.3 mm through-via class after fab confirmation.


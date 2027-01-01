# Ring PCB — design file (v2)

**Status: routed and DRC-clean — 52 footprints, all placed, PCB DRC 0 / 0, ERC 0 / 0 / 0, no silkscreen, In1 GND solid on the flat islands and 45° meshed in the six bend bands, teardrops on every connected pad and via. The routing is closed (2026-11-22): `SW1`, `U5`'s SDA/SCL and section 14 all have copper, `C7` sits in the MCU island opposite R2, `Q3` blocks reverse polarity ahead of `DZ1`/`U1`, and the ideal-diode OR and ship mode are gone (2026-11-21). **The battery tongue is 6.00 × 1.50 mm**, centred on the `BAT1` pads (3.3 mm pitch). Mechanical item 10 (raised U7 jewel) is superseded by the 2026-11-13 uniform-form shell revision, now dimensioned for PCBWay SLA (8.60 board / 7.60 cell channels, 1.02/1.52 rails, 10.64 mm wide, 1.02 mm minimum wall, every fit wider than ±0.2); the 2026-11-17 switch swap re-opens item 4 (shell press pad for a ~1.6 mm-tall part). **Section 14 is now a single common-cathode RGB chip — Harvatek `B3SK3RGB-F6C0001HOU1930` (`D3`) with three 0201 series resistors `R14`/`R15`/`R16` on `U7.24`/`U7.25`/`U7.26`** (270 Ω red / 470 Ω green / 430 Ω blue); the APA-104-1010 RGB LED, its DMG1012UW low-side FET (`Q4`) and `R13`/`R15`/`C20` are gone (2026-11-21). The four parts are on the schematic and in the board with their nets assigned, in a **provisional row below the outline at y = 10.2**; they still need placing and routing (item 12).**
This file records the design decisions and open work for `ring.kicad_pcb`. If the board and this file disagree, the board wins — then fix the file.

**Board:** `ring.kicad_pcb`, SHA-256 `5D2AB08F…`, 595,256 bytes — re-pinned 2026-11-22 after the **In1→B.Cu microvias were replaced by through vias** (a 1+2+1 laser build cannot drill In1→B; 9 × 0.35/0.15 through instead, antenna land down to 8) **`C7` was nudged with a new F.Cu GND patch (8.89–9.19 × 3.10–3.40) and the In1 `3V` patch moved to 14.19–14.79 × 0.57–1.12**, and after **the owner added a second crystal ground via** (22.000, 7.000, 0.6/0.3 through, in `Y1.2`; DRC still 0 / 0), and after **the battery tongue was narrowed from 2.00 to 1.50 mm** (outline y 3.25–4.75, centred on the `BAT1` pad pair; the `F.Cu` `/TS_NTC` cell-contact plate shrank with it to 4.75 × 1.10 mm and still sits 0.200 mm off each edge; DRC **0 / 0**), and after the **owner's routing pass** that closed the 3.3 mm-pitch fall-out (the `5V` feed and its via moved clear of pad 1, the (39.0, 4.5) GND via clear of pad 2, `R17` deleted with its two unrouted pads, zones refilled — **PCB DRC 0 violations / 0 unconnected**), and after **the `BAT1` pads were moved to the cell's measured 3.3 mm tab pitch** (y 1.75/6.25 → **2.35/5.65**, pair centre unchanged), and after **the three fiducials were removed again** (the flex has no room for a 3-per-side set and `FID1` was floating copper 5 mm from the radiator; the panel/carrier carries the global set instead — the library parts stay), and after **`D3` was moved 0.15 mm inboard** (body clearance 0.12 → **0.266 mm**; its four pad tracks and the `Net-(D3-GA)` via moved with it) and after the **project minimums were tightened** to the process (track 0.075, clearance 0.075); DRC **0 / 0** with the new floors. Before that, 2026-11-21 after **`J1` was duplicated onto F.Cu** (same 2 × 2.4 mm pogo pads, same pad numbers so the netlist is unchanged; the F.Cu pair sits 0.15 mm left of the B.Cu pair to clear the `/TS_NTC` and `3V` runs, and pad 1 gained a 0.6/0.30 through via to tie the layers — pad 2 already had one), and after the **`3V` run was moved off In1 onto F.Cu** east of bend 1 (so nothing cuts the plane under the `/ANT` line; the line also straightened to y 7.087 and is 0.55 mm shorter) and after a **0.50 mm solid In1 ribbon** was added under the `/ANT` run through bend 1 (x 4.50–8.45, y 7.28–7.78, zone priority 12; the feed cascade is now **−18.0 dB**, limited by the 42.3 Ω line itself, mismatch loss 0.07 dB), after the **antenna ground was extended and then trimmed** (B.Cu land x 0.30–4.65 × 1.50 mm, mask-open, stitched to In1 with **9** microvias in two rows; the 2.35 mm comb that reached x 7.00 was removed again so no B.Cu copper sits in bend 1; zones refilled, which also cleared two stale `/TS_NTC` teardrop fills at x 16; DRC 0 / 0), and after **the In1 pour was put back as 12 separate zones** (solid over the flat islands — antenna block, MCU island, Y1, 27.89–30.80, charger island — and 45° hatched at the six bend bands) **with three GND stitches so one net still reaches all of them** (In1 4.0→9.0 at y 4.775; B.Cu 23.61→28.60 at y 5.455 + via; F.Cu x 37.60 y 3.55→4.30 + 2 microvias); DRC **0 / 0**), and after **the ideal-diode OR (`U2`/`U3`) and ship mode (`U9`, `C19`) were removed** (`/LDO_IN` and `3.8V_SW` merged into `3.8V`, `U7.6` → no-connect, the four footprints deleted with their `/PWR_EN` copper), and after **`/PWR_EN` moved from `U7.25` to `U7.6`** (`U7.25`/PA04 → `unconnected-(U7-PA04-Pad25)`, `U7.6`/PC05 → `/PWR_EN`, the old pad-25 fan-out, its 45° leg and its 3 teardrops deleted, `U7.6` pintype cleared), and 2026-11-19 after **`R5` / `/NTC_BIAS` removal** (`R5` deleted with its 6 tracks, 2 vias and 5 teardrop zones; the `/TS_NTC` track re-terminated at (15.5937, 0.6641) where `R5.2` used to bridge; `U7.39` → `unconnected-(U7-PD01-Pad39)`), and 2026-11-18 after the **indicator LED** (section 14: `D2`/`Q4`/`R13`/`R15`/`C20` added with `(path …)` links, and **U7 pads 28/29 moved off `unconnected-…` onto the new `/LED_EN` and `/LED_DIN`**) and the **π-match starter values** (`L1` 3.9 nH, `C12` 1.0 pF, `C11` → **`L3`** 2.7 nH, `L_0603` land, all DNP flags cleared), and earlier after **`Q3`** (onsemi **NTS4173PT1G**, series P-FET reverse-polarity pass at (28.57, 1.80) rot 90, with `J1.1` on the new `/5V_IN` net), after the **ideal-diode OR fix** (`U2`/`U3` CE moved off `GND` onto `/LDO_IN`), the **C7 move** (22 µF 3V bulk from (35.376, 6.935) **B.Cu** beside U4 to **(8.698, 3.508) F.Cu** in the MCU island) and the **B3U-1100P swap** (`SW1` → `Library:SW_B3U-1100P` at 21.94/5.80 with the vendor footprint, symbol and STEP; **C13 restored**). Earlier pins: 2026-11-15 after the **snap-dome pivot** (U6/R10/TP1/C20 removed, `SW1` `Library:SW_Dome_4mm` placed at 21.94/5.80, TP1 no-pour removed); 2026-11-15 after the **TP1 no-pour rule area** and **C20 pad normalisation**; 2026-11-14 evening after **respin C** (`R1` 1 MΩ → **1.5 MΩ** `RC0402FR-071M5L`, C138034; body top edge squared; **P-01** the two 0.60 vias shrunk to 0.35/0.15; board area **324.00 mm²**), the **0.26 mm stack**, and the **D1 datasheet renumber** (pad 1 = anode, pad 2 = cathode).
**Schematic:** `ring.kicad_sch`, SHA-256 `DBD9CA4B…`, 399,963 bytes, A3, **ERC 0 / 0 / 0** — re-pinned 2026-11-21 with the OR and ship-mode blocks deleted (`3.8V` now feeds `U4` directly and `R1` taps it), the RGB section `14. RGB Indicator (D3, R14-R16)` and the π-match starter values. **No on-board charge inhibit** (decided 2026-11-22: the dock reads `/CHG_STAT` and `/VBAT_SENSE` over BLE and stops supplying 5 V at ~80 % — `R17`/`TS_INHIBIT` were added and removed again the same day, `U7.6`/PC05 is a spare)
**Fab package:** [`fab/pcbway-turnkey-2026-11-15/`](fab/pcbway-turnkey-2026-11-15/) — gerbers, 3 drill sets, BOM, CPL, DNP-crossed assembly drawings, DRC and stats, all regenerated from this board on 2026-11-14 (`pcbway-order.md` §5).
**Viewer:** [`code/ring-viewer/index.html`](../../../../code/ring-viewer/index.html) — or run `python sync_pcb.py --serve` from that folder for live board data. It owns the geometry, radii, angles, wall section, layer list and every component/pad position (`const RING`); this file links to it instead of repeating those numbers.

**Verified against the live files**

| check | result |
|---|---|
| footprints | **52** — all placed; no fiducials on the flex (panel set; library parts kept) |
| pads | **216 SMD** — 0 through-hole, 0 NPTH; `J1` has **two pads per pin now**, one per side (F.Cu duplicates offset 0.15 mm left) |
| nets | **39 routed nets** (all ≥ 2 pads) + **14 intentional no-connect pads**; `U2`/`U3`/`U9`/`C19` and their three nets (`/LDO_IN`, `3.8V_SW`, `/PWR_EN`) are gone. Everything is routed (2026-11-22) — section 14, `SW1`, U5 SDA/SCL included; `/NTC_BIAS` is gone and `U7.39` is `unconnected-(U7-PD01-Pad39)`; `U7.5` and `U7.6` are spares |
| tracks | **506** segments, **400.5 mm** — F 214 / B 208 / In1 41 / In2 43 |
| vias | **75** — 49 through (39 × 0.60/0.30 + 9 × 0.35/0.15 + 1 × 0.40/0.20 `J1` pad tie), 26 microvia 0.30/0.10 (**16 F→In1 + 10 In2→B** — no In1→B, see the 2026-11-22 changelog) |
| copper pours | **164 zones total; 12 GND zones on In1**, separate by design: **solid** on the flat islands — antenna block (x 0.45–4.82), MCU/sensor island (8.39–15.93), **Y1** (19.82–24.23), 27.89–30.80, charger island (34.29–38.42) — and **45° hatched** (0.25 / 0.75) at the six bend bands (0–0.50, 4.81–8.39, 15.92–19.82, 24.23–27.87, 30.80–34.29, 38.42–39.50). All one GND, joined by three stitches (below) + the `/TS_NTC` cell-contact plate on F.Cu in the tongue + **a 0.50 mm solid In1 ribbon under the `/ANT` run through bend 1** (x 4.50–8.45, y 7.28–7.78, priority 12 — the one piece of the mesh that had to become a plate, see §7); plus **one B.Cu GND land in the antenna island** — 4.35 × 1.50 mm solid (mask-open, for a soldered ground extension), **6.5 mm²**, tied to In1 by 9 microvias; plus **2 keepout rule areas** (the RF boxes, x 0–5.5 / y 0–2.6: `F.Cu` pour-only, and `B.Cu`+`In1`+`In2` tracks/vias/pads/pour — so the plane under **ANT1** itself is removed on purpose) |
| teardrops | every pad and via that a track reaches (F / B / In2 / In1); `legacy_teardrops no`; DRC `zones_intersect` 0 |
| widths | 0.075, 0.15, 0.20 (11, crystal only) — 0.30 mm retired |
| copper-to-edge | **0.200 mm** floor, met exactly by a via and by the `/ANT` In2 track and by the pour/plate outlines; min pad **0.2233** (`J2.1`) |
| PCB DRC | **0 violations / 0 unconnected (2026-11-22)**. History: 34/25 mid-route, 21/19 after the `/PWR_EN` move, 3/3 once the routing settled (all three GND island breaks), 0/0 after three GND stitches, then 3 shorts + 2 unconnected when the `BAT1` pads moved to 3.3 mm pitch, closed by the owner's re-route |
| ERC | **0 / 0 / 0** — `kicad-cli sch erc`, 2026-11-14 |
| silkscreen | **none** |

---

## 1. Geometry & mechanical

**The stack is anchored on the cell, not on the bore:** free-state cell inner radius + **0.12 mm** tail build height = PCB inner (B.Cu) face; that minus the **0.90 mm** component allowance = the board-side **clearance circle, R9.72**. The shell cavity follows; its printed finger **bore is R8.798**, set by the 1.02 mm wall under the MCU island's flat (chain min 9.828 − 1.02 − 0.01), and the two are deliberately not the same number. The resulting radii, angles, wall section, layer list and every component/pad position are in the **viewer** (top of this file).

- **Board 39.00 × 8.0 × 0.260 mm** plus a **fixed 6.0 × 1.50 mm NTC tongue** at the battery end (outline 45.0 mm); the body wraps 207.86°, the tongue does not wrap — it is formed down onto the cell. The **one-time form is uniform** around R10.75; the viewer's MCU "jewel" is a planning aid, not a formed step, and the shell uses a true cylinder seat. The 32 mm cell ends **0.45 mm** short of the antenna keepout at the 38.5 mm landing.
- **F.Cu = outer (tension), B.Cu = inner (compression, bore side).** Every IC is on F.Cu except U7; B.Cu also carries Y1, J1/J2, TP2 and the B-side passives.
- **Cell:** Mastang CT 150732 — 22 mAh nominal / ≥18 rated, 3.7 V, 28 mm inner arc, R10.5 free-state, **1.55 max × 7.00 vendor (7.20 design envelope)**, 2-wire, no PCM. Bonded to the shell, not the flex.

---

## 2. Forming

**One-time form: flat islands, bends only, no stiffeners.** Assemble flat → press so each stiff island **rests flat** and the four meshed gaps take the turn (**R3.9–5.4 at the seat**) → pot in low-stress resin cured ≤ 60 °C. This is the shape the viewer draws and the shell's seat matches.

```
t = 0.260 (PCBWay 0.26 default; 259 µm build)
bend radii at the seat, r = gap / turn:  R 3.94 / 4.25 / 5.36 / 5.14 mm
ε_surface = t / (2·R)    = 0.260 / (2 × 3.94) = 3.30 %   (tightest, gap 1)
ε_Cu,max  = 0.0805 / 3.94 = 2.04 %   (outer F.Cu face, 80.5 µm off the mid-plane)
ε_Cu,mid  = 0.0715 / 3.94 = 1.81 %   (copper centreline)
```

**The number that matters for the copper is 2.0 %** at the tightest bend (1.8–2.0 % at the copper centreline), not the 3.3 % surface: the surface value is the coverlay, the copper's outermost fibre is 80.5 µm from the mid-plane. The islands carry **zero** bend strain, which is the point of the flat-island form. IPC-2223's 12 × thickness static limit is **R3.12 mm** on this stack, so there is **3.45× margin** and R/t = 41.3. B.Cu is the inner face (compression), F.Cu the outer (tension).

**The current placement puts every IC on the tension side except U7** — Y1 and the B-side passives are on the compression side. That is acceptable for a one-time form: the package holds the flex flat under itself, the curvature is absorbed just outside the pad ring, and the solder joint is the compliant element. Rigid-body sagitta `L²/8R` at **R10.88** (the F.Cu face):

**Every package sits on a flat island, so the bridging sagitta is now zero.** On the old
cylindrical seat a package bridged the curvature: `L² / (8R)` gave 12 µm for an 0402, **103 µm for
U5's 3.0 mm LGA** and 121 µm for D1's 3.25 mm body. Flattening the islands removes that entirely —
the packages no longer bend at all, only the meshed gaps do.

D1 is additionally backed by U7's 5 × 5 package. **U5 is not backed** — it is the one LGA on the
tension side, so inspect its joints after forming (§10).

**The five layout islands are not continuous plates.** The packages are the local stiffeners; the flex between them still bends. A group-sized FR4 island was evaluated and dropped — with a uniform one-time form it does not reduce strain, it only moves it to the stiffener edge, and it *lengthens* the flat, which increases the chord sag and the U7 bore intrusion (open item 10). No stiffeners are fitted.

**Bend budget.** The shipped form is **flat islands + bends** (2026-11-22, matching the viewer and the shell): islands carry no strain, the four gaps take the whole 207.86°. The fillet radius follows from each gap's own length, `r = gap / turn`, so the developed length is exactly the board's 39 mm. The shell's seat is that chain (island planes 10.355 / 9.828 / 10.812 / 11.109 / 10.637), which is why its bore drops to R8.798. Earlier uniform-cylinder note kept for the record: the nominal surface strain there was **1.21 %** everywhere (0.75 % in the outer copper), and that shell did not hold the islands flat. The table below is retained as the conservative local/flat-island budget (and for the mesh-trim audit); the MCU "jewel" is a viewer planning aid, not a formed step. The shell's seat is a true R10.62 cylinder.

| flexure | x (mm) · mechanical budget | x (mm) · copper strip = the viewer/shell blueprint | turn | R at the neutral axis |
|---|---|---|---|---|
| end A — antenna, free | 0–0.45 | (no strip: free end) | **12.8°** | taper |
| gap 1 — RF / MCU | 4.65–8.47 | **4.81–8.39** | **51.9°** | **3.94 mm** |
| gap 2 — MCU / touch | 15.93–20.11 | **15.92–19.82** | **52.6°** | **4.25 mm** |
| gap 3 — touch / OR | 23.82–27.76 | **24.23–27.87** | **39.0°** | **5.36 mm** |
| gap 4 — OR / charger | 30.91–34.63 | **30.80–34.29** | **39.0°** | **5.14 mm** |
| end B — battery tails | 38.42–39.00 | (no strip: free end) | **12.5°** | taper |
| **sum** | 0–39.00 | — | **207.86°** | = the board arc |

**Which column is the blueprint.** `code/ring-viewer/sync_pcb.py` does **not** read the mechanical budget — it derives the bend spans from the board's **zone strips** (column 3), falls back to the `gaps` array in `const RING` only if the zones do not resolve, and `shell/build_inner_shell.py` builds a uniform R10.75 cylinder from `const RING` + the live part positions (no flat chords, no gap list at all). The mechanical budget is a forming-consistency check, not an input to the shell. It is also why the three vias at 23.848 / 34.533 / 34.619 are **outside the blueprint**: 23.848 < 24.23 and 34.533/34.619 > 34.29.

The four gaps sit at **R 3.9–5.4 mm (R/t 15–21)** — inside the static bend capability. The jewel gaps themselves are gentler S-bends at **R6.4 / R7.6** (`R = L²/(4h)`); the table's R is the effective chord-to-chord radius including the half islands. **End A is the tight one at 1.9 mm (R/t 7)**: it is the free antenna end, so pre-form it or accept a tighter local radius there. End B's 13.2° is taken with the cell tails. If the free antenna end is instead left straight, its 11.2° half-island moves into gap 1 (51.4 → 62.6°, R 3.6 mm); the sum is unchanged.

This is valid for a *one-time* form only. If the ring is ever sprung open to wear, **2 % copper strain** becomes cyclic and exceeds copper's fatigue endurance — then the answer is radius or stack thickness, not layout.

---

## 3. Stackup

- 4-layer PI flex, **0.260 mm** — PCBWay's 4-layer 0.26 default — **18 µm outer / 12 µm inner Cu**, RA copper preferred, ENIG, coverlay both sides.
- F.Cu / B.Cu: components + signals. In1.Cu: **GND pour plus routing**. In2.Cu: signal.
- No stiffeners, no silkscreen. Rigidity comes from the packages.
- **The stack is the vendor's default.** PCBWay's 0.26 mm white-coverlay build sums to **259 µm**: coverlay **31 PI + 18 adhesive** each side, **18 µm outer Cu**, **12 µm inner Cu**, **3 × 25 µm PI**, **2 × 13 µm bondply**. The board file, the job file and every mechanical number use **0.260 mm**; the 1 µm is rounding. The old 0.272 mm envelope and its 27.5 µm coverlay / 20 µm adhesive table are retired.

---

## 4. Design rules

| parameter | value |
|---|---|
| min track / clearance | 0.05 / 0.05 mm |
| min via / annular ring | 0.35 / 0.10 mm |
| min microvia / drill | 0.30 / 0.10 mm |
| min hole clear / hole-to-hole | 0.15 / 0.20 mm |
| min copper-to-edge | 0.20 mm |

| netclass | track | via | nets |
|---|---|---|---|
| Default | 0.075 | 0.60/0.30 | everything else |
| Crystal | 0.20 | 0.60/0.30 | `/XC1`, `/XC2` |
| Power | 0.15 | 0.60/0.30 | `5V`, `3.8V`, `3V`, `1.8V`, `/BAT-`, `GND` |

Routing uses 0.075/0.075 as the global minimum.

**0.30 mm is retired (2026-11-21).** Every 0.3 mm run on the board was rewritten to **0.15 mm** (177 segments, `3V` 58 / `GND` 63 / `1.8V` 28 / `3.8V` 13 / `/LDO_IN` 9 / `5V` 6) and the two stray 0.3 mm `/VBAT_SENSE` stubs went to 0.075; `Power.track_width` is now **0.15**, the width picker lists 0.15, and `3.8V_SW` + `/BAT-` finally joined the class (the pattern `3.8V` never matched `3.8V_SW`). Rationale: the worst current anywhere on the board is the **56 mA / 20 %-duty IR burst**, and the rails are ≤70 mA even docked (10.15 mA charge + system). At 18 µm outer copper, 0.075 is 0.127 Ω per 10 mm and **0.226 A** at a 10 °C rise; 0.15 is 0.373 A. The longest `3V` path is 29.8 mm → 11 mV at 60 mA at 0.15 (22 mV at 0.075). The one reason not to go below 0.15: **≈85 % of the `3V` trunk is on In1/In2, which is 12 µm copper**, where 0.075 is only 0.082 A at 10 °C — survivable at 20 % duty, but no margin. Narrowing also cleared the three 0.0743 mm `GND`-to-`U3.3` clearance hits behind the OR.

---

## 5. Fab plan

**Preferred fab: PCBWay** (0.26 mm 4-layer FPC, 0.075/0.075, 0.10/0.30 microvias). JLCPCB only if its FPC line supports a 0.10 laser via and a 0.26 mm stack.

> 4-layer FPC, **45.00 × 8.00 mm** (39.00 body + 6.00 battery tongue, the tongue **1.50 mm wide** and centred on the `5V`/`/BAT-` landings), **0.26 mm** (PCBWay's default 4-layer build, 259 µm of materials), RA copper, ENIG, coverlay both sides.
> Min trace/space **0.075/0.075**.
> **No copper on any layer inside 0–5.5 × 0–2.6 mm** (antenna keepout; only ANT1's pads and its feed on F.Cu).
>
> **Vias — 75:** 49 through — 39 × 0.60/0.30, 9 × 0.35/0.15 (0.10 annular; the antenna-ground row), 1 × 0.40/0.20 — plus 26 × laser 0.30/0.10 (16 F→In1, 10 In2→B). **Single lamination, no stacked or co-located vias, and no In1→B drill** (not possible in 1+2+1).
>
> **Via-in-pad — 50 of 75.** Filled with **copper** and **capped** — PCBWay confirmed in writing on 2026-11-24: *"We will fill vias in pads with copper and capped."* Resin fill is not offered on flex, so the copper-paste route is the one that exists; that is **IPC-4761 Type VII** in substance, and it is not optional: **11 of the 50 sit in a land whose narrow dimension is 0.22–0.25 mm on 0.4 mm-pitch parts** (U7 QFN40 ×6 at 0.22, U1 WLCSP ×3 at 0.23, **U5 LGA pads 1 and 7 at 0.25 on a 0.30 mm hole**), so the via pad is *wider than the land it sits in* (worst U5: 0.175 mm a side). At U5 1/7 the hole is wider than the land, so the barrel mouth cuts the exposed pad in two — only a metal cap bridges it; a plug alone would leave cured copper paste across the middle of the joint, conductive but not solderable. Dimple height is not specified: at a 0.30 mm hole it is immaterial, and the cap only has to exist and be metal.
>
> **Assembly:** double-sided SMT on 0.260 mm flex (carrier fixture), **48 placements** (46 + the three π-match parts, which are no longer DNP, − `R5`; section 14 adds 5 more once its parts are placed). **DNP:** none. **No part:** J1, J2, TP1, TP2. **Customer supplied:** BAT1 (excluded from BOM/CPL, hand-soldered after forming).
>
> **No stiffeners, no silkscreen.**
>
> **Edge:** pour inset 0.20 mm; min pad 0.26 mm (C4); min via 0.20 mm.
>
> **Test:** 2.4 GHz match verified on the assembled board with `L1` 3.9 nH / `C12` 1.0 pF / `L3` 2.7 nH fitted and nothing plugged into J2.

Ask in the quote: full-panel price; via-in-pad fill included; PIC vs laminated coverlay; 0.075/0.075 confirmation; 0.10 mm laser-via tier.

**Coverlay — settled, no file change:** ask for **photoimageable (PIC)** and accept **laminated PI** as the fallback. The form bends **once** and is potted (§2), so dynamic bend endurance is not the scarce resource — **window registration** is: the design has Ø1.0 contact windows (J1, J2, TP1, TP2), 2.0 × 2.0 BAT1 contacts and 0.075 mm gaps under the film, and PIC follows the artwork directly whereas a laminated film is cut and registered to ±0.1 mm-ish. Either build is legal as drawn; the choice only moves bend yield.

**BOM codes are in the board, not in a spreadsheet.** Every placed part carries `MPN` + `LCSC` as footprint properties, mirrored on the schematic symbols — that pairing is what `ring-bom.csv` is generated from. The last six blank lines were filled on 2026-11-14: U1 `C478468`, U4 `C2867950`, U2 + U3 `C2869734`, U9 `C2680319`, R5 `C295786` (R5 has since been deleted, 2026-11-19). **U8 `BQ29702DSET` has no LCSC part in existence** — the order is turnkey, so PCBWay sources that exact MPN; it stays on the no-substitution list because `BQ29700DSER` is not equivalent (`pcbway-order.md` §5).

**Sourcing policy for the package.** Every line is either a specific MPN with an LCSC code, or a **value-only generic 0201 passive** (`C18` 100 nF, `R12` 2.2 k, `R11` 330 R) where any 1 % / X5R equivalent is acceptable — the assembler picks. The three π-match parts now carry starter values (`L1` 3.9 nH, `C12` 1.0 pF, `L3` 2.7 nH) and nothing is DNP any more; `J1`, `J2`, `TP1`, `TP2` and `BAT1` are bare pads and appear in neither file.

---

## 6. Power & signals

**Topology:** `J1` → `Q3` (reverse-polarity P-FET) → `5V` → `U1` charger → cell (`3.8V`); `3.8V` → `U4` → `3V`; U7's internal buck makes `1.8V` from `3V` only. No OR, no load switch (2026-11-21).

| rail | source | consumers |
|---|---|---|
| `5V` | Q3 (P-FET pass, source), clamped by DZ1 | U1.A2, C1, C2, DZ1 |
| `/5V_IN` | `J1.1` (exposed pogo +) | Q3.3 (drain) |
| `3.8V` | cell, driven by U1.A1 when charging | **U4.3/.4 (IN/EN), C5, C6, R1** (fuel gauge), R11, C4 |
| `3V` | U4 (3.0 V fixed) | U7 VREGVDD/IOVDD, U5, U6, J2.1, pull-ups, D1/R7, RGB LED |
| `1.8V` | U7 internal buck (VREGSW + L2) | U7 RFVDD/PAVDD/DVDD/AVDD, C13, C14, C16 |

**Dock is not gated.** 5 V from J1 goes straight to the charger, so docking charges the ring with no firmware involvement. **There is no OR and no load switch any more (2026-11-21):** the LDO runs straight off the cell node, so everything on the board is powered by the cell — docked or not — and the dock's only job is charging. Consequences are listed under *Removed: ideal-diode OR + ship mode* in the changelog.

**Cell protection:** U8 BQ29702 + Q2 PMDXB600UNE, **low-side back-to-back pair** in the cell return, splitting `GND` into `/BAT-` and `GND`. OVP **4.350 V**, UVP **2.800 V**, OCD **≈130–170 mA** (16 ms), SCD **≈240–320 mA** (250 µs). The charger's own 4.2 V termination does the normal job; this is the backup and the only undocked protection.

**Temperature:** **TH1** 10 kΩ NTC (0201, 3380 K) on `U1.TS` gives the charger JEITA (half current from 45 °C, ½ + 4.06 V below 10 °C, off > 60 °C). The same node is wired **straight to `U7.40` (PD00)**, so firmware can also read cell temperature while discharging: **warn 40 °C, throttle 43, cut 45 after 60 s, undocked only**, by dropping `/PWR_EN`. Charging is clamped at **45 °C** by pulling `PD00` low (release ≤ 42 °C, pulse it open for a few ms every 60 s to measure).

**`R5` and `/NTC_BIAS` are gone (2026-11-19).** The 1 MΩ `PD01` tap was removed: `U7.39` is a **no-connect** and `PD00` is the only ADC path. Safe because the charger's TS bias — **30 µA** with charging disabled, **50.5 µA typ** while charging — through TH1's 10 kΩ keeps the node at ≈0.3–1.4 V over the whole temperature window, and the pin itself clamps at **1.9–2.0 V** (`VCLAMP(TS)`), so nothing on the net can approach 3 V even with the thermistor open. Sensors-wise the only loss is one redundant pin.

**PD00/PD01 are sense pins, not a second driver.** `U1.TS` has a **7 V** absolute maximum; the **1.95 V** in the datasheet is the open-pin clamp of the 50 µA bias source, not an input clamp, and **1.60 V** is the TTDM trip. Driving `PD00` high to 3 V therefore does not damage the pin, but it puts the charger into **TTDM**: the 10 h safety timer is held in reset, termination is disabled and TS monitoring stops. A series resistor would not prevent that, so none is fitted. Firmware must keep **PD00 an input** (or open-drain low for the hot clamp) and must not route the LFXO to it. **`PD01` is now a no-connect** — leave it a floating input, never drive it.

**Where TH1 sits.** TH1 is on the **battery-end tongue** (B.Cu, x 44.3/43.7), formed down onto the cell, and reads through a **5.2 mm² copper plate on F.Cu** (x 40.00–44.75, y 3.45–4.55 — 0.200 mm off each 1.50 mm tongue edge). The plate lost 27 % of its area when the tongue narrowed (7.1 → 5.2 mm²), so its spreading resistance rises by the same factor (≈33 → **≈45 K/W** to the cell) — still two orders below the ≈10 kK/W of bare 0.260 mm PI. The plate is the cell-contact face and is on the **sense node** (`/TS_NTC`), not ground: a through via at (43, 4) drops it to B.Cu, where a 0.075 mm track runs to TH1 pad 1; pad 2 (`GND`) returns on a 0.3 mm track to the body. The via is what makes the sensor read the cell rather than the board. Coverlay is the electrical barrier over the plate — it must not be bonded to `/BAT-` or `3.8V` (that would defeat U2/Q2 or read "cold" and silently kill the hot cut).

**No ship mode (2026-11-21).** U9 (TPS22916), `C19`, `/PWR_EN` and the whole gated `3.8V_SW` rail are gone: the LDO sits on the cell node, so the ring runs whenever the cell has charge and stops only when U8's **2.800 V UVP** trips. `U7.6`/PC05 is a spare no-connect again. Idle is now **U8 + U4 + the R1/R2 divider ≈ 6 µA**, with no software off state; recovery from a UVP trip is docking (the charger's output lifts the cell back over the release threshold). **U7.5 (PC04) is also still free.**

**Fuel gauge:** firmware, not an IC. Coulomb counter on `/VBAT_SENSE` — **R1 1.5 MΩ / R2 1 MΩ straight off `3.8V`** (the cell node, since U9 is gone) — plus `CHG_STAT` and the known load model; 100 % anchor at charge termination, slow OCV slew corrected with TH1. **±5 % after a full charge, ±10–15 % mid-discharge.** No gauge IC fits, and none is affordable against a 63 µA idle.

**The divider ratio (fixed on respin C).** `PB00` is an IADC input, and the datasheet limits an analog pin to **the lower of IOVDD and AVDD** — here **1.8 V** (AVDD is the internal buck output). At 1:1, a 4.20 V cell put **2.10 V** on the pin, so the gauge went out of range above **3.6 V** — exactly where the state-of-charge anchor matters. **R1 is now 1.5 MΩ** (`RC0402FR-071M5L`, C138034; 1 MΩ to GND unchanged), which maps 4.25 V to **1.70 V** and 3.00 V to 1.20 V, with 0.1 V of headroom; the divider draws 1.7 µA from `3.8V_SW`.

`CHG_STAT` is open-drain at `U1.C1` with **R4 10 kΩ to `3V` fitted on the board** — firmware must not enable the MCU's internal pull-up on `U7.19`.

**Why 3 V / 1.8 V.** The cell's 4.2 V is above both the BMI270's 3.6 V and the BG27's 3.8 V maximums, so 3.0 V is the only shared window. 1.8 V is the MCU's own buck output, not an external rail.

### IR transmitter and 32-bit message budget

**A 32-bit (4-byte) message fits the existing IR hardware.** D1 is driven by Q1 at the TSOP38240's **40 kHz** carrier; the receiver sees the demodulated mark/space envelope, not the carrier cycles as data. Use a hardware timer for the carrier and schedule marks and spaces from a second timer or compare events. No board change is implied; the receiving TSOP38240 is external to this board.

**D1 polarity — datasheet numbering, fixed 2026-11-14 (P-14).** OSRAM's datasheet numbers **pin 1 = anode, pin 2 = cathode**, and the board now matches it: **pad 1 = A (x +1.625, `3V`)** and **pad 2 = K (x −1.625, `Net-(D1-K)` → R7)**. The symbol is the project's own `kinesis_smart_ring:SFH4646` (pin 1 = A, pin 2 = K); the old `Device:LED` remap (pin 1 = K) is gone and must not come back. The land geometry (1.25 × 1.7 at ±1.625) and the 3D model are OSRAM's. First-article diode check: **pad 1 positive**, ≈1.6 V forward.

The existing IR budget assumes **20 % carrier duty** and **500 µs marks**. At 40 kHz, one carrier cycle is 25 µs, so each 500 µs mark contains **20 carrier cycles**. For the TSOP38240's AGC2 guidance, keep marks at least 10 cycles (250 µs), spaces at least 10 cycles, individual carrier bursts no longer than 70 cycles (1.75 ms), and do not send an uninterrupted carrier for more than about 1.8 ms. The proposed 500 µs marks are 20 cycles; the data spaces below are 20 or 40 cycles. These timings comply with those limits, with additional margin on minimum burst/gap.

**Suggested pulse-distance frame** (LSB/MSB order is a protocol choice; define it consistently at both ends):

| field | mark | space |
|---|---:|---:|
| Start | 500 µs | 2,000 µs |
| Each of 32 bits | 500 µs | 500 µs for `0`, 1,000 µs for `1` |
| End | 500 µs | none required |

Let `N1` be the number of one-bits, from 0 to 32. Including the 2.5 ms start field, 32 data marks and base spaces, the extra 0.5 ms for each one-bit, and the 0.5 ms end mark, frame time is **35 ms + 0.5 ms × N1**. Thus airtime is **35–51 ms**, and a typical 16-one payload takes **43 ms**. Add an 8-bit CRC using the same bit encoding for stronger error detection: **about 8–12 ms extra** (10 ms for four one-bits).

Manchester is also viable: use 500 µs per half-bit, one carrier mark and one silent half-bit per data bit, for **32 ms of encoded data** plus framing (about **35 ms** with the same start/end marks and a start gap). Runs can coalesce across bit boundaries, but the longest mark is 1 ms (40 carrier cycles), within the burst limit. Pulse-distance is the simpler initial implementation because every data mark is a fixed 500 µs.

**Current and runtime estimate.** At the documented 56 mA peak and 20 % carrier duty, average LED current during a mark is `56 mA × 0.20 = 11.2 mA`. For the 43 ms typical pulse-distance frame, mark time is 17 ms (start + 32 data marks + end), so:

```
frame carrier duty = 17 ms / 43 ms = 39.5 %
average LED current while streaming = 56 mA × 20 % × 39.5 % ≈ 4.42 mA
total streaming current ≈ 4.42 mA IR + 3.0 mA system = 7.42 mA
charge per typical frame ≈ 7.42 mA × 43 ms / 3600 s/h = 0.000089 mAh
```

The existing **6.67 % effective duty** describes the repeating 500 µs mark / 1,000 µs space pattern (`20 % × 500/1500`), not arbitrary data. Pulse-distance's typical payload duty is about **7.9 % effective LED-on time** (`20 % × 17/43`); it varies with the payload from about 6.7 % to 9.7 %. A continuous stream would therefore draw about **7.4 mA** under the same ~3 mA active-system assumption: **about 3.0 h from 22 mAh nominal** (ideal capacity/current arithmetic, before usable-capacity and conversion losses). A single frame's charge is negligible; average life depends mainly on how often firmware transmits and how long the rest of the system stays awake. This is a calculation, not a measured runtime; confirm LED current, receiver range, and timing on the assembled product.

Add a fixed frame length or explicit delimiter and a CRC (at least CRC-8) before treating a received 4-byte word as valid. Verify the selected mark/gap timings and polarity with the actual TSOP38240 and optical path; avoid leaving the emitter continuously on between frames.

### Indicator LED (section 14, common-cathode RGB, re-cut 2026-11-21)

**One 4-pin RGB chip, three 0201 resistors, three GPIOs.** `D3` is a **Harvatek B3SK3RGB-F6C0001HOU1930**: a 0.95 × 0.95 × 0.65 mm common-cathode RGB chip LED (4 pads, 140°, dark resin) — λdom 621 / 530 / 471 nm, Vf **1.9 / 2.5 / 2.5 V typ** (2.4 / 3.1 / 3.1 V max) and Iv **28 / 37 / 7 mcd at 5 / 2 / 2 mA**. Absolute max: **Pd 24.4 mW, I_F 5 mA red, 2 mA green and blue**, I_FP 20 mA at 1/10 duty. All three on is ≈16 mW, inside Pd.

**Pinout** (top view, pad 1 marked): **1 = K** (common cathode, top right), **2 = R** (bottom right), **3 = G** (bottom left), **4 = B** (top left). The cathode goes straight to `GND`; each anode gets its own resistor and GPIO:

| channel | GPIO | resistor | typ current | mcd |
|---|---|---|---|---|
| red | `U7.24` / PA03 | **R14 270 Ω** | 3.5 mA | ≈20 |
| green | `U7.25` / PA04 | **R15 470 Ω** | 1.0 mA | ≈18 |
| blue | `U7.26` / PA05 | **R16 430 Ω** | 1.1 mA | ≈4 |

- **Why those values.** The rail is the 3.0 V `U4` output, so G/B only have ~0.5 V to work with and the Vf bins are wide (red 1.6–2.4 V, G/B 2.1–3.1 V). Each resistor is the largest that keeps its channel **inside I_F at the low-Vf corner**: red (3.0−1.6)/270 ≈ 4.5 mA < 5; green (3.0−2.1)/470 ≈ 1.8 < 2; blue (3.0−2.1)/430 ≈ 2.0 ≈ 2. Driving the typical parts at the datasheet 5/2/2 mA would need ≈200 Ω, which overdrives a low-Vf unit two to three times.
- **The 3.0 V rail is the limit, not the resistors.** At the 3.1 V Vf-max corner the G/B channels barely conduct — a 3.0 V GPIO has nothing left. If the first article's green/blue are too dim, the fix is a lower-Vf bin or another part, not a smaller resistor.
- **Blue is weak by part design** (7 mcd at 2 mA vs 37 for green), so "white" at 100 % on all three reads warm. Balance it in firmware with duty cycle, not by over-driving pin 4.
- **Firmware:** active high per channel, `gpioPortA` 3 / 4 / 5. All three reset to input with no pull, so the LED is dark out of reset and until firmware drives the pins — no boot flash.
- **Pin cost:** PA03's alternates are SWV/TDO/TRACEDATA0 and PA04's are TDI/TRACECLK, so this spends the **trace/JTAG pins, not SWD** (PA01/PA02). PA05 has no alternate function.

**Placement (2026-11-22).** `D3` sits at **(9.62, 6.88)** with `R14` (9.02, 5.45), `R15` (9.01, 6.86) and `R16` (8.79, 4.50) beside it — placed and routed, counted in the §9 figures, body 0.266 mm from the edge. **The assembly drawing must carry the pin-1 mark** — the board has no silkscreen, so the only cathode marker is the F.Fab corner chamfer and the `K` text at the pad-1 corner.

### Clock — `Y1` (38.4 MHz, CL = 8 pF)

`Y1` sits **7.3 mm** of 0.2 mm track from `U7.9`/`U7.10` (`/XC1`/`/XC2`): no vias, no external load capacitors — the EFR32's internal bank is the whole load. Board stray, off the vendor stack (§3): the trace runs 50 µm above the In1 plane (25 µm PI + 12 µm In2 copper + 13 µm bondply), of which **4.3 mm is over bend-2 mesh and 3.0 mm over solid pour** → **≈0.7 pF**, plus the `Y1` pad (0.72 mm² ≈ 0.43 pF) and the `U7` pad (0.10 pF) → **≈1.3 pF per line**. The F.Cu pour is cut away above the run, so there is no second plane and no coplanar guard; the nearest other net is `GND` at 0.39 mm, then `/I2C_SCL` 0.40 mm.

- **CTUNE must supply ≈6.7 pF** of the crystal's 8 pF. Pullability ≈25 ppm/pF (C1 ≈ 5 fF, C0 ≈ 1.5 pF), so an untrimmed 1.3 pF is **≈33 ppm** — which, added to the crystal's own ±10 ppm, is why the trim is not optional against BLE's ±50 ppm.
- **Actions:** set and record the HFXO CTUNE value; measure the carrier on the first build and trim to **±10 ppm** — i.e. transmit **CW at 2402 MHz** (RAIL/`railtest`) and read the peak on a spectrum analyser (or a 3 GHz counter with a near-field probe). **`J2` only carries SWD/3V/GND**, so it gets the firmware in but tells you nothing about frequency; RF observation is a separate hook. **Ground vias: done** — `Y1.4` (20.844, 5.412) had the only one; the owner added a second at (22.000, 7.000) in `Y1.2` on 2026-11-22 (DRC 0 / 0).
- **The mesh under the run is not a defect:** only **28/41** (`/XC1`) and **27/41** (`/XC2`) samples sit on filled copper inside bend 2 (0.25 mm voids on ~0.7 mm pitch), but at 38.4 MHz a 0.25 mm aperture is **0.003 % of a wavelength** (λ/20 = 390 mm). A solid In1 ribbon there was **considered and rejected** (2026-11-22): it would take coverage to 100 % and the stray up by ≈0.4 pF (≈10 ppm more to trim) while stiffening a 13.2° fold. The bend-1 `/ANT` ribbon exists because the mesh cost a *measured* −9.8 dB there; nothing equivalent exists at 38.4 MHz.
**How to trim it (first article, once, ~30 min).**

1. Flash production firmware with the HFXO `CTUNE` at the computed 8 pF setting (≈6.7 pF of bank).
2. Unmodulated carrier at **2402 MHz**, 0 dBm (`railtest` `setTxTone`, or a RAIL test-mode image).
3. Couple a spectrum analyser with a small loop or a 2.4 GHz whip, 5–20 cm away. **Never probe `/XC1`, `/XC2`, `Y1` or the XC pins** — a 10 pF probe across the crystal pulls it by >100 ppm, so you would tune to a value that is wrong on air. `J2` is SWD only; there is no RF test point and none is needed.
4. Analyser: centre 2402 MHz, span 100 kHz, RBW ≤ 3 kHz, marker on the peak. `ppm = (f_peak − 2402 MHz) / 2402 MHz × 1e6`.
5. Step `CTUNE` one code at a time (more internal load = lower frequency), tabulate ppm per code, keep the code closest to 0. Expect a best case of ±½ step; if the step is ~0.5 pF that is ≈±6 ppm.
6. Repeat at 2480 MHz as a sanity check (same ppm, slightly larger absolute error), then record `CTUNE`, the measured ppm at ~25 °C, the unit and the date in the firmware default and here.

- **External load capacitors: also rejected** (2026-11-22). `C19`/`C20` (13 pF, 0201, DNP) were added between `/XC1`–`GND` and `/XC2`–`GND`, DRC'd, then removed again. They do not reduce the error — the *total* CL is what sets the frequency, CTUNE already sets it precisely, and a 13 pF ±5 % part adds ±0.65 pF ≈ **±16 ppm** that then has to be trimmed anyway. There is also nowhere to put them: `Y1`'s courtyard is 2.6 × 3.0 and the only free copper is 1.6–2.4 mm east (`C10` and the `GND` diagonal fill the near field) — the trial placement immediately overlapped `C10`'s courtyard and bridged mask between its own pads. They would only be justified if the BG27's internal bank could not reach **≈6.7 pF**, and even then the value would be chosen to fill that gap, not 13 pF.
- **Also rejected: an In2 GND plane under the run.** In2 is 25 µm from B.Cu against In1's 50 µm, so a pour there would roughly triple the per-line stray (≈1.3 → 4 pF, ≈70 ppm more to trim) and would have to be stitched to In1 or it is floating copper.

---

## 7. RF

- **ANT1 (Johanson 2450AT18A100)** on F.Cu; pad 1 is the feed, pad 2 is NC and never grounded.
- **Keepout 0–5.5 × 0–2.6**, no copper on any layer. Two rule areas: inner layers (In1/In2/B.Cu) forbid tracks, vias, pads and pours; F.Cu forbids pours only, because ANT1's pads and its 0.075 mm feed live there. Only ANT1 and its feed are inside. The In1 pour resumes at x 5.5 — inside the meshed part of bend 1 (5.5–8.05), which is a 0.75 mm lattice, not a solid plate; at 2.44 GHz that is λg/83 (λg ≈ 62 mm), electrically indistinguishable from solid.

**π match — 0603, all at 90° (long axis across the strip):** C12 shunt on the radio node → L1 series → **L3** shunt on the antenna node. The two shunt GND pads carry in-pad F→In1 microvias, and the taps are **1.5 mm** from the series element. Positions are in the viewer.

**Starter values (2026-11-18), taken from Johanson's own evaluation-board network for this antenna** (datasheet p. 1, "With Matching Circuits"): **`C12` 1.0 pF** (`GRM1885C1H1R0CA01D`, 0603 C0G), **`L1` 3.9 nH** (`LQW18AN3N9C00D`, 0603 high-Q), **`L3` 2.7 nH** (`LQG18HN2N7S00D`, `C162551`). The DNP flags are cleared so the first build ships matched; this is a starting point, not a tuned network — Johanson's note says the values are for *their* fixture and the client's PCB will differ. `C11` was renamed **`L3`** when it became an inductor (the shunt arm is inductive in Johanson's network, so a `Device:C` symbol and a `C` designator would both have been wrong); its 0603 land and its two in-pad GND microvias are unchanged. **`L3`'s original MPN `LQW18AN2N7C00D` did not exist** — no 0603 `LQW18AN` is made at 2.7 nH — so on 2026-11-30 the owner authorised the exact-value `LQG18HN2N7S00D`, and that line now carries its LCSC code. `L1` and `C12` stay MPN-only, to be picked at order time from 0603 C0G / high-Q stock.

**Feed `/ANT`: 16.9 mm, 0.075 mm.** U7.14 → B.Cu → microvia (13.47, 7.54) → **In2** 5.4 mm at y 7.58 → through via (8.00, 7.37) → F.Cu y 5.77 → (3.48, 5.77) → **L1.2**. The In2 stretch still passes under J2's pads (x 9.8–13.4) — moving it to F.Cu at y 7.6 would shield it from J2 via the In1 plane (§10).

**Tuning:** the board ships with the three starter values fitted; treat them as a starting point. Solder the pigtail at the antenna node (`L3.1` / `GND` for the shield); SOL-calibrate at the tip; **`L3` sets the antenna-node resonance**, `L1` the series transformation, `C12` trims the radio port. Swap parts — do not cut the network open — and keep the in-pad GND vias and their pour untouched, they are inside the match loop. **Never tune with the J2 probe attached**, and do RF work on cell power, undocked. Final proof is radiated (RSSI/PER at 2.402/2.440/2.480), with the shell on.

**No tuning coupons — tune the first assembled board (decided 2026-11-14).** The π-match pads are coverlay-opened like any component pad, so the film stays in place and what you set is what ships; a coupon with the coverlay stripped over the RF window would have tuned a different structure and needed re-doing on the real board.

**Antenna ground: B.Cu land + via fence (2026-11-21).** The chip antenna radiates against the In1 plane, and Johanson's mounting note asks for the ground edge around the feed to be tied with many vias ("Ground vias are highly recommended to have better antenna efficiency", datasheet Rev 4.0 p. 4). In1 was the *only* GND layer in the antenna island, so there was nothing to tie it to. The board now carries a second ground layer there:

| piece | x (mm) | y (mm) | note |
|---|---|---|---|
| **solid land** | 0.30 – 4.65 | 2.85 – 4.35 | 4.35 × 1.50 mm, B.Cu, **B.Mask opened** — solder land for an optional copper-foil / tab ground extension, **6.5 mm²** |
| vias, edge row | x 0.60, 1.70, 3.15 @ y 2.95 | | 3 × microvia 0.30/0.10, **In1 ↔ B.Cu**, 0.35 mm from the keep-out edge |
| vias, inner row | x 0.60, 1.35, 2.10, 2.85, 3.60, 4.35 @ y 3.95 | | 6 × microvia 0.30/0.10, 0.75 mm pitch ≈ λg/100 at 2.45 GHz |

**It stops at x 4.65 on purpose.** Bend 1 runs 4.65–8.47 at 51.4°; a solid 1.5 mm strip across that fold is exactly the fold-perpendicular copper the In1 mesh exists to avoid. A 2.35 mm comb (spine + four fold-parallel teeth) was built there first and **removed again in the same session**: it carried no vias and no RF benefit, because In1 shields B.Cu everywhere the plane exists — B.Cu only earns its place **at the plane edge** and **as a solder land**. **No via sits in the bend.** In1 shields the land from F.Cu, so the π match sees no change at all; the fence is there to kill the edge field at the keep-out boundary (y 2.6), where the plane stops 0.55 mm from the antenna body.

**Feed impedance — 2-D quasi-static solve, `code/rf-sim/` (2026-11-21).** Solver: finite-difference Laplace on each cross-section, energy method, `Z0 = 1/(c0 √(C_air C_diel))`; validated to **2.8 %** against Hammerstad & Jensen on thin copper. Stack from §3, coverlay taken as PI (εr 3.4, 49 µm).

| section | Z0 | εeff | vs 50 Ω |
|---|---|---|---|
| F.Cu 0.075 mm over solid In1, coverlay on | **47.7** | 2.84 | −5 % |
| In2 0.075 mm over solid In1 (25 µm PI) | **42.3** | 2.54 | −15 % |
| In2 over one 0.75 mm mesh window | 262 (worst case) | 2.18 | local only |
| F.Cu 0.075 mm inside the keep-out (no ground) | 156 | 1.89 | local only |
| π-match pad 0.875 × 0.95 mm | 8.3 | 3.24 | absorbed by the match |
| F.Cu 0.100 mm over solid In1 (if widened) | 40.0 | 2.89 | −20 % |
| GCPW 0.075 mm / 0.15 mm gap (if coplanar ground were added) | 47.3 | 2.85 | −5 % |

**There is no single "feed impedance" — the path is a cascade.** The solid stretches are 42.3 Ω (In2, 9.77 mm) and 47.7 Ω (F.Cu, 3.22 mm), and **In1 is now solid under the whole run**: the 0.50 mm ribbon covers bend 1, and the `3V` track that used to run on In1 at y 7.27 east of it was moved to F.Cu on 2026-11-21. `code/rf-sim/feed_cascade.py` (ABCD cascade, 50 Ω load, 2.44 GHz):

| case | Zin | \|S11\| | VSWR |
|---|---|---|---|
| **as built: solid In1 under the whole run** | **40.6 − j6.5** | **−18…−20 dB** | 1.22–1.29 |
| without the ribbon (3.58 mm over the 25/75 grating) | 119.7 − j22.2 | −7.4 dB | 2.49 |

**The −18…−20 dB is the line, not a discontinuity:** 42.3 Ω over 9.77 mm is 45.6° at 2.44 GHz, transforming 50 Ω into 40.6 − j6.5 Ω (the via's 1.0 mm In1 antipad adds enough series L to bring it back to −20.0 dB). Mismatch loss **0.03–0.07 dB**. Fix for the ribbon: In1 zone x 4.50–8.45, y 7.28–7.78, 0.50 mm wide, priority 12 (fills over the hatch) — In1 is 0.037 mm from the neutral axis, so ≈0.21 % one-time strain and 0.5 mm of the 8 mm width. Widening the trace would still make it worse (0.100 mm → 40 Ω); 50 Ω needs ≈0.070 / ≈0.055 mm, under the 0.075 mm floor. Everything to run the numbers again, plus the assumptions and the timeout guards, is in `code/rf-sim/README.md`.

**Reference-board audit (2026-11-24): [`audit-with-ref-board.md`](audit-with-ref-board.md).** The front end and the HFXO are compared there against the BRD2602A radio on the xG27-DK2602A — the same SoC, but a different antenna (`2450AT18D0100` + `0 Ω` + `1.0 pF`, "detuning resilient") and a different match (AN930.2's **T**: 2.0 nH / 1.6 pF / 3.2 nH / **18 pF series DC block**). Two outcomes. (a) The π is confirmed as a *starting* network, not a marginal one: Silabs retuned even on a flat 30 × 45 mm FR4 with a solid ground. (b) **The board carries no series DC block**, so `RF2G4_IO` is DC-shorted to ground through `L1`+`L3`; AN930.2 makes the 18 pF mandatory for the **0 dBm PA**, which is the 4.6 mA / −52 dBm H2 stage (Table 5.17) — the one a worn device wants. Open item 14. The keepout, the feed geometry and the 0.075 mm floor all survive the comparison unchanged.

---

## 8. Layout rules

The packages are local stiffeners and the board's **one-time form keeps them flat** — the islands are chords, the bends (R3.9–5.4) take all the turn. Keep vias out of the mesh bands and cross them perpendicular (in x). Island contents and positions are live in the viewer; the **island copper** runs 0.45–4.65, **8.05**–15.93, **19.68–24.14**, 27.76–30.91 and **34.48**–38.42 mm. The viewer's "jewel" is a planning aid for the U7 tip; it is not a formed step in the shell.

**The meshed copper is deliberately narrower than the bend.** Four seams were cut back so that no via barrel sits inside a mesh band: gap 1 now ends at 8.05 (was 8.47), gap 2 at 19.68 (was 20.11), gap 3 starts at 24.14 (was 23.82) and gap 4 ends at 34.48 (was 34.63). Each trim clears the last via at that seam together with its pad and teardrop, with ≈0.1 mm to spare — `/VREGSW` 8.365 and `/ANT` 8.293; `GND` 19.912; `/IMU_INT2` 23.912 and `/TOUCH_INT` 23.827; `GND` 34.584 and `Net-(U8-BAT)` 34.596. Checked on the finished board: **no via centre lies inside a band**, and the trims also pull R9 (20.108) and R11 (34.596) fully onto their islands. The **bend spans are unchanged** — 4.65–8.47, 15.93–20.11, 23.82–27.76, 30.91–34.63 — so the formed arcs and turn angles below still hold: what shrank is the compliant copper, not the flex. The dashed `Dwgs.User` lines therefore mark the *mesh* edges, not the mechanical fold; the viewer still shows the bend.

**The forming shell follows the flat-island chain, not a cylinder.** `shell/build_inner_shell.py` now builds the seat from island planes + bend fillets (no flat island chords, no jewel step); the mesh trims remain a copper-compliance choice, not a shell profile. The nominal one-time surface strain is the uniform **1.21 %** on the 0.260 mm stack (**0.75 %** in the outer copper); the local package flattening adds its own small edge strain (the §2 sagitta table). The 8.60 mm board channel and 1.02 / 1.52 mm rails replace the old interference fit; the shell does not force the flex flat.

| bend gap | flat | formed arc | turn | vias | note |
|---|---|---|---|---|---|
| 4.65–8.47 | 3.82 | 3.88 | **51.4°** | **2** | at the east edge |
| 15.93–20.11 | 4.18 | 4.24 | **52.0°** | **2** | at the east edge |
| 23.82–27.76 | 3.93 | 3.93 | **39.2°** | **2** | at the west edge |
| 30.91–34.63 | 3.72 | 3.72 | **38.3°** | **2** | at the east edge |

Fold-parallel copper is limited to pad escapes except one `3V` jog in the touch/OR gap. That is the remaining low-priority item.

**Inner-layer copper is meshed in the bands.** A solid plate through a bend gap work-hardens, stiffens the joint and puts the copper in tension at the seam, so the In1 `GND` pour is split at every band edge: **solid inside the five islands** (the ICs keep their reference) and a **44 % diamond mesh** in all six flex bands — 0.25 mm copper lines, 0.75 mm windows at 45°, `min_thickness` border, islands always removed. The eleven pieces are separate zones with **distinct priorities (1–11)**, which is what the `zones_intersect` rule demands of abutting same-net zones; the fills join along the seams, so it is still one net and DRC reports **0 unconnected**. In1 `GND` copper is **202.9 → 167.6 mm²**; inside the four mesh bands the copper covers **41–55 %** of the band instead of a full plate. The mesh is real copper, not a display mode — it is in the In1 Gerber. A flood fill of the saved board returns the same four GND regions as the solid plane did, at the same x extents, so no seam was cut.

**In2.Cu has no pour and gets none.** It is a routed signal layer; inside the bands it carries only 0.075 mm crossings, so it is already non-solid there. A hatched `GND` on In2 in the bands fills as isolated copper — measured: **8 `isolated_copper` warnings** — because nothing on In2 is tied to `GND` inside a band (the one GND microvia in gap 2 lands F→In1). Making it real needs a stitching via *in the bend*, which the rule above forbids and which is the wrong place for a barrel. Stitch in the island if an In2 return is ever wanted.

**Every pad and via with a track has a teardrop.** On 18 µm copper the pad/trace junction is where a one-time form concentrates peel stress, so the fillet is a mechanical part, not decoration: **212 teardrops, 39.6 mm² of copper** — F 104, B 73, In2 21, In1 14. Each is a real KiCad teardrop zone (`$teardrop_padvia$`, `(attr (teardrop (type padvia)))`, priorities 30000+ assigned per layer by the filler), so `Tools → Edit Teardrops` recognises, regenerates and removes them normally; the board carries the matching `(teardrops … enabled yes)` block on all 151 anchors. Settings are KiCad's defaults — length ratio 0.5, max length 1.0 mm, height ratio 1.0, max height 2.0 mm, width/size filter 0.9, straight edges, **two-segment extension off** (a second segment only lengthens the flare where the first stub is shorter than half the pad, and can steal clearance from a 0.075 mm neighbour). `(legacy_teardrops no)` is set in `(general)`, and `ring.kicad_pro` carries the same options: on PTH pads, on SMD pads, on vias, off on track ends. Culls, all KiCad's own filters: 161 track stubs lie entirely inside their pad, 76 pairs have a track as wide as the pad, 4 are tangential grazes, 1 would come out degenerate.

Five of the 212 sit inside a mesh band (**0.79 mm²**), all within ~0.1 mm of a band end and none of them a via teardrop — they are the seam pads at 4.92, 7.73, 15.99/16.00 and 30.93. No via barrel is under compliant copper.

**The 0.4 mm-pitch CSP gets 1:1 round paste.** U1 (`YFP0006AFAV`, six balls A1–C2) carries **0.23 mm circular paste apertures on the pads themselves**. U1's footprint still had 54 stipple shapes on F.Paste — 0.05 mm rings and 0.05 mm squares scattered around the balls — which fragments the deposit on a 0.4 mm pitch and invites bridging under the part. They are deleted from both the placed footprint and `lib/Vendor.pretty/YFP0006AFAV.kicad_mod`, so an update-from-library cannot reintroduce them. The F.Paste Gerber now holds exactly **six 0.230 mm rounds** (U9's four went with the load switch, 2026-11-21).

---

## 9. Routing state

- **506 segments, 400.5 mm** — F 214, B 208, In1 41, In2 43. **75 vias** (49 through: 39 × 0.6/0.3, 9 × 0.35/0.15, 1 × 0.4/0.2 `J1` pad tie; 26 microvia 0.3/0.1: 16 F→In1, 10 In2→B).
- Widths: 0.075 (272), 0.15 (221), 0.20 (11, crystal only).
- Longest nets: `3V` 60.1, `GND` 38.6, `/TS_NTC` 33.9, `/VBAT_SENSE` 32.0, `/CHG_STAT` 31.0, `5V` 18.9, `3.8V` 17.1, `1.8V` 16.6, `/ANT` 16.0, `/TOUCH_INT` 11.7.
- Copper-to-edge: **0.200 mm** floor (a via, the `/ANT` In2 track, the pour and the tongue plate); min pad **0.2233** (`J2.1`).
- **No silkscreen.** References and values are on F.Fab / B.Fab. The bend marks are on Dwgs.User: dashed lines on the four **mesh** edges (4.65/8.05, 15.93/19.68, 24.14/27.76, 30.91/34.48 — narrower than the bend, see §8) and a `HATCH` label in each band.
- **Section 14 is placed and routed** — `D3` at (9.62, 6.88) with `R14` (9.02, 5.45), `R15` (9.01, 6.86) and `R16` (8.79, 4.50); they are counted in the figures above.

---

## 10. Accepted deviations & known warnings

| item | state |
|---|---|
| **F.Cu (tension) carries every IC except U7** | accepted for a one-time, potted form (§2). U5's LGA is the one unbacked part — 103 µm across a 3.0 mm span; **inspect its joints after forming** |
| **`/ANT` feed still crosses J2 on In2** | the 5.4 mm In2 run at y 7.58 sits under J2's pads (0.09 mm to B.Cu). Coupling is to SWDIO/SWDCLK, which are idle in operation; cost is a fraction of a dB. Move to F.Cu y 7.6 on the next spin |
| **TH1 moved to the battery-end tongue** | **resolves the old "1.3 mm from U1" bias** (U1's 8–12 mW no longer warms the sensor). TH1 is on B.Cu under the cell-contact plate, and the plate sits on `/TS_NTC` (via at 43, 4 → pad 1) rather than on `GND`, so it is not shunted by the GND plane. The In1 pour stops at x 39.5, clear of the plate (40.0–44.75); the remaining shunt is through the tongue root. Coverlay is the only barrier between the plate and the cell can — a breach would put the can on the sense node, so coverlay integrity is a safety item, not cosmetic |
| **Idle is now U8 + U4 + the divider ≈ 6 µA** | U8 alone draws 4 µA and cannot be switched off without losing the protection; U4's quiescent and the always-on R1/R2 divider (1.7 µA) add the rest. 10× better than the 63 µA active idle, with no software off state |
| **No ship mode: the ring runs until UVP** | U9 is gone (2026-11-21), so there is no software off. The cell drains to **U8's 2.800 V UVP**, which latches the low-side pair off; docking recovers it. The old `B2 → GND ≈ 750 kΩ` first-article check for U9 no longer applies |
| **45 °C discharge cut is undocked-only** | the cell *is* the skin surface; the cut is inside the ≈48 °C long-contact limit. A hot car can black out the ring, and only the 40 °C BLE warning precedes it |
| **Charge stops at 45 °C by firmware clamp** | the cell allows 0–45 °C; the part would go to 60 °C. PD00 pulls TS low at 45 °C, releases ≤42 °C. Residual: with the MCU hung only the part's ≈58–59 °C cut applies |
| **`PD00` / `PD01` are the LFXO pins** | the design uses the internal LFRCO, so the pins are free; a 32.768 kHz crystal can never be added later |
| **IR pulse rating not pursued** | deferred at the user's request. The 56 mA burst is cap-supplied by **C7** (22 µF 6.3 V X5R, **0402** `CL05A226MQ5QUNC`, C105226) — since 2026-11-17 at **(8.698, 3.508, F.Cu)** in the MCU island, **6.11 mm** from D1's anode (it was 21.4 mm at U4). 0.28 µC per carrier cycle is **13 mV** on a nominal 22 µF and **≈25–30 mV** on the ≈10–12 µF that a 3 V DC bias leaves; R7 24 Ω turns that into ≈1 mA of the 56 mA. `3V` is 67.5 mm routed (20.1 mm at 0.075) and the island's own share is ≤15 mm, so the copper adds <1 mV at 40 kHz. The cell sees 3.7 mA average (0.17C). The case stays **0402**: an 0603 reaches only ≈11–14 µF at 3 V and doubles the pad sagitta on the R10.75 form (11.6 → 29.8 µm) |
| **Reverse polarity: Q3 blocks, DZ1 sits behind it** | `Q3` (NTS4173PT1G, −30 V, 200 mΩ) sits between `J1.1` and the clamp: on a reversed dock Vgs = 0 → channel off, body diode reverse-biased, so `5V`, `DZ1`, `C1`/`C2` and `U1.A2` see nothing. Before it, the same event put −0.7…−1.1 V on those parts (DZ1 forward-conducts; V<sub>F</sub> max 1.1 V at 100 mA) — 0.4–0.8 V past the BQ25101's **−0.3 V** IN abs max — and pushed the dock current through a 300 mW SOD-523 (I<sub>F</sub> max 200 mA). **Removing the OR makes this the only reverse protection left** — without Q3 a reversed dock forward-biases DZ1, drags `5V` to −0.9 V and, once the zener fails short, puts −5 V on `U1.IN` and `C1` (6.3 V X5R). Cost: a **negative** ESD strike on the pogo pad is absorbed by `Q3` (Vds −30 V) instead of by DZ1, because the clamp is behind the FET. `Q3` only fits with zero pad overlap at (28.57, 1.80) rot 90, and it **grazes the 27.76 bend edge by 0.07 mm** |
| **Pogo ESD is a plain zener** | DZ1 is `BZX585-C5V6` in SOD‑523: **40 W at 100 µs**, no IEC 61000-4-2 rating. The layout is already as good as it gets — DZ1 sits **under the 5 V pogo pad on the opposite face** (centres 0.36 mm apart) with a 0.3/0.1 GND microvia 0.04 mm off its pad, loop **≈1.4 mm** — and `U1` is 8 kV contact-rated with ≥1 µF on IN against 22 µF + 100 nF fitted. A drop-in SOD‑523 TVS (`PESD5V0S1UB`: 30 kV contact, 15 A 8/20 µs) would survive far more, but its clamp moves from **5.6 V** to **6.4–7.2 V trigger / 9 V at 1 A**, which is exactly the margin that protects `U2` (6 V abs max) and `C1` (6.3 V). Keep the zener unless the product must pass IEC 61000-4-2 level 4 as a system Since 2026-11-18 that clamp sits **behind `Q3`**, on `5V`. — **and that is the board's last line only: the protection lives in the dock** (2026-11-22). The dock's pogo pins carry a TVS/ESD array (clamp ≤ 6 V) plus a series PPTC, and the dock's OVP keeps its open-circuit voltage **≤ 5.5 V**; the ring is therefore clamped whenever mated. Residual, accepted: unmated, a static zap or a wrong supply on the bare pads sees only `DZ1`. Charge current is 10 mA, so the dock's parts stay small |
| **Copper-to-edge 0.200 mm** | set by the pour outline; passes PCBWay's <0.20 rule with no margin. Next batch: 0.3 mm |
| **DRC rule ignores** | `missing_courtyard`, `footprint_filters_mismatch`, `footprint_type_mismatch`, `track_not_centered_on_via`, `tuning_profile_track_geometries` — vendor lands and pad-only features do not pass these by construction |
| **ERC rule ignores** | *global label appears only once*, *four connection points joined*, *SPICE model*, *footprint filters* — single-sheet design with no globals, no SPICE models |
| **Cell arc: 28 mm vs the 32 mm layout** | **not blocking** — the 32 mm outer arc **finishes 0.45 mm short** of the antenna keepout at the live BAT1 landing (next row). The cell is ordered; v1 runs cell-less from J1 `5 V` until it lands. The landing no longer waits on the tab: **2.0 × 2.0 pads on 4.50 mm centres** take any **3 ± 1 mm** tab with ≥ 0.50 mm between tabs (`battery-selector.md`) |
| **BAT1 tap land is 2 × 2.0, not 3.3 × 3.0** | measured on the board 2026-11-14: pads at x 36.742–38.742, y 0.750–2.750 and y 5.250–7.250, **4.50 mm pitch, 2.50 mm gap, centred on y 4.00** (cell centreline 4.00). The vendor's actual tail is **1.5 mm wide, 1.8 mm apart → 3.3 mm centres, 3 ± 1 mm long** (confirmed 2026-11-14): each tab laps **1.15 mm** of its pad at nominal and **≥ 0.75 mm** at a 0.4 mm lateral offset, with 1.8 mm between tabs against the 2.50 mm pad gap — no short path and no respin. A 3 mm tab would lap 2.00 mm; a 4 mm tab still leaves 0.50 mm |
| **TP2 cannot reach a touch pad** | `/RESET` (21.466, 7.170, B.Cu Ø1.0) is **5.34 / 5.37 mm** from the TP1 pads (F.Cu, y 0.831), not the 1.0 mm the old note assumed — opposite faces and opposite ends of the strip. The real probe hazard is the other face: TP2 sits **directly over U5 pads 5/6** (−0.25 mm in projection), so a probe presses the flex onto an unbacked LGA. Nearest same-face exposed copper is **C15 at 0.96 mm**; use light pressure with a ≤ Ø1.0 tip |

---

## 11. Open items

*Only open work. A finished item is deleted.*

| # | task | blocks | done when |
|---|---|---|---|
| 1 | **Re-quote** | order | the $770.91 quote `T-1Y6W1183037A` is for the 2026-10-25 package (52 mm, stiffener). Re-quote **45.00 mm (39.00 body + 6.00 tongue), no stiffener, no silk, 48 placements** (the four paste-less landings — `J1`, `J2`, `TP2`, `BAT1` — are not on the position file), with 0.075/0.075 + via-in-pad fill + coverlay confirmed; `pcbway-order.md` and `fab/pcbway-turnkey-2026-11-15/` carry the current data |
| 2 | **Antenna tuning** | RF sign-off | §7 executed — the starter network (`L1` 3.9 nH, `C12` 1.0 pF, `L3` 2.7 nH) retuned on the assembled board, values recorded, radiated check at 1 m, shell window confirmed non-conductive |
| 3 | **`/ANT` feed off J2** | RF polish | the In2 run moved to F.Cu y 7.6 (§10) |
| 4 | **Switch press pad** | mechanical, build | the button now drives a **B3U-1100P** — ~1.6 mm above the board plus a few tenths of travel — instead of a dome under a retainer. Re-dimension the shell's press pad and travel stop in the housing CAD |
| 6 | **CHG_STAT firmware** | firmware | U7.19 input, low = charging, cell-less behaviour handled; **R4 10 kΩ is fitted — do not enable the internal pull-up** (§6) |
| 7 | **Flash probe** | bring-up | J-Link EDU Mini ordered; first `connect` through J2 succeeds |
| 8 | **Fuel-gauge firmware** | firmware | two-anchor coulomb counter (§6); ±10 % over 3.2–4.1 V on a bench discharge |
| 9 | **U5 joint check** | build | inspect the BMI270 solder joints after forming — it is the only unbacked LGA on the tension side (§2) |
| 10 | **Bore vs the raised U7 jewel** | build, safety | **superseded** — the MCU island is a flat chord like every other island, not a formed step; U7 sits on that flat (10.62 at its midpoint, 9.83 at the chord's closest point), and the shell's R8.798 bore leaves 1.02 mm there — the thinnest radial wall on the part. The viewer's jewel slider remains a planning aid; no raised-island clearance decision is needed for the shell |
| 11 | **Firmware UVLO** | safety | cut the load at **3.05 V**; the 2.800 V UVP in U8 is the hardware backstop, not the working limit. If the MCU hangs with `/PWR_EN` high, nothing else stops the cell above 2.8 V |
| 14 | **RF DC block** | **fab, before ordering** | `U7.14` is DC-shorted to `GND` through `L1`+`L3` — there is no series capacitor anywhere on `/ANT`. AN930.2 Table 5.15 makes a series **18 pF** mandatory for the **0 dBm PA** (the 4.6 mA / −52 dBm H2 stage, i.e. the one a worn device wants); without it the product is hard-wired to the +8 dBm PA (11.8 mA, 7 dB worse H2). Add a 0201 `GJM0335C1E180GB01D`-class land between `U7.14` and the `L1`/`L3` node, jog `/ANT` to suit, DRC against the RF keepout and the 0.075 mm floor; post-build check: `U7.14`→`GND` reads **open**. Rationale and the reference comparison: [`audit-with-ref-board.md`](audit-with-ref-board.md) §5–§6 |

_(Items 5, 12 and 13 were removed on 2026-11-22: `U6`/MTCH112 is gone from the design, section 14 is placed and routed, and the `3.8V` re-route is complete — see the changelog. Ids are kept stable because other sections reference them.)_

### 2026-11-22 — invalid via layer pair fixed: In1→B.Cu microvias → through vias

- **The 9 antenna ground microvias were In1.Cu→B.Cu.** A 1+2+1 laser build only drills from an *outer* layer to the first inner one (F.Cu→In1, In2→B); In1→B would need sequential lamination. PCBWay cannot build it, and a CAM review would have rejected the drill file.
- **What changed:** the 6 that sit clear of the RF feed became **through 0.35/0.15** (annular 0.10) at y 3.95; the 3 at y 2.95 were tested as through vias but their new F.Cu pads land inside the `Net-(ANT1-FEED)` copper, so 2 were moved to x 0.60 / 1.50 (still on the land, clear of the feed) and the third was dropped. The land is now stitched by **8 through vias**, not 9 microvias.
- **Consequences:** drill sets drop from 4 to **3** (PTH 49, F→In1 16, In2→B 10) — there is no In1→B file any more, and the stackup is a plain 1+2+1. Vias 76 → **75**; in-pad unchanged at 50.
- DRC **0 / 0**, ERC 0 / 0 / 0, netlist 174 / 174. Board `C0BF08BF…`, 594,678 B.

### 2026-11-22 — battery tongue narrowed to 1.50 mm (and the owner's routing pass closed DRC)

- **Tongue outline 2.00 → 1.50 mm wide**: `Edge.Cuts` y 3.00–5.00 → **3.25–4.75** (5 of the 8 outline segments moved: the two tongue edges, the two body edges that met them, and the end cap). Centre stays **4.00** = the `BAT1` pad pair's centre, so the tongue leaves between the two tabs, not offset to one side.
- **The `F.Cu` `/TS_NTC` cell-contact plate moved with it**: x 40.00–44.75 unchanged, y 3.25–4.75 → **3.45–4.55** = **5.2 mm²** (was 7.1), still **0.200 mm** off each edge (the project's `min_copper_edge_clearance`); the zone was refilled with `pcbnew`, not hand-edited.
- **Nothing else needed moving**: every other tongue item was already inside — min copper y **3.692** (B.Cu `/TS_NTC`), max **4.450** (B.Cu `GND`), In1 `/TS_NTC` at y 3.773, the `TH1` plate via at (43, 4) dead centre. Margins after the cut: **≥ 0.30 mm**.
- **Cost:** the plate lost 27 % of its area, so its spreading resistance to the cell rises **≈33 → ≈45 K/W** — still two orders below bare 0.260 mm PI. The `TH1` ↔ pouch 10 °C step test (open item) is what proves the contact.
- **The owner re-routed** the two `BAT1` fall-outs from the pitch change (the `5V` feed + via off pad 1, the (39.0, 4.5) GND via off pad 2) and refilled; **`R17` is gone** from the board with its two unrouted pads. **PCB DRC 0 violations / 0 unconnected.**
- Board **52 footprints / 216 pads / 504 segments (396.3 mm) / 75 vias / 163 zones**, `6BD25F84…`, 596,124 B.
- Tongue **width** is not a `const RING` key — the viewer draws only the 6.00 mm length (`sync_pcb.py`'s `TONGUE_LEN`), so only `ring-viewer/README.md` needed a note.

### 2026-11-22 — BAT1 pads moved to the cell's real 3.3 mm tab pitch

- **Measured on the delivered CT 150732:** tabs **~1.5 mm wide, ~1.8 mm gap, ~2.2 mm long** → **3.3 mm centres**. The board had **4.5 mm**. A 1.2 mm splay on a 2.2 mm tab is a tab-to-pouch short waiting to happen, so the pads moved.
- **What changed:** pad 1 (`3.8V`) y **1.75 → 2.35**, pad 2 (`/BAT-`) y **6.25 → 5.65** (pair centre stays 4.0, so the cell stays on the strip centreline), pads still 2.0 × 2.0 (a 1.5 mm tab covers 75 %), inter-pad gap **1.3 mm**. The tab `F.Fab` rects, the courtyard and the two `3.8V` B.Cu track ends moved with pad 1. Library re-synced (`Library.pretty/Battery_Curved_CT150732`).
- **`/BAT-` needed no track:** it connects through the **via inside the pad** at (37.913, 5.471), which at y 5.65 is still inside the pad.
- **DRC is left red on purpose** — the owner routes these:
  1. **5V via + B.Cu diagonal at (37.1256, 3.1412)** → inside the new pad-1 area (y ≤ 3.35). 3 `shorting_items`.
  2. **GND via at (39.0, 4.5)** → clips the new pad-2 corner (38.7–38.74 × 4.65–4.80).
  Plus the pre-existing **teardrop-fill class** (GND/`/BAT-` teardrops vs the 1.8 V microvias; a *Fill All Zones* clears them) and `R17`'s 2 unrouted pads.
- Board 53 footprints / 220 pads / 493 segments (395.1 mm) / 77 vias / 153 zones, `8C8CACC7…`, 557,547 B.
- **Resolved the same day:** the owner re-routed both conflicts and removed `R17` — **DRC 0 / 0** (see the tongue entry above).

### 2026-11-22 — no on-board charge inhibit: the dock does it

- **Decided:** charge control lives on the **dock**, not the ring. The dock connects over BLE, reads `CHG_STAT` (U7.19) and `VBAT_SENSE` (U7.20, `R1`/`R2` divider) and simply **stops supplying 5 V at ~80 %**. Partial charge is also the better cycle-life policy, and it needs no new part on the flex.
- **`R17` / `TS_INHIBIT` were added to the schematic and removed again the same day** (a 1 kΩ from `U7.6`/PC05 to the `TS` node would have let firmware force the charger to "too hot"). Reverted: `U7.6` is a spare no-connect, `R17` does not exist, schematic back to `DBD9CA4B…` / 399,963 B, ERC 0/0/0.
- **Why the dock-side route is sound:** `CHG_STAT` is open-drain with a pull-up (readable in all three states: charging / done / undocked), `VBAT_SENSE` is a 1.5 M/1 M divider with 100 nF (1.5 µA, τ = 0.15 s — fine for an 80 % decision), and cutting the 5 V input to `U1` is a clean stop (the charger has no latch, `Q3` blocks any reverse path). What it does *not* protect is a hot cell — that stays with the NTC on `TS`.

### 2026-11-22 — fiducials tried on the flex, then removed (panel carries them)

- **Added, DRC-clean, then removed:** three 0.5 mm / 1.0 mm-opening fiducials (`FID1` F.Cu 1.20/7.00, `FID2` B.Cu 1.00/7.00, `FID3` B.Cu 41.00/3.75) went in, passed DRC 0/0 and were taken out again the same day.
- **Why they were at the antenna end:** a full-grid scan (0.1 mm, both sides, copper + component bodies) found **no spot near `J1` or the BAT pads** with the 0.6 mm clearance a 1 mm opening needs — that area is crossed by the `3V`, `/TS_NTC` and `/5V_IN` runs, and the only "free" point there sits under `SW1`'s body. The antenna island and the tongue back were the only real room.
- **Why they are gone:** `FID1` would have been *floating copper on the same layer as the radiator, 5 mm from its edge* — legal (outside the x 0–5.5 / y 0–2.6 keep-out) and worth `< 0.1 dB`, but not worth carrying for a reference the panel can provide. The assembly is done on a carrier anyway, so the **3 global + per-side local fiducials belong on the panel frame**; `Library.pretty/Fiducial_0.5mm_Mask1mm{,_B}.kicad_mod` stay in the library for when a panel is drawn.
- Board back to 52 footprints / 216 pads / 493 segments (394.7 mm) / 77 vias / 163 zones, DRC **0 / 0**.

### 2026-11-22 — D3 moved off the edge, project minimums tightened to the process

- **`D3` (RGB LED) 0.15 mm inboard:** y 7.0344 → 6.8844, so the 1.7 mm body now ends **0.266 mm** from the board edge (was 0.116 mm, i.e. inside the ±0.1 mm edge tolerance). Its four pad tracks moved with it, and the `Net-(D3-GA)` layer-change via went 0.10 mm west (8.677 → 8.577) because the BA pad's corner was only 0.076 mm from it before the move — a 0.15 mm drop would have shorted them.
- **Project minimums:** `min_track_width` 0.05 → **0.075** and `min_clearance` 0.1 → **0.075** in `ring.kicad_pro`, so DRC now enforces the fab's actual capability instead of the board's habit.
- **Bend-transition vias: no change, by decision.** The three (23.848, 34.533, 34.620) sit in the *trimmed-back solid copper* — the mesh trims are 24.14 and 34.48 — not in a mesh band, and each is a junction via whose neighbours are already at the clearance limit (`/5V_IN` at 23.85; `R11`/`U8.V-` at 34.6). The rule the design follows (**no barrel inside a *mesh* band**) is met; see `audit1.md`.
- **DRC 0 violations / 0 unconnected** after the move and with the new floors; zones refilled. Board `BCF2566C…`, 595,785 B, 493 segments / 394.7 mm, 77 vias (40 through + 37 microvia), 163 zones.

### 2026-11-21 — J1 duplicated onto F.Cu (two-sided pogo contacts)

**The dock pads now exist on both faces**, so the ring can be powered from either side.

- **Same footprint, same pad numbers**: `J1` (`Library:PogoPad_2x24`) carries pad **1** (`/5V_IN`) and pad **2** (`GND`) on B.Cu *and* the same two on F.Cu, 2.4 mm circles, 4.4 mm pitch, mask-open, no paste. The netlist is unchanged (one pin, two pads) and the schematic needs no edit.
- **F.Cu pair offset 0.15 mm to the left** (global x 29.177 vs 29.327). Coaxial would have violated the 0.075 mm rule twice: 0.073 mm to the `/TS_NTC` run at x 30.64 (pad 1) and 0.085 mm to the `3V` run (pad 2). At 29.177 the worst gap is 0.17 mm.
- **Layer tie**: pad 1 gained a **0.6/0.30 through via** at (29.177, 1.805); pad 2 already had a GND via at its centre (29.327, 6.205), which is inside the offset F.Cu pad. Vias sit inside pads, so the fab's `filling yes` + `capping yes` keeps the contact surface flat for the pogo.
- **Library synced** (`Library.pretty/PogoPad_2x24.kicad_mod` now has 4 pads) → **DRC 0 violations / 0 unconnected**, zones refilled so the new via gets its In1 antipad.
- Watch the mask: both sides now have a 2.4 mm aperture at the same place, i.e. bare ENIG on the outer face too. That is the point of the change, but it is the skin/dock side on *both* faces.

### 2026-11-21 — antenna ground: B.Cu land + 9-via fence, bend-1 comb removed, feed ribbon added

**The antenna island now has a second ground layer, stitched, and the feed's mesh crossing was fixed with a solid ribbon.**

- **In1 ribbon under the `/ANT` run:** x 4.50–8.45, y 7.28–7.78, **0.50 mm wide**, zone priority 12 (fills over the hatch, mesh fills around it), 0.22 mm to the edge. The run crossed bend 1 over the 0.75 mm mesh windows, where its local Z0 was ~260 Ω; a cascade gives **−9.8 dB without the ribbon, −20.9 dB with it** (Zin 44.6 − j6.7, VSWR 1.20). In1 is 0.037 mm from the neutral axis (~0.21 % one-time strain) and the strip is 0.5 mm of 8 mm — a ribbon sized to the field footprint, not a plate.

- **B.Cu land:** 4.35 × 1.50 mm solid at x 0.30–4.65 / y 2.85–4.35, `GND`, **B.Mask opened** so a copper-foil ground extension can be soldered to it. **6.5 mm².**
- **Via fence, two rows:** **9 microvias 0.30/0.10 In1 ↔ B.Cu** — 3 at y 2.95 (x 0.60 / 1.70 / 3.15, **0.35 mm from the keep-out edge**, in the gaps the π pads and the feed diagonal leave) and 6 at y 3.95 (x 0.60 … 4.35, 0.75 mm pitch ≈ λg/100). Johanson asks for exactly this ("ground vias highly recommended"; the 2006 layout note says to tie the ground edge around the feed to the other ground layer with many through holes).
- **The comb is gone again:** a 2.35 mm spine+teeth tail to x 7.00 was built first and removed in the same session. It carried no vias and no RF benefit — **In1 shields B.Cu wherever the plane exists**, so B.Cu only earns its place at the plane **edge** and as a **solder land**. Keeping the land inside x ≤ 4.65 also keeps all B.Cu copper out of bend 1 (4.65–8.47, 51.4°), which is the whole point of the In1 mesh.
- **Why not fill the rest of the island with B.Cu:** it would be inert copper (In1 is 38 µm under F.Cu and solid there, B.Cu is 75 µm below In1), and B.Cu is the bore/skin side — any added mask opening is exposed metal against the finger. The counterpoise is set by the board's extent (39 × 8 mm of In1), not by a second layer over existing plane.
- **Zones refilled.** This cleared **two stale `/TS_NTC` teardrop fills** at x ≈ 16.2 that had been filled before the 3V trunk moved closer (clearance 0.0625 mm against the 0.075 rule). The refill clips them correctly; it does not change the In1 12-zone structure or any track.
- **DRC: 0 violations / 0 unconnected** (77 vias: 41 through + 36 microvia, 469 segments / 381.6 mm, 162 zones).
- **Feed impedance** — new `code/rf-sim/` (2-D FD Laplace + energy method, validated to **2.8 %** against Hammerstad/Jensen): F.Cu 0.075 = **47.7 Ω** (εeff 2.84, coverlay on), In2 0.075 = **42.3 Ω** (2.54), one In1 mesh window = **262 Ω**, keep-out stretch = **156 Ω**, π-match pad 0.875 × 0.95 = **8.3 Ω**. Widening the trace is counter-productive (0.100 mm → 40 Ω); 50 Ω would need ≈0.070 mm on F.Cu and ≈0.055 mm on In2, both under the 0.075 mm process floor. `feed_cascade.py` turns the sections into **−20.9 dB as built** (it was −9.8 dB before the ribbon) — see §7 for how to read the per-section table.
- **Tool timeouts:** every solve is bounded by a residual target **and** an iteration cap **and** a wall-clock deadline; `run_impedance.py` runs each case in its own process, kills it on overrun and has an overall budget. See `code/rf-sim/README.md`.

### 2026-11-21 — GND islands stitched (solid flats + hatched bends kept), D3 3D model fixed, library footprints re-synced

**The In1 pour stays 12 separate zones — solid on the flat islands (antenna block, MCU island, Y1, charger island) and 45° hatched at the six bend bands — and three stitches now tie them into one GND.**

- **Why they were apart:** each piece is its own zone, and KiCad anchors the hatch grid to **each zone's own bounding box**, so at a band edge the strips of the hatched piece land in the gaps of the solid neighbour. That left **four electrical islands** and three DRC items: the `L3` island (`via 4.0, 4.775` vs `C7.2`), `C10.2` vs the F.Cu GND at (28.88, 5.76), and the charger island's own split.
- **Stitches added (all GND, no refill needed — same-net copper just merges):**
  1. **In1**, 0.15 mm, (4.000, 4.775) → (9.000, 4.775) — carries the `L3`/`C7` island across the 4.81–8.39 bend band.
  2. **B.Cu**, 0.15 mm, (23.612, 5.455) → (28.600, 5.455) + a 0.60/0.30 via at (28.600, 5.455) into the next solid piece — carries `C10`'s GND across the 24.23–27.87 band.
  3. **F.Cu**, 0.15 mm, (37.600, 3.550) → (37.600, 4.300) with **0.30/0.10 microvias (F.Cu→In1)** at both ends — bridges the charger island's two solid halves, which the `/TS_NTC` In1 track at y = 3.91 otherwise cuts apart.
- **Result: DRC 0 violations / 0 unconnected** (was 0 / 3), with the pour still solid where the antenna and Y1 sit and still meshed in the bends.
- **D3 3D model:** the vendor STEP is an 11-solid assembly, 0.95 × **2.99** × 0.95 mm with its origin at mid-height, so it sank 0.475 mm through the board and stuck 1.4 mm out. Replaced with `kicad/lib/3D/B3SK3RGB-F6C0001HOU1930.wrl` — a 0.95 × 0.95 × 0.65 mm body box, bottom at z = 0 (same convention as `APA104_1010.wrl`). The STEP stays in the library for anyone who wants to strip the carrier in CAD.
- **Library sync:** `TP2`, `J2` and `J1` were flagged `lib_footprint_mismatch` (properties edited on the board after the library copies were written; `PogoPad_2x24` was still in the old 20240108 format). All three were rewritten from the placed footprints with KiCad's own `pcbnew.FootprintSave`, so the library now *is* the board.

### 2026-11-21 — ideal-diode OR and ship mode removed

**The power path is now the simple one: dock → charger → cell → LDO → everything.**

- **Removed:** `U2`, `U3` (LM66100 ideal diodes and their `C5`/`C6` OR input), `U9` (TPS22916 load switch) and `C19`, plus the nets **`/LDO_IN`**, **`3.8V_SW`** and **`/PWR_EN`**. `U7.6`/PC05 goes back to a no-connect; block titles 4 and 13 are deleted from the schematic (numbering now skips both).
- **Merged:** the LDO input and the cell node are one net, `3.8V` — `U4.3/.4` (IN/EN), `C5`, `C6` and the fuel-gauge divider `R1` now hang directly on `U1.A1`/`BAT1.1`. `3V` and everything behind it are unchanged.
- **What is lost, accepted by the owner:** load-sharing (the system now runs off the cell even while docked, so charge current is shared with a ≈3–7 mA load and the IR burst), the seamless dock/undock switchover, the dock-powered "runs with no battery" guarantee, the `/PWR_EN` ship-mode latch, and 1.7 µA of idle (the R1 divider now always draws).
- **What is kept:** `Q3` reverse-polarity blocking (now the only reverse protection), `DZ1` ESD/clamp behind it, `U1` charging, `U8`/`Q2` cell protection.
- **Emergent behaviour worth knowing:** with the OR gone the LDO is fed through `U1`'s pass FET when docked, so a **missing or protection-tripped cell still runs the board from the dock** at the CV voltage (4.2 V) — but only until the charger's **10 h safety timer** terminates, after which the board loses power. A *dead but connected* cell (2.8–3.0 V) browns the LDO out until it charges past ≈3.1 V.
- **Reverse current:** the BQ25101's 75 nA battery leakage means it blocks BAT→IN, so the pogo pad stays dead when undocked and `Q3` stays off.
- **Verified:** ERC **0 / 0 / 0**; netlist `3.8V` = `BAT1.1`, `C4.1`, `C5.1`, `C6.1`, `R1.1`, `R11.1`, `U1.A1`, `U4.3`, `U4.4`; `5V` and `/5V_IN` unchanged; board pads match pad-for-pad apart from the pre-existing `U5.4`/`U5.12`; DRC **29 / 22** (down from 31 / 23 — the merged nets removed several clearance items).

### 2026-11-21 — section 14: single orange LED → common-cathode RGB (B3SK3RGB)

**Two parts became four: the indicator is now a 4-pin RGB chip with one resistor per channel on `U7.24`/`U7.25`/`U7.26`.**

- **Removed:** `D3` / `R14` of the 20-minute-old single-LED version (`APHHS1005SECK` 0402 orange + 470 Ω) with `/LED` and `Net-(D3-K)`.
- **Added:** `D3` **Harvatek B3SK3RGB-F6C0001HOU1930** (0.95 × 0.95 × 0.65 mm, common cathode, 4 × 0.4/0.4 mm pads, 140°, λdom 621/530/471 nm, Vf 1.9/2.5/2.5 V typ, Iv 28/37/7 mcd at 5/2/2 mA, Pd 24.4 mW) with **`R14` 270 Ω (red), `R15` 470 Ω (green), `R16` 430 Ω (blue)**, all 0201: `/LED_R`/`/LED_G`/`/LED_B` from `U7.24`/`U7.25`/`U7.26` through the resistors to anodes 2/3/4, common cathode (pin 1) to `GND`.
- **Pin mapping (top view):** 1 = K top-right, 2 = R bottom-right, 3 = G bottom-left, 4 = B top-left — read off the vendor's outline drawing (the "PCB" view in the same datasheet is the mirrored, bottom-side view).
- **Resistor sizing:** the 3.0 V rail leaves only ~0.5 V for G/B, and the Vf bins span 2.1–3.1 V, so each value is the largest that keeps its channel inside I_F at the **low-Vf corner** (red 4.5 < 5 mA, green 1.8 < 2, blue 2.0 ≈ 2). The datasheet's own 5/2/2 mA point would need ≈200 Ω and would overdrive a low-Vf unit 2–3×. Blue is weak by part design (7 mcd at 2 mA), so white reads warm — fix in firmware duty, not with a smaller resistor.
- **Library:** new `Library:LED_B3SK3RGB` (4 pads 0.4 × 0.4 at ±0.4, body 0.95 × 0.95, F.Fab pin-1 chamfer + `K`), and the supplied `B3SK3RGB-F6C0001HOU1930.step` copied to `kicad/lib/3D/`. Symbol is KiCad's `Device:LED_KRGB` (pin 1 = K, 2/3/4 = R/G/B), which already matches the vendor numbering.
- **Verified:** ERC **0 / 0 / 0**; netlist `/LED_R` = `U7.24`+`R14.1`, `Net-(D3-RA)` = `R14.2`+`D3.2`, and the same shape for G and B, `D3.1` on `GND`; board pads match pad-for-pad (only the pre-existing `U5.4`/`U5.12` gaps); DRC 31 / 23 (up from 19 — the six new nets are unrouted).

### 2026-11-21 — section 14: APA-104 RGB → one APHHS1005SECK orange LED

**The addressable RGB LED and its driver are gone; the indicator is now one 0402 LED and one resistor straight off a GPIO.**

- **Removed:** `D2` (APA-104-1010), `Q4` (DMG1012UW), `R13` 10 kΩ, `R15` 100 Ω, `C20` 100 nF, and the nets `/LED_EN`, `/LED_DIN`, `Net-(D2-DIN)`, `Net-(D2-GND)`, `Net-(Q4-G)`. No more `3.8V_SW` tap, low-side FET, DIN damping, the 0.7 × VDD = 2.94 V VIH check, or the `DOUT` no-connect. **`U7.28` and `U7.29` are no-connects again.**
- **Added:** `D3` **Kingbright APHHS1005SECK** (1.0 × 0.5 × 0.5 mm, 0402, λdom 605 nm, 120°, Iv 220 mcd typ at 20 mA, Vf 2.1 V typ / 2.5 V max) with `R14` **470 Ω 0201**, from **`U7.24` (PA03)** to `GND`: `/LED` = `U7.24` + `D3.2` (anode), `Net-(D3-K)` = `D3.1` (cathode) + `R14.1`, `R14.2` = `GND`. **≈2.1 mA, ≈25 mcd**; `330 Ω` → 3.1 mA, `1 kΩ` → 1.1 mA on the same land.
- **Pin check:** `PA03` is a plain GPIO with the usual reset state and drive — its only alternates are `SWV` / `TDO` / `TRACEDATA0`, so the cost is the **SWV trace channel, not SWD** (PA01/PA02). It was already a no-connect, so nothing was displaced.
- **Schematic:** the block is now `14. Indicator LED (D3, R14)`; `Device:LED` is embedded in the file (pin 1 = K, pin 2 = A — the same numbering Kingbright prints) with MPN / Datasheet / Description properties. The new net enters the block through a `LED` label, exactly like the old `/LED_DIN`.
- **Library:** new `Library:LED_APHHS1005SECK`, built from the **Kingbright/SnapEDA KiCad part** (`APHHS1005SECK.zip`): vendor land **0.7 × 0.5 mm pads at ±0.45 mm, 0.2 mm gap**, body outline and ±1.05 courtyard from the vendor file. Two deliberate changes: the mask is on the pads (SnapEDA drew it as two polygons leaving a **0.1 mm mask web** between them — too fine for a coverlay), and the polarity dot sits inside the courtyard at −0.75 on F.Fab instead of at −1.8 outside it.
- **Board:** the five old footprints deleted with their `(path)` links; `D3` at (21, 10.2) and `R14` at (18, 10.2), F.Cu, provisional row, no copper. `U7.24` → `/LED` (pintype `bidirectional`), `U7.28`/`U7.29` → `unconnected-(U7-PA0x-PadNN)` with `bidirectional+no_connect`.
- **Verified:** ERC **0 / 0 / 0**; netlist pad-for-pad against the board (only the pre-existing `U5.4`/`U5.12` gaps); DRC **31 / 19**, i.e. the five section-14 unconnected pairs and the `3.8V_SW`/`GND` stubs that fed `D2`/`C20` are gone (25 → 19), replaced by `/LED` and `Net-(D3-K)`.

### 2026-11-21 — 0.30 mm retired, Power class → 0.15 mm

**No track on the board needs 0.3 mm, so none has one any more.**

- **Rule:** `ring.kicad_pro` → `Power.track_width` **0.30 → 0.15**; the width picker now lists `0.05 / 0.075 / 0.15 / 0.30`; and `3.8V_SW` + `/BAT-` were added to the class (the pattern `3.8V` never matched `3.8V_SW`, which §7 had flagged as a known deviation).
- **Applied:** all **179** 0.3 mm segments rewritten to **0.15** (`3V` 58, `GND` 63, `1.8V` 28, `3.8V` 13, `/LDO_IN` 9, `5V` 6 = 135.4 mm → same length, 0.15 mm wide), and the two stray 0.3 mm `/VBAT_SENSE` fan-out stubs to 0.075. Board widths are now **0.075 (261) / 0.15 (177) / 0.20 (9)** with no 0.3 anywhere.
- **Why it is safe:** the worst current on the board is the **56 mA / 20 %-duty IR burst**, cap-supplied by C7; the rails are ≤70 mA even docked (10.15 mA charge + system). 0.15 mm of 18 µm copper is 0.064 Ω per 10 mm and **0.373 A** at a 10 °C rise; the longest path (`3V`, 29.8 mm) drops 11 mV at 60 mA instead of 6 mV. **0.075 was rejected** only for `3V`: ~85 % of that trunk is on **12 µm** In1/In2, where 0.075 mm is 0.082 A at 10 °C — fine at 20 % duty, but no margin.
- **Side effect:** the three `GND`-to-`U3.3` clearance hits at 0.0743 mm behind the OR are gone (narrower track), DRC count 34 → 31.

### 2026-11-21 — `/PWR_EN` moved from `U7.25` (PA04) to `U7.6` (PC05)

**Same signal, different pin — both are plain GPIOs on the BG27, so nothing electrical changes.**

- **Why the pins are interchangeable:** the EFR32BG27 QFN40 pin table lists **pin 6 = PC05, GPIO** and **pin 25 = PA04, GPIO**. Both reset to the same state (input, output disabled, no pull), both are push-pull-capable on the same `GPIO` peripheral, and both are set/cleared through the same `DOUT`/`DOUTSET`/`DOUTCLR` registers. The differences are only the port (`GPIO_PC` vs `GPIO_PA`, i.e. drive strength and slew live in `GPIO_PC_CTRL` rather than `GPIO_PA_CTRL`) and the alternate-function mix — PA04 can also be an analog input, PC05 cannot. So the C19 hold through reset and the U9 750 kΩ pull-down behave exactly as before, and firmware becomes `gpioPortC`, pin **5**, instead of `gpioPortA`, pin **4**.
- **Schematic:** the `PWR_EN` trunk that left `U7.25` at y = 102.87 is re-fed from `U7.6` — a 1.27 mm stub right from PC05, a vertical at **x = 273.05** down to the old trunk row, and the old horizontal from x = 273.05 to the label/`302.26` (uuid kept). The no-connect on `U7.6` is gone and a new one sits on **`U7.25`**, in the pin-25 position of the no-connect block.
- **Board:** `U7.6` takes `/PWR_EN` (pintype `bidirectional`, the stale `+no_connect` cleared) and `U7.25` becomes `unconnected-(U7-PA04-Pad25)` (`pintype bidirectional+no_connect`). The pad-25 fan-out is gone — its 0.425 mm stub, the 45° leg to the In2 microvia, that microvia (it sat **0.006 mm** from pad 25, so leaving it would have shorted the two nets) and the 3 teardrop zones they owned. The rest of the trunk (In2 → B.Cu, 2 vias, the U9/C19 ends) is untouched, so it now stops at **(9.5, 3.54)** as a stub for the user's `U7.6` route.
- **Verified:** ERC **0 / 0 / 0**; netlist `/PWR_EN` = `C19.1` + **`U7.6`** + `U9.B2`; board pads match the netlist pad-for-pad; DRC **21 errors / 19 unconnected** = the previous **20 / 18** plus exactly one `track_dangling` (that stub) and one unconnected item (`U7.6` → stub). Nothing new mentions a short, clearance or mask bridge.

### 2026-11-19 — `R5` / `/NTC_BIAS` removed

**The 1 MΩ `PD01` tap is gone; the charger's TS node now goes straight to the ADC.**

- **Schematic:** `R5`, its two half-wires, the `NTC_BIAS` label and the long `/NTC_BIAS` run that crossed the sheet at y = 133.35 into **U7.39 (PD01)** are deleted. **PD01 is a no-connect.** `U1.TS` ↔ `TH1` ↔ `U7.40 (PD00)` is untouched, and section 3's title no longer lists `R5`.
- **Board:** `R5`, its 6 tracks and 2 vias (one in-pad) and 5 teardrop zones are deleted. The `/TS_NTC` track that used **`R5.2` as a pass-through** was re-terminated at **(15.5937, 0.6641)** so the charger/ADC node stays continuous; `U7.39` now carries `unconnected-(U7-PD01-Pad39)`.
- **Why it is safe:** the charger's TS bias — **30 µA** with charging disabled, **50.5 µA typ** while charging — through TH1's 10 kΩ keeps the node at ≈0.3–1.4 V over the whole window, and the pin clamps at **1.9–2.0 V**. Nothing on the net can approach 3 V, even with the thermistor open.
- **Cost:** one pin (`PD01`), one 1 MΩ part, one net. Nothing else changes electrically.
- **Also:** section 9's title now ends `(ANT1, L1, L3, C12, 0603)` — the whole π network is 0603 (1608 metric) on the schematic and on the board (`L_0603_1608Metric` ×2, `C_0603_1608Metric`, 0.875–0.9 × 0.95 mm lands at ±0.775–0.7875), so no 0402 parts are left in it to hand-place.
- **Verified:** ERC **0 / 0 / 0**; netlist `/TS_NTC` = `TH1.1` + `U1.B1` + `U7.40`; board↔schematic pad diff clean apart from the pre-existing `U5.4`/`U5.12`; DRC **20 errors / 18 unconnected**, identical to the 2026-11-18 run — the only `/TS_NTC` mention is the pre-existing Q3-pad clearance.

### 2026-11-18 — indicator LED (section 14) + π-match starter values

**Section 14 joins the schematic.** One configurable indicator: `D2` **APA-104-1010** (SparkFun, 1.0 × 1.0 × 0.4 mm, 5 mA, VDD 3.7–5.5 V) powered from `3.8V_SW`, switched low-side by `Q4` **DMG1012UW** — the same SOT-323 N-FET as the IR driver — with `R13` 10 kΩ gate series, `R15` 100 Ω DIN series and `C20` 100 nF. `/LED_EN` (U7.28 / PA07) and `/LED_DIN` (U7.29 / PA08) replace the two no-connects those pins used to have; `D2.DOUT` is a no-connect. Firmware caveats are in §6 *Indicator LED*: tri-state DIN while the FET is off, and **VIH = 0.7 × VDD = 2.94 V** at a full cell against a 3.0 V GPIO — 60 mV of margin to check on the first article (VDD min 3.7 V rules out running it from `3V`).

- **New library parts:** `kinesis_smart_ring:APA104` (4-pin symbol, 10.16 × 10.16 body, `GND`/`DIN`/`VDD`/`DOUT`), `Library.pretty/APA104_1010.kicad_mod` (pads 0.30 × 0.37, pin 1 top-left, dot on F.Fab) and `lib/3D/APA104_1010.wrl`.
- **Board:** the five footprints were generated from the project libraries with `(path "/<symbol-uuid>")` links and the nets the netlist actually names — `/LED_EN`, `/LED_DIN`, `Net-(D2-DIN)`, `Net-(D2-GND)`, `Net-(Q4-G)`, `3.8V_SW`, `GND`, `unconnected-(D2-DOUT-Pad4)`. They are **not placed or routed**: the row at y = 10.2 is provisional (item 12).
- **Board ⇄ schematic agreement** was checked by exporting the schematic netlist and diffing every pad against the board; the only mismatches are the pre-existing `U5.4` / `U5.12` gaps.
- **π match populated.** `L1` 3.9 nH, `C12` 1.0 pF, `C11` → **`L3`** 2.7 nH (now `Device:L` on `L_0603` land) — Johanson's evaluation-board values for the 2450AT18A100, DNP flags cleared. `L1`'s reference/value text angles were fixed at the same time; they were rendering vertically over each other.
- **Verified:** `kicad-cli sch erc` **0 / 0 / 0**; `kicad-cli pcb drc --severity-all` gives **20 errors + 18 unconnected** — the 20 are byte-identical to the pre-change board and **none mentions a new part**, the unconnected count went 9 → 18 with exactly the nine section-14 ratsnest lines; section 14 was rendered from the PDF and read back for text collisions.

### 2026-11-17 pivot — 4 mm snap dome → OMRON B3U-1100P

The 4 mm metal dome is replaced by the **real part, OMRON B3U-1100P** (ultra-small tactile switch,
**top-actuated**, 3.0 × 2.5 × ≈1.6 mm, three terminals including a ground tab). The shell presses from
above, so the top-actuated part is the only one that works; the side-actuated **B3U-3100P**
(`C6748648`) has the **same land and pinout** but is 3.2 mm tall and pushes sideways. **Correct LCSC
code: `C2680611`** (`B3U-1100P`, no boss) — *corrected 2026-11-30, the BOM had shipped `C6748648`.*

- **Vendor CAD, not the KiCad-library footprint.** `B3U_1100P.zip` (SnapEDA) supplies all three files:
  `SW_B3U-1100P.kicad_mod` → `lib/Library.pretty/`, `B3U-1100P.step` → `lib/3D/`, and the symbol →
  `kinesis_smart_ring:B3U-1100P`. Land: **pads 1/2 0.8 × 1.7 at x ±1.7**, **pad 3 0.8 × 1.1 at (0, 1.65)**,
  0.102 mm mask margin, **no 0.8 mm boss hole** — the KiCad library part (`SW_SPST_B3U-1100P-B`) drills one
  and puts pad 3 at y 0.82.
- **Pads → nets:** **1 = `/TOUCH_INT`** (east, +1.70), **2 = `GND`** (west, −1.70), **3 = `GND`** (ground tab,
  +1.65 y). Same electrical function as the dome: active-low into U7 PC02 with the internal pull-up.
- **Placement:** `SW1` stays at the dome centre **(21.94, 5.80)**, rot 0. Body x 20.38–23.50, y 4.49–7.11 —
  **1.17 mm** of clear board to U5's body, courtyard gap **0.63 mm**. The "courtyard overlap with U5" noted
  against the provisional KiCad land does not exist with the vendor land; no placement compromise is needed.
- **3D:** `${KIPRJMOD}/../../../lib/3D/B3U-1100P.step` in both the library and the board footprint. SnapEDA
  exports it **Y-up**, so the model block carries **`(rotate (xyz -90 0 0))`** with a zero offset — the body
  seats on F.Cu, the actuator points up and the ground tab lands over pad 3. The KiCad library's own
  `SW_SPST_B3U-1100P.step` is a different model and is not used.
- **Schematic:** `SW1` is the vendor symbol at **(175.26, 82.55)**: pin 1 on the existing `/TOUCH_INT` wire at
  (187.96, 82.55), `#PWR075` moved onto pin 2 at (162.56, 82.55), and **`#PWR076` added** on pin 3 at
  (175.26, 95.25). ERC **0 / 0 / 0**; `sch export netlist` gives `SW1` → `Library:SW_B3U-1100P`, pin 1 on
  `/TOUCH_INT` with `U7.3`.
- **No dome retainer or cover tape** is needed any more — the switch is a normal reflow part, pressed by the
  shell. The ENIG gold contact note from the dome is moot, and pad 3 now *is* a ground terminal.
- **C13 was restored on the way (fixes a 2026-11-15 regression).** The dome pivot had written the dome block
  into **C13's** footprint instead of C20's: the board's block still declared `Library:C_0402_1005Metric` and
  `Value 10uF`, but carried the dome's geometry, so **C13 (10 µF, `1.8V`) disappeared from the board while the
  schematic kept it** — 52 footprints still counted, because the dome replaced it one-for-one. It is back at
  **(12.136, 6.520, −90°)** from `ring.kicad_pcb.bak-pre-dome`; its `1.8V` and `GND` tracks were never removed,
  so it reconnects with no routing change. This is the one item to confirm in the next DRC.
- **`SW1` LCSC code corrected in the BOM (2026-11-30).** The shipped `ring-bom.csv` carried `C6748648`
  (= `B3U-3100P`, side-actuated, 3.2 mm) next to the `B3U-1100P` MPN. Omron's drawings (A162-E1-03,
  pp. 2–3) give **identical pads and pinout** for both — 1/2 = 0.8 × 1.7 at x ±1.7, 3 = 0.8 × 1.1 at
  y 1.65 — so the wrong part would solder down and even switch, but it is **1.6 mm too tall and
  actuated from the side**. Package BOM and the symbol's `LCSC` field now read **`C2680611`**; the `-B`
  boss variants (e.g. `C4364316`) stay excluded because this land has no boss hole.
- **`L3` MPN replaced (2026-11-30).** `LQW18AN2N7C00D` does not exist — Murata's 0603 `LQW18AN`
  ranges jump **2.2 → 3.3 nH**, so the schematic had been carrying a phantom part number since
  2026-11-18 and the line had no LCSC code. Owner authorised **`LQG18HN2N7S00D` = `C162551`**
  (0603, 2.7 nH ±0.3 nH, Q 12 @100 MHz, SRF 6 GHz, 1 A, 3 671 in stock). Same value on the same
  `L_0603_1608Metric` land, so **no board change and no netlist change**; schematic `MPN`/`LCSC`
  and the package BOM row were updated the same day. It is a multilayer part, so Q is below the
  wire-wound `LQW18AN` family — acceptable here, since 2.7 nH 0603 is not made in that family. The
  same edit also re-stamped the board file's `MPN`/`LCSC` properties (and `SW1`'s stale `C6748648`),
  so the pinned board hash moved to **`5D2AB08F…`** / 595,256 bytes — **properties only, no copper,
  no footprint geometry, DRC re-run 0 / 0**, and the gerbers/CPL in the package are unchanged.

**Routing is deliberately left open (the user fans out):**

- **SW1.1** has no copper — route it from the `/TOUCH_INT` net at (19.821, 6.779) across to (23.64, 5.80).
- **SW1.2** already touches the existing `GND` via at **(20.512, 5.088)** — its ring stands 0.17 mm proud of
  the pad's east edge, so the pad is connected as placed, but paste can wick down that barrel; tent it or
  omit the paste sliver there if the joint is starved.
- **SW1.3** (ground tab) has no via or track yet — one via to the In1 `GND` island is enough.
- The old `/TOUCH_INT` stub ends **(19.821, 6.779)**, i.e. **0.02 mm** outside SW1.2's pad box, so it will read
  as a clearance error until it is pulled back. Nothing in the dome's centre-pad ring exists to connect to now.

### 2026-11-18 — Q3: series P-FET reverse-polarity pass

The `5V` net sat **upstream of the OR**, so a reversed dock reached `DZ1`, `C1`/`C2` and `U1.A2` at
−0.7…−1.1 V; `U2`'s −6 V RPP only covered what was behind it. `Q3` now sits **ahead of DZ1 and U1**.

- **Topology:** P-channel **drain to the pad**, **source to the load**, **gate to GND**. The body diode
  (drain → source) carries the inrush, then the channel turns on (Vgs ≈ −4.3 V) and bypasses it. On a
  reversed input Vgs = 0, so the channel is off and the body diode is reverse-biased — it blocks.
- **Part:** onsemi **NTS4173PT1G** — **−30 V** Vds, **±12 V** Vgs, Rds(on) **200 mΩ max at −4.5 V**,
  SOT-323, pinout 1 = G / 2 = S / 3 = D. At the ≈10 mA charge current that is **≈2 mV** of drop.
  The symbol `kinesis_smart_ring:NTS4173PT1G` and the `Library:SOT-323_SC-70` land were already in the
  project library. **LCSC code is `TBD`** — this is not an LCSC line, so pick a sourced equivalent before
  ordering.
- **Schematic:** `Q3` is inline in block 1 — `J1.1 → /5V_IN → Q3.3`, `Q3.2 → 5V`, `Q3.1 → GND` via a new
  `#PWR077`, and `#FLG028` moved onto the remaining rail (it needs a junction where it meets the wire).
  ERC **0 / 0 / 0**; the netlist gives `/5V_IN` = `J1.1, Q3.3` and `5V` = `C1.1, C2.1, DZ1.1, Q3.2,
  U1.A2, U2.1`.
- **Board:** `Q3` at **(28.57, 1.80) rot 90** — the only pose in the 3.15 mm charging island whose three
  pads clear every other-net pad, track, via and zone (checked against all of them). D at (28.57, 0.91)
  faces the pogo pad, S at (29.22, 2.69) faces the `5V` tree, G at (27.92, 2.69) faces `GND`.
  The pogo pad's 0.6/0.3 via and both 5 V stubs that hung off it (B.Cu and In1) are deleted, with their
  three teardrop zones, and `J1.1` is reassigned to `/5V_IN`.
- **What the fan-out still has to do:**
  - **`J1.1 → Q3.3`** — the pad is B.Cu only, so this needs a via; the old one is gone.
  - **`Q3.2 → 5V`**, and note the `5V` tree is now **two groups** that used to meet only at the pogo via:
    **B.Cu ending at (29.33, 3.43)** (to C1/C2/U1) and **In1 ending at (29.33, 3.52)** (to U2.1). Feed both,
    or bridge them with a via — a 0.6 mm via at (29.33, 3.48) is blocked today by the `3V` In1 track at
    x 28.95 and by U2's CE track at x 29.04.
  - **`DZ1.1` is unconnected** — its pad used to overlap the deleted via. It belongs to `5V` now.
  - **`Q3.1 → GND`**.
- **Mechanical / layout notes:** `Q3`'s gate pad reaches x 27.695, i.e. **≈0.07 mm past the 27.76 bend
  edge**, and its body sits over the **west edge of J1's 5 V pogo pad** (the dock's pin presses from the
  far side) — check both when the area is re-laid. Teardrops on the three new pads will come back with
  the next *Edit → Teardrops → Add/Update*.
- **ESD trade-off:** the clamp is now behind the FET. A **positive** strike still goes through Q3's body
  diode into DZ1; a **negative** strike is absorbed by Q3 itself (Vds −30 V) instead of by the clamp.
  If the connector-side clamp matters more than DZ1's survival, leave DZ1 on `/5V_IN` and put Q3 behind
  it — then DZ1 is again the sacrificial part on reverse.

### 2026-11-17 — ideal-diode OR fix: CE off GND, onto `/LDO_IN`

`U2` and `U3` (LM66100) had **CE tied to GND**. Per the datasheet that is the *reverse-polarity*
configuration ("CE can be tied to GND so it will not go negative"), and it leaves the chip permanently
enabled — the MOSFET is on whenever CE is below VIN. Reverse-**current** blocking needs **CE = VOUT**
("8.3.2 Always-ON Reverse Current Blocking: by connecting the CE pin to VOUT, this allows the comparator
to detect reverse current flow"). With CE grounded both switches were on, so `/LDO_IN` tied `5V` to
`3.8V_SW` through 2 × 79 mΩ whenever the ring was docked — an unregulated path into the cell, with only
the BQ29702's 130–170 mA OCD in front of it.

- **Schematic:** the two CE-to-GND wires in block 4 are gone (and their junctions). Each CE pin is now
  **wired** to the `/LDO_IN` bus on the right of the block — down at x 90.17 and across at y 38.10 / 60.96,
  joining the bus at (137.16, 38.10) and (137.16, 60.96) with junctions, so no labels are used. ERC
  **0 / 0 / 0**; the netlist puts `U2.3` and `U3.3` on `/LDO_IN` alongside `U2.6` / `U3.6`.
- **Board:** `U2.3` (30.464, 3.355) and `U3.3` (28.215, 7.407) reassigned to `/LDO_IN`. The GND strap
  `U2.2 → U2.3` and the 0.3/0.1 microvia that fed it are gone; **`U2.2` gets its own 0.3/0.1 microvia** at
  (30.464, 4.005) straight into the In1 `GND` plane. `U3.2` keeps its existing GND track to the J1 pogo pad.
- **New copper:** 5 × 0.075 mm F.Cu tracks, both routed **under the package bodies** (the pads are only on
  the perimeter): `U2.3 → (29.036, 3.355) → (29.036, 4.655)` onto the existing `/LDO_IN` node between the
  two parts, and `U3.3 → (29.85, 7.407) → (29.85, 6.107) → U3.6`. Checked geometrically against every
  other-net F.Cu track, via, pad and zone: **nothing closer than 0.075 mm**, and no foreign-net copper
  inside either CE pad. `/LDO_IN` is now **17.3 mm** routed.
- **Teardrops:** the three teardrop zones attached to the removed copper went with it; the new straps and
  `U2.2`'s via have none — run *Edit → Teardrops → Add/Update* before plotting.
- **Reverse polarity is unchanged by this fix.** RPP was already there: the LM66100 stands off **−6 V on
  VIN** and turns off in **≈4 µs**, which is exactly why CE = GND is TI's documented RPP configuration.
  What the fix buys is the OR: the battery no longer back-feeds the dock, and the dock no longer
  back-feeds the cell.

### 2026-11-17 — C7 bulk cap: LDO island → MCU island

`C7` (22 µF 6.3 V X5R 0402, `CL05A226MQ5QUNC`, C105226) moved off the LDO output to the **MCU island**,
next to the IR emitter. This was the user's call after the §10 decoupling discussion — the 40 kHz
arithmetic said the move was not required, but it is harmless, and it puts the burst's reservoir on the
same island as the switch.

- **Placement:** **(8.698, 3.508), F.Cu, rotation −90°** — inside the first island (8.05–16.00), **1.2 mm**
  from `L2` and **directly opposite `R2` on B.Cu**. Pads → nets unchanged: **1 = `3V`**, **2 = `GND`**.
  Board still **52 footprints / 219 pads**; it is now a **top-side** part, so the CPL paste side flips.
- **Distance to the LED:** **6.11 mm** pad-to-pad to `D1` pin 1 (was 21.4 mm from U4). The `3V` tree is
  **67.5 mm** routed (47.7 mm at 0.15, 20.1 mm at 0.075, 12 vias).
- **How it connects:** pad 1 carries a **0.3/0.1 microvia F.Cu → In1** on the pad centre, straight into the
  In1 `3V` tree; pad 2 is covered by the existing **0.6/0.3 through via at (8.912, 4.048)**, whose ring laps
  the pad's east edge by ≈0.22 mm. Both are **via-in-pad**: paste can wick down the barrels, so tent them or
  trim the paste window over those two pads if the joints come up starved.
- **No short to R2 — but check it on the first article.** `R2` pad 1 is **`/VBAT_SENSE`** at the same XY on
  **B.Cu**, i.e. the two parts are stacked back-to-back; the `3V` microvia stops at **In1**, so it never
  reaches that pad. The netlist and a first-article continuity check are the guards here, not DRC.
- **Schematic:** `C7` and its `#PWR010` (3V) / `#PWR040` (GND) symbols sit at **(127.00, 172.72)** inside
  block **6. IR Emitter Drive**, drawn as a vertical 3V–cap–GND branch under `D1`. Block titles updated:
  **5. 3 V LDO (U4, C5, C6, C8)** — it loses "Bulk" and C7 — and
  **6. IR Emitter Drive + Bulk (Q1, R6, R7, D1, C7)**. ERC **0 / 0 / 0**; `sch export netlist` gives
  `C7.1 → 3V`, `C7.2 → GND`.
- **The LDO keeps a local output cap:** `C8` (2.2 µF, 0201) stays at U4's OUT pin, so the regulator is not
  left with 22 µF on 21 mm of trace.

### 2026-11-15 pivot — MTCH112 + TP1 → 4 mm snap dome — **superseded 2026-11-17 by the B3U-1100P**

The capacitive path is removed from the schematic and the board: **U6** (MTCH112), **R10** (4.7 kΩ),
**TP1** (2-pad flex landing) and **C20** (100 nF) are deleted. The replacement is **SW1**, a 4.0 mm
metal snap dome on F.Cu at **(21.94, 5.80)**:

- **`Library:SW_Dome_4mm`** — centre contact pad **Ø1.8 mm** and outer annular contact
  **Ø2.9–3.9 mm** (0.5 mm ring), both **F.Cu + F.Mask, no paste**. The board finish is **ENIG**
  (immersion gold over nickel), so the dome contacts are gold; no separate nickel/gold plating
  step is added. The dome is held by cover tape or a dome retainer and pressed by the shell.
- The centre pad is **enclosed by the ring on F.Cu**, so it must escape through a via; the ring
  can be grounded with vias anywhere on the annulus. Pad 1 = `/TOUCH_INT` (U7 PC02, internal
  pull-up), pad 2 = `GND`. The net name is kept so firmware sees the same active-low input.
- **Y1 and C10 stay under the dome** (accepted 2026-11-15): both are on B.Cu while the dome is on
  F.Cu, so there is no electrical contact; the crystal is under the snap point and the In1 plane
  is restored under the button. Do not add the centre via over Y1 pad 3/4 or C10.
- **Routing is deliberately open** (user will fan out): SW1.1 is unconnected, U5 SDA/SCL lost
  their U6 taps, and the old touch stubs are trimmed. Current DRC: 3 unconnected, 5 dangling
  stubs, no short/clearance at SW1. The `TP1 no copper pour` rule area is removed (a capacitive
  keepout is meaningless for a mechanical dome).

**The old U6 text below is kept as history and is superseded by this pivot.**

### U6 — MTCH101 → MTCH112 (2026-11-15) — superseded

**Why.** The MTCH101's only tuning knob is the MTSA strap (grounded = maximum sensitivity) and it has no way to
learn the substrate; the build in `pcb-v2` had to be tuned on the bench with the real shell. The MTCH112 is
I²C-configurable (thresholds, press/release behaviour, environmental compensation, stuck-release) and exposes
the sensor state to firmware, which is the filtering path that was wanted.

| | MTCH101 (was) | MTCH112 (now) |
|---|---|---|
| package | SOT-23-6, ~2.9 × 1.6 | **DFN-8 (MF) 3 × 3 × 0.9, 0.65 mm pitch, EP 1.55 × 2.4** |
| supply | 2.0–5.5 V | **1.8–3.6 V** (3.0 V rail ✓) |
| current | ~120 µA normal | **990 µA continuous at 3.0 V** — 38 µA at 256 ms sleep, 11 µA at 1 s |
| interface | MTO open-drain only | **I²C slave (default 0x77) + MTO/INT** |
| tuning | MTSA strap | registers over I²C + automatic calibration |

**Pin map as built:** 1 VDD `3V`, 2 MTO/INT `/TOUCH_INT`, 3 MTI0 → **R10 = 4.7 kΩ** → TP1.1, 4 RESET `3V`,
5 SDA `/I2C_SDA`, 6 SCL `/I2C_SCL` (**shared with the BMI270 on U5**; R8/R9 are the 4.7 kΩ pull-ups),
7 MTI1/MTGRD0 → **TP1.2, the driven guard plate** (2026-11-15; TP1.2 was GND), 8 VSS `GND`, 9 EP `GND`.
Symbol `kinesis_smart_ring:MTCH112`, footprint `Library:Microchip_DFN-8-1EP_3x3mm_P0.65mm`.

**Touch guard (MTI1 → MTGRD0).** The second channel is used as the **active guard**, not as a second sensor:
**build B, confirmed 2026-11-15** — the plate assembly has **two insulated conductors**, the sense electrode on
the finger side and the guard on the far side (or a guard ring around it, >0.5 mm gap). TP1 stays a **2-pad**
landing: **1 = sense**, **2 = guard**, and the two pads must **never be bridged** — one continuous plate would
short MTI0 to the guard driver, the touch signal would collapse and the MTCH112 would report a
"sensor shorted to the other sensor" error.

The MTCH112 drives MTGRD0 **in phase** with MTI0 — at the same potential there is no field between sensor and
guard, so the field is pushed out toward the finger: higher ΔC on touch, lower base capacitance, and noise from
behind the guard is cancelled. **The guard conductor must not be grounded** anywhere (that would shunt the
field to ground and desensitise the sensor), and it should overlap the sense electrode fully without extending
toward the finger. On the flex, run the guard trace to **flank** the sense trace (~1 mm wide, >0.5 mm gap) and
keep it away from the antenna and U5; star-connect it at TP1.2, no loops. Keep the **sense** electrode ≤ 40 pF
(the MTCH112 limit); the guard's capacitance to the sense electrode is not measured, but it is a load on the
guard driver, so do not make it enormous (a full back-plane separated by only ~0.1 mm would be several hundred
pF; keep it under ~100 pF — use the shell wall or a spacer as the dielectric, or a guard ring rather than a
full plane).

**No copper pour under the landing (2026-11-15 — superseded by the snap-dome pivot; the rule area is removed).** The FPCB sense/guard plate sat over the TP1
landing, so the board keeps every copper pour out from under it: rule area **x 22.33–25.12,
y 3.32–8.00** on F.Cu / In1.Cu / In2.Cu / B.Cu, with tracks, vias, pads and footprints allowed.
This cuts the In1 `GND` island locally, so no plane loads the sensor (the guard is on the far side
anyway, so the plane would be shielded — the keepout is belt-and-braces for the flex as built).
The obsolete GND stitch via at **(22.83, 5.50)** and its two stub segments were removed with the
cut; the B.Cu `GND` chain still returns through the via at (20.51, 5.09). C20 keeps its pads and
track return and is not affected.

**C20 library mismatch (2026-11-15 — C20 removed by the snap-dome pivot).** C20's pads were stored at 180° after a top–bottom face
flip while the footprint itself sat at 0°, so DRC reported `lib_footprint_mismatch` against
`Library:C_0201_0603Metric`. The pad orientations were normalised to 0°; pad positions, nets and
the library land pattern are unchanged.

**Caveats before this becomes the production part:**
- **NRND.** Microchip lists the MTCH112 as "not recommended for new designs". It is in stock (Mouser/DigiKey/
  Microchip, ~$0.8) but it is a dead-end lineage, unlike a part with a roadmap.
- **Power.** 990 µA continuous would flatten the 22 mAh cell in a day. The firmware must set a sleep interval:
  **256 ms → 38 µA** (3× better than the MTCH101) or 128 ms → 74 µA. First-touch latency then equals the sleep
  interval, which is why the filtering belongs in firmware.
- **No LCSC code.** PCBWay has to source it, like U8.
- **Bigger land.** The 3 × 3 DFN replaces a 2.9 × 1.6 SOT, so its courtyard overlaps U5 and TP1 by < 0.3 mm
  (bodies are still clear). Accept, or move U6/TP1 on the next pass.
- **Routing is deliberately not done** (2026-11-15): the old SOT fan-out, 24 teardrops and three vias at the old
  part were removed, and the F.Cu under the new body was cleared — that cut the `/TS_NTC` run as well. DRC is
  non-zero until it is re-routed; **do not build `fab/pcbway-turnkey-2026-11-15/` from this board.**

---

## 12. Files

| file | role |
|---|---|
| `ring.kicad_sch` / `.kicad_pcb` / `.kicad_pro` | schematic (A3, ERC 0/0/0), board (DRC 0/0), rules & stackup |
| `fp-lib-table` / `sym-lib-table` | `Library` (project parts) and `Vendor` (TI/Nexperia CAD) under `${KIPRJMOD}/../../../lib/` |
| `lib/Library.pretty/`, `lib/Vendor.pretty/` | land patterns, including the 0603 π-match lands and the vendor protection/ship-mode lands |
| `lib/3D/` | package and battery bodies |
| `battery-selector.md` | cell shortlist, fit envelope, the live BAT1 land, RFQ text |
| `review.md` | **shell/mechanical review** — U7-to-bore (F-01), missing shell order sheet (F-08), ANT1 clip gap (F-10), case radii (F-18); the board findings are closed and tracked here |
| `pcbway-order.md` | PCBWay form sheet — current for this package; re-quote is open item 1 |
| `fab/pcbway-turnkey-2026-11-15/` | **the order package** — gerbers, drills, BOM, CPL, assembly drawings, DRC, stats, `README.md` (checksums inside) |
| `fab/assembly-sheets/` | **refs-only assembly sheets** for the assembler — top 30 / bottom 18 (mirrored), pin-1 dots, bare landings in grey, plus `polarity.md`. Generated by `scripts/assembly_sheet.py` **read-only** from the board, so the SHA above stays valid; re-run it after any board change |
| `code/ring-viewer/` | interactive diagram — owns the geometry/placement; run `python sync_pcb.py --serve` for live data |
| `doc/pcb.md` | frozen history — do not edit, do not cite as current |
| `doc/flex-bend-rules.md` | bend constraints and the IPC-2223 basis for §2 |

Rules for keeping this file current:
1. Any board change that alters a number here gets a one-line edit in the same session, and the SHA-256 in the header is updated.
2. The checklist carries only open work: delete finished items, replace superseded decisions.
3. DRC must be **0 / 0** after any edit; refill zones before saving.
4. `doc/pcb.md` is not touched.
5. Geometry or placement changes: update `const RING` in `code/ring-viewer/index.html` (it owns those numbers) and its README; this file links to it.

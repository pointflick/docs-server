# Ring PCB — PCBWay turnkey package (2026-11-15)

Regenerated from the live design on **2026-11-15 17:17** with KiCad **10.0.6** (`kicad-cli`), from
`ring.kicad_pcb`, SHA-256 `FC378A67E00EE1434E4F418DADA7F93E6122379281CA73542D5738E8D308F19F`,
**640,179 bytes**, schematic `ring.kicad_sch` SHA-256 `EA3D8D9972DABE730C26D632D990EAD6B13BBAB6A28CB47F9B4560508007A286`, 372,668 bytes.

**Build 2026-11-15.** `U6` is the **MTCH112** (DFN-8 3×3, I²C on the IMU bus, `MTGRD0` drives the
guard plate via `TP1.2`); the whole sheet was re-annotated to a flat 1…N scheme per type, so every
reference in this package is the new one. The board was re-routed by the user after the swap and is
DRC-clean; the copper changed, so **re-quote**.

**Design state:** `R1` is **1.5 MΩ** (`RC0402FR-071M5L` / `C138034`), the top edge is square, the stack
is **PCBWay's 0.26 mm default** (0.259 mm build, 18/12/12/18 Cu), `D1` is **datasheet-numbered** (pad 1
= anode `3V`, pad 2 = cathode `Net-(D1-K)`), and **P-01 is fixed** — the two 0.60 mm through vias are
**0.35/0.15** (0.10 annular) in place. The copper gerbers and the PTH drill file carry the via change;
the job file, BOM/CPL and assembly drawings carry the rest.

DRC **0 violations / 0 unconnected / 0 schematic-parity**, ERC **0 / 0 / 0**. This package supersedes
`fab/pcbway-turnkey-2026-10-25/` completely — that one was a 52 mm board with a stiffener and a
different power section.

## Board

- 4-layer polyimide FPC, **45.00 × 8.00 mm** outline (39.00 body + 6.00 battery tongue), **0.26 mm** —
  **PCBWay's default 4-layer build, 259 µm** (`pcbway-order.md` §4): **18 µm outer / 12 µm inner RA
  copper**, **ENIG**, white PI coverlay both sides, **no silkscreen**, **no stiffener**.
- Min trace/space **0.075 / 0.075 mm** (2.95 mil); min track width 0.075, min clearance 0.075.
- Min drill **0.100 mm** (laser microvia); through vias **0.300** (45) and **0.150** (2, P-01).
- **No copper on any layer inside the antenna keepout 0–5.5 × 0–2.6 mm** (west end). Only ANT1's pads
  and its 0.075 mm feed live on F.Cu there; In1/In2/B.Cu are fully void in that box.
- Coverlay openings over every pad. **BAT1's two 2.0 × 2.0 contacts stay exposed** — no film, no ink.

## Drills — 3 files, one lamination

| file | holes | drill | pad | span |
|---|---|---|---|---|
| `drill/ring-PTH.drl` | 45 | 0.300 mm | 0.600 mm | F.Cu → B.Cu (through) |
| `drill/ring-PTH.drl` | 2 | 0.150 mm | 0.350 mm | F.Cu → B.Cu (through, P-01) |
| `drill/ring-front-in1.drl` | 18 | 0.100 mm | 0.300 mm | F.Cu → In1.Cu (blind, laser) |
| `drill/ring-in2-back.drl` | 13 | 0.100 mm | 0.300 mm | In2.Cu → B.Cu (blind, laser) |

**Single lamination cycle.** No buried vias, no stacked or co-located vias, no sequential build.
There are **no NPTH holes** (the drill set has no non-plated file).

## Via-in-pad — the critical requirement

**57 of the 78 vias terminate inside component pads.** They must be **resin-filled, capped and
planarised — IPC-4761 Type VII** (plated cap over solid fill; not tenting, not show-through).

**16 of them sit in 15 pads whose narrow dimension is 0.22–0.25 mm** on 0.4 mm-pitch parts — U7 QFN40
×12 in 11 pads at 0.22 mm, U1 WLCSP ×2 at 0.23 mm, U5 LGA ×2 at 0.25 mm. Note that the 0.30 mm laser
already overhangs a 0.22 mm pad by 0.04 mm a side, so these are overhanging caps; a 0.35 mm *laser*
there would overhang 0.065 mm and is not proposed. **The two 0.35 mm through vias at `U9.B1` /
`U3.30` (P-01) are the deliberate exception:** they are Type VII-capped, their 0.06 mm overhang is
under the coverlay, and it leaves 0.11 mm to the next ball at 0.4 mm pitch. Please state the fill
material and the planarisation tolerance.

## Assembly

- Double-sided SMT on 0.26 mm flex (PCBWay default, 259 µm). **Carrier fixture required** (8 mm strip,
  both sides).
- **46 placements** — 29 top, 17 bottom.
- **10 of the pads are 0.4 mm-pitch CSP balls** (U1 WLCSP-6, U9 WLCSP-4). Both carry **1:1 round
  paste, 0.230 mm** — the F.Paste gerber holds exactly ten of them, nothing else on those lands.
- **Do not place (DNP), 3 pcs:** `C11`, `C12`, `L1` — the 0603 π-match, tuned after assembly. They are
  in the BOM with `DNP = Yes` and are **absent from the CPL**. The assembly drawings cross them out.
- **No part, 5 bare pads (not in BOM, not in CPL):** `J1`, `J2`, `TP1`, `TP2`, `BAT1`.
- **Customer supplied:** `BAT1` — the Mastang CT 150732 cell, hand-soldered after forming. Do not
  source it and do not form the flex around it.
- **No substitution:** `U7`, `U5`, `U1`, `U8`, `U9`, `D1`, `Y1`, `ANT1`.
- **`D1` polarity — datasheet numbering.** OSRAM `SFH 4646` has **pin 1 = anode, pin 2 = cathode**,
  and the footprint now matches it: **pad 1 (x +1.625) = `3V`, pad 2 (x −1.625) = cathode**
  (`Net-(D1-K)`, to R7). The symbol is the project's own `kinesis_smart_ring:SFH4646` (pin 1 = A,
  pin 2 = K). The old `Device:LED` remap is gone — do not reintroduce it. First-article
  diode check: **pad 1 positive**, ≈1.6 V forward.

## Sourcing

The BOM is complete and every line has an `MPN`; all but one also carry an `LCSC` code.

- **`U8` `BQ29702DSET` and `U6` `MTCH112T-I/MF` have no LCSC part** — the whole `BQ297xx` family is absent from LCSC. **Please
  source it in your turnkey supply chain.** It is on the no-substitution list: the nearest family member
  (`BQ29700DSER`) is **not** equivalent — OVP 4.275 V/1.25 s against this design's 4.350 V/1 s,
  charge-OC −100 mV against −155 mV, UVP delay 144 ms against 96 ms (TI SLUSBU9).
- **`C18` (100 nF), `R12` (2.2 k), `R11` (330 R)** are generic 0201 passives with no MPN on the board —
  any 0201 1 % / X5R equivalent is acceptable.
- `C11`, `C12`, `L1` are DNP: do not buy them.

## CPL conventions

`ring-positions.csv` — `Designator, Val, Package, Mid X, Mid Y, Layer, Rotation`.

- X/Y are **absolute board coordinates in mm** as KiCad exports them; **Y is inverted** relative to the
  PCB editor (pos-file convention, Y up). The two assembly PDFs are the visual cross-check.
- `Rotation` is the footprint's board angle (0–360°) as KiCad reports it. Bottom-side parts are mirrored
  in `ring-assembly-back.pdf`, not in the CSV.
- Origin is the board's own origin (the west end of the outline).

## Files

| file | contents |
|---|---|
| `ring-F_Cu.gtl`, `ring-In1_Cu.g1`, `ring-In2_Cu.g2`, `ring-B_Cu.gbl` | copper, 4 layers |
| `ring-F_Mask.gts`, `ring-B_Mask.gbs` | coverlay openings |
| `ring-F_Paste.gtp`, `ring-B_Paste.gbp` | paste |
| `ring-Edge_Cuts.gm1` | outline (45.000 × 8.000 mm) |
| `ring-job.gbrjob` | job file (layer/stack metadata) |
| `drill/` | 3 Excellon sets + 3 Gerber drill maps + `ring-drill-report.txt` |
| `ring-bom.csv` | turnkey BOM - `Comment, Designator, Footprint, MPN, LCSC Part #, DNP, Qty`, 36 lines |
| `positions-raw.csv` | unmodified KiCad position export (DNP excluded) |
| `ring-positions.csv` | CPL, 46 rows, bare pads removed |
| `ring-assembly-front.pdf`, `ring-assembly-back.pdf` | assembly drawings, DNP crossed out |
| `ring-drc.json` | DRC report (JSON), 0 violations / 0 unconnected / 0 parity; 5 ignored checks listed |
| `ring-stats.txt` | board statistics (outline, pad/via/drill census) |

**No silkscreen layers are supplied** — the design has none. References and values exist only on the
fab layers and in the assembly PDFs.

## Test / tuning

The 2.4 GHz match is tuned **after assembly**, with **L1 fitted and nothing plugged into J2**:
C11 sets 2.44 GHz, L1 = 0 Ω first, C12 only if the radio port needs trimming. Final proof is radiated
(RSSI/PER at 2.402 / 2.440 / 2.480 GHz) with the shell on.

## Checksums (SHA-256)

```
ring.kicad_pcb  C:\Users\t11zw\OneDrive\Documents\projects\pilOt\kicad\tx-ir\ring\ring\ring.kicad_pcb
ring.kicad_sch  C:\Users\t11zw\OneDrive\Documents\projects\pilOt\kicad\tx-ir\ring\ring\ring.kicad_sch

E0664AD587208C04CBD0E322E3FF26CBAE0476C5B8A257B798C9ABA8B5824A33  ring-F_Cu.gtl
E508E0F6BBBD8221164527AE8600B5C83DA8DAB62EDDEC64195E5D8671A28B27  ring-In1_Cu.g1
394B9F58E8D4CBB38C89539C45859D38F37BD2D573978F910110CB8F099525B2  ring-In2_Cu.g2
16C86E215379AE0435C482353B516676B50F3E55E803DDC0C7061198987BE609  ring-B_Cu.gbl
0FD56BC4360AA270BB67C8FB4390F6D0D48A58B99CAF7310D149F37383BE626E  ring-F_Mask.gts
719AB55E90E72E161976168455D536A16380732C2DA150BEE4D19CD4251A8484  ring-B_Mask.gbs
0EBC95A287F92B11358CC39AF3560F4BCC4768AA32FD3D24087EBCC2BADF5BDF  ring-F_Paste.gtp
45C8A09BFDF0A46188BC1C80828DEF80421FC6BE770F6B04A504871344F83AD2  ring-B_Paste.gbp
8587F2F3B7F357D44532799595EDD3E2388C04BFF137C10F12CFE30080D2B9A2  ring-Edge_Cuts.gm1
7A4BD6C456D4AF09DC86335138343F48639A11A2DB292111C1816D774AF8541A  ring-job.gbrjob

BEB525E52C206C11CC476FBC8E9F61197165AE408EF713C4FB358FAF26F3D35F  drill/ring-PTH.drl
C3692FA7163F0E03AD2D3D9BE081716222440472F93D13E92E00B1D44BB8AE13  drill/ring-front-in1.drl
CC9A3A37BF9DC8CD53F4730997A8DD17EF5B419FB0365909DC8F50CAB43AF6CD  drill/ring-in2-back.drl
2A1C1FB888AE1D63437AA4B9F568C2488DED069E115C348641DC1AD2A5EF8EEB  drill/ring-drill-report.txt
3CEA1D30900AAF5E7F395E8E99D388029951CBF32B315C35D57F8A8ED6F85EE5  drill/ring-PTH-drl_map.gbr
C1F7FCD0F2A3DB47E28E8E44BC4826AC4D9B6C53148BB003AF6146A7CCC80F7D  drill/ring-front-in1-drl_map.gbr
169C0A561655D60615F8F631B87CDF1A3835320CD914A3F0469C5C3CADB53981  drill/ring-in2-back-drl_map.gbr

59A0B46388687EF1E2674EDE37E1DD90B0A46687BBD558A4C08F3BBD6089C71F  ring-bom.csv (36 lines)
90CC618861495C9CED9339F012DA0CB839B254062AFF82CDECC3871562645BA4  ring-positions.csv (46 rows)
840D657FF22274943BF5A50DCAC9A5EF5CDF7AFC3A1C672FC646A5895DD17711  positions-raw.csv (51 rows)
BA6BA2AAC23512A3B537B104A9D0AA8307D55712A4292DC80C57BA1793B08689  ring-drc.json
173753C4F237A5302595C54DFEE74D03A38FCD0D2B6E18003AFFF4CB98342A1E  ring-stats.txt
C7838198B586D9520D6862C3234C409B523945B73EE31B9F0C69C18C9CDA3A0C  ring-assembly-front.pdf
AF7544DE92BC090C64F99D8471CC2B462DFF28442D8A661A9306CD781C12B673  ring-assembly-back.pdf
```

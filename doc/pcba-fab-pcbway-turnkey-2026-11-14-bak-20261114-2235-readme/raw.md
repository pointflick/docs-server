# Ring PCB — PCBWay turnkey package (2026-11-14)

Generated from the live design on **2026-11-14** with KiCad **10.0.6** (`kicad-cli`), from
`ring.kicad_pcb`, SHA-256 `5382AA9E1597525D730F7D44BDF27F3F05708620366D6CA6E28CEADDC99DEF85`,
**698,353 bytes**, schematic `ring.kicad_sch` SHA-256 `2429EC351DC6D01C1BC7F2BDC7B10624BB41BC0EB8F5F915C8C3A8F51F320C99`, 372,501 bytes.

**Final board (2026-11-14 evening):** `R13` is **1.5 MΩ** (`RC0402FR-071M5L` / `C138034`), the top edge
is square, the stack is **PCBWay's 0.26 mm default** (0.259 mm build, 18/12/12/18 Cu), `D71` is
**datasheet-numbered** (pad 1 = anode, pad 2 = cathode), and **P-01 is fixed** — the two 0.60 mm through
vias are now **0.35/0.15** (0.10 annular) in place. The copper gerbers and the PTH drill file carry the
via change; the job file, BOM/CPL and assembly drawings carry the rest.

DRC **0 violations / 0 unconnected**, ERC **0 / 0 / 0**. This package supersedes
`fab/pcbway-turnkey-2026-10-25/` completely — that one was a 52 mm board with a stiffener and a
different power section.

## Board

- 4-layer polyimide FPC, **45.00 × 8.00 mm** outline (39.00 body + 6.00 battery tongue), **0.26 mm** —
  **PCBWay's default 4-layer build, 259 µm** (`pcbway-order.md` §4): **18 µm outer / 12 µm inner RA
  copper**, **ENIG**, white PI coverlay both sides, **no silkscreen**, **no stiffener**.
- Min trace/space **0.075 / 0.075 mm** (2.95 mil); min track width 0.075, min clearance 0.075.
- Min drill **0.100 mm** (laser microvia); through vias **0.300** (42) and **0.150** (2, P-01).
- **No copper on any layer inside the antenna keepout 0–5.5 × 0–2.6 mm** (west end). Only ANT1's pads
  and its 0.075 mm feed live on F.Cu there; In1/In2/B.Cu are fully void in that box.
- Coverlay openings over every pad. **BAT1's two 2.0 × 2.0 contacts stay exposed** — no film, no ink.

## Drills — 3 files, one lamination

| file | holes | drill | pad | span |
|---|---|---|---|---|
| `drill/ring-PTH.drl` | 42 | 0.300 mm | 0.600 mm | F.Cu → B.Cu (through) |
| `drill/ring-PTH.drl` | 2 | 0.150 mm | 0.350 mm | F.Cu → B.Cu (through, P-01) |
| `drill/ring-front-in1.drl` | 20 | 0.100 mm | 0.300 mm | F.Cu → In1.Cu (blind, laser) |
| `drill/ring-in2-back.drl` | 16 | 0.100 mm | 0.300 mm | In2.Cu → B.Cu (blind, laser) |

**Single lamination cycle.** No buried vias, no stacked or co-located vias, no sequential build.
There are **no NPTH holes** (the drill set has no non-plated file).

## Via-in-pad — the critical requirement

**55 of the 80 vias terminate inside component pads.** They must be **resin-filled, capped and
planarised — IPC-4761 Type VII** (plated cap over solid fill; not tenting, not show-through).

**16 of them sit in 15 pads whose narrow dimension is 0.22–0.25 mm** on 0.4 mm-pitch parts — U3 QFN40
×12 in 11 pads at 0.22 mm, U6 WLCSP ×2 at 0.23 mm, U4 LGA ×2 at 0.25 mm. Note that the 0.30 mm laser
already overhangs a 0.22 mm pad by 0.04 mm a side, so these are overhanging caps; a 0.35 mm *laser*
there would overhang 0.065 mm and is not proposed. **The two 0.35 mm through vias at `U11.B1` /
`U3.30` (P-01) are the deliberate exception:** they are Type VII-capped, their 0.06 mm overhang is
under the coverlay, and it leaves 0.11 mm to the next ball at 0.4 mm pitch. Please state the fill
material and the planarisation tolerance.

## Assembly

- Double-sided SMT on 0.26 mm flex (PCBWay default, 259 µm). **Carrier fixture required** (8 mm strip,
  both sides).
- **46 placements** — 29 top, 17 bottom.
- **10 of the pads are 0.4 mm-pitch CSP balls** (U6 WLCSP-6, U11 WLCSP-4). Both carry **1:1 round
  paste, 0.230 mm** — the F.Paste gerber holds exactly ten of them, nothing else on those lands.
- **Do not place (DNP), 3 pcs:** `C41`, `C42`, `L41` — the 0603 π-match, tuned after assembly. They are
  in the BOM with `DNP = Yes` and are **absent from the CPL**. The assembly drawings cross them out.
- **No part, 5 bare pads (not in BOM, not in CPL):** `J1`, `J2`, `TP1`, `TP2`, `BAT1`.
- **Customer supplied:** `BAT1` — the Mastang CT 150732 cell, hand-soldered after forming. Do not
  source it and do not form the flex around it.
- **No substitution:** `U3`, `U4`, `U6`, `U10`, `U11`, `D71`, `Y1`, `ANT1`.
- **`D71` polarity — do not renumber.** OSRAM `SFH 4646` has **pin 1 = anode, pin 2 = cathode**, but
  this footprint's **pad 1 is the cathode** (x −1.625, chamfered corner) and **pad 2 is the anode**
  (`3V`), remapped to KiCad's `Device:LED` (pin 1 = K). The land pattern and 3D model are OSRAM's;
  only the pad numbers are swapped. Correct as drawn — a diode check on the first article, pad 2
  positive, reads ≈1.6 V forward.

## Sourcing

The BOM is complete and every line has an `MPN`; all but one also carry an `LCSC` code.

- **`U10` `BQ29702DSET` has no LCSC part** — the whole `BQ297xx` family is absent from LCSC. **Please
  source it in your turnkey supply chain.** It is on the no-substitution list: the nearest family member
  (`BQ29700DSER`) is **not** equivalent — OVP 4.275 V/1.25 s against this design's 4.350 V/1 s,
  charge-OC −100 mV against −155 mV, UVP delay 144 ms against 96 ms (TI SLUSBU9).
- **`C14` (100 nF), `R82` (2.2 k), `R81` (330 R)** are generic 0201 passives with no MPN on the board —
  any 0201 1 % / X5R equivalent is acceptable.
- `C41`, `C42`, `L41` are DNP: do not buy them.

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
| `ring-bom.csv` | turnkey BOM - `Comment, Designator, Footprint, MPN, LCSC Part #, DNP, Qty`, 37 lines |
| `positions-raw.csv` | unmodified KiCad position export (DNP excluded) |
| `ring-positions.csv` | CPL, 46 rows, bare pads removed |
| `ring-assembly-front.pdf`, `ring-assembly-back.pdf` | assembly drawings, DNP crossed out |
| `ring-drc.json` | DRC report, 0 / 0 |
| `ring-stats.txt` | board statistics (outline, pad/via/drill census) |

**No silkscreen layers are supplied** — the design has none. References and values exist only on the
fab layers and in the assembly PDFs.

## Test / tuning

The 2.4 GHz match is tuned **after assembly**, with **L41 fitted and nothing plugged into J2**:
C41 sets 2.44 GHz, L41 = 0 Ω first, C42 only if the radio port needs trimming. Final proof is radiated
(RSSI/PER at 2.402 / 2.440 / 2.480 GHz) with the shell on.

## Checksums (SHA-256)

```
5382AA9E1597525D730F7D44BDF27F3F05708620366D6CA6E28CEADDC99DEF85  ring.kicad_pcb (698,353 B)
2429EC351DC6D01C1BC7F2BDC7B10624BB41BC0EB8F5F915C8C3A8F51F320C99  ring.kicad_sch (372,501 B)

508AEF1DA66EDC6BA030B38D8898CBBA38FE6DDB5FC3AA79D122E972425B73DF  ring-F_Cu.gtl
6D4AFCC951085D6F208DC3AB2CDD17347687B93F4C98C507708E90E5A8678250  ring-In1_Cu.g1
FF4B6DB8C6BB83791C429E4D4854898F395C725FC6111597BB432E6E2B7E362F  ring-In2_Cu.g2
EAEA11C84AE8333C20FA6A08EF7B391545FB5CE5D5622B77053F97FD656F0826  ring-B_Cu.gbl
E6DA2938CDAC223D8284944BCCC02242BFFFE31BF9F9D13BB6B73D1CC3F48061  ring-F_Mask.gts
A53D5BA5E6ABB4D20D0D98D04D71A3729DFC2DA51995E17E488AAA3FEDC66B38  ring-B_Mask.gbs
7768C4621E6F0141525E8E09AA39ED11655EC6C39AA7FF836274273B2F02D302  ring-F_Paste.gtp
E969D58E682B2AD40C8392BE279EBC42C2D2FDBBF119FE061F69FF5A12AD5BAF  ring-B_Paste.gbp
250E9C42739BE9B21E438685B7948B5538D285EBF0FA2F1F3CBD7A4506D53153  ring-Edge_Cuts.gm1
B5F187A8A5F35E4E0DE61A6951583514518C58CD61AE1B70F07A7440E4B466B0  ring-job.gbrjob

6BD3508A1F95A476019410172D0036F07D6086714CA710D7E557115C824604EF  drill/ring-PTH.drl
54743BD2FBC1A6DD3999FC8820F595310F33047EE03AFFE7FBCFAFB2DBE2B3E7  drill/ring-front-in1.drl
5B7B7F562EF7A13265185266F6E0A6F7E623C7A48F5C20B2D0814CC5F8C2CD29  drill/ring-in2-back.drl

96D7F4FCFAC7E96AB497DD51DADC9E2328251CC11CAABDFE2F5D7FF2F32C16F8  ring-bom.csv
6660A4E2CEA529534239BED5A3C31EAD8983CF7FFD7D82ADD31CF6F12105353D  ring-positions.csv
A25EF830E589835479BC84E3859B8224A6DE716BE20D8DFC8ACFFBF873ABD870  positions-raw.csv
6B4621C26187806255F7F07C5E9B61ED97965CD8BA2B06326C57F6451FFF1CED  ring-drc.json
2595C273C457443677DA187CC44CEABD013CE6EFC1697E881070CD8884E0546B  ring-stats.txt
```

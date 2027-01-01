# Ring PCB — PCBWay turnkey package (2026-11-14)

Regenerated from the live design on **2026-11-14 22:36** with KiCad **10.0.6** (`kicad-cli`), from
`ring.kicad_pcb`, SHA-256 `B3DFB4CD977E4D45DAEBD8B7C2FD2C7D3B23925C7568ABC48A780B039D09C0D0`,
**697,737 bytes**, schematic `ring.kicad_sch` SHA-256 `2429EC351DC6D01C1BC7F2BDC7B10624BB41BC0EB8F5F915C8C3A8F51F320C99`, 372,501 bytes.

**Rebuild of 22:36.** The board was saved once more after the respin-C package (KiCad resync): `BAT1`
moved from y 4.1637 to **4.200** — the two 2.0 × 2.0 pads are now **symmetric on the 8 mm width, centres
1.750 / 6.250** (was 1.714 / 6.214) — and the 12 pours were re-ordered and re-filled. Nothing else in
the copper moved: F.Cu, In1.Cu and In2.Cu plot byte-for-byte the same size, B.Cu changes only at the
pads. **Re-run the P-01 check if you diff against a 20:08 file** — the vias are still 0.35/0.15.

**Design state:** `R13` is **1.5 MΩ** (`RC0402FR-071M5L` / `C138034`), the top edge is square, the stack
is **PCBWay's 0.26 mm default** (0.259 mm build, 18/12/12/18 Cu), `D71` is **datasheet-numbered** (pad 1
= anode `3V`, pad 2 = cathode `Net-(D71-K)`), and **P-01 is fixed** — the two 0.60 mm through vias are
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
- **`D71` polarity — datasheet numbering.** OSRAM `SFH 4646` has **pin 1 = anode, pin 2 = cathode**,
  and the footprint now matches it: **pad 1 (x +1.625) = `3V`, pad 2 (x −1.625) = cathode**
  (`Net-(D71-K)`, to R71). The symbol is the project's own `kinesis_smart_ring:SFH4646` (pin 1 = A,
  pin 2 = K). The old `Device:LED` remap is gone — do not reintroduce it. First-article
  diode check: **pad 1 positive**, ≈1.6 V forward.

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
| `ring-drc.json` | DRC report (JSON), 0 violations / 0 unconnected / 0 parity; 5 ignored checks listed |
| `ring-stats.txt` | board statistics (outline, pad/via/drill census) |

**No silkscreen layers are supplied** — the design has none. References and values exist only on the
fab layers and in the assembly PDFs.

## Test / tuning

The 2.4 GHz match is tuned **after assembly**, with **L41 fitted and nothing plugged into J2**:
C41 sets 2.44 GHz, L41 = 0 Ω first, C42 only if the radio port needs trimming. Final proof is radiated
(RSSI/PER at 2.402 / 2.440 / 2.480 GHz) with the shell on.

## Checksums (SHA-256)

```
B3DFB4CD977E4D45DAEBD8B7C2FD2C7D3B23925C7568ABC48A780B039D09C0D0  ring.kicad_pcb (697,737 B)
2429EC351DC6D01C1BC7F2BDC7B10624BB41BC0EB8F5F915C8C3A8F51F320C99  ring.kicad_sch (372,501 B)

E0C04192ABD953322CB86ECD53DBAC683B362EB24E0BB77AF5C34A440D235199  ring-F_Cu.gtl
1FB3EAB6B6A3E23D5AF91B4FCB43E27BFC6191F9A9E98029F4FE5E40ECBA44EF  ring-In1_Cu.g1
52E7841BA40614556A6C4577822EC33A46F26AF2A4335C971991956739199AAA  ring-In2_Cu.g2
14C72A536C1E588151AB86588DCFEACABE21337EFA65F7F2DCACD87DC81A2475  ring-B_Cu.gbl
BDE0AB59AB0198CB1330F643127A8F08EDF50539B5E686B84C309F7E0577D6E2  ring-F_Mask.gts
894EDFD10AFB63415966FC709CE4795701B6471704959BAEFAFF7DDB379BF18A  ring-B_Mask.gbs
03D759551CDDC0D8216FF4123E0D30E9BB0B904CD9A3BC9FA63CEE266D591CF0  ring-F_Paste.gtp
1CB25CF7B93457D99D379ABEB2B5D7EB4ED7CBCF47F0E5FCBB2DD262BE67ADDE  ring-B_Paste.gbp
575FF5CA353B4C9D1B37E8521B4A7E05A82F13EC0BCE0C15EEA6A4F8EF1DD6FF  ring-Edge_Cuts.gm1
3B20971D18BB5D8041BC1CEE825DBD175ECD4429A5D4E70BC3E7D602F3EB2C00  ring-job.gbrjob

2A47814087CFD947D2AA35EE257CB07D380B9EB5B02AB753E63A1A2722DB029E  drill/ring-PTH.drl
4546FEE02A9981A34927E2D15AA1BF2A5D299F2217EDC192BC64C4EA4AB37CD9  drill/ring-front-in1.drl
C7A1CAD05C813B69C9F27236B5034D051AC1A9DCC78DC0F3197F0FA195B62EFA  drill/ring-in2-back.drl
76CC0AB2C64A55087565E7339D754C93370CFCB34C5CFBF7D4FCD461004833BC  drill/ring-drill-report.txt
F5C799262A4104701D49D0C9DCEC2DC16763ED73BF7875876AF17AF751C46331  drill/ring-PTH-drl_map.gbr
F84240DCCDE452309D2778190E8E3FAB3D8A6DE0542472EE8EAAF87F12FF864D  drill/ring-front-in1-drl_map.gbr
18BB442B39F48F84DEDE10426D6B169F0DE7D33EB179548010F1F464B65A0061  drill/ring-in2-back-drl_map.gbr

96D7F4FCFAC7E96AB497DD51DADC9E2328251CC11CAABDFE2F5D7FF2F32C16F8  ring-bom.csv (37 lines)
6660A4E2CEA529534239BED5A3C31EAD8983CF7FFD7D82ADD31CF6F12105353D  ring-positions.csv (46 rows)
E0F624566D95585B7BB047CAEC6B107DF9D850373DF17243A38A3E969B438A94  positions-raw.csv (51 rows, DNP included)
8B0D19CB3A610B577DA4CE3832C49B482C5D600F53568B97C762895163791682  ring-drc.json
0D1D675F69668C4D546C60C931EB5369C60DF6441024E7329B77555B18B34C2B  ring-stats.txt
95EF904A07A1179D2A8719AAEB6903D2E0F5680F63FD2BCAFB9A88294E06C563  ring-assembly-front.pdf
8307C1A3E302FB87BF6104B2B33F3F1FC08FD92419F37942290FF6FC7050380E  ring-assembly-back.pdf
```

# PCBWay turnkey package - ring.kicad_pcb, 2026-11-22

Cut from the current board and schematic with KiCad 10.0.6 (`kicad-cli`).

## Source files

| file | SHA-256 | bytes |
|---|---|---|
| `ring.kicad_pcb` | `5d2ab08f100ef5704887fdda9305640fc02f3a6ebf1ba66d7aff4f8786a1132d` | 595256 |
| `ring.kicad_sch` | `a76def0686db5504e24b226537350f02e889bdf2d46a85d9fd52465ee30472d1` | 400487 |

Gates at build time: **PCB DRC 0 violations / 0 unconnected**, **ERC 0 / 0 / 0**,
netlist vs board **174 / 174** exact.

## Stack - PCBWay 4-layer 0.26 mm default, 259 um

| layer | material | um |
|---|---|---|
| coverlay top (white) | PI 31 + adhesive 18 | 49 |
| copper F | RA Cu | 18 |
| core | PI | 25 |
| bondply | pure gum | 13 |
| copper In1 | RA Cu | 12 |
| core | PI | 25 |
| copper In2 | RA Cu | 12 |
| bondply | pure gum | 13 |
| core | PI | 25 |
| copper B | RA Cu | 18 |
| coverlay bottom (white) | adhesive 18 + PI 31 | 49 |
| **total** | | **259** |

## Vias and fill

**75 vias, single lamination, 1+2+1, no buried vias.**

- **49 through:** 39 x 0.60/0.30, 9 x 0.35/0.15, 1 x 0.40/0.20 (the `J1` layer tie)
- **26 laser microvia 0.30 pad / 0.10 drill:** 16 F.Cu->In1, 10 In2->B.Cu
- **no In1->B.Cu drill** - a 1+2+1 laser build cannot reach it
- **50 of the 75 terminate inside component pads** - resin fill, plated cap and planarisation to
  **IPC-4761 Type VII**, not tenting and not copper fill. 11 of them sit in pads 0.22-0.25 mm wide
  (`U7` QFN40 at 0.4 mm pitch, `U1` CSP-6, `U5` LGA-14).

## Keepout and special areas

- **Antenna keepout, x 0-5.5 / y 0-2.6 mm:** the only copper is on F.Cu and only on the antenna -
  `ANT1`'s pads, its 0.075 mm feed and the feed-net stitch pours (1.8 mm2). No other net, and
  **no copper at all on In1 / In2 / B.Cu** (two keep-out rule areas in the board file).
- **Bare (mask-open, no paste) contacts:** `J1` 2 x 2.4 x 2.4 pogo pads on B.Cu plus F.Cu
  duplicates, `J2` 4 x dia 1.0 SWD, `TP2` dia 1.0, `BAT1` 2 x 2.0 x 2.0. The cell is customer
  supplied and hand-soldered after forming; `BAT1` is not in the CPL.
- **No silkscreen**, **no stiffener**, **no fiducials** on the single board.

## BOM notes - parts without an LCSC code

Eight fitted parts carry an MPN but no LCSC code; three more are value-only. Every part is on the
BOM (39 lines, 48 placements, no DNP). The MPN is authoritative - source from it; tell us if any
line cannot be found rather than substituting.

| ref | MPN | note |
|---|---|---|
| `U8` | `BQ29702DSET` | the whole BQ297xx family is absent from LCSC; **no substitution** |
| `Q3` | `NTS4173PT1G` | reverse-polarity P-FET - no LCSC code |
| `D3` | `B3SK3RGB-F6C0001HOU1930` | Harvatek common-cathode RGB |
| `L1` | `LQW18AN3N9C00D` | 3.9 nH pi-match series |
| `C12` | `GRM1885C1H1R0CA01D` | 1.0 pF pi-match shunt |
| `R14` | `RC0201FR-07270RL` | 270 R, red channel 0201 |
| `R15` | `RC0201FR-07470RL` | 470 R, green channel 0201 |
| `R16` | `RC0201FR-07430RL` | 430 R, blue channel 0201 |

Value-only passives (any 1 % / X5R 0201 equivalent): `C18` 100 nF, `R11` 330 R, `R12` 2.2 k.

**No DNP parts.** The pi match is fitted: `L1` 3.9 nH, `C12` 1.0 pF, `L3` 2.7 nH.

### Correction 2026-11-30 - `SW1` LCSC code

The `SW1` line shipped with **`C6748648`**, which is Omron **`B3U-3100P`** - the *side*-actuated
switch, 3.2 mm tall - not the `B3U-1100P` the board is built for (top-actuated, 1.6 mm). The two
share the same land and pinout (pads 1/2 0.8 x 1.7 at x ±1.7, pad 3 0.8 x 1.1 at y 1.65), so the
wrong part would solder down and work electrically, but the shell presses from above and the height
doubles. Corrected in this file to **`C2680611`** (`B3U-1100P`, no boss). Do **not** take
`C4364316` (`B3U-1100P-B`): the `-B` parts carry a locating boss and this land has no boss hole.

This BOM was edited in place on 2026-11-30 (hash above); the copy inside `pcbway-turnkey-2026-11-22.zip`
still carries `C6748648`, and the source `ring.kicad_sch` / `ring.kicad_pcb` now have `C2680611` on
`SW1` as well (both source hashes in the table above are the 2026-11-30 corrected files; the gerbers
and CPL in this folder are unchanged by either correction).

### Correction 2026-11-30 - `L3` MPN did not exist

`L3` was ordered on a phantom part number: `LQW18AN2N7C00D` is not in Murata's `LQW18AN` 0603 range
(that series steps 2.2 -> 3.3 nH, and `LQW18AN_10` / `_80` do not reach 2.7 nH at 0603 either). LCSC
never had a listing for it, so the line had no vendor code and PCBWay priced it from the text alone.
Replaced with **`LQG18HN2N7S00D`** (`C162551`, 0603, 2.7 nH +/-0.3 nH, Q 12 typ. at 100 MHz, SRF
6 GHz, 1 A, 3 671 in stock) - the same value on the same `L_0603_1608Metric` land, authorised by the
owner on 2026-11-30. `L3` therefore now carries an LCSC code and no longer appears in the
no-LCSC table above; `L1` / `C12` stay MPN-only.

## Files

| file | bytes | SHA-256 |
|---|---|---|
| `drill/ring-PTH.drl` | 1163 | `1ded0d787c00e751be1473afcad8d1b5c6320db8456b2040c989ff2693e8c02a` |
| `drill/ring-drill-report.txt` | 1136 | `a6997d555c73128b6812a79d487cbb1e1ecf70533dc512157102ec8a4900258e` |
| `drill/ring-front-in1.drl` | 581 | `a0c4c70b1f539a81223fe553ab44e6b3a5c979987cc168f66430e608c5cd591a` |
| `drill/ring-in2-back.drl` | 489 | `5a92a872f544acc2c2d77190dff28a0df94963024671db477666f79c4312db2d` |
| `positions-raw.csv` | 3782 | `54812ce10296053b77d35a5ee3eb57bd6427aa97e1b0fcc5add19e910982185c` |
| `ring-B_Cu.gbl` | 59086 | `a4e8cb2ee4f4a832d1d1d7fa4bf0918ce7a2b52f461476504fa3e254b4c4960d` |
| `ring-B_Mask.gbs` | 5482 | `1766e79e8737443d928d1d9586ba449662afa6a9d1456bf2aa1323db8ea03794` |
| `ring-B_Paste.gbp` | 4959 | `91c2038925bdf4d45c1508367731d333805ef367f07ae028cf4e41b0038d8ad6` |
| `ring-Edge_Cuts.gm1` | 825 | `d05bdfdfefd281564d71c18d0be763af4c694cd2bfdfe91301f960ea57de6287` |
| `ring-F_Cu.gtl` | 78656 | `c6fa42f2cd4a8222d5cac7284868fd7efe58bb9de3501244f7fc2bfc30d5eed7` |
| `ring-F_Mask.gts` | 7407 | `12acb75cbc050b265c151511a64ef5a9313b68551776e2d8e5085d47325ebd9c` |
| `ring-F_Paste.gtp` | 6853 | `7cb74c0e76eef28396d7137e499a02ca6a36a7e8816cfd5123da2863f45c6774` |
| `ring-In1_Cu.g1` | 78511 | `35770e8ed93054ba2e24c61b773bf33a97b4f2ce604b6398c0cf8edc08be69cb` |
| `ring-In2_Cu.g2` | 9673 | `694f71ed7b4649955712d7a6c6d9fc6630ba0d266d318fe3e1cea8cd68bac1d6` |
| `ring-assembly-back.pdf` | 103983 | `39c76cbabe5778a1dc08c867b0d881f5a2d3b18920ed98d660046b6b295af67f` |
| `ring-assembly-front.pdf` | 117859 | `d0ae4b6d13c0ebed8f9752738c3b354774ed9883a1b2ec716d723bc2feb1ec75` |
| `ring-bom.csv` | 2254 | `287dff6338c838d7f31fdb2cc8d8bcfe20571d34db721831383235c6b136f5ec` |
| `ring-drc.json` | 1119 | `f3bd5820982eff159a9e4b7489a410a289fb6cf05cf32bf9eb29bf7321976983` |
| `ring-job.gbrjob` | 3566 | `98274c7474f401d7be7dcd82b2e08c01bd70bf2e3335d82776232aea4a24070d` |
| `ring-positions.csv` | 3145 | `2731f3ebfcd0be668cc176e70395478ad6e43a0c866798b06f8d0aa088e81a60` |
| `ring-stats.txt` | 946 | `9500ebd06a92d8415cff48a13a1d69b719a1b52173181f156a7281b8f4df1b5e` |

## Notes for the CAM / assembly engineer

1. `ring-Edge_Cuts.gm1` measures **45.000 x 8.000 mm**; the battery tongue is the **1.50 mm wide**
   strip from x 39.0 to 45.0 (y 3.25-4.75).
2. **3 drill sets**: `ring-PTH` (39 x 0.30, 9 x 0.15, 1 x 0.20), `ring-front-in1` (16 x 0.10),
   `ring-in2-back` (10 x 0.10). No NPTH, no In1->B file.
3. No silkscreen, no stiffener, no fiducial on the single board.
4. `ring-positions.csv` has **48 rows** (both sides); `ring-bom.csv` has **39 lines**.
5. `ring-drc.json` is our own DRC run (0 / 0) for reference.


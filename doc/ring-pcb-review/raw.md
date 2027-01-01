# Design review — pilOt ring, shell and mechanics

Reviewed from the unzipped archive, then checked with KiCad **10.0.8** `kicad-cli` and FreeCAD **1.1.4**
`freecadcmd`. This file is the **mechanical/shell half** of the 2026-11-14 review.

> **Superseded radii (2026-11-26).** The shell has since been rebuilt at a **1.02 mm** wall floor:
> bore **R8.798** (Ø17.60), rails **1.02 / 1.52**, width **10.64**. F-01's gap therefore widens from
> 0.17 to **0.68 mm** (U7 inner face 9.48), and the R9.30 / 0.80 numbers below are the reviewed
> build, kept as the record. Current values: `shell/README.md`.

> **Consolidated 2026-11-14.** The board-level findings in the original file — F-02 … F-07, F-09,
> F-11 … F-17, F-19, F-21 … F-23 — duplicate the board review that was resolved on 2026-11-14; the
> fixed values are in `pcb-v2.md` (board and stack sections) and the fab package. They are
> removed here. What remains open is the mechanical half: **F-01** (U7-to-bore), **F-10**
> (clip-to-ANT1 z gap) and **F-18** (absent outer case). **F-08** (shell order sheet) is now
> written in `shell/README.md`, and **F-20** (stale script header) is fixed. The board has since
> moved to the 0.26 mm stack / `FC378A67…`; the radii below are the reviewed build, and the 12 µm
> thickness change does not move any verdict.

## 1. Verdict

Do not send the shell out on a default ±0.2 mm SLA bore until the U7 gap is measured on a formed
board. U7 is a rigid 5 mm body on the inner face: the same note that says the package stays flat
(`pcb-v2.md` §2) puts its inner face about **0.30 mm** closer to the finger than the R9.77 figure in
the shell notes, leaving **0.17 mm** to the R9.30 bore instead of 0.47 mm. Nominal parts do not touch.
A bore that prints 0.2 mm large does. Before the print is released: form one board, measure that
face, and put ±0.1 mm and ring-axis-vertical on the shell order note (now written; see §5). The
board's own findings — stack, vias, divider, D1 — are closed; the current numbers are in
`pcb-v2.md` and the fab package.

## 2. Shell verification

The board-level hashes, DRC/ERC, counts, gerbers, BOM and CPL are in the package `README.md` and
`pcb-v2.md` and are not repeated here. The shell measurements:

| claim | measured | source | result |
| --- | --- | --- | --- |
| shell bore R9.30, channels 8.60 / 7.60 | material at z = 0 begins at **r ≈ 9.31** (probe step 0.011 mm); the outer rail reaches **r ≈ 12.09** | `freecadcmd` on `inner_shell.step` | the solid matches the README, not the old script header |
| STEP volume 771.8 mm³, one solid | **771.78 mm³**, 1 solid, valid, bbox **24.200 × 24.200 × 10.200** centred on the origin | FreeCAD 1.1.4 | match; this is the shell file to send |
| `Built` string | `rev3 2026-11-13 23:31 / 771.8 mm3 / … board 8.60 / cell 7.60` | FCStd Data panel | current |

The shell's seat is a true cylinder at the board's B.Cu face **R10.62**; the cell seat is **10.40**
with a **0.10 mm** bond line. The FCStd/STEP were cut to the 0.272 mm board envelope; the current
0.260 mm board leaves 12 µm more radial clearance, which does not change any finding.

## 3. Findings

The IDs are kept from the original review so the surviving cross-references still resolve.

| ID | severity | area | location | observation | evidence | recommendation | confidence |
| --- | --- | --- | --- | --- | --- | --- | --- |
| F-01 | MAJOR | mechanical | `ring.kicad_pcb` U7 at (12.500, 3.258), B.Cu; shell bore R9.30 | Not a nominal clash, and not only a paperwork mismatch. §2 says the package stays flat and the flex bends outside the pad ring. For a 5.00 mm body on the R10.62 seat that flat is a chord: sag `L²/8R = 25/(8×10.62) = 0.294 mm`. Inner face `10.620 − 0.294 − 0.85 = R9.48`. Gap to the measured bore R9.30 is **0.17 mm**. The notes use `10.62 − 0.85 = R9.77` and call the gap 0.47 mm, which is the number you get if the QFN bends with the cylinder. §2 says it does not. At the drawn size the chip is still outside the bore (the finger hole stays clear). The 0.30 mm is the whole of the SLA ±0.2 mm band: a bore printed at R9.50 meets the package; a bore at R9.10 opens the gap. Solder thickness and the 0.85 mm package height were not measured on a part. | §2 sagitta formula applied to U7's own 5 mm span; STEP bore probe, first material at r ≈ 9.31 | Form one board on the R10.62 seat and measure the inner face. If it is near R9.48, order the shell at ±0.1 mm (bore R9.40 leaves ~0.08 mm) or add a local relief. If the formed part really sits at R9.77, §2's flat-package sentence is the line to correct and F-01 drops. | verified as geometry; the formed shape is not yet measured |
| F-08 | MAJOR | DFM | `shell/` — no order sheet | **Addressed 2026-11-14 — the order sheet is now `shell/README.md` → “PCBWay order — form fields” (STEP, SLA/UTR 8360, ±0.1, axis vertical, supports, wash, resin, coupons).** At the time of the review, PCBWay SLA at the published default (±0.2 mm XY, auto orientation) was not what this part needed, and nothing in the order package said so. `pcbway-order.md` covers the flex only. The script and README require **ring axis vertical** (or the bore is a roof and the 8.60 mm channel stops being a Z dimension) and **±0.1 mm**, because the P8 floor is exactly 0.80 mm (`10.10 − 9.30`) and the cell-to-rim gap is **0.05 mm** (`12.10 − 10.50 − 1.55`). A +0.2 mm seat makes the cell 0.15 mm proud of the rim. At the time there was also no resin callout against skin contact and the potting compound. | `shell/README.md` process table; `CELL_TOP = cellInner + 1.55 + 0.05`; file list had no shell order sheet | The sheet now records: axis vertical, ±0.1, supports on the bore, wash/post-cure, resin compatible with the potting and with skin. Print the three coupons first. Split the shell to DLP if ±0.1 SLA is a surcharge that still leaves F-01 open. | verified |
| F-10 | MAJOR | mechanical | clip θ 5–13°, `build_inner_shell.py` | ANT1 body at y 1.25 ± 0.80 runs to **\|z\| = 3.55**. The clip starts at \|z\| = 3.70. The gap is **0.15 mm** on the axis the README calls ±0.1 when printed vertically, so 0.05 mm remains. The 0.35 mm radial clearance to F.Cu is real and is not the tight number. | ANT1 (2.550, 1.250), Wy 1.6 in `parts-data.js`; clip `z` 3.70–5.10 | Open the clip to \|z\| ≥ 3.90 or shorten the antenna keep-in. Do not quote 0.35 mm as the clip's margin. | verified |
| F-18 | QUESTION | mechanical | D1, ANT1 vs R12.10 | There is no outer case in the archive. D1's outer corner on the chord is about **R12.46**, 0.36 mm outside the stated cavity. ANT1's outer corner is about **R11.98**, 0.12 mm inside R12.10, which is inside ±0.2 if a case is ever built on that radius. The shell rails do not cover these parts; they only occupy \|z\| ≥ 4.30. | `parts-data.js` heights; `CELL_TOP` 12.10 | The case model has to clear R12.5 over D1 and R12.2 over ANT1/U2/U3, or those parts need pockets in the case. Cannot sign skin or beam containment without it. | verified (radii); the case itself is absent |
| F-20 | NIT | flex | `build_inner_shell.py` header and `r_outer` docstring | **Fixed 2026-11-14.** The header said 8.20 / 7.20 and a 10.45 seat while the executable constants are 8.60 / 7.60 / 10.40; a later edit that "fixed" the code to match the header would have undone the SLA margin. The header now matches the code, and `r_outer`'s docstring says 10.40 / 0.10. | script | Keep the README as the description; the header is now consistent. | verified, closed |

The ignored-DRC-rules note belongs to the board review, which is closed; none of the remaining
findings is a DRC waiver.

## 4. Appendix — radial and axial stack

Method: pads sit on a cylinder, the body is a straight chord. Inner (B.Cu) tip radius =
`sqrt(R² − (L/2)²) − H` with R = 10.620. Outer corner radius = `sqrt((R_c + H)² + (L/2)²)` with
R_c = 10.892 (the reviewed 0.272 mm build; the current 0.260 mm build puts R_c at 10.880, a 12 µm
change that does not move a verdict). Bore R9.30, stated cavity R12.10. Anything whose clearance is
under 0.20 mm is marked. Heights are `parts-data.js`. Solder standoff is not included.

| item | face | L × H mm | radius of the critical point | clearance | inside ±0.2? |
| --- | --- | --- | --- | --- | --- |
| U7 body centre, inner face | B | 5.00 × 0.85 | **R9.472** | **0.172 to bore** | **yes — fails a +0.2 bore** |
| Y1 | B | 2.0 × 0.50 | R10.07 | 0.77 to bore | no |
| U5 centre / corner | F | 3.0 × 0.83 | ~R11.62 / ~R11.8 | > 0.3 to R12.10 | no, if a case exists |
| ANT1 corner | F | 3.2 × 1.1 | **~R11.98** | **0.12 to R12.10** | **yes, against a case; the shell does not cover it** |
| U2 / U3 corner | F | 2.4 × 1.1 | ~R11.99 | ~0.11 to R12.10 | yes, same caveat |
| Q1, U6 | F | ≤ 2.1 × 1.1 | ~R11.9 | ~0.2 | borderline vs a case |
| D1 corner | F | 4.5 × 1.6 | **~R12.46** | **−0.36 vs R12.10** | shell window is open; the case is not in this archive |
| ANT1 vs clip | F | \|z\| to 3.55 | clip starts \|z\| 3.70 | **0.15 in z** | **yes vs ±0.2, 0.05 left vs ±0.1** |
| board in channel | — | 8.00 wide | channel 8.60 | 0.30 / side | no if the channel is Z (±0.1); yes if the print is laid flat and the channel becomes XY |
| cell in channel | — | 7.15 max, envelope 7.20 | channel 7.60 | 0.225 / 0.20 per side | no as a Z dimension; swelling is extra and unbudgeted |
| cell thickness vs rim | — | 1.55 max | seat 10.40, rim 12.10, bond 0.10 | **0.05** | **yes** |
| P8 floor | — | radial wall | 10.10 − 9.30 | **0.80 = the process minimum** | **yes for the ±0.2 radial error (0.60 worst case)** |
| BAT1 pads | B | 2.0 × 2.0, pitch 4.50 | on the seat, not a height | see `battery-selector.md` | pitch window, not a radius |

`battery-selector.md` still derives bore R9.72 as `10.62 − 0.90` and claims 67 µm over a 0.833 mm U7.
Both the bore and the 0.833 mm are stale, and the 67 µm figure ignores the chord. The viewer's jewel
slider is not the shell.

## 5. The shell order sheet

F-08 is closed by **`shell/README.md` → “PCBWay order — form fields”**, which carries the STEP
hash, the dropdown selections, the ±0.1/orientation notes, the critical dimensions and the
arrival checks. The requirements it had to cover:

- **Axis vertical** (ring axis along the build direction). Printed flat, the 8.60 mm board channel
  becomes an XY dimension with ±0.2 and the bore becomes a roof.
- **±0.1 mm XY** — the P8 floor is exactly 0.80 mm at nominal and the cell sits 0.05 mm under the
  rim. ±0.2 consumes both.
- **Supports on the bore**, then wash and post-cure; the bore is a sealing surface.
- **Resin** called out against skin contact and the potting chemistry — UTR 8360 is fit-only;
  EvoDent/DLP or a certified SLA resin for anything worn.
- **Three coupons**: the 8.60 board channel with the 0.80 rail, the 7.60 cell channel on the 10.40
  seat, and the P8 floor + pocket-ceiling wall section. Measure them before the shells are accepted.
- **DLP fallback** if ±0.1 SLA is a surcharge that still leaves F-01 open.

## 6. What one measurement closes

1. **U7's formed inner face.** Form one flex to R10.62, pot it in a printed bore, and measure. The
   geometry says R9.47 before solder; above R9.40, F-01 stands and the shell needs ±0.1 or a local
   relief.
2. **The CT 150732 sample:** tab pitch, tab width, tab thickness, inner radius. Pitch outside
   4.3–4.7 mm at 1.8 mm width misses BAT1; a radius other than 10.5 rebuilds the shell — do not shim
   it.
3. **The print itself:** bore R9.30, channels 8.60 / 7.60, P8 floor 0.80, checked on the coupons
   from §5.

The board's own open questions — re-quote, firmware UVLO, `/ANT`, the IADC range — are in
`pcb-v2.md` §11.

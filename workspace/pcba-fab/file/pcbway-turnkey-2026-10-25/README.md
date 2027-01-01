# Ring PCB — PCBWay turnkey package (2026-10-25)

Board file: `ring.kicad_pcb`  SHA-256 `3BCC0B4E3189E774…`  size 328,543 bytes
DRC: 0 violations, 0 unconnected, 0 schematic-parity.

> **Provenance note (2026-10-26).** After submission, the board's MPN fields were
> brought in line with this package's BOM (R11 → RC0201FR-0730KL / 30k / C138153,
> R12 → 0402WGF1002TCE / 10k / C25744, R71 → RC0603FR-0724RL / 24R / C137758) —
> fields only, **no geometry change, no gerber change**. The repaired board is
> SHA-256 `B982E7CF96B996DB…` (327,749 bytes). Everything quoted in
> `T-1Y6W1183037A` (2026-10-26) is built from the files in this package and
> remains valid.

## Fab
- 4-layer FPC, 52 x 8 mm, **0.272 mm**, 18 µm Cu, **RA copper**, ENIG, coverlay both sides.
- Min trace/space **0.075/0.075**.
- **No copper pour or plane inside 0–4.4 x 0–2.6 mm** (antenna keepout). ANT1 and its feed are the only copper there.
- **82 vias:** 34 through 0.60/0.30 (F–B); 33 blind laser microvia 0.30/0.10 (F–In1); 15 blind laser microvia 0.30/0.10 (B–In2). **Single lamination cycle** (no buried vias, no sequential lamination).
- **68 of 82 vias are in pads** → **filled and planarised, IPC-4761 Type VII**; not tent-only.
- **Local stiffener:** 0.30 mm FR4 on the **B side**, rectangle (15.85, 0.10)–(21.34, 2.70) — see `stiffener/` outline.
- Coverlay: openings over all pads; **BAT1 pads exposed** (no coverlay over them).

## Assembly
- Double-sided SMT on 0.272 mm flex (carrier fixture required): 0201/0402 passives, QFN40 0.40 mm (U3),
  WLCSP-25 2.075 (U1), LGA-14 (U4), SOT-23-6 (U5), 2016 crystal (Y1), SOD-523 (DZ1), SOT-323 (Q1).
- **Do not place:** C41, C42, L41 (DNP — antenna match, tuned after assembly).
- **No part:** J1, J2, TP1, TP2 (bare pogo/test pads).
- **Customer supplied:** BAT1 (curved LiPo cell) — not in BOM or CPL; hand-soldered after forming.
- Placement count: 37.
- 2.4 GHz match is tuned **after** assembly, with **L41 fitted and nothing plugged into J2**.

## Files
- `ring-*.g*` — gerbers (copper, mask, paste, silk, edge) + `ring-job.gbrjob`
- `drill/` — Excellon + drill map
- `ring-bom.csv` — turnkey BOM with MPN + LCSC, DNP column
- `ring-positions.csv` — CPL (Top/Bottom, mm, rotation)
- `stiffener/` — Eco1.User stiffener outline
- `ring-drc.json` — DRC report

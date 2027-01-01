# Assembly sheets - refs only, 2026-11-24

Two PNGs and a pin-1 table for the assembler. Generated from `ring.kicad_pcb`
(SHA `c0bf08bf…`) **read-only** - the board file is not modified, so the SHA
pinned in `../ring/pcb-v2.md` and in `../pcbway-turnkey-2026-11-22/` stays valid.

| file | contents |
|---|---|
| `ring-assembly-top.png` | 30 placements, top side, refs only, pin-1 dots |
| `ring-assembly-bottom.png` | 18 placements, bottom side, **mirrored** (as the operator sees it from underneath) |
| `polarity.md` | pin-1 coordinate per polarised part, board mm |

## Why these exist

The board carries **no silkscreen by design**, so the assembly drawing is the
only human reference for orientation. The Fab-layer PDFs in
`../pcbway-turnkey-2026-11-22/` are unreadable for assembly: the Value text is
1 mm high on 0.6 mm parts, so `B3SK3RGB-F6C0001HOU1930` and `C1 C2 C3` pile on
top of each other. These sheets plot **references only**, auto-placed in rows
above and below the board with leader lines, and draw a red **pin-1 dot** on
every polarised part.

`ring-positions.csv` still drives the machine; this sheet is what the operator
checks it against.

## What is drawn

- `Edge.Cuts` outline, including the 6.00 × 1.50 mm battery tongue
- pads for the side being shown, light grey; courtyard as a hairline
- no copper, no body fill, no values, no silkscreen (there is none)
- grey refs = bare landing, no part: `J1` pogo, `J2` SWD, `TP2` reset,
  `BAT1` cell pads (hand-soldered later, `BAT1` labelled on the tongue)

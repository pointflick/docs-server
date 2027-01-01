# ring footprint audit

Datasheet-driven pad / land-pattern / footprint checks for `ring.kicad_pcb`.

The authoritative expectations live in **`reference.yaml`**. The checker compares
them against three sources of truth:

| source | checked |
|---|---|
| `../ring.kicad_pcb` | placed footprint, side, pad count/numbers, pad size + position, pad layer set (copper / mask / paste), pad-to-pad gap, SMD pad attribute, unnumbered paste gauges, pad nets, F.Fab body, pin-1 silk marker |
| `../../../../lib/Library.pretty` | same geometry in the front-side frame, library side, paste, pad gap, pin-1 marker, and board-vs-library drift |
| `../ring.kicad_sch` | symbol presence, value, footprint field, `lib_id`, datasheet link, ref parity with the board |

Tracks, vias, copper pours, DRC and the stackup are **not** checked here. Use
`kicad-cli pcb drc` for electrical rules.

## Board electrical / geometry audit (`ring_board_audit.mjs`)

Companion scan for **tracks, vias, zones and clearances** (node, pure s-expression):

```bat
node ring_board_audit.mjs                     # find issues in ../ring.kicad_pcb
node ring_board_audit.mjs --verbose           # also advisory detail
node ring_board_audit.mjs --pcb C:\...\other.kicad_pcb
```

Minimum clearance threshold defaults to `0.075`; override with
`--clearance <mm>` (PCBWay standard affords 3 mil = 0.0762, so 0.075 is the
honest lower bound).

Checks: island splits per net (advisory — zone thermal reliefs bridge what a
track-graph cannot see), floating / dead-end vias, dangling track legs,
track-track / track-pad / pad-pad clearance (SAT OBB), via/pad drill + annular,
RF keepout spot-checks (ANT1 keepout must stay void in the In1 pour), inventory
of paste gauges, DNP attributes and NC pads.

**Connectivity authority is `kicad-cli pcb drc --schematic-parity`**
(`run_board_checks.cmd` chains both). This script findings on "island split"
nets are informational until DRC confirms.

## Board edge-clearance audit (`ring_edge_check.mjs`)

Measures **every copper feature to the Edge_Cuts outline** (F/B tracks sampled
every 0.15 mm, all pad shapes with `size.min/2` copper radius, all vias incl.
per-drill hole-edge distance, zone `filled_polygon` edges every 0.2 mm) and
prints per-class minima, worst offenders and PCBWay-rule cross-counts:

```bat
node ring_edge_check.mjs          # run against ../ring.kicad_pcb
```

Reference values used in the comparison (PCBWay published guidance):
trace/pour **< 0.20 mm** to outline gets flagged by their CAM; **hole to
outline ≥ 0.5 mm** is their general profiling advice (written for rigid CNC
routing — the FPC outline here is laser-cut, ±0.05 tolerance). Baseline
2026-10-27: **min = exactly 0.200 mm** (In-pour boundary + via pad at
(26.32, 0.50)); pads ≥ 0.300; no tracks within 0.6 mm; 4 drills between
0.35–0.45 mm (hole-edge reading) — all of which their engineer review passed.

## Run footprint audit

```bat
cd tx-ir\ring\ring\scripts
run_checks.cmd
```

or directly with KiCad's Python (`pcbnew` is only importable there):

```bat
"C:\Program Files\KiCad\10.0\bin\python.exe" ring_footprint_audit.py
```

Options:

| flag | meaning |
|---|---|
| `--only U3,U5` | check just these refs |
| `--format json` | machine-readable output (CI) |
| `--verbose` | print passing checks too |
| `--no-waivers` | ignore `known_issues` and show every defect as ERROR |
| `--reference PATH` | use a different YAML |
| `--pcb/--sch/--lib/--stock PATH` | override the paths in `meta.paths` |

Exit codes: **0** clean, **1** un-waived error, **2** only documented
`known_issues`, **3** tooling/reference error.

## How the reference is structured

```yaml
footprints:            # reusable land patterns, front-side convention
  C_0402_1005Metric:
    body: [1.0, 0.5]
    paste: true
    pads:
      - numbers: [1, 2]
        layout: row       # explicit | row | quad | grid
        axis: x
        pitch: 0.96
        size: [0.56, 0.62]

parts:                 # one entry per board ref
  C2:
    use: C_0201_0603Metric
    side: F
    value: 100nF
    schematic:
      lib_id: Device:C
```

Key rules:

* Pad coordinates are **footprint-local, front-side** (`+y` down), exactly as a
  `.kicad_mod` stores them. The checker rotates and un-mirrors placed instances
  back into that frame, so one description works for F.Cu and B.Cu parts.
* `size` is `[x, y]` mm. For `layout: quad`, `size` is `[radial, tangential]`.
* `paste`: `true` (paste on numbered pads), `false` (BGA / bare pads), `gauge`
  (paste supplied by unnumbered paste-only pads, the KiCad 10 0201 style).
* `mount` (optional): `smd` (default) requires every pad to be an SMD pad.
  Set it to `any` for a part with through-hole pads.
* `meta.options.min_pad_gap_mm` (default 0.05) is the minimum copper-to-copper
  gap allowed between pads of the same footprint. It is independent of the
  reference geometry, so it catches a land whose pads touch at a corner even if
  the YAML and library agree with each other.
* `nets` values are board net names; a leading `/` is optional, `*` is a
  wildcard, `null` means "no net" (including auto `unconnected-(...)` nets).
* `pin1_at` is a local point that must fall inside a marker-sized silkscreen
  item. It is how the checker proves a footprint has a visible pin-1/feed mark.
* Library footprints must be authored on **F.Cu** and flipped at placement.
  A library footprint whose header says F.Cu but whose pads are B.Cu is
  reported (`lib.pads.layers`) because placing it on the back inverts the pads.

## Known issues / CI

`known_issues` at the bottom of `reference.yaml` documents defects that are
accepted for now (ANT1 land, DZ1 value, wrong schematic datasheets, ...).
Matching findings print as `KNOWN` and make the tool exit **2** instead of 1.

When a defect is fixed, **delete its entry**. The check then becomes a hard
gate again. `--no-waivers` shows the raw state at any time.

## Adding or changing a part

1. Add/reuse a footprint template under `footprints:`. Take the land from the
   vendor datasheet (recommended pad drawing), not from the current board.
2. Add the ref under `parts:` with `use`, `side`, `value`, optional `nets`, and
   the schematic fields you want enforced.
3. Run `run_checks.cmd --only <REF> --verbose`.
4. Update `sources:` with the document and the table/figure the numbers came
   from.

The YAML is parsed by a small built-in reader (no PyYAML on the KiCad
interpreter). It supports nested maps, `- ` sequences, inline `[a, b]` lists,
quoted/plain scalars and comments - keep new content inside that subset.

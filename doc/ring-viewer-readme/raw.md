# Ring viewer — README

Single-file interactive diagram of the ring's radial stack and battery fit.

**`const RING` in `index.html` is the source for the geometry and placement numbers** — the
README's numbers table and change log are its written copy. `pcb-v2.md` records the
decisions and open work and links here; `battery-selector.md` carries the cell envelope.

---

## How to run

Python 3, standard library only — **nothing to `pip install`**. Run everything from
`code/ring-viewer`.

### Snapshot — no server, works by double-click

```bash
cd code/ring-viewer
python sync_pcb.py
```

Then open `index.html` in any browser (Windows: `start index.html`; macOS: `open index.html`).

That generates `parts-data.js` + `pcb-data.json` from
`../../pcba/ring/ring.kicad_pcb` (override with `--pcb path/to/board.kicad_pcb`).
Re-run it after a board edit and refresh — the page shows whatever the last run produced.
The **bend lengths come from that board's zones** — the four cross-hatched `In1.Cu` strips
between the islands — not from a table (see
[Bend zones](#bend-zones--where-the-lengths-come-from)).

### Live — current on every reload

```bash
python sync_pcb.py --serve
```

It prints the URL and opens it: **http://127.0.0.1:8777/index.html**. The server re-parses
the board on every `/pcb-data.json` request, so a plain refresh always shows the current PCB.
`Ctrl-C` stops it. `--serve 8080` picks another port, `--pcb <path>` another board file.

### Watch — double-click, but still current

```bash
python sync_pcb.py --watch
```

Rewrites `parts-data.js` / `pcb-data.json` whenever the board file changes (polls the mtime
once a second). Leave it running and a plain **reload of a double-clicked `index.html`** shows the
current board — no server, no browser flag. This is the middle ground between the two above.

The battery-end **tongue is a fixed 6.00 mm** and is not part of the arc, so `--tongue 6.0`
(default) subtracts it from the outline: resizing the board body moves `board` (and every angle)
while the tongue length stays put. `--tongue 0` treats the whole outline as the body.

**Why a snapshot is needed at all.** A `file://` page has an opaque origin, so `fetch()` and
`XMLHttpRequest` to a local path are refused by CORS before the file is even opened, and the
File System Access API needs a secure context (`https` or `localhost`) so it throws
`SecurityError` there too. The only local resource a `file://` page can read is one referenced by
a tag — `<script src>`, `<img>` — which is exactly why the snapshot is a `.js` file. Use `--serve`
if you want a real round-trip to the board on every reload; `--watch` and a manual
`python sync_pcb.py` are the ways to keep the tag-loadable copy current.

### Telling them apart

The line under the title reads either

- `17 packages · board 39.00 mm + 6.00 mm tongue · bends from 4 bend zones · live from ring.kicad_pcb · <timestamp>` - served, current
- `17 packages · board 39.00 mm + 6.00 mm tongue · bends from 4 bend zones · snapshot from ring.kicad_pcb · <timestamp>` - opened from disk
- `<board>.kicad_pcb: no outline/parts yet · 0 zones · drawing the hand fallback` - the board has no
  geometry yet (a freshly created board), so the page keeps the values in `const RING`

**Reload data** re-runs that lookup without a page refresh. If it says `No data`, the sidecars
are missing — run `python sync_pcb.py`.

|  | snapshot | live |
|---|---|---|
| open with | double-click `index.html` | the URL `--serve` prints |
| freshness | last `sync_pcb.py` run | every reload |
| server required | no | yes (while you work) |

Nothing else needs installing: the page is plain HTML/SVG with no imports, no CDN, no
`npm`. Details of what is read out of the board are in
[Live PCB sync](#live-pcb-sync) below.

---

## Tabs

**Plan** (default) — the ring, wall section, angles and lists, one scroll. Detail below.

**Pads** — the BAT1 landing, drawn to scale for the tail vendor: the two pads, the
**1.3 mm bare gap**, the 1.35 mm edge margins, the 3.3 mm centre pitch (= the tail's 3.3 mm centres) and the 2.0 mm pad
length, all dimensioned. Two sliders lay a candidate tail over it — **tab width** and
**tab pitch** — and the overlay turns green or red against the acceptance rule
`|p − 3.3| ≤ pad − tab` (for the real 1.5 mm tab that is 2.8–3.8 mm, so the CT 150732's
3.3 mm centres sit dead centre). A locator strip below
shows where the landing sits on the live flex length, and the text block repeats the spec in words.

**Ring plan**
- The ring from above with **true arcs**: flex/components 0–207.9°, cell 206.5°→end (the length
  slider drives the end angle), BAT1, ANT1, antenna keepout, gap to the far edge.
- **Components**: each rigid package is a **straight rectangle (chord)** on the curve — length =
  the part's body, height = H (F.Cu outward, B.Cu inward) — while its **pads stay on the flex as
  arcs** and peek out at the package ends. That's the real rigid-package-on-a-curved-flex picture.
- **Badges**: each component carries a circular ref badge (`SW1`, `U7`, `D1`, …) outside the ring
  for F.Cu and inside the bore for B.Cu, tied to its body by a leader. Hover a badge, its body
  or its list row — all three highlight and the tooltip gives face, body L × W × H, area, x/angle. Hovering highlights both.
- **Total wall** dimension (bore → cavity) drawn at 210°, also a stat card.
- **Bend gaps** — the five stiff islands are drawn as straight chords joined by four rounded bends,
  and each bend's **length is the x extent of its hatched zone on the board** (see
  [Bend zones](#bend-zones--where-the-lengths-come-from)): **3.57 / 3.90 / 3.64 / 3.49 mm** on the
  routed ring board. Each gap and the two ends carry the **zone length, the formed arc and the
  turn angle**; the arc adds whatever the jewel S-bend takes, so a gap next to the raised island
  reads `3.57 → 3.66 mm`. The MCU island is a raised **jewel**: the sidebar slider sets its
  midpoint lift (**0.63 mm** default), the two adjacent S-bends take up the extra arc
  (**≈0.17 mm** here), and the card states the **U7 tip radius**, the **PCB bore** and the
  **allowance between them**. At the built lift the tip is **R9.754**, i.e. **0.03 mm outside**
  the R9.72 bore. The stops no longer cross: the bore needs **0.60 mm** and the forming limit
  (R/t 16) allows **0.72 mm**, so the card shows a real **0.60–0.72 mm** window and the two
  S radii (**R4.8 / R5.7** at the built lift). A dotted **finger clearance** circle is separate
  from the jewel: a flat island is a tangent, so it uses `R_BI − H` — **U7 at 9.77** — and is
  capped by the 9.72 bore, where it sits.
- **BAT1** pad-group arc on B.Cu spanning 195.8–206.5° over `x 36.74–38.74 mm` (2 pads, centre
  201.1°).
- **ANT1** marker with its angle (13.6°) and the keepout span (0-29.3°).
- Pad labels (BAT1, J1) are tied to their blocks with a dotted leader — J1 sits inside the bore.
  **SW1** (the B3U-1100P touch button) is drawn as a normal F.Cu package and carries its own badge;
  its three-pad land is in the tooltip and the list row, not as a separate pad block.

**Wall section** — the stack at the cell's mid-span, magnified, with every radius tick
(R9.72 … R12.10). The cell body is drawn starting **inside** the flex (R10.50): its tail lies
between the body and the B.Cu pads, so the 1.5 mm body covers the 0.260 mm board radially.

**Angles** — 0–360° map of flex / keepout / cell, including the ANT1 position.

**Lists** — Layers (radii, thickness, angular span) and Components (ref, package, body, area,
x/angle — plus **BAT1**, **J1** and the **BAT1 tail** as their own rows; **SW1** is a part row
that also carries its three-pad land). Both are
hover-linked to the drawing. A **Copy** button beside the Components header copies every row
as plain text (cell model + max length, pads, switch land, tail, parts).

**Controls** — a **Battery model** selector, defaulting to the selected **CT 150732**
(`battery-selector.md`); it sets the cell's thickness / width / length and draws its
**1.5 × 3.0 mm** tabs on 3.3 mm centres back over the BAT1 pads. A **Cell data** card under it is **collapsed by
default** — open it for the whole datasheet (capacity, voltages, charge/discharge, impedance,
temperature window, life, mass, tail, certs, doc number) straight from `RING.battery.models`.

## Controls

| control | range | effect |
|---|---|---|
| Cell length | 20 → 32 mm | **outer arc** (vendor convention, 外弧长) |
| Battery model | CT 150732 / HL156825 | sets L, w and t together — thickness and width are **not** free parameters |
| Fit maximum | — | sets L to the antenna limit |
| Reset | — | the model's own size (32.0 × 7.2 × 1.5; vendor 7.00 nominal) |

The **fit max** is recomputed from the geometry and shown as *max for this stack*; it is
limited by the antenna keepout (x = 0), not the shell. The slider itself runs out to the
longest selectable model, so an over-long cell can be shown instead of being clamped away —
anything past 0° is painted red and labelled **overrun X mm** (the stats card shows a
negative *gap to far edge*).

---

## Bend zones — where the lengths come from

A flex bend is a **strip of copper that is allowed to bend**: the stiff islands are solid pour,
the bends are either left bare or poured as a **cross-hatch** (the FPC convention: hatched copper
flexes, solid copper does not). The viewer therefore does not carry a bend length table —
`sync_pcb.py` reads it off the board.

`zones()` reads every `(zone ...)` block, keeps the outline of each (`polygon`, else
`filled_polygon`; arcs are taken by their start / mid / end points) and turns it into a flat
bounding box. `zone_geometry()` then keeps only the **full-band strips** — a bend or an island
pour spans the whole 8 mm flex width, whereas a pour fragment (a thermal spoke, a stub, a
BAT1/SWD landing) does not. The first matching rule below decides:

| the board draws | what is used as the bend |
|---|---|
| **cross-hatched pours** (`fill (mode hatch)`) between the solid islands | the hatch strips — their `x0…x1` is the bend |
| **rule areas / copper-kept-out strips** between the pours | the strips themselves |
| **one pour per island**, nothing in the bend | the space between consecutive pours |
| the bend strips themselves, nothing poured between them (< 50 % of the board covered) | the strips |
| **one continuous pour** (no bends cut into it) | nothing — falls back to `ISLAND_W` |
| no zones at all (a fresh/empty board) | nothing — falls back to `ISLAND_W` |

On the routed ring board this reads four hatched `In1.Cu` strips and nothing else:

| bend | zone | length |
|---|---|---|
| RF / MCU | 4.814–8.386 | **3.57 mm** |
| MCU / touch | 15.922–19.824 | **3.90 mm** |
| touch / OR | 24.234–27.875 | **3.64 mm** |
| OR / charger | 30.799–34.292 | **3.49 mm** |

which leaves the islands at 0–4.81 (RF), 8.39–15.92 (MCU), 19.82–24.23 (touch), 27.88–30.80 (OR)
and 34.29–39.00 (charger) — close to, but not the same as, the old hand table.

The bend **length is the zone's flat x extent**; islands are then the board between the bends, so
`islands`, `gaps` and `ends` all move together when a zone is redrawn. Each row of the **Bend
zones** list carries its source and layer (*hatched pour · copper · In1.Cu*, *rule area ·
keepout · F.Cu*, *pour gap · copper · F.Cu*), the hint under it says `lengths from …`, and the
header line says `bends from N bend zones` or `bends from island table`.

A bend strip has to span the band in **y** (≥ 70 % of `Edge.Cuts`' y extent, falling back to
8.0 mm) and be narrower than 95 % of the board in **x**, otherwise it is ignored — that is what
keeps the antenna keepout (2.6 mm wide) and the many pour fragments out of the count. A strip
must be at least **0.30 mm** long (`MIN_BEND`), and a hatched or kept-out strip within
**1.0 mm** of a board end (`END_MARGIN`) is a free end, not a bend between islands: the ring
board's 0–0.50 and 38.42–39.00 hatch strips are ends and are ignored.

Strips that merely touch at a shared edge are **not** merged even though KiCad's outlines overlap
by a few microns there (pours and hatches tile the board); two reads of the same strip — e.g. an
F.Cu and a B.Cu copy — are fused when they overlap by half the smaller width. Merging on any
overlap at all swallowed the island next to each bend.

To use a different board: `python sync_pcb.py --pcb path/to/board.kicad_pcb`, or `--serve` /
`--watch` with the same flag. The four bends are expected but not assumed — 2 or 6 resolve just
as well, and the jewel's two adjacent bends keep their index.

---

## Numbers — the single source

Everything geometry-side starts in **`const RING`**, the first `<script>` in `<head>` of
`index.html`. It is grouped into `mm` (geometry), `cell` (slider defaults), `draw`
(scales/centres), `colors`, `parts` (component list) and `jewel`. The derived radii and
angles are computed, not stored. The live sidecar additionally overrides `board`, `parts`,
the pad groups and the `islands`/`gaps`/`ends` that the **bend zones** define; those rows are
marked **live** or **sync output** below.

| group | key | value | meaning |
|---|---|---|---|
| `mm` | `cellInner` | 10.50 | **the anchor** — the CT 150732's free-state inner radius. The whole stack is derived from it |
| | `tailH` | 0.12 | cell tail (tab) build height, cell body → B.Cu copper |
| | `l1` | 0.90 | component allowance over the tallest B.Cu part (U7 0.85 mm) |
| | `flex` | 0.260 | 4-layer PI — **PCBWay's 0.26 mm default**; its material stack builds to **259 µm** (`pcbway-order.md` §4), so the 1 µm here is rounding |
| | `adhesive` | 0.10 | cell → case wall |
| | `board` | live | **body** flat length = neutral-axis length; `sync_pcb.py` subtracts the fixed 6.00 mm tongue from the outline (`--tongue`) and overwrites the fallback (currently 39.00 mm → 207.9°) |
| | `cellStartX` | live | cell body west edge = BAT1 pad east edge; `sync_pcb.py` keeps it on the landing (currently 38.74 mm) |
| | `padX` | live | BAT1 pad centre (currently 37.74 mm) |
| | `antX` | live | ANT1 centre |
| | `keepout` | 5.5 | antenna keepout width |
| `cell` | `length` / `width` / `thickness` | 32.0 / **7.2** / 1.5 | the CT 150732 **design envelope** (7.00 vendor nominal, 7.15 max) with the 0.05 fit allowance; set by the **Battery model** selector, not by sliders |
| `draw` | `planScale` | 21.5 | px per mm |
| | `planCenter` | [455,318] | must match the 910 × 640 viewBox |
| `colors` | — | — | flex, cell, comp, gap, adhesive, case, bore, keep, fcu, bcu, bend |
| `parts` | `ref` / `name` / `face` / `x` / `y` / `Lx` / `Wy` / `H` | — | key components: flat x/y, body size, height |
| `bat1` | `x0` / `x1` / `padL` / `padW` / `pitch` / `h` / `face` / `y` | live 36.74–38.74 / 2.0 / 2.0 / 3.3 / 0.035 / B / 2.35 / 5.65 | battery landing, **2 pads on B.Cu** (1 = 3.8V, 2 = /BAT-); replaced by the synced footprint |
| `j1` | same keys | live 28.13–30.53 / 2.4 / 2.4 / 4.4 / 0.035 / B / 1.80 / 6.20 | charging contacts, 2 pogo pads Ø2.4 on B.Cu; the footprint's duplicate F.Cu copies are folded away |
| `sw1` | `x0` / `x1` / `pads` / `face` | live 19.93–24.13 · 3 pads · F · body 3.0 × 2.5 × 1.6 | **touch button land** — the MTCH112 + TP1 landing is gone (2026-11-15); SW1 is the **OMRON B3U-1100P** (`Library:SW_B3U-1100P`) at (22.03, 5.18). Pads 1/2 0.8 × 1.7 at x ±1.7 (`/TOUCH_INT`, `GND`), pad 3 0.8 × 1.1 at y +1.65 (`GND`). The part row carries the body: **3.0 × 2.5 mm** Fab outline and **1.60 mm seated** — 1.2 mm case plus the 0.4 mm actuator, confirmed by the STEP's 1.2/1.6 planes (`PKG_H`) |
| `islands` | `name` / `x0` / `x1` | 5 spans | **sync output** — the board between the bends, so they follow the zones: `0…bend1.x0`, then `bendN.x1…bendN+1.x0`, ending at `board`. Live: **0–4.81** RF · **8.39–15.92** MCU · **19.82–24.23** touch · **27.88–30.80** OR · **34.29–39.00** charger |
| `gaps` | `x0` / `x1` / `name` / `note` / `zoneW` | 4 spans | **sync output** — the **bend zones** read off the board (see [Bend zones](#bend-zones--where-the-lengths-come-from)); `zoneW` is the zone's own flat length, `note` its kind/layer (`hatched pour · copper · In1.Cu`). Live: 4.814–8.386, 15.922–19.824, 24.234–27.875, 30.799–34.292 mm. The hand table in `RING.gaps` is the fallback when no zones resolve |
| `ends` | `[antenna, battery]` | **sync output** | free board outside the first/last island; both live ends are 0 here (the islands reach the board ends), otherwise end B is taken by the cell tails |
| `zones` | `name` / `layer` / `keepout` / `hatch` / `x0…y1` | **sync output** | every zone / rule area on the board, with its flat bbox — the raw input the bends are resolved from |
| `zoneSrc` | text | **sync output** | where the bend spans came from: `hatched pour`, `rule area`, `pour gap`, `island table (no bend zones on the board)` or `no geometry (empty board)` |
| `jewel` | `island` / `raise` | 1 / **0.63** | raise the MCU island: `raise` is the midpoint lift; the two adjacent S-bends take up the extra arc. Against the live island (U7 5 × 5, H **0.85**, MCU island **8.386–15.922** from the hatched zones, gaps 3.572 / 3.902) the built 0.63 gives tip **R9.754** vs bore **R9.720** = **+0.03 mm**. The bore needs **0.60**, the forming limit (R/t 16) allows **0.72** — so `jewelLimits()` returns a real **0.60–0.72** window. The sidebar prints tip / bore / allowance / verdict live |
| `battery` | `model` / `models` / `tail` | **CT150732** | selected cell + its datasheet row (`capacity`, `voltage`, `charge`, `discharge`, `impedance`, `temp`, `life`, `mass`, `tail`, `certs`, `src`) and the 1.5 × 3.0 mm tab geometry (1.8 mm gap, 3.3 mm centres) |

**There is no `bore` key.** The chain is material-driven, so it runs cell → board:

```
PCB inner radius = cell inner + tail height
bore             = PCB inner radius − component allowance
```

Derived:

```
R_CI  = cellInner              = 10.500   cell body inner (the anchor)
R_BI  = R_CI + tailH           = 10.620   B.Cu face = PCB inner radius
R_FO  = R_BI + flex            = 10.880   F.Cu face
R_N   = R_BI + flex/2          = 10.750   neutral axis
BORE  = R_BI − l1              =  9.720   finger surface (written back to mm.bore)
R_CO  = R_CI + t               = 12.000   cell body outer at t = 1.5
R_case= R_CO + adhesive        = 12.100   cavity, t = 1.5
DPM   = 180/π / R_N            = 5.3298 °/mm of board
A_BOARD = mm.board × DPM       = 207.86° at the live 39.00 mm
A_CELL0 = mm.cellStartX × DPM  = 206.48° at BAT1 x1 = 38.74
A_MAX   = 360 − A_CELL0        = 153.52°
```

Live formulas:

```
cell span    = L / (R_CI + t) × 180/π
max length   = A_MAX/57.296 × (R_CI + t)      → 32.2 mm at t = 1.5
gap to edge  = (360 − end) / 57.296 × (R_CI + t)   (negative = overrun)
capacity     = the model's own ratings when it has them (CT 150732: 22 mAh nominal,
               ≥18 mAh rated, 0.2C / 3.0 V cut); the legacy HL156825 falls back to the
               linear volume estimate k = (L/25) × (t/1.5) × (w/6.8)

jewel jHalf  = (island width / 2) / R_N
jewel step   = raise / cos(jHalf)                       radial lift of the U7 chord
jewel tip    = (R_BI + step) × cos(jHalf) − H_U7         H_U7 = 0.85 mm
jewel allow. = tip − BORE                               < 0 = inside the finger bore
finger bore  = min(BORE, R_BI − H) over every B.Cu part
```

At the live island (**7.536 mm wide → 3.768 mm half-width, jHalf 0.3505 rad, cos 0.9392**) the
tip is `(10.620 + 0.6708) × 0.9392 − 0.85 = 9.754` against a 9.720 bore, so the built 0.63
raise **clears the bore by 0.034 mm**. The bore stop is `raise = 0.60`; the S-bend reaches the
R/t 16 forming limit at `raise = 0.72` (L = 3.572 mm → R4.16). The window is therefore
**0.60–0.72 mm** and the card reports it as a range.

The dotted **finger clearance** circle is the flat-island tip, `R_BI − H`, capped by the bore.
A flat island is a **tangent** to the neutral-axis circle at its midpoint (`pcb-v2.md` item 10:
the MCU flat is not a formed step), so the tip is **U7 at 9.77** and **U5 at 9.79** — both clear
the 9.72 bore, and the circle sits on the bore. The chord the plan draws for a non-raised island
sags *inside* `R_BI`; that is a drawing artefact, not a part intrusion, and the jewel `step`
cancels it on the MCU island.

The header subtitle and footer are generated from these too — don't edit them by hand.

---

## Where to edit what

| you want to change | where |
|---|---|
| geometry / radii / angles | `RING.mm` (top of `index.html`) — `cellInner` + `tailH` set the whole stack |
| start-up values (L, w, t) | `RING.cell` |
| scales / centres | `RING.draw` |
| colours | `RING.colors` |
| component list / positions / heights | `RING.parts` |
| raised MCU island | `RING.jewel` (`island`, `raise`) — the S-bend arc is solved from `raise`; the allowance vs the bore is derived in `jewelTip()` |
| **bend lengths** | the board itself — the four cross-hatched `In1.Cu` bend strips in `pcba/ring/ring.kicad_pcb`; `sync_pcb.py` reads them in `zones()` / `zone_geometry()` |
| island fallback / names | `sync_pcb.py` → `ISLAND_W`, `ISLAND_NAMES`, `island_geometry()` (used only when the board has no usable zones) |
| cell datasheet / ratings / tail | `RING.battery.models` (each model carries its own spec row) |
| ring + component drawing | `renderPlan()` |
| wall section | `renderWall()` |
| angle map | `renderAngles()` |
| layer list | `renderList()` |
| component list | `renderParts()` |
| stat cards | `renderStats()` (it also writes the header subtitle + footer) |
| cell data card | `renderCellInfo()` (the card itself is a `<details id="cellCard">`, closed by default) |
| tooltip contents | `tipHtml()` / `partTip()` |

### Adding a layer
Add one object to `layers()`:

```js
{ id:'new', name:'Name', r0:12.10, r1:12.40, color:'#ddd', note:'what it is' }
```

The plan, the layer list, the wall section and the tooltip all iterate that array —
no other edit needed. Keep `r0 < r1` and the array ordered from the bore outwards.

### Changing the cell
The cell layer is derived from `S.t`, and the stack is derived from the cell:
`R_CI = mm.cellInner`, `R_BI = R_CI + mm.tailH`, `bore = R_BI − mm.l1`. Change
`RING.mm.cellInner` (a different cell's inner radius) or `tailH` (a different tab build)
and the bore, F.Cu, neutral axis, angles, slider cap and every label move together.
If the vendor quotes a *mid-surface* length instead of the outer arc, the span formula
becomes `L / (R_CI + t/2)` — change it in `renderPlan()`, `renderAngles()`,
`renderStats()` and `maxLen()`.

---

## Update procedure

1. Change the number in `RING` here first. (Cell-envelope limits still come from
   `battery-selector.md`.) For a board move, save the PCB and let `sync_pcb.py --watch`
   rewrite `islands` / `gaps` / `ends` — do not hand-edit those.
2. Mirror it in `RING.mm` (or `RING.cell` for slider defaults).
3. Reload the page — the footer, slider cap and stats recompute.
4. Check the wall labels still fit (they are placed by width; very thin
   layers get leader lines automatically).
5. Add a line to the change log below.
6. Update `pcb-v2.md` only if the change affects a decision, a constraint, the fab note or an
   open item — and update its board SHA/status line.

---

## Live PCB sync

`RING.parts`, `RING.mm.board` and the island/gap spans are hand-maintained fallbacks; the
sidecars from [How to run](#how-to-run) replace them. The page tries the live JSON first,
falls back to the snapshot, and finally to the hand table — so it still opens on a machine
that has never run the script, and on a board that is still empty (it then says so under the
title instead of pretending the fallback is live).

**Freshness.** `refreshData()` runs on every load. The live path already re-parses the board per
request; the snapshot is injected as `<script src="parts-data.js?t=…">` with a timestamp, so a
plain reload (or double-click) never reuses a cached copy. Do not add a static
`<script src="parts-data.js">` back into the page — that is exactly what made reloads show old
data.

**Why not just point at a path.** A browser will not read an arbitrary local file:
`fetch()` from `file://` is blocked, and `showOpenFilePicker()` throws `SecurityError` on an
opaque origin (this is what broke the first attempt at a picker). The snapshot script and the
little server are the two ways round it.

What it pulls out of the board (default `pcba/ring/ring.kicad_pcb`):

| field | source |
|---|---|
| `RING.mm.board` | max x on `Edge.Cuts` **minus the fixed tongue** (`--tongue`, default 6.00 mm); the raw extent is reported as `outline` |
| parts | every footprint whose ref starts `U`/`L`/`D`/`Q`/`Y`/`SW` (optionally a second letter, so `DZ1` counts) or `ANT` — this is what brings `SW1` in |
| `x` / `y` | the footprint `at` |
| `Lx` / `Wy` | the `*.Fab` outline bbox (lines, rects, arcs, circles), else the pad bbox; pin-1 dots under 0.25 mm are ignored so a marker cannot inflate the body |
| `face` | `F.Cu` / `B.Cu` |
| `id` | ref lower-cased (drives the hover highlighting) |
| `H` | `PKG_H` seated-height table first, then a VRML scrape of the model in `kicad/lib/3D/`, then **0.8 mm** |
| `RING.mm.antX` | ANT1's x |
| `RING.bat1` / `RING.j1` / `RING.sw1` | landing geometry (x0/x1, padL/padW, pitch, y, face, `pads`) read from those footprints. Pads are grouped by number, so J1's duplicate F.Cu/B.Cu pogo pads count once (the footprint face wins); SW1 returns all three pads with their nets. `face` comes from the pad layers, so BAT1 stays on B.Cu while its footprint is on F.Cu |
| `RING.mm.cellStartX` | `bat1.x1`, the pad east edge — the cell body starts there |
| `RING.battery.tail.bodyStart` | same value, so the vendor tail lies back over the pads |
| `RING.gaps` / `RING.ends` | the **bend zones**: each hatched / kept-out strip's flat x extent (see [Bend zones](#bend-zones--where-the-lengths-come-from)), else the spaces between island pours, else `ISLAND_W` |
| `RING.islands` | the board between those bends — `0…bend1.x0`, `bendN.x1…bendN+1.x0`, `bendN.x1…board` |
| `schema` | **2** — the page refuses a payload with a different schema and keeps the hand fallback, so a `--watch` process left over from an older `sync_pcb.py` (one that does not know `SW1`) cannot hide the switch |

`applyPcb()` finishes by calling `deriveAngles()`, which rebuilds `A_BOARD` / `A_CELL0` /
`A_MAX` / `A_ANT` / `A_KO` / `A_PAD` from the (possibly updated) `RING.mm` — the angles are not
constants, so a live board with a different length or landing renders correctly.

**Height sourcing:** the board file carries no height, so `PKG_H` is the authority — it is small
and hand-checked against the datasheets. The VRML scrape is only a fallback for a package that
isn't in the table. Two things to know if you extend it:

- StepUp writes VRML in units of **2.54 mm** (the `scale 0.3937` model transform), so the raw
  z-extent must be multiplied by 2.54. Without that every scraped height came out ~2.5× too
  small (U6 read 0.35 mm instead of 1.10).
- A body outline under-reports a **leaded** part: it usually stops at the body and omits the
  lead stand-off. That is why `PKG_H` wins for SOT-23/SC-70/SOT-323 and similar.

`--no-scrape` skips the model lookup entirely and uses `PKG_H` only. Add new packages to `PKG_H`
when a part lands on the board — a missing key silently falls through to `default` at 0.8 mm.
The 2026-11-22 sync added **`SW_B3U-1100P` 1.60** (the touch button) and **`LED_B3SK3RGB` 0.65**
(the 1010 RGB LED; its `LED_B3SK3RGB` ref does not match the `B3SK3RGB-…` model filename, so the
table has to carry it rather than the scrape).

---

## Assumptions / known limits

- Board length is the **neutral-axis** length and is read live from the outline; at
  39.00 mm it wraps 207.86° (39.00 / 10.750 rad), not a number taken from the bore radius.
  Trimming or extending the board re-derives every angle, the island spans and the length cap.
- **Bend lengths are physical, not tabulated.** They are the flat x extent of the hatched bend
  strips on the board; once the board has zones, no `RING.gaps` value is in play. `ISLAND_W` only
  covers a board whose pour runs continuously through the bends (nothing to measure) or that has
  no zones yet — the header line and the bend list both say which source is live.
- **The outline is 45.00 mm, the body is 39.00 mm.** The battery-end tongue (6.00 × **1.50 mm**,
  formed down onto the cell; its width is not modelled here, only its length) is not part of
  the arc, so `sync_pcb.py` subtracts a *fixed* tongue
  length (`TONGUE_LEN`, `--tongue MM`) from the `Edge.Cuts` extent. Resizing the body moves
  `board`; the tongue length is a design constant, not something the outline reports back.
- **The jewel is judged against the bore, not against a clearance target.** `renderJewel()`
  states the U7 tip radius and the difference from `MM.bore`: at the built raise the tip is
  **outside** the bore by 0.03 mm, so the jewel clears. The dotted *finger clearance* circle
  answers a related but different question — see the next bullet.
- **The finger clearance is the flat-island tip.** A flat island is a tangent, so the B.Cu
  face is at `R_BI` at its midpoint and the tip is `R_BI − H`: U7 (0.85) 9.77, U5 (0.83) 9.79.
  Both clear the 9.72 bore, so the dotted circle is capped at the bore. The plan's chord for a
  non-raised island sags inside `R_BI`; that is a drawing artefact, not a part intrusion.
- **The jewel now has a legal window.** With the zone-derived MCU island (8.386–15.922) and
  the 3.572 mm RF/MCU bend, the bore needs a **0.60** raise while the R/t 16 forming limit
  allows **0.72**. `jewelLimits()` returns a real 0.60–0.72 window; the built **0.63** sits
  inside it.
- Cell length is the **outer arc**, matching the vendor drawing (`外弧长`).
- **The stack is anchored on the cell, not on the bore.** `cellInner` (R10.50) is the vendor's
  free-state inner radius; the tail adds `tailH` (0.12) to give the PCB's inner (B.Cu) face at
  R10.62, and the bore is that minus the 0.90 component allowance = **R9.72 (Ø19.44)**. This is
  the call `battery-selector.md` left open (open the cell onto the flex, or move the stack in);
  it moves the board outward and grows the finger hole from Ø18.90 to Ø19.44.
- **The cell body covers the board.** The tail lies between the body and the B.Cu copper, so the
  body shares the tail's base plane: it starts 0.12 mm inside B.Cu (R10.50) and spans
  10.50–12.00 mm — through the 10.62–10.89 mm flex. The viewer draws that overlap rather than a
  clean "flex → gap → cell" stack; the cavity is R12.10.
- BAT1 sits at the board's **east end**: pads 2 × 2 mm on B.Cu, currently x 36.74–38.74,
  y **2.35 / 5.65** on a **3.3 mm pitch** (pad 1 = 3.8V, pad 2 = /BAT-). The cell body starts
  on the pads' east edge (38.74), so the 32 mm CT **finishes 0.15 mm short** of 0° on the
  39.00 mm outline — no overrun, but almost no spare (fit max 32.2 mm).
- J1 is drawn on **B.Cu** — that is where the footprint sits on the current board (pads
  x 28.13–30.53, y 1.80 / 6.20). Its F.Cu duplicates are the same pad numbers and are folded in
  the sync.
- **SW1 replaces TP1.** The capacitive touch landing is gone; the touch is the **OMRON
  B3U-1100P** at **(22.03, 5.18)** on F.Cu, body 3.0 × 2.5 × 1.6 mm. The plan/viewer follow the
  board footprint; `pcb-v2.md`'s 2026-11-17 pivot note still quotes the earlier (21.94, 5.80).
- The far cell edge stops at x 0 (antenna keepout).
- Capacity is the **model's own datasheet rating** (CT 150732: 22 mAh nominal, ≥18 mAh rated at
  0.2C / 3.0 V cut). The legacy HL156825 model still uses the linear volume estimate from the
  25 × 6.8 × 1.5 baseline.
- Antenna proximity is **not** enforced — the max is geometric. The last few mm are
  RF-expensive; let the S11/radiated test set the real limit.
- Case wall thickness is not known; the drawing shows the cavity only.
- The plan draws the flex and cell as their true arcs; the wall section is the radial stack at
  the cell's mid-span, where every layer exists.
- Component wedges show the **angular position** (flat x) and **height** (radial). The flat `y`
  (across the 8 mm band) is not visible in a plan projection — it is in the tooltip only.

---

## Change log

Append a line for anything you change, so the next session can see what moved and why.

| date | change |
|---|---|
| 2026-10-31 | created; section/plan/angles views, cell length + thickness sliders, hover tooltips |
| 2026-10-31 | all geometry/drawing constants lifted into `const RING` at the top of `index.html` |
| 2026-10-31 | total-wall dimension + stats; hover highlight; BAT1 pad arc/angle; ANT1 + section angles |
| 2026-10-31 | section donut now draws the flex and cell as true arcs (0–284.1° / 186.9–end), not full rings |
| 2026-10-31 | merged into one view: section tab removed, wall + angles + lists folded under the plan; added F.Cu/B.Cu component wedges with area/height tooltips |
| 2026-10-31 | BAT1 expressed as its own item: pad block on F.Cu + list row + tooltip (3 pads, area, pitch) |
| 2026-10-31 | added J1 charging pads as a second pad item: B.Cu block + list row + tooltip |
| 2026-10-31 | BAT1 tail (vendor 2 × 1.5 × 5.0, 1.8 offset) drawn back over the pads; body start 34.2 → 36.0, max length 36.9 → 34.8; battery-model selector (HL156825) |
| 2026-10-31 | component refs moved to circular badges (leader to the wedge); radius callouts dropped from the plan; J1 label moved inside the bore |
| 2026-10-31 | dotted leaders for BAT1 / J1/TP1 labels; Copy button beside the Components header |
| 2026-10-31 | new **Preview** tab: flat F.Cu / B.Cu board with rectangular parts at true (x, y) + bore clearance plot |
| 2026-10-31 | plan now draws each rigid package as a straight chord body over curved pad arcs (pads peek at the ends) |
| 2026-11-01 | new **Pads** tab: dimensioned BAT1 landing + tab-width/pitch sliders with a live fit check (`1.5 + w ≤ p ≤ 7.5 − w`) and a locator strip — built for sending to the tail vendor |
| 2026-10-31 | **BAT1 pad 3 removed, pads 1/2 grown to 3.3 × 2 mm (west only)** — `bat1.y` is now 2 entries, `x0` 33.0 → 32.7, `padL` 3.0 → 3.3, `padX` 34.5 → 34.35 (badge angle 188.5° → 187.7°); added **Q2 `NTS4173PT1G`** (SOT-323, F.Cu, 34.5/6.5) as the VBUS gate, matching `ring.kicad_pcb` |
| 2026-10-31 | board shortened **52 → 46.5 mm** (dead flex past U6/R9); `board` 46.5, `A_BOARD` 254.07°, opening 105.9°; Preview caption now derives the length/angle instead of hardcoding them |
| 2026-10-31 | **live PCB sync**: *Reload data* + `sync_pcb.py` (`parts-data.js` snapshot for file://, `--serve` for per-request live JSON) rebuilds `RING.parts`, `mm.board`, `mm.antX`; provenance line under the title. Replaces the File-System-Access picker, which throws `SecurityError` on `file://` |
| 2026-11-01 | README: added **How to run** (snapshot vs live, how to tell them apart, what to do if it says *No data*); removed the stale "no build, no server" line |
| 2026-10-31 | battery landing widened: pads 3.3 x 3.0, pitch 3.9 -> 4.5, inter-pad gap 0.2 -> **1.5 mm** (short risk on a hand-soldered tail) |
| 2026-10-31 | SOT-323 height corrected to the **seated envelope 1.10 mm** (CASE 419-04 dim A) — Q2 added at 1.10 and Q1 was understated at 0.90 (moulded body); `H` is the envelope everywhere else |
| 2026-11-01 | component heights now **fetched**: `sync_pcb.py` scrapes seated height from the footprint's 3D model in `lib/3D/` (WRL bbox; `PKG_H` fallback, `--no-scrape` to bypass) instead of only using the hand table |
| 2026-11-01 | board gained **U1–U5** (BQ25101YFPR / TPS7A0230PDQNR / LM66100DCKR) — re-sync now emits 13 packages; new parts height-source = fallback (no model yet) |
| 2026-11-01 | **heights were ~2.5× too small**: StepUp writes VRML in 2.54 mm units and `scrape_wrl_height` returned the raw extent (U6 read 0.35 mm instead of 1.10). Scaled by 2.54 — and `PKG_H` is now tried **first**, because a body outline omits the lead stand-off on leaded parts |
| 2026-11-01 | `PKG_H` completed for the change-4 parts (`YFP0006AFAV` 0.50, `DQN0004A-MFG` 0.40, `DCK6_TEX` 1.10) and SOT-23-6 corrected 1.30 → 1.10 — all four had been falling through to the 0.8 mm default |
| 2026-11-01 | **`DZ1` was never drawn**: `REF_RE` required `D` + digit, so a two-letter ref never matched. Now `(U|L|D|Q|Y)[A-Z]?\d`; re-sync emits **14** packages |
| 2026-11-01 | body size now comes from the whole `*.Fab` outline (`fp_line` / `fp_arc` / `fp_circle`, not just one `fp_rect`) — vendor parts draw their body with lines, so U4 read 0.73 × 0.90 instead of 1.05 × 1.05 |
| 2026-11-01 | **reload really reloads**: the static `<script src="parts-data.js">` could be served from cache. The page now injects it with a `?t=` timestamp inside `refreshData()`. Hand-fallback table refreshed from the live board (it still listed U1/L1/Q2) |
| 2026-11-01 | new **`sync_pcb.py --watch`** — rewrites the sidecars whenever the board changes, so a reload of a double-clicked `index.html` is current without a server (a `file://` page cannot `fetch()`, so the `<script>` snapshot is the only route) |
| 2026-11-01 | plan badges **fan out radially** when parts share an x: U2/U7 sit at exactly x = 26 and DZ1/U1/U4 within 0.9°, so their badges were drawn on top of each other. Each leader still points at its own part |
| 2026-11-01 | **BAT1 / J1/TP1 were drawn at old-board coordinates.** Real landings: BAT1 F.Cu x 28.7–32.0 (pads 3.3 × 3.0 at y 1.75 / 6.25, pitch 4.5), J1 B.Cu x 29.3–31.7 (behind BAT1, not past it), TP1 F.Cu x 17.8–20.8. `padX` 34.35 → **30.35** (165.9°), and TP1's pad centres are now derived instead of hardcoded at 21.5 / 23.5 |
| 2026-11-01 | **max cell length 34.8 → 39.4 mm.** `cellStartX` 36.0 → **32.0** (the BAT1 pad east edge), so `A_CELL0` 196.69° → 174.85° and `A_MAX` 163.31° → 185.15°. `A_MAX` is now the opening, not an artefact of a stale pad position |
| 2026-11-01 | **dark mode toggle** (header, ☀/🌙) — CSS-variable chrome plus an `invert(1) hue-rotate(180deg)` filter over the SVGs, since the diagrams are drawn with literal colours; remembers the choice in `localStorage`, defaults to `prefers-color-scheme` |
| 2026-11-01 | **Components legend now sorted alphabetically** by ref (localeCompare, numeric + case-insensitive) — applies to the Lists tab rows and the Copy-text output |
| 2026-11-01 | component badges moved to be painted **last** in the plan SVG (after pad blocks / tails / labels) so no later element can cover them; badge clearance 0.62 → 0.70 mm |
| 2026-11-01 | component badges shifted slightly outward (clearance 0.62 → 0.70 mm) so B.Cu badges (U1/U7 etc.) stop hiding behind neighbouring geometry |
| 2026-11-01 | `l1` relabelled: it is a **component allowance** (0.90 mm), not “the tallest part”. The tallest B.Cu part is U7 at 0.833 mm, so the bore keeps 67 µm of margin. **No numbers change** — every radius, the cell envelope and `maxLen` stay exactly as they were |
| 2026-11-02 | **BAT1 / J1 moved east to x 32.0** — `padX` 30.35 → **32.0** (badge angle 165.9° → **174.85°**, i.e. exactly `A_CELL0`), `bat1` x0/x1 28.7–32.0 → **30.35–33.65**, `j1` 29.3–31.7 → **30.8–33.2**; the pads now straddle the cell's start edge (the tail lands on the inner 1.65 mm of each). Hand-fallback rows refreshed from the board (U1/U5/DZ1 at x 37.0–37.159, U5 y 6.0125) and two hardcoded `vs BAT1 2.2` labels now read `${RING.bat1.pitch}` |
| 2026-11-06 | **BAT1 pads 3.3 × 3.0 → 3.0 × 2.3** — `bat1.x0/x1` 30.35/33.65 → **30.5/33.5**, `padL` 3.3 → **3.0** (= the tab length), `padW` 3.0 → **2.3** (= the 1.8 mm tab + 0.5); gap 1.5 → **2.2 mm**. Same centres, same 4.5 pitch (`pcb-v2.md` §6.3.6) |
| 2026-11-06 | **BAT1 pads reverted to 3.3 × 3.0** — the 3.0 × 2.3 resize was undone the same day: `bat1` back to x0/x1 30.35/33.65, `padL` 3.3, `padW` 3.0, gap 1.5 mm |
| 2026-11-07 | **board re-synced after routing** — 17 packages, board **44.5 mm**. BAT1 moved to the east end (pads **2 × 2 on B.Cu**, x 42–44, y 1.8 / 6.3, pad 1 = 3.8V, pad 2 = /BAT-), J1 on F.Cu at x 25.5, TP1 synced; `RING.parts` fallback, `mm.board`, `cellStartX`/`padX` and the three pad groups refreshed from the board |
| 2026-11-07 | **the cell body now covers the flex** — `mm.gap` 0.08 → **`mm.cellTuck` 0.12**; `R_CI` = `R_BI − cellTuck` = **10.23** (was `R_FO + gap` = 10.70), so the 1.5 mm body spans 10.23–11.73 and radially overlaps the 10.35–10.62 flex. Wall section paints the flex over the cell; plan paints the cell under it. Case cavity 12.30 → **11.83** |
| 2026-11-07 | `A_BOARD` / `A_CELL0` / `A_MAX` / `A_ANT` / `A_KO` / `A_PAD` are now rebuilt by **`deriveAngles()`** after every `applyPcb()`, so live data really moves the arcs — before this they stayed at the startup constants and a 44.5 mm board still drew as 254° |
| 2026-11-07 | **fit max 39.4 → 24.5 mm** (`A_CELL0` 174.85° → **240.42°**, cell outer 12.20 → 11.73); default + reset length **24.5**; the real 28 mm CT 150732 no longer fits and is flagged in the model hint |
| 2026-11-07 | **Pads tab re-windowed** to the new landing: window derived from `bat1`, board edge (44.5) drawn, 2.5 mm gap / 0.80 mm edges, labels 3.8V / BAT-, rule text now `gap + w ≤ p ≤ (band − 2·edge) − w`; Preview is 44.5 mm and draws BAT1 on B.Cu, J1/TP1 on F.Cu |
| 2026-11-07 | **`sync_pcb.py`**: pads now include TP1 and carry the pad `face` (BAT1 = B.Cu even though its footprint is F.Cu), the 90° rotation sign is fixed, and `PKG_H` gained `DSE0006A` 0.80 / `YFP0004ABAB` 0.50 / `TRANS_PMDXB600UNEZ` 0.37 so U2/U3/Q2 stop falling through to 0.8 mm |
| 2026-11-07 | **BAT1 courtyard cut to pads + 0.20 mm** — 5.00 × 7.70 → **2.40 × 6.90** mm (local −13.85..−11.45 × −3.65..3.25), so it hugs the 2 × 2 pads instead of reaching 1.8 mm past them; now on **B.CrtYd only** (pads/lead land side), applied to the board **and** the library, parity still clean. It is a convenience, not a requirement: BAT1 is hand-soldered and out of the CPL, so the courtyard only feeds the overlap DRC |
| 2026-11-07 | **placement nudge** — BAT1 55.65 → **54.15** (pads **40.5–42.5**), J1 25.5 → **24.44**, TP1 19.3 → **18.48**, U2/U7 → 29.92, U5 → 24.68; viewer re-synced, fit max 24.5 → **26.2 mm** (the 25 mm candidate fits again) |
| 2026-11-07 | **BAT1 courtyard moved to B.CrtYd** — the pads and the soldered tab are on B.Cu, so the keep-out belongs on the back; the F.CrtYd copy is gone (board + library). **BAT1 moved again to (50.65, 4.45)** — pads **37.0–39.0**, y **2.0 / 6.5**; fit max 26.2 → **30.1 mm** on the 28 mm assumption (the cell is really 32 mm outer, see the 2026-11-07 overrun entry) |
| 2026-11-07 | **board shortened 44.5 → 39.5 mm** (the flex east of BAT1 was dead); `board` 39.5, `A_BOARD` **215.8°**, opening 144.2°, BAT1 pads at x 37.0–39.0 keep `A_CELL0` 213.1°; fit max 30.1 mm (the cell itself is 32 mm outer — see below) |
| 2026-11-07 | **overrun is now visible** — the length slider runs to the longest model (32 mm) instead of clamping at the fit max (30.1 mm); anything past 0° is painted red in the plan + angle map and the stats show a negative *gap to far edge*. At this landing the CT 150732 **overruns by 1.9 mm** into the antenna keepout |
| 2026-11-07 | **selected cell is now the CT 150732** — `battery.model` **CT150732**, `cell` 32.0 × 7.0 × 1.5 (32 mm outer arc / 28 mm inner, R10.5), tail 1.8 × 3.0 at 4.5 pitch; new **Cell data** card carries the whole datasheet (22 mAh nom / ≥18 rated, 3.7/4.2/3.0 V, 0.2C–1C charge, 0.2C/0.5C discharge, ≤1200 mΩ, −20…+60 °C, ≥300 cycles, 0.5 g, no NTC/PCM, CT-FM-TE-314 A0) |
| 2026-11-08 | **stack re-anchored on the cell** — `mm.cellInner` **10.50** (CT 150732 free-state inner radius) + `mm.tailH` **0.12** (cell body → B.Cu copper) = PCB inner radius **10.62**; `bore` is derived, not a key: `R_BI − 0.90` = **9.72** (Ø19.44). F.Cu **10.892**, neutral axis **10.756**, cell body **10.50–12.00**, cavity **12.10**. `cellTuck` is gone |
| 2026-11-08 | **everything downstream follows**: `A_BOARD` 215.8 → **210.4°**, `A_CELL0` 213.1 → **207.7°**, DPM 5.464 → **5.327 °/mm**, opening 144.2 → **149.6°**, bore arc 23.8 → **25.4 mm**, total wall 2.85 → **2.38 mm**; the 32 mm CT needed only 152.8° and **overran by 0.11 mm** on that 39.5 mm outline — fit max **31.9 mm** |
| 2026-11-08 | **board trimmed 39.5 → 38.93 mm** (outline `38.925872 × 8.0`, 4 `Edge.Cuts` lines — `sync_pcb.py` exits 0, it was never a parse error); BAT1 pads follow to **36.5–38.5**, y **1.69 / 6.19**, so `cellStartX` **38.5** and `padX` **37.5**; **J1 is on B.Cu** at x 27.3–29.7, TP1 at 19.36–22.36 y 0.85. Angles re-derive: `A_BOARD` **207.4°**, `A_CELL0` **205.1°**, `A_MAX` **154.9°**, opening **152.6° / 25.9 mm**. Fit max **31.9 → 32.4 mm**, so the 32 mm CT now **finishes 0.44 mm short** of the keepout. `RING.parts` fallback re-synced (17 packages, U6/DZ1/U1/U5 on F.Cu) and the Preview strip captions now print `mm.board` instead of a hardcoded length |
| 2026-11-08 | **BAT1 tail redrawn on B.Cu** at the cell→pad layer (`R_CI → R_BI`) instead of outside the flex; its list row, tooltip and Copy text now say **B.Cu** and quote the `tailH` build height |
| 2026-11-08 | **thickness (1.5/1.7) and width (6–8 mm) controls removed** — they only ever scaled the estimate and could contradict the selected cell; L/w/t now come from the **Battery model** alone |
| 2026-11-08 | **Cell data is a `<details>` card, closed by default**; header row is the toggle with a chevron, contents unchanged |
| 2026-11-08 | hardcoded `R10.486` / `10.35` / `10.622` / `Ø18.90` / `R9.52` labels in the Preview + bore plot replaced with `R_N` / `R_BI` / `R_FO` / `MM.bore` derivations, so a re-anchor moves the captions too |
| 2026-11-08 | **bend-gap labels + island plan** — new `RING.gaps` (4.65–8.17, 15.63–19.36, 23.07–26.94, 30.09–34.27) and `RING.ends`; the board band is now a chain of five straight island chords joined by rounded bends, with the gap lengths labelled and new `colors.bend` + legend entry |
| 2026-11-08 | **Preview tab removed** — the flat F.Cu/B.Cu strips and the bore-clearance plot are gone; the viewer is Plan + Pads |
| 2026-11-09 | **live island tracking** — `sync_pcb.py` now emits `islands` / `gaps` / `ends` from five fixed-width islands centred on ANT1 / U7−0.30 / U6+0.30 / J1/U5-right. Moving a package carries its island, the gaps and their turn angles follow, and a part that lands in a bend is pinned to the nearest island with a red outline instead of disappearing |
| 2026-11-09 | **raised U7 jewel** — new `RING.jewel` (`island: 1`, `extra: 0.10`): the MCU flat is lifted and the two adjacent S-bends absorb the 0.10 mm, giving **+0.54 mm** and gap arcs **4.11 / 5.03 mm** on the current layout. The plan draws the raised flat, a ghost chord and the step; the U7 badge reads `jewel +0.54 mm` |
| 2026-11-09 | **jewel raise is now a live slider** — `RING.jewel.raise` (0–0.80 mm, default 0.54) sets the midpoint lift; the extra arc taken by the two S-bends is derived and shown in the card. A dotted **finger bore** circle tracks the U7 tip (R9.68 at 0.54, R9.34 at 0.20) and the wall section now dimensions **total 2.38 mm · bore → case** |
| 2026-11-09 | **re-synced to the 39.00 mm outline** — BAT1 back to 36.50–38.50, cell start 38.50, 0.45 mm spare; 207.8° wrap, gaps 3.82 / 4.18 / 3.93 / 3.72 mm, turns 51.4 / 52.0 / 39.2 / 38.3° |
| 2026-11-11 | **board length excludes the tongue** — `sync_pcb.py` gained `TONGUE_LEN` (6.00 mm) and `--tongue MM`; `parse()` now reports `outline` (45.00) and `tongue` (6.00) and gives `board` = outline − tongue (39.00), so resizing the body still drives every angle while the lug stays fixed. Console and `--watch` banner print `board 39.00 + tongue 6.00` |
| 2026-11-11 | **jewel allowance is now stated against the PCB** — `mm.board` 38.93 → **39.0** (tongue not in the arc); new `jewelTip()` (raw U7 tip) and `fingerBore()` = `min(bore, tip)`, and the sidebar card prints **tip R9.678 · bore R9.72 · allowance** instead of only the finger bore. Plan's dotted circle relabelled *finger clearance*. `RING.jewel` comments and the README *Numbers* rows carry the same table |
| 2026-11-11 | **the allowance reads at µm scale near the bore** — the card prints 0.001 mm when the gap is under 0.01 mm and says **"on the bore — zero margin"** instead of repeating the raise you already applied; the verdict quotes the raise that buys 0.05 mm (0.63 on the current island). `tip = 9.1378 + raise`, so clearance = `raise − 0.582` |
| 2026-11-13 | **antenna keepout widened 4.4 → 5.5 mm** (`MM.keepout`) to match the 2450AT18A100 rule: no copper on any layer under ANT1. `A_KO` re-derives 23.4° → **29.3°**; the board's keepout rule areas and the In1 pour follow (see `pcb-v2.md` §7) |
| 2026-11-13 | **shell fit revision** — cell design envelope **7.2 mm** (vendor 7.00 / 7.15 max), `RING.cell.width` and the CT 150732 model row; the shell now uses an **8.20 board / 7.20 cell** clear channel, 0.80/1.30 rails, a 10.45 cell seat with a 12.10 rim, and a 10.50-based 32 mm cell that ends 0.45 mm short of the keepout. The BAT1 cosmetic model is 28 × 7.2 × 1.5, west face at x 38.5, centred on y 4.00 |
| 2026-11-13 | **shell re-dimensioned for PCBWay SLA** — no `RING` value changed (the 7.2 envelope stands); the shell's own clearances grew to **8.60 board / 7.60 cell**, rails 0.80/1.30 flush at \|z\| 5.10, seat **10.40** (0.10 bond line), rim **12.20**, overall **10.20 mm** wide. Every through pocket is clamped to \|z\| ≤ 3.60 so no ceiling is under 0.80. The part is 0.4 mm wider as a result; 10.00 is the compact fallback |
| 2026-11-14 | **stack aligned to PCBWay's 0.26 mm default** — `mm.flex` **0.272 → 0.260** (white-coverlay build 259 µm: 2 × (PI 31 + adhesive 18) + 18/12/12/18 Cu + 3 × 25 PI + 2 × 13 gum). F.Cu **10.892 → 10.880**, neutral axis **10.756 → 10.750**, DPM **5.3269 → 5.3298**, wrap **207.75 → 207.86°**. Bore and channel keys are unchanged; every radial fit is 12 µm looser |
| 2026-11-14 | **tail confirmed against the vendor** — `battery.tail` is now **1.5 mm wide, 1.8 mm gap, 3.3 mm centres, 3 ± 1 mm long** (was 1.8 wide / 2.7 gap / 4.5 pitch). The landing keeps 1.15 mm of lateral lap per pad at 4.5 pitch and ≥ 0.75 mm at a 0.4 mm offset; no board change. Also: the 22:36 board re-save moved BAT1 to y 4.200 (pads 1.750 / 6.250) |
| 2026-11-15 | **bend lengths now come from the board's bend zones** — `sync_pcb.py` reads every `(zone …)` (`zones()`) and resolves the four bends from the full-band strips (`zone_geometry()`), preferring the **cross-hatched pours** (`fill (mode hatch)`), then rule areas, then the spaces between island pours; a continuous pour or no zones falls back to `ISLAND_W`. On `ring.kicad_pcb` that reads the four hatched `In1.Cu` strips — **3.40 / 3.64 / 3.53 / 3.38 mm** at 4.65–8.05, 16.00–19.64, 24.23–27.76, 30.91–34.29 — and leaves the islands at 0–4.65 / 8.05–16.00 / 19.64–24.23 / 27.76–30.91 / 34.29–39.00, replacing the old fixed-width table. Strips within 1.0 mm of a board end are free ends, not bends (the 0–0.45 and 38.42–39.00 hatched ends are ignored), and tiled neighbours are no longer merged by their few-micron boundary overlap. The sidecar gained `zones` (with `hatch`) / `zoneSrc`, every gap carries `zone` + `zoneW`; the viewer prints `bends from N bend zones` under the title, labels each plan gap `zone → formed arc`, and adds a **Bend zones** list (hover-linked to the plan) quoting the zone length, formed arc, turn angle, span and zone kind. An empty board now says *no outline/parts yet* instead of silently drawing the fallback |
| 2026-11-15 | **the jewel's stops cross on the zone-derived layout** — the MCU island is now 8.05–16.00 (7.95 mm, was 7.46) and the shorter bend is 3.40 mm (was 3.82). The bore needs raise **0.668**, the R/t 16 forming limit allows **0.648**, so `jewelLimits()` returns `conflict`: the card reads *No legal raise* with both stops, the window shows `none · bend 0.64 < bore 0.67`, and the slider spans both so either trade-off can be inspected. The built **0.63** is kept — tip **R9.683**, **0.04 mm inside** the bore, S-bend **R4.28 = R/t 16.5** — instead of being silently re-picked |
| 2026-11-15 | **no copper pour under the touch landing** — temporary step, superseded the same day by the snap-dome pivot below: `RING.tp1` gained a `keepout` **22.33–25.12 × 3.32–8.00 mm** and the plan drew it as a red dashed band |
| 2026-11-15 | **MTCH112 + TP1 → 4 mm snap dome** — the capacitive path is removed (U6, R10, TP1, C20) and `SW1` (`Library:SW_Dome_4mm`) is placed at **(21.94, 5.80)** on F.Cu. The land is a **centre Ø1.8 mm** contact plus an **outer Ø2.9–3.9 mm** ring, both F.Cu/F.Mask with no paste; the finish is the board's ENIG. The TP1 no-pour rule area and its plan band are removed. `sync_pcb.py` no longer emits `pads.tp1`; SW1 is not picked up by the current `REF_RE` (it expects a letter+digit prefix), so it is absent from the viewer parts list until that regex is widened |
| 2026-11-17 | **snap dome → OMRON B3U-1100P** — no `RING` number changes: `SW1` stays at **(21.94, 5.80)**. The dome land is replaced by the vendor land (`Library:SW_B3U-1100P`, SnapEDA `B3U_1100P.zip`): pads 1/2 **0.8 × 1.7** at x ±1.7, pad 3 **0.8 × 1.1** at y +1.65, no boss hole; pad 1 `/TOUCH_INT`, pads 2/3 `GND`, body 3.0 × 2.5 × ≈1.6 mm, 3D model Y-up with `(rotate (xyz -90 0 0))`. C13 (10 µF) restored to the board after the dome pivot had overwritten it |
| 2026-11-17 | **C7 moved to the MCU island** — no `RING` value changes (C7 is not in `RING.parts`). The 22 µF 3 V bulk cap (`CL05A226MQ5QUNC`, C105226) leaves the LDO island at (35.376, 6.935) B.Cu and lands at **(8.698, 3.508) F.Cu** — 1.2 mm from `L2`, opposite `R2` on B.Cu, **6.1 mm** from D1's anode, connected by an in-pad 0.3/0.1 microvia to In1 `3V`. The schematic symbol and its 3V/GND power symbols move into block 6, and the block titles become **5. 3 V LDO (U4, C5, C6, C8)** and **6. IR Emitter Drive + Bulk (Q1, R6, R7, D1, C7)** |
| 2026-11-22 | **re-synced to the current board** — 17 packages (SW1 now included), board **39.00 mm** + 6.00 tongue, wrap **207.9°**. BAT1 moves to **36.74–38.74**, y 1.75 / 6.25, so `cellStartX` **38.74**, `padX` **37.74**, `A_CELL0` **206.5°**, and the 32 mm CT ends at **359.3°** — **0.15 mm spare**, fit max **32.2 mm**. J1 is on B.Cu at **28.13–30.53**, y 1.80 / 6.20. The stiff islands are now **0–4.81 / 8.39–15.92 / 19.82–24.23 / 27.88–30.80 / 34.29–39.00** with bends **3.57 / 3.90 / 3.64 / 3.49 mm**. Because the MCU island widened to 7.536 mm and the RF/MCU bend to 3.572 mm, the jewel stops no longer cross: bore stop **0.60**, forming limit **0.72**; the built **0.63** gives tip **R9.754**, **+0.03 mm** outside the bore, window **0.60–0.72**, S radii **R4.8 / R5.7** |
| 2026-11-22 | **TP1 is gone from the viewer; SW1 is the touch button** — removed `RING.tp1`, the TP1 pad block, plan label, flat-view pads, list row, tooltip and copy line. Added `RING.sw1`: the **OMRON B3U-1100P** land at **(22.03, 5.18)** on F.Cu (pads 1/2 0.8 × 1.7 at x ±1.7, pad 3 0.8 × 1.1 at y +1.65; `/TOUCH_INT` + `GND`). `sync_pcb.py` now matches `SW` in `REF_RE`, emits `pads.sw1` with all three pads and their nets, and `PKG_H` gained `SW_B3U-1100P` **1.60** and `LED_B3SK3RGB` **0.65** |
| 2026-11-22 | **pad parsing fixes for the current board** — pads are grouped by number before the landing summary, so J1's duplicated F.Cu/B.Cu pogo pads no longer make `_pad_layout()` return `None` (J1 had silently fallen back to the hand coordinates). The Fab bbox now ignores circles under **0.25 mm**, so a pin-1 dot cannot inflate a body: SW1 reads 3.00 × 2.50 (was 3.70) and Q2 1.10 × 1.00 (was 1.10 × 1.75) |
| 2026-11-22 | **the finger circle and the jewel card now answer different questions** — `jewelTip()` judges only the raised MCU island (U7) for the card; the dotted finger circle now uses the physical flat-island tip `R_BI − H` for every B.Cu part (U7 **9.77**, U5 **9.79**) and is capped at the bore. The old code used the chord minimum for both, so it reported **U5 at 9.55** — a sagitta artefact of drawing a flat island as a chord — and the card's tip was silently U5. The jewel `step` stays the drawing correction that puts the MCU chord back on the tangent (`pcb-v2.md` item 10) |
| 2026-11-22 | **small corrections** — the header subtitle's `US 9–10 bore` typo is now `bore Ø19.44`; the Pads tab spec uses the live tail width (`1.5 mm`, not a hardcoded 1.8) and quotes **±0.5 mm** for the 2.0 mm pad (4.0–5.0 mm accepted at the old 4.5 pitch, **2.8–3.8 mm** now); the Pads tab default tab width is **1.5 mm** (the confirmed CT 150732 tail), not 1.8; the static stat placeholders and BAT1/J1 comments match the current landing |
| 2026-11-22 | **`bat1` moved to the cell's measured tab pitch** — a real CT 150732 has tabs **1.5 wide, ~1.8 gap, 2.2 long** = **3.3 mm centres**, so `bat1.pitch` 4.5 → **3.3** and `bat1.y` **1.75 / 6.25** → **2.35 / 5.65** (pair centre unchanged at 4.0). The board pads moved with it; `padX` stays 37.74. Slider default 4.5 → 3.3. |
| 2026-11-22 | **the battery tongue is now 1.50 mm wide** (was 2.00) — `Edge.Cuts` y 3.25–4.75, centred on the `BAT1` pad pair; the `F.Cu` `/TS_NTC` cell-contact plate shrank to y 3.45–4.55 (5.2 mm², 0.200 mm off each edge). **No `RING` key changed**: the viewer draws only the tongue's *length*, via `TONGUE_LEN` in `sync_pcb.py` |
| 2026-11-22 | **SW1 is a first-class component and the payload is versioned (`schema: 2`)** — the page refuses a payload with a different schema and keeps the hand fallback, with `old snapshot (schema 1) · drawing the hand fallback` under the title. That is what keeps **SW1** visible when a `sync_pcb.py --watch` process started before the switch change rewrites the sidecars. SW1's dimensions are checked against the part: body **3.0 × 2.5 mm** from the Fab outline, **1.60 mm seated** — 1.2 mm case + 0.4 mm actuator, matching the STEP's 1.2/1.6 planes (`PKG_H`) — and pads **0.8 × 1.7** and **0.8 × 1.1**; the Components row reads `F.Cu · 3 × 2.5 × 1.6 mm · 7.50 mm²`, the tooltip carries the three pad nets, and the Copy text includes them |

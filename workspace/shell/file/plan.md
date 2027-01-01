# shell — Smart Ring Inner Shell — Plan

**Path:** `C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell`
**Board:** `../../kicad/tx-ir/ring/ring/ring.kicad_pcb` (0.260 mm 4-layer PI flex, single static roll)
**Geometry source:** `const RING` in `code/ring-viewer/index.html`; board data via `sync_pcb.py`
**Status:** IMPLEMENTED — **rev7, 2026-11-27 (rim carried to the bore)**: rebuilt against the
live board and `const RING` for PCBWay's 3D-print minimum: **1205.2 mm³**, 1 valid solid,
24.20 × 24.20 × 10.64 mm. Every designed wall **≥ 1.020** (`below 1.00: 0 points`, exact sections
1.020), pocket ceilings 1.72, the rim/sleeve joint 1.020 (rev6 had a **0.377** web there),
**bore R8.798 final**, **10.64 mm wide**, ends closed. The IR window is cut from the seat as one
fused two-floor cutter, so it leaves neither a tongue nor an internal seam.
**Date:** 2026-11-13 (created); rev6 — 2026-11-26; rev7 — 2026-11-27

> Numbers are never typed twice. Everything below is either quoted by key from `RING`/
> `sync_pcb.py` or **derived** here with the formula shown. Print-process verdicts live in
> `README.md` → *Process*.

---

## 1. Goal

The sleeve that touches the finger and that the 8 mm flex is rolled onto, once, statically:

- follow the **formed shape**: flat islands (each on its own plane) and curved bends (R3.9–5.4),
  not a uniform cylinder — this supersedes the old cylinder-seat model;
- clear every **B.Cu** component with a loose fit;
- give probe access to `J1`, `J2`, `TP2` without breaking the rim;
- carry two side rails that capture the flex width without clamping the cell;
- stay printable: no feature below **1.02 mm** (0.02 over PCBWay's 1.00 mm floor, which was found on
  2026-11-25; it was 0.80 until then), no thin lips, no unsupported rim gaps.

Outer case and final cell retention are **out of scope** (the cell is bonded to the sleeve;
the outer case is a stub). A **mould** is explicitly not this part: every pocket group opens to
the bore behind 1.02 mm ceilings, so a rigid core cannot withdraw, and draft is 0° everywhere.
Where a mould does pay is the visible outer body, as a later project with this shell as the
core-side insert (2026-11-25 decision).

---

## 2. Stack — cell outward

| id | key | r0 | r1 | thickness |
|---|---|---|---|---|
| bore (finger) | chain min − 1.02 − 0.01 | 0 | **8.798** final | — |
| **inner shell** (board arc) | — | 8.798 | island flats 10.36–11.11 | **1.56–2.31** |
| **inner shell** (cell arc) | — | 8.798 | **10.400** = `cellInner − 0.10` | **1.60** |
| flex | `flex` 0.260 | 10.620 | 10.880 | 0.260 |
| cell | 1.55 max (12.05 outer) | 10.500 | 12.050 | 1.550 |
| rim | — | 10.250 | **12.100** | — |

- `RING`'s bore is `R_BI − l1` = 9.72 (l1 0.90 is the component allowance). The built bore is
  **R8.798**, because the wall under the MCU island's flat (chain min 9.828) must be
  **1.02 + the 0.01 window bite** on a 1.02 mm print floor. That is a 0.922 drop. Filing it back to
  9.72 would leave **0.108 mm** of wall, so it is a *rebuild*, not a file (README → *Process*).
  The bore is settled — do not file it.
- **No jewel raise; the islands are flat chords.** The seat is the chain of island planes plus
  bend fillets, driven by the board's own island/gap spans; it is **not** a single R10.62
  cylinder. R10.62 is only the B.Cu radius on the flat at `R_BI`.
- The cell is bonded directly on the **10.400 seat** (a real 0.10 bond line to the 10.500 inner
  face); there is **no adhesive channel**. The rim is at 12.100, so a 1.55 cell has 0.05.
- Both handovers are tapered (east 202°→205.1°, west 357.9°→2.4°) rather than stepped, and
  quantised at 0.0625 mm (below the layer height).

---

## 3. Coordinate mapping

```
θ(x)   = 5.3298 · x  [deg, clockwise from east]      DPM = 180/π / R_N
z(y)   = y − 4.0     [mm, axial; board is y 0…8]
```

Sanity: `x=0.45 → 2.4°`, `x=2.55 → 13.6°` (ANT1), `x=38.5 → 205.1°` (`cellStartX`).
Cell arc `A_CELL0 + L/co·DEG = 205.1°…357.9°`; board arc `0°…207.8°`; overlap 205–208° only.

| island (layout region) | x span | θ span |
|---|---|---|
| RF | 0.45–4.65 | 2.4°–24.8° |
| MCU | 8.05–15.93 | 42.9°–84.9° |
| touch | 19.68–24.14 | 104.8°–128.6° |
| OR | 27.76–30.91 | 147.9°–164.6° |
| charger | 34.48–39.00 | 183.7°–207.7° |

The islands are **layout regions, not plates** (`pcb-v2.md` §2). They no longer set the outer
profile; the pockets are grouped by part.

---

## 4. Outer surface and build method

- **Sleeve** = profile disc extruded over **±Z_EXT (4.62)**, minus a true `makeCylinder` bore
  (never faceted).
- **Seat** = the flat-island chain over the board (planes at 10.355 / 9.828 / 10.812 / 11.109 /
  10.637, fillets R3.94–5.36), R10.40 over the cell, tapers at the ends.
- **Pockets** = `makeBox` in the tangent frame at each pocket's mid-angle (`flat_box`). The
  box is a rectangle in the board's own frame; it is tangent to the cylinder, not a chord of a
  semi-rigid island. The flat flank opens a little wider at the outer radius; exact at the
  board face.
- **Rails** = bands from `rail_in` to `CELL_TOP`, fused before the cuts:
  board **1.02**, cell **1.52**, flush at **|z| 5.32**.
- **No rim notch, and no film.** Every through pocket is clamped to |z| ≤ `Z_POCKET_MAX` = 3.60,
  i.e. **1.02** of sleeve is left to the sleeve's face (4.62). The ceiling could not be lowered
  to pay for that wall: `C3` reaches |z| 3.43, so the pocket top needs 3.58 — the extra 1.02 comes
  from raising the sleeve's face to 4.62 and the rails to 5.32. The +z rim is continuous 360°;
  the build asserts it and reports every pocket ceiling.
- **IR** = D1 body span **θ 52.1–80.1**, z **−5.42…−3.31**, cut as **one fused two-floor cutter**
  that meets at |z| 4.62: inside the sleeve the floor follows the seat (`r_outer − 0.01`), outside
  it starts at the rail's inner face (`rail_in`). A single plane-offset floor cannot cut a flat
  island without leaving a 0.14–0.22 mm tongue of rail (our probe finds that tongue on the old
  solid; PCBWay's own 0.22 / 0.23 flags were section cut edges at the rail ends — see README →
  *PCBWay thickness map*). Two *sequential* cuts left a coincident internal face at the split
  plane that the probe read as 0.70 of wall; the 0.005 overlap makes the fuse one solid, so there
  is no seam.
  The only rim opening on the part.
- One `params` dict, asserted against `RING`; the script refuses to build if the board length,
  cell arc or part set moved, or if a clamp leaves a part closer than 0.15 mm.

---

## 5. Pockets

| # | island | parts | θ span | pocket |
|---|---|---|---|---|
| P1 | MCU | **U7** QFN40 5×5 H0.85 | 52.1–83.8 | 5×5 + clr; covers **J2**; z −3.54…3.60 |
| P2 | MCU west | R2, C3, R14, R15 | 44.7–50.8 | merged with P1; z −3.60…3.46 |
| P3 | touch | R9, Y1, R8 | 109.3–123.3 | one pocket; covers **TP2**; z −0.65…3.60 |
| P4 | touch east | C9, U5 | 106.1–129.7 | z −3.60…−0.62 |
| P5 | touch east | C10 | 106.1–129.7 | merged with P3 and P4; z −0.65…3.60 |
| P6 | charger | C1, C2, C4, R11, R4, R1 | 180.7–193.4 | one rectangle; z −3.51…3.60 |
| P8 | charger east + cell | BAT1 tails **and** the PCB tongue | 191.0–240.9 | blind, floor 10.10 → 10.24 ramped |
| TH1 | tongue | NTC clearance | 235.0 | Ø1.4 through, z 0 |
| IR | D1 | sidelooker emits −y | 52.1–80.1 | −z rail, through, floor on the seat |
| J1 | OR | 2 × Ø2.45 radial | 155.8 | cut through to the seat R11.11, z ±2.20 |

Merges fire automatically when a ligament is under `MIN_WALL`: P1/P2 (0.24), P3/P5 (0.10),
P4/P5 (0.80 — exactly the old wall, now illegal). Tightest rib left is **4.14 mm** (P1/P4 and
P1/P5); P1/P3 is 4.72. All **17** B.Cu parts pass envelope containment and clear their pocket by
≥0.15 mm in z.

J2 (x 12.5) and TP2 (x 21.47) both sit at y 7.17 — inside their pocket's angular span already
— so they need no window of their own. The 3.60 ceiling covers their pads (z 3.19) with 0.41.

---

## 6. Rails and channels

| arc | clear channel | rail inner face | rail section |
|---|---|---|---|
| board 0°–207.8° | **8.60** mm | \|z\| 4.30 | **1.02** thick |
| 207.8°–219.8° | 8.60 → 7.60 | taper (12°, 0.0625 steps) | |
| cell 219.8°–357.9° | **7.60** mm | \|z\| 3.80 | **1.52** thick |
| 357.9°–360° | 7.60 → 8.60 | seam taper (2°, 0.0625 steps) | |

Outer faces flush at **|z| 5.32**; sleeve face **|z| 4.62**; rims rise to **R12.10**; overall
width **10.64** (`8.60 + 2 × 1.02`).
The board is **8.00** with **0.30** per side; the cell design envelope is **7.20** with **0.20**
per side (7.15 vendor max: 0.225). No press fit, and both margins are outside SLA's ±0.2.

Radially the rail is `CELL_TOP − rail_in`, and since rev7 `rail_in` is **the bore**
(`BORE − 0.05`, then the bore is re-cut through the full height). The rim therefore runs from the
bore out to R12.10 over the sleeve's face: the part's ends are closed annuli, and the rim/sleeve
joint is a plain 90° block **1.020** thick. The previous 0.20 lap (`min(r_outer − 0.20, CELL_TOP −
RAIL_T)`) left a **0.377** corner web between the sleeve face and the rim's inner face; see
*Verification* 7 and *Risks*. `RAIL_T` is deleted.

**Retention:** battery end held by the cell (tails + tongue); ANT1 end gets a short clip at
θ 5°–13°, **z 3.70–5.32**, 0.30 mm lap at R+0.62 (0.35 mm clear of F.Cu, 0.15 above ANT1's body).

**Rim:** +z continuous all round; −z open only at the IR window.

---

## 7. Process

The part is watertight, 24.20 × 24.20 × 10.64 mm, **1205.2 mm³**. It is dimensioned so that
**PCBWay SLA is the floor process**: 0.30/side board fit, 0.30 pocket clearance, 0.20/side cell
channel, 0.10 bond line, 0.35 clip clearance, and **no designed feature under 1.02**. The one
place SLA's ±0.2 still bites is the **1.02 mm wall under the MCU flat**, which is radial; ask for
±0.1. Full table and notes in `README.md` → *Process*.

The axis matters and is not a preference: held with the ring axis vertical, the channel widths
and pocket ceilings are Z (layer) features and the seat/bore/pocket widths are XY. Widths were
picked against that split, which is why 0.30/side sits comfortably and 0.10/side did not.

| process | 1.02 walls | this revision's fits | verdict |
|---|---|---|---|
| PCBWay SLA | 0.02 over the floor | inside ±0.2, ±0.1 requested | **target process** |
| PCBWay DLP | comfortable | comfortable | best tolerance, limited resins |
| Bambu X1/P1 (0.4) | 2.5 lines | marginal | good mock-up, not a fit part |
| Ender 3 (0.4) | 2.5 lines | outside | mock-up only |
| PCBWay MJF / SLS PA12 | at/below limit | warps | handling model only |

Print **axis vertical** or the bore becomes a horizontal roof. Send the **STEP**, not the ASCII
STL. Coupons first: the 8.60 board channel, the 7.60 × 1.55 cell channel, and a 1.02 pocket
ceiling over a 3.60-deep pocket as a wall section.

---

## 8. Tolerances

| feature | allowance |
|---|---|
| 0201 / 0402 passives | +0.30 mm per side |
| U7 QFN, Y1 crystal | +0.30 mm per side |
| board channel | +0.30 mm per side (8.60 clear) |
| cell channel | +0.20 mm per side over the envelope (7.60 clear; 7.15 max = 0.225) |
| cell seat | 0.10 mm bond line, no channel |
| cell thickness | 1.55 max, rim 12.10 (0.05) |
| pocket ceilings | clamped so the sleeve wall is **1.02** (1.72 total since rev7), build raises below 0.15 z clearance |
| clip | 0.35 mm clear of F.Cu, 0.30 mm lap, 0.15 above ANT1 |
| J1 holes | +0.05 over the 2.40 pad |
| bore | **R8.798**, final |

---

## 9. Verification

1. Section slices at 48°/66°/156°/190°/205° — wall present, pockets open.
2. Envelope containment: every B.Cu part inside its pocket (analytic, all **17** pass) **and**
   ≥0.15 mm in z after the clamp (the build raises otherwise).
3. Channels: **8.60** over the board, **7.60** over the cell; rails **1.02 / 1.52**.
4. Rim probe at |z| 5.00: **+z continuous**, −z D1 window only (the build raises otherwise).
5. Thinnest wall **1.02 by design** — the **1.02** wall under the MCU flat, the **1.020**
   rim/sleeve joint, both rails; pocket ceilings **1.72** since rev7 (1.02 to the sleeve's face
   plus 0.70 of rim), the cell seat 1.60, the P8 floor 1.30.
6. IR window: **θ 52.1–80.1, z −5.42…−3.31**, two floors (seat inside the sleeve, rail inner face
   outside); coupon with a lit D1.
7. **`thick3d.py` on the STEP**, two direction-free methods: **face pairs 1.021**, **exact radial
   sections 1.020** (720 sections + 234 bisections). `--selftest` reads **0.348 / 0.375** on the
   rev6 file (the 0.348 is method (a) cutting the 0.377 web diagonally across 0.5° of rim
   faceting; sections read 0.375–0.378 at every θ, and the gate takes the smaller) and ≥1.015 on
   rev7, so the tool is proven against the known defect rather than
   asserted. Every sub-floor chord either method surfaces is a step or corner artefact, each
   rejected by a named test — table in the README (*Wall audit*). `--jobs` runs the
   face-pair loop and the 720-section sweep on a `spawn` pool (workers load the STEP
   themselves; bisection stays sequential), 247 s → **72 s** on 8 workers with
   identical counts and identical 1.020.
8. **`check_wall.py` (mesh, hemisphere fan)** — `p5 1.020 · p25 1.298 · p50 1.557`; the sub-1.00
   tail is the 0.0625 taper steps and the clip/rim notches. It is a mesh-level sweep, not the gate:
   it cannot see a corner web (the two faces must oppose), and before the `FACING` filter it
   reported **62 %** of rev7 under 1.00 mm.
9. Mesh: **12,130 facets**, 18,195 edges all used twice, 0 non-manifold; **345 mm²** down-facing
   (−z end annulus 200 = bed contact, +z rail channel 56, cell-rail undersides 46, +z pocket
   ceilings 24, −z sleeve face at the window 5, P8 2, clip 2).

---

## 10. Decisions

1. **Flat-island seat**: each island on its own plane, bends as R3.9–5.4 fillets; the board is
   formed once.
2. **Board channel 8.60, cell channel 7.60**, rails **1.02/1.52**, flush at |z| 5.32; width
   **10.64** (the 0.30/side board fit plus the 1.02 rail is what forces it).
3. **Cell envelope 7.20 × 1.55 max, R10.5 sales**; seat 10.40 (0.10 bond line), rim 12.10.
4. **No thin lips, no rim gap, no film:** pockets stop at z ±3.60, leaving a legal 1.02 to the
   sleeve's face (`Z_EXT 4.62 − MIN_WALL`) and **1.72** in total since the rim covers that face;
   the rail is never cut and J2/TP2 need no window.
5. **No adhesive channel** — the cell bonds to the 10.40 seat across a 0.10 line; a 0.10 mm
   groove is below print resolution.
6. **IR window follows D1's body and face**; 4.9 mm wide, from z −3.31 out, floor on the seat.
7. **Bore R8.798 is final** — it is the 1.02 wall under the MCU flat; opening it is a rebuild.
8. `cellStartX` remains 38.5 (BAT1 pad east edge); the BAT1 3D model is aligned to 38.5 / y4.0.
9. **The dimensioning target is PCBWay SLA ±0.2**, not "fits FDM": every fit and clearance is
   larger than the process error, and the 1.02 minimum is protected by a build-time check.
10. **1.00 mm wall floor (2026-11-25).** PCBWay's 3D-print minimum turned out to be 1.00, not the
    0.80 assumed up to rev4. Because the pocket top is fixed at 3.60 by `C3`, the wall had to
    come from the outside: `Z_EXT = 3.60 + 1.00`, `Z_OUT = 8.60/2 + 1.00`, bore
    `chain min − 1.00 − 0.01`. No pocket, clearance, seat or bond line moved.
11. **IR window cut as two floors (2026-11-25).** A plane-offset floor over a flat island leaves a
    tongue of rail in the light path; the seat-following floor inside the sleeve, plus the rail's
    inner face outside it, removes it.
12. **Mould rejected as a substitute for this part (2026-11-25).** The six pocket groups open to
    the bore behind 1.02 ceilings (a rigid core cannot withdraw), draft is 0° by design, PU
    shrinkage meets a 0.10 bond line, and cast parts still need 1 mm walls. A mould belongs to
    the outer body, designed for a two-plate split.
13. **1.02 mm floor (2026-11-26, rev6).** The user asked that every side be genuinely over 1 mm,
    not exactly at it, so the floor is `MIN_WALL = 1.02`: pocket ceilings 1.02, `Z_EXT = 3.60 +
    1.02 = 4.62`, `Z_OUT = 8.60/2 + 1.02 = 5.32`, width 10.64, bore `chain min − 1.02 − 0.01 =
    8.798`. The rail's radial depth got its own floor, `RAIL_T = MIN_WALL + 0.05 = 1.07`, because
    the 0.20 lap alone left 0.983 at the chain's peak. No fit, seat, bond line or pocket moved.
    **`RAIL_T` is superseded by decision 14.**
14. **The rim is carried to the bore (2026-11-27, rev7).** The rim lapped the sleeve by only
    0.20 while the sleeve's face sits at |z| 4.62 and the rail's channel face at 4.30, so the two
    concave notches `(r_outer, 4.30)` and `(r_outer − 0.20, 4.62)` left a
    **√(0.20² + 0.32²) = 0.377** web — measured on exact radial sections at every clean θ. The
    fix is `rail_in = BORE − 0.05`: notch 2 disappears into the bore cylinder, the joint becomes a
    plain 90° block, and the nearest notch is 1.67 mm from the bore. A lap of ≥ 0.97 was rejected
    because `r_outer − BORE` is only 1.03, leaving a 0.06 ledge at the flattest island; gussets
    cap at 0.95 and a conical rim face at 1.039, both too tight. Cost: the sleeve's face at ±4.62
    is covered, the ends are closed annuli, **+131 mm³** of resin (1074.6 → 1205.2). The bore is
    **re-cut after the rim fuse** — `BORE − 0.05` gave a coincident-face seam and 2 non-manifold
    edges.
15. **The wall audit is rebuilt around the shape, not a ray (2026-12-01).** PCBWay's 0.37 flag was
    right and the shipped probe was wrong, so the release number now comes from `thick3d.py`:
    face-pair distances and exact radial sections, both direction-free. A chord only counts if the
    two faces **oppose**, it runs **through material** at 0.25/0.5/0.75, and its midpoint is the
    centre of a **maximal inscribed disk** (≥0.42 L) — that last rule is what removes both the
    bore/step corners (0.884–0.991 through 1.7 mm of solid) and rev6's 0.220 corner-to-corner chord
    (0.357 L), while the 0.377 web (0.475 L) and the 1.021 rail (0.499 L) survive. The gate runs
    inside `build_inner_shell.py` and refuses to save under 1.02; what it measured goes into the
    **Built** stamp (`walls 1.02 (measured 1.020)`). The old probes are demoted, not deleted:
    `sect2.py` is the original section probe, `check_wall.py` is the only mesh-level sweep, and its
    `FACING` filter stops it reading a step as a wall.

## 11. Risks

- The cell sample is not in hand. R10.2 on the drawing would require a rebuild (0.30 mm
  interference), not a shim; a 1.55 sample uses 0.05 of the rim clearance.
- The 6 mm tongue still needs a fold/assembly proof; the shell's P8 relief gives it a flat
  10.228 floor, not a fold radius.
- **The 1.02 mm wall under the MCU flat is the thinnest radial wall.** It is what the ±0.1
  tolerance request protects; a ±0.2 print can land it at 0.82.
- The +z rail over P1/P2 and P3/P5 is a **1.02 mm tall band** (39° and 24°). Since rev7 the rim
  continues inward to the bore, so it rests on the sleeve's face rather than standing free; the
  FDM-bridge exposure noted in rev6 is gone.
- **A direction-limited wall probe cannot see a corner web.** `check_wall.py` fires a 17-ray fan,
  so it only finds a wall whose two faces oppose; the 0.377 rim/sleeve web had perpendicular faces
  (sleeve face ⊥ rim inner face) and no ray entered it, which is why rev6 passed at 1.020.
  `thick3d.py` is the gate for this class of defect — face pairs and exact sections, direction-free
  — and its `--selftest` proves it on the rev6 file. Run it, not just a ray probe.
- **The 0.42 maximal-disk ratio is tuned to this part.** It rejects a chord whose
  midpoint disk is bounded by a third feature, which is how the bore/step corners
  (0.884–0.991) and rev6's 0.220 corner chord (0.357 L) were removed. A genuinely thin
  wall that meets a face at an acute angle — say under ~57° — would be filtered out by
  the same rule in both methods, so a redesign that introduces a pronounced taper needs
  a manual pass: lower `CLEAR_RATIO`/`TANGENT_RATIO` temporarily and read the raw
  sub-1.02 list by hand, rather than trusting the automatic minimum.
- The clamp trades z clearance for legal ceilings: the build raises if any part comes within
  0.15 mm of its pocket wall or ceiling, so a moved part cannot silently make a film.
- The width is now **10.64**. If that is too chunky, the compact **10.44** (0.20/side board)
  variant exists but gives up the SLA margin on the one sliding fit.
- **Trapped resin** in the 1.02 channels, pocket group and J1/TH1 holes: wash and post-cure, and
  certified resin only (the part touches skin).
- **PCBWay's viewer flags section cut edges.** Their 0.22 / 0.23 came from a cutaway of the 0.80
  file and sit at the +z rail ends, not at a wall; a re-check rendered the same way can re-flag
  them on the 1.02 part. The request block asks for the closed-solid check; if they still raise
  it, point at the rail's 1.02 section at those two θ.
- **A STEP re-export changes the hash without changing the shape.** `export_step.py` writes from
  the saved `.FCStd`, so the BRep save/restore leaves last-bit noise (`-0.` → `0.`) in ~1,100
  lines; the file is 1,432 B smaller than the build's export and its SHA-256 differs. The quoted
  hash in README *PCBWay order* and `PCBWay-reply.md` must be re-read from the file after any
  re-export — they are not stable across exports, only the geometry is.

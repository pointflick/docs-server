# shell — inner shell for the pilOt ring

**This is a printed prototype housing, not a mould for the real ring.** It proves that the
rolled FPCB and the CT 150732 cell can co-exist in a ring and gives access to the board while
the design is still moving. It is dimensioned so that **PCBWay SLA is the floor process**: every
fit has more clearance than SLA's ±0.2 mm, and there is no designed feature anywhere on the part
thinner than **1.02 mm** — 0.02 over PCBWay's 1.00 mm 3D-print minimum, not the 0.80 that was
assumed until 2026-11-25. Face-pair distances and 720 exact radial sections both measure **1.020**
(*Wall audit*). The bore **R8.80**
is final — it is set by the 1.02 wall under the MCU island's flat, not by the finger (Ø17.60,
about a US 7¼).

- **Board:** `../kicad/tx-ir/ring/ring/ring.kicad_pcb`
- **Numbers:** `const RING` in `../code/ring-viewer/index.html` (read at build time)
- **Board data:** `../code/ring-viewer/sync_pcb.py` (parts, pads, heights)
- **Build:** `build_inner_shell.py` → `inner_shell.FCStd` / `.step` / `.stl`
- **Re-export:** `export_step.py` → rewrites `.step` / `.stl` from the saved `.FCStd`
- **Plan / decisions:** `plan.md`
- **Order:** **PCBWay order — form fields** below (the STEP hash, dropdown selections and copy-paste notes)

```python
exec(open(r"...\shell\build_inner_shell.py").read())     # inside FreeCAD 1.1.4
# or headless, which is how it is now built:
#   freecadcmd.exe build_inner_shell.py
```

The script re-reads `RING`, re-parses the board and **refuses to build** if the board length,
the cell arc (≥ 360°) or the part set moved.

**After a headless build, run the view fixer once.** `freecadcmd` writes the `.FCStd` **without a
`GuiDocument`**, i.e. with no camera and no per-object visibility — the file opens on a blank
view and the objects can look missing even though the geometry is there. Fix it with:

```
"C:\Program Files\FreeCAD 1.1\bin\FreeCAD.exe" shell\refit_view.py
```

That shows only `InnerShell`, frames it axonometric and saves. The three references
(`Ref_Flex`, `Ref_Cell`, `Ref_BcuParts`) stay in the tree, hidden — toggle them to check
clearance. The committed `.FCStd` has the camera; `.step` and `.stl` are unaffected.

**Re-exporting without a rebuild.** `freecadcmd.exe shell\export_step.py` opens `inner_shell.FCStd`,
checks that it is the rev7 1.02 solid (1205.2 mm³, one valid solid) and writes `.step` / `.stl` with
the same call the build uses. The result is geometrically identical but not byte-identical — the
shape goes through a BRep save/restore, so ~1,100 lines come back with last-bit noise — and the
script prints the new SHA-256 so the README and the PCBWay reply can be updated from fact. Old files
are copied to `%TEMP%\pilOt-export-<stamp>\` first.

## Shape rules

1. **The seat follows the board's formed shape: flat islands, curved bends.** Each stiff island
   rests on its own plane (`d` below); each meshed gap is a fillet of radius `r = gap / turn`,
   taking the turn the viewer draws. No jewel step. R10.62 is the B.Cu radius on the flat at
   `R_BI`; it is not a single cylinder round the board arc.
2. **Cutouts are flat rectangles**, tangent to the seat cylinder at each pocket's mid-angle. The
   components are rigid rectangles; the cut is a rectangle in the board's own frame. It is
   tangent, not a chord of a semi-rigid island. At the outer radius the flat flank opens a
   little wider; the rectangle is exact at the board face, which is where the part is.
3. **Rails are flush outside** at |z| **5.32** all round; only the *channel* narrows:
   **8.60 mm** over the board, **7.60 mm** over the cell. Board rail **1.02** thick, cell rail
   **1.52** thick. Overall width **10.64 mm**.
4. **Nothing is thinner than 1.02 mm** — 0.02 over PCBWay's 1.00 floor, so an exact-1.000 face
   can never read as 0.999 on their tool. The build measures it instead of assuming it: the P8
   relief floor is **1.30**, the thinnest radial wall under the MCU flat is **1.02**, and the rim
   is carried inward to the bore so the rim/sleeve joint is **1.020**, not the 0.377 corner web
   it was in rev6. Every through pocket ends **1.02 mm** short of the sleeve's face (`Z_EXT`
   4.62); since rev7 the rim continues above that face, so a pocket's actual z ceiling is **1.72**.
   `thick3d.py` on the exported STEP measures **1.021** by face pairs and **1.020** by exact
   radial sections, and its self-test reads **0.348 / 0.375** on the rev6 file — a ray probe alone
   cannot see a corner web (*Wall audit*).
5. The bore is a true cylinder, **R8.798 = chain minimum 9.828 − 1.02 − 0.01 bite**. The MCU
   island's flat is the closest seat surface (a 7.5 mm chord across 40° sits 0.79 mm inside
   R10.62), so the bore follows it: this is the *final* number, not a starting point. Do not
   file it.
6. **The rim is continuous.** J2 and TP2 need no window of their own: both sit inside their
   pocket's angular span already, and both face the bore. There is **no +z notch**, no lip, and
   no thin ligament; the only rim opening is D1's IR window.
7. **No adhesive channel.** The cell bonds to the 10.40 seat across a real **0.10 mm bond
   line**. A 0.10 mm groove was below every print process's resolution, so it bought nothing.

## Numbers

| quantity | value | from |
|---|---|---|
| B.Cu face / board seat | R **10.620** | `R_BI = cellInner + tailH` |
| cell seat | R **10.400** | `cellInner − 0.10` bond line |
| cell inner face | R **10.500** | `cellInner` (vendor sales, R10.5) |
| **bore** | R **8.798** (Ø17.60) | chain minimum 9.828 − 1.02 − 0.01 — final, see rule 5 |
| **island flats** | 10.355 / 9.828 / 10.812 / 11.109 / 10.637 | distance of each island's plane from the axis (RF / MCU / touch / OR / charger) |
| **bend fillets** | R 3.94 / 4.25 / 5.36 / 5.14 | `r = gap / turn`; turns 51.9 / 52.6 / 39.0 / 39.0° |
| handover tapers | east 202°→205.1°, west 357.9°→2.4° | board seat → cell seat |
| deg per mm of board | **5.3298** | `180/π / R_N` |
| board channel | **8.60** clear (8.00 board + **0.30/side**) | |
| cell channel | **7.60** clear (7.20 envelope + 0.20/side; 7.15 max + 0.225) | |
| sleeve face | \|z\| **4.62** | pocket top 3.60 + 1.02 ceiling |
| rails | **1.02** board / **1.52** cell, outer at \|z\| **5.32** | flush outside, so the width is `8.60 + 2 × 1.02` |
| pocket ceilings | **≥ 1.02** — **1.72** since rev7 (1.02 sleeve wall + 0.70 of rim) | `Z_EXT − MIN_WALL`, then the rim closes the ends |
| rim top | R **12.100** | cell 1.55 max + 0.05 (the case cavity is 12.10) |
| rim inner face | **the bore**, R 8.798 | `rail_in = BORE − 0.05`, then the bore is re-cut — this is what makes the rim/sleeve joint 1.020 |
| overall | **Ø24.20**, **10.64** wide | |

**Cell envelope:** the shell is built for a **7.20 mm wide** design envelope (the vendor's
7.00 nominal / 7.15 max plus 0.05) and a **1.55 mm maximum** thickness, on the **R10.5 sales
radius**. The cell body sits at **10.500–12.050**, the seat at 10.400 (a 0.10 bond line) and the
rim at 12.100, so a 1.55 mm sample has 0.05 mm of clearance at the rim and 0.20/side in the
channel. The rim is left at 12.100 deliberately: that is the design's case cavity, so growing it
here would only make the shell clash with the case. A seat printed +0.2 therefore shows up as a
cell 0.15 proud of the rim — inspect it, don't file the rim. The vendor drawing's R10.2 is not used; if the sample measures R10.2 the shell must be
rebuilt around it, not shimmed.

**Why the part is 10.64 wide.** The board channel needs 0.30/side to survive SLA's ±0.2, and at
the 1.02 mm wall floor the rail cannot shrink: 8.00 + 0.60 + 2 × 1.02 = **10.64**. If the width
matters more than the fit margin, the compact fallback is 8.40 + 0.20/side + 2 × 1.02 = **10.44**
wide, and it accepts that a −0.2 print gives a 0.10/side board fit. (At the old 0.80 wall the
same trade came out 10.20 → 10.00; the wall floor moved both numbers out by 0.44.)

## One-time form: flat islands, bends only

`pcb-v2.md` §2: press the strip once so the islands stay flat and only the four meshed gaps
bend (R3.9–5.4 at the seat, 2.0 % copper strain), pot, no stiffeners. The
five "islands" are layout regions, not plates. The shell therefore does **not** need stiffeners,
and it never bends the board where the viewer does not: the seat *is* the island/bend chain. The
pockets are still flat rectangles because the parts are flat; that is a cutout decision, not a
board forming decision. The `jewel.raise` step stays out; the flat-island chord model is what the
seat follows.

## What is cut

Per-side clearance **+0.30** everywhere (SLA XY is ±0.2; a 0.15 IC gap could close).
Through unless marked blind.

| # | content | θ | z |
|---|---|---|---|
| P1 | U7 (QFN40 5×5, H 0.85) — **covers J2 SWD** | 52.1–83.8 | −3.54…3.60 |
| P2 | R2, C3, R14, R15 — MCU island, west edge (merged with P1) | 44.7–50.8 | −3.60…3.46 |
| P3 | R9, Y1, R8 — crystal / I²C cluster — **covers TP2** | 109.3–123.3 | −0.65…3.60 |
| P4 | C9, U5 — IMU + its bulk cap | 106.1–129.7 | −3.60…−0.62 |
| P5 | C10 (merged with P3 and P4) | 106.1–129.7 | −0.65…3.60 |
| P6 | C1, C2, C4, R11, R4, R1 — **one plain rectangle** over the whole charger island | 180.7–193.4 | −3.51…3.60 |
| P8 | BAT1 tails **and** the PCB tongue — one ramped relief | 191.0–240.9 | −2.55…2.55 |
| TH1 | the NTC on the tongue needs somewhere to sit | 235.0 | z 0, Ø1.4 through |
| IR | **D1 SFH4646 sidelooker — the only rim hole**, floor follows the seat | 52.1–80.1 | −5.42…−3.31 |
| J1 | 2 × Ø2.45 radial, **cut through to the local seat** (R11.11) | 155.8 | z ±2.20 |

Groups are assigned by x-cluster from the **live** B.Cu set (17 parts — `C19`, `R10`, `C15` and `C7`
are gone or moved to F.Cu, and `U5`, `C9`, `C10`, `R1`, `R14`/`R15` joined). Merges happen
automatically when a ligament is under `MIN_WALL`: P1/P2 (0.24 mm), P3/P5 (0.10), P4/P5 (0.80).
The charger island is no longer merged from three pockets — it is one rectangle by construction. **Every through pocket is clamped to |z| ≤ 3.60**, i.e. 1.02 mm of
sleeve left between the pocket and the sleeve's face (`Z_EXT 4.62`) — a pocket that ends within
1.02 of the face is a film, not a pocket. The ceiling could not be lowered to pay for the wall:
`C3` reaches |z| 3.43, so a legal pocket top needs 3.58, and the 1.02 mm wall had to come from
the outer face instead. Since rev7 the rim continues above that face to |z| 5.32, so a pocket's
actual z ceiling is **1.72** — the 1.02 is the sleeve wall itself, and the extra 0.70 is the
material that closed the ends. The build **raises** if any part ends up closer than
0.15 mm to its pocket wall. The only rim opening anywhere is D1's.

**Build check, 2026-12-01 (flat-island seat, PCBWay SLA, 1.02 mm floor, rev7):** rebuilt
headless against the current board and `const RING` — **1205.2 mm³, 1 solid, `isValid` true,
bbox 24.20 × 24.20 × 10.64 mm**, wall audit **1.021 by face pairs and 1.020 by exact sections,
no chord below the floor**, rim **`+z continuous | -z window only`**. Tightest ribs left: **P1/P4
and P1/P5 4.14 mm** in θ, **P1/P3 4.72 mm** — the build reports no z rib under 4.14. Bore
**R8.80** — `RING`'s 9.72 was **dropped 0.92 mm** to hold the wall under the MCU flat, which
is the permitted trade: smaller bore, never a thinner wall. The earlier 0.80 build is kept as
`inner_shell.pre-1mm.step`, the 1.02 rev6 as `regression/rev6.step` (a regression fixture,
**not** a deliverable).

rev7 exists for one reason: the rim/sleeve joint was **0.377 mm** thick, not 1.02. See
*Wall audit* — the fix carries the rim's inner face to the bore.

## Rim — continuous 360°

The headless build asserts this: it probes a ring just inside the outer face on both sides and
reports **`+z continuous | -z window only`**, raising if anything else is open.

Consequence to keep in mind: over P1/P2/P3 the +z rail is a **1.02 mm tall band** spanning 39°
(J2/P1/P2) and 24° (TP2/P3). Since rev7 it is no longer free-standing: the rim runs from the
bore to R12.10 over the sleeve's face, so the band sits on solid material. On SLA it was
supported and fine even before; on FDM it was a bridge and the most exposed feature in the
hand — that is now gone.

## IR window — aligned with the SFH4646 face

D1 emits out its −y face. The window follows the LED body, not its pads:

- **θ 52.1–80.1°** = the D1 `Lx` body span (4.5 mm) plus 0.2 per end, set as a **4.9 mm chord on
  the MCU island's 9.828 flat**; 28.0°, i.e. ~5.2 mm of arc at the rail;
- **z −3.31…−5.42** = from the emitting face (`y − Wy/2`) out through the −z rail, and 0.10
  proud of the rail's outer face so the cut is a clean through-cut;
- **floor:** the seat face minus **0.01** (`WINDOW_BITE`) inside the sleeve, and the rail's own
  radial inner face (`rail_in`) outside it — see below.

The window is 4.9 mm wide on the LED's own flat and 2.11 mm tall in z; the rail is 1.02 thick,
so the opening is the full rail section over the LED. The D1 body top is ~12.49; that is above
the rim (12.10) and is the outer case's clearance, not this part's.

**Two floors, because a plane cannot cut a flat island.** The first 1 mm build cut the window
from a plane offset `BORE + MIN_WALL`. Over a flat island that plane sits *inside* the rail's
radial inner face (`rail_in`), which is a radial offset, not a perpendicular one, so the
cut left a **0.14–0.22 mm tongue of rail** hanging in the light path. That tongue is real — our
own probe found it on the old solid — but it is **not** what PCBWay's 0.22 / 0.23 callouts point
at: those sit on the section's cut edges at the rail ends (see *PCBWay thickness map*). The
window is now cut as **one fused cutter** with two floors that meet at |z| 4.62, the sleeve's face:
inside the sleeve the floor follows the **seat** (which keeps exactly `MIN_WALL` to the bore),
and outside it the cut starts at the **rail's inner face**, which removes the rail to its full
depth. The old window also used to taper to a feather where its side plane met P1's side plane
(0.14 mm rib, 2026-11-25); cutting in the island's own plane removed that as well.

**The 0.70 is gone because the seam is gone.** Two *sequential* cuts left a coincident internal
face at the split plane (|z| 4.60 in that build); the probe measured the 0.70 of rail below it
and reported a wall. The two volumes now overlap 0.005 mm in the air below the sleeve face, so
the fuse is one solid and the single cut leaves no internal face. The rail there measures its
full 1.02.

With the +z rim intact, the ring is joined at 52–80° by **two** members: the −z strap
(0.81 mm tall × 1.07 thick) and the +z rail band.

## Retention

- **Battery end:** held by the cell — the tails solder to the BAT1 pads and the tongue goes
  under the cell, so that end cannot lift.
- **ANT1 end:** a short **clip** at θ 5°–13° (1.6 mm of arc): a flange over each board edge,
  overhanging **0.30 mm** at R+0.62, i.e. **0.35 mm clear of F.Cu**. It laps z 3.70–5.32: it
  covers the board's edge (4.00) by **0.30 in z** and stands **0.35 off F.Cu radially**, so
  ±0.2 cannot short it, and it stops **0.15 above ANT1's body** (|z| 3.55). The channel is 8.60.
  Slide the board's west tip under it first, then lay the strip round like a track.

## Process — safe on PCBWay SLA

Measured on the released files, not assumed (STEP for volume/bbox/areas, STL for topology):

| | |
|---|---|
| bbox | **24.20 × 24.20 × 10.64 mm** — every PCBWay bed, any Bambu, an Ender 3 |
| volume | **1205.2 mm³** (STEP; the FCStd stamp says the same). rev6 was 1074.6 |
| mesh | **12,130 facets**, 18,195 edges all shared, **0 non-manifold**, 1 closed solid, watertight |
| bed contact | **200 mm²** (the closed −z end annulus). SLA needs no brim; FDM does not either |
| bore | true `makeCylinder` R8.798, re-cut through the full height after the rim fuse — one clean cylinder, never a faceted revolve |
| down-facing area | **345 mm²**: −z end annulus **200 mm²** (= the bed contact), +z rail channel faces **56 mm²**, +z cell-rail undersides **46 mm²**, +z pocket ceilings **24 mm²**, −z sleeve face at the IR window **5 mm²**, P8 relief **2 mm²**, clip underside **~2 mm²** |
| orientation | **ring axis vertical** (finger axis along Z) — SLA supports the ledges, FDM bridges the pocket ceilings |

**Verdict: this revision is dimensioned for SLA, not merely printable on it.** The distinction
that matters is the axis. Held with the ring axis vertical, the layer stack runs along the ring's
width, so the channel widths and the pocket ceilings are **Z (layer) features, good to ±0.1**,
while everything radial and angular — the seat, the bore, the pocket widths — is **XY, ±0.2**.
The numbers were set against that split:

| the 0.1/0.2 question | as built | verdict on SLA |
|---|---|---|
| board channel | **8.60** = 0.30/side | survives a −0.2 on both rails with 0.10 left |
| cell channel | **7.60** = 0.20/side over the 7.20 envelope (0.225 over the 7.15 max) | survives; the cell is bonded, so this is a drop-in gap, not a sliding fit |
| pocket clearance | **0.30** per side | survives ±0.2 in θ; a 0.15 gap would have closed |
| pocket ceilings | **1.72** since rev7 (1.02 to the sleeve's face + 0.70 of rim), clamped so no ceiling is under 1.02 | `BELOW 1.0: none` |
| minimum wall | **1.02** by design, **1.020 measured** (0.5° sections) and **1.021** (face pairs) — both rails, the MCU-flat wall, and the rim/sleeve joint since rev7 | 0.02 over PCBWay's 3D-print minimum; the risk is their floor, not our geometry |
| bond line | **0.10** under the cell | a real glue line instead of a starved 0.05 |
| rim clearance | **0.05** over a 1.55 cell (design cavity 12.10) | not a print-critical number, but a +0.2 seat shows as a proud cell — inspect |
| clip | **0.35** off F.Cu, 0.30 lap | survives ±0.2; the old 0.20 could have shorted |
| tapers | quantised at **0.0625** (was 0.125 / 0.25) | below the layer height, so they read as ramps |

What is still at a limit, in order:

1. **The 1.02 walls** sit 0.02 over PCBWay's 3D-print minimum. They are the rails and the
   rim/sleeve joint (Z features) plus the MCU-flat wall (radial): ask for **±0.1 mm** and a wall
   coupon. A −0.2 on a rail is 0.82, which is still a wall — the print is not the risk here, the
   vendor's DfM flag is.
2. **The bore is final at R8.80.** Opening it to the old R9.03 puts the wall under the MCU flat
   back at 0.80, i.e. below the floor that set the bore. Ø17.60 is between a US 7¼ and 7½; the
   design's Ø19.44 is a *rebuild* at a 0.11 floor, not a file.
3. **Orientation is the order, not a preference.** If the part is auto-oriented lying down, the
   bore becomes a horizontal roof and the print is scrap. Say "ring axis vertical" on the order.
4. **Trapped resin:** the pockets, J1 holes and TH1 all open to the bore, and the P8 relief is
   open at both ends, so nothing is a blind well. Specify a proper wash and post-cure — the part
   touches skin, so certified resin only.

| process | XY accuracy | this revision | verdict |
|---|---|---|---|
| **PCBWay SLA** | ±0.2 (±0.1 on request) | walls 0.02 over the floor, every fit inside tolerance | **the target process.** Order ±0.1 and "axis vertical"; supports land on the bore, file them off |
| **PCBWay DLP** | ±0.1 | walls and fits both comfortable | best tolerance match; resin choice limited (UTR Flex / EvoDent) |
| **Bambu X1/P1** (0.4) | ±0.15–0.2 | 1.02 walls = 2.5 lines; 0.3 fits marginal | good mock-up, not a fit part: a −0.2 lands the board channel at 0.1/side |
| **Ender 3** (0.4) | ±0.3 | below the fits | mock-up only; expect to ream the channel and sand the bore |
| **PCBWay MJF / SLS PA12** | ±0.25–0.3 | fits open up, thin ring warps | handling model only, not a fit part |

### Notes

- **Coupons first, in the real process and the real orientation.** Three blocks: (a) the 8.60
  channel × 8.00 board with the 1.02 rail, (b) the 7.60 × 1.55 cell channel on the 10.40 seat,
  (c) a 1.02 mm wall over a 3.60-deep pocket, as a wall section. Minutes each; they answer
  the only questions that remain, and they do it before the 24 mm part is on the bill.
- **The wall under the MCU flat is the thinnest radial wall at 1.02** (`9.828 − 8.798`), 40° of
  arc: that is the number the ±0.1 request protects. The P8 floor is now 1.30 and is no longer
  the weak point.
- **The cell channel is a drop-in gap, not a sliding fit** — the cell is glued to the seat, so a
  loose 0.20/side only needs a centring fixture while the adhesive cures. The **board channel** is
  the real sliding fit and the first thing to check on the printed part.
- **Export:** `inner_shell.stl` is **ASCII**. Send `inner_shell.step` to PCBWay and let them mesh
  it; that avoids any tessellation argument and keeps the bore a true cylinder.
- **Resin parts** trap uncured resin in the 1.02 mm channels if the wash is short — specify a
  proper wash + post-cure, and note the part touches skin (only certified resins).

## Wall audit — `thick3d.py` is the gate

The 1.02 rule is verified on the exported STEP, not asserted by the builder, and the gate measures
the **shape**. A ray probe measures one direction, and a wall is not obliged to lie in it: rev6
shipped a 0.377 rim/sleeve web while the normal-ray probe reported `below 1.00: 0 points`. So the
gate is `thick3d.py`, which counts a gap only when the chord between two **opposing** faces runs
**through material**, and reports the smallest such chord from three independent constructions:

| method | construction | rev7 | rev6 |
|---|---|---|---|
| **(a) face pairs** | every pair of faces sharing no vertex, bbox-pruned, `distToShape()`; the chord must be inside the solid at 0.25/0.5/0.75 and clear every face by 0.42 L at its midpoint (a wall chord is a diameter, so its midpoint is ~L/2 from the skin) | **1.021** | 0.348 |
| **(b) sections** | exact radial half-plane every 0.5° (720 sections + 234 bisections); closest non-adjacent edges, opposing normals, maximal-disk midpoint, lifted to 3D | **1.020** | 0.375 |
| **(c) ray fan** | `check_wall.py` on the tessellated mesh: 1 normal + 8 rays at 45° + 8 at 60° | 1.020 at p5 — see below | not visible |

Both quantitative methods land on **1.020** for rev7: the rails, the rim/sleeve joint and the
MCU-flat wall, 0.02 over the floor. On rev6 the same code reads **0.348 / 0.375** — the web PCBWay
flagged. The 0.348 is method (a) cutting that web diagonally across 0.5° of rim faceting; the exact
sections read 0.375–0.378 at every θ. The gate reports the smaller, so the 0.03 is on the safe side.

Runtime on this 16-core machine, whole gate including both methods: **247 s sequential → 72 s on
8 workers**. Method (a) parallelises over the outer face index, (b) over the 720 section angles;
both use `spawn`ed workers that load the STEP themselves (`Part.Shape` cannot be pickled) and return
plain tuples, so the result is identical, not approximate — same 23,148 tested pairs, 22,263
tangent-rejected, 225 walls, same 1.020 at θ 1.5. The bisection pass (234 sections) stays
sequential; it is ~25 % of method (b) and depends on the sections either side of it.

| step | sequential | 8 workers |
|---|---|---|
| (a) 1,656 faces | 147 s | 27 s |
| (b) 720 sections + 234 bisections | 98 s | 43 s |
| **both** | **247 s** | **72 s** |

Those seconds are idle-machine figures: the same 8-worker work re-run while the machine was busy
read 50 s / 79 s. The ratio is the result, the seconds are indicative.

`--selftest` is the regression gate: rev6 must read 0.30–0.39 and rev7 ≥ 1.015, and it exits
non-zero otherwise. `build_inner_shell.py` runs the same two methods on the shape before it saves
and refuses to write a STEP that measures under the floor; the measured value goes into the
document's **Built** stamp.

### The false positives, and why each filter exists

A section or a fan reports chords that are not walls. Each one below was measured on rev7 and is
rejected by a named test, so the number does not rest on judgement:

| reading | what it is | rejected by |
|---|---|---|
| 0.0625 | the taper steps in the cell channel | chord lies *on* the step face (`chord_inside2d` margin) |
| 0.160 / 0.379 / 0.573 | P8 relief steps | ditto |
| 0.320 / 0.700 | bore-segment split, pocket-ceiling corner | ditto |
| 0.568 / 0.802 | rib end, cell-end taper | chord along a step face; midpoint clears only 0.10 / 0.11 L |
| 0.884 / 0.967 / 0.991 | the bore meeting an outward step, at θ 44 / 86–124 / 105 | both faces point the same way (both `−r`), or the disk at the midpoint is tangent to the bore first — 0.31–0.35 L (`faces_each_other`, `chord_tangent`) |
| 0.220 | rev6's web block — corner vertex to corner vertex, through 1.7 mm of solid | midpoint clears only **0.357 L**; a wall chord is a diameter and clears ~0.5 L (`CLEAR_RATIO` 0.42, same rule as `chord_tangent`) |
| 0.0001 | rev6's bore/seat seam — one surface split into two edges | below `MIN_CHORD` (1 µm), in both methods |

**One reading is deliberately kept.** On rev6 method (a) reports **0.348** between the z = −4.30
annulus and a rib corner 0.5° away: the rim's inner face is a 360-gon, so a face-pair chord can cut
the 0.377 web **diagonally in θ**. The chord really is a chord through material, so no filter
removes it — and the exact sections say 0.375–0.378 at every θ. The gate reports the smaller of the
two, so the 0.03 error is conservative (it under-reports the wall). It is documented rather than
tuned away: raising `TANGENT_COS` to 0.45 would hide it but leave the real 0.377 web only 0.08 of
margin instead of 0.23.

`isInside` alone cannot do this job: OCCT inflates the solid by the query tolerance, so at 1e-3 a
point lying exactly *on* a face reads IN — that is how 0.568 and 0.802 first got through.
`checkFace` stays False and the tolerance stays 1e-6.

### Why the cheap ray probe is not the gate

`check_wall.py` answers a different question, and it is worth keeping for one reason: it is the only
tool that measures the **tessellated mesh** instead of the B-rep, so it is the one that would see a
meshing fault.

It cannot certify a wall, though, and the code now says so. Run as a hemisphere fan it reported
`p0 0.020` and **62 % of rev7's points under 1.00 mm** on a part whose walls are 1.020 — a tilted
ray from a point standing microns off a step face measures the distance to that step's *corner*,
not to a wall. With the opposition filter (`FACING`, the same rule method (b) uses) that becomes
`p5 1.020 · p25 1.298 · p50 1.557`; the sub-1.00 points that remain are the 0.0625 taper steps and
the clip/rim notches, each named by the cluster table at the end of its output.

**The fan cannot see rev6's web at all.** That web joins two perpendicular faces, so the opposition
test rejects it by construction. Not a bug to chase: any direction-limited probe misses a corner
web, which is exactly why `thick3d.py` exists.

Run the gate, then the regression check, then the mesh sweep:

```
"C:\Program Files\FreeCAD 1.1\bin\python.exe" shell\thick3d.py shell\inner_shell.step
"C:\Program Files\FreeCAD 1.1\bin\python.exe" shell\thick3d.py --selftest
"C:\Program Files\FreeCAD 1.1\bin\python.exe" shell\check_wall.py [inner_shell.step|.stl]
```

`--jobs N` sets the worker count (`0` = auto: cores − 1, capped at 8; `1` = the old sequential
path).  Passing `--jobs 8` explicitly is what the numbers in the table above were measured with.

`sect2.py` is the original section probe and still runs; `thick3d.py` supersedes it for release
because it adds the material, facing and maximal-disk tests.

## PCBWay thickness map — what the 0.22 / 0.23 actually are

Their rejection came with a converted copy of the **0.80** STEP — the filename in the viewer is
`C-1Y8W1183037A_inner_shell__Open CASCADE STEP translator 7.8.1`, i.e. the pre-1 mm build, not
`5D478AFA…` — rendered as a **cutaway/section** and coloured on a **0.5–1.5 mm** scale with the
edges in dark red. Read it as a section, not a surface scan:

- **The section is why it looks alarming.** The cell arc is removed to show the interior: J1's
  Ø2.45 hole sits on the bore and the ANT1 clip flanges show at the left end. A cut face has no
  material behind it, so any thickness tool that measures across the cut reports the local web,
  not a wall.
- **Both callouts are on that cut boundary at the +z rail ends.** **B 0.22** at the west end
  (θ ≈ 0°, beside the clip) and **A 0.23** at the east end (θ ≈ 205°, the P8 handover), both at
  |z| ≈ 5.3. Neither is at the IR window.
- **On the closed rev7 solid there is nothing below 0.60 at either end.** The thinnest material
  there is the rim/sleeve joint, now **1.020** (see *Wall audit*). The numbers are section-edge /
  clearance readings.

So the flags did not point at a 0.22 wall; the failure was the **whole 0.80 build** — rails and
ceilings below their floor — and at 1.02 the same two ends measure 1.02. Expect their viewer to
mark those cut edges again if they re-render a section: that is a property of the view, not of the
part. The request block below therefore asks for the check on the **closed solid**.

## PCBWay order — form fields

**Submit this file:** `inner_shell.step` — AP214, **2,611,558 B**, SHA-256
`5D478AFA6EF7BB664D10B8DFAA547E2D37DFA1BF5255FB860B7D373BADE52BF0`. Do **not** upload a ZIP or
the ASCII STL; the STEP is the file the quote page accepts and the one that keeps the bore a true
cylinder. The STL is the fallback (3,153,818 B, 12,130 facets); `inner_shell.FCStd`
is the editable source and is not for the vendor.

**URL:** <https://www.pcbway.com/rapid-prototyping/manufacture/?reffercode=EFGQ> → **3D Printing**.
Upload the STEP, set the fields below, and paste the block at the bottom into **Other special
request** (or the Notes tab). The **±0.1 mm** and the **orientation** are manual-review items, not
standard dropdowns — expect a quote, not an instant price.

| form field | select / enter | why |
|---|---|---|
| Process / technology | **SLA** | the part is dimensioned for SLA; DLP is the fallback only |
| Material | **UTR 8360 (standard white)** | fit prototype and coupons; see the skin note. Somos Ledo is the tougher alternative |
| Color | **White** | UTR 8360 is white; no paint |
| Quantity | **5** | match the 5-piece board run; add 1–2 if you want a destructive fit check |
| Design units | **mm** | the STEP is mm |
| File | `inner_shell.step` | AP214; no ZIP, no STL unless they ask |
| Tolerance | **±0.1 mm** — put it in the **Features** tab or the notes (3D default is ±0.2) | the 1.02 MCU-flat wall and the 8.60/7.60 channels are set against ±0.1; ±0.2 is only just enough |
| Surface finish | **Standard / as printed, supports removed** | no sanding or plating on the bore, seat, channels, rail edges or IR window — see below |
| Supports | **Yes, remove** | they land on the bore; finish the witness marks flush, do not ream |
| Build orientation | **Custom → ring axis vertical** (or put it in the notes) | lying flat turns the bore into a roof and the 8.60 channel into an XY dimension |
| Threads / inserts | **None** | no threads, no inserts |
| Infill / layer height | default SLA; **0.05 mm** if offered | SLA is not an FDM infill part; 0.05 keeps the tapers smooth |
| Wall-thickness risk | **tick “wall thickness risk taken”** — 1.02 sits 0.02 over their 1.00 floor | the design cannot go much thicker without a bigger case: the pocket top is fixed by `C3` at \|z\| 3.43 |
| Post-processing | **Wash + post-cure**, no paint, no polish | trapped resin in the channels; skin contact |
| Coupons | optional — not in this STEP; ask them to quote 3 blocks from the dimensions in *Notes* | the 1.02 ceiling / channel check before the 24 mm part |

**Why not sanding or plating.** The bore (R8.80), seat (island flats, R10.36–11.11), channels (8.60 / 7.60) and
1.02 mm walls are at their limits. Sanding removes 20–100 µm exactly where the ±0.1 budget lives,
rounds the 1.02 rail edges and can take the rails and the MCU-flat wall below the print minimum. **Vacuum
metallising / PVD** is line-of-sight: it will not coat the bore and the two deep channels evenly,
and it adds a layer that shrinks the bore and the channels. **Electroplating** adds metal to every
surface, consumes the same fit budget, can bridge the IR window or the 1.02 mm pockets, and puts
nickel/chrome against the finger. This is an **internal, potted fit part**; the outer case is the
visible surface, so a finish here buys nothing and risks the only dimensions that matter. If the
bore feels rough, print finer (0.05 mm, or DLP) — don't abrade it.

**Skin contact.** UTR 8360 is a fit/coupon resin, not a certified skin-contact material. If the
shells will be worn, ask for a **certified skin-contact resin**; PCBWay's SLA list has no obvious
one, while **DLP EvoDent** is the dental option and is natively ±0.1. Do not wear a UTR 8360
prototype against skin for long periods.

**If they refuse ±0.1:** order the ±0.2 build — every fit survives it, and the wall that pays is
the 1.02 MCU-flat wall, which can come out at **0.82**. Measure that wall, the bore and the 8.60
board channel before accepting the shells; do not accept a ±0.2 bore unchecked. (The P8 floor is
1.30, so it is no longer the weak point.)

**Copy-paste “Other special request”:**

```text
Prototype inner shell for a finger-worn ring. Please read before printing.

1. ORIENTATION: ring axis vertical (finger axis along Z). Do NOT auto-orient it flat;
   the R8.80 bore becomes a roof and the 8.60 mm board channel becomes an XY dimension.
2. TOLERANCE: +/-0.1 mm on the bore (R8.80), the island flats, cell seat (R10.40)
   and the 8.60 / 7.60 mm channels. Standard +/-0.2 is only just enough for the
   1.02 mm wall under the MCU island.
3. SUPPORTS: on the bore. Remove and finish the witness marks flush. Do NOT ream, sand
   or polish the bore or the seat - R8.80 and the island flats are functional fits.
4. WALLS: 1.02 mm minimum (rails, the rim-to-sleeve joint, and the wall under the MCU
   island); the pocket ceilings are 1.72. This is 0.02 over your published minimum, so please
   do not thin it. We accept the wall-thickness risk flag if your DfM raises it.
5. RESIN: the part touches skin. UTR 8360 is for fit only; if you have a certified
   skin-contact resin, quote it. Otherwise mark the parts "prototype - not for skin".
6. POST: full wash and post-cure. The pockets, J1 holes and TH1 open to the bore; no
   blind wells, but the 1.02 mm channels need a proper wash.
7. NO threads, no inserts, no paint. Do not sand, polish or plate the bore, seat, channels or
   rail edges. Quantity 5.
8. WALL CHECK: please measure thickness on the CLOSED solid, not a section/cutaway. A section
   flags its own cut edges; the earlier 0.22 / 0.23 were at the cut ends of the +z rails, not
   at a wall. On the closed part the thinnest designed feature is 1.02 mm (rails, ceilings,
   rim/sleeve joint). The two flat end faces are intentional closed annuli, not a fill error.
```

**Critical dimensions for their inspection (mm):**

| feature | nominal | tolerance |
|---|---|---|
| bore | **Ø17.60** (R8.80) | ±0.1 |
| board seat | **R10.62** | ±0.1 |
| cell seat | **R10.40** | ±0.1 |
| board channel | **8.60** | ±0.1 |
| cell channel | **7.60** | ±0.1 |
| overall | **Ø24.20 × 10.64** | ±0.1 |
| minimum wall | **1.02** (rails, rim/sleeve joint, MCU-flat wall); pocket ceilings 1.72 | ≥ 1.00 |
| IR window | **4.9 wide × 2.11 tall**, θ 52.1–80.1° | ±0.1 |
| ANT1 clip | **0.35 off F.Cu**, 0.30 lap | ±0.1 |

**On arrival, check:** the 8.60 board channel (the real sliding fit), the bore with a Ø17.60 plug
gauge, a pocket ceiling ≥ 1.02, the +z rim continuous except the D1 window, and no resin in the J1
or TH1 holes. **Do not file the bore** — filing it to the design's R9.72 leaves the wall under the
MCU flat at 0.11 mm.

## Built

`inner_shell.FCStd` / `.step` / `.stl` — **1205.2 mm³, one solid, valid, watertight.**

Select **InnerShell** and read **Built** in the Data panel: `rev7 <timestamp> | 1205.2 mm3 | ...
| walls 1.02 (measured 1.020) | bore R8.80 | rim +z closed, -z IR window only`. That string is
written by the build from the gate's own measurement, just before it saves; if it is missing, has no
`measured` field or shows a different volume, the document is stale (see *Known issues*).

The released file reads `rev7 2026-12-01 22:14 | 1205.2 mm3 | 24.20 x 24.20 x 10.64 | board 8.60 /
cell 7.60 ch | rails 1.02 / 1.52 | walls 1.02 (measured 1.020) | bore R8.80 | rim +z closed, -z IR
window only`.

**The STEP has been re-exported from that document since** — last on 2026-12-03 with
`export_step.py`, which uses the same call the build does (`InnerShell.Shape.exportStep`). The
geometry is unchanged — 1,656 faces, 1,205.200 mm³, 1,908.956 mm², identical surface-type
histogram, identical bbox — but the bytes are not: the shape went through a BRep save/restore, so
1,140 lines (of ~55.4 k) came back with last-bit noise (`-0.` → `0.`, `1.4818e-15` → `1e-15`) and
the file is 1,432 B smaller. Entity numbering, schema (AP214) and units (mm) are unchanged, and a
second run of `export_step.py` reproduces the file byte-for-byte apart from its header timestamp.
That is why the SHA-256 differs; the hash in *PCBWay order* is the one to quote, and earlier copies
of the reply quoting `CCF25FAF…` describe the same shape.

**Ø24.20**, **10.64 mm** over the rails. Channels **8.60 mm** over the board and **7.60 mm** over
the cell. Rails **1.02 / 1.52**, flush at |z| 5.32; the sleeve's face is at |z| 4.62. Rims rise to
**R12.10** and the **+z rim is continuous**; the only rim opening is D1's IR window on the −z
side. The rims run from the bore to R12.10 over the sleeve's face, so the part's ends are **closed
annuli** and the rim/sleeve joint is a plain 90° block 1.020 thick. All 17 B.Cu parts are inside
their pockets with ≥0.15 mm in z. Bore **R8.80**, final. Seat 10.40 with a 0.10 bond line. No
adhesive channel. Thinnest designed wall **1.02** — both rails, the rim/sleeve joint and the
MCU-flat wall; the pocket ceilings are **1.72** because the rim now covers the sleeve's face.

**Note — the PCB is 0.260 mm and this model is cut at 0.260.** The build derives the tongue floor
from the live `mm.flex` (`TONGUE_FLOOR = 10.500 − 0.260 = 10.240`, which is the ramped P8 floor the
build prints). An earlier rev-2 print was cut at 0.272, so its radial faces sat 12 µm tighter; against
SLA's ±0.2 mm that is noise. Re-run `build_inner_shell.py` only if the flex changes again by more
than ~50 µm.

## Known issues

- **Bore R8.80 is final.** It is the bore at which the thinnest wall (under the MCU flat) is 1.02;
  opening it to R9.03 puts that wall back at 0.80 and breaks the floor. A larger finger hole means
  a rebuild with a thinner wall, not a file.
- **Cell sample:** R10.5 sales is assumed; a R10.2 drawing sample needs a rebuild, not a shim.
  The 1.55 mm max thickness and the 7.20 mm design envelope are in the model.
- **BAT1 model:** the cosmetic 3D body is 28 × 7.2 × 1.5, west face at x 38.5 and centred on
  board y 4.00; the vendor's 7.00/7.15 and 10.5/10.2 rows remain in `battery-selector.md`.
- **The +z rail bands** over P1/P2/P3 are 1.02 mm tall, spanning 39° (J2/P1/P2) and 24° (TP2/P3).
  Since rev7 the rim continues inward to the bore, so they rest on the sleeve's face instead of
  standing free; the FDM bridge risk that used to be noted here is gone.
- **The rims are carried inward to the bore** (`rail_in = BORE − 0.05`, then the bore is re-cut).
  That is what makes the rim/sleeve joint 1.020 instead of 0.377; the price is **+131 mm³** of
  resin and closed ends. Do not reintroduce a 0.20 lap to save material — it restores the 0.377
  web. The earlier `RAIL_T` (which sized only that lap) is deleted.
- **The width is 10.64** to buy the 0.30/side board fit at a 1.02 rail. The compact 10.44
  alternative (8.40 channel = 0.20/side) is recorded under *Numbers*.
- Through-pockets put the component back on the finger surface; potting after assembly is
  mandatory.
- `inner_shell.FCStd` is built from scratch each run; do not hand-edit it.
- **Stale documents:** a FreeCAD **GUI** session that still has an old `inner_shell` open will
  save that old shape over the fresh file, so the `.FCStd` can be older than the `.step`/`.stl`
  that were written beside it. This happened on 2026-11-13: the exports were correct, but the
  document held the rev-2 shape (**725.6 mm³**) with the J2 and TP2 probe windows back in the +z
  rim at θ 66.6° and 114.4°. Those windows are gone from the current build — the probes reach
  their pads through P1/P3. **Close other FreeCAD sessions before rebuilding**, and check
  **Built** or the volume: `1205.2 mm³` (rev7, closed ends) is current, `1074.6 mm³` is rev6
  (1.02 mm, 0.377 rim joint), `1058.1 mm³` is rev5 (1.00 mm), `895.8 mm³` is rev4 (0.80 mm),
  `725.6 mm³` is pre-rev-3. A headless save is ~810 KB; a GUI save is noticeably larger.
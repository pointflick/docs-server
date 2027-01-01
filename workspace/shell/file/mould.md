# `shell/mould` — two-part FreeCAD mould for casting PCB + battery in biocompatible epoxy

A **different approach** from [`shell/inner_shell.FCStd`](inner_shell.FCStd), which *prints*
a hollow inner shell. Here FreeCAD builds a **reusable two-part mould**; you place the
rolled FPCB + CT 150732 cell inside it and pour **biocompatible epoxy**, which cures
around PCB + battery into a solid ring — *except* the parts listed below, which epoxy
must not enter and which stay clear.

- **Project:** `shell/mould.FCStd` (two bodies: `Base` + `Cap`, plus `MouldMeta`)
- **Build:** `freecadcmd.exe shell\build_mould.py`  → `mould.FCStd`, `mould.step`,
  `mould_Base.step`, `mould_Cap.step`, `mould_Base.stl`, `mould_Cap.stl`
- **View fix after headless build:** `"C:\Program Files\FreeCAD 1.1\bin\FreeCAD.exe" shell\mould_refit_view.py`
  (headless `freecadcmd` writes no `GuiDocument`; mirrors `shell/refit_view.py`)
- **Rebuild inside FreeCAD:** `exec(open(r"...\shell\build_mould.py").read())`

**Nothing in the inner shell is touched.** `shell/inner_shell.FCStd`, `shell/README.md`,
`shell/plan.md`, `shell/build_inner_shell.py`, `pcb-v2.md` are unchanged; the mould is a
separate branch. The inner shell already records that a mould "belongs to the outer body,
designed for a two-plate split" (`shell/plan.md` decision 12/33); this project is that
later project, **re-scoped by the user to a mould for PCB + battery**, not for the shell.

---

## 1. What changes vs `inner_shell`

| | `inner_shell.FCStd` | `mould.FCStd` (this) |
|---|---|---|
| output | printed hollow shell (one solid, PCBWay SLA, 1.02 mm walls, 0° draft) | **two-part mould**; result is a **cast biocompatible-epoxy ring** |
| seat | precise conforming seat: flat islands + R3.9-5.4 bends, component pockets, 8.60/7.60 channels | **conforming cavity**: inner-shell `r_outer(θ)` flat-island + bend-zone + cell + tapers + clearance + epoxy, **+ exclusion reliefs** (see §5); no component pockets (potting covers parts) |
| components | B.Cu pockets clear components | epoxy **covers** everything except the 5 exclusions |
| wall floor | ≥ 1.02 mm printed wall (`MIN_WALL` inner shell) | **mould** `MOLD_WALL` 3.0 mm + **`MIN_WALL=1.1` audited `thick3d` (a)+(b)**; **epoxy** `EPX=0.60` cast (separate, see §3.1) |
| split | n/a | **two plates**, horizontal split at `z = +Z_CAV` |

**Flat-island + bend-zone layout (per request, source of truth `kicad/tx-ir/ring/ring/pcb-v2.md`
§1–§8 + `code/ring-viewer` + live board).** The cavity **follows `shell/inner_shell.FCStd`**:
`r_outer(θ)` = **flat islands** (RF / MCU / touch / OR / charger; island planes 10.355 / 9.828 /
10.812 / 11.109 / 10.637) + **meshed bend zones** with fillet **`r = gap / turn`, R3.9–5.4 mm**
(blend spans from the board's `sync_pcb` **zone strips**, `pcb-v2.md` §2 "**which column is the
blueprint**": col-3 **4.81–8.39 / 15.92–19.82 / 24.23–27.87 / 30.80–34.29** vs col-2 mechanical
4.65–8.47 / 15.93–20.11 / 23.82–27.76 / 30.91–34.63; mesh trims in §8 are copper-only) +
**207.86° board arc** + **cell seat** + **east/west handover tapers** + **cell arc**, then offset
`+PCB_T + part + PART_CLR + EPX`. **Bend-zone numbers are read live**; nothing is retyped.
`pcb-v2.md` and `code/ring-viewer` are the source; `const RING` is read, never edited.
The inner shell's *component pockets* are intentionally **not** reproduced — this mould **pots**
parts with epoxy (see §7); the inner shell remains the reference for precise seating.

---

## 2. Inputs (single source of truth, nothing retyped)

Same inputs as the inner shell; `build_mould.py` re-reads them live and refuses on drift:

- **`const RING`** in `code/ring-viewer/index.html`: `cellInner=10.50`, `tailH=0.12`,
  `l1=0.90`, `flex=0.260`, `board=39.0`, `cellStartX=38.74`, `antX=2.55`, `keepout=5.5`,
  cell `length=32.0 width=7.2 thickness=1.5`. Derived `R_BI=10.620`, `R_FO=R_BI+flex=10.880`,
  `R_CI=10.50`, `R_N=10.75`, `DPM=180/π/R_N`, `z=y−4`, board arc **207.86°**.
- **Live board** `kicad/tx-ir/ring/ring/ring.kicad_pcb` via `code/ring-viewer/sync_pcb.py`
  (islands/gaps for the non-linear `th_of(x)`, and footprint pads for J1/J2/TP2/D1/SW1/ANT1).
  Board **39.0 × 8.0 × 0.260 mm**; **4-layer**; **F.Cu = outer radial (tension) face**,
  **B.Cu = inner (bore) side**. Board length drift check `|sync − RING| ≤ 0.01`.
- **Cell** Mastang **CT 150732**: 1.5 × 7.2 × 28.0 mm, R10.5 free-state, width 7.2 envelope
  (7.15 vendor max), **t_max 1.55** → outer **12.05**, cell arc, **+6.0 × 1.5 mm NTC tongue**
  formed down onto the cell inner face at the battery end; cell seat inside mould.

### Coordinate convention (identical to inner shell; verified in `build_mould.py`)
- Ring axis **Z**. Viewer angle **θ clockwise from east**, `P3(r,θ,z) = (r·cos(−θ), r·sin(−θ), z)`.
- Board `y ∈ [0,8] → z = y − 4`. Board `x → θ` via `th_of(x)` (non-linear; flat islands +
  R3.9–5.4 bends; `x=0→θ=0`, `x=board→θ=207.86`, `x→θ` wraps past 360 on the cell arc).
- B.Cu at **R_BI=10.620**; F.Cu at **R_FO=10.880**; bore-side inward B.Cu parts reach ~**R9.83**.
- Cell inner **10.50**, outer **12.05**; PCB+cell occupy nothing inside **R≈9.7**.

---

## 3. Mould geometry (numbers actually built; printed at build time)

Ring axis **Z**. **Conforming cavity** `r_cav_out(θ)` (not a clean 360° const ring): inner
shell `r_outer(θ)` (flat islands + bend zones + cell + tapers) + `PCB_T 0.26 + PART_H 1.20 +
PART_CLR + EPX`, `min(cell outer 12.05, …)`, **full 360°** body; nothing needs a PCB in the
empty arcs (epoxy still pots there; see §7). **Inner wall `R_CAV_IN` is a cylinder**; only the
outer wall + islands/bends conform.

| parameter | symbol | value | note |
|---|---|---|---|
| epoxy thickness | `EPX` | **0.60 mm** | biocompatible epoxy over everything else; **chosen**, see §8 cure/shrinkage |
| part→cavity clearance | `PART_CLR` | **0.30 mm** | per side; placement reproducibility; epoxy pots regardless |
| mould wall | `MOLD_WALL` | **3.00 mm** | mould **material** (not a printed 1.02 part); **and `MIN_WALL=1.1` audited** (§3.1); reinforce if needed |
| cavity inner radius | `R_CAV_IN` | **9.20 mm** | `R_ENV_IN 9.50 − 0.30`; PCB inward ≥9.83, cell ≥10.50; **cylinder** |
| cavity outer radius | `R_CAV_OUT` | **≈13.68 mm max** | conforming `r_cav_out(θ)`; `R_CAV_OUT = max`, mould outer sized to keep `MOLD_WALL`; built `R_CAV_OUT=13.68` |
| cavity half-height | `Z_CAV` | **±4.90 mm** | board ±4.0 + 0.30 + 0.60; cell ±3.6 |
| mould inner radius | `R_MOLD_IN` | **6.20 mm** | `R_CAV_IN − 3.00` |
| mould outer radius | `R_MOLD_OUT` | **≈16.68 mm** | `R_CAV_OUT + 3.00` |
| mould total half-height | `Z_MOLD` | **±7.90 mm** | `Z_CAV + 3.00`; split at `z=+Z_CAV` |
| **epoxy cast result** | — | conforming `r_cav_out(θ)`, inner `R9.20`, z **±4.90** | (before exclusions; not a deliverable part; epoxy `EPX=0.60`) |

### The two parts
**`Base`** (ordinal first; **lay the FPCB in first**)
- Ring at `z = −Z_MOLD .. +Z_CAV`, inner wall `R_MOLD_IN..R_CAV_IN`, outer wall
  `R_CAV_OUT..R_MOLD_OUT`, **flat bottom** at `z=−Z_MOLD`, **cavity bottom** at `z=−Z_CAV`.
- Cavity **opens up** to `z=+Z_CAV`. One valid solid (~**6929 mm³**).

**`Cap`** (closes the top; pour + vent)
- Ring `z = +Z_CAV .. +Z_MOLD`, inner wall `R_MOLD_IN..R_CAV_IN`, outer wall
  `R_CAV_OUT..R_MOLD_OUT`, **top ring**, seats on `Base` rim at `z=+Z_CAV`.
- Carries **pour sprue** + **vent** (§4). One valid solid (~**2247 mm³**).

### Assembly (mould workflow)
1. **Mould material + release.** Choose a reusable silicone/shore mould material; use a
   **release agent compatible with biocompatible epoxy and that does not contaminate it**
   (food-grade silicone release; verify against your resin; **no mould-release into the
   part volume**). Both halves released; keep cavity + reliefs clean.
2. **Lay FPCB first.** Roll the 39.0 mm FPCB into `Base`, B.Cu inner / F.Cu outer,
   against the cavity; antenna keepout + all exclusions aligned (§5); don't distort the
   4 meshed bends; formed ring at its one-time form. (`PART_CLR` + potting means exact
   seating is not safety-critical here, but keep parts off the reliefs.)
3. **Add battery + tongue.** Solder cell tabs to **BAT1** (pad1 3.8 V / pad2 /BAT-,
   3.3 mm pitch); seat **CT150732**; place **+6.0×1.5 mm tongue** down onto cell inner
   face; keep **BAT1** pads + tongue clear. **Do not short cell tabs**; confirm no epoxy
   path into cell or tabs; **J1 pogo pads must remain exposed** (§5.3).
4. **Confirm exclusions.** Re-check §5: nothing intruding, no bridge across reliefs.
5. **Close.** Seat **`Cap`** on `Base` rim (`z=+Z_CAV`); clamp uniformly; verify
   no leaks; keep **pour + vent** free.
6. **Pour + cure.** §4 + §8. **Demould** after full cure; inspect exclusions stayed clear;
   reuse mould only after release residue check.

### 3.1 Wall-thickness check — **same `thick3d.py`, floor 1.1 mm; run on BOTH parts**

Per request, run the **same thickness check as `shell/inner_shell`** (`shell/thick3d.py`:
**(a) face-pair** + **(b) exact radial sections** every 0.5° + bisection; `MAX_SCAN=1.20`;
`MIN_CHORD`; `TANGENT`/`CLEAR` filters; **nothing re-tuned**), only with `MIN_WALL = 1.1`
instead of inner shell's `1.02`. **`floor → PASS` uses (a)+(b); `gate()` is (a)+(b).**
**(c) ray fan (`check_wall.py --fan`)** is run **separately** as **advisory** (wrapper:
`MOULD_FAN=1`); per `check_wall.py`'s own notes the direction-limited fan can report
**noise** (below-1.00 points on a sound part, rev7 included), it is **not** the `thick3d`
release gate, and `thick3d` (a)+(b) is what certifies. Wrapper **`shell/mould_thick3d.py`**:

```
"C:\Program Files\FreeCAD 1.1\bin\python.exe" shell\mould_thick3d.py \
    shell/mould_Base.step shell/mould_Cap.step
# or just:  ...\python.exe shell\mould_thick3d.py      (audits both exported STEPs)
```

**Actual result (this build, FreeCAD 1.1.4; floor 1.10; scan 1.20; 0.5° sections + bisection):**

| part | solids / valid | (a) face-pair | (b) radial sections | **min wall** | verdict |
|---|---|---|---|---|---|
| `mould_Base.step` | 1 solid / wall-PASS (see note) | no pair <1.20 | **no chord <1.20 anywhere**; **no sub-1.10 chord** | **inf (≥1.20)** | **PASS** |
| `mould_Cap.step` | 1 / true | no pair <1.20 | **no chord <1.20 anywhere**; **no sub-1.10 chord** | **inf (≥1.20)** | **PASS** |

**`mould floor 1.10 -> PASS`.** **All walls > 1.1 mm** (in fact no measured chord under
**1.20 mm** anywhere): mould `MOLD_WALL=3.00`, inner `R_CAV_IN−R_MOLD_IN=3.00`, outer wall
≥ `MOLD_WALL`, z-walls `MOLD_WALL`, cap top `MOLD_WALL`, conforming `MOLD_WALL` keeps
`R_MOLD_OUT − r_cav_out ≥ 3.00`; **reliefs don't leave slivers**. **`MIN_WALL=1.1`.**
Run after `freecadcmd shell\build_mould.py`. (Inner shell's own `MIN_WALL=1.02` is untouched;
this floor applies to the **mould** parts. **Epoxy** `EPX=0.60` is a *cast* wall, separate,
see §8 — and if "all walls 1.1" is meant to include the cast part, raise `EPX ≥ 1.1`.)

**Canonical part is `shell/mould.FCStd`.** In `mould.FCStd`, `Base` + `Cap`
`isValid=true`, 1 solid each; `doc.recompute()` clean; `check(True)` clean. **All exports
round-trip clean:** `mould.step` (combined, 2 solids) + `mould_Base.step` + `mould_Cap.step`
+ `mould_Base.stl` + `mould_Cap.stl`, `isValid=true`, closed shells, wall-PASS; **no
seam-sheet artifact.** (`Part.export` STEP writer; θ=0/360 revolve seam; no `removeSplitter`.)
Nothing measured is thinner than 1.20 mm. **"Weird sheet cutting through the ring" — not
present in `mould.FCStd`; `MouldMeta` is a proxy-free `App::FeatureTest` with no shape.**
The earlier reading was an OCCT-STEP seam artifact, now removed.

---

## 4. Pour location — **DECISION: pour from the LOWEST point, single sprue, vent at HIGHEST**

**Question: what is the optimal way to pour the epoxy in from?**

**Decision (modeled + recommended):**

> **Pour slowly into ONE sprue at the LOWEST point of the cavity; run a VENT at the
> HIGHEST point; pour low→high; keep the vent open until full; DEGASS (vacuum) before
> and/or during pour; do not pour over any exclusion zone.**

**Why this is optimal for a ring-shaped two-part mould**
- **Single low sprue** fills the cavity *bottom-up*; gravity pushes air to the top instead
  of trapping it; one injection point avoids multi-point air pockets.
- **Highest vent** gives displaced air a clear exit *and* doubles as a fill-level/fullness
  indicator (resin reaches vent = full); keep it open, cap only when full.
- **Slow pour** avoids splash/entrapped air; **vacuum degassing** before pour and/or a
  **pulsed vacuum** on the closed mould removes micro-bubbles for a clean biocompatible
  surface; **tilt slightly toward the vent** during fill; then set level to cure.
- **Avoid exclusions.** Sprue + vent sit in a **clean sector** (no keepout/pad/button/LED/
  reset region) so epoxy neither pools nor flows into a relief.

**Rising potting liquid + "does not touch our marked components."** Pour is *into a rising
level*, not a pre-filled bath. **Fill slowly from the low sprue while air vents at the top;
the rising front advances around `Base`+`Cap`.** All **marked exclusions (the 5 keep-clear
zones + J1 two holes + J2/reset 5 holes)** stay **clear/open** and **the rising liquid must
not touch them**: reliefs keep potting out, pads/part faces are proud in their voids, and
nothing is potted over; sprue + vent are in a clean sector; **keep marked features at/above
the pour mouth where possible and don't bury/cover them before full; vent before cap-up so
air can't trap under a marked face.** (J1's two holes are explicitly for potting to *flow
around* the pads **without covering/touching** them; J2/reset holes keep those pads clear.)

**Modeled pour hole (on `Cap`; pour hole in cap)**
- **Sprue `POUR_ANGLE = 270°`** (θ), outer rim, **Ø2.0 mm**, **checked not inside any
  exclusion zone** at build time (`angle_in_any(...) == None`). θ=270° is in the empty
  **cell-arc region** (no PCB there).
- **Vent `VENT_ANGLE = 90°`** (θ), outer rim, **Ø1.0 mm**, highest point, **checked not
  inside any exclusion**.
- **`freecadcmd` output confirms:** `pour angle 270.0 -> exclusion? None`,
  `vent angle 90.0 -> exclusion? None`; boolean probe confirms sprue + vent centres are
  **not inside** the mould material.

**Practical note on orientation.** Because the two-part split closes with `Cap` on
**top**, the sprue is modeled on the cap. To realize *“pour from the lowest point”* in
practice, **orient/tilt the closed mould so the sprue ends up at the lowest point** during
pouring (or extend the sprue); keep vent at highest. If your process can't orient it,
pouring slowly into the cap sprue + open vent + vacuum still gives a full, void-free part;
the *modeled* sprue location (θ=270°, clean) is chosen to not obstruct any exclusion.

**Do NOT** pour from inside the ring bore, pour over the antenna keepout, pour into a
relief, or split into multiple streams; and don't cap the vent early.

---

## 5. Parts that biocompatible epoxy **cannot enter** (exclusions)

Five keep-clear zones, **read live from the board**, nothing covered, **no epoxy volume
reserved**, verified `not mold.isInside(...)`. **`Base` base is completely complete;
ONLY 5 holes in `Base` = debug J2 (4) + reset (1);** reliefs 1,2,3,5 are **outer
`Cap` only**. **Antenna keepout: outer only. D1 IR pointing: outer only.**
Coordinates are ring space (§2); θ/z measured at build.
**Built output** (this build, mm/deg):

| # | zone | what it is | side kept clear | θ (deg) | z (mm) | board frame | how relieved |
|---|---|---|---|---|---|---|---|
| 1 | **`AntennaKeepout`** | antenna keepout **no copper any layer**; `ANT1` 2450AT18x100 (F.Cu) inside; `antX=2.55`, `keepout=5.5` | **outer only** | **0.00..28.73** | **−4.50..−0.90** | x∈[0,5.5], y∈[0,2.6] (KiCad F.Cu + B.Cu/In1/In2) | cut open **outer** wall; base complete |
| 2 | **`SW1_PushButton`** | **push button** OMRON **B3U-1100P**, **F.Cu**, top-actuated, 3.0×2.5×1.6 | **outer** (F.Cu) + full z; **actuator clearance** | **108.96..127.86** | ±4.90 | `SW1` (22.03,5.18); pads 1/2 + ground; +0.3 body, +0.6 actuator | cut open **outer** wall; nothing potted over it |
| 3 | **`J1_FCu_Power`** | **F.Cu side of J1 power** pogo pads; `PogoPad_2x24`, **pad1 `/5V_IN` + pad2 `GND`**, Ø2.4 pitch 4.4, **F.Cu copy** | **outer** (F.Cu) | **two circular holes @ θ155.81**, pad1 z−3.50..−0.90, pad2 z0.90..3.50 | `J1` (29.33,4.005); F.Cu pads read live; **hole Ø2.6 (+0.2 over Ø2.4)** | **two circular holes** (not rectangle); pad exposed; **potting flows around**; F.Cu clear; outer |
| 4 | **J2 debug + reset** | `J2` **SWD_4P** 4×Ø1.0 pitch1.27 + reset `TP2` **RESET_TP** `/RESET` Ø1.0 | **inner** (B.Cu) | **J2 θ55.23/62.55/69.94/77.16 + reset θ84.05; z≈+2.66..+3.88** | `J2` (12.18,7.28); reset `TP2` (15.36,7.26) | **per-pad circular holes** (Ø1.2, +0.1); **= the ONLY 5 holes in `Base`**; pads exposed; probing + reachable; **not** a rectangle |
| 5 | **`D1_IR_Pointing`** | **IR LED pointing side of SFH4646** (`D1`, **940 nm MIDLED sidelooker**, **F.Cu**, 3.1×2.25×1.6); **lens faces −y → −z** | **outer only** (user); pointing face clear | **60.28..81.36** | ±4.90 | `D1` (13,1.54); +0.3 body | cut open **outer** wall; base complete; **not** −z |

### Per-zone detail

**1. Antenna keepout (`AntennaKeepout`).** `ANT1` Johanson **2450AT18x100** (2.4–2.5 GHz
chip antenna, 3.2×1.6, F.Cu) at board `(antX,1.25)`. Keepout **x∈[0,5.5], y∈[0,2.6] mm,
no copper on any layer** (KiCad: F.Cu pour-only + B.Cu/In1/In2 tracks/vias/pads/pour
forbidden; `RING keepout=5.5`, `antX=2.55`). **Epoxy cannot enter**; keep the keepout
region clear on the **outer** face; base `Base` inside is complete; don't pour over it; biocompatible epoxy around the
antenna **re-tune** the antenna — note `pcb-v2.md` says tune on populated PCB; **re-check
RF after potting**, but epoxy must still not enter keepout. (mould relief + don't-pour;
see §7.)

**2. Push button (`SW1_PushButton`).** `SW1` **OMRON B3U-1100P** top-actuated tactile,
**F.Cu**, 3.0×2.5×1.6; pads 1/2 (SPST) + ground tab; **land 3.0×2.5**, no boss hole. Keep
body + **actuator travel** clear, **F.Cu side** not potted; mould relief on outer wall;
**no epoxy into the switch**. `pcb-v2.md` notes the shell needs a ~1.6 mm shell press pad
for it; for the mould, relief replaces that. Button remains operable.

**3. F.Cu side of J1 power (`J1_FCu_Power`).** `J1` **PogoPad_2x24**, charging pogo pads
**Ø2.4, 4.4 pitch**, **pad1 `/5V_IN`** (power) + **pad2 `GND`**; pads on **both** layers;
**F.Cu copy**; **no paste**; pad tie via. **two CIRCULAR holes (Ø2.6, +0.2 over pad Ø2.4)**,
one per charging pad; keep **F.Cu side** clear so **pogo contacts** mate; **potting material
can flow around**; relief on **outer** wall; **not** a rectangle. (Live board shows F.Cu ≈
B.Cu +0.003; `pcb-v2.md` says +0.15 left, **live board wins**; read live. Only **F.Cu side**
excluded; pads always exposed.)

**4. Debug J2 + reset (per-pad holes; `J2` + `Reset_TP2`).** `J2` **SWD_4P** (4×Ø1.0, 1.27
pitch, **B.Cu**, SWD `3V /SWDCLK /SWDIO GND`, no paste) + reset **`TP2` `RESET_TP` `/RESET`
Ø1.0 B.Cu**; **reset pad is TP2** (no separate reset button on this board). **Per-pad
CIRCULAR holes (Ø1.2, +0.1 over Ø1.0)**, J2's 4 + reset = **the ONLY 5 holes in `Base`**;
pads exposed; **SWD programming + reset** reachable; **not** a rectangle; **not** potted in.
(`pcb-v2` says Ø1.0 contact windows; `inner shell` `P1`/`P3` notes J2+TP2 face the bore.)

**5. IR LED pointing side of SFH4646 (`D1_IR_Pointing`).** `D1` **OSRAM SFH 4646-TV**,
**940 nm IR LED, MIDLED sidelooker**, **F.Cu**, 3.1×2.25×1.6, pads Ø1.25×1.7 pitch±1.625
(pad1 anode `3V`, pad2 cathode `Net-(D1-K)`); **lens faces −y**; **board −y → ring −z**, so
IR **points toward −z**. **User: D1 IR pointing is just OUTER.** Keep F.Cu footprint +
pointing face clear; nothing pots over lens/emission; **relief on OUTER wall only**; base
`Base` complete. (Inner shell separately opens a −z IR rim window; not used here.)
**Epoxy must not block IR emission** (here also literal: cannot enter).

**Everything else can be covered by biocompatible epoxy** — incl. U7 MCU, U5 IMU, all
B.Cu/F.Cu passives, crystal, `D3` RGB, `DZ1`, `U1/U4/U8`, `Q1–Q3`, `L1–L3`, `C12`, **BAT1
cell tabs + tongue + `TH1` NTC** (tongue formed down; note `TH1` on tongue), `ANT1` body
outside keepout, `L2`, etc. — **subject to biocompatibility** (§8).

---

## 6. Two-part mould + pour, recap

- **Part 1 `Base`:** lay rolled FPCB first; add cell + tongue; exclusion reliefs
  already cut; bottom + walls.
- **Part 2 `Cap`:** close top; **pour sprue (lowest) + vent (highest)**; exclusion
  reliefs already cut.
- **Pour:** §4. Slow, single low sprue, highest vent, vacuum degas, no exclusions, clean.
- **Cure/demould:** §8.

---

## 7. Simplifications / honesty (what is NOT claimed)

- **Conforming outer + islands + bend zones (§2/§3); inner wall `R_CAV_IN` is a cylinder.**
  Cavity matches inner-shell `r_outer(θ)` (flat islands + `r=gap/turn` R3.9–5.4 bend zones +
  cell + tapers; `pcb-v2.md` + `sync_pcb` + `const RING`) offset by `+PCB_T+PART_H+PART_CLR+EPX`.
  **NOT** reproduced: inner shell's per-part **component pockets**, `MIN_WALL` printed shell
  walls, **bore `R8.798`**, IR two-floor, `8.60/7.60` channels, printed 1.02 walls. Because
  **epoxy pots** the parts, component clearance comes from `PART_CLR + EPX`, not pockets.
  PCB/cell not locked by a conforming inner seat; `PART_CLR=0.30` + exclusions keep clearance.
  **Minimum wall >1.1 mm is audited** (§3.1), not merely designed.
- **PART_CLR=0.30** + `EPX=0.60` chosen (not measured against your PCB batch or resin).
  `R_ENV_IN≈9.50`, `R_ENV_OUT≈12.08` built (cell 12.05; ~12.5 incl. outer F.Cu parts, inside); **verify**
  against your formed board + tallest part + cell; adjust `R_CAV_*`, `Z_CAV`.
- **Epoxy thickness 0.60** chosen; shrinkage + process are resin-specific (§8).
- **Exclusion voids** are modeled as **open reliefs + “don't pour”**; we do **not** model
  separate printed blocking inserts inside the voids. If you want physical blocking,
  print/fit shims. **Reset = TP2** (no reset *button* exists on this board); if your
  assembly adds one, extend the rectangle. **SW1 actuator** clearance chosen +0.6.
- **Antenna keepout kept epoxy-free**, but **potting around/near `ANT1` can re-tune RF**;
  `pcb-v2.md` says tune on populated PCB; re-verify after cure. The mould keeps the
  keepout clear; it can't promise match.
- **Full-360° ring**: epoxy pots the no-PCB arcs too. If you want a hollow/flat result,
  cut `R_CAV_*`/add inserts; not in scope.
- **Not rendered** (no Blender/GUI in this environment); verified **numerically in
  FreeCAD** (below).
- **Mould material, release, biocompatibility** not fixed; not a certified medical device.

### Verification actually run (`freecadcmd.exe`, FreeCAD 1.1.4)
- Build prints params + zones + pour/vent checks; **`Base valid=true solids=1`**,
  **`Cap valid=true solids=1`**, **fused valid=true**; closed shell; `check(True)`
  clean (no *unorientable*); STEP + STL exported.
- Boolean probes: **cavity empty**; **pour + vent centres not inside** mould; **every
  exclusion sample not inside** mould (antenna inner+outer+mid; SW1; J1 F.Cu; reset+J2;
  D1 outer + −z). `mould.step` written.
- **Drift guard** `board length` + `RING` keys; rebuild refuses if board/RING move.

---

## 8. Biocompatible epoxy, mould release, cure (chosen where possible; verify)

- **Epoxy:** *biocompatible* epoxy; **thickness 0.60** chosen. We do **not** pick a brand;
  **verify ISO 10993 biocompatibility**, intended contact, sterilization, **low shrinkage**,
  low exotherm (ring is small; small parts → less exotherm), **low-viscosity** for fill +
  **long pot life**, full cure. **Silicone-free** where contamination matters.
  `pcb-v2.md` potting reference is **low-stress resin cured ~60 °C** for forming; **here
  the user specifies biocompatible epoxy** — **follow the epoxy's datasheet** cure
  temperature/time, **not** assume 60 °C. **Shrinkage vs `EPX=0.6` + `PART_CLR=0.30`**:
  oversize cavity if your resin shrinks.
- **Release:** mould material compatible release; **no release into part**; re-check after
  each use. **Demould only after full cure.**
- **Don't short the cell**; cell tabs/BAT1 + J1 pogo + SWD/reset + IR + antenna are clear;
  inspect after pour.

---

## 9. What is NOT modified

`shell/inner_shell.FCStd`, `shell/README.md`, `shell/plan.md`, `shell/build_inner_shell.py`,
`shell/refit_view.py`, **`shell/thick3d.py`, `shell/check_wall.py`** (`MIN_WALL=1.02`
default untouched; only `mould_thick3d.py` sets `1.1`), `pcb-v2.md`
(`kicad/tx-ir/ring/ring/pcb-v2.md`, **bend-zone source**), `battery-selector.md`,
`code/ring-viewer/*`, and the board `ring.kicad_pcb` are **untouched**.
**`const RING` is read, never edited.** New files only: `shell/build_mould.py`,
`shell/mould.FCStd`, `shell/mould.step`, `shell/mould_Base.step`,
`shell/mould_Cap.step`, `shell/mould_Base.stl`, `shell/mould_Cap.stl`,
`shell/mould_refit_view.py`, **`shell/mould_thick3d.py`**, `shell/mould.md`.

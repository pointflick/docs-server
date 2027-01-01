# Ring flex-bend + stiffener rules (size 9 = 34×8 strip + Ø18/R9 cell; 4-layer FPC + HDI microvia + stiffeners)

Status: RECORDED — agent-enforced via Konnect project rules (see §6).
FAB DECISION (2026-10-15, amended 2026-10-17): JLCPCB offers FPC (1/2/4-layer) + stiffeners but
NO rigid-flex product and (Round-1 check) no microvia on flex. The ring therefore builds as
**4-layer FPC + selective FR4 stiffeners + HDI microvia**; the microvia fab may move to
PCBWay/ALLPCB (see §7). "Rigid islands" below = FR4-stiffened zones on the 4L FPC.
JLC flex capability check vs our needs: min trace 3/3 mil (we use 8 mil) ✓, via 0.15/0.35
(we use 0.5/0.3) ✓, ENIG ✓, FR4 stiffeners 0.1–1.6 mm (we use 0.2–0.3) ✓, 0.4-pitch
BGA pads 0.19/0.21 gaps vs 0.15 SMD clearance ✓. Layout binding (`.kicad_dru` keepouts +
4L FPC stackup) happens in the PCB phase once the strip outline exists.

**HDI UPDATE (2026-10-17, U3 fanout audit):** the chip set is WLCSP (U3 = nRF52832-CIAA, 7×8 /
0.4 mm full array) and **cannot** be fanned out with through-vias alone — see §8. **HDI is ACCEPTED
(decision A):** 0.10 mm laser microvia, via-in-pad, for the enclosed U3 balls, plus a rigid FR4
island under U3. This moves the fab off plain-JLC-FPC if JLC's FPC line has no microvia — the fab
questions live in `checklist-manufacturer.md`. (The Round-1 JLC FPC check above only covered
8 mil traces and through-vias, not microvias.)

## 1. Stiffeners — the "material below the ICs" (research answer: YES, mandatory)

Bare flex bends under a part → solder-joint fatigue + copper pad lift. Flex copper adhesion is
worse than FR4 (hence oversized annular rings + teardrops + anchors everywhere), so an
unsupported part on a bend is a guaranteed field failure. Two standard mechanisms:

- **Stiffened-flex construction (our plan): components live on FR4-stiffened zones.** The FR4
  bonded over the flex *is* the stiffener — nothing extra needed under U3/U4/U5/crystals/passives.
  (Not laminated rigid-flex: JLC's FPC line has no rigid-flex product; see §7. U3 additionally
  needs a rigid island to support its microvia fanout — see §8.)
- **Bonded stiffeners (for anything that must sit on flex-only area):** FR4 (typical final
  0.2–1.0 mm; fab range 0.075–3.20 mm), polyimide (0.025–0.225 mm), or stainless (EMI/thermal).
  Bonded with acrylic adhesive on the opposite side from the components (same side for ZIF/plug
  areas). Popular prototype picks: 0.20 / 0.30 mm FR4.

Stiffener geometry rules:
- Stiffener must extend ≥1.0 mm beyond the component courtyard on all sides.
- Stiffener edge stays clear of any bend: ≥2–3 mm from the bend-line start (confirm with fab).*
- No component pad, via, or stiffener edge inside a bend zone, ever.
- The battery bonds to its flex carrier (the cell itself stiffens that arc); keep rigid→flex
  transitions ≥3 mm from the battery tabs.

Our mapping: Islands A/B/C take ALL ICs + passives (no extra stiffener). J1 pogo pads, J2 SWD
pads, TP1/TP2 live on the flex tail → each gets a 0.2–0.3 mm FR4 stiffener on the opposite side,
sized courtyard + 1.0 mm, until/unless layout moves them onto a rigid island.

## 2. Bend classification and radius

- The ring is a **static bend-to-install**: curled once to final radius, then potted. NOT a hinge.
  Use the IPC-2223 **stable** column (dynamic 100–150× rules do NOT apply).
- Minimum radius, stable: **r ≥ 10× flex thickness** (1–2 flex layers; 20× for multilayer).
  Our flex ≈ 0.2 mm → r ≥ 2 mm. Ring inner radius ≈ 9 mm (≈45×). Verdict: ring curvature is
  a non-issue; only the rigid↔flex **transition zones** need care.
- Rolled-annealed (RA) copper preferred; ED tolerable for static bends only.
- Flex coverlay (polyimide), NOT solder mask, on all bend areas.

## 3. Copper in flex zones

- Traces cross each bend line **perpendicularly (90°)** — never run a trace parallel to a fold.
- For our strip (length = 34 mm flat ≈ 216° of the R9 ring, width 8 mm axial): signal traces run
  **along the strip length (circumferentially)**; fold lines are transverse (across the width).
- **Curves, not corners:** arcs only inside flex zones (arc radius ≥ 0.5 mm); 45° chamfer is the
  absolute minimum; **no 90° corners in any bend zone**. (Sharp corners concentrate stress and
  crack — the user's intuition is exactly the IPC-2223 rule.) 45°/90° acceptable on rigid islands.
- Parallel, equal-width traces with equal spacing through a bend; split wide pours into
  narrower parallel runs; fill empty bend area with blind (unconnected) copper, not solid pours.
- Ground in flex = **hatched pour only** (30–40% coverage, 0.2 mm line / 0.4 mm pitch).
  No solid planes in any bend.
- Stagger traces between adjacent flex layers (≥0.3–0.5 mm offset) — never stack copper
  directly atop each other (I-beam stiffening → rapid fatigue).
- Baseline geometry: 0.2 mm traces / 0.125–0.2 mm spaces; widen flex traces +10% to compensate
  hatch impedance rise; power (VBAT/GND) ≥ 0.3 mm.

## 4. Keepouts (encoded as DRC keepout zones at layout; enforced by review until then)

- No pads, plated holes, or vias inside a bend zone, ever.
- Pads/vias ≥ **1.27 mm (50 mil) minimum, 3.175 mm (125 mil) preferred** from any rigid→flex
  transition boundary.
- Coverlay overlaps **1.0–2.5 mm** into the rigid section; never route coverlay adhesive
  into plated-hole zones.
- Teardrops on every pad/via junction; oversized annular rings (flex adhesion is poor).
- Minimum flex-area length 4 mm (rigid-flex fab rule).

## 5. Part-to-zone assignment (binding for placement)

NOTE (2026-10-17): the old 57 mm rigid-flex island split is superseded by the **34×8 single
strip**; "islands" below = stiffened zones on that strip (strip is 8 mm wide). Lengths are
indicative and follow the current placement.

| Zone | Contents | Stiffening |
|---|---|---|
| Rigid island A (~18×8 mm) | U3, U4, U5, Y1, Y2, U1, U2, all decoupling/bulk/passives, R51/R52, R11/R12, D11, Q1, R71/R72 | Rigid section itself — none extra |
| Rigid island B (~12×8 mm) | ANT1 + pi-match (L41/C41/C42) at board edge | Rigid section itself |
| Rigid island C / sensor window (~10×8 mm) | D71 SFH4646, TP1, NTC | Rigid section itself |
| Flex joints J1–J3 (+ battery carrier) | Traces ONLY (VBAT/GND ≥0.3 mm + signals 0.2 mm) | None (bend zones) |
| Flex tail pads (J1, J2, TP1, TP2) | Probe/touch copper only | 0.2–0.3 mm FR4 stiffener, opposite side, courtyard + 1.0 mm |
| Battery arc (~30 mm) | Curved cell bonded to carrier, tabs to pads | Cell self-stiffens; transitions ≥3 mm from tabs |

## 6. Machine encoding status

- Konnect project rules (agent-enforced from now on): FLEX-01…FLEX-06 (see `list_design_rules`).
- `.kicad_dru` keepout zones + rigid-flex stackup + hatched pours: bound during PCB-phase layout
  once the strip outline and island boundaries exist. Do NOT route or place before then.
- Re-confirm starred (*) values + stackup with the fab (JLCPCB rigid-flex capability matrix)
  before first order; record deviations here.

## 7. Fab reality — what plain JLC FPC cannot do, and the HDI decision (updated 2026-10-17)

JLCPCB's catalogue lists FR-4, **flexible FPC (1/2/4-layer)**, metal-core and high-frequency.
There is **no rigid-flex product**, and the standard FPC line is **no-HDI: regular 0.15/0.35 mm
through-vias only, no laser microvia / filled via-in-pad**. Two consequences:

1. **U3 (WLCSP) needs microvia fanout regardless — see §8.** A 4-layer all-flex board with
   through-vias alone cannot escape U3's enclosed balls. **HDI is ACCEPTED (decision A,
   2026-10-17):** 0.10 mm laser microvia + via-in-pad for the enclosed balls (G4/F6/B6/D2); the
   reachable U3 balls still escape the depop centre with dogbone through-vias.
2. **The fab may move.** If JLC's FPC line confirms no microvia, the HDI FPC goes to
   **PCBWay / ALLPCB** (both build HDI flex with laser microvias — re-quote the stackup). This is
   the formerly-"future rev" option, promoted to the current plan. Confirm JLC's exact FPC HDI
   capability via `checklist-manufacturer.md` before committing.

What still holds: **4-layer FPC + selective bonded FR4 stiffeners**. Differences that matter:
- The enclosed U3 balls need **via-in-pad microvias** (nothing else fits 0.4 mm pitch); a rigid
  FR4 island (≈0.2–0.3 mm stiffener) sits under U3 for microvia support + solder-joint relief.
- Stiffener/adhesive adds ~0.1–0.2 mm under islands; keep it in the radial height budget.
- Impedance control on FPC: confirm with fab at order (antenna feed only; short).
- Checked vs JLC flex limits (Round 1): 8 mil traces (min 3), 0.5/0.3 through-vias (min 0.15/0.35),
  0.19 pads / 0.21 gaps (0.15 SMD clearance), ENIG, FR4 stiffeners 0.1–1.6 mm — all compliant.
- **Historical note:** the 2026-10-15 claim "the CIAA WLCSP escapes through its depopulated centre
  (D4/D5/E4/E5) with dogbone + through vias — no microvia needed" was **wrong** — that pocket only
  reaches the balls adjacent to it (§8).

## 8. U3 fanout reality — why the WLCSP forces microvia (2026-10-17)

`nRF52832-CIAA` WLCSP: full **7×8 ball array, 0.4 mm pitch, 0.19 mm lands**, 6 depops
(B1/C1/D4/D5/E4/E5). Pad-edge channel = 0.4 − 0.19 = **0.21 mm**; the finest flex trace
(0.075 mm wire + 0.075 mm space = 0.225 mm) does **not** fit, and no through-via pad (~0.35 mm)
comes close. So a ball can only escape if it is on the **perimeter** (row A/H, col 1/7) or
**orthogonally adjacent to a depop cell** (which opens a 0.8 mm channel). Ball map for this board:

| class | balls |
|---|---|
| perimeter (edge escape) | row A (A1–A7), row H (H1–H7), col 1 (D1,E1,F1,G1), col 7 (B7,C7,D7,E7,F7,G7) |
| reaches the depop pocket | B2, C2 (via B1/C1); C4, C5, D3, E3, D6, E6, F4, F5 (via D4/D5/E4/E5) |
| **enclosed → needs via-in-pad microvia** | **B6 (DCC), D2 (GND), F6 (P0.07), G4 (IR_PWM_DRIVE)** |

Nuance: the depop pocket (D4/D5/E4/E5; x≈2.5–2.9, y≈3.8–4.2) is ringed by pads and does **not**
reach the board edge — so the GND balls around it (C4/C5/E3/F5) can be tied together and dropped
to the back-side pour with a **through-via placed inside the pocket** (the pocket is 0.8 mm wide,
room for a 0.35 mm via). Only the four enclosed balls need a 0.10 mm microvia in-pad.

Cross-check with how real rings are built — the Open Ring author, after tearing down Oura Gen 2/3
and Amazon Echo Loop: *"every single chip had to be WLCSP or BGA … even QFN with no leads was too
big … the PCB required a complex rigid-flex design with laser microvias."* So this is the normal
smart-ring wall and the normal fix — not a defect unique to us. See `checklist-manufacturer.md`.

## Sources

- IPC-2223 via Multi-Circuit-Boards flex/rigid-flex design aid (bend table r/h, stiffener
  thicknesses 0.075–3.20 mm FR4 / 0.025–0.225 mm PI, teardrops/anchors, coverlay rules).
- JLCPCB FPC capabilities + manufacturing guide (1/2/4-layer FPC, 3/3 mil, 0.15/0.35 vias,
  ENIG, FR4/PI/steel stiffeners, coverlay; bend-line crossing, stagger, hatch rules).
- Altium/Tara Dunn wearable flex survey (teardrops at rigid↔flex transitions, bend-radius
  discipline, HDI/via-in-pad for density).
- Memfault Interrupt "Smart Ring Pt.2" (rigid islands + component-free flex under battery,
  BGA/WLCSP off flex).
- Memfault Interrupt "Smart Ring Pt.1" + **Open Ring** open-hardware repo (`stawiski/open-ring`,
  CC BY-NC-SA 4.0): WLCSP/BGA mandatory + rigid-flex with laser microvias; `hardware/ring/PCBA/stackup.png`
  and `hardware/schematic_ring.pdf` as a reference stackup/schematic.

## Fab-confirmed bend data (2026-10-18, checked against vendor publications)

| source | static multilayer minimum radius | with 20-30 % margin |
|---|---|---|
| **JLCPCB** flex guide (IPC-2223) | **12 x total flex thickness** | 12 x 1.3 = 15.6 x |
| **PCBWay** published capability | **10-15 x board thickness** | up to 19.5 x |
| this project's earlier rule | 20 x (conservative) | 26 x |

Our flex: **0.260 mm** — PCBWay's 4-layer default, a 259 µm build (`pcbway-order.md` §4).

- JLCPCB: 12 x 0.260 = **3.12 mm**; +30 % = **4.06 mm**
- PCBWay: 10-15 x 0.260 = **2.60-3.90 mm**
- Design radius **R10.75** (the uniform one-time form, neutral axis) -> margin **2.8x (PCBWay, 15x) to 4.1x (PCBWay, 10x)**; **3.45x** against the 12x static rule

**Verdict: 4-layer PCBWay 0.26 mm conforms to the R10.75 uniform form for a static, one-time, potted bend with 2.8-4.1x margin.** The R1.9 "end A" row in `pcb-v2.md` §2 is the **retired flat-island budget**, not the shipped form — the shipped form is one uniform strip at R10.75. The 20x figure above is the conservative earlier rule; the uniform R10.75 passes either way.

Constraints taken from the same JLCPCB guide and now binding on this design:
1. **Via-to-bend-zone clearance >= 1.0 mm** (static). Re-checked 2026-11-14: **0** via centres sit in any of the four mesh bands.
2. **No solid copper pour inside a bend zone** - In1 GND must stop at the zone edges (split to 6-12.2
   and 16-34.2).
3. **Stagger traces between layers** in multilayer flex (avoid the I-beam stiffening effect).
4. Rigid parts/stiffeners >= **2.5 mm** from a bend region if stiffeners are ever added.
5. **RA copper preferred, ED acceptable for static bends** - our form is static, so ED is tolerable;
   ask for RA anyway.
6. JLCPCB uses 100 % **adhesiveless polyimide** and supports **1-4 layer FPC** and PI 25/50 um.

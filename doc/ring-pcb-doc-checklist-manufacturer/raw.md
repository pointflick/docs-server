# Manufacturer checklist + working assumptions — ring PCB (size 9 / R9)

Status: **OPEN** — owner to confirm with fab(s) and get quotes. Companion to `flex-bend-rules.md`
(see §7–§8) and `pcb.md`. Created 2026-10-17.

**Decision in force: Accept HDI (A).** U3 (`nRF52832-CIAA` WLCSP) cannot fan out on through-vias
alone, so the board uses **0.10 mm laser microvia / via-in-pad** for the enclosed balls
(G4/F6/B6/D2) plus a **rigid FR4 island under U3**; the rest of U3 escapes the depop centre with
dogbone through-vias. See `flex-bend-rules.md` §8 for the geometry proof.

Ask **JLCPCB first** (preferred single fab+assembly), then **PCBWay / ALLPCB** if JLC's FPC line
has no microvia. Do not commit a fab until §1 line 1 is answered.

---

## 0. Assumptions we proceed with for now (until a fab says otherwise)

| # | Item | Assumption we build to now | If wrong |
|---|---|---|---|
| A1 | Board type | 4-layer **FPC** (F.Cu / In1 / In2 / B.Cu), shipped **flat**, bent by us | re-stack |
| A2 | Flex thickness | ≈0.20 mm core total (bend radius non-issue at R9; see flex §2) | re-stack |
| A3 | Microvia | **0.10 mm laser via, ≈0.25 mm pad, 1-level** (L1–L2, L3–L4), **filled + capped** | U3 un-routable |
| A4 | Through-via | 0.20–0.30 mm drill / 0.45–0.60 mm pad, L1–L4 | resize |
| A5 | Trace/space | signal 0.15 / 0.15; power 0.30; hatch ground in bends (0.2 line / 0.4 pitch) | re-rule |
| A6 | Stiffeners | FR4 **0.30 mm under U3** (B-side); **0.20 mm** under J1/J2/TP1/TP2 pads | re-layout |
| A7 | Finish | **ENIG** | re-finish |
| A8 | Coverlay | polyimide coverlay on flex bends; LPI on stiffened zones | re-rule |
| A9 | Assembly | double-sided SMT; fab places **0.4 mm WLCSP (U3)** + 0201 passives | find specialist |
| A10 | Impedance | **not** impedance-controlled in the prototype (antenna feed <~2 mm) | re-stack |
| A11 | Battery | custom **8 × 1.7 × 25.4 mm @ R9**, ~22 mAh, 4.2 V, PCM; tabs order 1/2/3 top-down **UNCONFIRMED**, pitch TBD | respin cell |
| A12 | Quantity | 5–10 pcs prototype, then a small batch | price/MOQ |
| A13 | Antenna | ANT1 + pi-match on a stiffened zone, copper keepout beneath | retune |

---

## 1. HDI flex board — checks / quotes

| # | Check / quote | Why it matters | Our assumption | Status |
|---|---|---|---|---|
| 1.1 | **Does JLC 4-layer FPC support laser microvia + via-in-pad?** (drill, pad, levels, fill/cap) | If no → board goes to PCBWay/ALLPCB; the whole fab plan pivots | microvia 0.10 mm, filled+capped | ❓ ASK |
| 1.2 | Stackup: layer count, dielectric thicknesses/materials (PI + adhesive vs adhesiveless), total flex thickness, copper weight | bend radius, impedance, height budget | 4-layer, ≈0.20 mm, 0.5 oz (1 oz ground) | ❓ ASK |
| 1.3 | Min **trace/space** on FPC and on the HDI build-up layers | our 0.15 signal / 0.30 power must clear min | 0.15/0.15 fine; 0.075 possible at cost | ❓ ASK |
| 1.4 | Min **through-via** + min **microvia** (drill/pad/annular) | via budget; U3 pocket via needs ≈0.35 mm pad | through 0.2/0.45; microvia 0.1/0.25 | ❓ ASK |
| 1.5 | **Via-in-pad**: fill type (resin/non-conductive), plated-over + planarised? | WLCSP solder wicking → must be filled & capped | filled + capped, planar | ❓ ASK |
| 1.6 | Can microvias coexist with a bonded **FR4 stiffener** under U3? Any keepout? | U3 needs both support and via escape | stiffener on B-side, microvias on F-side | ❓ ASK |
| 1.7 | **Coverlay** on flex bends + LPI on stiff zones; coverlay registration tolerance | bend reliability + fine-pitch pad access | PI coverlay, 1.0–2.5 mm overlap | ❓ ASK |
| 1.8 | Rounded/chamfered **outline + bend-line** handling; do they ship flat? | we form the R9 bend ourselves | shipped flat, 34×8 rectangle | ❓ ASK |
| 1.9 | **Stiffener spec**: FR4 thickness tolerance, adhesive thickness, edge-to-bend rule | height budget + bend clearance | 0.2–0.3 mm FR4, ≥2–3 mm from bend | ❓ ASK |
| 1.10 | **Price + lead time + NRE**: 4L FPC + HDI + stiffeners, qty 5–10 | budget/go-no-go | — | ❓ QUOTE |
| 1.11 | If JLC says no: same 1.1–1.10 with **PCBWay / ALLPCB** | fallback fab | HDI flex supported | ❓ QUOTE |

## 2. Assembly — checks / quotes

| # | Check / quote | Why it matters | Our assumption | Status |
|---|---|---|---|---|
| 2.1 | Min placeable package: **0.4 mm-pitch WLCSP (50 balls)** and 0.35 mm? | U3 is a full-array WLCSP | placeable by fab | ❓ ASK |
| 2.2 | 0201 passives + 0402 crystals + SOT-23 + QFN (U5/U1/U2/U4) | the rest of the BOM | all standard | ❓ ASK |
| 2.3 | Double-sided reflow with via-in-pad (outgassing) — filled required | B-side has J1/BAT1/U1/U2 etc. | filled via-in-pad | ❓ ASK |
| 2.4 | Stencil/aperture for 0.4 mm WLCSP; **X-ray/AOI** for the BGA | yield + inspection | provided | ❓ ASK |
| 2.5 | Parts sourcing: fab stock (JLC parts lib) vs consigned BOM | lead time / cost | JLC basic+extended | ❓ ASK |
| 2.6 | Assembly of a **flex** part (carrier/fixture needed?) | flex reflow handling | standard carrier | ❓ ASK |

## 3. Battery cell — checks / quotes (custom curved R9)

| # | Check / quote | Why it matters | Our assumption | Status |
|---|---|---|---|---|
| 3.1 | Vendors for a **custom curved Li-Po 8×1.7×25.4 mm @ R9**, ~22 mAh, 4.2 V + PCM (Grepow, PowerStream, …) | only a custom cell nests at R9 — stock LPCV170729 is R13.39 (Ø27), won't nest | custom R9 tooled | ❓ QUOTE |
| 3.2 | **Tab pitch, tab order (1/2/3 top-down), tab position/side, nickel tab length** | BAT1 pads are placed to a guess; wrong = board respin | order 1/2/3 top-down, pitch TBD | ❓ CONFIRM |
| 3.3 | Curvature tolerance + min bend radius at the tabs | mechanical fit + joint stress | ±R9 exact | ❓ ASK |
| 3.4 | MOQ, tooling/NRE, lead time, UN38.3 + shipping (Li-ion) | budget + logistics | — | ❓ QUOTE |
| 3.5 | PCM/BMS: over-charge/discharge, NTC? (BAT1 pad 3 is NTC, currently NC) | safety + schematic match | PCM integrated | ❓ CONFIRM |

## 4. Mechanical / stack-up / antenna

| # | Check | Why | Assumption | Status |
|---|---|---|---|---|
| 4.1 | Radial height budget: cell 1.7 + adhesive + stiffener + coverlay within the shell | ring thickness | fits (to re-verify with real stiffener thickness) | ❓ |
| 4.2 | Stiffener edges clear of all bend zones (≥2–3 mm) | crack/fatigue | placement keeps ≥2–3 mm | ❓ |
| 4.3 | Antenna zone: ANT1 + pi-match on stiffened area, no battery/ground under it | 2.4 GHz tuning | keepout enforced | ❓ |
| 4.4 | Charging pads (J1 Ø2.3) and pogo alignment | charge contact | as placed | ❓ |

## 5. Fab outputs to prepare for the quote

- Gerbers: F/In1/In2/B copper, F/B mask, F/B silk, Edge.Cuts (34×8), coverlay layers.
- Drill: **through-via** and **microvia** drill files (separate, or as the fab requires).
- Stackup drawing + impedance note (or "not controlled").
- **IPC-D-356** netlist (`kicad-cli pcb export ipcd356`).
- Assembly: BOM + P&P (F and B), plus a assembly drawing.
- Stiffener drawing (zones + thickness) and coverlay drawing.
- Note: shipped flat; customer bends to R9.

## 6. Reference / licence

- **Open Ring** (`github.com/stawiski/open-ring`) — real rigid-flex ring hardware. Useful files:
  `hardware/ring/PCBA/stackup.png`, `hardware/schematic_ring.pdf`, `hardware/ring/smart-ring-main.PcbDoc`.
- Licence: **CC BY-NC-SA 4.0** — the design files (schematics *and* PCB) are fully published, but
  it is **non-commercial** + share-alike (not OSI "open source"). Fine as a design reference;
  commercial use needs the author's permission.
- Memfault Interrupt "Smart Ring Pt.1/2" — the build log behind Open Ring.

## 7. Do not commit to fab until

1. §1.1 (JLC FPC microvia yes/no) is answered → fab chosen.
2. §3.2 (battery tab order/pitch) is confirmed → BAT1 footprint frozen.
3. U3 fanout is fully routed (4 microvias + through-vias) and DRC-clean → gerbers final.


---

## 12. CURRENT BOARD — fab notes (2026-11-14, routed, DRC 0 / 0, parity 0)

Supersedes the stackup/stiffener assumptions in section 0 where they disagree. The order package is
`fab/pcbway-turnkey-2026-11-14/`; its `README.md` carries the checksums and the full note to the vendor.

**Board**
- 4-layer FPC, **54 footprints**, outline **45 × 8 mm** (39 mm body + 6 mm battery tongue), formed once to
  **R10.75 neutral / R10.62 inner** (no stiffeners, no silkscreen).
- Stack: F.Cu / In1.Cu / In2.Cu / B.Cu, total **0.260 mm** (PCBWay default, 259 µm), **RA copper
  18 / 12 / 12 / 18 µm**, ENIG, white PI coverlay both sides.
- Min trace / space **0.075 / 0.075 mm** (2.95 mil).
- **No copper on any layer inside the antenna keepout 0–5.5 × 0–2.6 mm** (west end). Only ANT1's pads
  and its 0.075 mm feed live there.

**Vias — 80 total, no buried, no sequential build**
| kind | qty | drill / pad | span |
|---|---|---|---|
| through | 42 | 0.30 / 0.60 | F → B |
| through (P-01) | 2 | 0.15 / 0.35 | F → B |
| laser microvia | 20 | 0.10 / 0.30 | F → In1 |
| laser microvia | 16 | 0.10 / 0.30 | In2 → B |

- **No stacked or co-located vias**, no buried vias → **one lamination cycle**.
- **55 of the 80 vias sit in component pads**: filled, capped and planarised, **IPC-4761 Type VII**.

**Assembly**
- Double-sided SMT: 0201 and 0402 passives, QFN40 0.40 mm (U7), WLCSP-6 (U1), WLCSP-4 (U9), LGA-14 (U5),
  2016 crystal (Y1), SOD-523, SOT-323, 0404 RGB chip LED (D3). **43 placements: 27 top / 16 bottom** (the π-match
  parts `L1`, `L3`, `C12` are placed, all F.Cu; `R5` deleted 2026-11-19; the APA-104 RGB LED and its FET gate
  deleted 2026-11-21, replaced by the B3SK3RGB RGB LED plus `R14`–`R16`; the OR (`U2`, `U3`) and the
  ship-mode switch (`U9`) are gone as well, so four parts left the BOM).
- **No DNP any more (2026-11-18).** The antenna match ships populated: `L1` 3.9 nH, `C12` 1.0 pF and
  `L3` 2.7 nH (the old `C11`, renamed when it became an inductor) — Johanson's evaluation-board starter
  values, retuned after assembly.

**Test**
- 2.4 GHz match tuned on the **assembled** board with **nothing plugged into J2** (the SWD probe sits
  4.3 mm from ANT1 and detunes it).

**Open fab questions**
1. Via-in-pad Type VII: fill material, planarisation tolerance, price.
2. 0.075/0.075 mm trace/space on 0.260 mm 4L FPC — confirm (above PCBWay's 2/2 mil floor).
3. 0.10 mm laser microvia annular ring ≥ 0.075 mm.

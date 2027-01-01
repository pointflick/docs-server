# ANT1 — 2.4 GHz antenna & π-match notes (`ring.kicad_pcb`)

`ANT1` = `Library:Johanson_2450AT18x100` — **Johanson 2450AT18A0100001E** (legacy 2450AT18A100),
3.2 × 1.6 mm ceramic chip antenna, fed through a **π shelf** (`C12` 1.0 pF / `L1` 3.9 nH /
`L3` 2.7 nH, starter values) from the **EFR32BG27** (BLE / 802.15.4, no Wi-Fi).

**Status 2026-11-21:** PCB **DRC 0 / 0**, ERC 0 / 0 / 0, board `A33CC5CC…` (588,981 B).
The antenna ground was extended this week (B.Cu land + via fence) and the feed has been
solved for Z0 — see §4/§5. Numbers below are read from the board, not from the older
52 mm / "x ≥ 10.5" audit.

---

## 1. Board facts the antenna depends on

| item | value |
|---|---|
| board | **45.0 × 8.0 mm** flex: 39.0 mm body arc + **6.0 × 1.5 mm** battery tongue (x 39–45, y 3.25–4.75) |
| stack | 4-layer PI **0.260 mm**: F.Cu 18 / d1 38 / In1 12 / d2 25 / In2 12 / d3 38 / B.Cu 18 µm, coverlay 49 µm each side, εr 3.4 |
| ANT1 | at **(2.55, 1.25)** on F.Cu; pad 1 = feed at (1.25, 1.25), pad 2 = NC at (3.85, 1.25) |
| keep-out | **x 0–5.5, y 0–2.6**, no copper on any layer; two rule areas (F.Cu forbids pour only, because the pads and the feed live there; B.Cu/In1/In2 forbid tracks, vias, pads and pour) |
| In1 GND | **12 zones**: **solid** over the flat islands (0.45–4.82, 8.39–15.93, 19.82–24.23, 27.89–30.80, 34.29–38.42), **45° hatched 0.25 / 0.75** in the 6 bend bands, one net via 3 stitches |
| B.Cu GND | **new**: land x 0.30–4.65 × y 2.85–4.35, mask-open, **6.5 mm²**; 8 through vias to In1 (§5) |
| π match | `C12` 1.0 pF shunt (1, 4) *radio side* → `L1` 3.9 nH series (2.5, 4) → `L3` 2.7 nH shunt (4, 4) *antenna side* → ANT1.1 |
| match grounds | in-pad F→In1 microvias at **(1.000, 3.225)** and **(4.000, 4.775)**; In1 is solid under both |
| feed `/ANT` | 0.075 mm, **9.77 mm on In2 + 3.22 mm on F.Cu**: U7 → B.Cu → microvia (13.418, 6.880) → In2 at y 7.087 to x 9.64 → jog to y 7.553 (x 8.5–9.0) → In2 at y 7.553 to x 4.46 → **through via (4.205, 7.302)** → F.Cu up + diagonal → `L1.2` (2.5, 4.7875) |
| feed reference | **solid In1 under the entire run** — the ribbon x 4.50–8.45 (y 7.28–7.78, 0.50 mm, priority 12) plus the solid islands either side; the 3V run was moved off In1 onto F.Cu on 2026-11-21 so nothing cuts the plane under the line any more |
| form | one-time uniform form R ≈ 10.7; the antenna end is the tightest local radius (≈1.9 mm effective), so **bend-state detune is expected** — tune worn/bent |

---

## 2. What makes a good antenna in the final flex form

A 2.4 GHz ceramic chip antenna radiates **against the ground around it, not through itself**. Five levers:

1. **Counterpoise** — the In1 pour is the other half. Longest continuous run up to the island (≥ 15 mm
   useful, λ/4 ≈ 20–25 mm ideal), no thin ground neck (it adds inductance and detunes).
2. **Keep-out** — 5.5 × 2.6 mm of nothing on every layer, chip at a corner, two edges radiating. Do
   **not** enlarge it: the shunt grounds and the feed reference live in the only growth directions left.
3. **Feed hygiene** — one width, unbroken reference, short, no stubs or layer hops; every mm counts.
4. **Bandwidth is the price of size** — high Q → narrow band → sensitive to thickness, hand, bend and
   encapsulant εr. S11 < −10 dB across 2.400–2.4835 GHz only works because the π network absorbs the detune.
5. **The environment** — the finger (εr ≈ 40) is millimetres away, the strip is a loop, cell and shell
   are adjacent. Tune **worn**, not flat.

---

## 3. π-match — topology and job

```
U7 ────────┬──── L1 ────┬──────── ANT1 (chip)
           │             │
          C12           L3
           │             │
          GND           GND
```

- **C12 (radio-side shunt)** rotates the radio port along a constant-conductance circle;
  **L3 (antenna-side shunt)** does the opposite-sign job at the antenna node. Together they set
  the resistance transformation.
- **L1 (series)** sets the loaded Q — flatter match, narrower band, as L grows.
- **Reactive cancellation:** the shunt nearest the antenna pulls the resonance; the series L and
  the other shunt re-centre it at ~50 Ω for the chip.
- The low-pass shape also attenuates the 2.8 GHz/4.8 GHz harmonics; the inductive antenna-side
  shunt weakens that end — the price of the transformation this chip needs.

**Starter values are Johanson's evaluation-board values** (datasheet p. 1, "With Matching
Circuits"), fitted so the first build transmits. JTI says the client's PCB will differ: the values
transform *"whatever the antenna measured"* → *"whatever the radio wants"*, so they follow
measurement, not simulation. The shelf is the workbench: pull `L1`, probe S11 at the antenna side,
characterize Z(f) flat / bent / worn, then derive the three values.

**The two in-pad ground microvias and the solid In1 under them are inside the match loop** — their
inductance and the pour width touching them are network parameters. Do not move them.

---

## 4. Feed impedance — 2-D field solve (2026-11-21)

Tool: `code/rf-sim/` (FD Laplace on each cross-section, energy method, `Z0 = 1/(c0 √(C_air C_diel))`,
validated to **2.8 %** against Hammerstad & Jensen). Stack as §1, coverlay modelled as PI (εr 3.4, 49 µm).

| section | Z0 | εeff | vs 50 Ω |
|---|---|---|---|
| F.Cu 0.075 over solid In1, coverlay on | **47.7** | 2.84 | −5 % |
| In2 0.075 over solid In1 (25 µm PI) | **42.3** | 2.54 | −15 % |
| In2 over one 0.75 mm In1 mesh window | 262 (worst case) | 2.18 | local |
| F.Cu 0.075 inside the keep-out (no ground) | 156 | 1.89 | local |
| π-match pad 0.875 × 0.95 mm | 8.3 | 3.24 | inside the match |
| F.Cu 0.100 mm (if the trace were widened) | 40.0 | 2.89 | −20 % |
| GCPW 0.075 / 0.15 mm gap (if coplanar ground added) | 47.3 | 2.85 | −5 % |

**Verdict.** There is no single "feed impedance": the path is a **cascade**. Two things used to be
wrong and both are now fixed:

1. **Bend 1** (x 4.81–8.39): the line crossed the 45° hatch. A 0.75 mm window leaves no reference
   within ~0.5 mm, so the local Z0 there was ~260 Ω; ~25 % of the stretch is over a 0.25 mm strip
   (42 Ω) and ~75 % over windows.
2. **East of bend 1** (x 10.9–14.2): a `3V` track ran along **In1** at y 7.27, cutting a slot in the
   plane the feed was using. Moved to **F.Cu** on 2026-11-21 (with the line straightened to y 7.087
   and 0.55 mm shorter) — In1 is now solid under the whole 9.77 mm In2 run.

Fixes applied: a **solid In1 ribbon** x 4.50–8.45, y 7.28–7.78, **0.50 mm wide** (priority 12, 0.22 mm
to the edge; inner layer 0.037 mm from the neutral axis → ≈0.21 % one-time strain, 0.5 mm of 8 mm),
plus the user's `3V` reroute. `code/rf-sim/feed_cascade.py` (ABCD cascade, 50 Ω load, 2.44 GHz):

| case | Zin | \|S11\| | VSWR |
|---|---|---|---|
| **as built: solid In1 under the whole run** | **40.6 − j6.5** | **−18.0 dB** | 1.29 |
| as built + the through via's 1.0 mm In1 antipad | 55.2 − j9.2 | −20.0 dB | 1.22 |
| without the ribbon (3.58 mm over the 25/75 grating) | 119.7 − j22.2 | −7.4 dB | 2.49 |

**The remaining −18…−20 dB is the line itself, not a discontinuity:** 42.3 Ω over 9.77 mm is 45.6° at
2.44 GHz, so it transforms 50 Ω into 40.6 − j6.5 Ω, and the via antipad's series inductance cancels
part of that again (−20.0 dB). Both are 0.03–0.07 dB of mismatch loss — noise. Nothing left to chase:
the π match absorbs the rest.

### How to read the table above (and the cascade)

**Do not sum the percentages, and do not sum the Z0s.** Each row is the *characteristic impedance of
one section*, and "−15 %" is just `(Z0−50)/50` — a per-section margin, not a loss term.

Two 42 Ω sections do not make 84 Ω or 34 Ω; the reflections combine as **phasors**, and their phase
depends on length, so they can add or cancel. The useful per-section figure is

```
rho   = (Z0 − 50) / (Z0 + 50)
theta = 360 · length / lambda_g          (degrees; lambda_g = 300 / (f·√εeff) mm)
|Gamma| ≈ 2 rho sin(theta / 2)           (isolated section in a 50 Ω system)
```

which is good for **ranking** — "this one matters, that one does not":

| section | Z0 | length | θ | ρ | \|Γ\| | dB |
|---|---|---|---|---|---|---|
| In2 solid run (all of it, as built) | 42.3 | 9.77 | 45.6° | −0.08 | 0.065 | **−23.8** |
| In2 over the bend-1 mesh (before the ribbon) | 207 | 3.58 | 15.5° | 0.61 | 0.164 | −15.7 |
| antenna-side node line in the keep-out* | 156 | 1.20 | 4.8° | 0.51 | 0.043 | −27.3 |
| In2 over one 0.75 mm window | 262 | 0.75 | 3.2° | 0.68 | 0.038 | −28.3 |
| F.Cu 0.075 over solid In1 | 47.7 | 3.22 | 15.9° | −0.02 | 0.007 | −43.6 |

\* inside the π match, not part of the radio feed — listed for scale.

**The total is never a sum of that column.** Add the sections only as a complex cascade with multiple
reflections — `feed_cascade.py` does that, which is why the pre-ribbon path was −10 dB while its worst
single row is −15.7 dB, and why the cascade now returns −18 dB while the dominant row is −23.8 dB
(the F.Cu section interferes with it). A useful sanity check for a short path is the **length-weighted
average Z0** — 43.6 Ω here, and the cascade gives 40.6 − j6.5 Ω, consistent. That check fails as soon
as a section is a large fraction of λg or a big impedance jump, i.e. exactly the mesh case.

Practical reading: a row **≳ −25 dB** is cosmetic; **−20…−25 dB** is worth a look; **worse than
−20 dB** is the one to fix. Today the worst real row is the In2 line itself at −23.8 dB, and its
cost is 0.07 dB of mismatch loss.

**Fallback if the ribbon ever has to go:** locally finer mesh (0.75 → 0.3 mm windows in a ~1.2 mm
corridor, ~−14 dB). Do **not** re-route the line to F.Cu to escape a window: 38 µm is *worse* than
25 µm. And 50 Ω would need ≈0.070 mm on F.Cu / ≈0.055 mm on In2, both under the 0.075 mm floor.


---

## 5. Ground decisions, and what must not change

**In1 stays 12 zones (decided 2026-11-21).** Solid on the flat islands so the ICs and the match
keep a plate reference; 45° hatched 0.25/0.75 in the bend bands so a solid plate cannot work-harden
the fold. The pieces are one net via three stitches (In1 4.0→9.0 at y 4.775; B.Cu 23.6→28.6 at
y 5.455 + via; F.Cu x 37.6, y 3.55→4.30 + 2 microvias). DRC 0 / 0 with that arrangement.

**B.Cu antenna ground (new, 2026-11-21).** In1 was the only GND layer in the antenna island, so
JTI's "ground vias highly recommended" had nothing to tie to. Added:

| piece | x (mm) | y (mm) | note |
|---|---|---|---|
| solid land | 0.30 – 4.65 | 2.85 – 4.35 | 4.35 × 1.50, B.Cu, **B.Mask opened** — solder land for an optional copper-foil ground extension, 6.5 mm² |
| vias, edge row | 0.60 / 1.50 | 2.95 | 2 × through 0.35/0.15; the old third at x 1.70 sat under the `Net-(ANT1-FEED)` diagonal and was dropped when the vias became through-hole |
| vias, inner row | 0.60 / 1.35 / 2.10 / 2.85 / 3.60 / 4.35 | 3.95 | 6 × through 0.35/0.15, 0.75 mm pitch ≈ λg/100 at 2.45 GHz |

**8 × through via 0.35/0.15 (annular 0.10), B.Cu ↔ In1**, all on the flat island. They are through
vias, not microvias: a 1+2+1 laser build can only drill F.Cu→In1 and In2→B, so an In1↔B.Cu
microvia is not manufacturable. The through barrel also ties In2 and leaves one small isolated pad
per site on F.Cu (no F.Cu copper there, so no stub current). In1 shields the land from F.Cu, so
the π match is electrically unchanged; the land exists to turn the ground *edge* at y 2.6 (0.55 mm
from the antenna body) into a two-layer edge and to give a foil extension somewhere to land.

**The land stops at x 4.65 on purpose.** Bend 1 runs 4.65–8.47 at 51.4°, and a solid strip across a
fold is exactly the fold-perpendicular copper the In1 mesh exists to avoid. A 2.35 mm comb (spine +
four fold-parallel teeth) was built to reach x 7.00 and then **removed again**: it carried no vias and
no RF benefit, because **In1 shields B.Cu wherever the plane exists** — B.Cu only earns its place at
the plane edge and as a solder land. Filling the rest of the island with B.Cu would be inert copper
(In1 is 38 µm under F.Cu and solid there; B.Cu is 75 µm below In1), and B.Cu is the bore/skin side,
so any extra mask opening is exposed metal against the finger.

**The π parts stay where they are (decided 2026-11-21).** Moving C12/L1/L3 further from ANT1 to open
a clean via line between the antenna and the match was considered and rejected: it lengthens the
un-matched antenna-node line (the node row is currently the row *nearest* the antenna, which is what
you want), and it buys at most a fence 0.35 mm closer to the keep-out edge — which the new edge row
already gets by using the gaps between the pads. The near field at 2.4 GHz extends ~20 mm, so a fence
between the parts and the chip cannot remove the coupling anyway.

**Lockdown (V1 and later):**

- no new In1/In2/B.Cu routing, vias or pads inside the keep-out (x 0–5.5, y 0–2.6);
- no F.Cu pour under ANT1, ever; pad 2 stays unconnected (§10);
- nothing new between the match shelf and the keep-out edge — that ground is the match's reference;
- no via barrels inside the bend bands; cross them with tracks only, perpendicular to the fold;
- keep the solid In1 under the shelf and its two microvias untouched;
- if the ground edge is ever re-cut, re-run `code/rf-sim` and re-check DRC.

---

## 6. Tuning workflow

1. **Rigid V1 / coupon:** S11 at the shelf with `L1` removed → Z_ant(f) for the plain geometry → coarse π values.
2. **Final flex, flat:** same measurement in the true stackup (coverlay on) → real Z_ant(f).
3. **Bent to wear radius, then worn:** repeat; record how far the dip moves per state, and choose
   values against the **worst** state, not the flat one.
4. **Prove it radiated:** RSSI/PER at 2.402 / 2.440 / 2.480 with the shell on. A static detune
   rescales all channels after re-centring; an un-retuned −50 MHz pull kills the **top channels
   (2470+)** first. Never tune with the `J2` probe attached; RF work on cell power, undocked.

---

## 7. Environment — quantified perturbation factors

Typical wearable ranges; "this board" is the expectation, not a measurement.

| factor | mechanism | detune | loss | this board |
|---|---|---|---|---|
| In1 slots/breaks in the return path | return-current detour adds L | 5–50 MHz | 0.5–3 dB | **none left** — solid In1 under the whole feed since the ribbon |
| finger facing the void (<1 mm, no ground between) | skin εr ≈ 40 loads the radiator | 100–300 MHz | −5…−15 dB | wear-orientation dependent |
| finger behind the In1 pour | pour shields the fringing field | 20–80 MHz | −1…−5 dB | likely case |
| metal shell, full wrap, no window | shielding can | unpredictable | −20…−40 dB — fatal | avoid |
| metal shell with ≥ 6 × 6 mm dielectric window | aperture radiation | 30–100 MHz static | −2…−5 dB | acceptable |
| ceramic (zirconia) shell | high-εr cap | −40…−80 MHz static | −1…−2 dB | workable, pre-compensate |
| resin / PEEK / nylon shell | weak dielectric | −10…−40 MHz static | −0.5…−1 dB | almost free |
| thick overmold on the chip | high-Dk load at the radiator | 50–150 MHz | 1–3 dB | **biggest hidden killer** — keep thin / low-Dk over ANT1 |
| bend to wear radius | geometry + ground coupling | 5–20 MHz repeatable | ~1 dB | bake into worn tuning |
| curved cell, opposite side | far from the near field | ~0 | ~0 | our layout, best case |
| cell pouch within 2–3 mm of ANT1 | Al laminate broadside | 50–150 MHz | −5…−12 dB | not our layout — keep it far |
| digital desense (DCDC, returns over slots) | noise into RX | n/a | 1–3 dB RX | layout rule, controllable |

---

## 8. Link budget

Range multiplier per dB of symmetric loss: −1 dB ×0.94, −3 dB ×0.84, −6 dB ×0.71, −10 dB ×0.56,
−15 dB ×0.42, −20 dB ×0.32. Realistic worn totals here: −1…−5 dB (finger/pour) + −1…−5 dB (shell)
+ −1…−2 dB (match plane) ≈ **−3…−12 dB**, i.e. roughly 4–8 m ring-to-phone — normal for the class.

At 3 m with a heavy −15 dB degradation:

| term | value |
|---|---|
| EFR32BG27 TX | +8 dBm |
| phone RX sensitivity (BLE 1M) | ≈ −96 dBm |
| available budget | ≈ 104 dB |
| FSPL at 3 m, 2.45 GHz | ≈ 49.6 dB |
| margin after −15 dB | **≈ 39 dB** |

So this is **range compression, not instability** — until a mis-tuned match leaves the top BLE channels off-centre; that is the one failure mode that looks like flakiness at close range.

---

## 9. Priority ranking of remaining effort

1. **Shell material / window** — cheapest dB available (−20 dB vs −2…−5 dB vs −1 dB).
2. **Encapsulation policy over ANT1** — thin, low-Dk, nothing bonded on the chip.
3. **Worn-state π tuning** — recovers every static detune; needs the VNA access in §6.
4. ~~**Fix the mesh crossing under the `/ANT` run**~~ — **done 2026-11-21**: a 0.50 mm solid In1 ribbon
   under the line through bend 1 took the feed from −9.8 dB to **−20.9 dB**. If the ribbon ever has
   to go, the fallback is locally finer mesh (0.75 → 0.3 mm windows in a 1.2 mm corridor, ~−14 dB).
   Do **not** "fix" it by moving the line to F.Cu: 38 µm over a window is worse than 25 µm.
5. Optional **GCPW ground beside the F.Cu feed** above y 2.6 (0.075/0.15 gap = 47.3 Ω): kills the
   lateral field at the feed, as JTI's own EVB does. Needs an F.Cu pour + mask opening, so decide
   before the next respin.
6. **Bond GND to the shell** if any of it is conductive — worth more than items 4–5 combined.
7. **Do not** widen the feed (§4), enlarge the keep-out, or add copper under ANT1.

---

## 10. ANT1 pad 2 — decided: leave it unconnected

Pad 2 (`PCB_Trace`) is netted `unconnected-(ANT1-PCB_Trace-Pad2)`, matching JTI's land pattern for
this family: terminal 1 = 50 Ω feed, terminal 2 = **NC** — copper that must be soldered for
mechanical retention but carries no electrical net. Evidence: the footprint derives from KiCad's
`RF_Antenna.pretty/Johanson_2450AT18x100`; JTI sibling datasheets state NC terminals "must be
soldered down to the landing pad for proper operation" but are not electrical; and the family
datasheet maps terminal 1 = FEED, terminal 2 = NC
(<https://www.johansontechnology.com/docs/3827/Antenna-2450AT18A0100001E-Rev4.0.pdf>).
The return path is the ground **moat edge**, not pad 2. Guard: never bond F.Cu copper to pad 2.

---

## 11. Open items

- **JTI layout file**: ask their applications team for the `2450AT18A0100001E` CAD. Our keep-out is
  5.5 × 2.6 mm against a 4.2 × 2.6 mm drawing; if theirs is really 4.2 mm we could reclaim
  ~0.85 × 2.6 mm of plane at the NC end — small, and that strip is hatched bend 1. Bench experiment.
- **Worn-state stuff table** — after the first assembled ring is measured (VNA on the shelf pads).
- **Mesh window size under the feed** — no longer urgent now that the ribbon is in; kept as the
  fallback if the ribbon ever has to go.

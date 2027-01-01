# Ring RF & clock — audit against the Silicon Labs xG27-DK2602A reference board

**Date:** 2026-11-24 · **Board:** `ring.kicad_pcb`, SHA-256 `C0BF08BF…`, 594,678 B ·
4-layer 0.260 mm PI flex, 39.00 mm body + 6.00 mm tongue · `U7` = EFR32BG27C140F768IM40-B
(QFN40 5×5, buck dc-dc).

**Scope.** Two subsystems only: the 2.4 GHz front end (`ANT1`, `C12`, `L1`, `L3`, `/ANT`) and the
HFXO (`Y1`, `/XC1`, `/XC2`). Everything is compared against the reference Silicon Labs built for
**the same SoC** — the BRD2602A radio on the xG27-DK2602A — and against the two documents that
define what the chip actually expects: **AN930.2** (2.4 GHz matching guide) and **AN928.2**
(layout design guide).

**Result in one line:** the crystal is a documented, deliberate trade; the antenna is an
*uncompensated* one; and the RF path carries one item that should be fixed before the board is
built — **there is no series DC block, so `RF2G4_IO` is DC-shorted to ground through `L1`+`L3`**
(§5).

**What this is not.** No new measurement. Every number below is either read out of
`ring.kicad_pcb`, quoted from a Silicon Labs or Johanson document, or an explicitly marked
estimate. The efficiency and range figures in §8 carry **±3 dB** and are called out as such.

Related files: [`antenna-notes.md`](antenna-notes.md) (the antenna in its own right),
[`pcb-v2.md`](pcb-v2.md) §6/§7 (decisions, feed cascade, CTUNE), [`audit1.md`](audit1.md)
(the full board audit).

---

## 0. Initial evaluation — the first read, before the follow-ups

Kept verbatim in substance, because several of these claims moved afterwards and the trail matters.

**The verdict as first delivered:** *"The antenna is not broken — it is uncompensated."* Four
findings, in the order they surfaced:

1. **Antenna model.** `2450AT18A100` where the reference uses `2450AT18D0100`. Flagged as the
   wrong *class* of part for a thin, curved, hand-adjacent edge — not because of gain, because of
   what the part is designed to survive. *(Unchanged — §2.)*
2. **Matching.** Johanson eval-board values, unmodified, on a 38 µm stack with 0603 parts. The
   reference is the proof that this is step zero: Silabs retuned **even on a flat, wide,
   solid-ground FR4 board**. *(Unchanged — §3.)*
3. **Feed.** 15.95 mm over three layers and two vias, 38 µm from ground against a 300 µm tuning
   assumption, with the shunt cap 10 mm from the pin against AN928.2's *"as close as possible"*.
   Line impedance judged healthy; the topology around it is not. *(Unchanged — §4.)*
4. **No series DC block.** `RF2G4_IO` is DC-shorted to ground through `L1`+`L3`. Flagged as
   *"the one thing I would call a bug rather than a trade-off"*, and the only item worth fixing
   before fab. *(Unchanged in substance, sharpened in consequence — §5.)*

**What the follow-ups changed**

| initial statement | corrected / sharpened |
|---|---|
| "the DC block is mandatory for the 0 dBm PA" | it is therefore a **product constraint**, not a silicon nicety: the 0 dBm PA is the 4.6 mA / −52 dBm H2 stage, i.e. exactly the one a worn device wants, and the short hard-wires the product to 11.8 mA / +8 dBm (§6) |
| "H2 has ~15 dB margin on the dev kit" | **wrong** — the reference's tightest radiated margin is **H3 at 5.1 dB** (−46.3 vs −41.2 dBm EIRP); H2 is 16.6 dB (§9) |
| "4–6 dB down" (qualitative) | quantified: EIRP ≈ **+4 ± 2 dBm** vs the reference's measured **+9.5 dBm**, i.e. range **1.3–1.5×** indoors (§8) |
| "a D0100 swap needs a new land" | the hand-swap question answered outright: **no** — and replaced with a two-coupon experiment that produces valid data without touching the board (§10) |

**What I could not establish then, and still cannot:** the D0100's land dimensions (OCR'd),
the reference's actual RF trace geometry (unpublished), the crystal's MPN (not in UG554), and the
internal reason the two PAs differ in DC tolerance. All carried into §13.

**Confidence.** Everything read from `ring.kicad_pcb` or quoted from a document is solid; the
efficiency and range figures are estimates carrying ±3 dB. The one number that would change the
verdict — measured antenna efficiency in the shell, worn — does not exist yet (§12).

---

## 1. The reference, as published

| item | BRD2602A | source |
|---|---|---|
| SoC | EFR32BG27C140F768IM40, QFN40, buck — **the same part as `U7`** | UG554 §1, Zephyr board doc |
| board | 30.4 × 45.4 mm FR4, ~1.6 mm | UG554 Fig 1.1 |
| RF match | `L1` 2.0 nH → `C1` 1.6 pF shunt → `L2` 3.2 nH → `C3` **18 pF series DC block** (a **T**, L-C-L) | AN930.2 §5.4.1, Table 5.15 |
| parts | **0201** — `LQP03TN2N0C02D`, `GRM0335C1H1R6WA01D`, `LQP03TN3N2C02D`, `GJM0335C1E180GB01D` | UG554 Table 5.1 |
| stack the values assume | 4-layer, **300 µm** top-to-first-inner GND | AN930.2 §5.4.1 |
| antenna | Johanson **2450AT18D0100** + `L9` 0 Ω + `C5` 1.0 pF | UG554 Table 5.2 |
| crystal | `X1` 38.4 MHz on `HFXTAL_I`/`HFXTAL_O` (pins 9/10) | BRD2602A-A01 schematic, sheet 2 |
| measured | **+9.5 dBm EIRP** at 8 dBm conducted; H2 −57.8, H3 −46.3, H5 −49.9 dBm EIRP | UG554 Table 5.5 |

The A01 revision note on the reference schematic reads **"Updated matching network"** — Silabs
rewrote the front end between board revisions. That is worth keeping in mind: this network is
the output of a tuning campaign on that specific layout, not a datasheet formula.

---

## 2. Antenna model — different part, and the difference is the point

| | BRD2602A | ring |
|---|---|---|
| part | **2450AT18D0100** | **2450AT18A100** (`2450AT18A0100001E`) |
| advertised | *"Detuning resilient, Edge Mount Design"* | Mini 2.45 GHz, eval-board part |
| size | 3.20 × 1.60 × **1.20** mm | 3.20 × 1.60 × **1.30** mm |
| gain / efficiency | 1.5 dBi peak, −1.0 avg, **72 % radiated** | 0.5 dBi peak, −0.5 avg, RL ≥ 9.5 dB (no efficiency quoted) |
| land | 1.0 / 2.0 / 1.0 splits, 0.6 / 0.7 gaps, 4.1 / 4.0 envelope | 2 × 1.6 × 1.6 mm at ±1.3 (4.2 mm overall) |

UG554 §5.1.4 gives the reason for the change in Silabs' own words:

> *"Because there is a significant difference between the layout (practically the board size) of
> the BRD2602A and the antenna evaluation board, the applied antenna matching network deviates
> from the recommendation. The values … were fine-tuned to match the antenna impedance close to
> 50 Ohm on the BRD2602A PCB."*

**The geometry argument — this is the part that matters.** Johanson publishes a mounting case for
the D0100 called *"Thin edge application on circular PCB"* (datasheet p.5, Mounting
Considerations 3): an **8.0 mm wide** strip, **3.4 × 2.8 mm** ground clearance, **0.6 mm** land-to-
pour gap, *"Reserve for pi-matching circuit"*. Compare the ring:

| dimension | D0100 "thin edge" case | ring |
|---|---|---|
| strip width | 8.0 mm | **8.0 mm** |
| clearance behind the antenna | 3.4 × 2.8 mm | 5.5 × 2.6 mm (keepout `0–5.5 × 0–2.6`) |
| land-to-ground-gap | 0.6 mm | **0.55 mm** (`In1` pour resumes at y 2.6; body edge y 2.05) |
| bare flex beyond the body | — | 0.95 mm (board ends at x 0) |

**The board we built is the D0100's reference geometry, with the A100 fitted to it.** The A100's
own datasheet draws a different case entirely: a 39.5 mm board, 13.5 mm ground, a 19 mm feed and
a **6.5 mm** no-ground region.

Also load-bearing: the D0100 datasheet states, in bold, *"No ground, metal PCB layers, or other
metallic components like batteries directly underneath antenna!"* The ring's keepout already
satisfies this on **all four layers** (per `pcb-v2.md` §3: the `In1` plane under `ANT1` is removed
on purpose), so the keepout is right and should not change.

---

## 3. Antenna matching — our values are the eval board, verbatim

| | BRD2602A | ring |
|---|---|---|
| network | `L9` **0 Ω** + `C5` **1.0 pF**, tuned on the kit | `C12` 1.0 pF shunt · `L1` 3.9 nH series · `L3` 2.7 nH shunt |
| provenance | Silabs' own measurements on that board | Johanson eval-board values, unmodified |
| size | 0201 | **0603** |

The A100 datasheet's "with matching circuits" figure is exactly `2.7 nH / 1.0 pF / 3.9 nH`, and
the same page warns:

> *"The antenna matching network values here are used when antenna is mounted on Johanson's
> evaluation board. The matching values and topology on client's PCB will be different."*

`pcb-v2.md` §7 already records this ("a starting point, not a tuned network"). The reference board
is the evidence for how much that matters: on a flat, wide, solid-ground FR4 board, Silabs still
had to throw the eval values away and retune.

---

## 4. The feed line — 16 mm, three layers, 38 µm from ground

Read from the board (net `/ANT`: 20 segments, **15.95 mm**, 2 vias):

```
U7.14 ──B.Cu 2.6 mm── microvia 0.30/0.10 ── In2.Cu 9.77 mm ── via 0.60/0.30
      ──F.Cu 3.22 mm── C12 (1.0 pF shunt) ── L1 (3.9 nH) ── [node] ── L3 (2.7 nH shunt → GND)
                                                          └── ANT1 feed (1.25, 1.25)
```

| | BRD2602A | ring |
|---|---|---|
| pin → match | short run, **`C1` shunt at the pin** | 15.95 mm, **~70–75°** electrical at 2.44 GHz |
| layers | top only | F.Cu → via → **In2** → **microvia** → B.Cu |
| dielectric to ground | **300 µm** (the assumption behind the reference values) | **25–38 µm** (≈10× closer) |
| width | 50 Ω on their stack | 0.075 mm = **42.3 Ω** (In2) / **47.7 Ω** (F.Cu), per `code/rf-sim` |
| elements | 4 (L-C-L + DC block) | 3 (π) |
| parts | 0201 | 0603 |

Two consequences beyond the impedance itself:

1. **AN928.2:** *"The C1 capacitor should be placed as close as possible to the corresponding
   TX/RX pin … to reduce the series parasitic inductance and avoid any detuning effects."* Our
   shunt cap sits at the **far end** of the 10 mm run, so the line is *inside* the match. Defensible
   in principle, but it means the Johanson values cannot be right for a second, independent reason.
2. **AN930.2 §4.4:** *"In the case of using a different PCB stack-up … the matching network
   component values need tuning to keep the RF performance values, especially the harmonic
   suppressions."* 300 µm → 38 µm multiplies the shunt-pad capacitance; 0603 instead of 0201
   multiplies it again.

The line itself is healthy: 42–48 Ω, mismatch loss 0.03–0.07 dB, cascade −18 to −20.9 dB
(`pcb-v2.md` §7). A good line with the wrong network on the end is still the wrong match — but
nothing here says the feed has to be redesigned.

---

## 5. The finding: there is no series DC block

AN930.2 §5.4.1, Table 5.15 — the xG27 QFN reference match:

```
L1 2.0 nH (series) → C1 1.6 pF (shunt) → L2 3.2 nH (series) → C3 18 pF (series DC block)
```

> *"The series dc blocking capacitor (C3) is mandatory when utilizing the 0 dBm PA."*

The BRD2602A is that network exactly (`L1 2N0`, `C2 1P6`, `L2 3N2`, `CC1 18P`), and UG554
describes the section as *"a three-element impedance matching and harmonic filter circuitry **and
a dc blocking capacitor**."*

**Our path has no 18 pF anywhere.** From the netlist:

```
U7.14 (/ANT) ── line ── C12.1      C12.2 = GND
                  └─── L1.2
                        L1.1 = Net-(ANT1-FEED) = L3.1
                                               L3.2 = GND      ← DC short, ~0.2 Ω
```

`C12` is a **shunt capacitor**, so it does not break the path. `L1` and `L3` are both 0603
inductors: at DC the pin is tied to ground through two part DCRs.

### Why it matters

The xG27's 0 dBm PA is a Class-D stage biased through `PAVDD` and **DC-coupled to the pin**, and
AN930.2 is explicit that it must not see a DC ground — see §6 for the full picture. A DC short at
that node is a *functional* fault (dead or current-hungry transmitter), not a decibel.

### The fix

One series capacitor between `U7.14` and the `L1`/`L3` node. The reference part is 0201
(`GJM0335C1E180GB01D`, 18 pF), which is 0.6 × 0.3 mm — small enough to fit the RF window, unlike
a 0603. **Placement needs a check**: the window is `0–5.5 × 0–2.6` with `ANT1`, the feed and the
three match elements already in `y 3.2–4.8`, and the taps are 1.5 mm apart. Expect a short jog of
`/ANT` plus a new 0201 land, DRC'd against the keepout and the 0.075 mm floor.

Keeping `L3`'s DC ground on the *antenna* side is correct and should stay: it is what the fringing-
field/via-fence work in §7 assumes, and a DC-grounded radiator is good practice.

---

## 6. What the "0 dBm PA" actually is

The EFR32BG27 (QFN40, buck) carries **two physically separate 2.4 GHz Class-D output stages**, each
fed from `PAVDD` through its own internal regulator (1.60 V for the low-power stage, 1.62 V for the
high-power one), with an internal RF switch selecting which one reaches the single `RF2G4_IO` pin.
Both are matched to the same target load, **Zpin = 37 + j5 Ω** (AN930.2 §4.1.4) — which is why one
network is expected to serve both.

| RAIL mode | Silabs calls it | ceiling |
|---|---|---|
| `RAIL_TX_POWER_MODE_2P4GIG_LP` | **low-power PA** (the "0 dBm PA") | ~0 dBm |
| `RAIL_TX_POWER_MODE_2P4GIG_HP` | **high-power PA** | +8 dBm (buck) |

The name is the *power class it is optimised for*, not a setting. A stage sized for +8 dBm is
wasteful at 1 mW; a stage sized for 1 mW cannot deliver 6 mW. Measured on the QFN buck
(AN930.2 Table 5.17):

| PA | setting | TX power | total current | H2 |
|---|---|---|---|---|
| **LP (0 dBm PA)** | raw 15 | **−1.0 dBm** | **4.6 mA** | −52.2 dBm |
| **HP** | raw 127 | **+8.0 dBm** | **11.8 mA** | −45.2 dBm |

Two things follow:

- **9 dB of link budget costs 7.2 mA.** At a 100 ms connection interval with ~1 ms of TX per
  event, 7.2 mA × 1 % ≈ **72 µA average** — order-of-magnitude the difference between a
  three-week and a six-week charge on a small cell.
- **The 0 dBm PA is also the cleaner transmitter** (H2 −52.2 vs −45.2 dBm). The low-power choice
  is simultaneously the battery and the compliance choice.

**How it is selected:** it is not a register anyone thinks about — it is the power curve. Firmware
asks for a dBm; the radio config maps that to a (PA mode, raw level) pair. The mode lives in the
RAIL/PA utility configuration and lands in the generated `rail_config.c` / `sl_rail_util_pa`
tables (`RAIL_TxPowerConfig_t.mode` is the explicit lever). The trap: **`sl_bt_ctrl_tx_power_set(0)`,
or leaving the default at 0 dBm, lands on the LP PA.** You do not opt in; it is what happens unless
+8 dBm is deliberately requested.

**Therefore our board is in a specific bind:** with the DC short, the LP PA (4.6 mA, cleanest
harmonics, the mode a worn device wants) is **unusable**, and the product is effectively hard-wired
to the HP PA (11.8 mA, 7 dB worse H2). The DC block is not "nice to have alongside the tuning
work" — it is what decides whether the ring can run in its low-power mode at all.

Silabs does not publish *why* the two stages differ in DC tolerance; the documented facts are that
the block is mandatory for the 0 dBm PA and that for xG21 the unused RF port may be hard-grounded
for the +10/+20 dBm PAs but must go through a 0.5 pF blocking cap when the 0 dBm PA is used.

---

## 7. Crystal — same frequency, very different neighbourhood

| | BRD2602A | ring |
|---|---|---|
| part | `X1` 38.4 MHz, 4-pad SMD (schematic code `3124…`, same as the MG24 kit's 39 MHz part) | **Epson `Q22FA12800147`** (FA-128), 2016, 38.4 MHz, **CL 8 pF**, ±10 ppm, LCSC C841201 |
| placement | adjacent to pins 9/10 | (21.394, 6.112), **7.3 mm** from `U7.9`/`U7.10` |
| trace | a few mm, top layer | `/XC1` 7.26 + `/XC2` 7.28 mm, 0.2 mm wide, **B.Cu**, 6.4 mm parallel at 0.4 mm pitch |
| islands | same island as the MCU | **different island** — both traces cross bend 2 (15.92–19.82 mm, 3.90 mm) |
| load caps | none (internal CTUNE bank) | none — same approach |
| ground | solid plane under the part | `In1` solid on the Y1 island, 45° hatch through the bend; 2 vias on `Y1.2`/`Y1.4` |

Where the two designs *agree*, they agree completely: no external load capacitors, the internal
CTUNE bank is the whole load. The differences are mechanical:

1. **5× the distance, as a parallel pair.** 6.4 mm of coupled run adds to the load capacitance and
   to the loop area that can pick up the DC-DC and the PA harmonics.
2. **It crosses a bend.** Both traces are on B.Cu — compression face, but still 0.112 mm from the
   mid-plane, so the same magnitude of copper strain as F.Cu. `pcb-v2.md` §2 carries the audit
   (2.0 % at the copper centreline, IPC-2223 12× thickness ⇒ R3.12 mm floor, **3.45× margin**), and
   §6 carries the mesh decision (28/41 and 27/41 samples on filled copper in bend 2; λ/20 at
   38.4 MHz is 390 mm, so the 0.25 mm apertures are electrically invisible).
3. **Ground return.** AN928.2: *"Connect the crystal case to the ground using many vias … Do not
   leave any metal unconnected and floating."* The ring went from 1 via to 2 on 2026-11-22. Two is
   the credible minimum, not generous.
4. **CTUNE is now load-bearing.** §6: stray ≈1.3 pF/line ⇒ ±33 ppm untrimmed, on top of the
   crystal's ±10 ppm, against BLE's ±50 ppm. The reference has essentially none of this.

This is a deliberate, documented trade (the MCU island had no room), not an oversight. It converts
an internal-block setting into a **required measurement step** — see §12.

---

## 8. Realistically, how good is the antenna — and what does it do to BLE range

### 8.1 The anchor

UG554 Table 5.5 measures the reference at **+9.5 dBm EIRP with +8 dBm conducted**, i.e. the D0100
delivers its datasheet 1.5 dBi peak gain on that board. That is the only calibrated point either
design has.

### 8.2 Where the ring loses

| item | cost | confidence |
|---|---|---|
| **Small counterpoise** — ground behind the keepout is ~4.4 × 5.2 mm, then the rest of the ring; Johanson's eval board is 39.5 × 13.5 mm | **−2 to −4 dB** | high (dominant term for any chip antenna on a small ground) |
| **Untuned π** (eval values, 38 µm stack, 0603, 70° line before the shunt cap) | **−0.5 to −2 dB** | low until measured |
| **A100 on a thin-edge geometry** (§2) | **−1 to −2 dB** vs the D0100 | medium |
| Hand/finger absorption | −3 to −10 dB | form-factor inherent, not a design error |
| Formed island (~12.8° at end A) + shell | −0.3 to −1 dB | medium |

Excluding the hand (which the reference does not see either, because it sits on a bench), the
design-attributable deficit is **4–6 dB**. With a hand behind it, worn antenna gain plausibly lands
at **−4 ± 2 dBi**, i.e. **EIRP ≈ +4 ± 2 dBm** at the +8 dBm setting — about **5.5 dB below the
reference**.

### 8.3 dB → metres

Range factor = `10^(Δ / 10n)`; FSPL at 2.44 GHz is 40.2 dB at 1 m, and the budget at +8 dBm
against the measured −97.9 dBm sensitivity is 105.9 dB.

| deficit | open (n = 2) | indoor (n = 3.5) | cluttered (n = 4) |
|---|---|---|---|
| 3 dB | 1.41× | 1.22× | 1.19× |
| 6 dB | 2.00× | 1.48× | 1.41× |
| 9 dB | 2.82× | 1.81× | 1.68× |
| 10 dB | 3.16× | 1.93× | 1.78× |

Indoor dB is cheap, which is why this is not a crisis: **4–6 dB is ~1.3–1.5× range**, not "the
radio does not work".

### 8.4 Practical bracket, +8 dBm, worn

| condition | estimate |
|---|---|
| open room / line of sight | **10–25 m** |
| through one interior wall | **5–12 m** |
| body between ring and phone | **2–6 m** |
| at 0 dBm (the LP PA) | divide by ~1.7 |

A tuned D0100 version of the same board should sit **1.3–1.5×** above that. That is the difference
between "fine" and "noticeably the best ring in the drawer", not between working and not.

---

## 9. Harmonics — the range-independent risk

AN930.2 §4.4 notes that the shunt capacitors in the xG27 match are **deliberately self-resonant
near the TX harmonics** to add attenuation there. Our π is Johanson's *match*, not a filter: its
values were chosen to transform the antenna impedance, 0603 parts detune them on a 38 µm
dielectric, and there is no harmonic notch by design.

Correcting an earlier verbal claim: on the reference the **tightest radiated margin is H3, not H2** —

| harmonic | measured EIRP | limit | margin |
|---|---|---|---|
| H2 4.88 GHz | −57.8 dBm | −41.2 | **16.6 dB** |
| **H3 7.32 GHz** | **−46.3 dBm** | −41.2 | **5.1 dB** |
| H5 12.2 GHz | −49.9 dBm | −41.2 | 8.7 dB |

So losing ~5 dB of harmonic rejection puts H3 at the limit. That is a pre-compliance failure mode,
and it is a stronger argument for adopting Silabs' topology than the range argument is.

---

## 10. Hand-swapping the A100 → D0100: feasible?

**No — not as a "smaller pads, some overlap" swap.** For a chip antenna the solder joint *is* a
matching element, and the two lands differ in both axes.

1. **The feed point is the match.** These parts have a steep impedance locus — that is why they
   need three elements and why Johanson prints *"tune on the populated PCB"*. Moving the feed
   contact 0.2–0.3 mm shifts the input impedance several ohms at 2.44 GHz. An overlap swap is not
   "connected but slightly off"; it is a different antenna nobody has characterised.
2. **It is a different terminal arrangement.** Our land is 2 × 1.6 × 1.6 mm at ±1.3 (4.2 overall),
   with `ANT1` pad 2 on `unconnected-(ANT1-PCB_Trace-Pad2)`. The D0100's land drawing gives
   1.0 / 2.0 / 1.0 splits with 0.6 / 0.7 gaps in a 4.1 / 4.0 envelope, and its terminal diagram
   lists **FEED … GND … FEED** — feed options at both ends plus ground terminals. Our pad 2 is
   deliberately floating, which would be an open stub. *(These figures were read from an OCR'd
   copy — read datasheet p.2 before acting on them.)*
3. **Position vs the ground edge is the critical dimension.** The thin-edge case specifies 0.6 mm
   land-to-pour; ours is 0.55 mm and only stays right if the new part lands exactly where the old
   one did. Overlap-based placement moves the radiating edge by up to ~0.5 mm.
4. **Height** 1.20 vs 1.30 mm: harmless in principle, but the coverlay window and any shell
   contact are dimensioned at 1.3.

**The rework itself** would be as easy as it gets on this board — free end of the flex, nothing
nearby — but the hazards are the substrate and the joint, not the location: 0.26 mm polyimide
needs a 100–120 °C preheat and a flat backing (hot air 330–350 °C, short dwells), the ceramic must
not be levered, and a partially wetted joint adds series inductance and resistance into the feed —
exactly the quantity being characterised. And **the result is uninterpretable without a VNA**: you
would end up with "different, unknown, unrepeatable", which cannot be designed, shipped, or learned
from.

**If the D0100 hypothesis is worth data, build coupons instead:** two small flat pieces on the same
stack, one with the D0100's correct land and one with the A100's, measured side by side. No rework
risk, and the comparison is valid because both lands are correct.

---

## 11. Actions, ranked

| # | action | class | gain / effect |
|---|---|---|---|
| 1 | **Add the series 18 pF DC block** (§5) — 0201, between `U7.14` and the `L1`/`L3` node | **bug — fix before fab** | restores the 0 dBm PA: 4.6 vs 11.8 mA, and 7 dB better H2 |
| 2 | **Retune on the first assembled board** (`pcb-v2.md` item 2) | RF sign-off, required | 0–2 dB + the harmonic margins |
| 3 | **Start the retune from AN930.2's T-match**, not Johanson's π: `2.0 nH / 1.6 pF / 3.2 nH / 18 pF` | topology | correct starting impedance (37 + j5 Ω at the pin) + a harmonic notch |
| 4 | **2450AT18D0100 + new land** at the next respin | v2 antenna | 1–2 dB peak, 2–4 dB worn stability |
| 5 | Keep the keepout exactly as is; keep the feed as is | — | already correct; `rf-sim` says 0.075 mm is the process floor |
| — | Do **not** hand-swap the antenna (§10) | — | invalid experiment |

---

## 12. Acceptance numbers for the first build

| check | method | pass |
|---|---|---|
| match | VNA at `L3.1` / `GND` for the shield, SOL-cal at the tip, **no J2 probe attached**, undocked, cell power | \|S11\| ≥ 10 dB across 2402–2480 (≥ 12 dB at 2440) |
| harmonics | 1 m radiated, 8 dBm CW, shell on | H3 EIRP ≤ −41.2 dBm with **≥ 3 dB margin**; H2/H5 likewise |
| link | RSSI/PER at 2402 / 2440 / 2480, ring **worn**, shell on | no worse than the vendor's own board by more than the §8 budget |
| TX current | at 0 dBm, LP PA | **≤ 6 mA** total (reference 4.6 mA) |
| DC path | ohmmeter, `TP2`-free: `U7.14` to `GND` | **open** — after the DC block, this is the quickest check that the fix landed |
| crystal | CW at 2402 MHz, spectrum analyser or 3 GHz counter with a near-field probe | **±10 ppm**; record the CTUNE value (`pcb-v2.md` §6) |

Never probe `/XC1`, `/XC2`, `Y1` or the XC pins — a 10 pF probe pulls the crystal by >100 ppm.

---

## 13. Not verified / open

- **The D0100 land dimensions** (§2, §10) come from an OCR'd datasheet; read p.2 directly.
- **The BRD2602A's actual RF trace width and length** are not published. AN928.2 gives the *rules*,
  not the routing; the BOM and schematics are in the kit's design-files package in Simplicity Studio.
- **The reference crystal's MPN** is not in UG554; the schematic carries the code `3124…` and no
  load capacitors, which matches the ring's approach.
- **The mechanism** behind the 0 dBm PA's DC-block requirement is not documented — only the
  requirement.
- **All efficiency numbers** in §8 are estimates with ±3 dB. One board, one VNA and one hour closes
  the mismatch term; only a radiated measurement closes the efficiency term.
- **DC-block placement** is not yet real: it needs a land in the RF window and a `/ANT` jog, DRC'd
  against the keepout and the 0.075 mm floor. Not done as part of this audit.

---

## 14. Sources

| document | used for |
|---|---|
| **UG554** xG27 Dev Kit User's Guide, Rev 1.0 | §1, §2, §3, §8.1, §9 (Tables 5.1, 5.2, 5.5) |
| **BRD2602A-A01 schematic**, sheet 2 (RF section) | §1 values, the "Updated matching network" revision note |
| **AN930.2** Rev 1.6, §4.1.4, §4.4, §5.4.1, Tables 5.15 & 5.17 | §1, §4, §5, §6, §9 |
| **AN928.2** EFR32 Series 2 Layout Design Guide | §4 (C1 placement), §7 (crystal grounding) |
| **Johanson 2450AT18A100E** datasheet | §2, §3, §10 (eval network, "values will be different", mark-up) |
| **Johanson 2450AT18D0100** datasheet, Rev 4.3 | §2 (detuning resilience, 72 % efficiency, thin-edge circular PCB case, no-metal-under rule) |
| **Zephyr** `xg27_dk2602a` board doc | §1 kit identification |
| `ring.kicad_pcb` | every ring number — segments, vias, zones, pads, netlist |

*Silabs serves its documents behind a bot filter; they were read through a text-extraction proxy on
2026-11-24. Quotes were checked against the delivered text, but the drawings themselves (lands,
figures) should be re-read from the PDF before changing copper.*

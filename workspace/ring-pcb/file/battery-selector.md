# Battery selector — ring v2 cell

**Status: selected — Mastang `CT 150732` (locked 2026-11-06), ordered 2026-11-14, not yet delivered.** Supersedes `HL156825` / Vats `150725`. Its radius is the **stack anchor** (`pcb-v2.md` §6.3.11, 2026-11-08): R10.50 inner + 0.12 tail → B.Cu R10.62 → bore R9.72, cavity R12.10. Its 28 mm arc is still **not reconciled** against BAT1's landing — see the deviation table below — but that no longer blocks anything: the land takes any **3 ± 1 mm** tab (below), and the ring runs battery-less from J1 5 V (`pcb-v2.md` §7) until the cell arrives.

Target ring: **US 9 nominal**. Two different circles are in play: the board's **component-clearance circle R9.72 · Ø19.44** (`R_BI − 0.90`), and the **printed shell's finger bore R8.798 · Ø17.60 · 55.3 mm**, set by its 1.02 mm wall under the MCU island's flat (chain min 9.828 − 1.02 − 0.01). The finger surface is the 8.798 one; both sit between US 9 and US 10.

**Interactive fit:** [`code/ring-viewer/index.html`](../../../../code/ring-viewer/index.html) — Plan (radial stack, cell + tail, bore) and Preview (flat board, bore clearance). `const RING` mirrors the envelope below.

---

## Fit envelope (from the layout — `pcb-v2.md` §1, §7, §11)

| parameter | limit | why |
|---|---|---|
| form | **curved**, cell inner arc radius **10.50** (case cavity **12.10**; **12.30** at t = 1.7) | the stack is **anchored on the cell**: cell inner + 0.12 tail = PCB inner, bore = PCB inner − 0.90 allowance |
| inner radius | **10.50 is the anchor**, not a window | a different cell radius moves the whole stack with it (0.1 mm of radius = 0.1 mm of bore) |
| arc length | **target 25.4 mm**; geometric ceiling **32.4 mm** outer arc at t = 1.5 | ceiling = the angle left before the cell's far end reaches the ANT1 keepout (see below) |
| width | **≤ 8 mm; 7.2 mm design envelope** (7.00 vendor nominal / 7.15 max) | flex band is 8 mm; the shell's cell channel is 7.60 clear, so the 7.15 max has 0.225 mm/side |
| thickness | **1.5 mm preferred, ≤ 1.7 mm** | 1.7 mm needs a 12.50 cavity; 2.25 mm D1 + cell set the F-side shell clearance |
| tail | **2-wire** (VBAT + GND), no NTC; **tab pitch 3.0–6.0 mm** at 1.5 mm tab width | BAT1 = 2 pads **2.0 × 2.0** at (37.742, 1.750) / (37.742, 6.250), **4.50 mm centre pitch, 2.50 mm gap**. The temperature sensor lives on the flex instead — TH1, `pcb-v2.md` §7.3.1 |
| charge current | **≥ 12 mA** at R3 = 13.3 kΩ (10.15 mA nominal, 11.2 mA corner) | the bq25101 ISET is programmable 10–250 mA, so this is a resistor choice, not a cell gate |
| discharge | **≥ 60 mA pulse** (IR peak is 56 mA), average < 0.5C | BLE TX + IR bursts; average IR is only 3.7 mA (§4) |
| voltage | 3.7 V nominal, **4.2 V** charge | bq25101 VREG is fixed at 4.2 V by the part number |
| environment | charge 0…45 °C, discharge −20…+60 °C; ≥ 300 cycles to 80 % | `pcb-v2.md` §7.1 |

---

**The selected cell has settled its radius row; one row is still open.** The radius (10.5) is now the **stack anchor** (`pcb-v2.md` §6.3.11), the arc **28 mm** against the 25.4 target / 25.8 purchasing cap is still open, and the informal **≥ 60 mA pulse** line is deferred by decision (`pcb-v2.md` §14).

## The radial stack

The stack is dimensioned from the cell outward (`pcb-v2.md` §6.3.11) — not from the finger hole inward:

```
R_cell_inner (vendor, free state)                    = 10.50 mm   <- the anchor
R_pcb_inner  = R_cell_inner + t_tail (0.12)          = 10.62 mm   B.Cu face
R_bore       = R_pcb_inner − 0.90 allowance          =  9.72 mm   component-clearance circle (shell bore 8.798)
R_FO         = R_pcb_inner + 0.260                   = 10.880 mm  F.Cu face
R_N          = R_pcb_inner + 0.260/2                 = 10.750 mm  neutral axis
R_cell_outer = R_cell_inner + 1.50 (t = 1.5)         = 12.00 mm
R_case_in    = R_cell_outer + 0.10 adhesive          = 12.10 mm   (12.30 at t = 1.7)
```

The 0.12 is the **tail build height**: the tabs sit between the cell body and the B.Cu pad, so the cell body's inner face is 0.12 mm inside the board's inner copper.

**The PCBWay 0.26 stack builds to 259 µm**, 1 µm inside the 0.260 envelope used above, so every cavity and bore clearance here is the worst case. The bend strain at 0.260 mm is **1.21 % surface / 0.75 % copper** (`pcb-v2.md` §2).

The 0.90 mm is an **allowance**, not a part: the tallest B.Cu component is U7 at 0.833 mm (U5 0.83, U1 0.50, Y1 0.50, U4 0.40), so the bore keeps 67 µm of margin over it. Sizing to the tallest part exactly would move the bore 0.07 mm and change the finger fit.

**Acceptance is now one-directional.** The old rule — *the cell must equal `R_case_in − t_cell − adhesive` within ~±0.1 mm* — existed because the shell was drawn first. With the cell as the anchor, a new cell radius simply moves the bore and the cavity together. What still has to hold is that `t_tail` matches the real tab (0.12 mm), because that is what sets the PCB's inner radius.

*(R9.72 is the clearance circle, not the printed shell bore (R8.798); F.Cu is 10.88 and the neutral axis 10.75; do not confuse them or the whole stack moves over a millimetre.)*

---

## What the landing accepts

Two **2.0 × 2.0 mm** pads on **4.50 mm centres** — x 36.742–38.742, y 0.750–2.750 and 5.250–7.250, so
**2.50 mm of exposed gap** between them (measured on the board 2026-11-14; the 22:36 re-save nudged BAT1 to
y 4.200, which is what makes the pair symmetric on the 8 mm width — the 3.3 × 3.0 / 1.5 mm-gap numbers above
were the 52 mm layout).

**The tail the vendor actually builds (confirmed 2026-11-14):** 2 tabs, **1.5 mm wide**, **1.8 ± 0.2 mm
apart edge-to-edge**, i.e. **3.3 mm centres**, **3 ± 1 mm long**, protruding **1 ± 0.5 mm** from the seal.
The sheet's `3 ± 1` is the tab *length*, not the width — the earlier reading had it the other way round.

| tab width `w` | at 4.50 pitch | what lands |
|---|---|---|
| **1.5 mm (the CT 150732 tail, at 3.3)** | **3.3 ± 0.2** | **1.15 mm of the 1.5 mm width on each pad; 0.75 mm worst at a 0.4 mm lateral offset** |
| 2.0 mm | 4.5 | 1.96 mm — the full pad |
| 3.0 mm | 3.5–5.5 | 2.00 mm, full pad, no board-edge overhang |
| 4.0 mm | 4.0–5.0 | 2.00 mm, 0.25 mm past the board edge — the last safe width |

So the real tail lands with **~1.15 mm of lateral lap per tab** at nominal and **≥ 0.75 mm** at the corners:
the tabs are 1.8 mm apart against a 2.50 mm pad gap, so each one overhangs its pad's inner edge by 0.35 mm
onto bare coverlay (harmless), and they stay 1.8 mm from the *other* pad — there is no 3.8 V-to-/BAT- short
path. Along x the pads run 36.742–38.742 and the board ends at 39.000, so the exposed tab laps **~1.1–1.5 mm**
(0.74 mm if only the `1 ± 0.5` protrusion is what reaches the pad). That is ~1.2 × 1.5 mm of joint per tab:
enough for 11 mA with the cell bonded to the shell, and the reason no respin is needed.

---

## Cell arc ceiling

The cell is not limited by the flex length — it bonds to the shell and deliberately overruns the flex end (x 46.5). What limits it is the ring angle it can sweep before running into the antenna:

```
DPM      = 180/π / R_N        = 5.3298 °/mm of board     (R_N = 10.750)
A_CELL0  = cellStartX × DPM   = 38.5 × 5.3298 = 205.20°  (BAT1 east edge)
A_MAX    = 360 − A_CELL0      = 154.80°
ceiling  = A_MAX / (180/π) × (R_CI + t)
         = 2.7039 rad × 12.000 mm  = 32.4 mm             outer arc, t = 1.5
```

At 32.4 mm the cell's far end sits exactly at 0°, i.e. the near edge of the antenna keepout (x 0–4.4). The cell sweeps up from 205.1°, so it stops where ANT1 begins and never covers it. The viewer's slider reports the live gap to the far edge. The selected CT 150732 needs **32.0 mm** outer arc, so it now **finishes 0.44 mm short** of the keepout (357.9°) — the 0.11 mm overrun went away when the outline was trimmed 39.5 → 38.93 mm on 2026-11-08.

**Purchasing cap: 25.8 mm.** The geometry now allows 32.4, but the target is 25.4 and every extra millimetre walks the cell end closer to ANT1, where RF and detuning costs rise quickly.

---

## Selected cell — Mastang `CT 150732` (R10.5, 1.5 mm)

**Status: locked 2026-11-06.** Replaces the `HL156825` / Vats `150725` first-order candidate. Source: `Mastang 150732(22mah) SPEC.pdf`, doc **CT-FM-TE-314 Rev A0** (2019-10-26), 12 pages; the drawing is marked "not to scale".

| item | value |
|---|---|
| model | **CT 150732** — Shenzhen Mastang Technology (CTANG) |
| capacity | **22 mAh** nominal, **≥18 mAh rated** (0.2C to 3.0 V) |
| voltage | 3.7 V nom / **4.2 V** max / **3.0 V** cut; ships at **3.95–4.1 V** |
| form | **28 mm inner arc** (**32 mm outer** — the datasheet's `Length MAX 32 mm`), **R10.2** on the drawing / **R10.5** per sales; **1.50 (1.55 max) × 7.00 (7.15 max)** body; tabs **1.5 mm wide**, **1.8 ± 0.2 mm** apart (3.3 centres), **3 ± 1 mm** long |
| charge | **0.2C standard (4.4 mA)**, **1C rapid (22 mA)**; CC→4.2 V then CV to ≤0.02C (0.44 mA) |
| discharge | 0.2C standard, **0.5C max = 11 mA** continuous — no pulse figure given |
| impedance | **≤ 1200 mΩ** AC 1 kHz, half-charged |
| temp | **charge 0…+45 °C** (charging below 0 °C prohibited), **discharge −20…+60 °C**; storage 1 month −10…45 °C, 6 months −10…35 °C, 20 ± 5 °C recommended |
| tail | 2 tabs, **no NTC** |
| PCM / certs | **neither in the package** — bare cell; UN 38.3 + MSDS to be supplied |
| mass / warranty | ≈ 0.5 g / 6 months |

**Against the fit envelope — three deviations, all open until the sample lands:**

| envelope row | limit | CT 150732 | status |
|---|---|---|---|
| inner radius | **10.50 — the anchor** | **10.5** (10.2 on the drawing) | **closed 2026-11-08** — the stack moved onto the cell: B.Cu R10.62, bore R9.72, F.Cu R10.89, cavity R12.10 (`pcb-v2.md` §6.3.11) |
| arc | 25.4 target / 25.8 purchasing cap | **28 mm** | **open** — inside the 32.4 mm geometric ceiling (finishes 0.44 mm short of the keepout), but 3 mm more than the board was laid out for; where the body sits against BAT1 waits on the sample |
| discharge | ≥ 60 mA pulse (informal) | **11 mA continuous**, no pulse rating | **deferred by decision** — the 56 mA burst is cap-supplied (0.28 µC, 13 mV droop) and the cell sees 0.17C; do not re-open unless a rating review is asked for |

**Already settled:** width **7.00 vendor / 7.15 max against a 7.60 shell channel** ✓ (0.225 mm/side, so an SLA print at ±0.2 still drops in) · thickness **1.55 max against a 12.10 rim** ✓ · 2-wire tail ✓ · no PCM ✓ · temperature window matches the charger and the §7.5 clamp ✓ · charge current 0.46C inside the 1C rapid rating ✓.

**Charge current — unchanged.** R3 = 13.3 kΩ (`0201WMF1332TEE`, LCSC `C423749`) gives **10.15 mA nominal / 11.2 mA corner = 0.46C**, inside the cell's 1C rapid rating and above the 0.02C CV termination the charger actually reaches, so the pack ends slightly undercharged rather than over.

**When the sample arrives, measure:** capacity (the 22 mAh is nominal, rated is ≥18) and IR at half charge — then settle the **arc placement** (the tab build height, 0.12 mm, sets the PCB's inner radius, so measure that too), which is what `pcb-v2.md` §14 and §15 row 2 are waiting on. Tab pitch landed at **3.3 mm** (1.8 gap + 1.5 width), inside BAT1's 3.0–6.0 mm window; see *What the landing accepts*.

**CAD state — 2026-11-06.** BAT1's land and 3D body are cut to this cell: 28.0 × 7.15 × 1.50 mm body plus two 1.5 × 3.0 mm tabs on 3.3 mm centres, `Library:Battery_Curved_CT150732`, and the schematic names it (`CT_150732_22mAh`, `MPN CT 150732`). The pads did not move. The radius and the arc placement are deliberately **not** re-baselined — that is the sample's job (`pcb-v2.md` §6.3.4, §14).


---

## Charge, temperature and protection

Charging is autonomous: the bq25101 terminates at 4.2 V, ISET sets the current, and **TS is now a real 10 kΩ NTC — TH1, Murata NCP03XH103F05RL, B₂₅/₅₀ 3380 K — so JEITA is live** (half current from 45 °C, ½ I_CHG + 4.06 V below 10 °C, charge off above 60 °C in the part and **at 45 °C by the §7.5 firmware clamp** — the cell is only rated to charge there). It sits in the footprint R2 used to occupy, so the change is one part, not one layout (`pcb-v2.md` §7.3.1). **The cell ships bare: no PCM, no certs in the package** (line 107), and the vendor will not supply one. The 4.2 V termination is therefore not the only protection any more: **U8 + Q2 (OVP/UVP/OCD/SCD) are drawn** and are §15 row 15's transfer, and the same cell temperature now also drives a **45 °C discharge cut** (§7.5). Requirement envelope and the space finding are in `pcb-v2.md` §7.3.

**A charger with a TS pin buys nothing here.** The bq25101's TS ball is already a complete JEITA input — internal 50 µA bias, a 10 kΩ NTC from TS to VSS, thresholds at 60 / 45 / 10 / 0 °C — and that NTC is now fitted as TH1. So a bq2512x (2.5 × 2.5 DSBGA-25, TS on C7) would add no sensor, only a 16–20 mm² charger with a buck that does not fit the 3.37 mm² landing, and it still has no under-voltage / over-current / short-circuit disconnect at the pack. Full analysis in `pcb-v2.md` §7.3.

**Deployment is Singapore indoors.** Air-conditioned interiors bottom out at ~22 °C, outdoor max ~33 °C, and self-heating at 10 mA is well under 1 mW, so the cell charges in a 22–33 °C window. That closes the cold-charge lithium-plating corner by environment rather than hardware, which is why the 3-wire/JEITA pivot is not worth a respin: a 22–33 °C window gives JEITA nothing to derate. Charging somewhere genuinely cold would void this assumption.

---

## Energy budget with a cell installed

**Continuous IR.** 40 kHz carrier, 20 % carrier duty, 500 µs bursts every 1500 µs → total effective duty **6.67 %**. Peak through R7 = 24 Ω off 3 V ≈ **56 mA**, so the average is **3.73 mA**. With ~3.0 mA system draw that is **6.73 mA**:

| cell | continuous-transmit runtime |
|---|---|
| 22 mAh (CT 150732) | **3.27 h** |

Gate: ≥ 2 h — pass by **64 %**. At 6.73 mA the cell sits at ~0.39C, well under 1C, so the 0.1C-measured capacity holds to within a few percent.

**Deep sleep** (U7 EM2 on LFRCO, U5 suspend, U6 in hardwired low-power mode, no BLE, undocked):

| sleeper | typ |
|---|---|
| U6 MTCH101 low-power @ 3.0 V | 48–54 µA |
| U5 BMI270 suspend | 3.5 µA |
| R1/R2 VBAT_SENSE divider | 1.9 µA |
| U7 BG27 EM2 + RTC | 1.8–2.3 µA |
| U1 + U4 + U3 quiescent | 0.25 µA |
| **total** | **≈ 55–62 µA** |

- **22 mAh → ≈ 355–400 h (14.8–16.7 days)** — 337–348 h once U8's 4 µA is added (`pcb-v2.md` §7.3)

**U6 owns the idle budget, not the power section.** The touch IC sits on the 3 V rail with no load switch and MTPM strapped low, so firmware cannot cut it, and the divider is hardwired. A nA-class load switch (or U6 fed from a GPIO) drops idle to ≈ 8 µA → ~110 days on 22 mAh. EM4 buys nothing while U6/U1 stay on the rail.

**IR receiver constraints (TSOP382xx).** The receiver demodulates a **40 kHz carrier**, so a plain DC pulse is suppressed as ambient light — gate Q1 at 40 kHz (TSOP38240 is the part; it also avoids the crowded 38 kHz). AGC2 rules: minimum burst 10 cycles (250 µs), gap ≥ 10 cycles, bursts ≤ 70 cycles, no continuous carrier beyond ~1.8 ms. Spectral match is ideal (SFH 4646 λpeak 950 nm / centroid 940 nm). Range: ~19 m in darkness at the low end; closer than ~4 cm the receiver is over-driven, so raise R7 or use angular offset for very short-range use.

---

## Not on this shortlist

- **The custom 8 × 1.7 × 25.4 target** (~24 mAh) — the production goal if runtime outweighs order speed.
- **Any flat cell.** Nothing in this product is straight; a flat pouch bonded to an R10 shell would be bent ~9 %, far beyond pouch limits.
- **3-wire (NTC) cells.** Would need a pad-3 respin and would leave the board's own NTC (TH1) unpopulated, for a sensor the flex already carries behind the cell's mid-span (`pcb-v2.md` §7.3.1). Redundant for a 22–33 °C deployment too.
- **Chargers with a TS pin** (bq2512x etc.) — the TS sensor is the cell's thermistor, not the charger's; the bq25101 already has the input.
- **LiFePO4.** 3.2 V nominal cannot feed a 3.0 V LDO with any dropout headroom.

---

## Ready-to-send RFQ

**Superseded 2026-11-06** — the cell is selected; this text is kept as the template for a later ask (e.g. the 8 × 1.7 × 25.4 follow-up on the same bend).

- Li-polymer, curved; 3.7 V nominal, **4.2 V** charge
- Radius **10.70 ±0.05 mm** inner (case cavity R12.30), arc **≈ 136°** (25.4 mm at R10.70)
- **1.5 (T) × 6.8 (W) × 25.4 mm (L)** as the first ask — capacity **≥ 20 mAh**; also quote **1.7 × 8 × 25.4** on the same bend for ~24 mAh
- Charge rated **≥ 12 mA** (1C at ≥ 12 mAh); discharge **≥ 60 mA pulse**, average < 0.5C
- **2-wire tail** (VBAT + GND), tail ~5 mm, **tab pitch 3.5–5.5 mm standard is fine**, **no PCM required in the tail** (the vendor does not fit one — protection is on the flex, `pcb-v2.md` §7.3)
- Charge 0…+45 °C, discharge −20…+60 °C; ≥ 300 cycles to 80 %
- UN 38.3 + MSDS required; IEC 62133 / UL 1642 preferred; drawing + datasheet
- Qty: 5–10 samples first

**Hard minimums (walk away below):** thickness ≤ 1.7 mm (shell clearance, no give) · arc ≤ 25.8 mm as a purchasing cap (the geometric ceiling is 39.4, but nothing longer is wanted) · radius within ±0.1 mm of `cavity − t_cell − adhesive` (**10.60–10.80 mm** for the 12.30 cavity) · 2-wire tail · UN 38.3 + MSDS.

**Acceptable fallbacks:** width 7 mm (→ ~18.5 mAh); any tab pitch inside 3.0–6.0 mm at 1.5 mm tab width; a 1C cell rated ≥ 12 mA.

---

## Decision checklist

- [x] Cell selected: **Mastang CT 150732**, 22 mAh, R10.5, 28 mm inner arc, 1.55 × 7.00, 2-wire, no PCM (2026-11-06)
- [ ] **Sample in hand** — measure capacity (nominal 22, rated ≥18), IR at half charge, OCV on arrival, and the **tab build height**
- [x] **Settle the radius**: 10.5 against the flex's F.Cu — **decided 2026-11-08: move the stack.** Cell inner R10.50 + 0.12 tail = B.Cu R10.62 → bore R9.72, cavity R12.10 (`pcb-v2.md` §6.3.11)
- [ ] **Settle the arc**: 28 mm body vs the 25.0 mm layout — body position against BAT1 and the housing pocket; the geometric ceiling is now 32.4 mm, so the 32 mm outer arc fits with 0.44 mm to spare
- [x] Tab pitch **measured 3.3 mm** (1.8 gap + 1.5 width) on 2026-11-14 — inside the 3.0–6.0 window; landing checked at 1.15 mm lateral lap per tab
- [ ] UN 38.3 + MSDS delivered with the sample lot
- [x] **Re-baseline** `pcb-v2.md` §1/§2, this file's envelope rows and `code/ring-viewer/index.html` for the **radius** (2026-11-08); the **arc** placement stays open until the sample

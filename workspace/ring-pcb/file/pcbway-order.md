# PCBWay FPC order — form fill sheet

## Questions to send first

| # | question | why it is still open |
|---|---|---|
| 1 | **Via-in-pad fill on overhanging lands.** **11** of the 50 in-pad vias sit in a **0.22–0.25 mm component pad** (9 × 0.10 laser: `U7` ×6 at 0.22, `U1` ×3 at 0.23; 2 × 0.30 through: `U5` at 0.25) — the via pad is ~0.04 mm wider than its land on each side. Can you still **resin-fill, cap and planarise** those to **IPC-4761 Type VII**? Which fill material, what planarisation tolerance, and is it in the panel price or a per-panel adder? | their capability page says "resin-filled vias 0.254–6.5 mm" and "via in pad", but nothing about a via pad **wider than its land** — that is where fill escapes and where solder wicks away from the joint |
| 2 | **Profile and edge tolerance.** Non-rectangular outline: 39 × 8 mm body plus a **6 × 1.5 mm tongue**, so two 6 × 3.25 mm notches with **sharp inside corners** at (39, 3.25) and (39, 4.75). The GND pour sits at **0.200 mm** from the cut line and several via holes are **0.35–0.45 mm** from it (centres ≥ 0.50 mm). Accepted as drawn, or do you want the pour pulled to 0.3 mm, and **what corner radius will the laser leave at the tongue root**? What profile tolerance do you hold on the tongue? | no published flex rule for copper-to-profile or for inside-corner radius at this geometry, and the tongue root is the one place a nick or a sharp corner can start a tear |

**Question 1 is answered — 2026-11-24** (see the answer block below). Question 2 is still open.
Everything else is in the form, in the instructions (§7) or already answered by PCBWay's published
capability tables. The email that carries them is §10.

### Answer — via-in-pad fill (question 1), 2026-11-24

> **PCBWay:** *"We will fill vias in pads with copper and capped."*

**Accepted. It meets the requirement**, and it is the answer we wanted in the two words that carry
the engineering: **copper** fill on **every** in-pad via (not a chosen subset), and a **cap**. That is
the Type VII outcome, reached through the copper-paste route instead of resin because resin fill is
not offered on flex.

Why the cap is the part that matters, measured on this board (75 vias, **50 in-pad**):

| part | land (narrow × long) | hole | via pad | overhang a side |
|---|---|---|---|---|
| `U5` pads **1, 7** | **0.25** × 0.675 | **0.30** | 0.60 | **0.175** |
| `U1` WLCSP ×3 | 0.23 × 0.23 | 0.10 | 0.30 | 0.035 |
| `U7` QFN40 ×6 | 0.22 × 0.74 | 0.10 | 0.30 | 0.040 |

At `U5` 1/7 the hole is **wider than the land**, so the barrel mouth cuts the exposed pad in two and
only a *metal* cap bridges it. Plug-only would leave cured copper paste across the middle of the
joint — conductive, but not solderable and not bridging — which is the one case that could not be
tolerated. It is covered.

Two things are deliberately **not** re-asked:

- **"plated"** — implied twice over: the finish is **1 U" ENIG**, which will not deposit on a
  dielectric cap, and the cap itself is a plating step over the cured fill. Re-asking for the word
  would reopen a settled answer for no engineering gain.
- **planarisation / dimple height** — dropped earlier as immaterial at these via sizes (0.30 mm hole,
  0.10–0.15 mm of fill). The cap only has to exist and be metal.

What is kept is the **paper trail**: one restatement sentence goes in the release note (§10a), so the
agreement sits in the order record and not in a chat.

> **Package:** [`fab/pcbway-turnkey-2026-11-22/`](fab/pcbway-turnkey-2026-11-22/), cut with KiCad
> 10.0.6 from `ring.kicad_pcb` **`604F9D2B…`** (594,876 B) and `ring.kicad_sch` **`DBD9CA4B…`**
> (399,963 B). Gates: **PCB DRC 0 / 0**, **ERC 0 / 0 / 0**, netlist vs board **174 / 174**.

> **Received 2026-11-24:** PCBWay returned the **parts** quotation for product no.
> `T-1Y10W1183037A` — **$116.37 for 5 boards, $23.27 each**, our BOM used unchanged. Analysis in
> **§6a**; the two questions above and the fab/assembly price are **still open** (§6b).

**Use this page for:** https://www.pcbway.com/orderonline.aspx → **Flexible PCBs** (and the Assembly
Service block on the same page).

The FPC form is **parameter-based — there is no file upload at quote time.** You fill the dropdowns,
get an indicative price, and PCBWay asks for gerbers/BOM/CPL when the order is confirmed (or by
email). The price is not final until they review the files.

> **Do not use the KiCad PCBWay-plugin output.** Its quote page is the rigid FR-4 flow, and its
> BOM/CPL includes the bare pads.

---

## 1. Flexible PCBs — parameter form

| field | value | note |
|---|---|---|
| PCB type | **FPC** | rigid-flex: **off** |
| Board type | **Single pieces** | 5 routed strips, no rails — and no depanelling. The panel-requirements block disappears with this choice, so there is **no X-out guarantee** and **no panel fiducials** (the board has none) |
| Different design in panel | **1** | |
| Size (single) | **Length 45 · Width 8 mm** | `Edge.Cuts` measures **45.00 × 8.00 mm** = 39.00 body + 6.00 battery tongue (1.50 mm wide) |
| Quantity (single) | **5** | prototype; ask the 20-up / full-panel price too (§6) |
| Layers | **4** | F.Cu / In1.Cu / In2.Cu / B.Cu |
| Polyimide base material | **Polyimide (PI)** | |
| FPC thickness | **0.26 mm** | PCBWay's default 4-layer; the table sums to **259 µm** (§4) |
| Min track / spacing | **≥ 0.06 mm** (the finest tier) | the design is **0.075/0.075**; the form's normal tier is 0.08, which is *coarser* than our design — so pick the 0.06 tier (§8) |
| Min hole size / Pad size | **≥ φ0.15 / 0.35 mm** | the finest tier the form offers; our laser microvia is **0.10/0.30** and is stated in the request text (§3) — see §8 |
| Solder mask (Coverlay) | **White Coverlay** | your standard film for this stack; **PIC or laminated PI both acceptable** (§7) |
| Silkscreen | **None** | the design has **no silkscreen at all** |
| Edge connector | **No** | no gold fingers |
| Stiffener | **without** | and leave the top/BOT sub-fields alone (§1b) |
| Surface finish | **Immersion gold (ENIG)** | |
| Thickness of Immersion Gold | **1U"** | |
| Finished copper | **0.5 oz Cu (18 µm)** | outer layers |
| Inner Copper | **1/3 oz Cu (12 µm)** | **do not leave 0.5 oz (18 µm) selected** — the 259 µm stack (§4) and the feed impedance assume 12 µm inner; 18 µm adds 12 µm to the total |
| E-test | **100%** | |
| 3M/Tesa tape · conductive tape · EMI film | **without** | all three |

### 1a. No panel

Selecting **Single pieces** hides the panel-requirements block (break-away rail, X-out allowance), so
nothing more to fill in here. What that costs:

- **no X-out guarantee** — if one of the 5 fails fab you are simply short. Order **10 boards, assemble
  5** to have slack (boards are cheap next to the parts);
- **no panel fiducials** — the assembly house has to hold and align the loose 8 mm strips in its own
  jig. That is their problem to solve, but if their review pushes back, the fallback is
  *Panel by Supplier* with no design change.

### 1b. Stiffener sub-fields

**Stiffener = without**, and leave the TOP / BOT / Both sub-fields empty. There is no stiffener
outline in the board, so nothing would define an area even if they were filled in.

## 2. Assembly Service block

| field | value | note |
|---|---|---|
| Service | **Turnkey** | we supply BOM + CPL, they source parts |
| Board type | **Single pieces** | matches the fab block; the strips are loose, so they go on the assembler's jig. If they insist on a panel, switch both blocks to *Panel by Supplier* — same board |
| Assembly side(s) | **Both sides** | **30 top / 18 bottom** |
| Quantity | **5** | must be ≤ board quantity |
| Contains sensitive components | **Yes** | fill the **Pay attention** box with §2b — QFN40 0.4 (`U7`), LGA-14 0.5 (`U5`), CSP-6 0.4 (`U1`), a non-washable switch (`SW1`), a silicone-lens LED (`D1`), 0201 lands, bare flex |
| Accept alternatives made in China | **Yes** | but keep the no-substitution list (§3, §7) |
| Function test | **No** | |
| Firmware loading | **No** | |

**Quantity note:** there is no panel minimum now, so **order 10 and assemble 5** — ten strips cost
little next to the parts, and it covers an X-out-free order where a single bad strip is simply short.

### 2a. Other Parameters (assembly price detail)

| field | value | basis |
|---|---|---|
| Number of Unique Parts | **39** | BOM lines (36 with an MPN + 3 value-only passives) |
| Number of SMD Parts | **48** | all placements; 30 top, 18 bottom |
| Number of BGA/QFP Parts | **3** | `U7` QFN40 0.4, `U5` LGA-14 0.5, `U1` CSP-6 0.4 |
| Number of Through-Hole Parts | **0** | none |

Counts exclude the **4 bare pads** (`J1`, `J2`, `TP2`, `BAT1`). There are **no DNP parts**.
If PCBWay objects to counting LGA/CSP as BGA/QFP, answer 1 (just `U7`); 3 is the conservative,
pricier number.

### 2b. Pay attention — paste this into the box

Once **Contains sensitive components = Yes** is picked, a required free-text box opens under it. It
is the **only** place per-part process limits reach the line: the radio button alone tells them
nothing, and the placeholder is asking for exactly this shape of answer (*MPN, instruction*).

```text
SFH 4646-TV (D1): clear silicone lens - no ultrasonic, no aqueous wash (IPA only), no mechanical stress on the lens; MSL 2.
BMI270 (U5): no ultrasonic cleaning, no resin or conformal coating over the package; MSL 1.
B3U-1100P (SW1): cannot be washed - no aqueous or plate-washer water; use no-clean paste and do not wash the board.
B3SK3RGB (D3) and Q22FA12800147 (Y1): no ultrasonic cleaning.
EFR32BG27C140F768IM40-B (U7): bake per J-STD-033 before placement if the reel's floor life is exceeded.
Solder paste: no-clean, Type 4 minimum (Type 5 preferred at 0.23 mm apertures). No wash at all.
Reflow: max 2 passes (both sides), peak 245-250 C, 260 C maximum.
J1 J2 TP2 BAT1 are bare pads: no paste, no solder, no coating, and keep flux off them and off ANT1.
```

| line | basis |
|---|---|
| `SW1` cannot be washed | Omron B3U datasheet, *Washing*: **"B3U Switches cannot be washed"** — agent plus flux and dust enters the switch |
| `U5` no ultrasonic, no coating | Bosch HSMI BST-MIS-HS001: ultrasonic cleaning and welding **"strongly not recommended"** (MEMS damage); no partial resin encapsulation (asymmetric stress) |
| `D1` silicone lens, MSL 2 | SFH 4646 datasheet: **"The package is casted with silicone. Mechanical stress at the surface of the unit should be avoided"**; MSL Level 2; no ultrasonic |
| `D3`, `Y1` no ultrasonic | LED wire bonds and crystal blanks are the two classic ultrasonic casualties; IPA is fine |
| `U7` bake | QFN40 in tape and reel — standard J-STD-033 handling; the packaged MSL is on the reel label |

**Why "no wash at all" rather than "be careful":** `SW1` is a **top-side** part, so whichever pass
carries the top side is the pass that fits it — any wash after that pass (i.e. the normal final
clean) destroys it. Omron's escape route for washable parts is sealed types (`B3W/B3S/B3SN`), not
this one. If their line refuses a no-clean/no-wash run, the fallback is to **fit `SW1` after the
wash** (one part, hand-solderable) — but no-clean paste and no wash is the default for this build
and should be quoted that way.

**Paste type matters at both ends:** the 0.23 mm `U1` apertures want fine powder (Type 4 at the
limit, Type 5 comfortable), while the 0.675 × 0.25 mm 0201 lands and the 3.85 mm `U7` exposed pad
want enough volume — a Type 5 no-clean paste at 0.08 mm stencil covers both without slumping.

If the field truncates at ~400 characters, this is the part that must survive:

```text
SW1 B3U-1100P cannot be washed: no-clean paste, no aqueous or plate-washer water.
U5 BMI270 and D1 SFH 4646: no ultrasonic cleaning; D1 has a silicone lens, IPA only.
U1 BQ25101YFPR: 0.23 mm paste, no reduction, 0.08 mm stencil.
J1 J2 TP2 BAT1: bare pads, no paste/solder/coating; keep flux off them and off ANT1.
```

## 3. Customized Services and Advanced Options — one box ticked

**Only "via filled with copper" gets ticked**, and both dropdowns stay at **None**. The rest of the
panel stays clear. The **Other Special Request** text at the end of this section carries the cap and
the overhanging lands, which the box cannot express.

| control | setting | why |
|---|---|---|
| Peelable soldermask | **None** | nothing to peel |
| Date code | **None** | not wanted |
| Half-cut / castellated holes | ☐ clear | no castellations |
| Edge plating | ☐ clear | no edge contacts — the pour stops **0.20 mm** inside the profile (Q2 at the top) |
| Impedance control | ☐ clear | no controlled-impedance nets; the 2.4 GHz feed is tuned empirically on the first article |
| **via filled with copper** | **tick it** | it *is* the process now: PCBWay fills the in-pad vias with copper paste and caps them (answer of 2026-11-24, §1). The written requirement below is what pins down the cap and the overhanging lands |
| FPC with airgap | ☐ clear | solid PI stack, no airgap |
| Single-side double access | ☐ clear | covered on both sides by design |
| Stiffener between top and bottom edge connector | ☐ clear | **no stiffener anywhere** |

### Other Special Request — paste this, verbatim

Only two things cannot be expressed by the form or read off the drill files:

```
50 of 75 vias are via-in-pad: fill with copper, cap with plated copper, IPC-4761 Type VII
(not tented, not plug-only). Worst case U5 pads 1/7: 0.25 mm land on a 0.30 mm hole.
No substitution: U7 U5 U1 U8 Q3 D3 D1 Y1 ANT1
```

**220 characters**, still one short box. Everything else the box used to carry is already elsewhere:
stack / finish / coverlay / silk / stiffener are form fields (§1), the via count and drill sizes are in
`drill/` (§5), the antenna keepout and the bare-pad list are in §7, and "panelized + carrier" is a form
field (§2).

**Why the wording flipped from resin to copper.** The original request asked for **resin** fill, which
PCBWay do not offer on flex. Their answer — *"we will fill vias in pads with copper and capped"* — is
the same **Type VII** outcome through the process that exists, so it is what the order must carry. The
old caution in this file, that the form's copper-fill tick was a *different* process, no longer
applies: it is now exactly what is being bought, so the box is ticked **and** the sentence stays in
writing. A DRC-only view of the board cannot show whether a via is capped — the assembly house has to
see it in the text.

## 4. Where 0.26 mm comes from

PCBWay's own 4-layer 0.26 mm stack, white coverlay — it builds to **259 µm**:

| layer | material | µm |
|---|---|---|
| coverlay (top, white) | PI 31 + adhesive 18 | 49 |
| copper F | RA Cu | 18 |
| polyimide core | PI | 25 |
| bondply | pure gum | 13 |
| copper In1 | RA Cu | 12 |
| polyimide core | PI | 25 |
| copper In2 | RA Cu | 12 |
| bondply | pure gum | 13 |
| polyimide core | PI | 25 |
| copper B | RA Cu | 18 |
| coverlay (bottom, white) | adhesive 18 + PI 31 | 49 |
| **total** | | **259** |

Pick **0.26 mm** in the dropdown and put "PCBWay 0.26 mm 4-layer, 259 µm, white coverlay" in the
notes. The board, the job file, the viewer and every mechanical number use **0.260 mm**; the 1 µm is
rounding.

`ring-job.gbrjob` carries the same stack, so the CAM engineer sees one buildup.

## 5. The order package — `fab/pcbway-turnkey-2026-11-22/`

**22 files**, cut from the current board with `kicad-cli`.

| file | contents |
|---|---|
| `ring-F_Cu.gtl` … `ring-B_Cu.gbl`, `ring-job.gbrjob` | 4 copper layers, mask, paste, `Edge.Cuts` (45.000 × 8.000 mm), X2 + job file — **no silk layers** |
| `drill/` | **3 Excellon sets** — `ring-PTH` (39 × 0.30, 9 × 0.15, 1 × 0.20), `ring-front-in1` (16 × 0.10), `ring-in2-back` (10 × 0.10) — plus `ring-drill-report.txt`. **No NPTH file, no In1→B drill, and no drill-map gerbers** (they are reference drawings, not layers) |
| `ring-bom.csv` | **39 lines** — `Comment, Designator, Footprint, MPN, LCSC Part #, DNP, Qty`; 48 fitted, no DNP |
| `ring-positions.csv` | CPL, **48 rows**, Top/Bottom, mm, rotation; bare pads removed (`positions-raw.csv` is the unedited export) |
| `ring-assembly-front.pdf`, `ring-assembly-back.pdf` | assembly views (F.Cu/F.Fab/F.CrtYd, and mirrored B) |
| `ring-drc.json`, `ring-stats.txt` | our DRC run (0 / 0) and the board census |
| `README.md` | the full spec and **every checksum** — §3 is only the short note |

**Every part is on the BOM — 39 lines, 48 placements, no DNP.** Eight lines carry an MPN but no
LCSC code (`U8`, `Q3`, `D3`, `L1`, `C12`, `R14`, `R15`, `R16`) and three are value-only
(`C18` 100 nF, `R11` 330 R, `R12` 2.2 k). The MPN is authoritative — PCBWay prices from it and comes
back if a line cannot be found. Only `U8` (`BQ29702DSET`) has no LCSC listing at all, and `Q3`/`D3`
have no obvious one. `L3` used to be on that list; since the 2026-11-30 correction it carries
`C162551`.

**Bare pads carry no part** and appear in neither BOM nor CPL: `J1` (pogo, both faces), `J2` (SWD),
`TP2` (reset), `BAT1` (cell, hand-soldered after forming).

## 6. Price

### 6a. BOM quotation — received 2026-11-24

`T-1Y10W1183037A-5units-ring-bom(2026-11-24).xls`, product no. **T-1Y10W1183037A**. Parts only, **5
assemblies**: **$116.37 → $23.27 per board**. 240 placements, $0.48 average.

The quote is **line-for-line the submitted BOM**: 39 lines, 48 designators, 48 pieces, no line
dropped, no line added, and **every MPN and footprint identical** to `ring-bom.csv` in the package.
Nothing on the no-substitution list (`U7 U5 U1 U8 Q3 D3 D1 Y1 ANT1`) was touched.

| what | share of parts cost |
|---|---|
| `U7` EFR32BG27 | $7.93 ea — **34 %** |
| `U5` BMI270 | $2.90 ea — 12 % |
| `SW1` B3U-1100P | $1.99 ea — 8.5 % |
| `D1` SFH 4646-TV | $1.40 ea — 6 % |
| `Q1` `U1` `U4` | $1.26 / $1.21 / $1.09 ea — 15 % together |
| the other 40 designators | the remaining 24 % |

**Substitutions** — the three value-only lines plus one reel suffix, in their "Actual Purchase Mfg
Part #" column. Compatibility is by the *footprint*, and all four are right:

| ref | asked | they will buy | check |
|---|---|---|---|
| `C18` | 100 nF 0201 | `C0603X5R1C104KT00NE` | `C0603` in this (TDK/JIS) coding is **0.6 × 0.3 mm = 0201**, X5R 16 V — correct |
| `R11` | 330 R **1 %** 0201 | `MCR006YLPJ331` | ROHM `MCR006` = 0201 ✓, but **±5 %** (E24 3-digit code) — the only spec deviation; it is the `U8` BAT-pin RC, so the tolerance shifts a filter corner by 5 % and nothing else. Accept, or ask for a 1 % part |
| `R12` | 2.2 k 1 % 0201 | `0201WMF2201TEE` | Viking `0201WMF`, 2201 = 2.2 k, **F = ±1 %** ✓ |
| `Q2` | `PMDXB600UNE` | `PMDXB600UNEZ` | same die, the full orderable name — our footprint is already called `TRANS_PMDXB600UNEZ` ✓ |

**`SW1` — the LCSC code we sent is the wrong switch (found 2026-11-30).** Our BOM line reads
`SW1 / B3U-1100P / C6748648`, but **`C6748648` is `B3U-3100P`** — LCSC's own catalogue entry calls
it *"Side Actuated … Right Angle"*, and Omron lists the 3000 series at **3.2 mm** tall against
**1.6 mm** for the 1000 series. The MPN in the same row is right, so their quote priced
`B3U-1100P` at $1.99; the risk is at purchasing, where the vendor code is what gets bought.

The land is not the problem: Omron's drawings (A162-E1-03, p. 2 top-actuated / p. 3 side-actuated)
give **the same pads and pinout for both** — 1/2 = 0.8 × 1.7 at x ±1.7 (2.6 gap, 4.2 span),
3 = 0.8 × 1.1 at y 1.65 — so the `3100P` would solder down and switch electrically. It would just
be **3.2 mm tall and actuated from the side**, under a shell that presses from above (item 4,
`pcb-v2.md`).

Corrected code: **`C2680611`** (`B3U-1100P`, no boss). **Not** `C4364316` (`B3U-1100P-B`): the `-B`
variants carry a locating boss, and this land deliberately has no boss hole. LCSC showed only
**4 pieces** of `C2680611` at the time of the check, so ask them to confirm stock for 5 boards plus
spares, or to buy `B3U-1100P` from Omron distribution.

**`L3` — the MPN we sent does not exist (found 2026-11-30).** `LQW18AN2N7C00D` is not a Murata part:
at 0603 the `LQW18AN` ranges step **2.2 → 3.3 nH** (`_10` stops at 3.9 nH, `_80` at 3.6 nH), so no
0603 `LQW18AN` is 2.7 nH. LCSC never listed it either, which is why the line had no vendor code and
the quote's **$0.081** is a price for a part that cannot be bought. Authorised replacement (owner,
2026-11-30): **`LQG18HN2N7S00D` = `C162551`** — 0603, **2.7 nH ±0.3 nH**, Q 12 typ. at 100 MHz, SRF
6 GHz, 1 A, 120 mΩ, **3 671 in stock**. Same value on the same `L_0603_1608Metric` land (0.875 × 0.95
pads at ±0.7875), so no board change. It is a multilayer part rather than the wire-wound high-Q
`LQW18AN` family — lower Q, but it is the only 2.7 nH 0603 in production. **Do not accept 2.2 or
3.3 nH** as a substitute: the shunt arm is what sets the antenna-node resonance.

**Lead time** — only three lines are on the 7–10 workday clock (`D3` RGB LED, `SW1` tactile, `U7`
MCU); every other line is blank = ex-stock. Nothing is reported unavailable or end-of-life. `U8`
(`BQ29702DSET`) has neither an LCSC code nor a lead time, so it is the one line to confirm with them.

**Two price outliers to query:** `R16` 430 R at **$0.231** against its own series neighbours `R15`
470 R $0.011 and `R14` 270 R $0.010 (same `RC0201FR-07` family, same vendor, 20× the price), and
`C1`/`C7` 22 µF at **$0.530** against `C13` 10 µF at $0.103.

**No spares are quoted** — one part per designator. With 0201 passives, a 0.4 mm WLCSP and a 0.5 mm
LGA-14, a single placement failure costs a whole board plus a second 7–10 day wait for `U7`/`U5`/`D3`.

### 6b. Still owed

This file contains **no PCB fabrication, assembly labour, stencil, test, or shipping** — it is the
parts reply only. Ask again for:

- **5 boards / 5 assembled** and **20 boards / 10 assembled**, with the one-time items (laser drill
  program, flex carrier / SMT jig) called out separately;
- the **copper-fill + cap** answer (the open PCB question at the top of this file), in writing;
- **spares**: 2–3 extra of the 0201/0402 passives and one extra each of `U7`, `U5`, `Y1`, `D3`, `SW1`;
- **`U8` sourcing** and authenticity — it is the cell's protection IC;
- written confirmation of **no-clean paste, no aqueous wash** (`SW1` cannot be washed; `U5`/`D1` are
  optical).

**No SMD-Stencil in the cart.** An assembly order includes it — PCBWay says so twice in their own help
centre: *"Assembly Service does not require an SMD-Stencil, we will provide it for free"* and *"we will
make stencil accordingly by default … the assembling cost already includes the stencil cost."* The
stencil is their tooling for the run and stays in their warehouse for the repeat order; buying one
separately only pays for a second copy. What still has to be right is the **thickness and the
apertures**, so that goes in the request note (§7). An SMD-Stencil order is for the case where *we*
print the paste — not this build.

## 7. Instructions for the enquiry box

**The two questions are at the top of this file.** These go with them:

- **Source every BOM line.** 39 lines / 48 placements, no DNP. Eight have an MPN but no LCSC code
  and three are value-only (§5) — the MPN is authoritative, so source from it. If any line cannot be
  found, **tell us before substituting**; the no-substitution list is
  `U7 U5 U1 U8 Q3 D3 D1 Y1 ANT1`.
- **Stock list** (bare pads, no part, not in the BOM or CPL): `J1`, `J2`, `TP2`, `BAT1`.
- **Antenna keepout.** Inside x 0–5.5, y 0–2.6 mm the only copper is on F.Cu and only on the antenna: `ANT1`'s pads, its 0.075 mm feed track and the feed-net stitch pours (1.8 mm², part of the feed). No copper of any other net, and **nothing at all on In1 / In2 / B.Cu**.
- **Panel fiducials** — the single board carries none by design; please add the panel set.
- **Coverlay: your call.** White PI both sides, **photoimageable or laminated** — whichever your
  0.26 mm 4-layer flow uses. It does not change the design: the board is formed **once** at R10.75 and
  potted, so dynamic bend endurance is not the scarce resource, and the windows are 2.4 / 2.0 mm pads and
  Ø1.0 on 1.27 mm pitch, so registration has room either way. The only requirement is that the windows
  clear the pads and the finish stays ENIG — the coverlay is also the electrical barrier over the `TH1`
  contact plate, so it must stay bonded there.
- **No silkscreen, no stiffener.**
- **Stencil: yours, but 0.08 mm and 1:1.** No stencil order from us — the assembly includes it, and
  both paste layers are printed (**two passes, F then B**), so it is two stencils out of your tooling.
  Please cut it **0.08 mm, laser, electropolished, 1:1 apertures with no paste reduction**. `U1` is a
  0.4 mm-pitch WLCSP whose six apertures are **0.230 mm round**: area ratio 0.72 at 0.08 mm, 0.58 at
  0.10 and 0.48 at 0.12 — a 0.12 mm default starves the balls and bridges them. The 0201/0402 lands
  are safe at any of those (0.9–1.4). Keep the stencil for our repeat order.

**Not asked, on purpose** — the form already asks for it, or PCBWay documents it: 4 layers,
0.26 mm (259 µm), 18/12 µm copper, ENIG, white coverlay, quantity, board type, 0.075/0.075 (inside
their 2/2 mil), 0.10 mm laser drill (their 4 mil), 0.075 mm annular (their 3 mil), E-test.

## 8. Capability guardrails — `0.15/0.35` vs our `0.10/0.30`

**The min-hole dropdown is a process tier, not a redraw order.** Our laser microvias are **0.30 pad /
0.10 drill / 0.100 annular**; the form defaults to **≥ φ0.15 / 0.35**. PCBWay's own FPC capability
lists **min mechanical drill 4 mil (0.10 mm)** and **2/2 mil trace/space**, so 0.10 microvia + 0.075
annular is *inside* their capability — it is the **advanced** tier, confirmed by engineer review.

What to do: pick the **smallest hole option the dropdown offers**. If 0.15/0.35 is the floor, leave
it selected and put the real numbers in the request text (§3 already does) — the gerbers define what
gets built, the tier only sets the estimate.

### If they refuse 0.10 outright

**Variant A** — drill 0.10 → 0.15, pad stays 0.30, `min_via_annular_width` 0.10 → 0.075 — is the
one to take: it is inside their tier and needs no reroute (a DRC run on this layout came out 0 / 0).
Re-run DRC after the change. **Do not** go to variant B (drill 0.15 **and** pad 0.35): 11 vias sit in
0.22–0.25 mm pads, so a 0.35 pad bulges outside them.

## 9. Open items before ordering

- [x] **Via-in-pad fill** — answered 2026-11-24: *"fill vias in pads with copper and capped"* (§1);
      restated once in the release note (§10a) so it is on the order record
- [x] **`SW1` LCSC code** — the BOM we sent carried `C6748648` = `B3U-3100P` (side-actuated, 3.2 mm)
      against the top-actuated `B3U-1100P`; same land and pinout, wrong mechanics. Corrected to
      `C2680611` in the package BOM and in `ring.kicad_sch` on 2026-11-30 (§6a); wording for the rep
      is in §10a. Confirm they buy the MPN, not the old code
- [x] **`L3` MPN** — `LQW18AN2N7C00D` is not a Murata part (no 0603 `LQW18AN` at 2.7 nH). Owner
      authorised `LQG18HN2N7S00D` / `C162551` on 2026-11-30; applied to the package BOM and
      `ring.kicad_sch` the same day (§6a). No board change — same 0603 land, same value
- [ ] **Quote** — parts quote received 2026-11-24 (§6a); still need the **PCB + assembly + one-time**
      pricing and the **20/10** variant (§6b)
- [ ] **No-clean / no-wash run** — `SW1` (B3U-1100P) **cannot be washed** (Omron), so the line has to
      run no-clean paste and skip the final aqueous clean; the per-part wording is in §2b, and if
      they refuse, `SW1` is hand-fitted after the wash instead
- [ ] **Dock power protection** — accepted as **dock-side** (`audit1.md`): the dock's pogo pins carry
      the TVS/ESD array, a series PPTC and an OVP that keeps the open-circuit voltage **≤ 5.5 V**

**Board work is closed:** DRC **0 / 0**, ERC **0 / 0 / 0**, netlist parity exact, 0.075/0.075
minimums, no 0.30 mm tracks, 0.20 mm copper-to-edge documented.

**Decided, not open:** single pieces, no panel (no panel fiducials, no X-out — order 10 to keep slack); no stiffener; no flex fiducials (panel-level, PCBWay adds them); no rail test
points — `J1` (5 V, GND, 2.4 mm, both faces), `J2` (3 V, GND, Ø1.0), `BAT1` (cell, 2.0 mm) and
`U7`'s exposed pad (GND, 3.85 mm) already give every rail a bare pad; only post-FET `5V` and
`/VBAT_SENSE` need a component pad, and every via is coverlay-tented; CTUNE trimmed on the first
article in firmware, not on the board; no tuning coupons; coverlay **type** — vendor's call (`PIC` or
laminated), but **check window registration on the first article** (`J1`/`J2` pads fully clear, no
film over the `TH1` plate).

### 9a. After delivery

**No depanelling** — boards arrive as 5 single pieces. Handle them at the edges only: a 45 × 8 × 0.26 mm
strip bends under its own weight, and the battery tongue is 1.5 mm wide. Do the forming, the cell
solder and the potting with the board supported flat.

**First-article check on the fill.** Their promise is a process statement, so verify it once, cheaply,
at 10× before any part is placed: `U5` pads **1 and 7** and the six `U7` / three `U1` narrow lands.
A plated cap reads as **smooth continuous copper at the pad surface, flush with the ENIG**; a plug-only
via shows the fill's own texture and a visible edge line, and a dimple shadows at grazing light. Anything
that looks plugged goes back before assembly, not after reflow.


## 10. Email draft to the rep

> **Kept as sent.** Question 1 was answered on 2026-11-24 as *copper* fill + cap (§1); the draft below
> still says "resin", which is how it went out. Use §10a for the wording that matches the answer.

**Subject:** 4-layer FPC quote — 45 × 8 mm, 0.26 mm, ENIG, 50 via-in-pad, no stiffener

Hi [name],

Please quote the attached package: **45 × 8 mm** (39 mm body + a 6 mm battery tongue 1.5 mm wide),
**0.26 mm** 4-layer polyimide, ENIG, no stiffener, no silkscreen, **48 placements**.

**1. Via-in-pad fill on overhanging lands — the critical one.** 50 of our 75 vias terminate inside
component pads: 26 laser 0.10 mm (16 F→In1, 10 In2→B), 39 through 0.60/0.30, nine through 0.35/0.15
and one 0.40/0.20, single lamination, no buried vias and no In1→B drill. They must be **resin-filled, capped and
planarised — IPC-4761 Type VII**, not tented. **11 of them sit in a 0.22–0.25 mm land** (`U7` QFN40
at 0.4 mm pitch, `U1` CSP, `U5` LGA), so the via pad is *wider than the pad it sits in*. Can you fill
and planarise those to Type VII anyway? Which fill material, what bump height and planarisation
tolerance, and is it included in the panel price or a per-panel adder?

**2. Profile and edge tolerance.** The outline is non-rectangular: a 39 × 8 mm body plus a **6 × 1.5 mm
battery tongue**, which leaves two 6 × 3.25 mm notches with **sharp inside corners** at (39, 3.25) and
(39, 4.75). The GND pour is at **0.200 mm** from the cut line and a few via holes are 0.35–0.45 mm from it
(centres ≥ 0.50 mm). Is that accepted as drawn, or do you want the pour pulled to 0.3 mm? **What corner
radius will the laser leave at the tongue root**, and what profile tolerance do you hold on the tongue?

**Sourcing.** Every part is on the BOM (39 lines, 48 placements, no DNP). Eight lines have an MPN but
no LCSC code and three are value-only — please source them from the MPN and **tell us before
substituting anything**; the no-substitution list is `U7 U5 U1 U8 Q3 D3 D1 Y1 ANT1`.

Also noted, not questions: **single pieces** — no panel, boards delivered as 5 routed strips, so they have
to be fixed in your assembly jig; if you would rather panelise them yourselves for placement, please say
so in the quote; **no-clean paste and no aqueous wash** (`SW1` B3U-1100P cannot be washed, and `U5`/`D1`
cannot be ultrasonically cleaned); no silkscreen; no stiffener; no copper on any layer inside
0–5.5 × 0–2.6 mm except `ANT1`'s pads and feed; no panel and no fiducials on the board.

Thanks — design data on file once the package is uploaded.
[signature]

### 10a. Release note — the one sentence that keeps it on record

Send this with the files (order comments or the same thread). It is not a new question: it is the
agreement already given, restated in operational terms, with an escape hatch only for the impossible
case.

> **Via-in-pad:** as agreed, the in-pad vias are filled with copper paste and capped, so the **1 U"
> ENIG lands on copper across the whole pad** — in particular `U5` pads **1 and 7** (0.25 mm land on a
> 0.30 mm hole) and the **11 lands at 0.22–0.25 mm** on the QFN40 / WLCSP / LGA parts. If a capped via
> at those dimensions is not achievable on the flex line, please tell us **before** the panel starts
> rather than shipping it plug-only.

> **`SW1` — buy the MPN, not the LCSC code in our file.** The `SW1` line carries `B3U-1100P` but the
> vendor code `C6748648`, which is the **side-actuated `B3U-3100P`** (3.2 mm tall). The part the board
> is built for is Omron **`B3U-1100P`**, top-actuated, 1.6 mm, **LCSC `C2680611`**. Do not use
> `C4364316` (`B3U-1100P-B`): the `-B` variants have a locating boss and our land has no boss hole.
> Both switches share the same pads and pinout, so the wrong one will solder down and even switch —
> it just cannot be pressed from above. If `C2680611` is short, buy the same MPN from Omron
> distribution and confirm before substituting.

> **`L3` — the part number on the quote does not exist.** `LQW18AN2N7C00D` is not a Murata part
> (there is no 0603 `LQW18AN` at 2.7 nH), so that line cannot be sourced as written. Please price and
> fit **Murata `LQG18HN2N7S00D`, LCSC `C162551`** — 0603, 2.7 nH ±0.3 nH, 3 671 in stock. It is a
> drop-in on the same `L_0603_1608Metric` land. **2.2 nH or 3.3 nH are not acceptable substitutes**;
> this is the antenna-node shunt and the value sets the resonance.


Subject: Revised inner_shell.step — wall check on the closed solid (min 1.02 mm)

Hello,

Thank you for the wall-thickness report on our previous upload. You were right to flag it, and the
0.37 mm reading was a real defect, not a viewer artefact. The part has been rebuilt and we would
like a fresh quote for it.

**What changed**

The first file you inspected (`C-1Y8W1183037A_inner_shell`, the 0.80 mm build) had a genuine
0.377 mm corner web where the rim met the sleeve. The rim is now carried inward to the bore, so
that joint is a plain 90° block **1.020 mm** thick and both ends of the part are **closed annuli**.

The 0.22 / 0.23 callouts were a different problem: they sit on the **cut edges** of the section in
your thickness view, at the +z rail ends, where a cut face has no material behind it. On the closed
part the thinnest material at those two ends is 1.02 mm.

**The file**

```
inner_shell.step
2,611,558 bytes, AP214 (mm)
SHA-256 5D478AFA6EF7BB664D10B8DFAA547E2D37DFA1BF5255FB860B7D373BADE52BF0
```

One closed solid, valid, Ø24.20 × 10.64 mm, 1205.2 mm³.

**Our own measurement on the closed solid** — 1.020 mm minimum, measured three ways (face-pair
distances, 720 exact radial sections, and a ray sweep on the tessellated mesh). The thinnest
features are the two rails, the rim/sleeve joint and the wall under the MCU flat, all designed at
1.02 mm to sit 0.02 mm above your 1.00 mm minimum.

**What we are asking for**

1. Please check the wall thickness on the **closed solid**, not on a section or cutaway. A section
   reports its own cut edges, which is where the earlier 0.22 / 0.23 came from.
2. The two flat end faces are **intentional closed annuli**, not a fill or mesh error. The only rim
   opening is the IR window on the −z side.
3. Build orientation: **ring axis vertical**. Lying flat puts the 8.60 mm board channel into an XY
   dimension and turns the bore into a roof.
4. Tolerance **±0.1 mm** on the bore (Ø17.60), both seats (R10.62 / R10.40), both channels
   (8.60 / 7.60) and the overall Ø24.20 × 10.64. The 1.02 mm walls are dimensioned against ±0.1; a
   ±0.2 mm print can land the thinnest one at 0.82.
5. Supports: yes, remove, and **finish the witness marks on the bore flush**. Do not ream or file
   the bore — hand-finishing it larger drops the wall under the MCU flat below 1.00 mm.
6. Surface finish: as printed, **no sanding, polishing or plating** on the bore, seat, channels,
   rail edges or the IR window.
7. Material UTR 8360 (white), quantity 5, no threads or inserts, no paint.

If your check still reports anything under 1.00 mm, please send the location (angle and z) and say
whether it was measured on the closed solid — we will rebuild rather than ask you to accept it.

Best regards,

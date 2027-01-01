"""feed_cascade.py - what the feed as a whole looks like at 2.4 GHz, and how to
read the per-section table.

The RF path is not one transmission line with one impedance; it is a short
cascade of sections, each with its own Z0 (see `results.md`):

    U7 -> B.Cu -> In2, y ~7.55, x 4.46..9.64   Z0 42.3   eps_eff 2.54
    through via (4.205, 7.302)
    F.Cu, 0.81 mm at x 4.205 + 2.42 mm diagonal  Z0 47.7   eps_eff 2.84
    L1.2

Since 2026-11-21 a solid 0.50 mm In1 ribbon runs under the whole mesh band, so
the In2 stretch is solid end to end.  `--no-ribbon` models the old condition,
where 3.58 mm of the run sat over the 0.75 mm windows of bend 1.

**How to read the table:** the "vs 50 ohm" column is a per-section margin, not
something to add.  Two 42 ohm sections do not make 84 ohm, and summing the
percentages is meaningless.  Each section's *own* contribution is

    rho = (Z0 - 50) / (Z0 + 50)
    theta = 360 * length / lambda_g          (degrees)
    |Gamma| ~= 2 rho sin(theta / 2)          (isolated section, 50 ohm system)

which is good for RANKING ("this one matters, that one does not").  The total
is the cascade of all of them -- complex, with multiple reflections -- which is
what this script computes by ABCD matrices.

    python code/rf-sim/feed_cascade.py [--no-ribbon]
"""

from __future__ import annotations

import argparse
import cmath
import json
import math
import os

HERE = os.path.dirname(os.path.abspath(__file__))
C0 = 299792458.0


def tline(z0, length_mm, eps_eff, f):
    """ABCD matrix of a lossless section at frequency f (Hz)."""
    l = max(0.0, min(float(length_mm), 100.0)) * 1e-3
    theta = 2.0 * math.pi * f * l * math.sqrt(eps_eff) / C0
    return [[cmath.cos(theta), 1j * z0 * math.sin(theta)],
            [1j * math.sin(theta) / z0, cmath.cos(theta)]]


def cascade(sections, f, z_load=50.0):
    M = [[1, 0], [0, 1]]
    for z0, length, ee in sections:
        S = tline(z0, length, ee, f)
        M = [[M[0][0] * S[0][0] + M[0][1] * S[1][0], M[0][0] * S[0][1] + M[0][1] * S[1][1]],
             [M[1][0] * S[0][0] + M[1][1] * S[1][0], M[1][0] * S[0][1] + M[1][1] * S[1][1]]]
    A, B, C, D = M[0][0], M[0][1], M[1][0], M[1][1]
    return (A * z_load + B) / (C * z_load + D)


def s11(zin, z0=50.0):
    g = abs((zin - z0) / (zin + z0))
    return -999.0 if g == 0 else 20.0 * math.log10(g)


def section_gamma(z0, length_mm, eps_eff, f):
    """Isolated-section reflection: rho, theta (deg), |Gamma|, dB."""
    rho = (z0 - 50.0) / (z0 + 50.0)
    lam_g = C0 / (f * math.sqrt(eps_eff)) * 1e3          # mm
    theta = 360.0 * length_mm / lam_g
    g = abs(2.0 * rho * math.sin(math.radians(theta / 2.0)))
    return rho, theta, g, (20.0 * math.log10(g) if g > 0 else -999.0)


def load_results():
    p = os.path.join(HERE, "results.json")
    if not os.path.exists(p):
        return {}
    d = json.load(open(p, encoding="utf-8"))
    return {r["name"]: r for r in d.get("results", [])}


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--no-ribbon", action="store_true",
                    help="model the pre-2026-11-21 condition (mesh under the run)")
    ap.add_argument("--z-in2", type=float, default=None)
    ap.add_argument("--z-fcu", type=float, default=None)
    ap.add_argument("--window", type=float, default=None, help="mesh-window Z0")
    args = ap.parse_args(argv)

    res = load_results()
    z_in2 = args.z_in2 or next((r["z0_ohm"] for n, r in res.items()
                                if n.startswith("In2 0.075 mm over In1")), 42.3)
    z_fcu = args.z_fcu or next((r["z0_ohm"] for n, r in res.items()
                                if n.startswith("F.Cu 0.075 mm over In1, coverlay")), 47.7)
    z_win = args.window or next((r["z0_ohm"] for n, r in res.items()
                                 if "mesh window" in n), 262.0)
    ee_in2, ee_fcu, ee_win = 2.54, 2.84, 2.18

    solid_run = [(z_in2, 9.77, ee_in2)]                 # U7 -> via, all over solid In1
    fcu = [(z_fcu, 3.22, ee_fcu)]                       # via -> L1.2

    def grating(z_w):
        """The old mesh crossing: 25 % over a 0.25 mm strip, 75 % over a window."""
        out, done = [], 0.0
        while done + 1.41 <= 3.58 + 1e-9:
            out += [(z_in2, 0.354, ee_in2), (z_w, 1.056, ee_win)]
            done += 1.41
        return out + [(z_in2, max(0.0, 3.58 - done), ee_in2)]

    as_built = solid_run + fcu
    without = [(z_in2, 6.19, ee_in2)] + grating(z_win) + fcu

    f = 2.44e9
    print("=== as built (In1 solid under the whole run, incl. the ribbon) ===")
    zin = cascade(as_built, f)
    print("  %d sections, %.1f mm   Zin %.1f%+.1fj   |S11| %.1f dB"
          % (len(as_built), sum(s[1] for s in as_built), zin.real, zin.imag, s11(zin)))
    print()
    print("%9s %14s %10s %10s" % ("f (GHz)", "Zin (ohm)", "|S11| dB", "VSWR"))
    for fghz in (2.400, 2.420, 2.440, 2.460, 2.480):
        zin = cascade(as_built, fghz * 1e9)
        g = abs((zin - 50) / (zin + 50))
        print("%9.3f %14s %10.1f %10.2f"
              % (fghz, "%.1f%+.1fj" % (zin.real, zin.imag), s11(zin, 50),
                 (1 + g) / (1 - g) if g < 1 else 99.0))

    zin = cascade(without, f)
    print("\n=== what-if: no ribbon (3.58 mm over the 25/75 grating) ===")
    print("  Zin %.1f%+.1fj   |S11| %.1f dB   (worst case; window %.0f ohm)"
          % (zin.real, zin.imag, s11(zin, 50), z_win))

    print("\n=== per-section ranking at 2.44 GHz (isolated-section approximation) ===")
    print("  %-34s %6s %6s %6s %7s %7s %8s"
          % ("section", "Z0", "len", "theta", "rho", "|Gamma|", "dB"))
    rows = [
        ("In2 solid run (jogs + islands)", z_in2, 6.18, ee_in2),
        ("In2 over one mesh window (if any)", z_win, 0.75, ee_win),
        ("In2 mesh band, old condition", (0.354 * z_in2 + 1.056 * z_win) / 1.41, 3.58, ee_win),
        ("F.Cu 0.075 over solid In1", z_fcu, 3.23, ee_fcu),
        ("antenna-side node line in keep-out*", 156.0, 1.20, 1.89),
    ]
    for label, z0, length, ee in rows:
        rho, theta, g, db = section_gamma(z0, length, ee, f)
        print("  %-34s %6.1f %6.2f %6.1f %7.2f %7.3f %8.1f"
              % (label, z0, length, theta, rho, g, db))
    print("\n  * inside the pi match, not part of the radio feed; listed for scale.")
    print("  These dB values RANK the sections. Do not add them: the total is the")
    print("  cascade above, because the reflections combine as phasors.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

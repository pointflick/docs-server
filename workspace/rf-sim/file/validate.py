"""validate.py - cross-check the FD solver against the Hammerstad & Jensen
microstrip model (air above, so no coverlay here).

The comparison is run on **thin copper** (2 um, 6 um), where both models are
in their validity range.  A third table shows how the two diverge at the
board's real 18 um, which is 0.47 x the substrate height: H&J's thickness
correction is known to be optimistic there, and the FD model carries the
copper cross-section explicitly.

Every solve is bounded (`--solve-timeout`); exit code 1 if any *thin* case is
off by more than `--max-error` percent.
"""

from __future__ import annotations

import argparse
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import rf_fd                                                # noqa: E402
from cases import line_section, D1, D2, PI_ER               # noqa: E402


def z_fd(W, h, t, er=PI_ER, timeout=30.0, tol=1e-6):
    sec = lambda: line_section(W, t, [(h, er)], above=[], box_x=0.9e-3,
                               box_y=0.6e-3, label="val")
    res = rf_fd.impedance("val", sec, tol=tol, time_limit=timeout)
    return res.z0, res.eps_eff


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--solve-timeout", type=float, default=30.0)
    ap.add_argument("--max-error", type=float, default=4.0, help="percent, thin copper")
    ap.add_argument("--tol", type=float, default=1e-6)
    args = ap.parse_args(argv)

    print("thin copper (both models valid) -- h = 38 um, eps_r = 3.4")
    print("%-26s %9s %12s %8s" % ("case", "FD Z0", "Hammerstad", "error"))
    worst = 0.0
    for W, t in ((50e-6, 2e-6), (75e-6, 2e-6), (100e-6, 2e-6),
                 (150e-6, 2e-6), (200e-6, 2e-6), (100e-6, 6e-6),
                 (100e-6, 25e-6)):
        z, ee = z_fd(W, D1, t, timeout=args.solve_timeout, tol=args.tol)
        zh, _ = rf_fd.hammerstad(W, D1, t, PI_ER)
        err = 100.0 * (z - zh) / zh
        print("%-26s %9.2f %12.2f %+7.2f%%" % (
            "W %.0f um / t %.0f um" % (W * 1e6, t * 1e6), z, zh, err))
        if t <= 6e-6:
            worst = max(worst, abs(err))

    print("\nreal board copper (H&J outside its comfortable range)")
    print("%-26s %9s %12s %8s" % ("case", "FD Z0", "Hammerstad", "delta"))
    for W, h, t in ((75e-6, D1, 18e-6), (100e-6, D1, 18e-6),
                    (75e-6, D2, 12e-6), (100e-6, D2, 12e-6)):
        z, ee = z_fd(W, h, t, timeout=args.solve_timeout, tol=args.tol)
        zh, _ = rf_fd.hammerstad(W, h, t, PI_ER)
        print("%-26s %9.2f %12.2f %+7.2f%%" % (
            "W %.0f / h %.0f / t %.0f um" % (W * 1e6, h * 1e6, t * 1e6), z, zh,
            100.0 * (z - zh) / zh))

    print("\nthin-copper worst deviation %.2f %% -> %s"
          % (worst, "PASS" if worst <= args.max_error else "FAIL"))
    return 0 if worst <= args.max_error else 1


if __name__ == "__main__":
    raise SystemExit(main())

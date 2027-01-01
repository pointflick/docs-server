"""run_impedance.py - estimate the ring board's 2.4 GHz feed-line impedances.

Every case is solved in its own process with a hard timeout, so this script
cannot hang: if a case misbehaves it is killed, logged as an error and the
run continues.  There is also an overall budget (`--budget`), after which the
remaining cases are skipped and marked as such.

    python code/rf-sim/run_impedance.py                 # full run
    python code/rf-sim/run_impedance.py --quick         # coarse grid, ~4x faster
    python code/rf-sim/run_impedance.py --only "In2"    # substring filter
    python code/rf-sim/run_impedance.py --timeout 60 --solve-timeout 25

Outputs `results.json` and `results.md` next to this file.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import rf_fd                                             # noqa: E402
from cases import CASES, compute_case                    # noqa: E402


def fmt(v, nd=1):
    return "-" if v is None else ("%%.%df" % nd) % v


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--timeout", type=float, default=150.0,
                    help="hard per-case limit in seconds (default 150)")
    ap.add_argument("--solve-timeout", type=float, default=60.0,
                    help="per-solve (dielectric / air) deadline, seconds (default 60)")
    ap.add_argument("--tol", type=float, default=1e-6, help="residual target")
    ap.add_argument("--max-iter", type=int, default=120_000, help="iteration cap")
    ap.add_argument("--budget", type=float, default=1800.0,
                    help="overall wall-clock budget in seconds (default 1800)")
    ap.add_argument("--only", default=None, help="run only cases whose name contains this")
    ap.add_argument("--quick", action="store_true", help="coarse grid (4x fewer nodes)")
    ap.add_argument("--json", default=os.path.join(HERE, "results.json"))
    ap.add_argument("--md", default=os.path.join(HERE, "results.md"))
    ap.add_argument("--verbose", action="store_true")
    args = ap.parse_args(argv)

    names = [n for n in CASES if not args.only or args.only.lower() in n.lower()]
    if not names:
        print("no case matches %r" % args.only)
        return 2

    t_start = time.monotonic()
    rows, errors, skipped = [], [], []

    for name in names:
        if time.monotonic() - t_start > args.budget:
            skipped.append(name)
            print("SKIP  %-58s (budget exhausted)" % name)
            continue
        kind = CASES[name]["kind"]
        t0 = time.monotonic()
        try:
            row = rf_fd.run_case(compute_case, timeout=args.timeout,
                                 name=name, kind=kind,
                                 solve_timeout=args.solve_timeout,
                                 tol=args.tol, max_iter=args.max_iter,
                                 quick=args.quick, verbose=args.verbose)
            rows.append(row)
            print("%-58s Z0 %6.1f ohm  eps_eff %.3f  %5.1f s%s"
                  % (name, row["z0_ohm"], row["eps_eff"], time.monotonic() - t0,
                     "" if row["converged"] else "  [not converged]"))
        except Exception as exc:                          # noqa: BLE001
            errors.append({"name": name, "error": "%s: %s" % (type(exc).__name__, exc)})
            print("%-58s FAILED after %4.1f s: %s"
                  % (name, time.monotonic() - t0, exc))

    elapsed = time.monotonic() - t_start
    payload = {
        "generated": time.strftime("%Y-%m-%d %H:%M:%S"),
        "stack": {"eps_r": 3.4, "F.Cu": "18 um", "In1.Cu": "12 um", "In2.Cu": "12 um",
                  "B.Cu": "18 um", "F.Cu->In1": "38 um", "In1->In2": "25 um",
                  "In2->B.Cu": "38 um", "total": "0.260 mm"},
        "settings": {"tol": args.tol, "max_iter": args.max_iter,
                     "case_timeout_s": args.timeout, "solve_timeout_s": args.solve_timeout,
                     "quick": args.quick, "elapsed_s": round(elapsed, 1)},
        "results": rows,
        "errors": errors,
        "skipped": skipped,
    }
    with open(args.json, "w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2)

    with open(args.md, "w", encoding="utf-8") as fh:
        fh.write("# Feed-line impedance - solver output\n\n")
        fh.write("Generated %s by `run_impedance.py` (tol %g, cap %d it, "
                 "case timeout %.0f s, elapsed %.1f s).\n\n"
                 % (payload["generated"], args.tol, args.max_iter, args.timeout, elapsed))
        fh.write("| case | Z0 (ohm) | eps_eff | iters | converged | s |\n")
        fh.write("|---|---|---|---|---|---|\n")
        for r in rows:
            fh.write("| %s | %.1f | %.3f | %s+%s | %s | %.1f |\n" % (
                r["name"], r["z0_ohm"], r["eps_eff"], r["iters_diel"], r["iters_air"],
                "yes" if r["converged"] else "**no**", r["seconds"]))
        if errors:
            fh.write("\n## Errors\n\n")
            for e in errors:
                fh.write("- `%s`: %s\n" % (e["name"], e["error"]))
        if skipped:
            fh.write("\n## Skipped (budget)\n\n")
            for s in skipped:
                fh.write("- %s\n" % s)

    print("\n%d case(s) ok, %d failed, %d skipped in %.1f s -> %s"
          % (len(rows), len(errors), len(skipped), elapsed, args.json))
    return 0 if not errors else 1


if __name__ == "__main__":
    raise SystemExit(main())

# rf-sim — 2.4 GHz feed-line impedance for the ring board

A small, dependency-light **2-D quasi-static field solver** that answers one
question for `ring.kicad_pcb`:

> is the 2.4 GHz path from the EFR32 to the Johanson `2450AT18A100` close to
> **50 Ω**, and where is it not?

It is also the home of the matching-network check (`run_match.py`), which uses
the antenna's measured S-parameter to see what the on-board π network does.

Everything is bounded in time — see [Timeouts](#timeouts). No case can hang.

---

## What is here

| file | what it does |
|---|---|
| `rf_fd.py` | the solver: FD Laplace on a cross-section, energy method → `C'`, `Z0`, `eps_eff`. Also `hammerstad()` (closed-form cross-check) and `run_case()` (process isolation). |
| `cases.py` | the ring board's cross-sections (stack-up, coverlay, keep-out, mesh window, CPWG options) and the case registry. |
| `run_impedance.py` | runs every case in its own process, prints a table, writes `results.json` + `results.md`. |
| `feed_cascade.py` | turns those per-section Z0 into an input reflection (ABCD cascade) so "is it 42 or 47 Ω?" becomes a number. |
| `validate.py` | cross-checks the solver against Hammerstad & Jensen on thin copper. Exit code 1 if it drifts more than `--max-error`. |

Next step (not written yet): a matching-network check that de-embeds the Johanson
`s1p` (already in `data/`, measured *with* the EVB's 1.0 pF / 3.9 nH / 2.7 nH) and
shows what the same π values do on this board's ground plane.

## Method

For each cross-section the solver solves

```
div( eps_r(x,y) grad V ) = 0        V = 1 V on the trace, 0 V on ground
```

with a node-based finite-volume stencil (face permittivity = mean of the two
adjacent cells), red-black SOR, and returns

```
C'      = 2 W_e / V^2          W_e = 1/2 eps0 * sum_cells eps_r (Ex^2+Ey^2) dx dy
Z0      = 1 / ( c0 sqrt( C_air' * C_diel' ) )
eps_eff = C_diel' / C_air'
```

This is the standard quasi-static TEM treatment: exact in the TEM limit and
good to a few percent at 2.4 GHz on a 0.26 mm stack.

Two details that are easy to get wrong and are handled explicitly:

* **half cross-section.** The line is symmetric, so only `x >= 0` is meshed with
  a Neumann plane on the axis. A half-domain carries **half** the energy and
  half the charge, so `Section.symmetry = 2.0` doubles `C'`. Forget it and `Z0`
  comes out 2x high.
* **the trace must include its own bottom row.** The geometry is defined in
  metres and the grid is built by accumulation, so equality tests on `y` are
  done with a 1 pm tolerance; a missing row turns the trace into a floating
  strip and `C'` collapses.

## Stack and assumptions

From `ring.kicad_pcb` → `(setup (stackup ...))`:

```
F.Mask (coverlay) 49 um | F.Cu 18 um | d1 PI 38 um | In1.Cu 12 um
d2 PI 25 um | In2.Cu 12 um | d3 PI 38 um | B.Cu 18 um | B.Mask 49 um   = 0.260 mm
```

* `eps_r = 3.4` for the PI (from the stack-up). The **coverlay** is taken as the
  same PI at `eps_r = 3.4` — the stack-up only gives its thickness (49 um).
* Where inner-layer copper is etched away the space is filled with PI, so inside
  the antenna keep-out the F.Cu trace sits on **125 um of PI + the 49 um back
  coverlay** with air beyond.
* The In1 mesh in the bend bands is modelled as a **0.75 mm slot** under the
  line (worst case: the trace sits over one window). The real answer beats
  between that and the solid-plane value, depending on the lattice phase.
* No copper is assumed on `In2`/`B.Cu` under the RF run — correct today.

## Timeouts

Four independent guards, so a wrong parameter or a deadlock cannot wedge a run:

1. **residual target** `tol` (default `1e-5`) — normal exit;
2. **iteration cap** `max_iter` (default 120 000) — hard stop;
3. **wall-clock deadline per solve** `time_limit` (default 60 s, checked every
   100 iterations) — raises `rf_fd.SolverTimeout`;
4. **process isolation** — `rf_fd.run_case()` runs each case in its own spawned
   process and kills it if it overruns (`poll(timeout)` → `terminate()` →
   `kill()`).

`run_impedance.py` additionally takes `--timeout` (per case), `--budget`
(whole run); anything over budget is skipped and reported, not retried forever.
`validate.py` uses the same per-solve deadline.

Quick smoke test that exercises all of it:

```powershell
cd code\rf-sim
python run_impedance.py --quick --only "0.100" --timeout 60 --solve-timeout 25
```

## Run

```powershell
cd code\rf-sim
python validate.py                 # solver vs closed form (should PASS)
python run_impedance.py            # full sweep -> results.json / results.md
python run_impedance.py --quick    # coarse grid, for a fast look
```

`run_impedance.py` exits non-zero if any case failed (timeout, non-convergence,
exception); the failure text lands in `results.json` → `errors`.

## Validation

`validate.py`, thin copper (2 um and 6 um) where the Hammerstad & Jensen
thickness correction is still in range, `h = 38 um`, `eps_r = 3.4`:

| width | FD Z0 | Hammerstad | error |
|---|---|---|---|
| 50 um | 68.47 | 66.88 | +2.37 % |
| 75 um | 55.00 | 53.52 | +2.77 % |
| 100 um | 44.99 | 44.85 | +0.32 % |
| 150 um | 34.48 | 34.09 | +1.16 % |
| 200 um | 27.62 | 27.60 | +0.08 % |
| 100 um / 6 um Cu | 44.10 | 43.07 | +2.39 % |

Worst deviation 2.8 % → PASS. The agreement degrades only at the board's real
18 um copper (`t/h = 0.47`), where H&J's thickness correction is out of its
comfortable range: FD 50.9 Ω vs H&J 47.0 Ω. The FD carries the copper
cross-section explicitly, so the FD value is the one quoted, with a ±5 %
uncertainty on the thick-copper cases.

## Reading the results

`results.md` is regenerated by every run; `results.json` keeps the per-case
iteration counts and residuals so a suspect number can be audited (a
`converged: false` row is a warning, not a result).

## Limits

* 2-D and quasi-static: no radiation, no dispersion, no pad/step discontinuities
  along the line. Good for `Z0`, not for a full S11.
* The keep-out case is a *free-standing strip*: its impedance depends on how far
  the nearest copper really is, so it is reported as a bound (the box walls are
  at 1.6 mm).
* For a full-wave answer (antenna efficiency, pattern, the ring housing) you
  need a 3-D solver — openEMS or CST — with the housing included. This tool is
  the cheap, repeatable check that runs in seconds and catches the mistakes that
  matter (wrong layer, wrong reference, mesh under the line, keep-out too big).

"""rf_fd - 2-D quasi-static Laplace solver for PCB transmission-line cross-sections.

Solves

    div( eps_r(x, y) grad V ) = 0

on the cross-section of a printed line and returns

    C'      = 2 W_e / V^2                      (energy method, per metre of line)
    Z0      = 1 / (c0 sqrt(C_air' * C_diel'))
    eps_eff = C_diel' / C_air'

which is the standard quasi-static (TEM) treatment: exact in the TEM limit and
good to a few percent for microstrip / CPW at 2.4 GHz on thin dielectric.

**No solve can run forever.**  Three independent bounds apply:

  * residual target (`tol`),
  * iteration cap (`max_iter`),
  * wall-clock deadline (`time_limit`) checked every 100 iterations.

Whichever is hit first the solve returns (converged) or raises `SolverTimeout`.
`run_case()` additionally runs each case in its own process and kills it on
overrun, so a bug or a hung import cannot take the caller with it.

No KiCad dependency: geometry is passed in explicitly.
"""

from __future__ import annotations

import math
import multiprocessing as mp
import time
from dataclasses import dataclass, field

import numpy as np

C0 = 299792458.0
EPS0 = 8.8541878128e-12

DEFAULT_TOL = 1e-5            # residual target (V), trace driven at 1 V
DEFAULT_MAX_ITER = 120_000    # hard iteration cap
DEFAULT_TIME_LIMIT = 60.0     # seconds per solve (dielectric and air each)
MAX_NODES = 4_000_000         # refuse to allocate more than this


class SolverTimeout(RuntimeError):
    """A solve exceeded its iteration cap or wall-clock deadline."""


# --------------------------------------------------------------------------
# cross-section
# --------------------------------------------------------------------------

@dataclass
class Section:
    """Node grid + material/fixed-potential callables.

    ``eps_fn(Xc, Yc)`` takes **cell-centre** meshes and returns relative
    permittivity per cell.  ``vfix_fn(Xn, Yn)`` takes **node** meshes and
    returns volts (or NaN for a free node).
    """

    x0: float
    x1: float
    y0: float
    y1: float
    dx: float
    dy: float
    eps_fn: object
    vfix_fn: object
    label: str = ""
    symmetry: float = 1.0
    """2.0 when only half of a symmetric cross-section is modelled.

    The half-domain carries half the field energy and half the conductor
    charge, so the per-metre capacitance must be doubled -- forgetting this
    halves C and doubles Z0.
    """

    def __post_init__(self):
        self.nx = int(round((self.x1 - self.x0) / self.dx)) + 1
        self.ny = int(round((self.y1 - self.y0) / self.dy)) + 1
        nodes = self.nx * self.ny
        if nodes > MAX_NODES:
            raise ValueError("%s: %d nodes exceeds the %d cap"
                             % (self.label or "section", nodes, MAX_NODES))
        self.x = self.x0 + np.arange(self.nx) * self.dx
        self.y = self.y0 + np.arange(self.ny) * self.dy
        Xn, Yn = np.meshgrid(self.x, self.y)

        xc = self.x[:-1] + self.dx / 2
        yc = self.y[:-1] + self.dy / 2
        Xc, Yc = np.meshgrid(xc, yc)
        self.eps_cell = np.asarray(self.eps_fn(Xc, Yc), dtype=float)
        self.vfix = np.asarray(self.vfix_fn(Xn, Yn), dtype=float)
        self.fixed_mask = ~np.isnan(self.vfix)

    # -- face permittivities (mean of the two adjacent cells) ---------------
    def faces(self):
        """eps on x-faces (vertical) and y-faces (horizontal)."""
        ec = self.eps_cell
        ex = np.empty((self.ny, self.nx - 1))       # x-face between node i, i+1
        ey = np.empty((self.ny - 1, self.nx))       # y-face between node j, j+1
        ex[1:-1, :] = 0.5 * (ec[:-1, :] + ec[1:, :])
        ex[0, :] = ec[0, :]
        ex[-1, :] = ec[-1, :]
        ey[:, 1:-1] = 0.5 * (ec[:, :-1] + ec[:, 1:])
        ey[:, 0] = ec[:, 0]
        ey[:, -1] = ec[:, -1]
        return ex, ey


def solve(sec: Section, tol: float = DEFAULT_TOL,
          max_iter: int = DEFAULT_MAX_ITER,
          time_limit: float = DEFAULT_TIME_LIMIT,
          omega: float | None = None,
          verbose: bool = False):
    """SOR solve; bounded by tol, max_iter and time_limit."""
    ex, ey = sec.faces()
    ny, nx = sec.ny, sec.nx
    V = np.zeros((ny, nx))
    V[sec.fixed_mask] = sec.vfix[sec.fixed_mask]

    free = ~sec.fixed_mask
    # stencil coefficients for the 4 neighbours of each node
    axp = np.zeros_like(V); axm = np.zeros_like(V)
    ayp = np.zeros_like(V); aym = np.zeros_like(V)
    axp[:, :-1] = ex          # neighbour i+1
    axm[:, 1:] = ex           # neighbour i-1
    ayp[:-1, :] = ey          # neighbour j+1
    aym[1:, :] = ey           # neighbour j-1
    denom = axp + axm + ayp + aym
    denom_safe = np.where(denom == 0, 1.0, denom)

    jj, ii = np.indices(V.shape)
    red = free & (((jj + ii) % 2) == 0)
    black = free & (((jj + ii) % 2) == 1)

    if omega is None:
        n = max(nx, ny)
        omega = 2.0 / (1.0 + math.sin(math.pi / n)) if n > 2 else 1.5
        omega = min(omega, 1.99)

    buf = np.empty_like(V)

    def stencil(V, out):
        """out = sum(coeff * neighbour), slice-based: no np.roll, no allocation."""
        out[:, :] = 0.0
        out[:, :-1] += axp[:, :-1] * V[:, 1:]      # neighbour i+1
        out[:, 1:] += axm[:, 1:] * V[:, :-1]       # neighbour i-1
        out[:-1, :] += ayp[:-1, :] * V[1:, :]      # neighbour j+1
        out[1:, :] += aym[1:, :] * V[:-1, :]       # neighbour j-1
        return out

    t0 = time.monotonic()
    deadline = t0 + time_limit
    res = float("inf")
    it = 0
    for it in range(1, max_iter + 1):
        stencil(V, buf)
        V[red] = (1.0 - omega) * V[red] + omega * (buf / denom_safe)[red]
        stencil(V, buf)
        V[black] = (1.0 - omega) * V[black] + omega * (buf / denom_safe)[black]

        if it % 100 == 0:
            stencil(V, buf)
            res = float(np.abs(buf - denom * V)[free].max()) if free.any() else 0.0
            if verbose and it % 2000 == 0:
                print("      it %7d  res %.2e  %.1f s" % (it, res, time.monotonic() - t0))
            if res < tol:
                break
            if time.monotonic() > deadline:
                raise SolverTimeout("%s: %.0f s deadline at iteration %d (res %.2e)"
                                    % (sec.label, time_limit, it, res))

    info = {"iterations": it, "residual": res, "converged": res < tol,
            "omega": omega, "seconds": time.monotonic() - t0}
    return V, info


def capacitance(sec: Section, V: np.ndarray) -> float:
    """C' (F/m) from the field energy of the discrete solution (V_trace = 1 V).

    The energy integral is taken **per cell** (density x cell area):

        W = 1/2 eps0 * sum_cells eps_r * (Ex^2 + Ey^2) * dx * dy      [J/m]

    Ex/Ey are averaged from the two faces of the cell.  Do not sum face
    fluxes weighted by the face length -- that over-counts by (width/dx).
    """
    # cell-centred fields: cell (j, i) has corners (j,i) (j,i+1) (j+1,i) (j+1,i+1)
    ex_c = 0.5 * ((V[:, 1:] - V[:, :-1])[:-1, :] + (V[1:, 1:] - V[1:, :-1])) / sec.dx
    ey_c = 0.5 * ((V[1:, :] - V[:-1, :])[:, :-1] + (V[1:, 1:] - V[:-1, 1:])) / sec.dy
    energy = 0.5 * EPS0 * np.sum(sec.eps_cell * (ex_c ** 2 + ey_c ** 2)) \
        * sec.dx * sec.dy
    return sec.symmetry * 2.0 * energy        # C = 2W / V^2 with V = 1


@dataclass
class Result:
    name: str
    z0: float
    eps_eff: float
    c_diel: float
    c_air: float
    info_diel: dict = field(default_factory=dict)
    info_air: dict = field(default_factory=dict)
    seconds: float = 0.0

    def as_dict(self):
        return {
            "name": self.name,
            "z0_ohm": round(self.z0, 2),
            "eps_eff": round(self.eps_eff, 4),
            "c_diel_pF_per_m": round(self.c_diel * 1e12, 3),
            "c_air_pF_per_m": round(self.c_air * 1e12, 3),
            "iters_diel": self.info_diel.get("iterations"),
            "iters_air": self.info_air.get("iterations"),
            "residual_diel": self.info_diel.get("residual"),
            "residual_air": self.info_air.get("residual"),
            "converged": bool(self.info_diel.get("converged")
                              and self.info_air.get("converged")),
            "seconds": round(self.seconds, 2),
        }


def impedance(name: str, make_section, tol: float = DEFAULT_TOL,
              max_iter: int = DEFAULT_MAX_ITER,
              time_limit: float = DEFAULT_TIME_LIMIT,
              verbose: bool = False) -> Result:
    t0 = time.monotonic()
    sec = make_section()
    V, info = solve(sec, tol=tol, max_iter=max_iter,
                    time_limit=time_limit, verbose=verbose)
    c_d = capacitance(sec, V)

    air = make_section()
    air.eps_cell = np.ones_like(air.eps_cell)
    V2, info2 = solve(air, tol=tol, max_iter=max_iter,
                      time_limit=time_limit, verbose=verbose)
    c_a = capacitance(air, V2)

    z0 = 1.0 / (C0 * math.sqrt(c_d * c_a))
    return Result(name=name, z0=z0, eps_eff=c_d / c_a, c_diel=c_d, c_air=c_a,
                  info_diel=info, info_air=info2,
                  seconds=time.monotonic() - t0)


# --------------------------------------------------------------------------
# process isolation
# --------------------------------------------------------------------------

def _worker(conn, fn, kwargs):
    try:
        conn.send(("ok", fn(**kwargs)))
    except BaseException as exc:                    # noqa: BLE001
        conn.send(("error", "%s: %s" % (type(exc).__name__, exc)))
    finally:
        conn.close()


def run_case(fn, timeout: float = 120.0, **kwargs):
    """Run fn(**kwargs) in its own process and kill it after `timeout` s."""
    ctx = mp.get_context("spawn")
    parent, child = ctx.Pipe(duplex=False)
    proc = ctx.Process(target=_worker, args=(child, fn, kwargs), daemon=True)
    proc.start()
    child.close()
    try:
        if not parent.poll(timeout):
            raise SolverTimeout("case %r exceeded %.0f s - killed"
                                % (kwargs.get("name", fn.__name__), timeout))
        status, payload = parent.recv()
    finally:
        proc.join(timeout=5.0)
        if proc.is_alive():
            proc.terminate()
            proc.join(timeout=5.0)
        if proc.is_alive():
            proc.kill()
            proc.join()
        parent.close()
    if status != "ok":
        raise RuntimeError(payload)
    return payload


# --------------------------------------------------------------------------
# closed-form cross-check (Hammerstad & Jensen, microstrip)
# --------------------------------------------------------------------------

def hammerstad(W: float, h: float, t: float, er: float):
    """Z0 and eps_eff of a microstrip (air above), thickness-corrected.

    Hammerstad & Jensen 1999. Reference only: it assumes air above the trace,
    so it is used here on *thin* copper where both models are in range.
    """
    u0 = W / h
    du = (t / (math.pi * h)) * math.log(1 + 4 * math.e / (
        (t / h) ** 2 * (1 / math.tanh(math.sqrt(6.517 * u0))) ** 2
        + 1 / (math.pi * (u0 + 1.1) ** 2)))
    u = u0 + du
    fu = 6 + (2 * math.pi - 6) * math.exp(-((30.666 / u) ** 0.7528))
    Z01 = 60 * math.log(fu / u + math.sqrt(1 + (2 / u) ** 2))
    a = 1 + (1 / 49) * math.log((u ** 4 + (u / 52) ** 2) / (u ** 4 + 0.432)) \
        + (1 / 18.7) * math.log(1 + (u / 18.1) ** 3)
    b = 0.564 * ((er - 0.9) / (er + 3)) ** 0.053
    eeff = (er + 1) / 2 + (er - 1) / 2 * (1 + 10 / u) ** (-a * b)
    return Z01 / math.sqrt(eeff), eeff

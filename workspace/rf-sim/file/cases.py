"""Cross-section builders for the ring board, and the case registry.

Stack, straight from `ring.kicad_pcb` -> `(setup (stackup ...))`:

    F.Mask (coverlay) 49 um | F.Cu 18 um | d1: PI 38 um | In1.Cu 12 um
    | d2: PI 25 um | In2.Cu 12 um | d3: PI 38 um | B.Cu 18 um
    | B.Mask (coverlay) 49 um                          = 0.260 mm

`eps_r = 3.4` for the PI (from the stackup); the coverlay is taken as the same
PI at 3.4 (the stackup only gives its thickness, 49 um).  Where copper is
etched away on an inner layer the space is filled with PI, so the dielectric
under the F.Cu trace in the antenna keep-out is d1+In1+d2+In2+d3 = 125 um of
PI plus the 49 um back coverlay.

Every builder returns an `rf_fd.Section`; the registry at the bottom maps a
readable name to its parameters.
"""

from __future__ import annotations

import numpy as np

from rf_fd import Section, impedance

PI_ER = 3.4
CU_OUTER = 18e-6
CU_INNER = 12e-6
D1 = 38e-6          # F.Cu -> In1
D2 = 25e-6          # In1 -> In2
D3 = 38e-6          # In2 -> B.Cu
COVER = 49e-6       # F.Mask / B.Mask = coverlay
FLEX_T = 0.260e-3

DX = 2.0e-6
DY = 2.0e-6


def _profile(layers):
    """[(thickness, eps_r), ...] -> list of (y_top, eps_r) cumulative."""
    out, y = [], 0.0
    for thick, er in layers:
        y += thick
        out.append((y, er))
    return out, y


def _eps_from_profile(profile, Yc, above_profile, y_trace_top):
    """Piecewise eps for the region below the trace (0..y_trace_top) and above."""
    eps = np.ones_like(Yc)
    y0 = 0.0
    for ytop, er in profile:
        eps[(Yc >= y0) & (Yc < ytop)] = er
        y0 = ytop
    y0 = y_trace_top
    for ytop, er in above_profile:
        eps[(Yc >= y0) & (Yc < ytop)] = er
        y0 = ytop
    return eps


def line_section(W, t, below, above=(), ground=True, slot=None,
                 cpwg_gap=None, box_x=0.9e-3, box_y=0.60e-3,
                 dx=DX, dy=DY, label="", top_lid=True):
    """A single trace over an optional ground plane, with a layered dielectric.

    below:  [(thickness, eps_r)] dielectric stack between the ground plane
            (y = 0) and the bottom of the copper.
    above:  dielectric on top of the copper (coverlay), then air.
    slot:   width of a gap in the ground plane centred under the trace.
    cpwg_gap: if given, add coplanar ground on the trace layer at that gap.
    """
    prof, y_bot = _profile(below)
    y_top = y_bot + t
    above_prof, _ = _profile(above)
    above_prof = [(y_top + yy, er) for yy, er in above_prof]

    def eps_fn(Xc, Yc):
        return _eps_from_profile(prof, Yc, above_prof, y_top)

    def vfix_fn(Xn, Yn):
        v = np.full(Xn.shape, np.nan)
        layer = (Yn >= y_bot - 1e-12) & (Yn <= y_top + 1e-12)
        v[layer & (Xn <= W / 2 + 1e-12)] = 1.0
        if ground:
            g = Yn <= 0
            if slot:
                g = g & (Xn >= slot / 2)
            v[g] = 0.0
        if cpwg_gap is not None:
            v[layer & (Xn >= W / 2 + cpwg_gap)] = 0.0
        if top_lid:
            v[Yn >= box_y - 1e-12] = 0.0
        return v

    # half cross-section: x = 0 is the plane of symmetry (Neumann, i.e. free),
    # which is exact for these line geometries and halves the work.
    return Section(0.0, box_x / 2, 0.0, box_y, dx, dy,
                   eps_fn, vfix_fn, label=label, symmetry=2.0)


def strip_section(W, t, slab, above=COVER, er=PI_ER, box=1.6e-3,
                  dx=5e-6, dy=5e-6, label=""):
    """Trace on a free-standing dielectric slab (no reference plane anywhere).

    Models the last ~1.5 mm of the feed inside the antenna keep-out, where
    In1/In2/B.Cu are all removed.  The box walls (1.6 mm away) are the nearest
    copper, so the result is an upper bound: the real return path is further.
    """
    mid = box / 2
    y_bot = mid
    y_top = mid + t

    def eps_fn(Xc, Yc):
        eps = np.ones_like(Yc)
        eps[(Yc >= mid - slab) & (Yc < mid)] = er
        eps[(Yc >= y_top) & (Yc < y_top + above)] = er
        return eps

    def vfix_fn(Xn, Yn):
        v = np.full(Xn.shape, np.nan)
        v[(Xn <= W / 2 + 1e-12) & (Yn >= y_bot - 1e-12)
          & (Yn <= y_top + 1e-12)] = 1.0
        v[(Yn <= 0) | (Yn >= box) | (Xn >= box / 2 - 1e-12)] = 0.0
        return v

    return Section(0.0, box / 2, 0.0, box, dx, dy, eps_fn, vfix_fn,
                   label=label, symmetry=2.0)


# --------------------------------------------------------------------------
# the ring's cases
# --------------------------------------------------------------------------

CASES = {
    # ---- F.Cu feed over In1: what the board has -------------------------
    "F.Cu 0.075 mm over In1, coverlay on top":
        dict(kind="line", W=75e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)], label_x="feed"),
    "F.Cu 0.075 mm over In1, no coverlay":
        dict(kind="line", W=75e-6, t=CU_OUTER, below=[(D1, PI_ER)], above=[]),
    # ---- what a 50 ohm line would be ------------------------------------
    "F.Cu 0.085 mm over In1, coverlay":
        dict(kind="line", W=85e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)]),
    "F.Cu 0.100 mm over In1, coverlay":
        dict(kind="line", W=100e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)]),
    "F.Cu 0.125 mm over In1, coverlay":
        dict(kind="line", W=125e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)]),
    "F.Cu 0.150 mm over In1, coverlay":
        dict(kind="line", W=150e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)]),
    # ---- matching-network pads (mask open, so no coverlay) --------------
    "match pad 0.875 x 0.95 mm over In1":
        dict(kind="line", W=0.875e-3, t=CU_OUTER, below=[(D1, PI_ER)], above=[]),
    "antenna pad 1.6 x 1.6 mm over In1":
        dict(kind="line", W=1.6e-3, t=CU_OUTER, below=[(D1, PI_ER)], above=[]),
    # ---- In2 RF run over In1 (the long haul from U7) --------------------
    "In2 0.075 mm over In1 (25 um PI), no B.Cu":
        dict(kind="line", W=75e-6, t=CU_INNER, below=[(D2, PI_ER)],
             above=[(D3, PI_ER), (COVER, PI_ER)], box_y=1.2e-3),
    "In2 0.075 mm over one 0.75 mm mesh window":
        dict(kind="line", W=75e-6, t=CU_INNER, below=[(D2, PI_ER)],
             above=[(D3, PI_ER), (COVER, PI_ER)], slot=0.75e-3, box_y=1.2e-3),
    "In2 0.100 mm over In1 (25 um PI)":
        dict(kind="line", W=100e-6, t=CU_INNER, below=[(D2, PI_ER)],
             above=[(D3, PI_ER), (COVER, PI_ER)], box_y=1.2e-3),
    "In2 0.065 mm over In1 (25 um PI)":
        dict(kind="line", W=65e-6, t=CU_INNER, below=[(D2, PI_ER)],
             above=[(D3, PI_ER), (COVER, PI_ER)], box_y=1.2e-3),
    "In2 0.060 mm over In1 (25 um PI)":
        dict(kind="line", W=60e-6, t=CU_INNER, below=[(D2, PI_ER)],
             above=[(D3, PI_ER), (COVER, PI_ER)], box_y=1.2e-3),
    # ---- inside the antenna keep-out: nothing under it ------------------
    "F.Cu 0.075 mm inside keep-out (no ground)":
        dict(kind="strip", W=75e-6, t=CU_OUTER, slab=125e-6 + COVER),
    # ---- GCPW: what adding coplanar ground beside the feed would give ---
    "GCPW 0.075 mm / 0.15 mm gap over In1":
        dict(kind="line", W=75e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)], cpwg_gap=150e-6),
    "GCPW 0.150 mm / 0.20 mm gap over In1":
        dict(kind="line", W=150e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)], cpwg_gap=200e-6),
    "GCPW 0.200 mm / 0.25 mm gap over In1":
        dict(kind="line", W=200e-6, t=CU_OUTER, below=[(D1, PI_ER)],
             above=[(COVER, PI_ER)], cpwg_gap=250e-6),
}

BUILDERS = {"line": line_section, "strip": strip_section}


def compute_case(name, kind, solve_timeout=45.0, tol=1e-6, max_iter=120_000,
                 quick=False, verbose=False):
    """One case (runs inside rf_fd.run_case's child process)."""
    kw = dict(CASES[name])
    kw.pop("kind", None)
    kw.pop("label_x", None)
    if quick:
        kw.setdefault("dx", 2 * DX)
        kw.setdefault("dy", 2 * DY)
    builder = BUILDERS[kind]
    maker = lambda: builder(label=name, **kw)          # noqa: E731
    res = impedance(name, maker, tol=tol, max_iter=max_iter,
                    time_limit=solve_timeout, verbose=verbose)
    return res.as_dict()

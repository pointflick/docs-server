"""True minimum wall of the printed inner shell — three independent methods.

Why this file exists
--------------------
`check_wall.py` fires a ray along each surface point's inward normal and takes the
first hit.  That only measures a wall whose two faces are roughly **anti-parallel**.
rev6 of this part had a corner-to-corner web at the rim/sleeve joint: the sleeve's
face at |z| 4.62 and the rim's inner face at `r_outer - 0.20` are **perpendicular**,
and the material between the two concave notches is the diagonal
sqrt(0.20^2 + 0.32^2) = **0.377 mm**.  No normal ray ever crosses a diagonal, so the
probe reported `p0 1.020, below 1.00: 0 points` on a part that PCBWay correctly
flagged at 0.37.  A normal-ray probe is structurally blind to corner webs; it is a
sweep, not a wall audit.

Three independent methods, all required:

  (a) face-pair distance — direction-free.  Every pair of faces that shares no
      vertex, pruned by bounding box, measured with `distToShape()`.  A pair only
      counts when the chord between the two closest points runs through material.
      This is what makes a corner web visible: its two faces are perpendicular, but
      the chord between the two concave corners runs straight through the web.

  (b) section sweep — exact radial half-plane sections every `--step` degrees
      (default 0.5 = 720 sections), minimum distance between edges that share no
      vertex, plus bisection wherever the edge count changes.  This is the method
      that proved 0.377 and it is the reference implementation.  Three filters keep
      it honest, all of them in `section_candidates`: the two edges must face into
      the gap (`seg_outward` + `faces_each_other`), the chord's midpoint must be the
      centre of a *maximal* inscribed disk (`chord_tangent`), and the chord must run
      through material rather than along a face (`chord_inside2d`).  Plane/face
      coincidence is handled by lifting each surviving chord's midpoint back to 3D.

  (c) ray fan — in `check_wall.py`: the normal ray plus 8 rays at 45 deg and 8 at
      60 deg in the tangent basis, so the cheap probe is no longer blind.  Run it
      with `--fan` or on its own.

The load-bearing detail
-----------------------
A pair only counts if the chord between the two closest points runs **through**
material and not along a face.  Without those two tests the signal drowns:

    0.568  rev7 rib end                  — chord along the z = -4.30 step face
    0.802  rev7 cell-end taper           — chord along the z = -3.60 step face
    0.700  pocket ceiling / rail corner  — chord lies along the seat face
    0.600  clip tab                      — chord crosses the board channel (air)
    0.320  bore segment split            — chord lies along the bore
    0.160  P8 relief step                — chord lies along the step face
    0.0625 taper steps                   — chord lies along the step face
    0.220  rev6 web-block corner         — corner vertex to corner vertex through
                                           1.7 mm of solid; midpoint clears 0.357 L
   0.0001 rev6 bore/seat seam            — not a gap: one surface split into two edges,
                                          skipped below `MIN_CHORD` by both methods

One reading is kept even though it is low: on rev6 the rim's inner face is a 360-gon,
so a face-pair chord can join the z = -4.30 annulus to a rib corner 0.5 deg away and
cut the 0.377 web **diagonally** in theta, reading **0.348**.  Method (a) has no way to
resolve that - the chord is a true chord through material - while the exact sections
read 0.375-0.378 at every theta.  The gate reports the smaller of the two methods, so
the error is 7 % low, on the safe side.  It is documented, not tuned away: raising
`TANGENT_COS` to 0.45 would hide it but would leave the real 0.377 web only 0.08 of
margin instead of 0.23.

`isInside` alone is not enough: OCCT inflates the solid by the query tolerance, so at
1e-3 a point lying *exactly on* a face reads IN — that is how 0.568 and 0.802 got
through.  The fix is to require the chord's **midpoint** to clear every face by
`CLEAR_RATIO * L` (0.42): a wall chord is a diameter, so its midpoint is ~L/2 from
both faces, while a chord that runs along a step face, overhang or facet seam is
~0.1 L from the skin, and a corner-to-corner chord through a thicker block is well
under L/2.  Measured: rev6's web 0.47, the 1.021 rail 0.50, the artefacts 0.10/0.11,
the 0.220 corner 0.36.  `checkFace` stays False, tolerance stays 1e-6.

Method (b) needs the same 3D check even though its parity test is exact in 2D: when
the section plane is coplanar with a radial pocket wall, OCCT returns a degenerate
outline and parity alone puts material where there is none.  Every surviving 2D
chord is therefore lifted and its midpoint measured against the faces.

Usage
-----
    python thick3d.py inner_shell.step              # (a) + (b), the release gate
    python thick3d.py inner_shell.step --jobs 8     # same, over 8 worker processes
    python thick3d.py inner_shell.step --faces      # only (a)
    python thick3d.py inner_shell.step --sections   # only (b)
    python thick3d.py inner_shell.step --step 2     # coarser / faster sweep
    python thick3d.py inner_shell.step --jobs 1     # sequential (the old behaviour)
    python thick3d.py --selftest                    # regression gate, exits non-zero

`--jobs` defaults to `cores - 1` capped at 8, except under `freecadcmd`, which stays
sequential.  Workers are `spawn`ed and load the STEP themselves (`Part.Shape` cannot
be pickled), so the only thing they share with the parent is the file name and plain
tuples of floats.  The bisection pass after the 720-section sweep stays sequential:
it is ~25 % of the work and depends on the sections either side of it.

Needs FreeCAD's bundled python (STEP loader + isInside):

    "C:\\Program Files\\FreeCAD 1.1\\bin\\python.exe" thick3d.py inner_shell.step
"""

import argparse
import math
import os
import sys
import time

MIN_WALL = 1.02          # design floor: 0.02 over PCBWay's 1.00 print minimum
MAX_SCAN = 1.20          # longest chord a method reports (covers the 1.02 floor)
INSIDE_TOL = 1e-6        # strict: 1e-3 inflates the solid and calls on-face points IN
CLEAR_RATIO = 0.42       # wall chords clear the skin by >= 0.42 * L at the midpoint
TANGENT_RATIO = 0.42     # (b) a chord's midpoint must clear the section by 0.42 * L
SHARE_TOL = 1e-4         # two edges/faces "share a vertex" within this (mm)
MIN_CHORD = 1e-3         # shorter than this the "gap" is one surface split in two
TANGENT_COS = 0.30       # chord within ~72 deg of both surfaces -> not a wall
SECT_STEP = 0.5          # (b) degrees between sections
BISECT = 6               # (b) refinements between two sections of different edge count

HERE = os.path.dirname(os.path.abspath(__file__))
REGRESSION = os.path.join(HERE, "regression")
# known-bad rev6 (0.377 rim/sleeve web), kept only to prove the gate still finds it.
# The fixture lives in regression/ so it cannot be mistaken for a deliverable; the
# older copy beside this script still works for checkouts that predate the folder.
REV6 = os.path.join(REGRESSION, "rev6.step")
if not os.path.exists(REV6):
    REV6 = os.path.join(HERE, "inner_shell.rev6.step")
REV7 = os.path.join(HERE, "inner_shell.step")        # released: 1.020


# ---------------------------------------------------------------- small helpers
def load_solid(path):
    import FreeCAD  # noqa: F401  (must come before Part)
    import Part
    shp = Part.Shape()
    shp.read(path)
    if not shp.Solids:
        raise RuntimeError("%s: no solid" % path)
    return shp, shp.Solids[0]


def inside(sol, p):
    """Strictly inside; `checkFace=False` so the classifier does not swallow faces.

    Keep the tolerance at 1e-6.  1e-3 inflates the solid by a micron-scale skin and
    reports points that lie *exactly on* a face as IN - which is precisely the
    failure mode that let rev7's 0.568 and 0.802 corner chords through (both run
    along the z = -4.30 / z = -3.60 step faces).
    """
    return bool(sol.isInside(p, INSIDE_TOL, False))


def clearance(sol, p, boxes=None, cap=1.0):
    """Distance from p to the nearest face (the skin), capped at `cap`.

    `Shape.distToShape` against the *solid* returns 0 for every interior point - it
    measures solid-to-vertex, not skin distance - so the faces are measured one by
    one.  The bounding-box gap is a true lower bound on a face's distance, so a face
    can only beat the current best if its box is closer than that; the whole
    1,656-face scan is ~2 ms and usually needs no `distToShape` call at all.
    """
    import Part
    faces = sol.Faces
    if boxes is None:
        boxes = [f.BoundBox for f in faces]
    v = Part.Vertex(p)
    best = cap
    for k, b in enumerate(boxes):
        dx = max(b.XMin - p.x, p.x - b.XMax, 0.0)
        dy = max(b.YMin - p.y, p.y - b.YMax, 0.0)
        dz = max(b.ZMin - p.z, p.z - b.ZMax, 0.0)
        if dx * dx + dy * dy + dz * dz >= best * best:
            continue
        dd = faces[k].distToShape(v)[0]
        if dd < best:
            best = dd
    return best


def chord_inside(sol, p1, p2, boxes=None, ratio=CLEAR_RATIO):
    """A wall chord must run *through* material, not along the skin.

    Two tests, and both are needed:

      * `inside` at three points - rejects chords across air (clearances, the bore,
        a board channel).
      * the midpoint must clear every face by `ratio * L`.  At a wall the midpoint
        of the thickness chord is ~L/2 from both faces by definition.  A chord that
        lies along a surface - a step face, an overhang, a facet seam, the ledge a
        pocket wall stands on - has ~0 clearance there, even though every point on
        it is `isInside`.  That is the entire false-positive class sect2.py used to
        list by hand.

    Measured on these files: rev6's real 0.377 web clears 0.179 (ratio 0.47), the
    1.021 rail clears 0.510 (0.50), rev7's corner chords at 0.568/0.802 clear
    0.058/0.091 (0.10/0.11), and rev6's 0.220 corner-to-corner chord clears 0.0785
    (0.357) - that last one runs through 1.7 mm of web block, it is not a thickness.
    The threshold is 0.42 (method b's maximal-disk ratio): it sits between 0.357 and
    0.47, so the 0.377 web survives and the corner chord does not.  The earlier 0.30
    let the corner chord through.
    """
    d = p2 - p1
    L = d.Length
    if L <= 1e-9:
        return False
    for t in (0.25, 0.5, 0.75):
        if not inside(sol, p1 + d * t):
            return False
    need = ratio * L
    return clearance(sol, p1 + d * 0.5, boxes=boxes, cap=need) >= need


def wall_chord(n1, n2, p1, p2, cos_min=TANGENT_COS):
    """Algebraic wall test, no OCCT call.  Both cosines must be well away from 0.

    A chord between two surface points is a wall only if it leaves the first face
    *into* the material and arrives at the second *from* the material: the outward
    normals n1, n2 both point away from the material, so with u = (p2 - p1)/|..|,
    n1.u <= -cos_min and n2.u >= +cos_min.

    Both sides matter.  At a *corner* the closest points are on the faces' boundary
    edges, so the chord leaves one face almost tangentially and this test fails; at
    a *wall* both closest points are interior, where the chord is normal to the
    surface, so both cosines are ~1.  Measured on rev7, the six smallest raw pairs
    (0.048, 0.053, 0.080, 0.158, 0.235, 0.217) all have min(|cos|) <= 0.127 - they
    are the ends of strips (a 0.02 mm-wide face meeting a long wall), not walls.
    The rev6 web survives: its diagonal is at 0.53/0.85 to the two faces.

    Returns (ok, c1, c2) so the report can show why a pair was kept or dropped.
    """
    if n1 is None or n2 is None:
        return True, 0.0, 0.0             # unknown surface: let isInside decide
    u = p2 - p1
    L = u.Length
    if L <= 1e-9:
        return False, 0.0, 0.0
    u = u * (1.0 / L)
    c1, c2 = float(n1.dot(u)), float(n2.dot(u))
    return (c1 <= -cos_min) and (c2 >= cos_min), c1, c2


def seg_inside2d(p, segs):
    """Even-odd (parity) test against the section's own edges, ray along +r.

    Exact for these sections - the plane contains the axis and every face is ruled
    in z or polygonal in theta, so the 2D cut IS the material cross-section.  It is
    ~1000x faster than `Shape.isInside` (49 ms per call on this 1.6 k-face B-rep).
    """
    x, y = p
    inside = False
    for (x1, y1), (x2, y2) in segs:
        if (y1 > y) != (y2 > y):
            if x1 + (y - y1) * (x2 - x1) / (y2 - y1) > x:
                inside = not inside
    return inside


def _pt_segs_dist(p, segs):
    best = float("inf")
    for a, b in segs:
        d, _q = _pt_seg(p, a, b)
        if d < best:
            best = d
    return best


def seg_outward(p, q, segs, eps=2e-3):
    """Unit normal of a section segment pointing *out of* the material.

    Which side is material is decided by the section's own parity test, probed just
    off the segment's midpoint.  Returns None when material is on both sides (a
    facet seam, or a degenerate outline) - the caller then falls back to the
    clearance test alone.
    """
    dx, dy = q[0] - p[0], q[1] - p[1]
    L = math.hypot(dx, dy)
    if L <= 1e-12:
        return None
    nx, ny = -dy / L, dx / L
    mx, my = (p[0] + q[0]) * 0.5, (p[1] + q[1]) * 0.5
    plus = seg_inside2d((mx + nx * eps, my + ny * eps), segs)
    minus = seg_inside2d((mx - nx * eps, my - ny * eps), segs)
    if plus == minus:
        return None
    return (-nx, -ny) if plus else (nx, ny)


def faces_each_other(na, nb, qa, qb, cos_min=TANGENT_COS):
    """The two surfaces must face *into* the gap the chord crosses.

    This is method (a)'s cosine test in 2D, and it is what separates a wall from a
    step.  A wall's two faces have opposing outward normals, so the chord leaves one
    surface against its normal and arrives at the other along it (cos -1 / +1).  At
    an inside corner the two faces are usually *parallel*, both pointing the same
    way, and the diagonal between their ends is long and through material: rev7's
    bore (r 8.798, z -4.30..-3.60) and the pocket wall above the step (r 9.343,
    z -0.65..-3.60) both point -r, and the 0.887 diagonal between them cleared the
    skin by 0.31 L, which is why the ratio test alone let it through.

    Unknown normals (None) return True: let the clearance test decide.
    """
    if na is None or nb is None:
        return True
    dx, dy = qb[0] - qa[0], qb[1] - qa[1]
    L = math.hypot(dx, dy)
    if L <= 1e-12:
        return False
    ux, uy = dx / L, dy / L
    return (na[0] * ux + na[1] * uy) <= -cos_min and \
           (nb[0] * ux + nb[1] * uy) >= cos_min


def chord_tangent(p1, p2, segs, ratio=TANGENT_RATIO):
    """The chord's midpoint must be the centre of a *maximal* inscribed disk.

    A wall chord is a diameter: the widest disk that fits at the midpoint is the one
    bounded by the two faces, so its radius is ~L/2 and it is touched by nothing
    closer.  Any boundary point nearer than L/2 proves the material is thicker than
    the chord and the chord only cuts a corner.

    Measured, midpoint clearance as a fraction of the chord:
        0.500  rev6 web (10.243,-4.62)->(10.443,-4.30), 0.377  - the defect
        0.500  rev7 flange/rail, 1.020 and 1.030
        0.354  rev7 (8.798,+4.30)->(9.499,+3.60), 0.991      - corner, rejected
        0.345  rev7 (8.798,+4.30)->(9.465,+3.60), 0.967      - corner, rejected
        0.305  rev7 (9.338,-3.60)->(8.798,-4.30), 0.884      - corner, rejected

    The three corner chords pass every other test: their two faces face into the gap
    (cos -0.71/+0.71), the chord runs through material, and the disk at the midpoint
    is even tangent to both of their *end* vertices.  What gives them away is that
    the disk is tangent to a third feature first - the bore, 0.35 away - so the
    "wall" between those two faces is 1.7 mm of solid, not 0.99.
    """
    L = math.hypot(p2[0] - p1[0], p2[1] - p1[1])
    if L <= 1e-9:
        return False
    mid = ((p1[0] + p2[0]) * 0.5, (p1[1] + p2[1]) * 0.5)
    return _pt_segs_dist(mid, segs) >= ratio * L


def chord_inside2d(p1, p2, segs, ts=(0.25, 0.5, 0.75), margin=1e-5):
    """3 points along the chord inside the section's material and clear of it.

    The margin matters.  A chord that lies *on* a boundary edge is not a wall: it
    is the chord between two facets of one surface, or a step face (the 0.0625
    taper steps, the 0.160 P8 steps, the 0.70 pocket-ceiling corner, the 0.32 bore
    split, the 0.922 rim overhang).  Those all sit exactly on an edge, so their
    distance to the edge set is 0.

    The "is the midpoint the centre of a maximal disk" test lives in `chord_tangent`,
    which needs the whole segment set rather than the pair.

    Cost of this conservatism: a pair of *parallel* faces whose projections
    coincide (the pocket ceiling and the sleeve's face across the 1.02 sleeve
    wall) has a degenerate closest pair too - the chord lands on the bore or the
    seat.  `sect2.py` printed those as 1.020 because it does not test material.
    Method (a) is the one that resolves them: a face-to-face distance is the plane
    distance and its chord is perpendicular, so (a) still reports 1.020 there.
    """
    dx, dy = p2[0] - p1[0], p2[1] - p1[1]
    for t in ts:
        q = (p1[0] + dx * t, p1[1] + dy * t)
        if _pt_segs_dist(q, segs) <= margin:
            return False
        if not seg_inside2d(q, segs):
            return False
    return True


def where(p):
    """(theta atan2 deg, z, r) — the convention every probe in this folder prints."""
    r = math.hypot(p.x, p.y)
    return math.degrees(math.atan2(p.y, p.x)) % 360.0, p.z, r


def fmt_p(p):
    th, z, r = where(p)
    return "th %6.1f z %+6.3f r %7.3f" % (th, z, r)


def bbox_gap(a, b):
    """Lower bound on the distance between two shapes (0 when the boxes overlap)."""
    dx = max(a.XMin - b.XMax, b.XMin - a.XMax, 0.0)
    dy = max(a.YMin - b.YMax, b.YMin - a.YMax, 0.0)
    dz = max(a.ZMin - b.ZMax, b.ZMin - a.ZMax, 0.0)
    return math.sqrt(dx * dx + dy * dy + dz * dz)


def vkeys(shape, nd=6):
    return {(round(v.Point.x, nd), round(v.Point.y, nd), round(v.Point.z, nd))
            for v in shape.Vertexes}


def _normal_at(face, p):
    """Outward normal of `face` at the 3D point `p` (None if OCCT will not say)."""
    try:
        u, v = face.Surface.parameter(p)
        return face.normalAt(u, v)
    except Exception:
        return None


# ---------------------------------------------------------------- parallel workers
# `Part.Shape` cannot be pickled, and `spawn` starts a clean interpreter per worker,
# so a worker cannot be handed the solid: it loads the STEP itself and keeps it in
# this module-level dict.  Only plain tuples cross the process boundary; the parent
# turns coordinates back into FreeCAD.Vector.  `spawn` (not fork) because Windows has
# no fork, and because OCCT is not fork-safe.
_CTX = {}


def _worker_load(path):
    shp, sol = load_solid(path)
    faces = sol.Faces
    _CTX["shape"] = shp          # keep the parent shape alive: sol is a sub-shape
    _CTX["sol"] = sol
    _CTX["faces"] = faces
    _CTX["boxes"] = [f.BoundBox for f in faces]
    _CTX["keys"] = [vkeys(f) for f in faces]


def _pairs_init(path, max_scan, prune):
    _worker_load(path)
    _CTX["max_scan"] = max_scan
    _CTX["prune"] = prune


def _pairs_worker(i):
    """One `i` of the outer loop in `face_pairs`; returns plain-tuple hits."""
    faces = _CTX["faces"]
    sol = _CTX["sol"]
    boxes = _CTX["boxes"]
    keys = _CTX["keys"]
    max_scan = _CTX["max_scan"]
    prune = _CTX["prune"]
    bi, ki = boxes[i], keys[i]
    hits = []
    tested = skipped = 0
    for j in range(i + 1, len(faces)):
        if bbox_gap(bi, boxes[j]) > prune:
            continue
        if ki & keys[j]:                        # adjacent faces: not a wall
            continue
        d, pts, _info = faces[i].distToShape(faces[j])
        if d <= MIN_CHORD or d > max_scan:
            continue
        tested += 1
        p1, p2 = pts[0]
        ok, c1, c2 = wall_chord(_normal_at(faces[i], p1),
                                _normal_at(faces[j], p2), p1, p2)
        if not ok:
            skipped += 1
            continue
        if not chord_inside(sol, p1, p2, boxes=boxes):
            continue
        hits.append((d, (p1.x, p1.y, p1.z), (p2.x, p2.y, p2.z),
                     i, j, c1, c2))
    return hits, tested, skipped


def _pairs_parallel(n, max_scan, prune, jobs, path, log, t0):
    import multiprocessing as mp
    ctx = mp.get_context("spawn")
    hits = []
    tested = skipped = done = 0
    # imap_unordered hands out `i` in increasing order, so the expensive low-i
    # tasks start first across all workers - near-optimal scheduling without us
    # having to guess how the cost curve looks.
    with ctx.Pool(jobs, initializer=_pairs_init,
                  initargs=(path, max_scan, prune)) as pool:
        for h, t, s in pool.imap_unordered(_pairs_worker, range(n), chunksize=2):
            hits.extend(h)
            tested += t
            skipped += s
            done += 1
            if log and done % 400 == 0:
                log("  ... %d/%d faces, %d pairs tested, %d walls (%.0f s)"
                    % (done, n, tested, len(hits),
                       time.perf_counter() - t0), flush=True)
    return hits, tested, skipped


def _sections_init(path, max_scan):
    _worker_load(path)
    _CTX["max_scan"] = max_scan


def _sections_worker(theta_deg):
    cand, nseg = section_candidates(_CTX["sol"], theta_deg, _CTX["max_scan"],
                                    _CTX["boxes"])
    plain = [(d, qa, qb, (a1.x, a1.y, a1.z), (a2.x, a2.y, a2.z))
             for d, qa, qb, a1, a2 in cand]
    return theta_deg, nseg, plain


def auto_jobs():
    """Default worker count: one core left for the parent, capped at 8 for memory.

    Each worker is a fresh interpreter with its own copy of the STEP (~250 MB here),
    so more than 8 buys little on a 16-core box and risks a swap death on a small
    one.  `freecadcmd` cannot be spawned as a worker (`sys.executable -c` is not its
    interface), so a run under it stays sequential - which also covers
    `build_inner_shell.py`, where the gate is in-memory and calls with jobs=1.
    """
    exe = os.path.basename(sys.executable).lower()
    if "freecad" in exe:
        return 1
    return max(1, min((os.cpu_count() or 2) - 1, 8))


# ---------------------------------------------------------------- (a) face pairs
def face_pairs(sol, max_scan=MAX_SCAN, top=20, prune=None, log=print,
               jobs=1, path=None):
    """Direction-free: every pair of faces that share no vertex, closest chord
    through material.  Returns (top, all) sorted by d.

    Two cheap filters run before the expensive `isInside` call, because this part
    has 1.6-2.4 k faces (the sleeve is a 360-gon, the rails are 1 deg bands) and
    tens of thousands of near pairs:

      * a chord that runs (nearly) *along* either surface is not a wall - it is the
        chord of a polygonal facet, a step face, or the end of a strip.  Both
        |cos(n, chord)| must be >= 0.30 (see `wall_chord`); the 0.377 web's diagonal
        is at 0.53/0.85 and survives, the 0.048 corner artefacts at <= 0.13 do not.
      * the chord must be inside the solid at 0.25/0.5/0.75 - that is what removes
        a chord lying on a face and a chord crossing a clearance.
    """
    faces = sol.Faces
    n = len(faces)
    boxes = [f.BoundBox for f in faces]
    keys = [vkeys(f) for f in faces]
    prune = max_scan if prune is None else prune
    t0 = time.perf_counter()
    tested = skipped_tangent = 0
    hits = []
    if jobs > 1:
        if not path:
            raise ValueError("face_pairs(jobs=%d) needs the STEP `path`" % jobs)
        hits, tested, skipped_tangent = _pairs_parallel(
            n, max_scan, prune, jobs, path, log, t0)
        import FreeCAD
        hits = [(d, FreeCAD.Vector(*p1), FreeCAD.Vector(*p2), i, j, c1, c2)
                for d, p1, p2, i, j, c1, c2 in hits]
    else:
        for i in range(n):
            bi, ki = boxes[i], keys[i]
            if log and i and i % 400 == 0:
                log("  ... %d/%d faces, %d pairs tested, %d walls (%.0f s)"
                    % (i, n, tested, len(hits), time.perf_counter() - t0), flush=True)
            for j in range(i + 1, n):
                # The bbox gap is a true lower bound on the face distance, so a gap
                # above max_scan cannot produce a chord under max_scan.  (The brief's
                # 2x safety factor only costs time.)
                if bbox_gap(bi, boxes[j]) > prune:
                    continue
                if ki & keys[j]:                    # adjacent faces: not a wall
                    continue
                d, pts, _info = faces[i].distToShape(faces[j])
                if d <= MIN_CHORD or d > max_scan:
                    continue
                tested += 1
                p1, p2 = pts[0]
                n1, n2 = _normal_at(faces[i], p1), _normal_at(faces[j], p2)
                ok, c1, c2 = wall_chord(n1, n2, p1, p2)
                if not ok:
                    skipped_tangent += 1
                    continue
                if not chord_inside(sol, p1, p2, boxes=boxes):
                    continue
                hits.append((d, p1, p2, i, j, c1, c2))
    hits.sort(key=lambda h: h[0])
    log("(a) face pairs: %d faces, %d chords <= %.2f tested, %d rejected as "
        "surface-tangent, %d walls  (%.1f s)%s"
        % (n, tested, max_scan, skipped_tangent, len(hits),
           time.perf_counter() - t0,
           "" if hits else "  <-- nothing under the scan limit"))
    return hits[:top], hits


# ---------------------------------------------------------------- (b) sections
def _pt_seg(p, a, b):
    ax, ay = a
    bx, by = b
    dx, dy = bx - ax, by - ay
    L2 = dx * dx + dy * dy
    if L2 <= 0.0:
        return math.hypot(p[0] - ax, p[1] - ay), (ax, ay)
    t = max(0.0, min(1.0, ((p[0] - ax) * dx + (p[1] - ay) * dy) / L2))
    q = (ax + t * dx, ay + t * dy)
    return math.hypot(p[0] - q[0], p[1] - q[1]), q


def seg_closest(A, B):
    """Closest points between two 2D segments -> (d, qA, qB)."""
    (ax, ay), (bx, by) = A
    (cx, cy), (dx, dy) = B
    rx, ry = bx - ax, by - ay
    sx, sy = dx - cx, dy - cy
    den = rx * sy - ry * sx
    if abs(den) > 1e-15:
        t = ((cx - ax) * sy - (cy - ay) * sx) / den
        u = ((cx - ax) * ry - (cy - ay) * rx) / den
        if 0.0 <= t <= 1.0 and 0.0 <= u <= 1.0:
            q = (ax + t * rx, ay + t * ry)
            return 0.0, q, q
    best = None
    for p, seg, first in ((A[0], B, True), (A[1], B, True),
                          (B[0], A, False), (B[1], A, False)):
        d, q = _pt_seg(p, seg[0], seg[1])
        if best is None or d < best[0]:
            best = (d, p, q) if first else (d, q, p)
    return best


def section_segments(sol, theta_deg):
    """Exact half-plane section: list of ((r0,z0),(r1,z1)) segments."""
    import FreeCAD
    import Part
    a = math.radians(-theta_deg)                 # P3 convention: clockwise from +x
    ux, uy = math.cos(a), math.sin(a)
    P = lambda s, t: FreeCAD.Vector(ux * s, uy * s, t)  # noqa: E731
    face = Part.Face(Part.makePolygon(
        [P(0.05, -20), P(30, -20), P(30, 20), P(0.05, 20), P(0.05, -20)]))
    sec = sol.section(face)
    segs = []
    for e in sec.Edges:
        v0 = e.valueAt(e.FirstParameter)
        v1 = e.valueAt(e.LastParameter)
        p = (v0.x * ux + v0.y * uy, v0.z)
        q = (v1.x * ux + v1.y * uy, v1.z)
        if math.hypot(q[0] - p[0], q[1] - p[1]) < 1e-7:
            continue
        segs.append((p, q))
    return segs, (ux, uy)


def section_candidates(sol, theta_deg, max_scan=MAX_SCAN, boxes=None):
    """All sub-max_scan chords in one section, adjacency by shared vertex.

    "Is the chord through material?" is answered twice:

      * parity against the section's own edges (`seg_inside2d`) - exact and ~1000x
        cheaper than the 49 ms `isInside` call, and enough whenever the plane cuts
        the solid cleanly;
      * the lifted midpoint, back in 3D, must clear every face by `CLEAR_RATIO * L`.
        This is not optional.  A section plane that runs *along* a radial pocket wall
        makes OCCT return a degenerate outline: at build theta 86 the 2D test kept a
        0.377 chord at the IR-window edge whose midpoint is only **0.070** from the
        nearest face in 3D (and whose far end is outside the solid).  The lift costs
        one bbox scan per surviving chord, not one per pair.
    """
    import FreeCAD
    segs, (ux, uy) = section_segments(sol, theta_deg)
    if boxes is None:
        boxes = [f.BoundBox for f in sol.Faces]
    norms = [seg_outward(a, b, segs) for a, b in segs]
    out = []
    n = len(segs)
    for i in range(n):
        A = segs[i]
        for j in range(i + 1, n):
            B = segs[j]
            # adjacency by shared vertex, not by list order: the old sect2.py skipped
            # neighbours by index and still paired edges that meet through a face.
            if any(math.hypot(p[0] - q[0], p[1] - q[1]) < SHARE_TOL
                   for p in A for q in B):
                continue
            d, qa, qb = seg_closest(A, B)
            if d <= MIN_CHORD or d > max_scan:
                continue
            if not faces_each_other(norms[i], norms[j], qa, qb):
                continue
            if not chord_tangent(qa, qb, segs):
                continue
            if not chord_inside2d(qa, qb, segs):
                continue
            a1 = FreeCAD.Vector(qa[0] * ux, qa[0] * uy, qa[1])
            a2 = FreeCAD.Vector(qb[0] * ux, qb[0] * uy, qb[1])
            need = CLEAR_RATIO * d
            mid = (a1 + a2) * 0.5
            if clearance(sol, mid, boxes=boxes, cap=need) < need:
                continue
            out.append((d, qa, qb, a1, a2))
    out.sort(key=lambda c: c[0])
    return out, len(segs)


def section_sweep(sol, step_deg=SECT_STEP, max_scan=MAX_SCAN, bisect=BISECT,
                  log=print, jobs=1, path=None):
    """Every step_deg, plus bisection wherever the edge count changes.
    Returns (samples, candidates, global_best) where samples is [(theta, n_edges,
    dmin)] and candidates is the deduped sub-MIN_WALL list."""
    t0 = time.perf_counter()
    thetas = [i * step_deg for i in range(int(round(360.0 / step_deg)))]
    boxes = [f.BoundBox for f in sol.Faces]
    samples = []
    cache = {}
    if jobs > 1:
        if not path:
            raise ValueError("section_sweep(jobs=%d) needs the STEP `path`" % jobs)
        import multiprocessing as mp
        import FreeCAD
        ctx = mp.get_context("spawn")
        with ctx.Pool(jobs, initializer=_sections_init,
                      initargs=(path, max_scan)) as pool:
            for k, (th, nseg, plain) in enumerate(
                    pool.imap_unordered(_sections_worker, thetas, chunksize=1)):
                cand = [(d, qa, qb, FreeCAD.Vector(*a1), FreeCAD.Vector(*a2))
                        for d, qa, qb, a1, a2 in plain]
                cache[round(th, 6)] = (cand, nseg)
                samples.append((th, nseg,
                                cand[0][0] if cand else float("inf")))
                if log and k and k % 120 == 0:
                    log("  ... %d/%d sections (%.0f s)"
                        % (k, len(thetas), time.perf_counter() - t0), flush=True)
    else:
        for k, th in enumerate(thetas):
            cand, nseg = section_candidates(sol, th, max_scan, boxes)
            cache[round(th, 6)] = (cand, nseg)
            samples.append((th, nseg, cand[0][0] if cand else float("inf")))
            if log and k and k % 120 == 0:
                log("  ... %d/%d sections (%.0f s)"
                    % (k, len(thetas), time.perf_counter() - t0), flush=True)
    refined = 0
    for k in range(len(thetas) - 1):
        th0, th1 = thetas[k], thetas[k + 1]
        n0 = cache[round(th0, 6)][1]
        n1 = cache[round(th1, 6)][1]
        if n0 == n1 or bisect <= 0:
            continue
        lo, hi = th0, th1
        for _ in range(bisect):
            mid = 0.5 * (lo + hi)
            cand, nseg = section_candidates(sol, mid, max_scan, boxes)
            cache[round(mid, 6)] = (cand, nseg)
            samples.append((mid, nseg, cand[0][0] if cand else float("inf")))
            refined += 1
            if nseg == n0:
                lo = mid
            else:
                hi = mid
    samples.sort(key=lambda s: s[0])
    # every sub-MIN_WALL chord, deduped by (d, z1, z2) so a rotating feature is
    # listed once with its theta range instead of 720 times
    groups = {}
    for th, _n, _d in samples:
        cand, _n2 = cache[round(th, 6)]
        for d, qa, qb, a1, a2 in cand:
            if d >= MIN_WALL - 5e-3:
                continue
            z1, z2 = sorted((qa[1], qb[1]))
            key = (round(d, 2), round(z1, 1), round(z2, 1))
            g = groups.setdefault(key, [th, th, 0, d, qa, qb, a1, a2])
            g[0] = min(g[0], th)
            g[1] = max(g[1], th)
            g[2] += 1
    log("(b) sections: %d sections + %d bisections, %d with a chord <= %.2f mm "
        "(%.1f s)" % (len(samples), refined,
                      sum(1 for s in samples if s[2] <= max_scan), max_scan,
                      time.perf_counter() - t0))
    best = min(samples, key=lambda s: s[2]) if samples else None
    return samples, groups, best, cache


# ---------------------------------------------------------------- build gate
def gate(sol, floor=MIN_WALL, step_deg=2.0, max_scan=MAX_SCAN, log=print):
    """Gate for `build_inner_shell.py`: both direction-free methods, in memory.

    Returns (min_mm, lines).  The builder refuses to save when min_mm < floor.  A
    2 deg sweep is enough *here* because the two methods cover different risks: a
    corner web or a film over a pocket is continuous round the part (sections catch
    it), and a web that only exists at one theta is a face-pair distance (method a),
    which does not depend on the section angle at all.  The release check still runs
    the full 0.5 deg sweep on the exported STEP.
    """
    if getattr(sol, "Solids", None):
        if len(sol.Solids) != 1:
            raise RuntimeError("wall gate expects one solid, found %d" % len(sol.Solids))
        sol = sol.Solids[0]
    a_top, _ = face_pairs(sol, max_scan=max_scan, top=5, log=log)
    _s, _g, best, cache = section_sweep(sol, step_deg=step_deg,
                                       max_scan=max_scan, log=log)
    a_min = a_top[0][0] if a_top else float("inf")
    b_min = best[2]
    cand = cache[round(best[0], 6)][0]
    if not cand:
        return min(a_min, b_min), ["sections: no chord under %.2f" % max_scan]
    _d, qa, qb, _a1, _a2 = cand[0]
    lines = ["face-pair %.3f (faces %d/%d)" % (a_min, a_top[0][3], a_top[0][4])
             if a_top else "face-pair none under %.2f" % max_scan,
             "sections %.3f at theta %.1f  r%.3f z%+.2f -> r%.3f z%+.2f"
             % (b_min, best[0], qa[0], qa[1], qb[0], qb[1])]
    return min(a_min, b_min), lines


# ---------------------------------------------------------------- selftest
def selftest(step_deg=SECT_STEP, jobs=1):
    """The acceptance gate.  rev6 must read its ~0.35 web (a 0.348 / b 0.375), rev7
    must clear 1.015."""
    try:
        sys.stdout.reconfigure(line_buffering=True)
    except Exception:
        pass
    print("=" * 78)
    print("thick3d --selftest   (rev6 0.30..0.39 expected 0.348/0.375 | rev7 >= 1.015 expected 1.020)")
    print("=" * 78)
    fails = []
    results = {}
    for name, path, lo, hi in (
            ("rev6", REV6, 0.30, 0.39),
            ("rev7", REV7, 1.015, 99.0)):
        if not os.path.exists(path):
            fails.append("%s: missing %s" % (name, path))
            continue
        shp, sol = load_solid(path)
        print("\n--- %s  %s  (%.1f mm3, %d faces) ---"
              % (name, os.path.basename(path), sol.Volume, len(sol.Faces)))
        a_top, _ = face_pairs(sol, log=print, jobs=jobs, path=path)
        a_min = a_top[0][0] if a_top else float("inf")
        _s, _g, best, cache = section_sweep(sol, step_deg=step_deg, log=print,
                                            jobs=jobs, path=path)
        b_min = best[2]
        cand = cache[round(best[0], 6)][0]
        qa = cand[0][1] if cand else None
        qb = cand[0][2] if cand else None
        if a_top:
            print("  (a) face-pair  min %.3f  %s -> %s  faces %d/%d"
                  % (a_min, fmt_p(a_top[0][1]), fmt_p(a_top[0][2]),
                     a_top[0][3], a_top[0][4]))
        else:
            print("  (a) face-pair  none under %.2f" % MAX_SCAN)
        if cand:
            print("  (b) sections   min %.3f at theta %.1f  %s -> %s"
                  % (b_min, best[0],
                     "r%7.3f z%+6.2f" % qa, "r%7.3f z%+6.2f" % qb))
        else:
            print("  (b) sections   nothing under %.2f" % MAX_SCAN)
        m = min(a_min, b_min)
        results[name] = (a_min, b_min, m)
        ok = lo <= m <= hi
        print("  -> min %.3f  [%s]  %s" % (m, "PASS" if ok else "FAIL",
                                           "expected %.3f..%.3f" % (lo, hi)))
        if not ok:
            fails.append("%s: min %.3f outside %.3f..%.3f" % (name, m, lo, hi))
        if abs(a_min - b_min) > 0.05:
            print("  !! the two methods disagree by %.3f - investigate before trusting"
                  % abs(a_min - b_min))
    print("\n" + "=" * 78)
    if fails:
        for f in fails:
            print("FAIL", f)
        return 1
    print("PASS  rev6 %.3f (web)  rev7 %.3f (floor %.2f)"
          % (results["rev6"][2], results["rev7"][2], MIN_WALL))
    return 0


# ---------------------------------------------------------------- main
def main(argv):
    try:
        sys.stdout.reconfigure(line_buffering=True)
    except Exception:
        pass
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("path", nargs="?", default=REV7)
    ap.add_argument("--selftest", action="store_true",
                    help="rev6 must read 0.30..0.39, rev7 >=1.015; exit non-zero if not")
    ap.add_argument("--faces", action="store_true", help="run (a) only")
    ap.add_argument("--sections", action="store_true", help="run (b) only")
    ap.add_argument("--fan", action="store_true", help="also run (c) check_wall.py")
    ap.add_argument("--step", dest="sect_step", type=float, default=SECT_STEP,
                    help="section step, deg")
    ap.add_argument("--max-scan", type=float, default=MAX_SCAN)
    ap.add_argument("--top", type=int, default=20)
    ap.add_argument("--jobs", type=int, default=0,
                    help="worker processes; 0 = auto (cores - 1, capped at 8), "
                         "1 = sequential")
    args = ap.parse_args(argv)
    jobs = args.jobs if args.jobs > 0 else auto_jobs()

    if args.selftest:
        return selftest(step_deg=args.sect_step, jobs=jobs)

    run_a = not args.sections
    run_b = not args.faces
    print("thick3d: %s  (floor %.2f, scan %.2f, section step %.2f deg, jobs %d)"
          % (os.path.basename(args.path), MIN_WALL, args.max_scan, args.sect_step,
             jobs))
    shp, sol = load_solid(args.path)
    bb = shp.BoundBox
    print("  %.1f mm3, %d solids, valid %s, bbox %.2f x %.2f x %.2f"
          % (shp.Volume, len(shp.Solids), shp.isValid(),
             bb.XLength, bb.YLength, bb.ZLength))
    mins = []

    if run_a:
        top, allhits = face_pairs(sol, max_scan=args.max_scan, top=args.top,
                                  jobs=jobs, path=args.path)
        if not top:
            print("  (a) no pair under %.2f" % args.max_scan)
        else:
            print("\n  (a) %d smallest face pairs (chord through material):" % len(top))
            for d, p1, p2, i, j, c1, c2 in top:
                print("    %.3f  %s -> %s   faces %4d/%4d  cos %+0.2f/%+0.2f"
                      % (d, fmt_p(p1), fmt_p(p2), i, j, c1, c2))
            mins.append(("a", top[0][0]))

    if run_b:
        samples, groups, best, cache = section_sweep(
            sol, step_deg=args.sect_step, max_scan=args.max_scan,
            jobs=jobs, path=args.path)
        th, nseg, dmin = best
        cand = cache[round(th, 6)][0]
        if not cand:
            print("\n  (b) no chord under %.2f anywhere - nothing to report"
                  % args.max_scan)
        else:
            d, qa, qb, a1, a2 = cand[0]
            print("\n  (b) global minimum %.3f at theta %.1f (%d edges in the section)"
                  % (dmin, th, nseg))
            print("      %s -> %s   (atan2 theta; build theta = 360 - atan2)"
                  % ("r%7.3f z%+6.2f" % qa, "r%7.3f z%+6.2f" % qb))
            print("      edges %s / %s" % (qa, qb))
        mins.append(("b", dmin))
        if groups:
            print("\n  (b) every sub-%.2f chord, deduped (d, z1, z2):" % MIN_WALL)
            for key in sorted(groups, key=lambda k: groups[k][3]):
                g = groups[key]
                th0, th1, cnt, d, qa, qb, a1, a2 = g
                print("    %.3f  th %6.1f..%6.1f  x%-4d  r%7.3f z%+6.2f -> "
                      "r%7.3f z%+6.2f" % (d, th0, th1, cnt, qa[0], qa[1], qb[0], qb[1]))
        else:
            print("\n  (b) no sub-%.2f chord" % MIN_WALL)

    if args.fan:
        import subprocess
        py = sys.executable
        print("\n  (c) ray fan (check_wall.py --fan):")
        subprocess.call([py, os.path.join(HERE, "check_wall.py"), args.path, "--fan"])

    if mins:
        m = min(v for _k, v in mins)
        print("\n  GLOBAL MINIMUM %.3f  (%s)"
              % (m, ", ".join("%s %.3f" % kv for kv in mins)))
        print("  floor %.2f -> %s" % (MIN_WALL, "PASS" if m >= MIN_WALL - 5e-3
                                      else "FAIL"))
        return 0 if m >= MIN_WALL - 5e-3 else 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))

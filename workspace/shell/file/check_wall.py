"""Wall-thickness probe for the printed inner shell.

PCBWay rejected the first `inner_shell.step` with "wall thickness has not reached at
least 1 mm" and their viewer flagged 0.22 / 0.23 mm at two spots.  Those two flags sit
on the section's cut edges at the +z rail ends, not on a wall (README, *PCBWay
thickness map*), but the 0.80 build was below the floor everywhere, so this probe
measures the same thing locally so a fix can be aimed instead of guessed:

  * tessellate the STEP (or reuse the STL) at a fine deflection,
  * shoot rays inward from surface points, area-weighted,
  * first hit = the local thickness at that point.

**A single normal ray is structurally blind to a corner web** (2026-11-29).  The rev6
rim/sleeve joint was a 0.377 mm web between two *perpendicular* faces - the sleeve's
face at |z| 4.62 and the rim's inner face at `r_outer - 0.20` - and no ray along a
vertex normal ever crosses a diagonal.  On that part the normal-only probe reported
`p0 1.020, below 1.00: 0 points`.  PCBWay's 0.37 was right and the probe was wrong.

So the default sweep is now a **hemisphere fan** at every sample point:

    1 ray along -normal  +  8 rays at 45 deg  +  8 at 60 deg, in the tangent basis

17 rays instead of 1, so a diagonal is no longer invisible.  Each direction's nearest
hit is taken only if the whole segment is inside the solid, so a clearance is still
not read as a wall.  The reported number per point is the minimum over the 17
directions.  `--normal-only` reproduces the old fast sweep.

The fan alone was *worse than useless* (2026-12-01).  On rev7 - walls 1.020, certified
by `thick3d.py` - it reported `p0 0.020` and **62 % of points under 1.00**; on rev6,
73 %.  A tilted ray measures the distance to whatever is nearest, and from a point
standing a few microns off a step face that is the step, not a wall: a 60 deg ray from
a point 0.01 mm off the rim's underside reaches the outer wall in 0.01/cos 60 = 0.02 mm,
which is the distance to the *corner*.  A number that condemns a sound part is not a
safety margin, it is noise.

Three filters keep the number honest, and all three were needed on real runs:

  * the hit must face back at the ray (|dot| >= 0.45).  Without it, a ray leaving a
    knife edge lands on the neighbouring face 0.03 mm away and reports a wall that
    does not exist.  (0.45 rather than 0.5 so the 60 deg family, whose natural
    counterpart face sits at exactly cos 60 = 0.5, is not lost to rounding.)
  * the hit's face must **oppose** the sample's face (|dot| >= 0.30).  Without it a
    step reads as a wall - see the paragraph above; this is the filter that took
    rev7 from 62 % under 1.00 to 0.
  * the segment's midpoint must be inside the solid.  Without it, a ray crossing the
    clip's 0.62 gap or the rail's own 1.0 face reads a clearance as a wall.

What this probe can and cannot see, stated plainly:

  * it checks the **tessellated mesh**, which the other tools never touch;
  * it reads the designed 1.02 walls, and on rev7 it reads nothing below them;
  * it **cannot** see the rev6 corner web.  That web joins two perpendicular faces, so
    the opposition test above rejects it by construction.  This is not a bug to fix:
    any direction-limited probe misses a corner web, which is exactly why `thick3d.py`
    exists and is the gate.

This probe is still a *sweep*, not an audit: it samples points on the surface and can
miss a feature between samples.  `thick3d.py` is the release gate - it measures face
pairs and exact sections, which is direction-free.  Run both.

Output: percentiles, a histogram, the 20 thinnest points with normals, and the biggest
clusters of thin points in (r, theta, z) so each one can be named.

theta in the output is `atan2(y, x)`; the build's own viewer angle is its negative
(build theta = 360 - atan2), so the IR window at build 52-80 deg prints as 280-309.

Run:  "C:\\Program Files\\FreeCAD 1.1\\bin\\python.exe" check_wall.py [part.step]
      ... --normal-only     # the pre-2026-11-29 single-ray sweep
"""

import math
import os
import sys

import numpy as np
from scipy.spatial import cKDTree

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT = os.path.join(HERE, "inner_shell.step")

SKIP = 0.02          # ignore self-hits (the ray starts on its own triangle)
NEAR = 200           # candidate triangles per point, from a centroid kd-tree
BACKFACE = 0.45      # |dot(hit normal, ray)| - see the docstring
FACING = 0.30        # |dot(source normal, hit normal)| - the two faces must oppose
AIR_TEST = 1.2       # only chords shorter than this pay for an isInside call
FAN_AZIMUTHS = 8
FAN_TILTS = (45.0, 60.0)


def load_tris(path):
    if path.lower().endswith(".stl"):
        import struct
        with open(path, "rb") as fh:
            fh.read(80)
            n = struct.unpack("<I", fh.read(4))[0]
            raw = np.frombuffer(fh.read(n * 50), dtype=np.uint8)
        rec = raw.reshape(n, 50)
        tri = rec[:, 12:48].copy().view("<f4").reshape(n, 3, 3).astype(np.float64)
        return tri, None
    import FreeCAD  # noqa: F401
    import Part
    shp = Part.Shape()
    shp.read(path)
    verts, facets = shp.tessellate(0.05)
    v = np.array([[p.x, p.y, p.z] for p in verts], dtype=np.float64)
    f = np.array(facets, dtype=np.int64)
    return v[f], shp


def fan_directions(n, tilt_deg=None):
    """-n, then FAN_AZIMUTHS rays at each tilt in the plane perpendicular to n."""
    a = np.array([1.0, 0.0, 0.0]) if abs(n[0]) < 0.9 else np.array([0.0, 1.0, 0.0])
    t1 = np.cross(n, a)
    t1 /= np.linalg.norm(t1)
    t2 = np.cross(n, t1)
    dirs = [-n]
    for ang in (FAN_TILTS if tilt_deg is None else (tilt_deg,)):
        ca, sa = math.cos(math.radians(ang)), math.sin(math.radians(ang))
        for k in range(FAN_AZIMUTHS):
            phi = 2.0 * math.pi * k / FAN_AZIMUTHS
            v = ca * (-n) + sa * (math.cos(phi) * t1 + math.sin(phi) * t2)
            dirs.append(v / np.linalg.norm(v))
    return dirs


def ray_hits(p, d, t3, e1, e2, nrm, sbase):
    """Moller-Trumbore against a batch of triangles; returns (tv, normals) sorted."""
    h = np.cross(np.broadcast_to(d, e2.shape), e2)
    det = (e1 * h).sum(axis=1)
    ok = np.abs(det) > 1e-12
    if not ok.any():
        return np.empty(0), np.empty((0, 3))
    inv = np.zeros_like(det)
    inv[ok] = 1.0 / det[ok]
    s = sbase
    u = inv * (s * h).sum(axis=1)
    q = np.cross(s, e1)
    v = inv * (np.broadcast_to(d, q.shape) * q).sum(axis=1)
    tv = inv * (e2 * q).sum(axis=1)
    keep = ok & (u >= -1e-6) & (v >= -1e-6) & (u + v <= 1.0 + 1e-6) & (tv > SKIP)
    if not keep.any():
        return np.empty(0), np.empty((0, 3))
    idx = np.nonzero(keep)[0]
    order = np.argsort(tv[idx])
    idx = idx[order]
    return tv[idx], nrm[idx]


def main(path, fan=True):
    try:
        import FreeCAD
    except ImportError:                    # plain python can still do the STL
        FreeCAD = None
    tri, shp = load_tris(path)
    print("%s: %d triangles" % (os.path.basename(path), len(tri)))
    print("mode: %s" % ("hemisphere fan (1 + 8 at 45 deg + 8 at 60 deg)"
                        if fan else "normal ray only (the old blind sweep)"))

    a, b, c = tri[:, 0], tri[:, 1], tri[:, 2]
    n = np.cross(b - a, c - a)
    area = 0.5 * np.linalg.norm(n, axis=1)
    keep = area > 1e-9
    tri, n, area = tri[keep], n[keep], area[keep]
    n /= np.linalg.norm(n, axis=1)[:, None]
    # Winding from a solid tessellation is already outward (away from material), so it
    # is NOT flipped by "wrong side of the axis": the bore's normals point inward on
    # purpose.  Where a ray along -n finds nothing, the facet was inverted; test both.

    # area-weighted sample points: 1-3 per triangle
    per = np.clip(np.round(area / (area.sum() / 12000.0)), 1, 3).astype(int)
    idx = np.repeat(np.arange(len(tri)), per)
    u = np.random.default_rng(7).random((len(idx), 2))
    flip = u.sum(axis=1) > 1
    u[flip] = 1 - u[flip]
    pts = (tri[idx, 0] + u[:, :1] * (tri[idx, 1] - tri[idx, 0])
           + u[:, 1:] * (tri[idx, 2] - tri[idx, 0]))
    nrm = n[idx]
    print("sample points: %d" % len(pts))

    cent = tri.mean(axis=1)
    tree = cKDTree(cent)
    E1 = tri[:, 1] - tri[:, 0]
    E2 = tri[:, 2] - tri[:, 0]

    thick = np.full(len(pts), np.inf)
    grazing = gaps = stepping = 0
    for i, (p, nn) in enumerate(zip(pts, nrm)):
        _, cand = tree.query(p, k=min(NEAR, len(cent)))
        t3 = tri[cand]
        e1, e2, nn3 = E1[cand], E2[cand], n[cand]
        sbase = p - t3[:, 0]
        dirs = fan_directions(nn) if fan else [-nn, nn]
        found = []
        for k, d in enumerate(dirs):
            tv, hn = ray_hits(p, d, t3, e1, e2, nn3, sbase)
            if len(tv):
                found.append((k, tv, hn))
        if not found:
            continue
        # walk every direction's hits in ascending length; the first one that is a
        # real wall (faces the ray, chord through material) is the local minimum
        merged = []
        for k, tv, hn in found:
            for j in range(len(tv)):
                merged.append((float(tv[j]), k, hn[j]))
        merged.sort(key=lambda h: h[0])
        for dist, k, hn in merged:
            if abs(float(np.dot(hn, dirs[k]))) < BACKFACE:
                grazing += 1
                continue
            # A wall needs two faces that *oppose*.  Without this a tilted ray
            # measures the step beside the point it started on: on a 60 deg ray from
            # a point 0.01 mm off the top face of the rim, the outer wall is 0.02 mm
            # away, which is the distance to the corner, not a thickness.  Measured
            # before this filter: 62 % of rev7's points under 1.00 (p0 0.020) - a
            # reading that condemns a part whose walls are 1.02.
            if abs(float(np.dot(hn, nn))) < FACING:
                stepping += 1
                continue
            if shp is not None and FreeCAD is not None and dist < AIR_TEST:
                mid = p + dirs[k] * (0.5 * dist)
                if not shp.isInside(FreeCAD.Vector(*mid), 1e-6, True):
                    gaps += 1
                    continue
            thick[i] = dist
            break

    good = np.isfinite(thick)
    print("discarded %d back-facing hits (feather edges), %d step hits (faces not "
          "opposing) and %d hits across air (clearances)"
          % (grazing, stepping, gaps))
    t = thick[good]
    P = pts[good]
    print("rays that hit: %d / %d" % (good.sum(), len(pts)))

    print("\npercentiles: " + ", ".join(
        "p%g %.3f" % (q, np.percentile(t, q)) for q in (0, 1, 5, 25, 50, 75, 95)))
    print("min %.3f at %d points" % (t.min(), (t < t.min() + 0.01).sum()))

    edges = [0.0, 0.3, 0.5, 0.6, 0.7, 0.8, 0.9, 1.0, 1.2, 1.5, 2.0, 10.0]
    hist, _ = np.histogram(t, bins=edges)
    print("\nhistogram (mm):")
    for k in range(len(edges) - 1):
        if hist[k]:
            print("  %4.2f-%4.2f  %6d  %5.2f%%" %
                  (edges[k], edges[k + 1], hist[k], 100.0 * hist[k] / len(t)))

    for lim in (0.5, 0.8, 1.0):
        m = t < lim
        print("\nbelow %.2f mm: %d points (%.2f%%)" %
              (lim, m.sum(), 100.0 * m.sum() / len(t)))

    print("\n20 thinnest points:")
    order = np.argsort(t)[:20]
    for i in order:
        p = P[i]
        print("  %.3f  th %6.1f  z %6.2f  r %6.2f   (%7.2f, %7.2f, %5.2f)  n=(%5.2f,%5.2f,%5.2f)"
              % (t[i], math.degrees(math.atan2(p[1], p[0])) % 360.0, p[2],
                 math.hypot(p[0], p[1]), p[0], p[1], p[2], *-nrm[good][i]))

    # cluster the sub-1.0 points in (theta, z, r) and name them
    m = t < 1.0
    th = np.degrees(np.arctan2(P[m, 1], P[m, 0])) % 360.0
    r = np.hypot(P[m, 0], P[m, 1])
    z = P[m, 2]
    key = {}
    for i in range(len(th)):
        k = (int(th[i] // 3), int((z[i] + 5.2) // 0.5))
        key.setdefault(k, []).append(i)
    rows = []
    for k, ids in key.items():
        ids = np.array(ids)
        rows.append((len(ids), t[m][ids].min(), t[m][ids].mean(),
                     np.median(th[ids]), np.median(z[ids]), np.median(r[ids])))
    rows.sort(reverse=True)
    print("\nbiggest sub-1.0 clusters (n, min, mean, theta, z, r):")
    for row in rows[:18]:
        print("  %5d  %.3f  %.3f  th %6.1f  z %5.2f  r %6.2f" % row)
    return 0 if not m.any() else 1


if __name__ == "__main__":
    args = [a for a in sys.argv[1:] if not a.startswith("-")]
    flags = {a for a in sys.argv[1:] if a.startswith("-")}
    sys.exit(main(args[0] if args else DEFAULT, fan="--normal-only" not in flags))

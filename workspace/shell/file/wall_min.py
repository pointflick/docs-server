"""Medial-ish wall thickness on the released STL — SUPERSEDED (2026-11-30).

`check_wall.py` shoots rays along surface normals, which measures a wall only when
the two faces are parallel.  This script instead takes every vertex and finds the
nearest triangle that does not contain it: that is the local web thickness in any
direction, so a thin joint between two fused features cannot hide from it.

It was written for the rev6 0.377 mm rim/sleeve web but was never trusted: its
`dot < -0.35` normal filter drops the 0.20 mm lap face and it has no
"chord through material" test, so step edges swamp the signal.  **Use `thick3d.py`**
(face-pair distance + exact sections, adjacency by shared vertex, chord-inside test)
as the gate.  Kept for reference only.

Usage:  python wall_min.py [inner_shell.stl]
"""
import math
import sys
from collections import defaultdict

import numpy as np

STL = sys.argv[1] if len(sys.argv) > 1 else "inner_shell.stl"

tris = []
cur = []
with open(STL, "r") as fh:
    for line in fh:
        s = line.strip()
        if s.startswith("vertex"):
            cur.append([float(x) for x in s.split()[1:4]])
            if len(cur) == 3:
                tris.append(cur)
                cur = []
T = np.array(tris, dtype=np.float64)          # (M,3,3)
M = len(T)
V = T.reshape(-1, 3)
# unique vertices (STL is welded in this export)
key = np.round(V, 5)
uniq, inv = np.unique(key, axis=0, return_inverse=True)
print("triangles %d  vertices %d" % (M, len(uniq)))

# triangle data for point-triangle distance
A = T[:, 0, :]
B = T[:, 1, :]
C = T[:, 2, :]
N = np.cross(B - A, C - A)
NL = np.linalg.norm(N, axis=1)
NL[NL == 0] = 1.0
N = N / NL[:, None]

# which triangles touch each unique vertex
touching = defaultdict(set)
for ti in range(M):
    for k in range(3):
        touching[inv[ti * 3 + k]].add(ti)


def pt_tri_dist(p, A, B, C, N):
    """Vectorised distance from point p to triangles (A,B,C) with unit normals N."""
    ab = B - A
    ac = C - A
    ap = p - A
    d1 = np.einsum("ij,ij->i", ab, ap)
    d2 = np.einsum("ij,ij->i", ac, ap)
    # region tests (Ericson)
    bp = p - B
    d3 = np.einsum("ij,ij->i", ab, bp)
    d4 = np.einsum("ij,ij->i", ac, bp)
    cp = p - C
    d5 = np.einsum("ij,ij->i", ab, cp)
    d6 = np.einsum("ij,ij->i", ac, cp)
    va = d3 * d6 - d5 * d4
    vb = d5 * d2 - d1 * d6
    vc = d1 * d4 - d3 * d2
    denom = va + vb + vc
    denom[np.abs(denom) < 1e-12] = 1e-12
    v = vb / denom
    w = vc / denom
    # closest point by default = barycentric projection
    q = A + ab * v[:, None] + ac * w[:, None]
    # fix up the edge/vertex regions where the projection falls outside
    m = (d1 <= 0) & (d2 <= 0)                       # vertex A
    q[m] = A[m]
    m = (d3 >= 0) & (d4 <= d3)                      # vertex B
    q[m] = B[m]
    m = (d6 >= 0) & (d5 <= d6)                      # vertex C
    q[m] = C[m]
    m = (vc <= 0) & (d1 >= 0) & (d3 <= 0)           # edge AB
    t = d1 / np.where(np.abs(d1 - d3) < 1e-12, 1e-12, d1 - d3)
    q[m] = (A + ab * t[:, None])[m]
    m = (vb <= 0) & (d2 >= 0) & (d6 <= 0)           # edge AC
    t = d2 / np.where(np.abs(d2 - d6) < 1e-12, 1e-12, d2 - d6)
    q[m] = (A + ac * t[:, None])[m]
    m = (va <= 0) & ((d4 - d3) >= 0) & ((d5 - d6) >= 0)   # edge BC
    t = (d4 - d3) / np.where(np.abs((d4 - d3) - (d5 - d6)) < 1e-12, 1e-12,
                             (d4 - d3) - (d5 - d6))
    q[m] = (B + (C - B) * t[:, None])[m]
    d = np.linalg.norm(p - q, axis=1)
    # only count surfaces that face *back* at the point: the opposite wall, not the
    # next step of a staircase or a fillet a few hundredths away
    sgn = np.einsum("ij,ij->i", N, p - q)
    d[sgn >= -0.35] = np.inf
    return d


rows = []
for vi in range(len(uniq)):
    p = uniq[vi]
    skip = touching[vi]
    d = pt_tri_dist(p, A, B, C, N)
    if skip:
        d[list(skip)] = np.inf
    j = int(np.argmin(d))
    rows.append((float(d[j]), vi, j))

rows.sort()
print("\nthinnest vertices (distance to nearest non-adjacent surface):")
for dist, vi, j in rows[:40]:
    x, y, z = uniq[vi]
    r = math.hypot(x, y)
    th = math.degrees(math.atan2(y, x)) % 360.0
    print("  %.3f  r %6.3f  th %6.1f  z %+6.2f   (%7.3f,%7.3f,%7.3f)"
          % (dist, r, th, z, x, y, z))

vals = np.array([r[0] for r in rows])
print("\npercentiles:", " ".join("p%d %.3f" % (p, np.percentile(vals, p))
                                 for p in (0, 1, 5, 25, 50, 75, 95)))
for lim in (0.5, 0.8, 1.0, 1.02):
    print("below %.2f: %d vertices" % (lim, int((vals < lim).sum())))

# cluster the sub-1.0 vertices by 4 mm cells so each thin feature is named once
cells = defaultdict(list)
for dist, vi, j in rows:
    if dist < 1.0:
        x, y, z = uniq[vi]
        cells[(round(x / 4.0), round(y / 4.0), round(z / 4.0))].append(dist)
print("\nsub-1.0 clusters (n, min, mean, centre):")
for c, ds in sorted(cells.items(), key=lambda kv: min(kv[1]))[:20]:
    pts = [uniq[vi] for dist, vi, j in rows if dist < 1.0
           and (round(uniq[vi][0] / 4.0), round(uniq[vi][1] / 4.0),
                round(uniq[vi][2] / 4.0)) == c]
    cx = sum(p[0] for p in pts) / len(pts)
    cy = sum(p[1] for p in pts) / len(pts)
    cz = sum(p[2] for p in pts) / len(pts)
    print("  n %3d  min %.3f  mean %.3f  r %6.3f th %6.1f z %+6.2f"
          % (len(ds), min(ds), sum(ds) / len(ds), math.hypot(cx, cy),
             math.degrees(math.atan2(cy, cx)) % 360.0, cz))

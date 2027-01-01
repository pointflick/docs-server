"""Exact radial section thickness: cut the released STEP with a half-plane through
the axis and measure the 2D cross-section, edge to non-adjacent edge.

That is the same thing a slicer's wall-thickness map measures: the shortest straight
line between two boundary pieces that do not touch, i.e. a web of material.

This is the probe that proved the rev6 0.377 mm rim/sleeve web.  Since 2026-11-30 the
release gate is **`thick3d.py`**, which runs this same section logic at every 0.5 deg
(720 sections + bisection) *and* a direction-free face-pair distance, and only counts
a chord that runs through material - so the step false positives below are dropped
instead of being printed.  `sect2.py` is kept as the fast hand probe on 18 fixed
angles; use `thick3d.py` for the audit.

Usage:  python sect2.py [inner_shell.step]
"""
import math
import sys

import FreeCAD  # noqa: F401  (must come before Part)
import Part

STEP = sys.argv[1] if len(sys.argv) > 1 else "inner_shell.step"
ANGLES = [0.0, 2.0, 5.0, 9.0, 13.0, 20.0, 60.0, 150.0, 200.0, 205.0, 210.0,
          217.0, 230.0, 300.0, 340.0, 355.0, 358.0, 359.0]

shp = Part.Shape()
shp.read(STEP)
sol = shp.Solids[0]
print("loaded %d solids, %.1f mm3" % (len(shp.Solids), sol.Volume))


def seg_seg(p1, p2, p3, p4):
    """Shortest distance between two 2D segments."""
    def pt_seg(p, a, b):
        ax, ay = a
        bx, by = b
        px, py = p
        dx, dy = bx - ax, by - ay
        L2 = dx * dx + dy * dy
        if L2 == 0:
            return math.hypot(px - ax, py - ay)
        t = max(0.0, min(1.0, ((px - ax) * dx + (py - ay) * dy) / L2))
        return math.hypot(px - (ax + t * dx), py - (ay + t * dy))

    def cross(o, a, b):
        return (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0])

    d1, d2 = cross(p3, p4, p1), cross(p3, p4, p2)
    d3, d4 = cross(p1, p2, p3), cross(p1, p2, p4)
    if ((d1 > 0) != (d2 > 0)) and ((d3 > 0) != (d4 > 0)):
        return 0.0
    return min(pt_seg(p1, p3, p4), pt_seg(p2, p3, p4),
               pt_seg(p3, p1, p2), pt_seg(p4, p1, p2))


for th in ANGLES:
    a = math.radians(-th)                       # P3 convention: clockwise from +x
    ux, uy = math.cos(a), math.sin(a)
    P = lambda s, t: FreeCAD.Vector(ux * s, uy * s, t)
    face = Part.Face(Part.makePolygon(
        [P(0.05, -20), P(30, -20), P(30, 20), P(0.05, 20), P(0.05, -20)]))
    sec = sol.section(face)
    segs = []
    for e in sec.Edges:
        vs = [e.valueAt(e.FirstParameter), e.valueAt(e.LastParameter)]
        (r0, z0), (r1, z1) = [(v.x * ux + v.y * uy, v.z) for v in vs]
        if math.hypot(r1 - r0, z1 - z0) < 1e-6:
            continue
        segs.append(((r0, z0), (r1, z1)))
    best = []
    for i in range(len(segs)):
        for j in range(i + 1, len(segs)):
            A, B = segs[i], segs[j]
            # skip segments that meet (share an end point)
            if any(math.hypot(p[0] - q[0], p[1] - q[1]) < 1e-4
                   for p in A for q in B):
                continue
            d = seg_seg(A[0], A[1], B[0], B[1])
            best.append((d, i, j))
    best.sort()
    print("\n=== theta %5.1f   %d edges ===" % (th, len(segs)))
    for d, i, j in best[:5]:
        A, B = segs[i], segs[j]
        print("  %.3f   A r%7.3f z%+6.2f -> r%7.3f z%+6.2f | "
              "B r%7.3f z%+6.2f -> r%7.3f z%+6.2f"
              % (d, A[0][0], A[0][1], A[1][0], A[1][1],
                 B[0][0], B[0][1], B[1][0], B[1][1]))

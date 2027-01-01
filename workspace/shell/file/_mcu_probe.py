"""Probe the MCU pocket: what is solid where, and which faces are the flats."""
import math
import sys

import FreeCAD

sys.path.insert(0, r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell")
import thick3d as T

shp, sol = T.load_solid(T.REV7)

print("full section at theta 47.7")
segs, _uv = T.section_segments(sol, 47.7)
rows = [(a, b, math.hypot(b[0] - a[0], b[1] - a[1])) for a, b in segs]
for a, b, L in sorted(rows, key=lambda s: (s[0][1], s[0][0])):
    print("   r %7.3f z %+6.3f  ->  r %7.3f z %+6.3f   len %6.3f" %
          (a[0], a[1], b[0], b[1], L))

print("\npoint probes at theta 47.7  (r, z) -> solid?")
th = math.radians(-47.7)
for r in (8.85, 9.0, 9.5, 9.83, 10.0, 10.28, 10.6, 11.0, 11.6, 12.05):
    for z in (-5.0, -4.0, -3.0, 0.0, 3.0, 3.8, 4.0, 4.9):
        p = FreeCAD.Vector(r * math.cos(th), r * math.sin(th), z)
        print("   r %5.2f z %+5.2f  %s" % (r, z, "IN " if T.inside(sol, p) else "air"))
    print()

print("\nplanar faces near r 9.8 / 10.3 (r at face centre, area, bbox)")
for i, f in enumerate(sol.Faces):
    if f.Surface.__class__.__name__ != "Plane":
        continue
    c = f.CenterOfMass
    rc = math.hypot(c.x, c.y)
    bb = f.BoundBox
    rmin = min(math.hypot(v.Point.x, v.Point.y) for v in f.Vertexes)
    rmax = max(math.hypot(v.Point.x, v.Point.y) for v in f.Vertexes)
    if 9.5 < rc < 11.0 and bb.ZLength > 0.05:
        print("   face %4d  rc %6.3f  r %6.3f..%6.3f  z %+6.3f..%+6.3f  area %7.3f"
              % (i, rc, rmin, rmax, bb.ZMin, bb.ZMax, f.Area))

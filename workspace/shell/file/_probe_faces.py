"""Inspect the smallest face pairs: what are the faces, and is the chord a wall?"""
import math

import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]
faces = sol.Faces

SPEC = [(531, 808), (70, 516), (736, 1079), (575, 1021), (569, 1023), (9, 1076)]


def surf(f):
    return type(f.Surface).__name__


def nrm_at(f, p):
    u, v = f.Surface.parameter(p)
    return f.normalAt(u, v)


for i, j in SPEC:
    fi, fj = faces[i], faces[j]
    d, pts, info = fi.distToShape(fj)
    p1, p2 = pts[0]
    n1, n2 = nrm_at(fi, p1), nrm_at(fj, p2)
    u = (p2 - p1) * (1.0 / d)
    print("\nfaces %d/%d  d %.4f" % (i, j, d))
    print("  A %-9s area %7.3f  bb %.2f..%.2f x %.2f..%.2f z %.2f..%.2f  n=(%5.2f,%5.2f,%5.2f)"
          % (surf(fi), fi.Area, fi.BoundBox.XMin, fi.BoundBox.XMax,
             fi.BoundBox.YMin, fi.BoundBox.YMax, fi.BoundBox.ZMin, fi.BoundBox.ZMax,
             n1.x, n1.y, n1.z))
    print("  B %-9s area %7.3f  bb %.2f..%.2f x %.2f..%.2f z %.2f..%.2f  n=(%5.2f,%5.2f,%5.2f)"
          % (surf(fj), fj.Area, fj.BoundBox.XMin, fj.BoundBox.XMax,
             fj.BoundBox.YMin, fj.BoundBox.YMax, fj.BoundBox.ZMin, fj.BoundBox.ZMax,
             n2.x, n2.y, n2.z))
    print("  p1 (%.4f,%.4f,%.4f)  p2 (%.4f,%.4f,%.4f)"
          % (p1.x, p1.y, p1.z, p2.x, p2.y, p2.z))
    print("  n1.n2 %+0.3f   n1.u %+0.3f   n2.u %+0.3f"
          % (n1.dot(n2), n1.dot(u), n2.dot(u)))
    for t in (0.1, 0.25, 0.5, 0.75, 0.9):
        q = p1 + (p2 - p1) * t
        ins = sol.isInside(q, 1e-3, False)
        da = fi.distToShape(Part.Vertex(q))[0]
        db = fj.distToShape(Part.Vertex(q))[0]
        print("    t %.2f  inside %-5s  dist to A %.4f  dist to B %.4f"
              % (t, ins, da, db))

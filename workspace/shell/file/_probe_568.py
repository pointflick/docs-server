"""Classify the smallest surviving face pairs: where exactly are the closest points?"""
import sys

import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]
faces = sol.Faces

SPEC = [(945, 949), (74, 516), (75, 516), (111, 1008), (467, 604)]


def surf(f):
    return type(f.Surface).__name__


def nrm_at(f, p):
    try:
        u, v = f.Surface.parameter(p)
        return f.normalAt(u, v)
    except Exception:
        return None


def edge_dist(f, p):
    """Distance from p to the face's boundary wires (0 == the point is on an edge)."""
    v = Part.Vertex(p)
    d = min(f.distToShape(e)[0] for e in f.Edges) if f.Edges else 0.0
    return d


for i, j in SPEC:
    fi, fj = faces[i], faces[j]
    d, pts, info = fi.distToShape(fj)
    p1, p2 = pts[0]
    n1, n2 = nrm_at(fi, p1), nrm_at(fj, p2)
    print("\nfaces %d/%d  d %.4f  solv %s" % (i, j, d, info[0][0] if info else "?"))
    for tag, f, p, n in (("A", fi, p1, n1), ("B", fj, p2, n2)):
        b = f.BoundBox
        print("  %s %-9s area %7.3f  bb %.2f..%.2f x %.2f..%.2f z %.2f..%.2f"
              % (tag, surf(f), f.Area, b.XMin, b.XMax, b.YMin, b.YMax, b.ZMin, b.ZMax))
        print("    p (%.4f,%.4f,%.4f)  n %s  edges %d  dist-to-wire %.4f"
              % (p.x, p.y, p.z,
                 "(%.2f,%.2f,%.2f)" % (n.x, n.y, n.z) if n else "none",
                 len(f.Edges), edge_dist(f, p)))
    u = p2 - p1
    L = u.Length
    u = u * (1.0 / L)
    print("  n1.n2 %+0.3f  c1 %+0.3f  c2 %+0.3f"
          % (n1.dot(n2) if n1 and n2 else 0.0, n1.dot(u) if n1 else 0,
             n2.dot(u) if n2 else 0))
    # is the chord a real slab?  walk it and print clearance to each face + inside
    for t in (0.0, 0.1, 0.25, 0.5, 0.75, 0.9, 1.0):
        q = p1 + (p2 - p1) * t
        da = fi.distToShape(Part.Vertex(q))[0]
        db = fj.distToShape(Part.Vertex(q))[0]
        print("    t %.2f  in %-5s  dA %.4f  dB %.4f"
              % (t, sol.isInside(q, 1e-3, False), da, db))

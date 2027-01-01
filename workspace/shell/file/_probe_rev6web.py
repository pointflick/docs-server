"""Locate rev6's 0.377 web in a section, then measure the faces bounding it."""
import math

import FreeCAD  # noqa: F401
import Part

import thick3d as T

shp, sol = T.load_solid("inner_shell.rev6.step")
print("rev6 %.1f mm3, %d faces" % (sol.Volume, len(sol.Faces)))

best = None
for th in range(0, 360, 3):
    cand, nseg = T.section_candidates(sol, th, max_scan=0.45)
    if cand:
        d, qa, qb, a1, a2 = cand[0]
        if best is None or d < best[0]:
            best = (d, th, qa, qb, a1, a2)
        print("  th %3d  %d edges  d %.4f  r%.3f z%+.2f -> r%.3f z%+.2f"
              % (th, nseg, d, qa[0], qa[1], qb[0], qb[1]))

d, th, qa, qb, a1, a2 = best
print("\nminimum %.4f at th %d  r%.4f z%+.4f -> r%.4f z%+.4f"
      % (d, th, qa[0], qa[1], qb[0], qb[1]))

# faces whose bbox touches either chord end
near = []
for k, f in enumerate(sol.Faces):
    b = f.BoundBox
    for p in (a1, a2):
        if (b.XMin - 1e-3 <= p.x <= b.XMax + 1e-3
                and b.YMin - 1e-3 <= p.y <= b.YMax + 1e-3
                and b.ZMin - 1e-3 <= p.z <= b.ZMax + 1e-3):
            near.append(k)
            break
print("faces touching the chord ends:", near)


def nrm(f, p):
    try:
        u, v = f.Surface.parameter(p)
        return f.normalAt(u, v)
    except Exception:
        return None


for i in near:
    for j in near:
        if j <= i:
            continue
        fi, fj = sol.Faces[i], sol.Faces[j]
        dd, pts, info = fi.distToShape(fj)
        if dd > 0.5 or dd <= 1e-9:
            continue
        p1, p2 = pts[0]
        n1, n2 = nrm(fi, p1), nrm(fj, p2)
        u = p2 - p1
        u = u * (1.0 / u.Length)
        print("  faces %d/%d  d %.4f  %s  %s | %s  c %+.2f/%+.2f  n1.n2 %+.2f"
              % (i, j, dd, info[0][0],
                 type(fi.Surface).__name__, type(fj.Surface).__name__,
                 n1.dot(u), n2.dot(u), n1.dot(n2)))

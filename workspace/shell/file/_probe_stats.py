"""Measure rev6's real 0.377 web and rev7's 1.021 wall with the same statistics."""
import FreeCAD  # noqa: F401
import Part

import thick3d as T

CASES = []
shp6, sol6 = T.load_solid("inner_shell.rev6.step")
shp7, sol7 = T.load_solid("inner_shell.step")

# rev6 web at theta_build = 0: r 10.243 z -4.62  ->  r 10.443 z -4.30
CASES.append(("rev6 web", sol6,
              FreeCAD.Vector(10.243, 0.0, -4.62), FreeCAD.Vector(10.443, 0.0, -4.30)))
# rev7 true wall
CASES.append(("rev7 wall", sol7,
              FreeCAD.Vector(10.4320, 0.0455, -4.3000),
              FreeCAD.Vector(10.4317, 0.0910, -5.3200)))
# rev7 artefacts
CASES.append(("rev7 0.568", sol7,
              FreeCAD.Vector(-9.6652, 4.3032, -4.3000),
              FreeCAD.Vector(-9.9801, 3.8310, -4.3000)))
CASES.append(("rev7 0.802", sol7,
              FreeCAD.Vector(8.3391, -6.7529, -3.6000),
              FreeCAD.Vector(7.6170, -7.1016, -3.6000)))

for name, sol, p1, p2 in CASES:
    faces = sol.Faces
    boxes = [f.BoundBox for f in faces]
    d = (p2 - p1).Length
    # nearest face at the midpoint
    q = p1 + (p2 - p1) * 0.5
    best = []
    for k, b in enumerate(boxes):
        dx = max(b.XMin - q.x, q.x - b.XMax, 0.0)
        dy = max(b.YMin - q.y, q.y - b.YMax, 0.0)
        dz = max(b.ZMin - q.z, q.z - b.ZMax, 0.0)
        if dx * dx + dy * dy + dz * dz > 0.6 ** 2:
            continue
        best.append((faces[k].distToShape(Part.Vertex(q))[0], k))
    best.sort()
    clear = best[0][0]
    print("\n%-9s d %.4f  mid clearance %.4f  ratio %.3f  nearest face %d (%s)"
          % (name, d, clear, clear / d, best[0][1],
             type(faces[best[0][1]].Surface).__name__))
    # cosines at the ends
    for k, p in ((0, p1), (1, p2)):
        nk = None
        for f in faces:
            b = f.BoundBox
            if (b.XMin - 1e-3 <= p.x <= b.XMax + 1e-3
                    and b.YMin - 1e-3 <= p.y <= b.YMax + 1e-3
                    and b.ZMin - 1e-3 <= p.z <= b.ZMax + 1e-3):
                dd = f.distToShape(Part.Vertex(p))[0]
                if dd < 1e-3:
                    try:
                        u, v = f.Surface.parameter(p)
                        nk = (f.normalAt(u, v), type(f.Surface).__name__, dd)
                    except Exception:
                        pass
                    break
        if nk:
            u = (p2 - p1) * (1.0 / d)
            print("   end %d: %-9s c %+0.3f" % (k, nk[1], nk[0].dot(u)))

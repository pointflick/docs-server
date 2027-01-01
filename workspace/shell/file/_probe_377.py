"""3D truth at the 0.377 chord the section reports at build theta 86."""
import math

import FreeCAD  # noqa: F401
import Part

import thick3d as T

shp, sol = T.load_solid("inner_shell.step")
faces = sol.Faces
boxes = [f.BoundBox for f in faces]

th = math.radians(-86.0)
ux, uy = math.cos(th), math.sin(th)
print("section direction (%.4f, %.4f) = atan2 %.1f" % (ux, uy, math.degrees(math.atan2(uy, ux))))

for (r, z) in ((10.543, -3.60), (10.166, -3.60), (10.3545, -3.60)):
    p = FreeCAD.Vector(r * ux, r * uy, z)
    near = []
    for k, b in enumerate(boxes):
        dx = max(b.XMin - p.x, p.x - b.XMax, 0.0)
        dy = max(b.YMin - p.y, p.y - b.YMax, 0.0)
        dz = max(b.ZMin - p.z, p.z - b.ZMax, 0.0)
        if dx * dx + dy * dy + dz * dz > 0.5 ** 2:
            continue
        near.append((faces[k].distToShape(Part.Vertex(p))[0], k))
    near.sort()
    print("\np r%.3f z%+.2f -> (%.3f, %.3f, %.3f)  inside %s"
          % (r, z, p.x, p.y, p.z, T.inside(sol, p)))
    for d, k in near[:5]:
        f = faces[k]
        b = f.BoundBox
        print("   %.4f  face %4d %-9s area %7.3f  bb r? z %.2f..%.2f"
              % (d, k, type(f.Surface).__name__, f.Area, b.ZMin, b.ZMax))
    # pair distance between the two nearest faces
    if len(near) >= 2:
        a, bb = faces[near[0][1]], faces[near[1][1]]
        dd, pts, info = a.distToShape(bb)
        print("   pair %d/%d d %.4f (%s)" % (near[0][1], near[1][1], dd,
                                             info[0][0] if info else "?"))

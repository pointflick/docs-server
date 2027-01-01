"""Why does clearance_ok keep the 0.568 chord?  Ask it point by point."""
import FreeCAD  # noqa: F401
import Part

import thick3d as T

shp, sol = T.load_solid("inner_shell.step")
faces = sol.Faces
boxes = [f.BoundBox for f in faces]

p1 = FreeCAD.Vector(-9.6652, 4.3032, -4.3000)
p2 = FreeCAD.Vector(-9.9801, 3.8310, -4.3000)
d = p2 - p1

for t in (0.2, 0.5, 0.8):
    q = p1 + d * t
    near = []
    for k, b in enumerate(boxes):
        dx = max(b.XMin - q.x, q.x - b.XMax, 0.0)
        dy = max(b.YMin - q.y, q.y - b.YMax, 0.0)
        dz = max(b.ZMin - q.z, q.z - b.ZMax, 0.0)
        if dx * dx + dy * dy + dz * dz <= T.CHORD_MARGIN ** 2:
            dd = faces[k].distToShape(Part.Vertex(q))[0]
            near.append((round(dd, 6), k, type(faces[k].Surface).__name__,
                         "%.3f..%.3f" % (b.XMin, b.XMax)))
    near.sort()
    print("t %.1f  q (%.4f,%.4f,%.4f)  inside %s  clear_ok %s  near %s"
          % (t, q.x, q.y, q.z, T.inside(sol, q),
             T.clearance_ok(sol, q, boxes=boxes), near[:3]))

print("\nface 945 bbox z %.4f..%.4f" % (faces[945].BoundBox.ZMin, faces[945].BoundBox.ZMax))
print("face 949 bbox z %.4f..%.4f" % (faces[949].BoundBox.ZMin, faces[949].BoundBox.ZMax))
for k in (945, 949):
    f = faces[k]
    print("face %d: %s area %.3f, dist from p to face %.6f"
          % (k, type(f.Surface).__name__, f.Area,
             f.distToShape(Part.Vertex(p1 if k == 945 else p2))[0]))

import random
import time

import FreeCAD  # noqa: F401
import Part

for f in ("inner_shell.rev6.step", "inner_shell.step"):
    shp = Part.Shape()
    shp.read(f)
    sol = shp.Solids[0]
    faces = sol.Faces
    n = len(faces)
    boxes = [x.BoundBox for x in faces]

    def gap(a, b):
        dx = max(a.XMin - b.XMax, b.XMin - a.XMax, 0.0)
        dy = max(a.YMin - b.YMax, b.YMin - a.YMax, 0.0)
        dz = max(a.ZMin - b.ZMax, b.ZMin - a.ZMax, 0.0)
        return (dx * dx + dy * dy + dz * dz) ** 0.5

    keys = [{(round(v.Point.x, 6), round(v.Point.y, 6), round(v.Point.z, 6))
             for v in x.Vertexes} for x in faces]
    t0 = time.time()
    pairs = []
    for i in range(n):
        bi, ki = boxes[i], keys[i]
        for j in range(i + 1, n):
            if gap(bi, boxes[j]) <= 1.2 and not (ki & keys[j]):
                pairs.append((i, j))
    print("%s: %d faces, %d candidate pairs, prune loop %.1f s"
          % (f, n, len(pairs), time.time() - t0))
    random.seed(2)
    sample = random.sample(pairs, min(1500, len(pairs)))
    t0 = time.time()
    dmin = 9e9
    for i, j in sample:
        d = faces[i].distToShape(faces[j])[0]
        dmin = min(dmin, d)
    dt = (time.time() - t0) / len(sample)
    print("   distToShape %.2f ms/pair -> projected %.0f s for all %d pairs; sample dmin %.3f"
          % (dt * 1000, dt * len(pairs), len(pairs), dmin))

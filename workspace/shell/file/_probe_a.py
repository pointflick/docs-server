"""Where does the face-pair pass spend its time?  Instrument the first N faces."""
import time

import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]
faces = sol.Faces
N = 150


def gap(a, b):
    dx = max(a.XMin - b.XMax, b.XMin - a.XMax, 0.0)
    dy = max(a.YMin - b.YMax, b.YMin - a.YMax, 0.0)
    dz = max(a.ZMin - b.ZMax, b.ZMin - a.ZMax, 0.0)
    return (dx * dx + dy * dy + dz * dz) ** 0.5


def vk(f):
    return {(round(v.Point.x, 6), round(v.Point.y, 6), round(v.Point.z, 6))
            for v in f.Vertexes}


boxes = [f.BoundBox for f in faces]
keys = [vk(f) for f in faces]

pairs = []
for i in range(N):
    for j in range(i + 1, N):
        if gap(boxes[i], boxes[j]) <= 1.2 and not (keys[i] & keys[j]):
            pairs.append((i, j))
print("candidate pairs in first %d faces: %d" % (N, len(pairs)))

t = time.perf_counter()
near = []
for i, j in pairs:
    d, pts, _ = faces[i].distToShape(faces[j])
    if 1e-9 < d <= 1.2:
        near.append((i, j, d, pts[0]))
print("distToShape: %.1f s for %d pairs -> %.2f ms/pair; %d with d<=1.2"
      % (time.perf_counter() - t, len(pairs),
         (time.perf_counter() - t) / len(pairs) * 1000, len(near)))

t = time.perf_counter()
none = fine = 0
for i, j, d, (p1, p2) in near:
    n1 = n2 = None
    try:
        u, v = faces[i].Surface.parameter(p1)
        n1 = faces[i].normalAt(u, v)
    except Exception:
        none += 1
    try:
        u, v = faces[j].Surface.parameter(p2)
        n2 = faces[j].normalAt(u, v)
    except Exception:
        none += 1
    if n1 is not None and n2 is not None:
        fine += 1
print("normalAt: %.1f s for %d pairs (%.2f ms/pair), %d pairs with both normals "
      "(%d lookups failed)" % (time.perf_counter() - t, len(near),
                               (time.perf_counter() - t) / len(near) * 1000,
                               fine, none))

t = time.perf_counter()
calls = 0
for i, j, d, (p1, p2) in near:
    for tt in (0.25, 0.5, 0.75):
        calls += 1
        if not sol.isInside(p1 + (p2 - p1) * tt, 1e-3, False):
            break
print("isInside: %.1f s for %d calls -> %.2f ms/call"
      % (time.perf_counter() - t, calls, (time.perf_counter() - t) / calls * 1000))

# how the tangent test fares
t = time.perf_counter()
rej = 0
for i, j, d, (p1, p2) in near:
    try:
        u1, v1 = faces[i].Surface.parameter(p1)
        n1 = faces[i].normalAt(u1, v1)
        u2, v2 = faces[j].Surface.parameter(p2)
        n2 = faces[j].normalAt(u2, v2)
    except Exception:
        continue
    u = p2 - p1
    L = u.Length
    if L > 1e-9:
        u = u * (1.0 / L)
        if max(abs(float(n1.dot(u))), abs(float(n2.dot(u)))) < 0.30:
            rej += 1
print("tangent test would reject %d of %d pairs (%.1f s)"
      % (rej, len(near), time.perf_counter() - t))

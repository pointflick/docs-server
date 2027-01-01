import time
import FreeCAD  # noqa: F401
import Part

for f in ("inner_shell.step", "inner_shell.rev6.step"):
    shp = Part.Shape()
    shp.read(f)
    sol = shp.Solids[0]
    print(f, "faces", len(sol.Faces), "edges", len(sol.Edges), "verts", len(sol.Vertexes),
          "vol %.1f" % sol.Volume)

sol = Part.Shape()
sol.read("inner_shell.step")
sol = sol.Solids[0]
faces = sol.Faces
# time 200 distToShape calls on nearby faces
import random
random.seed(1)
t0 = time.time()
n = 0
for _ in range(200):
    i = random.randrange(len(faces))
    j = random.randrange(len(faces))
    if i == j:
        continue
    faces[i].distToShape(faces[j])
    n += 1
print("distToShape: %d calls in %.2f s -> %.1f ms each" % (n, time.time() - t0,
                                                          (time.time() - t0) / n * 1000))

t0 = time.time()
import math
a = math.radians(-60.0)
ux, uy = math.cos(a), math.sin(a)
P = lambda s, t: FreeCAD.Vector(ux * s, uy * s, t)
face = Part.Face(Part.makePolygon([P(0.05, -20), P(30, -20), P(30, 20), P(0.05, 20), P(0.05, -20)]))
sec = sol.section(face)
print("section: %.3f s, %d edges" % (time.time() - t0, len(sec.Edges)))

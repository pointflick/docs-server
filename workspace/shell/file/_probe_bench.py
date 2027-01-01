"""How expensive is a true 'distance to the nearest face' for one probe point?"""
import time

import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]
faces = sol.Faces
boxes = [f.BoundBox for f in faces]
n = len(faces)

mid = FreeCAD.Vector(10.4324, 0.0455, -4.81)     # middle of the 1.021 rail wall
skin = FreeCAD.Vector(-9.8036, 4.4049, -4.3000)  # on the 0.568 artefact chord

print("faces", n)

# 1) bbox prefilter then face distToShape
for name, p in (("rail mid", mid), ("on step face", skin)):
    t = time.perf_counter()
    hits = []
    for k, b in enumerate(boxes):
        dx = max(b.XMin - p.x, p.x - b.XMax, 0.0)
        dy = max(b.YMin - p.y, p.y - b.YMax, 0.0)
        dz = max(b.ZMin - p.z, p.z - b.ZMax, 0.0)
        if dx * dx + dy * dy + dz * dz > 0.02 ** 2:
            continue
        d = faces[k].distToShape(Part.Vertex(p))[0]
        hits.append((round(d, 4), k))
    dt = time.perf_counter() - t
    hits.sort()
    print("%-13s bbox+face: %.3f s, %d near faces, min %s"
          % (name, dt, len(hits), hits[:3]))

# 2) shell of all faces, one distToShape
sh = Part.makeShell(faces)
for name, p in (("rail mid", mid), ("on step face", skin)):
    t = time.perf_counter()
    d = sh.distToShape(Part.Vertex(p))[0]
    print("%-13s shell:      %.3f s -> %.4f" % (name, time.perf_counter() - t, d))

# 3) compound of faces
co = Part.makeCompound(faces)
for name, p in (("rail mid", mid), ("on step face", skin)):
    t = time.perf_counter()
    d = co.distToShape(Part.Vertex(p))[0]
    print("%-13s compound:   %.3f s -> %.4f" % (name, time.perf_counter() - t, d))

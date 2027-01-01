import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]
bb = sol.BoundBox
print("bbox", bb)

# boundary behaviour: a point on the outer cylinder, an edge midpoint, a vertex
tests = [
    ("face interior r=12.1 z=0", FreeCAD.Vector(12.1, 0, 0)),
    ("face interior r=12.1 th=90", FreeCAD.Vector(0, 12.1, 0)),
    ("end face z=5.32", FreeCAD.Vector(10.0, 0.0, 5.32)),
    ("bore r=8.798", FreeCAD.Vector(8.798, 0, 0)),
    ("deep inside", FreeCAD.Vector(11.5, 0, 0)),
    ("outside", FreeCAD.Vector(13.0, 0, 0)),
]
for name, p in tests:
    print("%-26s isInside=%-5s" % (name, sol.isInside(p, 1e-6, True)))

# bbox prune count for MAX_SCAN
faces = sol.Faces
n = len(faces)
bbs = [f.BoundBox for f in faces]
print("faces", n)


def gap(a, b):
    dx = max(a.XMin - b.XMax, b.XMin - a.XMax, 0.0)
    dy = max(a.YMin - b.YMax, b.YMin - a.YMax, 0.0)
    dz = max(a.ZMin - b.ZMax, b.ZMin - a.ZMax, 0.0)
    return (dx * dx + dy * dy + dz * dz) ** 0.5


for MAX in (1.02, 1.20, 2.0):
    c = 0
    for i in range(n):
        for j in range(i + 1, n):
            if gap(bbs[i], bbs[j]) <= MAX:
                c += 1
    print("MAX_SCAN %.2f -> %d candidate pairs" % (MAX, c))

import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]

tests = [
    ("on end face z=5.32", FreeCAD.Vector(10.0, 0.0, 5.32)),
    ("on bore r=8.798", FreeCAD.Vector(8.798, 0, 0)),
    ("inside sleeve r=9.5 z=0", FreeCAD.Vector(9.5, 0, 0)),
    ("inside rim r=10.0 z=5.0", FreeCAD.Vector(10.0, 0, 5.0)),
    ("just inside end 1e-4", FreeCAD.Vector(10.0, 0.0, 5.3199)),
    ("just inside bore 1e-4", FreeCAD.Vector(8.7981, 0, 0)),
    ("just outside bore 1e-4", FreeCAD.Vector(8.7979, 0, 0)),
    ("outside", FreeCAD.Vector(13.0, 0, 0)),
    ("in a pocket (air)", FreeCAD.Vector(9.3, 0.5, 0.0)),
]
for name, p in tests:
    print("%-26s checkFace=True:%-5s  checkFace=False:%-5s"
          % (name, sol.isInside(p, 1e-6, True), sol.isInside(p, 1e-6, False)))

# chord lying exactly on a face: two edges of the sleeve polygon 2 apart
print("\n-- distToShape on adjacent / near faces --")
faces = sol.Faces
# find two faces on the outer cylinder near theta 0, z 0
sel = []
for i, f in enumerate(faces):
    c = f.CenterOfMass
    if abs(c.z) < 1.0 and 9.9 < (c.x ** 2 + c.y ** 2) ** 0.5 < 12.2:
        sel.append((i, f))
print("candidates near z=0", len(sel))
for k in range(min(6, len(sel))):
    i, f = sel[k]
    print("  face", i, "area %.3f" % f.Area, "bb", f.BoundBox)

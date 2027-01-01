import FreeCAD  # noqa: F401
import Part

shp = Part.Shape()
shp.read("inner_shell.step")
sol = shp.Solids[0]

tests = [
    ("on end face z=5.32", FreeCAD.Vector(10.0, 0.0, 5.32)),
    ("on bore r=8.798", FreeCAD.Vector(8.798, 0, 0)),
    ("on outer cyl r=10.4433", FreeCAD.Vector(10.4433, 0, 0)),
    ("inside 0.02 from bore", FreeCAD.Vector(8.818, 0, 0)),
    ("inside 0.05 from bore", FreeCAD.Vector(8.848, 0, 0)),
    ("inside 0.5 from bore", FreeCAD.Vector(9.3, 0, 0)),
    ("outside 0.05 beyond bore", FreeCAD.Vector(8.748, 0, 0)),
]
for tol in (1e-6, 1e-4, 1e-3, 5e-3, 1e-2):
    print("tol %.0e" % tol)
    for name, p in tests:
        print("   %-26s %s" % (name, sol.isInside(p, tol, False)))

print("\n-- distToShape format --")
faces = sol.Faces
d, info, objs = faces[0].distToShape(faces[4])
print("faces 0/4 share verts?", [v.Point for v in faces[0].Vertexes][:2])
print("d", d, "info", info, "objs", len(objs))
print("type", type(objs[0]), objs[0])

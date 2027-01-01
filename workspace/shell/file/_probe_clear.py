"""Check the clearance test separates rev7's corner chords from rev6's real web."""
import FreeCAD  # noqa: F401
import Part

import thick3d as T

shp7, sol7 = T.load_solid("inner_shell.step")
shp6, sol6 = T.load_solid("inner_shell.rev6.step")

CASES = [
    ("rev7 0.568 chord (th156 z-4.30)", sol7,
     FreeCAD.Vector(-9.6652, 4.3032, -4.3000), FreeCAD.Vector(-9.9801, 3.8310, -4.3000)),
    ("rev7 0.802 chord (th321 z-3.60)", sol7,
     FreeCAD.Vector(8.3391, -6.7529, -3.6000), FreeCAD.Vector(7.6170, -7.1016, -3.6000)),
    ("rev7 1.021 rail chord", sol7,
     FreeCAD.Vector(10.4320, 0.0455, -4.3000), FreeCAD.Vector(10.4317, 0.0910, -5.3200)),
]
# rev6 web: (r 10.243, z -4.62) -> (r 10.443, z -4.30) at theta = 0 (atan2)
a = 0.0
CASES.append(("rev6 0.377 web chord", sol6,
              FreeCAD.Vector(10.243 * 1, 0, -4.62),
              FreeCAD.Vector(10.443 * 1, 0, -4.30)))

print("point            inside  clearance")
for name, sol, p1, p2 in CASES:
    d = p2 - p1
    print("\n%s  |p1-p2| %.4f" % (name, d.Length))
    for t in (0.2, 0.5, 0.8):
        q = p1 + d * t
        print("  t %.1f  in %-5s  clear %.4f  -> %s"
              % (t, T.inside(sol, q), T.clearance(sol, q),
                 "KEEP" if T.inside(sol, q) and T.clearance(sol, q) > T.CHORD_MARGIN
                 else "drop"))

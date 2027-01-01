"""Rim <-> MCU-hole edge: clean section + point probes, no face dump."""
import math
import sys

import FreeCAD

sys.path.insert(0, r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell")
import thick3d as T

shp, sol = T.load_solid(T.REV7)


def probe(th_deg, r, z):
    a = math.radians(-th_deg)
    return T.inside(sol, FreeCAD.Vector(r * math.cos(a), r * math.sin(a), z))


print("P2 mid angle 47.7: is this point solid?")
for z in (-5.0, -4.6, -4.3, -4.0, -3.6, -3.0, 0.0, 3.0, 3.6, 4.0, 4.3, 4.6, 5.0):
    row = []
    for r in (8.85, 9.5, 10.0, 10.28, 10.6, 11.0, 12.05):
        row.append("%s" % ("X" if probe(47.7, r, z) else "."))
    print("  z %+5.2f  r 8.85|9.50|10.0|10.28|10.60|11.0|12.05   %s"
          % (z, " ".join(row)))

print("\nsection outline at 47.7 (r,z), grouped by z then r")
segs, _uv = T.section_segments(sol, 47.7)
rows = [(a, b, math.hypot(b[0] - a[0], b[1] - a[1])) for a, b in segs]
for a, b, L in sorted(rows, key=lambda s: (round(s[0][1], 3), s[0][0])):
    print("  r %7.3f z %+6.3f -> r %7.3f z %+6.3f   len %6.3f"
          % (a[0], a[1], b[0], b[1], L))

print("\nthickness summary at 47.7")
print("  bore                       r 8.798")
print("  pocket ceiling (window top) z 3.600")
print("  rail / sleeve face          z 4.300   -> land 4.300-3.600 = 0.700")
print("  end face                    z 5.320   -> rim  5.320-4.300 = 1.020")
print("  end wall, bore side         z 3.600..5.320 = 1.720")
print("  sleeve outer at pocket      r 10.281  -> radial wall 10.281-8.798 = 1.483")
print("  rim outer                   r 12.100  -> rim radial depth 12.100-8.798 = 3.302")

print("\nhow wide is the 0.70 land around the hole? (theta sweep, z=+4.0)")
for th in (42.0, 43.0, 44.0, 44.7, 46.0, 47.7, 49.0, 50.0, 50.8, 51.5, 52.5):
    ins = ["X" if probe(th, r, 4.0) else "." for r in (9.0, 10.0, 10.28, 10.6, 12.05)]
    print("  th %5.1f  r 9.0|10.0|10.28|10.6|12.05  %s" % (th, " ".join(ins)))

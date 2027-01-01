"""Outline of the part at the MCU pocket angle (P2 is th 44.7..50.8)."""
import math
import sys

sys.path.insert(0, r"C:\Users\t11zw\OneDrive\Documents\projects\pilOt\shell")
import thick3d as T

shp, sol = T.load_solid(T.REV7)

for th in (43.9, 44.7, 46.0, 47.7, 49.5, 50.8, 51.6):
    segs, _uv = T.section_segments(sol, th)
    print("\n== theta %.1f   (%d segments)" % (th, len(segs)))
    rows = []
    for a, b in segs:
        L = math.hypot(b[0] - a[0], b[1] - a[1])
        if L < 1e-6:
            continue
        rows.append((a, b, L))
    for a, b, L in sorted(rows, key=lambda s: (round(s[0][0], 2), s[0][1])):
        print("   r %7.3f z %+6.3f  ->  r %7.3f z %+6.3f   len %6.3f" %
              (a[0], a[1], b[0], b[1], L))
